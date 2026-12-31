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

type glassdoorActorInput struct {
	Keywords       string `json:"keywords"`
	Location       string `json:"location"`
	DaysOld        int    `json:"daysOld,omitempty"`
	RemoteWorkType *bool  `json:"remoteWorkType,omitempty"`
	Radius         string `json:"radius,omitempty"`
	SortBy         string `json:"sortBy,omitempty"`
	Limit          int    `json:"limit,omitempty"`
}

// GlassdoorScraper starts one Apify Glassdoor actor run per search query.
type GlassdoorScraper struct {
	options     db.GlassdoorProviderOptions
	client      *ApifyClient
	budgetCents int
	AroundStart func(ctx context.Context, fn func() error) error
}

func NewGlassdoor(settings db.ScraperSettings, client *ApifyClient, budgetCents int) *GlassdoorScraper {
	opts, err := db.ParseGlassdoorOptions(settings.ProviderOptions)
	if err != nil || opts.SortBy == "" {
		opts = db.DefaultGlassdoorOptions()
	}
	if opts.DaysOld < db.GlassdoorMinDays || opts.DaysOld > db.GlassdoorMaxDays {
		opts.DaysOld = db.DefaultGlassdoorOptions().DaysOld
	}
	if opts.Limit < db.GlassdoorMinLimit || opts.Limit > db.GlassdoorMaxLimit {
		opts.Limit = db.DefaultGlassdoorOptions().Limit
	}
	if !db.ValidGlassdoorSort(opts.SortBy) {
		opts.SortBy = db.DefaultGlassdoorOptions().SortBy
	}
	return &GlassdoorScraper{
		options:     opts,
		client:      client,
		budgetCents: budgetCents,
	}
}

func (s *GlassdoorScraper) Source() db.JobSource { return db.SourceGlassdoor }

func (s *GlassdoorScraper) ScrapeJobs(ctx context.Context, query map[string]string) ([]JobData, error) {
	if s.client == nil {
		return nil, fmt.Errorf("apify client is required")
	}
	var run apifyRun
	location, remote := glassdoorSearchLocation(query)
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
		input := glassdoorActorInput{
			Keywords: query["keywords"],
			Location: location,
			DaysOld:  s.options.DaysOld,
			SortBy:   s.options.SortBy,
			Limit:    s.options.Limit,
		}
		if remote {
			on := true
			input.RemoteWorkType = &on
		} else if radius := strings.TrimSpace(query["radius"]); db.ValidGlassdoorRadius(radius) {
			input.Radius = radius
		}
		run, err = s.client.startRun(ctx, ApifyGlassdoorActorID, snap.RemainingCents, input)
		return err
	}
	var err error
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
		return nil, fmt.Errorf("apify glassdoor run %s status %s", run.ID, polled.Status)
	}
	if !isTerminalSuccess(polled.Status) {
		return nil, fmt.Errorf("apify glassdoor run %s has unknown status %q", run.ID, polled.Status)
	}

	items, err := s.client.datasetItems(ctx, polled.DefaultDatasetID)
	if err != nil {
		return nil, err
	}
	scrapedAt := s.client.now()
	intention := DeriveSearchIntention(db.SourceGlassdoor, query, "")
	jobs := make([]JobData, 0, len(items))
	for _, item := range items {
		job, ok := MapGlassdoorItem(item, query["location"], scrapedAt)
		if !ok {
			continue
		}
		job.SearchIntention = intention
		jobs = append(jobs, job)
	}
	if _, waitErr := s.client.waitUsage(ctx, run.ID); waitErr != nil {
		return jobs, waitErr
	}
	return jobs, nil
}

func glassdoorSearchLocation(query map[string]string) (string, bool) {
	location := strings.TrimSpace(query["location"])
	remote := strings.EqualFold(strings.TrimSpace(query["include_remote"]), "true") ||
		strings.EqualFold(location, "remote")
	if strings.EqualFold(location, "remote") {
		return "United States", true
	}
	return location, remote
}

// MapGlassdoorItem maps one actor dataset row onto JobData. ok is false when required fields are missing.
func MapGlassdoorItem(item map[string]any, searchLocation string, scrapedAt time.Time) (JobData, bool) {
	title := stringField(item, "title")
	company := glassdoorEmployerName(item)
	rawURL := stringField(item, "seoUrl", "url")
	jobURL, ok := canonicalizeGlassdoorURL(rawURL)
	if !ok || title == "" || company == "" {
		return JobData{}, false
	}
	location := glassdoorLocationName(item)
	if location == "" {
		location = searchLocation
	}
	desc := stringField(item, "description")
	if strings.Contains(desc, "<") {
		desc = htmlToText(desc)
	}
	return JobData{
		Title:       title,
		Company:     company,
		Location:    location,
		JobURL:      jobURL,
		Description: strings.TrimSpace(desc),
		Date:        glassdoorPostedDate(item["ageInDays"], scrapedAt),
		Source:      db.SourceGlassdoor,
		IsRemote:    containsRemote(location) || strings.EqualFold(strings.TrimSpace(searchLocation), "remote"),
	}, true
}

func glassdoorEmployerName(item map[string]any) string {
	if employer, ok := item["employer"].(map[string]any); ok {
		if name := stringField(employer, "name"); name != "" {
			return name
		}
	}
	return stringField(item, "company", "companyName")
}

func glassdoorLocationName(item map[string]any) string {
	if location, ok := item["location"].(map[string]any); ok {
		return stringField(location, "name")
	}
	return stringField(item, "location")
}

func glassdoorPostedDate(raw any, scrapedAt time.Time) time.Time {
	days := 0
	switch value := raw.(type) {
	case float64:
		days = int(value)
	case int:
		days = value
	case string:
		parsed, err := strconv.Atoi(strings.TrimSpace(value))
		if err == nil {
			days = parsed
		}
	}
	if days < 0 {
		days = 0
	}
	return scrapedAt.UTC().AddDate(0, 0, -days)
}

func canonicalizeGlassdoorURL(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil {
		return "", false
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", false
	}
	host := strings.ToLower(u.Hostname())
	if host != "glassdoor.com" && !strings.HasSuffix(host, ".glassdoor.com") {
		return "", false
	}
	q := u.Query()
	jl := strings.TrimSpace(q.Get("jl"))
	u.RawQuery = ""
	u.Fragment = ""
	u.RawFragment = ""
	if jl != "" {
		u.RawQuery = "jl=" + url.QueryEscape(jl)
	}
	return u.String(), true
}
