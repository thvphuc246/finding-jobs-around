package sync

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	stdsync "sync"
	"time"

	"github.com/thvphuc246/finding-jobs-around/internal/careers"
	"github.com/thvphuc246/finding-jobs-around/internal/closures"
	"github.com/thvphuc246/finding-jobs-around/internal/feeds"
	"github.com/thvphuc246/finding-jobs-around/internal/geocode"
	"github.com/thvphuc246/finding-jobs-around/internal/members"
	"github.com/thvphuc246/finding-jobs-around/internal/requirements"
	"github.com/thvphuc246/finding-jobs-around/internal/store"
	"github.com/thvphuc246/finding-jobs-around/internal/thehub"
)

const (
	careersRecheckAfter    = 7 * 24 * time.Hour
	hubAdsTimeout          = 20 * time.Minute
	requirementsWorkers    = 4
	requirementsTimeout    = 20 * time.Minute
	requirementsPerCompany = 50
)

type Report struct {
	Companies          int
	Locations          int
	NewlyInactive      int
	Closed             int
	Precise            int
	Approximate        int
	NotFound           int
	CSVOverrides       int
	DetectedFound      int
	DetectedNone       int
	DetectedBlocked    int
	Unreachable        int
	FeedsFound         int
	FeedsFailed        int
	JobsOpen           int
	OpenedToday        int
	ClosedToday        int
	DescriptionsFailed int
	RequirementsRead   int
	RequirementsFailed int
	HubCompanies       int
	HubSkipped         int
	HubFailed          bool
	HubJobsOpen        int
	HubAdsFailed       int
	ExpiredSessions    int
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
	Feeds        *feeds.Client
	Requirements *requirements.Reader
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
				if !store.IsRejectedData(err) {
					return report, err
				}
				report.HubFailed = true
				deps.Log.Warn("save thehub failed", "error", err)
			} else {
				report.NewlyInactive += hubInactive
				report.HubCompanies = len(hubCompanies)
				report.HubSkipped = hubSkipped
			}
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
	if err := deps.Store.ApplyCareersOverrides(ctx, applied, deps.Now); err != nil {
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
		if result.Status == careers.Found {
			careersURL = &result.URL
		}
		if err := deps.Store.SaveDetectedCareers(ctx, company.ID, careersURL, company.WebsiteURL, deps.Now); err != nil {
			if !store.IsRejectedData(err) {
				return report, err
			}
			report.Unreachable++
			deps.Log.Warn("save detected careers failed", "company_id", company.ID, "error", err)
			if err := deps.Store.SaveCareersFailure(ctx, company.ID, company.WebsiteURL, deps.Now); err != nil {
				return report, err
			}
			continue
		}
		switch result.Status {
		case careers.Found:
			report.DetectedFound++
		case careers.None:
			report.DetectedNone++
		case careers.Blocked:
			report.DetectedBlocked++
		}
	}

	pendingFeeds, err := deps.Store.PendingFeedDiscovery(ctx, deps.RecheckFeeds)
	if err != nil {
		return report, err
	}
	for _, company := range pendingFeeds {
		kind, feedURL, found, err := feeds.Discover(ctx, deps.Feeds, company.CareersURL)
		if err != nil {
			report.FeedsFailed++
			deps.Log.Warn("feed discovery failed", "company_id", company.ID, "careers_url", company.CareersURL, "error", err)
			if err := deps.Store.MarkCareersUnreachable(ctx, company.ID, deps.Now); err != nil {
				return report, err
			}
			continue
		}

		var feed *string
		kindName := ""
		if found {
			feed = &feedURL
			kindName = string(kind)
		}
		if err := deps.Store.SaveFeedDiscovery(ctx, company.ID, kindName, feed, company.CareersURL, deps.Now); err != nil {
			if !store.IsRejectedData(err) {
				return report, err
			}
			report.FeedsFailed++
			deps.Log.Warn("save feed discovery failed", "company_id", company.ID, "error", err)
			if err := deps.Store.MarkCareersUnreachable(ctx, company.ID, deps.Now); err != nil {
				return report, err
			}
			continue
		}
		if found {
			report.FeedsFound++
		}
	}

	feedCompanies, err := deps.Store.FeedCompanies(ctx)
	if err != nil {
		return report, err
	}
	for _, company := range feedCompanies {
		jobs, err := deps.Feeds.Fetch(ctx, feeds.Kind(company.Kind), company.FeedURL)
		if err != nil {
			report.FeedsFailed++
			deps.Log.Warn("feed fetch failed", "company_id", company.ID, "feed", company.FeedURL, "error", err)
			continue
		}

		if len(jobs) == feeds.MaxJobs {
			deps.Log.Warn("job limit reached", "company_id", company.ID)
		}

		stats, err := deps.Store.SaveJobs(ctx, company.ID, jobs, deps.Now)
		if err != nil {
			if !store.IsRejectedData(err) {
				return report, err
			}
			report.FeedsFailed++
			deps.Log.Warn("save jobs failed", "company_id", company.ID, "error", err)
			continue
		}
		report.JobsOpen += stats.Open
		report.OpenedToday += stats.Opened
		report.ClosedToday += stats.Closed
	}

	if deps.FetchHub != nil {
		if err := readHubAds(ctx, deps, &report); err != nil {
			return report, err
		}
	}

	undescribed, err := deps.Store.UndescribedJobs(ctx, string(feeds.SmartRecruiters))
	if err != nil {
		return report, err
	}
	for _, job := range undescribed {
		description, err := deps.Feeds.PageDescription(ctx, job.URL)
		if err != nil {
			report.DescriptionsFailed++
			deps.Log.Warn("read smartrecruiters page failed", "job_id", job.ID, "url", job.URL, "error", err)
			continue
		}
		if err := deps.Store.SaveDescription(ctx, job.ID, description); err != nil {
			if !store.IsRejectedData(err) {
				return report, err
			}
			report.DescriptionsFailed++
			deps.Log.Warn("save description failed", "job_id", job.ID, "error", err)
			continue
		}
	}

	if deps.Requirements == nil {
		deps.Log.Warn("requirements reader is not configured; skipping new ads")
		return report, nil
	}
	if err := readRequirements(ctx, deps, &report); err != nil {
		return report, err
	}

	return report, nil
}

func readHubAds(ctx context.Context, deps Deps, report *Report) error {
	adsCtx, cancel := context.WithTimeout(ctx, hubAdsTimeout)
	defer cancel()

	ads, err := deps.Feeds.HubAds(adsCtx)
	if err != nil {
		report.HubAdsFailed++
		deps.Log.Warn("fetch thehub ads failed", "error", err)
		return nil
	}

	keys := make([]string, 0, len(ads))
	for key := range ads {
		keys = append(keys, key)
	}
	companies, err := deps.Store.HubAdCompanies(ctx, keys)
	if err != nil {
		return err
	}
	for _, company := range companies {
		hubJobs, err := deps.Feeds.HubJobs(adsCtx, ads[company.Key])
		if err != nil {
			report.HubAdsFailed++
			deps.Log.Warn("fetch thehub jobs failed", "company_id", company.ID, "company_key", company.Key, "error", err)
			continue
		}
		stats, err := deps.Store.SaveJobs(ctx, company.ID, hubJobs, deps.Now)
		if err != nil {
			if !store.IsRejectedData(err) {
				return err
			}
			report.HubAdsFailed++
			deps.Log.Warn("save thehub jobs failed", "company_id", company.ID, "error", err)
			continue
		}
		report.JobsOpen += stats.Open
		report.OpenedToday += stats.Opened
		report.ClosedToday += stats.Closed
		report.HubJobsOpen += stats.Open
	}
	return nil
}

func readRequirements(ctx context.Context, deps Deps, report *Report) error {
	ads, err := deps.Store.UnreadAds(ctx, requirementsPerCompany)
	if err != nil {
		return err
	}
	if len(ads) == 0 {
		return nil
	}

	readCtx, cancel := context.WithTimeout(ctx, requirementsTimeout)
	defer cancel()

	var (
		mu          stdsync.Mutex
		dbErr       error
		accountOnce stdsync.Once
	)
	failDB := func(err error) {
		mu.Lock()
		if dbErr == nil {
			dbErr = err
		}
		mu.Unlock()
		cancel()
	}

	queue := make(chan store.UnreadAd)
	go func() {
		defer close(queue)
		for _, ad := range ads {
			select {
			case <-readCtx.Done():
				return
			case queue <- ad:
			}
		}
	}()

	var workers stdsync.WaitGroup
	for range requirementsWorkers {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for ad := range queue {
				if readCtx.Err() != nil {
					continue
				}
				found, err := deps.Requirements.Read(readCtx, ad.Company, ad.Title, ad.Description)
				if err != nil {
					if errors.Is(err, requirements.ErrAccount) {
						accountOnce.Do(func() {
							deps.Log.Warn("openrouter refused the account; stopping new ad reads", "error", err)
							mu.Lock()
							report.RequirementsFailed++
							mu.Unlock()
							cancel()
						})
						continue
					}
					if readCtx.Err() != nil {
						continue
					}
					mu.Lock()
					report.RequirementsFailed++
					mu.Unlock()
					deps.Log.Warn("read job ad requirements failed", "title", ad.Title, "error", err)
					continue
				}
				if err := deps.Store.SaveRequirements(ctx, ad.ContentHash, found, deps.Now); err != nil {
					failDB(err)
					continue
				}
				mu.Lock()
				report.RequirementsRead++
				mu.Unlock()
			}
		}()
	}
	workers.Wait()

	mu.Lock()
	defer mu.Unlock()
	return dbErr
}
