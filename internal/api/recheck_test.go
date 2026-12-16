package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/thvphuc246/finding-jobs-around/internal/geocode"
	"github.com/thvphuc246/finding-jobs-around/internal/members"
	"github.com/thvphuc246/finding-jobs-around/internal/store"
	"github.com/thvphuc246/finding-jobs-around/internal/teamtailor"
	"github.com/thvphuc246/finding-jobs-around/internal/thehub"
	"github.com/thvphuc246/finding-jobs-around/internal/useragent"
)

const recheckFeed = `<?xml version="1.0"?><rss version="2.0" xmlns:tt="https://teamtailor.com/locations"><channel><item><title>Engineer</title><link>https://ready.example/jobs/engineer</link><guid>recheck-job</guid><pubDate>Tue, 24 Nov 2026 10:00:00 +0200</pubDate><remoteStatus></remoteStatus><tt:locations><tt:location><tt:name>Helsinki</tt:name><tt:city>HELSINKI</tt:city><tt:country>Finland</tt:country></tt:location></tt:locations></item></channel></rss>`

func TestHandlerRecheck(t *testing.T) {
	db, conn := testDatabase(t)
	feedSite := newRecheckSite(t)
	missingSite := newRecheckSite(t)
	missingSite.setFeedStatus(http.StatusNotFound)
	brokenSite := newRecheckSite(t)
	brokenSite.setCareersStatus(http.StatusInternalServerError)
	seedRecheckCompanies(t, db, feedSite, missingSite, brokenSite)

	now := fixedNow
	handler := Handler(db, localFeeds(), func() time.Time { return now })

	t.Run("eligible company finds jobs", func(t *testing.T) {
		recorder := postRecheck(t, handler, "50")
		if recorder.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200; body %s", recorder.Code, recorder.Body.String())
		}
		if got := recorder.Header().Get("Cache-Control"); got != "" {
			t.Errorf("Cache-Control = %q, want empty", got)
		}

		response := decodeLocations(t, recorder)
		if len(response.Locations) != 1 {
			t.Fatalf("locations = %d, want 1", len(response.Locations))
		}
		location := response.Locations[0]
		if location.ID != 500 || location.CompanyID != 50 {
			t.Errorf("location = %d of company %d, want 500 of company 50", location.ID, location.CompanyID)
		}
		if location.Status != StatusHiring {
			t.Errorf("status = %q, want %q", location.Status, StatusHiring)
		}
		if len(location.Jobs) != 1 || location.Jobs[0].Title != "Engineer" {
			t.Errorf("jobs = %+v, want the feed's Engineer job", location.Jobs)
		}
	})

	t.Run("company without a feed stays recheckable", func(t *testing.T) {
		recorder := postRecheck(t, handler, "51")
		if recorder.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200; body %s", recorder.Code, recorder.Body.String())
		}
		response := decodeLocations(t, recorder)
		if len(response.Locations) != 1 || response.Locations[0].Status != StatusNoOpenings {
			t.Fatalf("locations = %+v, want one no openings location", response.Locations)
		}
		if response.Locations[0].HasFeed {
			t.Error("location hasFeed is true, want false")
		}

		recorder = postRecheck(t, handler, "51")
		if recorder.Code != http.StatusTooManyRequests {
			t.Fatalf("status = %d, want 429; body %s", recorder.Code, recorder.Body.String())
		}
		if got := recorder.Header().Get("Retry-After"); got != "3600" {
			t.Errorf("Retry-After = %q, want 3600", got)
		}
		assertError(t, recorder, "checked recently")

		now = fixedNow.Add(61 * time.Minute)
		recorder = postRecheck(t, handler, "51")
		if recorder.Code != http.StatusOK {
			t.Fatalf("status after the cooldown = %d, want 200; body %s", recorder.Code, recorder.Body.String())
		}
		if got := recorder.Header().Get("Cache-Control"); got != "" {
			t.Errorf("Cache-Control = %q, want empty", got)
		}
	})

	tests := []struct {
		name    string
		company string
		message string
	}{
		{name: "unknown id", company: "999", message: "company cannot be rechecked"},
		{name: "company with a feed", company: "53", message: "company cannot be rechecked"},
		{name: "company without a careers URL", company: "54", message: "company cannot be rechecked"},
		{name: "non-numeric id", company: "abc", message: "company not found"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			recorder := postRecheck(t, handler, test.company)
			if recorder.Code != http.StatusNotFound {
				t.Fatalf("status = %d, want 404; body %s", recorder.Code, recorder.Body.String())
			}
			assertError(t, recorder, test.message)
		})
	}

	t.Run("unreadable careers page", func(t *testing.T) {
		recorder := postRecheck(t, handler, "52")
		if recorder.Code != http.StatusBadGateway {
			t.Fatalf("status = %d, want 502; body %s", recorder.Code, recorder.Body.String())
		}
		assertError(t, recorder, "careers page could not be read")
		if got := careersUnreachableAt(t, conn, 52); got == nil {
			t.Error("careers_unreachable_at is null, want it set")
		}

		recorder = postRecheck(t, handler, "52")
		if recorder.Code != http.StatusTooManyRequests {
			t.Fatalf("status on retry = %d, want 429; body %s", recorder.Code, recorder.Body.String())
		}
		if got := recorder.Header().Get("Retry-After"); got != "3600" {
			t.Errorf("Retry-After = %q, want 3600", got)
		}

		now = now.Add(61 * time.Minute)
		brokenSite.setCareersStatus(http.StatusOK)
		recorder = postRecheck(t, handler, "52")
		if recorder.Code != http.StatusOK {
			t.Fatalf("status after the cooldown = %d, want 200; body %s", recorder.Code, recorder.Body.String())
		}
		if got := careersUnreachableAt(t, conn, 52); got != nil {
			t.Errorf("careers_unreachable_at = %v, want it cleared", got)
		}
	})

	t.Run("GET on the recheck path", func(t *testing.T) {
		request := httptest.NewRequest(http.MethodGet, "/api/companies/50/recheck", nil)
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		if recorder.Code != http.StatusMethodNotAllowed {
			t.Fatalf("status = %d, want 405", recorder.Code)
		}
	})
}

func TestHandlerRecheckGlobalLimit(t *testing.T) {
	db, conn := testDatabase(t)
	feedSite := newRecheckSite(t)
	missingSite := newRecheckSite(t)
	missingSite.setFeedStatus(http.StatusNotFound)
	brokenSite := newRecheckSite(t)
	brokenSite.setCareersStatus(http.StatusInternalServerError)
	seedRecheckCompanies(t, db, feedSite, missingSite, brokenSite)

	for i := 0; i < recheckGlobalLimit; i++ {
		if _, err := conn.Exec(t.Context(), `
INSERT INTO companies (id, name, updated_at, careers_url, careers_source, teamtailor_checked_at)
VALUES ($1, 'Busy Oy', $2, 'https://example.com/careers', 'detected', $3)`,
			int64(200+i), fixedNow, fixedNow.Add(-30*time.Second)); err != nil {
			t.Fatalf("insert company %d: %v", i, err)
		}
	}

	now := fixedNow
	handler := Handler(db, localFeeds(), func() time.Time { return now })

	blocked := postRecheck(t, handler, "50")
	if blocked.Code != http.StatusTooManyRequests {
		t.Fatalf("status = %d, want 429; body %s", blocked.Code, blocked.Body.String())
	}
	if got := blocked.Header().Get("Retry-After"); got != "60" {
		t.Errorf("Retry-After = %q, want 60", got)
	}
	assertError(t, blocked, "checked recently")

	now = fixedNow.Add(61 * time.Second)
	allowed := postRecheck(t, handler, "50")
	if allowed.Code != http.StatusOK {
		t.Fatalf("status after the window = %d, want 200; body %s", allowed.Code, allowed.Body.String())
	}
}

func TestHandlerRecheckTheHub(t *testing.T) {
	db, conn := testDatabase(t)
	site := newRecheckSite(t)
	now := fixedNow
	handler := Handler(db, localFeeds(), func() time.Time { return now })

	hub := thehub.Company{
		Key:        "iceye",
		Name:       "ICEYE",
		WebsiteURL: "https://www.iceye.com",
		Lat:        60.18734680000001,
		Lon:        24.815301599999998,
	}
	if _, err := db.SaveHub(context.Background(), []thehub.Company{hub}, now); err != nil {
		t.Fatalf("save thehub company: %v", err)
	}
	var id int64
	if err := conn.QueryRow(context.Background(), "SELECT id FROM companies WHERE source = 'thehub' AND source_key = $1", hub.Key).Scan(&id); err != nil {
		t.Fatalf("read thehub company: %v", err)
	}
	careersURL := site.server.URL + "/careers"
	if err := db.SaveDetectedCareers(context.Background(), id, &careersURL, hub.WebsiteURL, now); err != nil {
		t.Fatalf("save thehub careers: %v", err)
	}

	recorder := postRecheck(t, handler, strconv.FormatInt(id, 10))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body %s", recorder.Code, recorder.Body.String())
	}
	response := decodeLocations(t, recorder)
	if len(response.Locations) != 1 {
		t.Fatalf("locations = %d, want 1", len(response.Locations))
	}
	location := response.Locations[0]
	if location.ID != id || location.CompanyID != id {
		t.Errorf("location = %d of company %d, want %d", location.ID, location.CompanyID, id)
	}
	if location.Status != StatusHiring || len(location.Jobs) != 1 {
		t.Errorf("location = %+v, want hiring with the feed's job", location)
	}
	if location.Street != "" || location.City != "" {
		t.Errorf("thehub location has an address: %q, %q", location.Street, location.City)
	}
}

type recheckSite struct {
	server        *httptest.Server
	mu            sync.Mutex
	feedStatus    int
	careersStatus int
}

func newRecheckSite(t *testing.T) *recheckSite {
	t.Helper()
	site := &recheckSite{}
	site.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/robots.txt":
			_, _ = io.WriteString(w, "User-agent: *\nAllow: /\n")
		case "/careers":
			site.mu.Lock()
			status := site.careersStatus
			site.mu.Unlock()
			if status != 0 && status != http.StatusOK {
				w.WriteHeader(status)
				return
			}
			_, _ = io.WriteString(w, `<html><body><script src="https://teamtailor-cdn.com/app.js"></script></body></html>`)
		case "/jobs.rss":
			site.mu.Lock()
			status := site.feedStatus
			site.mu.Unlock()
			if status != 0 && status != http.StatusOK {
				w.WriteHeader(status)
				return
			}
			_, _ = io.WriteString(w, recheckFeed)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(site.server.Close)
	return site
}

func (s *recheckSite) setFeedStatus(status int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.feedStatus = status
}

func (s *recheckSite) setCareersStatus(status int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.careersStatus = status
}

func seedRecheckCompanies(t *testing.T, db *store.Store, feedSite, missingSite, brokenSite *recheckSite) {
	t.Helper()
	ctx := context.Background()
	website := "https://example.com"

	companies := []members.Company{
		{ID: 50, Name: "Ready Oy", WebsiteURL: &website, Locations: []members.Location{
			{ID: 500, Kind: members.KindHeadOffice, Street: "Ready 1", PostalCode: "00100", City: "Helsinki"},
		}},
		{ID: 51, Name: "Missing Oy", WebsiteURL: &website, Locations: []members.Location{
			{ID: 510, Kind: members.KindHeadOffice, Street: "Missing 1", PostalCode: "02100", City: "Espoo"},
		}},
		{ID: 52, Name: "Broken Oy", WebsiteURL: &website, Locations: []members.Location{
			{ID: 520, Kind: members.KindHeadOffice, Street: "Broken 1", PostalCode: "01300", City: "Vantaa"},
		}},
		{ID: 53, Name: "Feed Oy", WebsiteURL: &website, Locations: []members.Location{
			{ID: 530, Kind: members.KindHeadOffice, Street: "Feed 1", PostalCode: "20100", City: "Turku"},
		}},
		{ID: 54, Name: "No Careers Oy", WebsiteURL: &website, Locations: []members.Location{
			{ID: 540, Kind: members.KindHeadOffice, Street: "No Careers 1", PostalCode: "33100", City: "Tampere"},
		}},
	}
	if _, err := db.SaveMembers(ctx, companies, fixedNow); err != nil {
		t.Fatalf("save members: %v", err)
	}

	points := map[int64]geocode.Point{
		500: {Lat: 60.17, Lon: 24.94},
		510: {Lat: 60.20, Lon: 24.66},
		520: {Lat: 60.29, Lon: 25.04},
		530: {Lat: 61.50, Lon: 23.76},
		540: {Lat: 61.49, Lon: 23.79},
	}
	for id, point := range points {
		if err := db.SaveGeocode(ctx, id, &point, false, "key"); err != nil {
			t.Fatalf("save geocode %d: %v", id, err)
		}
	}

	careersURLs := map[int64]string{
		50: feedSite.server.URL + "/careers",
		51: missingSite.server.URL + "/careers",
		52: brokenSite.server.URL + "/careers",
		53: feedSite.server.URL + "/careers",
	}
	for id, careersURL := range careersURLs {
		url := careersURL
		if err := db.SaveDetectedCareers(ctx, id, &url, website, fixedNow); err != nil {
			t.Fatalf("save careers %d: %v", id, err)
		}
	}

	feedURL := feedSite.server.URL + "/jobs.rss"
	if err := db.SaveFeedDiscovery(ctx, 53, &feedURL, nil, careersURLs[53], fixedNow); err != nil {
		t.Fatalf("save feed discovery: %v", err)
	}
}

func localFeeds() *teamtailor.Client {
	return &teamtailor.Client{HTTP: useragent.Client(0)}
}

func postRecheck(t *testing.T, handler http.Handler, companyID string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(http.MethodPost, "/api/companies/"+companyID+"/recheck", nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

func decodeLocations(t *testing.T, recorder *httptest.ResponseRecorder) Response {
	t.Helper()
	var response Response
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	return response
}

func assertError(t *testing.T, recorder *httptest.ResponseRecorder, want string) {
	t.Helper()
	var body map[string]string
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode error body: %v", err)
	}
	if body["error"] != want {
		t.Errorf("error = %q, want %q", body["error"], want)
	}
}

func careersUnreachableAt(t *testing.T, conn *pgx.Conn, id int64) *time.Time {
	t.Helper()
	var at *time.Time
	if err := conn.QueryRow(context.Background(), "SELECT careers_unreachable_at FROM companies WHERE id = $1", id).Scan(&at); err != nil {
		t.Fatalf("read careers_unreachable_at for company %d: %v", id, err)
	}
	return at
}
