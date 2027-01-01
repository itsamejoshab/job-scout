package config

import (
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
)

// Config is the single source of truth for runtime configuration.
// Everything is sourced from the environment with sensible defaults so the
// DB credentials live in exactly one place (unlike the old Python app which
// hardcoded them in three).
type Config struct {
	PostgresUser     string
	PostgresPassword string
	PostgresHost     string
	PostgresPort     string
	PostgresDB       string

	TemporalAddress   string
	TemporalUIAddress string
	ReportingTimezone string

	APIPort     string
	ProjectName string
	Version     string
	LogLevel    string
	Debug       bool

	NotifyWebhookURL   string
	NotifyWebhookToken string

	HTTPTimeoutSeconds              int
	ScrapePersistTimeoutSeconds     int
	ScrapeErrorBackoffSeconds       int
	LinkedInRateLimitBackoffSeconds int
	NotifyMaxJobs                   int
	NotifyClaimTimeoutSeconds       int
	ScrapeScheduleSeconds           int
	NotifyCron                      string

	ApifyAPIToken           string
	ApifyMonthlyBudgetCents int
}

const DefaultApifyBudgetCents = 100

// ParseUSDToCents reads a decimal USD amount into integer cents using half-up rounding.
// Invalid text returns ok=false.
func ParseUSDToCents(raw string) (int, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, false
	}
	neg := false
	if strings.HasPrefix(s, "-") {
		neg = true
		s = s[1:]
	} else if strings.HasPrefix(s, "+") {
		s = s[1:]
	}
	if s == "" {
		return 0, false
	}
	dollars, frac, hasDot := strings.Cut(s, ".")
	if strings.Contains(frac, ".") {
		return 0, false
	}
	if dollars == "" {
		if !hasDot {
			return 0, false
		}
		dollars = "0"
	}
	if !allDigits(dollars) {
		return 0, false
	}
	d, err := strconv.Atoi(dollars)
	if err != nil {
		return 0, false
	}
	fracDigits := frac
	if hasDot && !allDigits(fracDigits) {
		return 0, false
	}
	for len(fracDigits) < 3 {
		fracDigits += "0"
	}
	centsPart, err := strconv.Atoi(fracDigits[:2])
	if err != nil {
		return 0, false
	}
	cents := d*100 + centsPart
	if fracDigits[2] >= '5' {
		cents++
	}
	if neg {
		cents = -cents
	}
	return cents, true
}

func allDigits(s string) bool {
	if s == "" {
		return true
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func parseApifyBudgetCents() int {
	v := strings.TrimSpace(os.Getenv("APIFY_MONTHLY_BUDGET_USD"))
	cents, ok := ParseUSDToCents(trimEnvQuotes(v))
	if !ok {
		return DefaultApifyBudgetCents
	}
	return cents
}

// NotifyWebhookTarget is NOTIFY_WEBHOOK_URL with surrounding space removed.
func (c Config) NotifyWebhookTarget() string {
	return strings.TrimSpace(c.NotifyWebhookURL)
}

// NotificationsConfigured is true when NOTIFY_WEBHOOK_URL is set.
// NOTIFY_WEBHOOK_TOKEN stays optional.
func (c Config) NotificationsConfigured() bool {
	return c.NotifyWebhookTarget() != ""
}

const TaskQueue = "main-task-queue"

// Provider scrape activities run on dedicated queues so each family stays
// single-flight (Apify budget accounting cannot see a sibling still RUNNING).
const (
	ApifyScrapeTaskQueue    = "apify-scrape"
	LinkedInScrapeTaskQueue = "linkedin-scrape"
)

func trimEnvQuotes(v string) string {
	if len(v) >= 2 {
		if (v[0] == '"' && v[len(v)-1] == '"') || (v[0] == '\'' && v[len(v)-1] == '\'') {
			return v[1 : len(v)-1]
		}
	}
	return v
}

func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func getenvInt(key string, def int) int {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	n, ok := parseIntExpr(v)
	if !ok || n <= 0 {
		return def
	}
	return n
}

func getenvIntAllowZero(key string, def int) int {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	n, ok := parseIntExpr(v)
	if !ok || n < 0 {
		return def
	}
	return n
}

func getenvBoolFlag(key string) bool {
	return strings.TrimSpace(os.Getenv(key)) == "1"
}

// parseIntExpr reads a decimal integer or a product of positive integers
// such as 60*5 or 60 * 5. Invalid text is not an error here: callers use
// the configured default.
func parseIntExpr(v string) (int, bool) {
	v = strings.TrimSpace(v)
	if v == "" {
		return 0, false
	}
	if !strings.Contains(v, "*") {
		n, err := strconv.Atoi(v)
		if err != nil {
			return 0, false
		}
		return n, true
	}
	product := 1
	for _, part := range strings.Split(v, "*") {
		n, err := strconv.Atoi(strings.TrimSpace(part))
		if err != nil || n <= 0 {
			return 0, false
		}
		if product > math.MaxInt/n {
			return 0, false
		}
		product *= n
	}
	return product, true
}

func Load() Config {
	cfg := Config{
		PostgresUser:                    getenv("POSTGRES_USER", "default_user"),
		PostgresPassword:                getenv("POSTGRES_PASSWORD", "default_pass"),
		PostgresHost:                    getenv("POSTGRES_HOST", "postgres"),
		PostgresPort:                    getenv("POSTGRES_PORT", "5432"),
		PostgresDB:                      getenv("POSTGRES_DB", "jobdb"),
		TemporalAddress:                 getenv("TEMPORAL_ADDRESS", "temporal:7233"),
		TemporalUIAddress:               getenv("TEMPORAL_UI_ADDRESS", "http://localhost:8082"),
		ReportingTimezone:               getenv("REPORTING_TIMEZONE", "America/New_York"),
		APIPort:                         getenv("API_PORT", "8000"),
		ProjectName:                     getenv("PROJECT_NAME", "JobScout"),
		Version:                         getenv("VERSION", "1.0.0"),
		LogLevel:                        getenv("LOG_LEVEL", "INFO"),
		Debug:                           getenvBoolFlag("DEBUG"),
		NotifyWebhookURL:                strings.TrimSpace(getenv("NOTIFY_WEBHOOK_URL", "")),
		NotifyWebhookToken:              trimEnvQuotes(getenv("NOTIFY_WEBHOOK_TOKEN", "")),
		HTTPTimeoutSeconds:              getenvInt("HTTP_TIMEOUT_SECONDS", 30),
		ScrapePersistTimeoutSeconds:     getenvInt("SCRAPE_PERSIST_TIMEOUT_SECONDS", 60),
		ScrapeErrorBackoffSeconds:       getenvInt("SCRAPE_ERROR_BACKOFF_SECONDS", 300),
		LinkedInRateLimitBackoffSeconds: getenvInt("LINKEDIN_RATE_LIMIT_BACKOFF_SECONDS", 21600),
		NotifyMaxJobs:                   getenvInt("NOTIFY_MAX_JOBS", 25),
		NotifyClaimTimeoutSeconds:       getenvIntAllowZero("NOTIFY_CLAIM_TIMEOUT_SECONDS", 900),
		ScrapeScheduleSeconds:           getenvInt("SCRAPE_SCHEDULE_SECONDS", 600),
		NotifyCron:                      getenv("NOTIFY_CRON", "39 7,17,20 * * *"),
		ApifyAPIToken:                   trimEnvQuotes(getenv("APIFY_API_TOKEN", "")),
		ApifyMonthlyBudgetCents:         parseApifyBudgetCents(),
	}
	return cfg
}

// DatabaseURL returns a pgx/stdlib compatible DSN.
func (c Config) DatabaseURL() string {
	return fmt.Sprintf(
		"postgres://%s:%s@%s:%s/%s?sslmode=disable",
		c.PostgresUser, c.PostgresPassword, c.PostgresHost, c.PostgresPort, c.PostgresDB,
	)
}

// RedactedDatabaseURL returns host/db only, for the /config endpoint.
func (c Config) RedactedDatabaseURL() string {
	return fmt.Sprintf("%s:%s/%s", c.PostgresHost, c.PostgresPort, c.PostgresDB)
}
