package db

import (
	"fmt"
	"strings"
	"time"
)

// JobSource enumerates supported job sites. Values are uppercase to match the
// Postgres enum type `jobsource`.
type JobSource string

const (
	SourceLinkedIn     JobSource = "LINKEDIN"
	SourceIndeed       JobSource = "INDEED"
	SourceDice         JobSource = "DICE"
	SourceFantastic    JobSource = "FANTASTIC"
	SourceZipRecruiter JobSource = "ZIPRECRUITER"
	SourceGlassdoor    JobSource = "GLASSDOOR"
)

// AllJobSources lists every valid source, used for validation messages.
func AllJobSources() []JobSource {
	return []JobSource{SourceLinkedIn, SourceIndeed, SourceDice, SourceFantastic, SourceZipRecruiter, SourceGlassdoor}
}

// ParseJobSource normalizes case and validates. The old Python app was
// inconsistent (one endpoint upper(), another lower()); here it is always
// uppercased to match the enum.
func ParseJobSource(s string) (JobSource, error) {
	switch JobSource(strings.ToUpper(strings.TrimSpace(s))) {
	case SourceLinkedIn:
		return SourceLinkedIn, nil
	case SourceIndeed:
		return SourceIndeed, nil
	case SourceDice:
		return SourceDice, nil
	case SourceFantastic:
		return SourceFantastic, nil
	case SourceZipRecruiter:
		return SourceZipRecruiter, nil
	case SourceGlassdoor:
		return SourceGlassdoor, nil
	default:
		return "", fmt.Errorf("invalid job source: %s (valid: %v)", s, AllJobSources())
	}
}

// Job mirrors the `jobs` table.
type Job struct {
	ID              int64      `json:"id"`
	JobSource       JobSource  `json:"job_source"`
	Title           string     `json:"title"`
	Company         string     `json:"company"`
	Description     *string    `json:"description"`
	Location        string     `json:"location"`
	Date            time.Time  `json:"date"`
	JobURL          string     `json:"job_url"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
	New             bool       `json:"new"`
	Duplicate       bool       `json:"duplicate"`
	Relevant        bool       `json:"relevant"`
	Promising       bool       `json:"promising"`
	Notified        bool       `json:"notified"`
	State           string     `json:"state"`
	RejectReason    *string    `json:"reject_reason"`
	IsRemote        bool       `json:"is_remote"`
	SearchContext   string     `json:"search_context"`
	SearchIntention string     `json:"search_intention"`
	DetailAttempts  int        `json:"detail_attempts"`
	StateChangedAt  time.Time  `json:"state_changed_at"`
	NotifiedAt      *time.Time `json:"notified_at"`
	NotifyClaimedAt *time.Time `json:"-"`
}

// Search intention values stamped from the scrape that first introduced a job.
const (
	SearchIntentionOnsite       = "onsite"
	SearchIntentionRemote       = "remote"
	SearchIntentionHybrid       = "hybrid"
	SearchIntentionRemoteHybrid = "remote_hybrid"
)

// SearchSettings mirrors the universal `search_settings` table.
type SearchSettings struct {
	ID                   int       `json:"id"`
	DescIncludeWords     []string  `json:"desc_include_words"`
	DescExcludeWords     []string  `json:"desc_exclude_words"`
	TitleInclude         []string  `json:"title_include"`
	TitleExclude         []string  `json:"title_exclude"`
	CompanyExclude       []string  `json:"company_exclude"`
	OnsiteKeywords       []string  `json:"onsite_keywords"`
	RemoteKeywords       []string  `json:"remote_keywords"`
	HybridKeywords       []string  `json:"hybrid_keywords"`
	NotificationsEnabled bool      `json:"notifications_enabled"`
	CreatedAt            time.Time `json:"created_at"`
	UpdatedAt            time.Time `json:"updated_at"`
}

// ScraperSettings mirrors the per-source `scraper_settings` table.
type ScraperSettings struct {
	ID                    int                 `json:"id"`
	JobSource             JobSource           `json:"job_source"`
	SearchQueries         []map[string]string `json:"search_queries"`
	GlobalSearches        []string            `json:"global_searches"`
	TimespanCode          string              `json:"timespan_code"`
	PagesToScrape         int                 `json:"pages_to_scrape"`
	Rounds                int                 `json:"rounds"`
	Enabled               bool                `json:"enabled"`
	ScrapeIntervalSeconds int                 `json:"scrape_interval_seconds"`
	ProviderOptions       map[string]any      `json:"provider_options"`
	LastScrapedAt         *time.Time          `json:"last_scraped_at"`
	NextEligibleAt        *time.Time          `json:"next_eligible_at"`
	CreatedAt             time.Time           `json:"created_at"`
	UpdatedAt             time.Time           `json:"updated_at"`
}

// IndeedProviderOptions is the typed view of Indeed provider_options JSON.
type IndeedProviderOptions struct {
	Country            string `json:"country"`
	JobType            string `json:"jobType"`
	FromDays           string `json:"fromDays"`
	MaxRows            int    `json:"maxRows"`
	EnableUniqueJobs   bool   `json:"enableUniqueJobs"`
	IncludeSimilarJobs bool   `json:"includeSimilarJobs"`
}

// IndeedAllowedRadii is the actor radius whitelist in miles.
var IndeedAllowedRadii = []string{"0", "5", "10", "15", "25", "35", "50", "100"}

// ValidIndeedRadius reports whether radius is an allowed Indeed mile value.
func ValidIndeedRadius(radius string) bool {
	radius = strings.TrimSpace(radius)
	for _, allowed := range IndeedAllowedRadii {
		if radius == allowed {
			return true
		}
	}
	return false
}

// FantasticWorkArrangements is the actor whitelist for aiWorkArrangementFilter.
var FantasticWorkArrangements = []string{"On-site", "Hybrid", "Remote OK", "Remote Solely"}

// FantasticEmploymentTypes is the actor whitelist for aiEmploymentTypeFilter.
var FantasticEmploymentTypes = []string{
	"FULL_TIME", "PART_TIME", "CONTRACTOR", "TEMPORARY",
	"INTERN", "VOLUNTEER", "PER_DIEM", "OTHER",
}

const (
	FantasticMinLimit   = 200
	FantasticMaxLimit   = 10000
	FantasticMaxQueries = 10
)

// FantasticQuery is one Career Site Job Listing Feed actor query.
type FantasticQuery struct {
	TitleSearch             []string `json:"titleSearch"`
	TitleExclusionSearch    []string `json:"titleExclusionSearch"`
	LocationSearch          []string `json:"locationSearch"`
	LocationExclusionSearch []string `json:"locationExclusionSearch"`
	AIWorkArrangementFilter []string `json:"aiWorkArrangementFilter"`
	AIEmploymentTypeFilter  []string `json:"aiEmploymentTypeFilter"`
	Limit                   int      `json:"limit"`
}

// FantasticProviderOptions is the typed view of Fantastic provider_options JSON.
type FantasticProviderOptions struct {
	Queries []FantasticQuery `json:"queries"`
}

// ValidFantasticWorkArrangement reports whether value is an allowed actor work arrangement.
func ValidFantasticWorkArrangement(value string) bool {
	value = strings.TrimSpace(value)
	for _, allowed := range FantasticWorkArrangements {
		if value == allowed {
			return true
		}
	}
	return false
}

// ValidFantasticEmploymentType reports whether value is an allowed actor employment type.
func ValidFantasticEmploymentType(value string) bool {
	value = strings.TrimSpace(value)
	for _, allowed := range FantasticEmploymentTypes {
		if value == allowed {
			return true
		}
	}
	return false
}

// ZipRecruiterProviderOptions is the typed view of ZipRecruiter provider_options JSON.
type ZipRecruiterProviderOptions struct {
	JobType        string `json:"jobType"`
	PostedWithin   string `json:"postedWithin"`
	MaxItems       int    `json:"maxItems"`
	IncludeDetails bool   `json:"includeDetails"`
	Sort           string `json:"sort"`
}

// ZipRecruiterAllowedRadii is the actor radius whitelist in miles.
var ZipRecruiterAllowedRadii = []string{"5", "10", "25", "50", "100"}

// ZipRecruiterJobTypes is the actor whitelist for jobType.
var ZipRecruiterJobTypes = []string{"full_time", "part_time", "contract", "internship", "temporary"}

// ZipRecruiterPostedWithin is the actor whitelist for postedWithin.
var ZipRecruiterPostedWithin = []string{"anytime", "today", "3days", "week", "2weeks", "month"}

// ZipRecruiterSorts is the actor whitelist for sort.
var ZipRecruiterSorts = []string{"relevance", "date", "distance", "salary"}

const (
	ZipRecruiterMinItems = 1
	ZipRecruiterMaxItems = 5000
	ZipRecruiterMaxPages = 50
)

// ValidZipRecruiterRadius reports whether radius is an allowed ZipRecruiter mile value.
func ValidZipRecruiterRadius(radius string) bool {
	return zipRecruiterAllowed(radius, ZipRecruiterAllowedRadii)
}

// ValidZipRecruiterJobType reports whether value is an allowed actor job type.
func ValidZipRecruiterJobType(value string) bool {
	return zipRecruiterAllowed(value, ZipRecruiterJobTypes)
}

// ValidZipRecruiterPostedWithin reports whether value is an allowed actor date filter.
func ValidZipRecruiterPostedWithin(value string) bool {
	return zipRecruiterAllowed(value, ZipRecruiterPostedWithin)
}

// ValidZipRecruiterSort reports whether value is an allowed actor sort.
func ValidZipRecruiterSort(value string) bool {
	return zipRecruiterAllowed(value, ZipRecruiterSorts)
}

// GlassdoorProviderOptions is the typed view of Glassdoor provider_options JSON.
type GlassdoorProviderOptions struct {
	DaysOld int    `json:"daysOld"`
	Limit   int    `json:"limit"`
	SortBy  string `json:"sortBy"`
}

// GlassdoorAllowedRadii is the actor radius whitelist in miles.
var GlassdoorAllowedRadii = []string{"0", "5", "10", "15", "25", "50", "100"}

// GlassdoorSorts is the actor whitelist for sortBy.
var GlassdoorSorts = []string{"relevant_desc", "date_desc"}

const (
	GlassdoorMinDays  = 1
	GlassdoorMaxDays  = 30
	GlassdoorMinLimit = 1
	GlassdoorMaxLimit = 1000
)

// ValidGlassdoorRadius reports whether radius is an allowed Glassdoor mile value.
func ValidGlassdoorRadius(radius string) bool {
	return zipRecruiterAllowed(radius, GlassdoorAllowedRadii)
}

// ValidGlassdoorSort reports whether value is an allowed actor sort.
func ValidGlassdoorSort(value string) bool {
	return zipRecruiterAllowed(value, GlassdoorSorts)
}

func zipRecruiterAllowed(value string, allowed []string) bool {
	value = strings.TrimSpace(value)
	for _, item := range allowed {
		if value == item {
			return true
		}
	}
	return false
}
