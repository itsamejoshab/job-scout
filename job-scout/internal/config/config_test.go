package config

import (
	"reflect"
	"testing"
)

func TestLoad_DebugFlag(t *testing.T) {
	t.Setenv("DEBUG", "")
	if Load().Debug {
		t.Error("DEBUG must be off by default")
	}

	t.Setenv("DEBUG", "1")
	if !Load().Debug {
		t.Error("DEBUG=1 must enable debug logging")
	}

	t.Setenv("DEBUG", "true")
	if Load().Debug {
		t.Error("only DEBUG=1 must enable debug logging")
	}
}

func TestLoad_OperatorUIDefaultsAndEnvironment(t *testing.T) {
	t.Setenv("TEMPORAL_UI_ADDRESS", "")
	t.Setenv("REPORTING_TIMEZONE", "")
	t.Setenv("PROJECT_NAME", "")

	cfg := Load()
	assertConfigStringField(t, cfg, "TemporalUIAddress", "http://localhost:8082")
	assertConfigStringField(t, cfg, "ReportingTimezone", "America/New_York")
	assertConfigStringField(t, cfg, "ProjectName", "JobScout")

	t.Setenv("TEMPORAL_UI_ADDRESS", "http://temporal.example:9090")
	t.Setenv("REPORTING_TIMEZONE", "America/Chicago")
	t.Setenv("PROJECT_NAME", "Custom Scout")
	cfg = Load()
	assertConfigStringField(t, cfg, "TemporalUIAddress", "http://temporal.example:9090")
	assertConfigStringField(t, cfg, "ReportingTimezone", "America/Chicago")
	assertConfigStringField(t, cfg, "ProjectName", "Custom Scout")
}

func assertConfigStringField(t *testing.T, cfg Config, name, want string) {
	t.Helper()
	field := reflect.ValueOf(cfg).FieldByName(name)
	if !field.IsValid() {
		t.Errorf("Config is missing field %s", name)
		return
	}
	if got := field.String(); got != want {
		t.Errorf("Config.%s = %q, want %q", name, got, want)
	}
}

func TestLoad_NotifyAndWebhookKnobDefaults(t *testing.T) {
	t.Setenv("NOTIFY_WEBHOOK_URL", "")
	t.Setenv("NOTIFY_WEBHOOK_TOKEN", "")
	t.Setenv("NOTIFY_MAX_JOBS", "")
	t.Setenv("NOTIFY_CLAIM_TIMEOUT_SECONDS", "")

	cfg := Load()
	if cfg.NotifyWebhookURL != "" {
		t.Errorf("NOTIFY_WEBHOOK_URL default = %q, want empty (sample is not a code default)", cfg.NotifyWebhookURL)
	}
	if cfg.NotifyWebhookToken != "" {
		t.Errorf("NOTIFY_WEBHOOK_TOKEN default = %q, want empty", cfg.NotifyWebhookToken)
	}
	if cfg.NotificationsConfigured() {
		t.Error("empty webhook env must report notifications unconfigured")
	}
	if cfg.NotifyMaxJobs != 25 {
		t.Errorf("NOTIFY_MAX_JOBS default = %d, want 25", cfg.NotifyMaxJobs)
	}
	if cfg.NotifyClaimTimeoutSeconds != 900 {
		t.Errorf("NOTIFY_CLAIM_TIMEOUT_SECONDS default = %d, want 900", cfg.NotifyClaimTimeoutSeconds)
	}
	if cfg.HTTPTimeoutSeconds != 30 {
		t.Errorf("HTTP_TIMEOUT_SECONDS default = %d, want 30 (webhook client reuses this)", cfg.HTTPTimeoutSeconds)
	}
}

func TestLoad_NotifyAndWebhookKnobsFromEnv(t *testing.T) {
	t.Setenv("NOTIFY_WEBHOOK_URL", "https://hooks.example/api/webhook")
	t.Setenv("NOTIFY_WEBHOOK_TOKEN", "hook-token")
	t.Setenv("WEBHOOK_BASE", "https://legacy.example/ignored")
	t.Setenv("WEBHOOK_ID", "legacy-id")
	t.Setenv("PIPEDREAM_API_TOKEN", "legacy-token")
	t.Setenv("NOTIFY_MAX_JOBS", "10")
	t.Setenv("NOTIFY_CLAIM_TIMEOUT_SECONDS", "90")
	t.Setenv("HTTP_TIMEOUT_SECONDS", "45")

	cfg := Load()
	if cfg.NotifyWebhookURL != "https://hooks.example/api/webhook" {
		t.Errorf("NOTIFY_WEBHOOK_URL = %q, want https://hooks.example/api/webhook", cfg.NotifyWebhookURL)
	}
	if cfg.NotifyWebhookToken != "hook-token" {
		t.Errorf("NOTIFY_WEBHOOK_TOKEN = %q, want hook-token", cfg.NotifyWebhookToken)
	}
	if cfg.NotifyMaxJobs != 10 {
		t.Errorf("NOTIFY_MAX_JOBS = %d, want 10", cfg.NotifyMaxJobs)
	}
	if cfg.NotifyClaimTimeoutSeconds != 90 {
		t.Errorf("NOTIFY_CLAIM_TIMEOUT_SECONDS = %d, want 90", cfg.NotifyClaimTimeoutSeconds)
	}
	if cfg.HTTPTimeoutSeconds != 45 {
		t.Errorf("HTTP_TIMEOUT_SECONDS = %d, want 45", cfg.HTTPTimeoutSeconds)
	}
	if !cfg.NotificationsConfigured() {
		t.Error("NOTIFY_WEBHOOK_URL must report notifications configured")
	}
	if cfg.NotifyWebhookTarget() != "https://hooks.example/api/webhook" {
		t.Errorf("NotifyWebhookTarget = %q, want NOTIFY_WEBHOOK_URL", cfg.NotifyWebhookTarget())
	}
}

func TestNotificationsConfigured_RequiresURL(t *testing.T) {
	if (Config{}).NotificationsConfigured() {
		t.Error("missing NOTIFY_WEBHOOK_URL must be unconfigured")
	}
	if (Config{NotifyWebhookToken: "hook-token"}).NotificationsConfigured() {
		t.Error("token alone must be unconfigured")
	}
	if !(Config{NotifyWebhookURL: "  https://hooks.example/api/webhook  "}).NotificationsConfigured() {
		t.Error("trimmed NOTIFY_WEBHOOK_URL must be configured")
	}
}

func TestLoad_NotifyWebhookTokenStripsQuotes(t *testing.T) {
	t.Setenv("NOTIFY_WEBHOOK_TOKEN", `"quoted-token"`)
	cfg := Load()
	if cfg.NotifyWebhookToken != "quoted-token" {
		t.Errorf("quoted NOTIFY_WEBHOOK_TOKEN = %q, want quoted-token", cfg.NotifyWebhookToken)
	}
}

func TestNotifyWebhookTarget_IsTrimmedURL(t *testing.T) {
	cfg := Config{NotifyWebhookURL: "  https://hooks.example/api/webhook  "}
	if got := cfg.NotifyWebhookTarget(); got != "https://hooks.example/api/webhook" {
		t.Errorf("NotifyWebhookTarget = %q, want trimmed URL", got)
	}
}

func TestLoad_HTTPTimeoutAndScrapeBackoffDefaults(t *testing.T) {
	t.Setenv("HTTP_TIMEOUT_SECONDS", "")
	t.Setenv("SCRAPE_ERROR_BACKOFF_SECONDS", "")
	t.Setenv("LINKEDIN_RATE_LIMIT_BACKOFF_SECONDS", "")
	t.Setenv("SCRAPE_PERSIST_TIMEOUT_SECONDS", "")

	cfg := Load()
	if cfg.HTTPTimeoutSeconds != 30 {
		t.Errorf("HTTP_TIMEOUT_SECONDS default = %d, want 30", cfg.HTTPTimeoutSeconds)
	}
	if cfg.ScrapeErrorBackoffSeconds != 300 {
		t.Errorf("SCRAPE_ERROR_BACKOFF_SECONDS default = %d, want 300", cfg.ScrapeErrorBackoffSeconds)
	}
	if cfg.LinkedInRateLimitBackoffSeconds != 21600 {
		t.Errorf("LINKEDIN_RATE_LIMIT_BACKOFF_SECONDS default = %d, want 21600", cfg.LinkedInRateLimitBackoffSeconds)
	}
	if cfg.ScrapePersistTimeoutSeconds != 60 {
		t.Errorf("SCRAPE_PERSIST_TIMEOUT_SECONDS default = %d, want 60", cfg.ScrapePersistTimeoutSeconds)
	}
}

func TestLoad_HTTPTimeoutAndScrapeBackoffFromEnv(t *testing.T) {
	t.Setenv("HTTP_TIMEOUT_SECONDS", "45")
	t.Setenv("SCRAPE_ERROR_BACKOFF_SECONDS", "120")
	t.Setenv("SCRAPE_PERSIST_TIMEOUT_SECONDS", "90")

	cfg := Load()
	if cfg.HTTPTimeoutSeconds != 45 {
		t.Errorf("HTTP_TIMEOUT_SECONDS = %d, want 45", cfg.HTTPTimeoutSeconds)
	}
	if cfg.ScrapeErrorBackoffSeconds != 120 {
		t.Errorf("SCRAPE_ERROR_BACKOFF_SECONDS = %d, want 120", cfg.ScrapeErrorBackoffSeconds)
	}
	if cfg.ScrapePersistTimeoutSeconds != 90 {
		t.Errorf("SCRAPE_PERSIST_TIMEOUT_SECONDS = %d, want 90", cfg.ScrapePersistTimeoutSeconds)
	}
}

func TestLoad_LinkedInRateLimitBackoffFromEnv(t *testing.T) {
	t.Setenv("LINKEDIN_RATE_LIMIT_BACKOFF_SECONDS", "7200")
	cfg := Load()
	if cfg.LinkedInRateLimitBackoffSeconds != 7200 {
		t.Errorf("LINKEDIN_RATE_LIMIT_BACKOFF_SECONDS = %d, want 7200", cfg.LinkedInRateLimitBackoffSeconds)
	}
}

func TestLoad_ScheduleSecondsDefaults(t *testing.T) {
	t.Setenv("SCRAPE_SCHEDULE_SECONDS", "")
	t.Setenv("NOTIFY_CRON", "")

	cfg := Load()
	if cfg.ScrapeScheduleSeconds != 600 {
		t.Errorf("SCRAPE_SCHEDULE_SECONDS default = %d, want 600", cfg.ScrapeScheduleSeconds)
	}
	if cfg.NotifyCron != "39 7,17,20 * * *" {
		t.Errorf("NOTIFY_CRON default = %q, want 39 7,17,20 * * *", cfg.NotifyCron)
	}
}

func TestLoad_ScheduleSecondsFromEnv(t *testing.T) {
	t.Setenv("SCRAPE_SCHEDULE_SECONDS", "90")
	t.Setenv("NOTIFY_CRON", "15 8,18 * * *")

	cfg := Load()
	if cfg.ScrapeScheduleSeconds != 90 {
		t.Errorf("SCRAPE_SCHEDULE_SECONDS = %d, want 90", cfg.ScrapeScheduleSeconds)
	}
	if cfg.NotifyCron != "15 8,18 * * *" {
		t.Errorf("NOTIFY_CRON = %q, want 15 8,18 * * *", cfg.NotifyCron)
	}
}

func TestLoad_ScheduleSecondsFromProductEnv(t *testing.T) {
	t.Setenv("SCRAPE_SCHEDULE_SECONDS", "60*5")

	cfg := Load()
	if cfg.ScrapeScheduleSeconds != 300 {
		t.Errorf("SCRAPE_SCHEDULE_SECONDS 60*5 = %d, want 300 (must not fall back to 60)", cfg.ScrapeScheduleSeconds)
	}
}

func TestLoad_ScheduleSecondsInvalidProductUsesDefault(t *testing.T) {
	t.Setenv("SCRAPE_SCHEDULE_SECONDS", "60*")

	cfg := Load()
	if cfg.ScrapeScheduleSeconds != 600 {
		t.Errorf("invalid SCRAPE_SCHEDULE_SECONDS = %d, want default 600", cfg.ScrapeScheduleSeconds)
	}
}

func TestLoad_ApifyTokenAndBudget(t *testing.T) {
	t.Setenv("APIFY_API_TOKEN", "")
	t.Setenv("APIFY_MONTHLY_BUDGET_USD", "")
	cfg := Load()
	if cfg.ApifyAPIToken != "" {
		t.Errorf("empty APIFY_API_TOKEN = %q, want empty (boot must succeed)", cfg.ApifyAPIToken)
	}
	if cfg.ApifyMonthlyBudgetCents != DefaultApifyBudgetCents {
		t.Errorf("empty budget cents = %d, want default %d", cfg.ApifyMonthlyBudgetCents, DefaultApifyBudgetCents)
	}

	t.Setenv("APIFY_API_TOKEN", `"quoted-apify"`)
	t.Setenv("APIFY_MONTHLY_BUDGET_USD", "abc")
	cfg = Load()
	if cfg.ApifyAPIToken != "quoted-apify" {
		t.Errorf("quoted APIFY_API_TOKEN = %q, want quoted-apify", cfg.ApifyAPIToken)
	}
	if cfg.ApifyMonthlyBudgetCents != DefaultApifyBudgetCents {
		t.Errorf("unparsable budget cents = %d, want default %d", cfg.ApifyMonthlyBudgetCents, DefaultApifyBudgetCents)
	}

	t.Setenv("APIFY_MONTHLY_BUDGET_USD", "0")
	cfg = Load()
	if cfg.ApifyMonthlyBudgetCents != 0 {
		t.Errorf("parsed 0 budget cents = %d, want 0 (block all starts)", cfg.ApifyMonthlyBudgetCents)
	}

	t.Setenv("APIFY_MONTHLY_BUDGET_USD", "1.005")
	cfg = Load()
	if cfg.ApifyMonthlyBudgetCents != 101 {
		t.Errorf("1.005 half-up cents = %d, want 101", cfg.ApifyMonthlyBudgetCents)
	}

	t.Setenv("APIFY_USER_ID", "must-be-ignored")
	cfg = Load()
	if _, ok := any(cfg).(interface{ ApifyUserID() string }); ok {
		t.Error("Config must not load APIFY_USER_ID")
	}
	v := reflect.ValueOf(cfg)
	if v.FieldByName("ApifyUserID").IsValid() {
		t.Error("Config must not have ApifyUserID")
	}
}
