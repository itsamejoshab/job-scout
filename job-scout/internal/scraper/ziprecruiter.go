package scraper

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/jobscout/jobscout/internal/db"
)

type zipRecruiterActorInput struct {
	Searches       []string `json:"searches"`
	Location       string   `json:"location"`
	Radius         int      `json:"radius,omitempty"`
	Sort           string   `json:"sort,omitempty"`
	JobType        string   `json:"jobType,omitempty"`
	PostedWithin   string   `json:"postedWithin,omitempty"`
	WorkplaceType  string   `json:"workplaceType,omitempty"`
	MaxItems       int      `json:"maxItems,omitempty"`
	MaxPages       int      `json:"maxPages,omitempty"`
	IncludeDetails bool     `json:"includeDetails"`
}

// ZipRecruiterScraper starts one or more Apify ZipRecruiter actor runs per search query.
type ZipRecruiterScraper struct {
	settings    db.ScraperSettings
	options     db.ZipRecruiterProviderOptions
	client      *ApifyClient
	budgetCents int
	AroundStart func(ctx context.Context, fn func() error) error
}

func NewZipRecruiter(settings db.ScraperSettings, client *ApifyClient, budgetCents int) *ZipRecruiterScraper {
	opts, err := db.ParseZipRecruiterOptions(settings.ProviderOptions)
	if err != nil || opts.JobType == "" {
		opts = db.DefaultZipRecruiterOptions()
	}
	if opts.MaxItems < db.ZipRecruiterMinItems {
		opts.MaxItems = db.DefaultZipRecruiterOptions().MaxItems
	}
	if opts.MaxItems > db.ZipRecruiterMaxItems {
		opts.MaxItems = db.ZipRecruiterMaxItems
	}
	if !db.ValidZipRecruiterPostedWithin(opts.PostedWithin) {
		opts.PostedWithin = db.DefaultZipRecruiterOptions().PostedWithin
	}
	if !db.ValidZipRecruiterSort(opts.Sort) {
		opts.Sort = db.DefaultZipRecruiterOptions().Sort
	}
	if !db.ValidZipRecruiterJobType(opts.JobType) {
		opts.JobType = db.DefaultZipRecruiterOptions().JobType
	}
	pages := settings.PagesToScrape
	if pages < 1 {
		pages = 1
	}
	if pages > db.ZipRecruiterMaxPages {
		pages = db.ZipRecruiterMaxPages
	}
	settings.PagesToScrape = pages
	return &ZipRecruiterScraper{
		settings:    settings,
		options:     opts,
		client:      client,
		budgetCents: budgetCents,
	}
}

func (s *ZipRecruiterScraper) Source() db.JobSource { return db.SourceZipRecruiter }

func (s *ZipRecruiterScraper) ScrapeJobs(ctx context.Context, query map[string]string) ([]JobData, error) {
	if s.client == nil {
		return nil, fmt.Errorf("apify client is required")
	}
	var all []JobData
	filters := zipRecruiterWorkplaceFilters(query)
	for i, filter := range filters {
		ReportProgress(ctx, Progress{
			Phase:         "ziprecruiter_filter",
			Keywords:      query["keywords"],
			Location:      query["location"],
			QueryIndex:    i + 1,
			QueryCount:    len(filters),
			JobsCollected: len(all),
			Message:       "ziprecruiter workplace filter: " + filter,
		})
		jobs, err := s.scrapeOnce(ctx, query, filter)
		all = append(all, jobs...)
		if err != nil {
			return all, err
		}
	}
	return all, nil
}

func zipRecruiterWorkplaceFilters(query map[string]string) []string {
	includeRemote := strings.EqualFold(strings.TrimSpace(query["include_remote"]), "true")
	includeHybrid := strings.EqualFold(strings.TrimSpace(query["include_hybrid"]), "true")
	switch {
	case includeRemote && includeHybrid:
		return []string{"remote", "hybrid"}
	case includeRemote:
		return []string{"remote"}
	case includeHybrid:
		return []string{"hybrid"}
	default:
		return []string{"on_site"}
	}
}

func zipRecruiterRadius(query map[string]string) int {
	if zipRecruiterRemoteLocation(query["location"]) {
		return 0
	}
	radius := strings.TrimSpace(query["radius"])
	if !db.ValidZipRecruiterRadius(radius) {
		return 25
	}
	n, err := strconv.Atoi(radius)
	if err != nil {
		return 25
	}
	return n
}

func zipRecruiterRemoteLocation(location string) bool {
	return strings.EqualFold(strings.TrimSpace(location), "remote")
}

func (s *ZipRecruiterScraper) scrapeOnce(ctx context.Context, query map[string]string, workplace string) (jobs []JobData, err error) {
	var run apifyRun
	startFn := func() error {
		if s.budgetCents <= 0 {
			_, end := ApifyBudgetPeriod(s.client.now())
			return budgetBlockedError{periodEnd: end}
		}
		snap, err := s.client.AccountBudget(ctx, s.budgetCents)
		if err != nil {
			return err
		}
		if snap.RemainingCents <= 0 {
			return budgetBlockedError{periodEnd: snap.PeriodEnd}
		}
		input := zipRecruiterActorInput{
			Searches:       []string{query["keywords"]},
			Location:       query["location"],
			Radius:         zipRecruiterRadius(query),
			Sort:           s.options.Sort,
			JobType:        s.options.JobType,
			PostedWithin:   s.options.PostedWithin,
			WorkplaceType:  workplace,
			MaxItems:       s.options.MaxItems,
			MaxPages:       s.settings.PagesToScrape,
			IncludeDetails: s.options.IncludeDetails,
		}
		run, err = s.client.startRun(ctx, ApifyZipRecruiterActorID, snap.RemainingCents, input)
		return err
	}
	if s.AroundStart != nil {
		err = s.AroundStart(ctx, startFn)
	} else {
		err = startFn()
	}
	if err != nil {
		return nil, err
	}
	if run.ID != "" {
		defer func() {
			if ctx.Err() != nil {
				s.client.abort(run.ID)
			}
		}()
	}

	polled, err := s.client.pollRun(ctx, run.ID)
	if err != nil {
		return nil, err
	}
	if isTerminalFailure(polled.Status) {
		_, waitErr := s.client.waitUsage(ctx, run.ID)
		if waitErr != nil {
			return nil, waitErr
		}
		return nil, fmt.Errorf("apify ziprecruiter run %s status %s", run.ID, polled.Status)
	}
	if !isTerminalSuccess(polled.Status) {
		return nil, fmt.Errorf("apify ziprecruiter run %s has unknown status %q", run.ID, polled.Status)
	}

	items, err := s.client.datasetItems(ctx, polled.DefaultDatasetID)
	if err != nil {
		msg := "apify dataset fetch failed"
		RecordAPIContract(ctx, APIContract{
			Phase:     "apify_dataset",
			DatasetID: polled.DefaultDatasetID,
			ErrorBody: truncateProgressString(err.Error(), progressErrorLimit),
			Message:   msg,
		})
		ReportProgress(ctx, Progress{
			Phase:       "apify_dataset",
			Source:      string(db.SourceZipRecruiter),
			ApifyRunID:  polled.ID,
			ApifyStatus: polled.Status,
			Keywords:    query["keywords"],
			Location:    query["location"],
			Message:     msg,
		})
		return nil, err
	}
	scrapedAt := s.client.now()
	skipped := 0
	intention := DeriveSearchIntention(db.SourceZipRecruiter, query, workplace)
	for _, item := range items {
		job, ok := MapZipRecruiterItem(item, query["location"], scrapedAt)
		if !ok {
			skipped++
			continue
		}
		job.SearchIntention = intention
		jobs = append(jobs, job)
	}
	msg := fmt.Sprintf("mapped %d of %d dataset items (%d skipped)", len(jobs), len(items), skipped)
	RecordAPIContract(ctx, datasetMapContract(polled.DefaultDatasetID, items, len(jobs), skipped, msg))
	ReportProgress(ctx, Progress{
		Phase:         "apify_dataset",
		Source:        string(db.SourceZipRecruiter),
		ApifyRunID:    polled.ID,
		ApifyStatus:   polled.Status,
		Keywords:      query["keywords"],
		Location:      query["location"],
		JobsCollected: len(jobs),
		Message:       msg,
	})
	if _, waitErr := s.client.waitUsage(ctx, run.ID); waitErr != nil {
		return jobs, waitErr
	}
	return jobs, nil
}

// MapZipRecruiterItem maps one actor dataset row onto JobData. ok is false when required fields are missing.
func MapZipRecruiterItem(item map[string]any, searchLocation string, scrapedAt time.Time) (JobData, bool) {
	title := stringField(item, "title")
	company := stringField(item, "company", "companyName")
	rawURL := stringField(item, "url", "jobUrl")
	jobURL, ok := canonicalizeZipRecruiterURL(rawURL)
	if !ok || title == "" || company == "" {
		return JobData{}, false
	}
	location := stringField(item, "location")
	if location == "" {
		location = zipRecruiterLocationString(item)
	}
	if location == "" {
		location = searchLocation
	}
	desc := stringField(item, "descriptionText", "description")
	if strings.Contains(desc, "<") {
		desc = htmlToText(desc)
	}
	date := parseIndeedPublished(stringField(item, "postedDate", "datePosted"), scrapedAt)
	workplace := stringField(item, "workplaceType")
	remote := boolField(item, "isRemote") ||
		containsRemote(workplace) ||
		strings.EqualFold(workplace, "remote_optional") ||
		containsRemote(location)
	return JobData{
		Title:       title,
		Company:     company,
		Location:    location,
		JobURL:      jobURL,
		Description: desc,
		Date:        date,
		Source:      db.SourceZipRecruiter,
		IsRemote:    remote,
	}, true
}

func zipRecruiterLocationString(item map[string]any) string {
	parts := make([]string, 0, 3)
	for _, key := range []string{"city", "state", "country"} {
		if part := stringField(item, key); part != "" {
			parts = append(parts, part)
		}
	}
	return strings.Join(parts, ", ")
}

func canonicalizeZipRecruiterURL(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil {
		return "", false
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", false
	}
	host := strings.ToLower(u.Hostname())
	if host != "ziprecruiter.com" && !strings.HasSuffix(host, ".ziprecruiter.com") {
		return "", false
	}
	q := u.Query()
	jid := strings.TrimSpace(q.Get("jid"))
	u.RawQuery = ""
	u.Fragment = ""
	u.RawFragment = ""
	if jid != "" {
		u.RawQuery = "jid=" + url.QueryEscape(jid)
	}
	return u.String(), true
}
