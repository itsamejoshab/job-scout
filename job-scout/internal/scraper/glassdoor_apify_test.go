package scraper

import (
	"strings"
	"testing"
	"time"

	"github.com/jobscout/jobscout/internal/db"
)

func TestGlassdoorScrapeJobs_HTTPContract(t *testing.T) {
	clock := &manualClock{now: time.Date(2026, 9, 22, 12, 0, 0, 0, time.UTC)}
	fake := newApifyFake(t)
	fake.listedRuns = []map[string]any{
		{"id": "prior", "status": "SUCCEEDED", "usageTotalUsd": 0.25, "startedAt": "2026-09-21T01:00:00.000Z"},
	}
	fake.items = []map[string]any{
		{
			"title":       "Desktop Support",
			"seoUrl":      "https://www.glassdoor.com/job-listing/desktop-support-acme.htm?jl=abc&utm=1#frag",
			"url":         "https://www.glassdoor.com/job-listing/j?jl=abc",
			"description": "<div>Support <script>x()</script>desktops.</div>",
			"ageInDays":   float64(2),
			"employer":    map[string]any{"name": "Acme"},
			"location":    map[string]any{"name": "Port Orange, FL"},
		},
		{
			"title":       "Application Support",
			"url":         "https://www.glassdoor.com/job-listing/j?jl=def",
			"description": "Help users.",
			"ageInDays":   float64(1),
			"employer":    map[string]any{"name": "Globex"},
			"location":    map[string]any{"name": "Remote"},
		},
		{"title": "No URL", "employer": map[string]any{"name": "Skip Co"}},
		{"title": "Bad host", "employer": map[string]any{"name": "Skip Co"}, "url": "https://example.com/job/1"},
		{"url": "https://www.glassdoor.com/job-listing/j?jl=no-title", "employer": map[string]any{"name": "No Title"}},
	}
	srv := fake.server()
	defer srv.Close()

	scraper := NewGlassdoor(db.ScraperSettings{
		ProviderOptions: db.GlassdoorOptionsMap(db.DefaultGlassdoorOptions()),
	}, newTestApifyClient(srv.URL, "test-token", clock), 100)
	jobs, err := scraper.ScrapeJobs(t.Context(), map[string]string{
		"keywords":       "Desktop Support",
		"location":       "Port Orange, FL",
		"include_remote": "false",
		"radius":         "25",
	})
	if err != nil {
		t.Fatalf("ScrapeJobs: %v", err)
	}
	if fake.startCount.Load() != 1 {
		t.Errorf("start POSTs = %d, want 1", fake.startCount.Load())
	}
	if !strings.Contains(fake.lastStart.path, "glassdoor-jobs-scraper") {
		t.Errorf("start path = %q, want valig~glassdoor-jobs-scraper", fake.lastStart.path)
	}
	if fake.lastStart.body["keywords"] != "Desktop Support" {
		t.Errorf("keywords = %#v", fake.lastStart.body["keywords"])
	}
	if fake.lastStart.body["location"] != "Port Orange, FL" {
		t.Errorf("location = %#v", fake.lastStart.body["location"])
	}
	if fake.lastStart.body["radius"] != "25" {
		t.Errorf("radius = %#v, want 25", fake.lastStart.body["radius"])
	}
	if _, ok := fake.lastStart.body["remoteWorkType"]; ok {
		t.Errorf("remoteWorkType must be omitted for an onsite search, body=%v", fake.lastStart.body)
	}
	if days, _ := fake.lastStart.body["daysOld"].(float64); days != 1 {
		t.Errorf("daysOld = %#v, want 1", fake.lastStart.body["daysOld"])
	}
	if limit, _ := fake.lastStart.body["limit"].(float64); limit != 25 {
		t.Errorf("limit = %#v, want 25", fake.lastStart.body["limit"])
	}
	if fake.lastStart.body["sortBy"] != "date_desc" {
		t.Errorf("sortBy = %#v", fake.lastStart.body["sortBy"])
	}
	if len(jobs) != 2 {
		t.Fatalf("mapped jobs = %d, want 2", len(jobs))
	}
	if jobs[0].JobURL != "https://www.glassdoor.com/job-listing/desktop-support-acme.htm?jl=abc" {
		t.Errorf("canonical url = %q", jobs[0].JobURL)
	}
	if jobs[0].Company != "Acme" || jobs[0].Source != db.SourceGlassdoor {
		t.Errorf("job = %#v", jobs[0])
	}
	if jobs[0].IsRemote {
		t.Error("onsite job must not set is_remote")
	}
	if !strings.Contains(jobs[0].Description, "Support") || strings.Contains(jobs[0].Description, "script") {
		t.Errorf("html description = %q", jobs[0].Description)
	}
	wantDate := clock.now.AddDate(0, 0, -2)
	if !jobs[0].Date.Equal(wantDate) {
		t.Errorf("posted date = %s, want %s", jobs[0].Date, wantDate)
	}
	if !jobs[1].IsRemote {
		t.Error("remote location must set IsRemote")
	}
}

func TestGlassdoorScrapeJobs_RemoteSearchRewritesLocation(t *testing.T) {
	clock := &manualClock{now: time.Date(2026, 9, 22, 12, 0, 0, 0, time.UTC)}
	fake := newApifyFake(t)
	fake.items = []map[string]any{{
		"title": "Desktop Support", "url": "https://www.glassdoor.com/job-listing/j?jl=remote",
		"description": "Remote desktop support.",
		"employer":    map[string]any{"name": "Acme"},
		"location":    map[string]any{"name": "United States"},
	}}
	srv := fake.server()
	defer srv.Close()
	scraper := NewGlassdoor(db.ScraperSettings{
		ProviderOptions: db.GlassdoorOptionsMap(db.DefaultGlassdoorOptions()),
	}, newTestApifyClient(srv.URL, "test-token", clock), 100)
	jobs, err := scraper.ScrapeJobs(t.Context(), map[string]string{
		"keywords": "Desktop Support", "location": "United States", "include_remote": "true", "radius": "25",
	})
	if err != nil {
		t.Fatalf("ScrapeJobs: %v", err)
	}
	if fake.lastStart.body["location"] != "United States" {
		t.Errorf("location = %#v", fake.lastStart.body["location"])
	}
	if fake.lastStart.body["remoteWorkType"] != true {
		t.Errorf("remoteWorkType = %#v, want true", fake.lastStart.body["remoteWorkType"])
	}
	if _, ok := fake.lastStart.body["radius"]; ok {
		t.Errorf("remote search must omit radius, body=%v", fake.lastStart.body)
	}
	if len(jobs) != 1 || jobs[0].SearchIntention != db.SearchIntentionRemote {
		t.Errorf("jobs = %#v", jobs)
	}
}

func TestGlassdoorScrapeJobs_RemoteLocationRewritesToUnitedStates(t *testing.T) {
	clock := &manualClock{now: time.Date(2026, 9, 22, 12, 0, 0, 0, time.UTC)}
	fake := newApifyFake(t)
	fake.items = []map[string]any{{
		"title": "Desktop Support", "url": "https://www.glassdoor.com/job-listing/j?jl=remote2",
		"description": "Remote desktop support.",
		"employer":    map[string]any{"name": "Acme"},
		"location":    map[string]any{"name": "Remote"},
	}}
	srv := fake.server()
	defer srv.Close()
	scraper := NewGlassdoor(db.ScraperSettings{
		ProviderOptions: db.GlassdoorOptionsMap(db.DefaultGlassdoorOptions()),
	}, newTestApifyClient(srv.URL, "test-token", clock), 100)
	jobs, err := scraper.ScrapeJobs(t.Context(), map[string]string{
		"keywords": "Desktop Support", "location": "Remote", "include_remote": "false", "radius": "25",
	})
	if err != nil {
		t.Fatalf("ScrapeJobs: %v", err)
	}
	if fake.lastStart.body["location"] != "United States" {
		t.Errorf("location = %#v, want United States", fake.lastStart.body["location"])
	}
	if fake.lastStart.body["remoteWorkType"] != true {
		t.Errorf("remoteWorkType = %#v, want true", fake.lastStart.body["remoteWorkType"])
	}
	if _, ok := fake.lastStart.body["radius"]; ok {
		t.Errorf("Remote location must omit radius, body=%v", fake.lastStart.body)
	}
	if len(jobs) != 1 || jobs[0].SearchIntention != db.SearchIntentionRemote {
		t.Errorf("jobs = %#v", jobs)
	}
}
