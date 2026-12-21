package sync

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/thvphuc246/finding-jobs-around/internal/careers"
	"github.com/thvphuc246/finding-jobs-around/internal/closures"
	"github.com/thvphuc246/finding-jobs-around/internal/geocode"
	"github.com/thvphuc246/finding-jobs-around/internal/members"
	"github.com/thvphuc246/finding-jobs-around/internal/recruitee"
	"github.com/thvphuc246/finding-jobs-around/internal/store"
	"github.com/thvphuc246/finding-jobs-around/internal/teamtailor"
	"github.com/thvphuc246/finding-jobs-around/internal/thehub"
)

const careersRecheckAfter = 7 * 24 * time.Hour

type Report struct {
	Companies       int
	Locations       int
	NewlyInactive   int
	Closed          int
	Precise         int
	Approximate     int
	NotFound        int
	CSVOverrides    int
	DetectedFound   int
	DetectedNone    int
	DetectedBlocked int
	Unreachable     int
	FeedsFound      int
	FeedsFailed     int
	JobsOpen        int
	OpenedToday     int
	ClosedToday     int
	HubCompanies    int
	HubSkipped      int
	HubFailed       bool
	ExpiredSessions int
}

type Geocoder interface {
	Locate(ctx context.Context, street, postalCode, city string) (geocode.Point, bool, error)
}

type Deps struct {
	Store        *store.Store
	Fetch        func(ctx context.Context) ([]members.Row, error)
	FetchHub     func(ctx context.Context) ([]thehub.Company, int, error)
	Geocoder     Geocoder
	Careers      *careers.Client
	CareersPath  string
	ClosuresPath string
	Teamtailor   *teamtailor.Client
	Recruitee    *recruitee.Client
	RecheckFeeds bool
	Now          time.Time
	Log          *slog.Logger
}

func Run(ctx context.Context, deps Deps) (Report, error) {
	var report Report

	careersPath := deps.CareersPath
	if careersPath == "" {
		careersPath = "careers.csv"
	}
	overrides, err := careers.Load(careersPath)
	if err != nil {
		return report, err
	}

	closuresPath := deps.ClosuresPath
	if closuresPath == "" {
		closuresPath = "closed.csv"
	}
	closureList, err := closures.Load(closuresPath)
	if err != nil {
		return report, err
	}

	if err := deps.Store.InitSchema(ctx); err != nil {
		return report, err
	}

	closedOn := make(map[string]time.Time, len(closureList))
	for key, closure := range closureList {
		closedOn[key] = closure.ClosedOn
	}
	newlyClosed, unknownKeys, err := deps.Store.ApplyClosures(ctx, closedOn, deps.Now)
	if err != nil {
		return report, err
	}
	report.Closed = newlyClosed
	for _, key := range unknownKeys {
		deps.Log.Warn("closure for unknown company", "company_key", key)
	}

	expiredSessions, err := deps.Store.DeleteExpiredSessions(ctx, deps.Now)
	if err != nil {
		return report, err
	}
	report.ExpiredSessions = expiredSessions

	if _, err := deps.Store.DeleteOldLoginFailures(ctx, deps.Now.Add(-24*time.Hour)); err != nil {
		return report, err
	}

	rows, err := deps.Fetch(ctx)
	if err != nil {
		return report, fmt.Errorf("fetch member list: %w", err)
	}

	companies := members.Group(rows)
	report.Companies = len(companies)
	for _, company := range companies {
		report.Locations += len(company.Locations)
	}

	inactive, err := deps.Store.SaveMembers(ctx, companies, deps.Now)
	if err != nil {
		return report, err
	}
	report.NewlyInactive = inactive

	if deps.FetchHub != nil {
		hubCompanies, hubSkipped, err := deps.FetchHub(ctx)
		if err != nil {
			report.HubFailed = true
			deps.Log.Warn("fetch thehub failed", "error", err)
		} else {
			hubInactive, err := deps.Store.SaveHub(ctx, hubCompanies, deps.Now)
			if err != nil {
				return report, err
			}
			report.NewlyInactive += hubInactive
			report.HubCompanies = len(hubCompanies)
			report.HubSkipped = hubSkipped
		}
	}

	pending, err := deps.Store.PendingGeocode(ctx)
	if err != nil {
		return report, err
	}

	for _, location := range pending {
		point, approximate, err := deps.Geocoder.Locate(ctx, location.Street, location.PostalCode, location.City)
		switch {
		case errors.Is(err, geocode.ErrNotFound):
			if err := deps.Store.SaveGeocode(ctx, location.ID, nil, false, location.AddressKey()); err != nil {
				return report, err
			}
			report.NotFound++
			deps.Log.Warn("location not found", "id", location.ID, "address", location.AddressKey())
		case err != nil:
			return report, fmt.Errorf("geocode location %d: %w", location.ID, err)
		case approximate:
			if err := deps.Store.SaveGeocode(ctx, location.ID, &point, true, location.AddressKey()); err != nil {
				return report, err
			}
			report.Approximate++
		default:
			if err := deps.Store.SaveGeocode(ctx, location.ID, &point, false, location.AddressKey()); err != nil {
				return report, err
			}
			report.Precise++
		}
	}

	known, err := deps.Store.CompanyKeys(ctx)
	if err != nil {
		return report, err
	}
	applied := make(map[int64]careers.Override, len(overrides))
	for key, override := range overrides {
		id, ok := known[key]
		if !ok {
			deps.Log.Warn("careers override for unknown company", "company_key", key)
			continue
		}
		applied[id] = override
	}
	report.CSVOverrides = len(applied)
	if err := deps.Store.ApplyCareersOverrides(ctx, applied); err != nil {
		return report, err
	}

	pendingCareers, err := deps.Store.PendingCareers(ctx, deps.Now.Add(-careersRecheckAfter))
	if err != nil {
		return report, err
	}
	for _, company := range pendingCareers {
		result, err := careers.Detect(ctx, deps.Careers, company.WebsiteURL)
		if err != nil {
			report.Unreachable++
			deps.Log.Warn("careers detection failed", "company_id", company.ID, "website", company.WebsiteURL, "error", err)
			if err := deps.Store.SaveCareersFailure(ctx, company.ID, company.WebsiteURL, deps.Now); err != nil {
				return report, err
			}
			continue
		}

		var careersURL *string
		switch result.Status {
		case careers.Found:
			careersURL = &result.URL
			report.DetectedFound++
		case careers.None:
			report.DetectedNone++
		case careers.Blocked:
			report.DetectedBlocked++
		}
		if err := deps.Store.SaveDetectedCareers(ctx, company.ID, careersURL, company.WebsiteURL, deps.Now); err != nil {
			return report, err
		}
	}

	pendingFeeds, err := deps.Store.PendingFeedDiscovery(ctx, deps.RecheckFeeds)
	if err != nil {
		return report, err
	}
	for _, company := range pendingFeeds {
		if recruiteeFeed, ok := recruitee.FeedURL(company.CareersURL); ok {
			if err := deps.Store.SaveFeedDiscovery(ctx, company.ID, nil, &recruiteeFeed, company.CareersURL, deps.Now); err != nil {
				return report, err
			}
			report.FeedsFound++
			continue
		}

		feedURL, found, err := teamtailor.Discover(ctx, deps.Teamtailor, company.CareersURL)
		if err != nil {
			report.FeedsFailed++
			deps.Log.Warn("feed discovery failed", "company_id", company.ID, "careers_url", company.CareersURL, "error", err)
			if err := deps.Store.MarkCareersUnreachable(ctx, company.ID, deps.Now); err != nil {
				return report, err
			}
			continue
		}

		var feed *string
		if found {
			feed = &feedURL
			report.FeedsFound++
		}
		if err := deps.Store.SaveFeedDiscovery(ctx, company.ID, feed, nil, company.CareersURL, deps.Now); err != nil {
			return report, err
		}
	}

	feedCompanies, err := deps.Store.FeedCompanies(ctx)
	if err != nil {
		return report, err
	}
	for _, company := range feedCompanies {
		fetch := deps.Teamtailor.Fetch
		if company.Recruitee {
			fetch = deps.Recruitee.Fetch
		}
		jobs, err := fetch(ctx, company.FeedURL)
		if err != nil {
			report.FeedsFailed++
			deps.Log.Warn("feed fetch failed", "company_id", company.ID, "feed", company.FeedURL, "error", err)
			continue
		}

		stats, err := deps.Store.SaveJobs(ctx, company.ID, jobs, deps.Now)
		if err != nil {
			return report, err
		}
		report.JobsOpen += stats.Open
		report.OpenedToday += stats.Opened
		report.ClosedToday += stats.Closed
	}

	return report, nil
}
