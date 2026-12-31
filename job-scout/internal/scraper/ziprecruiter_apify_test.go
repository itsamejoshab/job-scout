package scraper

import (
	"strings"
	"testing"
	"time"

	"github.com/jobscout/jobscout/internal/db"
)

func TestZipRecruiterScrapeJobs_HTTPContract(t *testing.T) {
	clock := &manualClock{now: time.Date(2026, 9, 22, 12, 0, 0, 0, time.UTC)}
	fake := newApifyFake(t)
	fake.listedRuns = []map[string]any{
		{"id": "prior", "status": "SUCCEEDED", "usageTotalUsd": 0.25, "startedAt": "2026-09-21T01:00:00.000Z"},
	}
	fake.items = []map[string]any{
		{
			"title": "Desktop Support", "company": "Acme",
			"location":    "Daytona Beach, FL",
			"url":         "https://www.ziprecruiter.com/jobs/abc-desktop-support?utm=1#frag",
			"description": "<p>Support <script>x()</script>desktops.</p>",
			"postedDate":  "2026-09-18",
			"workplaceType": "on_site",
		},
		{
			"title": "Remote Endpoint", "companyName": "Globex",
			"url":           "https://www.ziprecruiter.com/c/Globex/Job/Remote-Endpoint/-in-Remote?jid=def",
			"description":   "Help users remotely.",
			"postedDate":    "2026-09-19",
			"workplaceType": "remote",
			"location":      "Remote",
		},
		{"title": "No URL", "company": "Skip Co"},
		{"title": "Bad host", "company": "Skip Co", "url": "https://example.com/job/1"},
		{"company": "No title", "url": "https://www.ziprecruiter.com/jobs/no-title"},
	}
	srv := fake.server()
	defer srv.Close()

	settings := db.ScraperSettings{
		PagesToScrape:   3,
		ProviderOptions: db.ZipRecruiterOptionsMap(db.DefaultZipRecruiterOptions()),
	}
	scraper := NewZipRecruiter(settings, newTestApifyClient(srv.URL, "test-token", clock), 100)
	jobs, err := scraper.ScrapeJobs(t.Context(), map[string]string{
		"keywords":       "Desktop Support",
		"location":       "Port Orange, FL",
		"include_remote": "false",
		"include_hybrid": "false",
		"radius":         "25",
	})
	if err != nil {
		t.Fatalf("ScrapeJobs: %v", err)
	}
	if fake.startCount.Load() != 1 {
		t.Errorf("start POSTs = %d, want 1", fake.startCount.Load())
	}
	if !strings.Contains(fake.lastStart.path, "ziprecruiter-scraper-ppe") {
		t.Errorf("start path = %q, want silentflow~ziprecruiter-scraper-ppe", fake.lastStart.path)
	}
	searches, _ := fake.lastStart.body["searches"].([]any)
	if len(searches) != 1 || searches[0] != "Desktop Support" {
		t.Errorf("searches = %#v", fake.lastStart.body["searches"])
	}
	if fake.lastStart.body["location"] != "Port Orange, FL" {
		t.Errorf("location = %#v", fake.lastStart.body["location"])
	}
	if radius, _ := fake.lastStart.body["radius"].(float64); radius != 25 {
		t.Errorf("radius = %#v, want 25", fake.lastStart.body["radius"])
	}
	if fake.lastStart.body["jobType"] != "full_time" {
		t.Errorf("jobType = %#v", fake.lastStart.body["jobType"])
	}
	if fake.lastStart.body["postedWithin"] != "today" {
		t.Errorf("postedWithin = %#v", fake.lastStart.body["postedWithin"])
	}
	if fake.lastStart.body["workplaceType"] != "on_site" {
		t.Errorf("workplaceType = %#v, want on_site", fake.lastStart.body["workplaceType"])
	}
	if fake.lastStart.body["includeDetails"] != true {
		t.Errorf("includeDetails = %#v, want true", fake.lastStart.body["includeDetails"])
	}
	if maxItems, _ := fake.lastStart.body["maxItems"].(float64); maxItems != 50 {
		t.Errorf("maxItems = %#v, want 50", fake.lastStart.body["maxItems"])
	}
	if maxPages, _ := fake.lastStart.body["maxPages"].(float64); maxPages != 3 {
		t.Errorf("maxPages = %#v, want 3", fake.lastStart.body["maxPages"])
	}
	if len(jobs) != 2 {
		t.Fatalf("mapped jobs = %d, want 2", len(jobs))
	}
	if jobs[0].JobURL != "https://www.ziprecruiter.com/jobs/abc-desktop-support" {
		t.Errorf("canonical url = %q", jobs[0].JobURL)
	}
	if jobs[0].Source != db.SourceZipRecruiter {
		t.Errorf("source = %q, want ZIPRECRUITER", jobs[0].Source)
	}
	if jobs[0].IsRemote {
		t.Error("onsite job must not set is_remote")
	}
	if !strings.Contains(jobs[0].Description, "Support") || strings.Contains(jobs[0].Description, "script") {
		t.Errorf("html description = %q", jobs[0].Description)
	}
	if !jobs[1].IsRemote {
		t.Error("remote workplace must set IsRemote")
	}
	if jobs[1].JobURL != "https://www.ziprecruiter.com/c/Globex/Job/Remote-Endpoint/-in-Remote?jid=def" {
		t.Errorf("jid url = %q", jobs[1].JobURL)
	}
}

func TestZipRecruiterScrapeJobs_RemoteAndHybridFilters(t *testing.T) {
	clock := &manualClock{now: time.Date(2026, 9, 22, 12, 0, 0, 0, time.UTC)}

	t.Run("remote_only", func(t *testing.T) {
		fake := newApifyFake(t)
		fake.items = []map[string]any{{
			"title": "A", "company": "B", "url": "https://www.ziprecruiter.com/jobs/r1",
			"description": "x",
		}}
		srv := fake.server()
		defer srv.Close()
		scraper := NewZipRecruiter(db.ScraperSettings{
			PagesToScrape:   3,
			ProviderOptions: db.ZipRecruiterOptionsMap(db.DefaultZipRecruiterOptions()),
		}, newTestApifyClient(srv.URL, "test-token", clock), 100)
		if _, err := scraper.ScrapeJobs(t.Context(), map[string]string{
			"keywords": "x", "location": "Remote", "include_remote": "true", "include_hybrid": "false", "radius": "25",
		}); err != nil {
			t.Fatalf("ScrapeJobs: %v", err)
		}
		if fake.startCount.Load() != 1 {
			t.Fatalf("starts = %d, want 1", fake.startCount.Load())
		}
		if fake.lastStart.body["workplaceType"] != "remote" {
			t.Errorf("workplaceType = %#v, want remote", fake.lastStart.body["workplaceType"])
		}
		if _, ok := fake.lastStart.body["radius"]; ok {
			t.Errorf("Remote location must omit radius, body=%v", fake.lastStart.body)
		}
	})

	t.Run("both_checked", func(t *testing.T) {
		fake := newApifyFake(t)
		fake.items = []map[string]any{{
			"title": "A", "company": "B", "url": "https://www.ziprecruiter.com/jobs/both",
			"description": "x",
		}}
		srv := fake.server()
		defer srv.Close()
		scraper := NewZipRecruiter(db.ScraperSettings{
			PagesToScrape:   3,
			ProviderOptions: db.ZipRecruiterOptionsMap(db.DefaultZipRecruiterOptions()),
		}, newTestApifyClient(srv.URL, "test-token", clock), 100)
		if _, err := scraper.ScrapeJobs(t.Context(), map[string]string{
			"keywords": "x", "location": "y", "include_remote": "true", "include_hybrid": "true", "radius": "10",
		}); err != nil {
			t.Fatalf("ScrapeJobs: %v", err)
		}
		if fake.startCount.Load() != 2 {
			t.Fatalf("starts = %d, want 2 for remote+hybrid", fake.startCount.Load())
		}
	})
}

func TestMapZipRecruiterItem_AliasesCanonicalURLRemoteAndDates(t *testing.T) {
	scraped := time.Date(2026, 9, 20, 8, 0, 0, 0, time.UTC)
	t.Run("skip_unusable", func(t *testing.T) {
		cases := []map[string]any{
			{"title": "A", "company": "B"},
			{"title": "A", "url": "https://www.ziprecruiter.com/jobs/x"},
			{"company": "B", "url": "https://www.ziprecruiter.com/jobs/x"},
			{"title": "A", "company": "B", "url": "ftp://ziprecruiter.com/job"},
			{"title": "A", "company": "B", "url": "https://notziprecruiter.com/job"},
		}
		for i, item := range cases {
			if _, ok := MapZipRecruiterItem(item, "Port Orange, FL", scraped); ok {
				t.Errorf("case %d mapped, want skip: %#v", i, item)
			}
		}
	})
	t.Run("date_and_fallback_location", func(t *testing.T) {
		job, ok := MapZipRecruiterItem(map[string]any{
			"title": "A", "company": "B",
			"url": "https://www.ziprecruiter.com/jobs/d", "postedDate": "2026-09-18",
		}, "Port Orange, FL", scraped)
		if !ok {
			t.Fatal("wanted map")
		}
		want := time.Date(2026, 9, 18, 0, 0, 0, 0, time.UTC)
		if !job.Date.Equal(want) {
			t.Errorf("date = %s, want %s", job.Date, want)
		}
		if job.Location != "Port Orange, FL" {
			t.Errorf("location = %q, want search fallback", job.Location)
		}
	})
}

func TestZipRecruiterWorkplaceFilters(t *testing.T) {
	cases := []struct {
		remote, hybrid string
		want           []string
	}{
		{"false", "false", []string{"on_site"}},
		{"true", "false", []string{"remote"}},
		{"false", "true", []string{"hybrid"}},
		{"true", "true", []string{"remote", "hybrid"}},
	}
	for _, tc := range cases {
		got := zipRecruiterWorkplaceFilters(map[string]string{
			"include_remote": tc.remote, "include_hybrid": tc.hybrid,
		})
		if len(got) != len(tc.want) {
			t.Fatalf("remote=%s hybrid=%s got %#v want %#v", tc.remote, tc.hybrid, got, tc.want)
		}
		for i := range got {
			if got[i] != tc.want[i] {
				t.Errorf("remote=%s hybrid=%s got %#v want %#v", tc.remote, tc.hybrid, got, tc.want)
			}
		}
	}
}
