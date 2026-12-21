package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/thvphuc246/finding-jobs-around/internal/careers"
	"github.com/thvphuc246/finding-jobs-around/internal/geocode"
	"github.com/thvphuc246/finding-jobs-around/internal/members"
	"github.com/thvphuc246/finding-jobs-around/internal/recruitee"
	"github.com/thvphuc246/finding-jobs-around/internal/store"
	syncpkg "github.com/thvphuc246/finding-jobs-around/internal/sync"
	"github.com/thvphuc246/finding-jobs-around/internal/teamtailor"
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
	teamtailorClient := &teamtailor.Client{
		HTTP:  httpClient,
		Delay: requestDelay,
	}
	recruiteeClient := &recruitee.Client{
		HTTP:  httpClient,
		Delay: requestDelay,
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
		Teamtailor:   teamtailorClient,
		Recruitee:    recruiteeClient,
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
		"hub_companies", report.HubCompanies,
		"hub_skipped", report.HubSkipped,
		"hub_failed", report.HubFailed,
		"expired_sessions", report.ExpiredSessions,
	)
	return nil
}
