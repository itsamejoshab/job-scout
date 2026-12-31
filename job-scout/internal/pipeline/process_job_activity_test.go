package pipeline

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jobscout/jobscout/internal/db"
	"github.com/jobscout/jobscout/internal/db/pgtest"
	"github.com/jobscout/jobscout/internal/scraper"
)

func TestGetJobDescription_UsesSourceLockAndReturnsFlags(t *testing.T) {
	pool := pgtest.Open(t)
	ctx := context.Background()
	if err := db.Migrate(pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if err := db.SeedSettings(ctx, pool); err != nil {
		t.Fatalf("seed: %v", err)
	}
	held, err := pool.Conn(ctx)
	if err != nil {
		t.Fatalf("connection: %v", err)
	}
	defer held.Close()
	locked, err := db.TryLockJobSource(ctx, held, db.SourceLinkedIn)
	if err != nil || !locked {
		t.Fatalf("hold LinkedIn lock: locked=%v err=%v", locked, err)
	}

	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	acts := &Activities{DB: pool, Scraper: scraper.NewService(pool)}
	acts.Scraper.HTTPClient = server.Client()
	busy, err := acts.get_job_description(ctx, DetailFetchInput{
		JobURL: server.URL, JobSource: string(db.SourceLinkedIn),
	})
	if err != nil {
		t.Fatalf("busy detail result: %v", err)
	}
	if !busy.LockBusy || busy.FetchFailed || hits.Load() != 0 {
		t.Errorf("busy result=%+v HTTP hits=%d, want LockBusy and no GET", busy, hits.Load())
	}

	if err := db.UnlockJobSource(ctx, held, db.SourceLinkedIn); err != nil {
		t.Fatalf("release held lock: %v", err)
	}
	failed, err := acts.get_job_description(ctx, DetailFetchInput{
		JobURL: server.URL, JobSource: string(db.SourceLinkedIn),
	})
	if err != nil {
		t.Fatalf("empty detail result: %v", err)
	}
	if !failed.FetchFailed || failed.LockBusy || hits.Load() != 1 {
		t.Errorf("empty result=%+v HTTP hits=%d, want FetchFailed after one GET", failed, hits.Load())
	}

	check, err := pool.Conn(ctx)
	if err != nil {
		t.Fatalf("check connection: %v", err)
	}
	defer check.Close()
	released, err := db.TryLockJobSource(ctx, check, db.SourceLinkedIn)
	if err != nil || !released {
		t.Errorf("GET activity left lock held: acquired=%v err=%v", released, err)
	}
	if released {
		_ = db.UnlockJobSource(ctx, check, db.SourceLinkedIn)
	}
}

func TestGetJobDescription_SkipsLinkedInDuringRateLimitCooldown(t *testing.T) {
	pool := pgtest.Open(t)
	ctx := context.Background()
	if err := db.Migrate(pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if err := db.SeedSettings(ctx, pool); err != nil {
		t.Fatalf("seed: %v", err)
	}
	if _, err := pool.Exec(`
		UPDATE scraper_settings
		SET next_eligible_at = now() + interval '6 hours'
		WHERE job_source = 'LINKEDIN'
	`); err != nil {
		t.Fatalf("set cooldown: %v", err)
	}

	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	acts := &Activities{DB: pool, Scraper: scraper.NewService(pool)}
	acts.Scraper.HTTPClient = server.Client()
	got, err := acts.get_job_description(ctx, DetailFetchInput{
		JobURL: server.URL, JobSource: string(db.SourceLinkedIn),
	})
	if err != nil {
		t.Fatalf("cooldown detail result: %v", err)
	}
	if hits.Load() != 0 {
		t.Errorf("cooldown detail GET hits=%d, want 0", hits.Load())
	}
	if !got.LockBusy {
		t.Errorf("cooldown detail result=%+v, want skip without fetch", got)
	}
}

func TestGetJobDescription_Exhausted429WritesRateLimitCooldown(t *testing.T) {
	pool := pgtest.Open(t)
	ctx := context.Background()
	if err := db.Migrate(pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if err := db.SeedSettings(ctx, pool); err != nil {
		t.Fatalf("seed: %v", err)
	}

	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer server.Close()

	acts := &Activities{DB: pool, Scraper: scraper.NewService(pool)}
	acts.Scraper.HTTPClient = server.Client()
	acts.Scraper.RateLimitBackoff = 6 * time.Hour
	acts.Scraper.Sleep = func(context.Context, time.Duration) error { return nil }

	before := time.Now().UTC().Add(-2 * time.Second)
	got, err := acts.get_job_description(ctx, DetailFetchInput{
		JobURL: server.URL, JobSource: string(db.SourceLinkedIn),
	})
	after := time.Now().UTC().Add(6 * time.Hour).Add(2 * time.Second)
	if err != nil {
		t.Fatalf("exhausted detail 429: %v", err)
	}
	if !got.FetchFailed {
		t.Errorf("exhausted detail 429 result=%+v, want FetchFailed", got)
	}
	if hits.Load() != 5 {
		t.Errorf("detail GET hits=%d, want 5 short retries", hits.Load())
	}

	var next sql.NullTime
	if err := pool.QueryRow(`
		SELECT next_eligible_at FROM scraper_settings WHERE job_source = 'LINKEDIN'
	`).Scan(&next); err != nil {
		t.Fatalf("read next_eligible_at: %v", err)
	}
	if !next.Valid {
		t.Fatal("exhausted detail 429 must set next_eligible_at")
	}
	gotTime := next.Time.UTC()
	wantLow := before.Add(6 * time.Hour)
	if gotTime.Before(wantLow) || gotTime.After(after) {
		t.Errorf("next_eligible_at %s want now+6h in [%s, %s]", gotTime, wantLow, after)
	}
}
