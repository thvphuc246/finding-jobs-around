package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/thvphuc246/finding-jobs-around/internal/careers"
	"github.com/thvphuc246/finding-jobs-around/internal/feeds"
	"github.com/thvphuc246/finding-jobs-around/internal/geocode"
	"github.com/thvphuc246/finding-jobs-around/internal/members"
	"github.com/thvphuc246/finding-jobs-around/internal/requirements"
	"github.com/thvphuc246/finding-jobs-around/internal/store"
	syncpkg "github.com/thvphuc246/finding-jobs-around/internal/sync"
	"github.com/thvphuc246/finding-jobs-around/internal/thehub"
	"github.com/thvphuc246/finding-jobs-around/internal/useragent"
)

const (
	memberListURL = "https://teknologiateollisuus.fi/jasenille/wp-admin/admin-ajax.php?action=em_member_feed&association_numbers=388&industries[]=390"
	theHubURL     = "https://thehub.io/api/companiesProper?industries[]=itsoftware&countryCodes[]=FI"
	geocodingURL  = "https://api.digitransit.fi/geocoding/v1/search"
	careersPath   = "careers.csv"
	httpTimeout   = 30 * time.Second
	requestDelay  = time.Second
)

func main() {
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	if err := run(log); err != nil {
		log.Error("sync failed", "error", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		return fmt.Errorf("DATABASE_URL is not set")
	}
	apiKey := os.Getenv("DIGITRANSIT_API_KEY")
	if apiKey == "" {
		return fmt.Errorf("DIGITRANSIT_API_KEY is not set")
	}

	ctx := context.Background()
	db, err := store.Connect(ctx, databaseURL)
	if err != nil {
		return err
	}
	defer db.Close()

	httpClient := useragent.PublicClient(httpTimeout)
	geocoder := &geocode.Client{
		BaseURL: geocodingURL,
		Key:     apiKey,
		HTTP:    httpClient,
		Delay:   requestDelay,
	}
	careersClient := &careers.Client{
		HTTP:  httpClient,
		Delay: requestDelay,
	}
	feedClient := &feeds.Client{
		HTTP:  httpClient,
		Delay: requestDelay,
	}

	var requirementsReader *requirements.Reader
	if key := os.Getenv("OPENROUTER_API_KEY"); key != "" {
		model := os.Getenv("OPENROUTER_MODEL")
		if model == "" {
			model = requirements.DefaultModel
		}
		requirementsReader = &requirements.Reader{
			HTTP:       &http.Client{Timeout: 90 * time.Second},
			BaseURL:    "https://openrouter.ai/api/v1",
			Key:        key,
			Model:      model,
			RetryDelay: 5 * time.Second,
		}
	}

	report, err := syncpkg.Run(ctx, syncpkg.Deps{
		Store: db,
		Fetch: func(ctx context.Context) ([]members.Row, error) {
			return members.Fetch(ctx, httpClient, memberListURL)
		},
		FetchHub: func(ctx context.Context) ([]thehub.Company, int, error) {
			return thehub.Fetch(ctx, &useragent.Fetcher{HTTP: httpClient, Delay: requestDelay}, theHubURL)
		},
		Geocoder:     geocoder,
		Careers:      careersClient,
		CareersPath:  careersPath,
		Feeds:        feedClient,
		Requirements: requirementsReader,
		RecheckFeeds: os.Getenv("RECHECK_FEEDS") == "true",
		Now:          time.Now(),
		Log:          log,
	})
	if err != nil {
		return err
	}

	log.Info("sync finished",
		"companies", report.Companies,
		"locations", report.Locations,
		"newly_inactive", report.NewlyInactive,
		"closed", report.Closed,
		"precise", report.Precise,
		"approximate", report.Approximate,
		"not_found", report.NotFound,
		"csv_overrides", report.CSVOverrides,
		"detected_found", report.DetectedFound,
		"detected_none", report.DetectedNone,
		"detected_blocked", report.DetectedBlocked,
		"unreachable", report.Unreachable,
		"feeds_found", report.FeedsFound,
		"feeds_failed", report.FeedsFailed,
		"jobs_open", report.JobsOpen,
		"opened_today", report.OpenedToday,
		"closed_today", report.ClosedToday,
		"descriptions_failed", report.DescriptionsFailed,
		"requirements_read", report.RequirementsRead,
		"requirements_failed", report.RequirementsFailed,
		"hub_companies", report.HubCompanies,
		"hub_skipped", report.HubSkipped,
		"hub_failed", report.HubFailed,
		"hub_jobs_open", report.HubJobsOpen,
		"hub_ads_failed", report.HubAdsFailed,
		"expired_sessions", report.ExpiredSessions,
	)
	return nil
}
