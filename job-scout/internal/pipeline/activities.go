package pipeline

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jobscout/jobscout/internal/db"
	"github.com/jobscout/jobscout/internal/domain"
	"github.com/jobscout/jobscout/internal/scraper"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/temporal"
)

// Activities holds dependencies for pipeline activities. Registering the struct
// with the worker registers all of its methods as activities.
type Activities struct {
	Scraper                   *scraper.Service
	DB                        *sql.DB
	Webhook                   *WebhookClient
	Temporal                  SignalStarter
	NotifyMaxJobs             int
	NotifyClaimTimeoutSeconds int
	NotificationsConfigured   bool
}

// NotificationStatus reports whether delivery may run for this tick.
type NotificationStatus struct {
	Enabled    bool   `json:"enabled"`
	Configured bool   `json:"configured"`
	Active     bool   `json:"active"`
	Reason     string `json:"reason,omitempty"`
}

// notification_status loads the saved toggle and combines it with webhook env.
func (a *Activities) notification_status(ctx context.Context) (NotificationStatus, error) {
	enabled := true
	if a.DB != nil {
		var err error
		enabled, err = db.GetNotificationsEnabled(ctx, a.DB)
		if err != nil {
			return NotificationStatus{}, err
		}
	}
	return ResolveNotificationStatus(enabled, a.NotificationsConfigured), nil
}

// wake_filter_pending signals or starts the fast-filter singleton.
func (a *Activities) wake_filter_pending(ctx context.Context) error {
	return WakeFilterPending(ctx, a.Temporal)
}

// wake_process_pending signals or starts the detail dispatcher singleton.
func (a *Activities) wake_process_pending(ctx context.Context) error {
	return WakeProcessPending(ctx, a.Temporal)
}

// list_due_providers returns job sources that should scrape for this tick.
func (a *Activities) list_due_providers(ctx context.Context, input scraper.TickInput) ([]string, error) {
	return a.Scraper.ListDueProviders(ctx, input)
}

// scrape_provider scrapes one job source and persists new jobs.
// Status "error" is raised as a non-retryable Temporal failure so the UI
// shows Failed. Status "skipped" and success complete normally.
// Progress checkpoints are recorded as Temporal heartbeats.
// Durable API contracts are on Result.Metadata (and failure details).
func (a *Activities) scrape_provider(ctx context.Context, source string) (scraper.Result, error) {
	ctx = scraper.WithProgressReporter(ctx, func(progress scraper.Progress) {
		activity.RecordHeartbeat(ctx, progress)
	})
	res, err := a.Scraper.ScrapeProvider(ctx, source)
	if err != nil {
		return res, err
	}
	if res.Status == "error" {
		msg := strings.TrimSpace(res.Error)
		if msg == "" {
			msg = "provider scrape failed"
		}
		// Keep Result (including metadata.api_calls) on the failure event.
		return res, temporal.NewNonRetryableApplicationError(msg, "ScrapeProviderFailed", nil, res)
	}
	return res, nil
}

// load_next_pending_job returns the oldest pending row not skipped by this run.
func (a *Activities) load_next_pending_job(ctx context.Context, input LoadNextPendingInput) (int64, error) {
	return db.NextPendingJobID(ctx, a.DB, input.SkipIDs)
}

// load_next_needs_detail_job returns the oldest needs_detail row not skipped.
func (a *Activities) load_next_needs_detail_job(ctx context.Context, input LoadNextPendingInput) (int64, error) {
	return db.NextNeedsDetailJobID(ctx, a.DB, input.SkipIDs)
}

// filter_pending_job applies cheap filters to one pending row. It never GETs
// provider detail HTML. NeedFetch outcomes become needs_detail or an
// unsupported_source reject.
func (a *Activities) filter_pending_job(ctx context.Context, jobID int64) (FilterPendingJobResult, error) {
	row, err := db.GetJob(ctx, a.DB, jobID)
	if err != nil {
		return FilterPendingJobResult{}, err
	}
	if row.State != db.JobStatePending {
		return FilterPendingJobResult{}, nil
	}

	groupRows, err := db.ListDuplicateCandidates(ctx, a.DB)
	if err != nil {
		return FilterPendingJobResult{}, err
	}
	group := make([]domain.Job, len(groupRows))
	for i, g := range groupRows {
		group[i] = domainJobFromDB(g)
	}

	settings, err := db.GetSearchSettings(ctx, a.DB)
	if err != nil {
		return FilterPendingJobResult{}, err
	}
	lists := domain.Lists{}
	if settings != nil {
		lists = domain.Lists{
			TitleInclude: settings.TitleInclude, TitleExclude: settings.TitleExclude,
			CompanyExclude: settings.CompanyExclude, DescInclude: settings.DescIncludeWords,
			DescExclude: settings.DescExcludeWords, OnsiteKeywords: settings.OnsiteKeywords,
			RemoteKeywords: settings.RemoteKeywords, HybridKeywords: settings.HybridKeywords,
		}
	}

	job := domainJobFromDB(row)
	decision := domain.FilterPending(job, group, lists)
	if decision.NeedFetch {
		if _, ok := selectEnricher(string(row.JobSource)); !ok {
			decision = domain.Decision{
				State: domain.StateRejected, RejectReason: domain.ReasonUnsupportedSource,
				DetailAttempts: job.DetailAttempts,
			}
		} else {
			decision.State = domain.StateNeedsDetail
			decision.NeedFetch = true
			decision.Description = ""
		}
	}

	if err := persistFilterDecision(ctx, a.DB, jobID, decision); err != nil {
		return FilterPendingJobResult{}, err
	}
	return FilterPendingJobResult{WroteNeedsDetail: decision.State == domain.StateNeedsDetail}, nil
}

// load_process_job loads the current row before any processing decision.
func (a *Activities) load_process_job(ctx context.Context, jobID int64) (ProcessJob, error) {
	row, err := db.GetJob(ctx, a.DB, jobID)
	if err != nil {
		return ProcessJob{}, err
	}
	return processJobFromDB(row), nil
}

// load_filter_lists reads the current word lists for one processing decision.
func (a *Activities) load_filter_lists(ctx context.Context) (domain.Lists, error) {
	settings, err := db.GetSearchSettings(ctx, a.DB)
	if err != nil {
		return domain.Lists{}, err
	}
	if settings == nil {
		return domain.Lists{}, nil
	}
	return domain.Lists{
		TitleInclude: settings.TitleInclude, TitleExclude: settings.TitleExclude,
		CompanyExclude: settings.CompanyExclude, DescInclude: settings.DescIncludeWords,
		DescExclude: settings.DescExcludeWords, OnsiteKeywords: settings.OnsiteKeywords,
		RemoteKeywords: settings.RemoteKeywords, HybridKeywords: settings.HybridKeywords,
	}, nil
}

// get_job_description holds the source lock only while it GETs LinkedIn detail.
func (a *Activities) get_job_description(ctx context.Context, in DetailFetchInput) (DetailFetchResult, error) {
	conn, err := a.DB.Conn(ctx)
	if err != nil {
		return DetailFetchResult{}, err
	}
	defer conn.Close()

	source := db.JobSource(in.JobSource)
	locked, err := db.TryLockJobSource(ctx, conn, source)
	if err != nil {
		return DetailFetchResult{}, err
	}
	if !locked {
		return DetailFetchResult{LockBusy: true}, nil
	}
	defer func() {
		unlockCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := db.UnlockJobSource(unlockCtx, conn, source); err != nil {
			slog.Error("job detail advisory unlock failed; discarding connection", "source", source, "err", err)
			_ = conn.Raw(func(any) error { return driver.ErrBadConn })
		}
	}()

	if source == db.SourceLinkedIn {
		settings, err := db.GetScraperSettings(ctx, a.DB, source)
		if err != nil {
			return DetailFetchResult{}, err
		}
		if settings != nil && settings.NextEligibleAt != nil && time.Now().Before(*settings.NextEligibleAt) {
			return DetailFetchResult{LockBusy: true}, nil
		}
	}

	description, err := a.Scraper.FetchJobDescription(ctx, in.JobURL)
	if err != nil || strings.TrimSpace(description) == "" {
		if source == db.SourceLinkedIn && scraper.IsLinkedInRateLimited(err) {
			next := time.Now().Add(a.Scraper.LinkedInRateLimitBackoff())
			writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
			defer cancel()
			if markErr := db.MarkScrapeFailure(writeCtx, a.DB, source, next); markErr != nil {
				slog.Error("mark linkedin detail rate limit failed", "err", markErr)
			}
		}
		return DetailFetchResult{FetchFailed: true}, nil
	}
	return DetailFetchResult{Description: description}, nil
}

// save_job_filter_result persists one filter decision. It does not claim or notify.
func (a *Activities) save_job_filter_result(ctx context.Context, in ApplyJobDecisionInput) error {
	return persistFilterDecision(ctx, a.DB, in.JobID, in.Decision)
}

func persistFilterDecision(ctx context.Context, database *sql.DB, jobID int64, decision domain.Decision) error {
	var reason *string
	if decision.RejectReason != "" {
		r := decision.RejectReason
		reason = &r
	}
	var desc *string
	if persistDescription(decision) {
		d := decision.Description
		desc = &d
	}
	return db.UpdateJobNotifyState(ctx, database, jobID, decision.State, reason, desc, decision.DetailAttempts)
}

// ClaimedJob is one row taken for this webhook POST.
type ClaimedJob struct {
	ID     int64
	JobURL string
}

// ClaimBatch is the claimed ready jobs.
type ClaimBatch struct {
	Jobs []ClaimedJob
}

// FinishNotifyBatchInput identifies a failed batch whose markers must clear.
type FinishNotifyBatchInput struct {
	IDs []int64
}

// claim_notification_batch claims up to NOTIFY_MAX_JOBS oldest ready jobs.
func (a *Activities) claim_notification_batch(ctx context.Context) (ClaimBatch, error) {
	limit := a.NotifyMaxJobs
	if limit <= 0 {
		limit = 25
	}
	jobs, err := db.ClaimReadyJobs(ctx, a.DB, limit, a.NotifyClaimTimeoutSeconds)
	if err != nil {
		return ClaimBatch{}, err
	}
	out := ClaimBatch{
		Jobs: make([]ClaimedJob, len(jobs)),
	}
	for i, j := range jobs {
		out.Jobs[i] = ClaimedJob{ID: j.ID, JobURL: j.JobURL}
		slog.Debug(
			"job included in alert batch",
			"job_id", j.ID,
			"title", j.Title,
			"company", j.Company,
			"location", j.Location,
			"search_context", j.SearchContext,
			"job_url", j.JobURL,
		)
	}
	return out, nil
}

// send_notification POSTs the lead payload once. MaximumAttempts must be 1.
func (a *Activities) send_notification(ctx context.Context, payload NotifyPayload) error {
	if a.Webhook == nil {
		return fmt.Errorf("webhook client is not configured")
	}
	return a.Webhook.PostMessage(ctx, payload)
}

// ResolveNotificationStatus combines the Settings toggle with webhook env.
func ResolveNotificationStatus(enabled, configured bool) NotificationStatus {
	status := NotificationStatus{
		Enabled:    enabled,
		Configured: configured,
		Active:     enabled && configured,
	}
	switch {
	case !enabled:
		status.Reason = "Notifications are turned off in Settings."
	case !configured:
		status.Reason = "Webhook delivery is not configured. Set NOTIFY_WEBHOOK_URL."
	}
	return status
}

// finish_notification_batch clears dedupe markers after a failed POST.
func (a *Activities) finish_notification_batch(ctx context.Context, in FinishNotifyBatchInput) error {
	return db.ClearNotifyClaims(ctx, a.DB, in.IDs)
}

func persistDescription(d domain.Decision) bool {
	if d.Description != "" {
		return true
	}
	return d.State == domain.StateReady ||
		d.RejectReason == domain.ReasonDescription ||
		d.RejectReason == domain.ReasonRemoteLie
}

func processJobFromDB(row db.Job) ProcessJob {
	return ProcessJob{
		Job:       domainJobFromDB(row),
		State:     row.State,
		JobSource: string(row.JobSource),
	}
}

func domainJobFromDB(row db.Job) domain.Job {
	description := ""
	if row.Description != nil {
		description = *row.Description
	}
	return domain.Job{
		ID: row.ID, Title: row.Title, Company: row.Company, Location: row.Location,
		Description: description, JobURL: row.JobURL,
		CreatedAt: row.CreatedAt, DetailAttempts: row.DetailAttempts,
		SearchIntention: row.SearchIntention,
	}
}
