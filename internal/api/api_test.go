package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/thvphuc246/finding-jobs-around/internal/geocode"
	"github.com/thvphuc246/finding-jobs-around/internal/members"
	"github.com/thvphuc246/finding-jobs-around/internal/store"
	"github.com/thvphuc246/finding-jobs-around/internal/teamtailor"
	"github.com/thvphuc246/finding-jobs-around/internal/thehub"
)

var fixedNow = time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)

func TestHandlerLocations(t *testing.T) {
	db, conn := testDatabase(t)
	seed(t, db, conn, fixedNow)

	recorder := get(t, Handler(db, localFeeds(), func() time.Time { return fixedNow }))

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body %s", recorder.Code, recorder.Body.String())
	}
	if got := recorder.Header().Get("Content-Type"); got != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", got)
	}
	if got := recorder.Header().Get("Cache-Control"); got != "public, max-age=300, s-maxage=3600" {
		t.Errorf("Cache-Control = %q", got)
	}

	var response Response
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(response.Locations) != 5 {
		t.Fatalf("locations = %d, want 5", len(response.Locations))
	}

	byID := make(map[int64]Location, len(response.Locations))
	for _, location := range response.Locations {
		byID[location.ID] = location
	}
	if _, ok := byID[30]; ok {
		t.Error("location of an inactive company is present")
	}
	if _, ok := byID[12]; ok {
		t.Error("location without coordinates is present")
	}

	helsinki := byID[10]
	if helsinki.Status != StatusHiring {
		t.Errorf("Helsinki status = %q, want %q", helsinki.Status, StatusHiring)
	}
	if helsinki.CareersURL == nil || *helsinki.CareersURL != "https://alpha.example/careers" {
		t.Errorf("Helsinki careers URL = %v", helsinki.CareersURL)
	}
	if helsinki.CompanyName != "Alpha Oy" || helsinki.Kind != members.KindHeadOffice {
		t.Errorf("Helsinki company = %q, kind = %q", helsinki.CompanyName, helsinki.Kind)
	}
	if !helsinki.HasFeed {
		t.Error("Helsinki hasFeed is false, want true")
	}

	wantTitles := []string{"New job", "Boundary job", "Old job", "Open application"}
	if len(helsinki.Jobs) != len(wantTitles) {
		t.Fatalf("Helsinki jobs = %d, want %d", len(helsinki.Jobs), len(wantTitles))
	}
	for i, want := range wantTitles {
		if helsinki.Jobs[i].Title != want {
			t.Errorf("Helsinki job %d = %q, want %q", i, helsinki.Jobs[i].Title, want)
		}
	}

	if !helsinki.Jobs[0].IsNew {
		t.Error("job seen two days ago is not new")
	}
	if helsinki.Jobs[1].IsNew {
		t.Error("job seen exactly seven days ago is new")
	}
	if helsinki.Jobs[2].IsNew {
		t.Error("job seen ten days ago is new")
	}
	if !helsinki.Jobs[3].OpenApplication {
		t.Error("open application job is not marked")
	}
	if want := []string{"Go", "React"}; !reflect.DeepEqual(helsinki.Jobs[0].Skills, want) {
		t.Errorf("New job skills = %v, want %v", helsinki.Jobs[0].Skills, want)
	}
	if helsinki.Jobs[3].Skills == nil || len(helsinki.Jobs[3].Skills) != 0 {
		t.Errorf("Open application skills = %v, want an empty list", helsinki.Jobs[3].Skills)
	}
	if body := recorder.Body.String(); !strings.Contains(body, `"skills":["Go","React"]`) {
		t.Error("response body does not contain the new job skills")
	}
	if body := recorder.Body.String(); !strings.Contains(body, `"skills":[]`) {
		t.Error("response body does not contain an empty skills array")
	}
	if len(helsinki.Jobs[0].OtherPlaces) != 0 {
		t.Errorf("single-city job other places = %v, want none", helsinki.Jobs[0].OtherPlaces)
	}

	oldPlaces := make(map[string]*int64)
	for _, place := range helsinki.Jobs[2].OtherPlaces {
		oldPlaces[place.City] = place.LocationID
	}
	if len(oldPlaces) != 2 {
		t.Fatalf("old job other places = %v, want Stockholm and Tampere", oldPlaces)
	}
	if id, ok := oldPlaces["Tampere"]; !ok || id == nil || *id != 11 {
		t.Errorf("Tampere other place = %v, want location 11", oldPlaces["Tampere"])
	}
	if id, ok := oldPlaces["Stockholm"]; !ok || id != nil {
		t.Errorf("Stockholm other place = %v, want no location", oldPlaces["Stockholm"])
	}

	tampere := byID[11]
	if tampere.Status != StatusHiring {
		t.Errorf("Tampere status = %q, want %q", tampere.Status, StatusHiring)
	}
	if len(tampere.Jobs) != 1 || tampere.Jobs[0].Title != "Old job" {
		t.Fatalf("Tampere jobs = %+v, want the old job", tampere.Jobs)
	}
	if len(tampere.Jobs[0].OtherPlaces) != 2 {
		t.Fatalf("Tampere other places = %v, want Helsinki and Stockholm", tampere.Jobs[0].OtherPlaces)
	}

	espoo := byID[20]
	if espoo.Status != StatusUnknown {
		t.Errorf("Espoo status = %q, want %q", espoo.Status, StatusUnknown)
	}
	if espoo.HasFeed {
		t.Error("Espoo hasFeed is true, want false")
	}
	if espoo.CareersURL != nil {
		t.Errorf("Espoo careers URL = %v, want null", espoo.CareersURL)
	}
	if espoo.Jobs == nil {
		t.Error("Espoo jobs is null, want an empty list")
	}
	if len(espoo.Jobs) != 0 {
		t.Errorf("Espoo jobs = %v, want none", espoo.Jobs)
	}

	delta := byID[40]
	if delta.Status != StatusNoOpenings {
		t.Errorf("Delta status = %q, want %q", delta.Status, StatusNoOpenings)
	}
	if delta.HasFeed {
		t.Error("Delta hasFeed is true, want false")
	}

	epsilon := byID[50]
	if epsilon.Status != StatusUnknown {
		t.Errorf("Epsilon status = %q, want %q", epsilon.Status, StatusUnknown)
	}
	if epsilon.HasFeed {
		t.Error("Epsilon hasFeed is true, want false")
	}
}

func TestHandlerLocationsSource(t *testing.T) {
	db, conn := testDatabase(t)
	seed(t, db, conn, fixedNow)
	hub := thehub.Company{
		Key:        "iceye",
		Name:       "ICEYE",
		WebsiteURL: "https://www.iceye.com",
		Lat:        60.18734680000001,
		Lon:        24.815301599999998,
	}
	if _, err := db.SaveHub(context.Background(), []thehub.Company{hub}, fixedNow); err != nil {
		t.Fatalf("save thehub company: %v", err)
	}
	var hubCompanyID int64
	if err := conn.QueryRow(context.Background(), "SELECT id FROM companies WHERE source = 'thehub' AND source_key = $1", hub.Key).Scan(&hubCompanyID); err != nil {
		t.Fatalf("read thehub company: %v", err)
	}
	if err := db.SaveDetectedCareers(context.Background(), 2, nil, "https://beta.example", fixedNow); err != nil {
		t.Fatalf("save website fallback: %v", err)
	}

	handler := Handler(db, localFeeds(), func() time.Time { return fixedNow })

	t.Run("defaults to members", func(t *testing.T) {
		response := decodeLocations(t, getURL(t, handler, "/api/locations"))
		if len(response.Locations) != 5 {
			t.Fatalf("locations = %d, want the 5 member locations", len(response.Locations))
		}
		for _, location := range response.Locations {
			if location.ID >= 1000000000 {
				t.Errorf("TheHub location %d is in the member response", location.ID)
			}
			if location.ID == 20 {
				if location.Status != StatusUnknown {
					t.Errorf("website fallback status = %q, want %q", location.Status, StatusUnknown)
				}
				if !location.CareersIsWebsite {
					t.Error("website fallback careersIsWebsite is false, want true")
				}
			}
		}
	})

	t.Run("thehub source", func(t *testing.T) {
		response := decodeLocations(t, getURL(t, handler, "/api/locations?source=thehub"))
		if len(response.Locations) != 1 {
			t.Fatalf("locations = %d, want the single thehub location", len(response.Locations))
		}
		location := response.Locations[0]
		if location.ID != hubCompanyID || location.CompanyID != hubCompanyID {
			t.Errorf("location = %d of company %d, want %d", location.ID, location.CompanyID, hubCompanyID)
		}
		if location.CompanyName != hub.Name || location.Kind != members.KindHeadOffice {
			t.Errorf("thehub location = %q, kind = %q", location.CompanyName, location.Kind)
		}
		if location.Street != "" || location.PostalCode != "" || location.City != "" {
			t.Errorf("thehub location has an address: %q, %q, %q", location.Street, location.PostalCode, location.City)
		}
	})

	t.Run("unknown source", func(t *testing.T) {
		recorder := getURL(t, handler, "/api/locations?source=bogus")
		if recorder.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400; body %s", recorder.Code, recorder.Body.String())
		}
		assertError(t, recorder, "unknown source")
	})
}

func TestHandlerStoreFailure(t *testing.T) {
	db, _ := testDatabase(t)
	db.Close()

	recorder := get(t, Handler(db, localFeeds(), time.Now))

	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", recorder.Code)
	}
	var body map[string]string
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode error body: %v", err)
	}
	if body["error"] == "" {
		t.Errorf("error body = %v, want an error message", body)
	}
}

func get(t *testing.T, handler http.Handler) *httptest.ResponseRecorder {
	t.Helper()
	return getURL(t, handler, "/api/locations")
}

func getURL(t *testing.T, handler http.Handler, target string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(http.MethodGet, target, nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

func testDatabase(t *testing.T) (*store.Store, *pgx.Conn) {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Fatal("TEST_DATABASE_URL is not set; set it to a disposable Postgres database")
	}
	ctx := context.Background()

	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatalf("connect database: %v", err)
	}
	if _, err := conn.Exec(ctx, "SELECT pg_advisory_lock(873421)"); err != nil {
		t.Fatalf("lock test database: %v", err)
	}

	db, err := store.Connect(ctx, url)
	if err != nil {
		t.Fatalf("connect store: %v", err)
	}
	if err := db.InitSchema(ctx); err != nil {
		t.Fatalf("init schema: %v", err)
	}

	if _, err := conn.Exec(ctx, "TRUNCATE companies, locations, users, login_failures RESTART IDENTITY CASCADE"); err != nil {
		t.Fatalf("truncate tables: %v", err)
	}

	t.Cleanup(func() {
		db.Close()
		_ = conn.Close(context.Background())
	})
	return db, conn
}

func seed(t *testing.T, db *store.Store, conn *pgx.Conn, now time.Time) {
	t.Helper()
	ctx := context.Background()

	alphaWebsite := "https://alpha.example"
	betaWebsite := "https://beta.example"
	gammaWebsite := "https://gamma.example"
	deltaWebsite := "https://delta.example"
	epsilonWebsite := "https://epsilon.example"
	alphaCareers := "https://alpha.example/careers"
	alphaFeed := "https://alpha.example/jobs.rss"
	deltaCareers := "https://delta.example/careers"
	epsilonCareers := "https://epsilon.example/careers"

	companies := []members.Company{
		{
			ID:         1,
			Name:       "Alpha Oy",
			WebsiteURL: &alphaWebsite,
			Locations: []members.Location{
				{ID: 10, Kind: members.KindHeadOffice, Street: "Alpha Street 1", PostalCode: "00100", City: "Helsinki"},
				{ID: 11, Kind: members.KindBranch, Street: "Alpha Street 2", PostalCode: "33100", City: "Tampere"},
				{ID: 12, Kind: members.KindBranch, Street: "Alpha Street 3", PostalCode: "20100", City: "Turku"},
			},
		},
		{
			ID:         2,
			Name:       "Beta Oy",
			WebsiteURL: &betaWebsite,
			Locations: []members.Location{
				{ID: 20, Kind: members.KindHeadOffice, Street: "Beta Street 1", PostalCode: "02100", City: "Espoo"},
			},
		},
		{
			ID:         3,
			Name:       "Gamma Oy",
			WebsiteURL: &gammaWebsite,
			Locations: []members.Location{
				{ID: 30, Kind: members.KindHeadOffice, Street: "Gamma Street 1", PostalCode: "01300", City: "Vantaa"},
			},
		},
		{
			ID:         4,
			Name:       "Delta Oy",
			WebsiteURL: &deltaWebsite,
			Locations: []members.Location{
				{ID: 40, Kind: members.KindHeadOffice, Street: "Delta Street 1", PostalCode: "40100", City: "Jyväskylä"},
			},
		},
		{
			ID:         5,
			Name:       "Epsilon Oy",
			WebsiteURL: &epsilonWebsite,
			Locations: []members.Location{
				{ID: 50, Kind: members.KindHeadOffice, Street: "Epsilon Street 1", PostalCode: "90100", City: "Oulu"},
			},
		},
	}

	if _, err := db.SaveMembers(ctx, companies, now); err != nil {
		t.Fatalf("save members: %v", err)
	}
	if _, err := db.SaveMembers(ctx, []members.Company{companies[0], companies[1], companies[3], companies[4]}, now); err != nil {
		t.Fatalf("deactivate Gamma: %v", err)
	}

	points := map[int64]geocode.Point{
		10: {Lat: 60.17, Lon: 24.94},
		11: {Lat: 61.50, Lon: 23.76},
		20: {Lat: 60.20, Lon: 24.66},
		30: {Lat: 60.29, Lon: 25.04},
		40: {Lat: 62.24, Lon: 25.75},
		50: {Lat: 65.01, Lon: 25.47},
	}
	for id, point := range points {
		if err := db.SaveGeocode(ctx, id, &point, false, "key"); err != nil {
			t.Fatalf("save geocode %d: %v", id, err)
		}
	}

	if err := db.SaveDetectedCareers(ctx, 1, &alphaCareers, alphaWebsite, now); err != nil {
		t.Fatalf("save careers: %v", err)
	}
	if err := db.SaveFeedDiscovery(ctx, 1, &alphaFeed, nil, alphaCareers, now); err != nil {
		t.Fatalf("save feed discovery: %v", err)
	}
	if err := db.SaveDetectedCareers(ctx, 4, &deltaCareers, deltaWebsite, now); err != nil {
		t.Fatalf("save Delta careers: %v", err)
	}
	if err := db.SaveDetectedCareers(ctx, 5, &epsilonCareers, epsilonWebsite, now); err != nil {
		t.Fatalf("save Epsilon careers: %v", err)
	}
	if _, err := conn.Exec(ctx, "UPDATE companies SET careers_unreachable_at = $2 WHERE id = $1", 5, now); err != nil {
		t.Fatalf("mark Epsilon careers unreachable: %v", err)
	}

	oldJob := teamtailor.Job{
		GUID:  "old",
		Title: "Old job",
		URL:   "https://alpha.example/jobs/old",
		Places: []teamtailor.Place{
			{City: "Helsinki", Country: "Finland"},
			{City: "Tampere", Country: "Finland"},
			{City: "Stockholm", Country: "Sweden"},
		},
	}
	boundaryJob := teamtailor.Job{
		GUID:   "boundary",
		Title:  "Boundary job",
		URL:    "https://alpha.example/jobs/boundary",
		Places: []teamtailor.Place{{City: "Helsinki", Country: "Finland"}},
	}
	newJob := teamtailor.Job{
		GUID:   "new",
		Title:  "New job",
		URL:    "https://alpha.example/jobs/new",
		Skills: []string{"Go", "React"},
		Places: []teamtailor.Place{{City: "Helsinki", Country: "Finland"}},
	}
	openJob := teamtailor.Job{
		GUID:            "open",
		Title:           "Open application",
		URL:             "https://alpha.example/jobs/open",
		OpenApplication: true,
		Places:          []teamtailor.Place{{City: "Helsinki", Country: "Finland"}},
	}

	saves := []struct {
		at   time.Time
		jobs []teamtailor.Job
	}{
		{at: now.Add(-10 * 24 * time.Hour), jobs: []teamtailor.Job{oldJob}},
		{at: now.Add(-7 * 24 * time.Hour), jobs: []teamtailor.Job{oldJob, boundaryJob}},
		{at: now.Add(-2 * 24 * time.Hour), jobs: []teamtailor.Job{oldJob, boundaryJob, newJob}},
		{at: now.Add(-1 * 24 * time.Hour), jobs: []teamtailor.Job{oldJob, boundaryJob, newJob, openJob}},
	}
	for _, save := range saves {
		if _, err := db.SaveJobs(ctx, 1, save.jobs, save.at); err != nil {
			t.Fatalf("save jobs at %s: %v", save.at, err)
		}
	}
}
