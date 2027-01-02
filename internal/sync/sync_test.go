package sync

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/thvphuc246/finding-jobs-around/internal/careers"
	"github.com/thvphuc246/finding-jobs-around/internal/feeds"
	"github.com/thvphuc246/finding-jobs-around/internal/geocode"
	"github.com/thvphuc246/finding-jobs-around/internal/jobs"
	"github.com/thvphuc246/finding-jobs-around/internal/members"
	"github.com/thvphuc246/finding-jobs-around/internal/requirements"
	"github.com/thvphuc246/finding-jobs-around/internal/store"
	"github.com/thvphuc246/finding-jobs-around/internal/thehub"
	"github.com/thvphuc246/finding-jobs-around/internal/useragent"
)

type fakeGeocoder struct {
	points map[string]geocode.Point
	errs   map[string]error
	calls  []string
}

func (f *fakeGeocoder) Locate(_ context.Context, street, postalCode, city string) (geocode.Point, bool, error) {
	key := street + ", " + postalCode + " " + city
	f.calls = append(f.calls, key)
	if err, ok := f.errs[key]; ok {
		return geocode.Point{}, false, err
	}
	if point, ok := f.points[key]; ok {
		return point, false, nil
	}
	return geocode.Point{Lat: 60.17, Lon: 24.94}, false, nil
}

func TestRunInsertsAndSkipsRepeat(t *testing.T) {
	db, conn := testDatabase(t)
	geocoder := &fakeGeocoder{}
	deps := testDeps(t, db, geocoder, fixtureRows(t))

	report, err := Run(context.Background(), deps)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	if report.Companies != 12 || report.Locations != 19 {
		t.Fatalf("report is %+v, want 12 companies and 19 locations", report)
	}
	if report.Precise != 19 || report.Approximate != 0 || report.NotFound != 0 {
		t.Fatalf("report is %+v, want 19 precise geocodes", report)
	}
	if got := count(t, conn, "SELECT count(*) FROM companies"); got != 12 {
		t.Errorf("companies in database: %d, want 12", got)
	}
	if got := count(t, conn, "SELECT count(*) FROM locations"); got != 19 {
		t.Errorf("locations in database: %d, want 19", got)
	}

	report, err = Run(context.Background(), deps)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if report.Precise != 0 || report.Approximate != 0 || report.NotFound != 0 {
		t.Fatalf("second run geocoded rows: %+v", report)
	}
	if len(geocoder.calls) != 19 {
		t.Fatalf("geocoder called %d times, want 19", len(geocoder.calls))
	}
	if got := count(t, conn, "SELECT count(*) FROM companies"); got != 12 {
		t.Errorf("companies after second run: %d, want 12", got)
	}
	if got := count(t, conn, "SELECT count(*) FROM locations"); got != 19 {
		t.Errorf("locations after second run: %d, want 19", got)
	}
}

func TestRunDeletesExpiredSessions(t *testing.T) {
	db, conn := testDatabase(t)
	now := time.Date(2026, 12, 1, 3, 0, 0, 0, time.UTC)

	user, err := db.CreateUser(context.Background(), "alice", "alice@example.com", "hash", now)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	expired := sha256.Sum256([]byte("expired"))
	active := sha256.Sum256([]byte("active"))
	if err := db.CreateSession(context.Background(), expired[:], user.ID, now.Add(-48*time.Hour), now.Add(-time.Hour)); err != nil {
		t.Fatalf("create expired session: %v", err)
	}
	if err := db.CreateSession(context.Background(), active[:], user.ID, now, now.Add(time.Hour)); err != nil {
		t.Fatalf("create active session: %v", err)
	}

	deps := testDeps(t, db, &fakeGeocoder{}, nil)
	deps.Now = now
	report, err := Run(context.Background(), deps)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if report.ExpiredSessions != 1 {
		t.Errorf("expired sessions: %d, want 1", report.ExpiredSessions)
	}
	if got := count(t, conn, "SELECT count(*) FROM sessions"); got != 1 {
		t.Fatalf("sessions in database: %d, want 1", got)
	}
	var remaining []byte
	if err := conn.QueryRow(context.Background(), "SELECT token_hash FROM sessions").Scan(&remaining); err != nil {
		t.Fatalf("read session: %v", err)
	}
	if string(remaining) != string(active[:]) {
		t.Error("the active session was deleted")
	}
}

func TestRunDeactivatesMissingMember(t *testing.T) {
	db, conn := testDatabase(t)
	geocoder := &fakeGeocoder{}
	rows := fixtureRows(t)

	if _, err := Run(context.Background(), testDeps(t, db, geocoder, rows)); err != nil {
		t.Fatalf("first run: %v", err)
	}

	report, err := Run(context.Background(), testDeps(t, db, geocoder, rows[:len(rows)-1]))
	if err != nil {
		t.Fatalf("run without last member: %v", err)
	}
	if report.NewlyInactive != 2 {
		t.Errorf("newly inactive: %d, want 2", report.NewlyInactive)
	}
	if !inactive(t, conn, "companies", 21121) {
		t.Error("company 21121 is still active")
	}
	if !inactive(t, conn, "locations", 21121) {
		t.Error("location 21121 is still active")
	}

	if _, err := Run(context.Background(), testDeps(t, db, geocoder, rows)); err != nil {
		t.Fatalf("run with member restored: %v", err)
	}
	if inactive(t, conn, "companies", 21121) {
		t.Error("company 21121 was not reactivated")
	}
	if inactive(t, conn, "locations", 21121) {
		t.Error("location 21121 was not reactivated")
	}
}

func TestRunClosedMemberStaysInactive(t *testing.T) {
	db, conn := testDatabase(t)
	geocoder := &fakeGeocoder{}
	rows := companyRows("https://acme.example")
	closedOn := "2026-12-01"
	closedTime := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)

	deps := testDeps(t, db, geocoder, rows)
	if _, err := Run(context.Background(), deps); err != nil {
		t.Fatalf("setup run: %v", err)
	}

	deps.ClosuresPath = writeClosures(t, closureRow{id: "1", name: "Acme Oy", businessID: "1234567-1", closedOn: closedOn, evidence: "PRH: ceased"})
	report, err := Run(context.Background(), deps)
	if err != nil {
		t.Fatalf("closed run: %v", err)
	}
	if report.Closed != 1 {
		t.Fatalf("closed: %d, want 1", report.Closed)
	}
	if got := inactiveAt(t, conn, "companies", 1); !got.Equal(closedTime) {
		t.Errorf("company 1 inactive_at is %v, want %v", got, closedTime)
	}
	for _, id := range []int64{1, 2} {
		if got := inactiveAt(t, conn, "locations", id); !got.Equal(closedTime) {
			t.Errorf("location %d inactive_at is %v, want %v", id, got, closedTime)
		}
	}

	report, err = Run(context.Background(), deps)
	if err != nil {
		t.Fatalf("second closed run: %v", err)
	}
	if report.Closed != 0 {
		t.Fatalf("second closed run closed %d, want 0", report.Closed)
	}
	if got := inactiveAt(t, conn, "companies", 1); !got.Equal(closedTime) {
		t.Errorf("company 1 inactive_at moved to %v, want %v", got, closedTime)
	}
	for _, id := range []int64{1, 2} {
		if got := inactiveAt(t, conn, "locations", id); !got.Equal(closedTime) {
			t.Errorf("location %d inactive_at moved to %v, want %v", id, got, closedTime)
		}
	}
}

func TestRunClosedCompanyIsNeverFetched(t *testing.T) {
	db, conn := testDatabase(t)
	geocoder := &fakeGeocoder{}
	site := newFeedSite(t, jobsFeed(jobItem{guid: "job-a", title: "Engineer", city: "TURKU", country: "Finland"}))
	homepage, requests := careersSite(t, site.server.URL+"/careers")
	rows := websiteRow(homepage.URL)

	firstRun := time.Date(2026, 12, 1, 3, 0, 0, 0, time.UTC)
	deps := testDepsWithFeeds(t, db, geocoder, rows, writeCareers(t), localFeeds())
	deps.Careers = localCareers()
	deps.Now = firstRun
	report, err := Run(context.Background(), deps)
	if err != nil {
		t.Fatalf("setup run: %v", err)
	}
	if report.JobsOpen != 1 || jobClosed(t, conn, "job-a") {
		t.Fatalf("setup run report %+v, want 1 open job", report)
	}
	if got := requests.Load(); got != 1 {
		t.Fatalf("homepage fetched %d times, want 1", got)
	}

	requests.Store(0)
	careersRequests := site.careersRequests.Load()
	deps.ClosuresPath = writeClosures(t, closureRow{id: "1", name: "Acme Oy", businessID: "1234567-1", closedOn: "2026-12-01", evidence: "PRH: ceased"})
	deps.Now = firstRun.Add(24 * time.Hour)
	report, err = Run(context.Background(), deps)
	if err != nil {
		t.Fatalf("closed run: %v", err)
	}
	if report.Closed != 1 {
		t.Fatalf("closed: %d, want 1", report.Closed)
	}
	if got := requests.Load(); got != 0 {
		t.Errorf("closed company's homepage fetched %d times, want 0", got)
	}
	if got := site.careersRequests.Load(); got != careersRequests {
		t.Errorf("closed company's careers page fetched %d times, want %d", got, careersRequests)
	}
	if !jobClosed(t, conn, "job-a") {
		t.Error("job-a is still open")
	}
}

func TestRunRemovedClosureReopens(t *testing.T) {
	db, conn := testDatabase(t)
	geocoder := &fakeGeocoder{}
	rows := companyRows("https://acme.example")

	deps := testDeps(t, db, geocoder, rows)
	if _, err := Run(context.Background(), deps); err != nil {
		t.Fatalf("setup run: %v", err)
	}
	deps.ClosuresPath = writeClosures(t, closureRow{id: "1", name: "Acme Oy", businessID: "1234567-1", closedOn: "2026-12-01", evidence: "PRH: ceased"})
	report, err := Run(context.Background(), deps)
	if err != nil {
		t.Fatalf("closed run: %v", err)
	}
	if report.Closed != 1 || !inactive(t, conn, "companies", 1) {
		t.Fatalf("closed run report %+v, company 1 is not closed", report)
	}

	deps.ClosuresPath = writeClosures(t)
	report, err = Run(context.Background(), deps)
	if err != nil {
		t.Fatalf("reopened run: %v", err)
	}
	if report.Closed != 0 {
		t.Errorf("reopened run closed %d, want 0", report.Closed)
	}
	if inactive(t, conn, "companies", 1) {
		t.Error("company 1 is still inactive")
	}
	for _, id := range []int64{1, 2} {
		if inactive(t, conn, "locations", id) {
			t.Errorf("location %d is still inactive", id)
		}
	}
	var closedAt *time.Time
	if err := conn.QueryRow(context.Background(), "SELECT closed_at FROM companies WHERE id = 1").Scan(&closedAt); err != nil {
		t.Fatalf("read closed_at: %v", err)
	}
	if closedAt != nil {
		t.Errorf("company 1 closed_at is %v, want NULL", closedAt)
	}
}

func TestRunClosedHubCompany(t *testing.T) {
	db, conn := testDatabase(t)
	geocoder := &fakeGeocoder{}
	hub := []thehub.Company{
		{Key: "iceye", Name: "ICEYE", WebsiteURL: "https://www.iceye.com", Lat: 60.18734680000001, Lon: 24.815301599999998},
	}
	deps := testDeps(t, db, geocoder, nil)
	deps.FetchHub = func(context.Context) ([]thehub.Company, int, error) {
		return hub, 0, nil
	}
	if _, err := Run(context.Background(), deps); err != nil {
		t.Fatalf("setup run: %v", err)
	}
	closedTime := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	deps.ClosuresPath = writeClosures(t, closureRow{id: "thehub:iceye", name: "ICEYE", businessID: "2345678-2", closedOn: "2026-12-01", evidence: "PRH: ceased"})

	report, err := Run(context.Background(), deps)
	if err != nil {
		t.Fatalf("closed run: %v", err)
	}
	if report.Closed != 1 {
		t.Fatalf("closed: %d, want 1", report.Closed)
	}
	id := hubID(t, conn, "iceye")
	if got := inactiveAt(t, conn, "companies", id); !got.Equal(closedTime) {
		t.Errorf("company inactive_at is %v, want %v", got, closedTime)
	}
	if got := inactiveAt(t, conn, "locations", id); !got.Equal(closedTime) {
		t.Errorf("location inactive_at is %v, want %v", got, closedTime)
	}

	report, err = Run(context.Background(), deps)
	if err != nil {
		t.Fatalf("second closed run: %v", err)
	}
	if report.Closed != 0 {
		t.Fatalf("second closed run closed %d, want 0", report.Closed)
	}
	if got := inactiveAt(t, conn, "companies", id); !got.Equal(closedTime) {
		t.Errorf("company inactive_at moved to %v, want %v", got, closedTime)
	}
	if got := inactiveAt(t, conn, "locations", id); !got.Equal(closedTime) {
		t.Errorf("location inactive_at moved to %v, want %v", got, closedTime)
	}
}

func TestRunClosureForUnknownCompany(t *testing.T) {
	db, conn := testDatabase(t)
	geocoder := &fakeGeocoder{}
	rows := []members.Row{{
		ID:             1,
		Title:          "Acme Oy",
		Type:           "päätoimipaikka",
		StreetAddress1: "Testikatu 1",
		PostalCode:     "00100",
		City:           "HELSINKI",
	}}
	deps := testDeps(t, db, geocoder, rows)
	deps.ClosuresPath = writeClosures(t,
		closureRow{id: "999", name: "Gone Oy", businessID: "1234567-1", closedOn: "2026-12-01", evidence: "PRH: ceased"},
		closureRow{id: "thehub:missing", name: "Missing", businessID: "2345678-2", closedOn: "2026-12-01", evidence: "PRH: ceased"},
	)

	report, err := Run(context.Background(), deps)
	if err != nil {
		t.Fatalf("run with unknown closures: %v", err)
	}
	if report.Closed != 0 {
		t.Errorf("closed: %d, want 0", report.Closed)
	}
	if inactive(t, conn, "companies", 1) {
		t.Error("company 1 was closed by an unknown closure")
	}
}

func TestRunSavesHubCompanies(t *testing.T) {
	db, conn := testDatabase(t)
	geocoder := &fakeGeocoder{}
	rows := fixtureRows(t)
	hub := []thehub.Company{
		{Key: "iceye", Name: "ICEYE", WebsiteURL: "https://www.iceye.com", Lat: 60.18734680000001, Lon: 24.815301599999998},
		{Key: "vibecatch", Name: "VibeCatch", WebsiteURL: "https://vibecatch.com", Lat: 60.165, Lon: 24.93},
	}
	deps := testDeps(t, db, geocoder, rows)
	deps.FetchHub = func(context.Context) ([]thehub.Company, int, error) {
		return hub, 1, nil
	}

	report, err := Run(context.Background(), deps)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	if report.HubCompanies != 2 || report.HubSkipped != 1 || report.HubFailed {
		t.Fatalf("report is %+v, want 2 hub companies, 1 skipped and no failure", report)
	}
	if got := count(t, conn, "SELECT count(*) FROM companies WHERE source = 'thehub' AND id >= 1000000000"); got != 2 {
		t.Errorf("thehub companies: %d, want 2", got)
	}
	if got := count(t, conn, "SELECT count(*) FROM locations WHERE company_id IN (SELECT id FROM companies WHERE source = 'thehub') AND street = '' AND postal_code = '' AND city = '' AND kind = 'head_office'"); got != 2 {
		t.Errorf("thehub locations without an address: %d, want 2", got)
	}
	if len(geocoder.calls) != 19 {
		t.Errorf("geocoder called %d times, want the 19 member locations only", len(geocoder.calls))
	}
	assertHubPoint(t, conn, "iceye", hub[0])
	assertHubPoint(t, conn, "vibecatch", hub[1])

	iceyeID := hubID(t, conn, "iceye")
	vibecatchID := hubID(t, conn, "vibecatch")

	if _, err := Run(context.Background(), deps); err != nil {
		t.Fatalf("second run: %v", err)
	}
	if got := hubID(t, conn, "iceye"); got != iceyeID {
		t.Errorf("iceye id moved from %d to %d", iceyeID, got)
	}
	if got := hubID(t, conn, "vibecatch"); got != vibecatchID {
		t.Errorf("vibecatch id moved from %d to %d", vibecatchID, got)
	}

	hub = hub[:1]
	report, err = Run(context.Background(), deps)
	if err != nil {
		t.Fatalf("run without vibecatch: %v", err)
	}
	if report.NewlyInactive != 2 {
		t.Errorf("newly inactive: %d, want vibecatch and its location", report.NewlyInactive)
	}
	if !inactive(t, conn, "companies", vibecatchID) {
		t.Error("vibecatch is still active")
	}
	if !inactive(t, conn, "locations", vibecatchID) {
		t.Error("vibecatch location is still active")
	}
	if inactive(t, conn, "companies", iceyeID) {
		t.Error("iceye was deactivated")
	}
	if got := count(t, conn, "SELECT count(*) FROM companies WHERE source = 'members' AND inactive_at IS NULL"); got != 12 {
		t.Errorf("active member companies: %d, want 12", got)
	}
}

func TestRunMemberSyncKeepsHubCompanies(t *testing.T) {
	db, conn := testDatabase(t)
	geocoder := &fakeGeocoder{}
	rows := fixtureRows(t)
	hub := []thehub.Company{
		{Key: "iceye", Name: "ICEYE", WebsiteURL: "https://www.iceye.com", Lat: 60.18734680000001, Lon: 24.815301599999998},
	}

	deps := testDeps(t, db, geocoder, rows)
	deps.FetchHub = func(context.Context) ([]thehub.Company, int, error) {
		return hub, 0, nil
	}
	if _, err := Run(context.Background(), deps); err != nil {
		t.Fatalf("first run: %v", err)
	}
	iceyeID := hubID(t, conn, "iceye")

	fewerMembers := testDeps(t, db, geocoder, rows[:len(rows)-1])
	fewerMembers.FetchHub = deps.FetchHub
	report, err := Run(context.Background(), fewerMembers)
	if err != nil {
		t.Fatalf("run without last member: %v", err)
	}
	if report.NewlyInactive != 2 {
		t.Errorf("newly inactive: %d, want the last member and its location", report.NewlyInactive)
	}
	if inactive(t, conn, "companies", iceyeID) {
		t.Error("member sync deactivated a thehub company")
	}
	if inactive(t, conn, "locations", iceyeID) {
		t.Error("member sync deactivated a thehub location")
	}
	if !inactive(t, conn, "companies", 21121) {
		t.Error("the missing member is still active")
	}
}

func TestRunHubFailureKeepsMembers(t *testing.T) {
	db, conn := testDatabase(t)
	geocoder := &fakeGeocoder{}
	rows := fixtureRows(t)
	hub := []thehub.Company{
		{Key: "iceye", Name: "ICEYE", WebsiteURL: "https://www.iceye.com", Lat: 60.18734680000001, Lon: 24.815301599999998},
	}

	deps := testDeps(t, db, geocoder, rows)
	deps.FetchHub = func(context.Context) ([]thehub.Company, int, error) {
		return hub, 0, nil
	}
	if _, err := Run(context.Background(), deps); err != nil {
		t.Fatalf("first run: %v", err)
	}
	iceyeID := hubID(t, conn, "iceye")

	failing := testDeps(t, db, geocoder, rows[:len(rows)-1])
	failing.FetchHub = func(context.Context) ([]thehub.Company, int, error) {
		return nil, 0, errors.New("thehub is down")
	}
	report, err := Run(context.Background(), failing)
	if err != nil {
		t.Fatalf("run with a failing thehub: %v", err)
	}
	if !report.HubFailed {
		t.Error("report does not flag the thehub failure")
	}
	if inactive(t, conn, "companies", iceyeID) {
		t.Error("a failing thehub deactivated a thehub company")
	}
	if !inactive(t, conn, "companies", 21121) {
		t.Error("a failing thehub stopped the member sync")
	}
}

func TestRunHubCareersOverride(t *testing.T) {
	db, conn := testDatabase(t)
	geocoder := &fakeGeocoder{}
	csv := writeCareers(t, careersRow{id: "thehub:iceye", name: "ICEYE", url: "https://manual.example/careers"})

	deps := testDepsWithCareers(t, db, geocoder, nil, csv, offlineCareers())
	deps.FetchHub = func(context.Context) ([]thehub.Company, int, error) {
		return []thehub.Company{
			{Key: "iceye", Name: "ICEYE", WebsiteURL: "https://www.iceye.com", Lat: 60.18734680000001, Lon: 24.815301599999998},
		}, 0, nil
	}

	report, err := Run(context.Background(), deps)
	if err != nil {
		t.Fatalf("run with thehub override: %v", err)
	}
	if report.CSVOverrides != 1 {
		t.Fatalf("csv overrides: %d, want 1", report.CSVOverrides)
	}
	careersURL, source, _ := careersState(t, conn, hubID(t, conn, "iceye"))
	if careersURL == nil || *careersURL != "https://manual.example/careers" {
		t.Errorf("careers_url is %v, want the csv URL", careersURL)
	}
	if source == nil || *source != "csv" {
		t.Errorf("careers_source is %v, want csv", source)
	}
}

func TestRunRegeocodesChangedStreet(t *testing.T) {
	db, conn := testDatabase(t)
	geocoder := &fakeGeocoder{}
	rows := []members.Row{{
		ID:             1,
		Title:          "Acme Oy",
		Type:           "päätoimipaikka",
		StreetAddress1: "Vanha 1",
		PostalCode:     "00100",
		City:           "HELSINKI",
	}}

	if _, err := Run(context.Background(), testDeps(t, db, geocoder, rows)); err != nil {
		t.Fatalf("first run: %v", err)
	}

	rows[0].StreetAddress1 = "Uusi 2"
	if _, err := Run(context.Background(), testDeps(t, db, geocoder, rows)); err != nil {
		t.Fatalf("second run: %v", err)
	}

	if len(geocoder.calls) != 2 {
		t.Fatalf("geocoder called %d times, want 2", len(geocoder.calls))
	}
	if geocoder.calls[1] != "Uusi 2, 00100 HELSINKI" {
		t.Errorf("second geocode was %q, want the new address", geocoder.calls[1])
	}
	var lat *float64
	if err := conn.QueryRow(context.Background(), "SELECT lat FROM locations WHERE id = 1").Scan(&lat); err != nil {
		t.Fatalf("read location: %v", err)
	}
	if lat == nil {
		t.Fatal("location has no coordinates")
	}
}

func TestRunDoesNotRetryNotFound(t *testing.T) {
	db, conn := testDatabase(t)
	key := "Vanha 1, 00100 HELSINKI"
	geocoder := &fakeGeocoder{errs: map[string]error{key: geocode.ErrNotFound}}
	rows := []members.Row{{
		ID:             1,
		Title:          "Acme Oy",
		Type:           "päätoimipaikka",
		StreetAddress1: "Vanha 1",
		PostalCode:     "00100",
		City:           "HELSINKI",
	}}

	report, err := Run(context.Background(), testDeps(t, db, geocoder, rows))
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	if report.NotFound != 1 {
		t.Fatalf("not found: %d, want 1", report.NotFound)
	}
	if len(geocoder.calls) != 1 {
		t.Fatalf("geocoder called %d times, want 1", len(geocoder.calls))
	}

	report, err = Run(context.Background(), testDeps(t, db, geocoder, rows))
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if report.NotFound != 0 || len(geocoder.calls) != 1 {
		t.Fatalf("not-found address was retried: report %+v, %d calls", report, len(geocoder.calls))
	}

	var lat *float64
	var address *string
	if err := conn.QueryRow(context.Background(), "SELECT lat, geocoded_address FROM locations WHERE id = 1").Scan(&lat, &address); err != nil {
		t.Fatalf("read location: %v", err)
	}
	if lat != nil {
		t.Errorf("not-found location has latitude %v", *lat)
	}
	if address == nil || *address != key {
		t.Errorf("geocoded_address is %v, want %q", address, key)
	}
}

func TestRunCareersCSVOverride(t *testing.T) {
	db, conn := testDatabase(t)
	geocoder := &fakeGeocoder{}
	server, _ := careersSite(t, "https://acme.teamtailor.com/jobs")
	rows := websiteRow(server.URL)

	csv := writeCareers(t, careersRow{id: "1", name: "Acme Oy", url: "https://manual.example/careers"})
	report, err := Run(context.Background(), testDepsWithCareers(t, db, geocoder, rows, csv, localCareers()))
	if err != nil {
		t.Fatalf("run with override: %v", err)
	}
	if report.CSVOverrides != 1 || report.DetectedFound != 0 {
		t.Fatalf("report is %+v, want 1 csv override and no detection", report)
	}
	careersURL, source, _ := careersState(t, conn, 1)
	if careersURL == nil || *careersURL != "https://manual.example/careers" {
		t.Errorf("careers_url is %v, want the csv URL", careersURL)
	}
	if source == nil || *source != "csv" {
		t.Errorf("careers_source is %v, want csv", source)
	}

	csv = writeCareers(t)
	report, err = Run(context.Background(), testDepsWithCareers(t, db, geocoder, rows, csv, localCareers()))
	if err != nil {
		t.Fatalf("run without override: %v", err)
	}
	if report.CSVOverrides != 0 || report.DetectedFound != 1 {
		t.Fatalf("report is %+v, want no overrides and 1 detection", report)
	}
	careersURL, source, checked := careersState(t, conn, 1)
	if careersURL == nil || *careersURL != "https://acme.teamtailor.com/jobs" {
		t.Errorf("careers_url is %v, want the detected URL", careersURL)
	}
	if source == nil || *source != "detected" {
		t.Errorf("careers_source is %v, want detected", source)
	}
	if checked == nil || *checked != server.URL {
		t.Errorf("careers_checked_website is %v, want %q", checked, server.URL)
	}
}

func TestRunCareersDetectsOnce(t *testing.T) {
	db, conn := testDatabase(t)
	geocoder := &fakeGeocoder{}
	server, requests := careersSite(t, "https://acme.teamtailor.com/jobs")
	rows := websiteRow(server.URL)
	csv := writeCareers(t)

	deps := testDepsWithCareers(t, db, geocoder, rows, csv, localCareers())
	report, err := Run(context.Background(), deps)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	if report.DetectedFound != 1 {
		t.Fatalf("first run detected %d, want 1", report.DetectedFound)
	}

	report, err = Run(context.Background(), deps)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if report.DetectedFound != 0 || report.DetectedNone != 0 || report.DetectedBlocked != 0 {
		t.Fatalf("second run detected rows again: %+v", report)
	}

	deps.Now = deps.Now.Add(8 * 24 * time.Hour)
	report, err = Run(context.Background(), deps)
	if err != nil {
		t.Fatalf("third run: %v", err)
	}
	if report.DetectedFound != 0 || report.DetectedNone != 0 || report.DetectedBlocked != 0 {
		t.Fatalf("third run detected rows again: %+v", report)
	}
	if got := requests.Load(); got != 1 {
		t.Fatalf("homepage fetched %d times, want 1", got)
	}
	careersURL, source, checked := careersState(t, conn, 1)
	if careersURL == nil || *careersURL != "https://acme.teamtailor.com/jobs" {
		t.Errorf("careers_url is %v, want the detected URL", careersURL)
	}
	if source == nil || *source != "detected" {
		t.Errorf("careers_source is %v, want detected", source)
	}
	if checked == nil || *checked != server.URL {
		t.Errorf("careers_checked_website is %v, want %q", checked, server.URL)
	}
}

func TestRunCareersDetectsChangedWebsite(t *testing.T) {
	db, conn := testDatabase(t)
	geocoder := &fakeGeocoder{}
	first, firstRequests := careersSite(t, "https://one.teamtailor.com/jobs")
	second, secondRequests := careersSite(t, "https://two.recruitee.com/jobs")
	rows := websiteRow(first.URL)
	csv := writeCareers(t)

	if _, err := Run(context.Background(), testDepsWithCareers(t, db, geocoder, rows, csv, localCareers())); err != nil {
		t.Fatalf("first run: %v", err)
	}

	website := second.URL
	rows[0].WebsiteURL = &website
	if _, err := Run(context.Background(), testDepsWithCareers(t, db, geocoder, rows, csv, localCareers())); err != nil {
		t.Fatalf("second run: %v", err)
	}

	if firstRequests.Load() != 1 || secondRequests.Load() != 1 {
		t.Fatalf("homepages fetched %d and %d times, want 1 each", firstRequests.Load(), secondRequests.Load())
	}
	careersURL, _, checked := careersState(t, conn, 1)
	if careersURL == nil || *careersURL != "https://two.recruitee.com/jobs" {
		t.Errorf("careers_url is %v, want the second website's URL", careersURL)
	}
	if checked == nil || *checked != second.URL {
		t.Errorf("careers_checked_website is %v, want %q", checked, second.URL)
	}
}

func TestRunCareersRetriesFailureAfterAWeek(t *testing.T) {
	db, conn := testDatabase(t)
	geocoder := &fakeGeocoder{}
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			_, _ = io.WriteString(w, "User-agent: *\nAllow: /\n")
			return
		}
		requests.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(server.Close)
	rows := websiteRow(server.URL)
	csv := writeCareers(t)

	deps := testDepsWithCareers(t, db, geocoder, rows, csv, localCareers())
	report, err := Run(context.Background(), deps)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	if report.Unreachable != 1 {
		t.Fatalf("first run unreachable: %d, want 1", report.Unreachable)
	}
	careersURL, source, checked := careersState(t, conn, 1)
	if careersURL != nil || source != nil || checked == nil || *checked != server.URL {
		t.Errorf("failure saved careers state: url=%v source=%v checked=%v", careersURL, source, checked)
	}

	report, err = Run(context.Background(), deps)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if report.Unreachable != 0 {
		t.Fatalf("second run unreachable: %d, want 0", report.Unreachable)
	}
	if got := requests.Load(); got != 1 {
		t.Fatalf("homepage fetched %d times after second run, want 1", got)
	}

	deps.Now = deps.Now.Add(8 * 24 * time.Hour)
	report, err = Run(context.Background(), deps)
	if err != nil {
		t.Fatalf("third run: %v", err)
	}
	if report.Unreachable != 1 {
		t.Fatalf("third run unreachable: %d, want 1", report.Unreachable)
	}
	if got := requests.Load(); got != 2 {
		t.Fatalf("homepage fetched %d times after third run, want 2", got)
	}
}

func TestRunCareersRechecksWebsiteFallbackAfterAWeek(t *testing.T) {
	db, conn := testDatabase(t)
	geocoder := &fakeGeocoder{}
	var body atomic.Value
	body.Store(`<html><body><p>No careers here.</p></body></html>`)
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/robots.txt":
			_, _ = io.WriteString(w, "User-agent: *\nAllow: /\n")
		case "/":
			requests.Add(1)
			_, _ = io.WriteString(w, body.Load().(string))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	rows := websiteRow(server.URL)
	csv := writeCareers(t)

	deps := testDepsWithCareers(t, db, geocoder, rows, csv, localCareers())
	report, err := Run(context.Background(), deps)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	if report.DetectedNone != 1 {
		t.Fatalf("first run detected none: %d, want 1", report.DetectedNone)
	}
	careersURL, source, _ := careersState(t, conn, 1)
	if careersURL == nil || *careersURL != server.URL {
		t.Errorf("careers_url is %v, want the website %q", careersURL, server.URL)
	}
	if source == nil || *source != "website" {
		t.Errorf("careers_source is %v, want website", source)
	}

	body.Store(`<html><body><a href="/careers">Careers</a></body></html>`)
	report, err = Run(context.Background(), deps)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if report.DetectedFound != 0 || report.DetectedNone != 0 {
		t.Fatalf("second run detected again: %+v", report)
	}
	if got := requests.Load(); got != 1 {
		t.Fatalf("homepage fetched %d times after second run, want 1", got)
	}

	deps.Now = deps.Now.Add(8 * 24 * time.Hour)
	report, err = Run(context.Background(), deps)
	if err != nil {
		t.Fatalf("third run: %v", err)
	}
	if report.DetectedFound != 1 {
		t.Fatalf("third run detected found: %d, want 1", report.DetectedFound)
	}
	careersURL, source, _ = careersState(t, conn, 1)
	if careersURL == nil || *careersURL != server.URL+"/careers" {
		t.Errorf("careers_url is %v, want %q", careersURL, server.URL+"/careers")
	}
	if source == nil || *source != "detected" {
		t.Errorf("careers_source is %v, want detected", source)
	}
}

func TestRunCareersFallsBackToWebsite(t *testing.T) {
	db, conn := testDatabase(t)
	geocoder := &fakeGeocoder{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/robots.txt":
			_, _ = io.WriteString(w, "User-agent: *\nAllow: /\n")
		default:
			_, _ = io.WriteString(w, `<html><body><p>No careers here.</p></body></html>`)
		}
	}))
	t.Cleanup(server.Close)
	rows := websiteRow(server.URL)
	csv := writeCareers(t)

	report, err := Run(context.Background(), testDepsWithCareers(t, db, geocoder, rows, csv, localCareers()))
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if report.DetectedNone != 1 {
		t.Fatalf("detected none: %d, want 1", report.DetectedNone)
	}
	careersURL, source, _ := careersState(t, conn, 1)
	if careersURL == nil || *careersURL != server.URL {
		t.Errorf("careers_url is %v, want the website %q", careersURL, server.URL)
	}
	if source == nil || *source != "website" {
		t.Errorf("careers_source is %v, want website", source)
	}
}

func TestSaveDetectedCareersFallbackAddsScheme(t *testing.T) {
	db, conn := testDatabase(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 1, 3, 0, 0, 0, time.UTC)

	tests := []struct {
		name    string
		website string
		want    string
	}{
		{name: "bare host", website: "www.informa.fi", want: "https://www.informa.fi"},
		{name: "mistyped scheme", website: "htttps://www.cabbie.fi", want: "https://www.cabbie.fi"},
		{name: "comma separated", website: "http://crosskey.fi, www.crosskey.fi", want: "http://crosskey.fi"},
	}

	for i, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			id := int64(i + 1)
			if _, err := conn.Exec(ctx, `
INSERT INTO companies (id, name, website_url, updated_at)
VALUES ($1, 'Acme Oy', $2, $3)`, id, test.website, now); err != nil {
				t.Fatalf("insert company: %v", err)
			}
			if err := db.SaveDetectedCareers(ctx, id, nil, test.website, now); err != nil {
				t.Fatalf("save detected careers: %v", err)
			}
			careersURL, source, checked := careersState(t, conn, id)
			if careersURL == nil || *careersURL != test.want {
				t.Errorf("careers_url is %v, want %q", careersURL, test.want)
			}
			if source == nil || *source != "website" {
				t.Errorf("careers_source is %v, want website", source)
			}
			if checked == nil || *checked != test.website {
				t.Errorf("careers_checked_website is %v, want %q", checked, test.website)
			}
		})
	}
}

func TestInitSchemaRepairsRelativeWebsiteLinks(t *testing.T) {
	db, conn := testDatabase(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 1, 3, 0, 0, 0, time.UTC)
	if _, err := conn.Exec(ctx, `
INSERT INTO companies (id, name, updated_at, careers_url, careers_source)
VALUES
    (1, 'Informa Oy', $1, 'www.informa.fi', 'website'),
    (2, 'Cabbie Oy', $1, 'htttps://www.cabbie.fi', 'website'),
    (3, 'Elinar Oy', $1, 'www.elinar.com, www.elinar.fi', 'website'),
    (4, 'Intragen Oy', $1, 'https://Https://www.intragen.com', 'website'),
    (5, 'Vastuu Group Oy', $1, 'https://www.vastuugroup.fi ', 'website'),
    (6, 'OK Oy', $1, 'http://ok.fi', 'website'),
    (7, 'CSV Oy', $1, 'www.kept.example', 'csv')`, now); err != nil {
		t.Fatalf("insert companies: %v", err)
	}

	for range 2 {
		if err := db.InitSchema(ctx); err != nil {
			t.Fatalf("init schema: %v", err)
		}
	}

	want := map[int64]string{
		1: "https://www.informa.fi",
		2: "https://www.cabbie.fi",
		3: "https://www.elinar.com",
		4: "https://www.intragen.com",
		5: "https://www.vastuugroup.fi",
		6: "http://ok.fi",
		7: "www.kept.example",
	}
	for id, expected := range want {
		var careersURL *string
		if err := conn.QueryRow(ctx, "SELECT careers_url FROM companies WHERE id = $1", id).Scan(&careersURL); err != nil {
			t.Fatalf("read company %d: %v", id, err)
		}
		if careersURL == nil || *careersURL != expected {
			t.Errorf("company %d careers_url = %v, want %q", id, careersURL, expected)
		}
	}
}

func TestRunSavesJobs(t *testing.T) {
	db, conn := testDatabase(t)
	geocoder := &fakeGeocoder{}
	feed := jobsFeed(
		jobItem{guid: "job-a", title: "Engineer", city: "TURKU", country: "Finland", remote: "hybrid"},
		jobItem{guid: "job-b", title: "Designer", city: "HELSINKI", country: "Finland"},
	)
	site := newFeedSite(t, feed)
	rows := companyRows(site.server.URL)
	csv := careersURLRow(t, site)

	deps := testDepsWithFeeds(t, db, geocoder, rows, csv, localFeeds())
	deps.Now = time.Date(2026, 11, 26, 3, 0, 0, 0, time.UTC)

	report, err := Run(context.Background(), deps)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if report.FeedsFound != 1 || report.FeedsFailed != 0 {
		t.Fatalf("report is %+v, want 1 feed found and none failed", report)
	}
	if report.JobsOpen != 2 || report.OpenedToday != 2 || report.ClosedToday != 0 {
		t.Fatalf("report is %+v, want 2 open, 2 opened and none closed", report)
	}
	if got := count(t, conn, "SELECT count(*) FROM jobs"); got != 2 {
		t.Fatalf("jobs in database: %d, want 2", got)
	}
	if got := count(t, conn, "SELECT count(*) FROM jobs WHERE first_seen_at IS NOT NULL AND last_seen_at IS NOT NULL"); got != 2 {
		t.Fatalf("jobs with seen timestamps: %d, want 2", got)
	}
	if got := count(t, conn, "SELECT count(*) FROM job_places"); got != 2 {
		t.Fatalf("job places: %d, want 2", got)
	}
	assertJobLocations(t, conn, "job-a", []int64{2})
	assertJobLocations(t, conn, "job-b", []int64{1})
}

func TestIsRejectedData(t *testing.T) {
	db, conn := testDatabase(t)
	ctx := context.Background()
	if _, err := conn.Exec(ctx, `INSERT INTO companies (id, name, updated_at) VALUES (1, 'Acme Oy', now())`); err != nil {
		t.Fatalf("insert company: %v", err)
	}
	now := time.Date(2026, 12, 3, 3, 0, 0, 0, time.UTC)

	_, err := db.SaveJobs(ctx, 1, []jobs.Job{{
		GUID:  "job-nul",
		Title: "Engineer\x00",
		URL:   "https://acme.example/job-nul",
	}}, now)
	if err == nil || !store.IsRejectedData(err) {
		t.Fatalf("SaveJobs with NUL title error = %v, want rejected data", err)
	}

	random := make([]byte, 2500)
	if _, err := rand.Read(random); err != nil {
		t.Fatalf("random bytes: %v", err)
	}
	_, err = db.SaveJobs(ctx, 1, []jobs.Job{{
		GUID:  hex.EncodeToString(random),
		Title: "Engineer",
		URL:   "https://acme.example/job-long",
	}}, now)
	if err == nil || !store.IsRejectedData(err) {
		t.Fatalf("SaveJobs with long GUID error = %v, want rejected data", err)
	}

	closed, err := store.Connect(ctx, os.Getenv("TEST_DATABASE_URL"))
	if err != nil {
		t.Fatalf("connect second store: %v", err)
	}
	closed.Close()
	_, err = closed.SaveJobs(ctx, 1, []jobs.Job{{
		GUID:  "job-closed",
		Title: "Engineer",
		URL:   "https://acme.example/job-closed",
	}}, now)
	if err == nil || store.IsRejectedData(err) {
		t.Fatalf("SaveJobs on closed store error = %v, want non-data error", err)
	}
}

func TestRunContinuesPastRejectedCompany(t *testing.T) {
	db, conn := testDatabase(t)
	ctx := context.Background()
	if _, err := conn.Exec(ctx, `
CREATE FUNCTION reject_company_one_job() RETURNS trigger AS $$
BEGIN
    IF NEW.company_id = 1 THEN
        RAISE EXCEPTION 'rejected company one job' USING ERRCODE = '22021';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql`); err != nil {
		t.Fatalf("create trigger function: %v", err)
	}
	if _, err := conn.Exec(ctx, `
CREATE TRIGGER reject_company_one_job BEFORE INSERT OR UPDATE ON jobs
FOR EACH ROW EXECUTE FUNCTION reject_company_one_job()`); err != nil {
		t.Fatalf("create trigger: %v", err)
	}
	t.Cleanup(func() {
		if _, err := conn.Exec(context.Background(), "DROP TRIGGER IF EXISTS reject_company_one_job ON jobs"); err != nil {
			t.Errorf("drop trigger: %v", err)
		}
		if _, err := conn.Exec(context.Background(), "DROP FUNCTION IF EXISTS reject_company_one_job()"); err != nil {
			t.Errorf("drop function: %v", err)
		}
	})

	oneSite := newFeedSite(t, jobsFeed(jobItem{guid: "job-1", title: "Engineer One", city: "HELSINKI", country: "Finland"}))
	threeSite := newFeedSite(t, jobsFeed(jobItem{guid: "job-3", title: "Engineer Three", city: "HELSINKI", country: "Finland"}))
	oneURL := oneSite.server.URL
	threeURL := threeSite.server.URL
	rows := []members.Row{
		{ID: 1, Title: "Acme Oy", Type: "päätoimipaikka", StreetAddress1: "Testikatu 1", PostalCode: "00100", City: "HELSINKI", WebsiteURL: &oneURL},
		{ID: 3, Title: "Beta Oy", Type: "päätoimipaikka", StreetAddress1: "Testikatu 3", PostalCode: "00100", City: "HELSINKI", WebsiteURL: &threeURL},
	}
	csv := writeCareers(t,
		careersRow{id: "1", name: "Acme Oy", url: oneURL + "/careers"},
		careersRow{id: "3", name: "Beta Oy", url: threeURL + "/careers"},
	)
	deps := testDepsWithFeeds(t, db, &fakeGeocoder{}, rows, csv, localFeeds())

	report, err := Run(ctx, deps)
	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}
	if report.FeedsFailed != 1 {
		t.Errorf("FeedsFailed = %d, want 1", report.FeedsFailed)
	}
	if got := count(t, conn, "SELECT count(*) FROM jobs WHERE company_id = 1"); got != 0 {
		t.Errorf("company 1 jobs = %d, want 0", got)
	}
	if got := count(t, conn, "SELECT count(*) FROM jobs WHERE company_id = 3 AND guid = 'job-3'"); got != 1 {
		t.Errorf("company 3 job = %d, want 1", got)
	}
}

func TestRunSavesJobSkills(t *testing.T) {
	db, conn := testDatabase(t)
	geocoder := &fakeGeocoder{}
	feed := jobsFeed(jobItem{
		guid:        "job-a",
		title:       "Engineer",
		city:        "TURKU",
		country:     "Finland",
		description: "<ul><li>Go</li><li>React</li></ul>",
	})
	site := newFeedSite(t, feed)
	rows := companyRows(site.server.URL)
	csv := careersURLRow(t, site)

	firstRun := time.Date(2026, 11, 26, 3, 0, 0, 0, time.UTC)
	deps := testDepsWithFeeds(t, db, geocoder, rows, csv, localFeeds())
	deps.Now = firstRun

	if _, err := Run(context.Background(), deps); err != nil {
		t.Fatalf("first run: %v", err)
	}
	if got := jobSkills(t, conn, "job-a"); !slices.Equal(got, []string{"Go", "React"}) {
		t.Errorf("skills after first run = %v, want [Go React]", got)
	}

	site.setFeed(jobsFeed(jobItem{
		guid:        "job-a",
		title:       "Engineer",
		city:        "TURKU",
		country:     "Finland",
		description: "<p>Java</p>",
	}))
	deps.Now = firstRun.Add(24 * time.Hour)
	if _, err := Run(context.Background(), deps); err != nil {
		t.Fatalf("second run: %v", err)
	}
	if got := jobSkills(t, conn, "job-a"); !slices.Equal(got, []string{"Java"}) {
		t.Errorf("skills after second run = %v, want [Java]", got)
	}

	site.setFeed(jobsFeed(jobItem{
		guid:    "job-a",
		title:   "Open application",
		city:    "TURKU",
		country: "Finland",
	}))
	deps.Now = firstRun.Add(48 * time.Hour)
	if _, err := Run(context.Background(), deps); err != nil {
		t.Fatalf("third run: %v", err)
	}
	if got := jobSkills(t, conn, "job-a"); len(got) != 0 {
		t.Errorf("skills after third run = %v, want none", got)
	}
	if got := count(t, conn, "SELECT count(*) FROM jobs WHERE guid = 'job-a' AND skills = '{}'::text[]"); got != 1 {
		t.Error("jobs.skills is not the empty array")
	}
}

func TestRunKeepsDescriptionWhenFeedHasNone(t *testing.T) {
	db, conn := testDatabase(t)
	geocoder := &fakeGeocoder{}
	site := newFeedSite(t, jobsFeed(jobItem{
		guid:        "job-a",
		title:       "Engineer",
		city:        "TURKU",
		country:     "Finland",
		description: "<p>Build services with Go.</p>",
	}))
	rows := companyRows(site.server.URL)
	csv := careersURLRow(t, site)

	firstRun := time.Date(2026, 11, 26, 3, 0, 0, 0, time.UTC)
	deps := testDepsWithFeeds(t, db, geocoder, rows, csv, localFeeds())
	deps.Now = firstRun
	if _, err := Run(context.Background(), deps); err != nil {
		t.Fatalf("first run: %v", err)
	}
	if got := jobDescription(t, conn, "job-a"); got != "Build services with Go." {
		t.Fatalf("description after first run = %q", got)
	}

	site.setFeed(jobsFeed(jobItem{guid: "job-a", title: "Engineer", city: "TURKU", country: "Finland"}))
	deps.Now = firstRun.Add(24 * time.Hour)
	if _, err := Run(context.Background(), deps); err != nil {
		t.Fatalf("second run: %v", err)
	}
	if got := jobDescription(t, conn, "job-a"); got != "Build services with Go." {
		t.Errorf("description after empty feed = %q, want kept", got)
	}
}

func TestRunReadsSmartRecruitersPageOnce(t *testing.T) {
	db, conn := testDatabase(t)
	pageFixture, err := os.ReadFile(filepath.Join("..", "feeds", "testdata", "smartrecruiters-job.html"))
	if err != nil {
		t.Fatalf("read page fixture: %v", err)
	}
	feed := `{"totalFound":2,"content":[{"id":"744000168167359","name":"Talent Acquisition Specialist","company":{"identifier":"IFS1"},"releasedDate":"2026-12-21T06:38:21.679Z","location":{"city":"Helsinki","country":"fi","remote":false,"hybrid":false,"fullLocation":"Helsinki, Finland"}},{"id":"2","name":"Open application","company":{"identifier":"IFS1"},"releasedDate":"2026-12-21T06:38:21.679Z","location":{"city":"Helsinki","country":"fi","remote":false,"hybrid":false,"fullLocation":"Helsinki, Finland"}}]}`
	var pageRequests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/robots.txt":
			_, _ = io.WriteString(w, "User-agent: *\nAllow: /\n")
		case "/v1/companies/IFS1/postings":
			_, _ = io.WriteString(w, feed)
		case "/IFS1/744000168167359":
			pageRequests.Add(1)
			_, _ = w.Write(pageFixture)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)

	target, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("parse test server URL: %v", err)
	}
	client := &http.Client{Transport: rewriteTransport{target: target}}
	careersPath := writeCareers(t, careersRow{id: "1", name: "Acme Oy", url: "https://careers.smartrecruiters.com/IFS1"})
	deps := testDepsWithFeeds(t, db, &fakeGeocoder{}, companyRows("https://acme.example"), careersPath, &feeds.Client{HTTP: client})
	deps.Now = time.Date(2026, 12, 3, 3, 0, 0, 0, time.UTC)

	report, err := Run(context.Background(), deps)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	if report.JobsOpen != 2 || report.DescriptionsFailed != 0 {
		t.Fatalf("report = %+v, want 2 jobs and no description failures", report)
	}
	if got := pageRequests.Load(); got != 1 {
		t.Fatalf("page requests = %d, want 1", got)
	}
	description := jobDescription(t, conn, "744000168167359")
	if !strings.Contains(description, "IFS is a billion-dollar revenue company") || strings.Contains(description, "<") {
		t.Fatalf("description = %q, want plain text from the job page", description)
	}
	if got := jobDescription(t, conn, "2"); got != "" {
		t.Errorf("open application description = %q, want empty", got)
	}

	deps.Now = deps.Now.Add(24 * time.Hour)
	report, err = Run(context.Background(), deps)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if got := pageRequests.Load(); got != 1 {
		t.Errorf("page requests after second run = %d, want still 1", got)
	}
	if got := jobDescription(t, conn, "744000168167359"); got != description {
		t.Errorf("description after second run changed to %q", got)
	}
}

func TestRunReadsEachAdOnce(t *testing.T) {
	db, conn := testDatabase(t)
	aiServer, requests := newAIReplyServer(t, `{"field":"software","level":"mid","must_have":[["Java"]],"nice_to_have":[],"employment_type":"contract","outsourced":false}`)
	site := newFeedSite(t, jobsFeed(
		jobItem{guid: "job-a", title: "Backend Developer", city: "TURKU", country: "Finland", description: "<p>Build services with Java.</p>"},
		jobItem{guid: "job-b", title: "Backend Developer", city: "TURKU", country: "Finland", description: "<p>Build services with Java.</p>"},
	))
	deps := testDepsWithFeeds(t, db, &fakeGeocoder{}, companyRows(site.server.URL), careersURLRow(t, site), localFeeds())
	deps.Requirements = testRequirementsReader(aiServer)
	deps.Now = time.Date(2026, 12, 3, 3, 0, 0, 0, time.UTC)

	report, err := Run(context.Background(), deps)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	if report.RequirementsRead != 1 || report.RequirementsFailed != 0 {
		t.Fatalf("report = %+v, want 1 ad read and 0 failed", report)
	}
	if got := requests.Load(); got != 1 {
		t.Fatalf("AI requests = %d, want 1 for both jobs", got)
	}
	if got := count(t, conn, "SELECT count(*) FROM job_requirements"); got != 1 {
		t.Fatalf("job_requirements rows = %d, want 1", got)
	}
	var field, level, employmentType string
	var outsourced bool
	var mustHave []byte
	if err := conn.QueryRow(context.Background(), "SELECT field, level, must_have, employment_type, outsourced FROM job_requirements").Scan(&field, &level, &mustHave, &employmentType, &outsourced); err != nil {
		t.Fatalf("read requirements: %v", err)
	}
	if field != "software" || level != "mid" || !strings.Contains(string(mustHave), `"Java"`) || employmentType != "contract" || outsourced {
		t.Errorf("stored requirements = %s/%s/%s/%s/%v", field, level, mustHave, employmentType, outsourced)
	}

	deps.Now = deps.Now.Add(24 * time.Hour)
	report, err = Run(context.Background(), deps)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if got := requests.Load(); got != 1 {
		t.Errorf("AI requests after second run = %d, want still 1", got)
	}
	if report.RequirementsRead != 0 || report.RequirementsFailed != 0 {
		t.Errorf("second report = %+v, want no reads", report)
	}
}

func TestRunLimitsAdsReadPerCompany(t *testing.T) {
	db, conn := testDatabase(t)
	aiServer, requests := newAIReplyServer(t, `{"field":"software","level":"mid","must_have":[["Java"]],"nice_to_have":[],"employment_type":"contract","outsourced":false}`)
	items := make([]jobItem, 0, 51)
	for i := 0; i < 51; i++ {
		items = append(items, jobItem{
			guid:        fmt.Sprintf("job-%02d", i),
			title:       fmt.Sprintf("Backend Developer %02d", i),
			city:        "TURKU",
			country:     "Finland",
			description: fmt.Sprintf("<p>Build services %02d with Java.</p>", i),
		})
	}
	site := newFeedSite(t, jobsFeed(items...))
	deps := testDepsWithFeeds(t, db, &fakeGeocoder{}, companyRows(site.server.URL), careersURLRow(t, site), localFeeds())
	deps.Requirements = testRequirementsReader(aiServer)
	deps.Now = time.Date(2026, 12, 3, 3, 0, 0, 0, time.UTC)

	report, err := Run(context.Background(), deps)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	if got := requests.Load(); got != 50 || report.RequirementsRead != 50 {
		t.Fatalf("first run made %d AI requests and read %d ads, want 50 and 50", got, report.RequirementsRead)
	}

	deps.Now = deps.Now.Add(24 * time.Hour)
	report, err = Run(context.Background(), deps)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if got := requests.Load(); got != 51 || report.RequirementsRead != 1 {
		t.Fatalf("after second run made %d AI requests and read %d ads, want 51 and 1", got, report.RequirementsRead)
	}
	if got := count(t, conn, "SELECT count(*) FROM job_requirements"); got != 51 {
		t.Errorf("job_requirements rows = %d, want 51", got)
	}
}

func TestRunRereadsChangedAd(t *testing.T) {
	db, conn := testDatabase(t)
	aiServer, requests := newAIReplyServer(t, `{"field":"software","level":"mid","must_have":[["Java"]],"nice_to_have":[],"employment_type":"contract","outsourced":false}`)
	site := newFeedSite(t, jobsFeed(jobItem{guid: "job-a", title: "Backend Developer", city: "TURKU", country: "Finland", description: "<p>Build services with Java.</p>"}))
	deps := testDepsWithFeeds(t, db, &fakeGeocoder{}, companyRows(site.server.URL), careersURLRow(t, site), localFeeds())
	deps.Requirements = testRequirementsReader(aiServer)
	deps.Now = time.Date(2026, 12, 3, 3, 0, 0, 0, time.UTC)

	if _, err := Run(context.Background(), deps); err != nil {
		t.Fatalf("first run: %v", err)
	}
	if got := requests.Load(); got != 1 {
		t.Fatalf("AI requests = %d, want 1", got)
	}

	site.setFeed(jobsFeed(jobItem{guid: "job-a", title: "Backend Developer", city: "TURKU", country: "Finland", description: "<p>Build services with Kotlin.</p>"}))
	deps.Now = deps.Now.Add(24 * time.Hour)
	report, err := Run(context.Background(), deps)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if got := requests.Load(); got != 2 {
		t.Errorf("AI requests after change = %d, want 2", got)
	}
	if report.RequirementsRead != 1 || report.RequirementsFailed != 0 {
		t.Errorf("second report = %+v, want 1 ad read", report)
	}
	if got := count(t, conn, "SELECT count(*) FROM job_requirements"); got != 2 {
		t.Errorf("job_requirements rows = %d, want 2", got)
	}
}

func TestRunRereadsAdsWithoutEmploymentType(t *testing.T) {
	db, conn := testDatabase(t)
	aiServer, requests := newAIReplyServer(t, `{"field":"software","level":"mid","must_have":[["Java"]],"nice_to_have":[],"employment_type":"freelance","outsourced":true}`)
	site := newFeedSite(t, jobsFeed(jobItem{guid: "job-a", title: "Backend Developer", city: "TURKU", country: "Finland", description: "<p>Build services with Java.</p>"}))
	deps := testDepsWithFeeds(t, db, &fakeGeocoder{}, companyRows(site.server.URL), careersURLRow(t, site), localFeeds())
	deps.Requirements = testRequirementsReader(aiServer)
	deps.Now = time.Date(2026, 12, 3, 3, 0, 0, 0, time.UTC)

	if _, err := Run(context.Background(), deps); err != nil {
		t.Fatalf("first run: %v", err)
	}
	if got := requests.Load(); got != 1 {
		t.Fatalf("AI requests = %d, want 1", got)
	}

	if _, err := conn.Exec(context.Background(), "UPDATE job_requirements SET employment_type = NULL, outsourced = NULL"); err != nil {
		t.Fatalf("clear employment type: %v", err)
	}

	deps.Now = deps.Now.Add(24 * time.Hour)
	if _, err := Run(context.Background(), deps); err != nil {
		t.Fatalf("second run: %v", err)
	}
	if got := requests.Load(); got != 2 {
		t.Errorf("AI requests after second run = %d, want 2", got)
	}
	if got := count(t, conn, "SELECT count(*) FROM job_requirements"); got != 1 {
		t.Fatalf("job_requirements rows = %d, want 1", got)
	}
	var employmentType string
	var outsourced bool
	if err := conn.QueryRow(context.Background(), "SELECT employment_type, outsourced FROM job_requirements").Scan(&employmentType, &outsourced); err != nil {
		t.Fatalf("read requirements: %v", err)
	}
	if employmentType != "freelance" || !outsourced {
		t.Errorf("stored employment type = %s/%v, want freelance/true", employmentType, outsourced)
	}

	deps.Now = deps.Now.Add(24 * time.Hour)
	if _, err := Run(context.Background(), deps); err != nil {
		t.Fatalf("third run: %v", err)
	}
	if got := requests.Load(); got != 2 {
		t.Errorf("AI requests after third run = %d, want still 2", got)
	}
}

func TestRunSendsCompanyName(t *testing.T) {
	db, _ := testDatabase(t)
	var userMessage string
	aiServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Messages []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode request: %v", err)
		}
		if len(body.Messages) == 2 {
			userMessage = body.Messages[1].Content
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, aiCompletion(`{"field":"software","level":"mid","must_have":[["Java"]],"nice_to_have":[],"employment_type":"contract","outsourced":false}`))
	}))
	t.Cleanup(aiServer.Close)
	site := newFeedSite(t, jobsFeed(jobItem{guid: "job-a", title: "Backend Developer", city: "TURKU", country: "Finland", description: "<p>Build services with Java.</p>"}))
	deps := testDepsWithFeeds(t, db, &fakeGeocoder{}, companyRows(site.server.URL), careersURLRow(t, site), localFeeds())
	deps.Requirements = testRequirementsReader(aiServer)
	deps.Now = time.Date(2026, 12, 3, 3, 0, 0, 0, time.UTC)

	if _, err := Run(context.Background(), deps); err != nil {
		t.Fatalf("run: %v", err)
	}
	if !strings.HasPrefix(userMessage, "Company: Acme Oy\nTitle: Backend Developer") {
		t.Errorf("user message = %q, want it to start with Company: Acme Oy and the title", userMessage)
	}
}

func TestRunSkipsOpenApplications(t *testing.T) {
	db, conn := testDatabase(t)
	aiServer, requests := newAIReplyServer(t, `{"field":"software","level":"mid","must_have":[],"nice_to_have":[],"employment_type":"contract","outsourced":false}`)
	site := newFeedSite(t, jobsFeed(jobItem{guid: "job-open", title: "Open application", city: "TURKU", country: "Finland", description: "<p>Tell us about yourself.</p>"}))
	deps := testDepsWithFeeds(t, db, &fakeGeocoder{}, companyRows(site.server.URL), careersURLRow(t, site), localFeeds())
	deps.Requirements = testRequirementsReader(aiServer)
	deps.Now = time.Date(2026, 12, 3, 3, 0, 0, 0, time.UTC)

	report, err := Run(context.Background(), deps)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if got := requests.Load(); got != 0 {
		t.Errorf("AI requests = %d, want 0 for an open application", got)
	}
	if report.RequirementsRead != 0 || report.RequirementsFailed != 0 {
		t.Errorf("report = %+v, want no reads", report)
	}
	if got := count(t, conn, "SELECT count(*) FROM job_requirements"); got != 0 {
		t.Errorf("job_requirements rows = %d, want 0", got)
	}
}

func TestRunSurvivesAIFailure(t *testing.T) {
	db, conn := testDatabase(t)
	var requests atomic.Int32
	aiServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = io.WriteString(w, `{"error":{"message":"upstream failed"}}`)
	}))
	t.Cleanup(aiServer.Close)
	site := newFeedSite(t, jobsFeed(jobItem{guid: "job-a", title: "Backend Developer", city: "TURKU", country: "Finland", description: "<p>Build services with Java.</p>"}))
	deps := testDepsWithFeeds(t, db, &fakeGeocoder{}, companyRows(site.server.URL), careersURLRow(t, site), localFeeds())
	deps.Requirements = testRequirementsReader(aiServer)
	deps.Now = time.Date(2026, 12, 3, 3, 0, 0, 0, time.UTC)

	report, err := Run(context.Background(), deps)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if report.JobsOpen != 1 {
		t.Errorf("JobsOpen = %d, want 1", report.JobsOpen)
	}
	if report.RequirementsFailed != 1 || report.RequirementsRead != 0 {
		t.Errorf("report = %+v, want 1 failed read", report)
	}
	if got := requests.Load(); got != 1 {
		t.Errorf("AI requests = %d, want 1", got)
	}
	if got := count(t, conn, "SELECT count(*) FROM jobs"); got != 1 {
		t.Errorf("jobs in database = %d, want 1", got)
	}
	if got := count(t, conn, "SELECT count(*) FROM job_requirements"); got != 0 {
		t.Errorf("job_requirements rows = %d, want 0", got)
	}
}

func TestRunStopsOnAccountError(t *testing.T) {
	db, conn := testDatabase(t)
	var requests atomic.Int32
	secondArrived := make(chan struct{})
	aiServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch requests.Add(1) {
		case 1:
			select {
			case <-secondArrived:
			case <-time.After(5 * time.Second):
			}
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = io.WriteString(w, `{"error":{"message":"bad key"}}`)
		case 2:
			close(secondArrived)
			_, _ = io.Copy(io.Discard, r.Body)
			<-r.Context().Done()
		default:
			_, _ = io.Copy(io.Discard, r.Body)
			<-r.Context().Done()
		}
	}))
	t.Cleanup(aiServer.Close)
	site := newFeedSite(t, jobsFeed(
		jobItem{guid: "job-a", title: "Backend Developer", city: "TURKU", country: "Finland", description: "<p>Build services with Java.</p>"},
		jobItem{guid: "job-b", title: "Data Engineer", city: "TURKU", country: "Finland", description: "<p>Build pipelines with Python.</p>"},
	))
	var logOutput strings.Builder
	deps := testDepsWithFeeds(t, db, &fakeGeocoder{}, companyRows(site.server.URL), careersURLRow(t, site), localFeeds())
	deps.Requirements = testRequirementsReader(aiServer)
	deps.Now = time.Date(2026, 12, 3, 3, 0, 0, 0, time.UTC)
	deps.Log = slog.New(slog.NewTextHandler(&logOutput, nil))

	report, err := Run(context.Background(), deps)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if report.JobsOpen != 2 {
		t.Errorf("JobsOpen = %d, want 2", report.JobsOpen)
	}
	if got := count(t, conn, "SELECT count(*) FROM jobs"); got != 2 {
		t.Errorf("jobs in database = %d, want 2", got)
	}
	if report.RequirementsRead != 0 {
		t.Errorf("RequirementsRead = %d, want 0", report.RequirementsRead)
	}
	if got := strings.Count(logOutput.String(), "openrouter refused the account; stopping new ad reads"); got != 1 {
		t.Errorf("account warnings = %d, want 1; log: %s", got, logOutput.String())
	}
}

func TestRunWithoutReader(t *testing.T) {
	db, conn := testDatabase(t)
	site := newFeedSite(t, jobsFeed(jobItem{guid: "job-a", title: "Backend Developer", city: "TURKU", country: "Finland", description: "<p>Build services with Java.</p>"}))
	var logOutput strings.Builder
	deps := testDepsWithFeeds(t, db, &fakeGeocoder{}, companyRows(site.server.URL), careersURLRow(t, site), localFeeds())
	deps.Now = time.Date(2026, 12, 3, 3, 0, 0, 0, time.UTC)
	deps.Log = slog.New(slog.NewTextHandler(&logOutput, nil))

	report, err := Run(context.Background(), deps)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if report.JobsOpen != 1 {
		t.Errorf("JobsOpen = %d, want 1", report.JobsOpen)
	}
	if report.RequirementsRead != 0 || report.RequirementsFailed != 0 {
		t.Errorf("report = %+v, want no reads", report)
	}
	if got := strings.Count(logOutput.String(), "requirements reader is not configured"); got != 1 {
		t.Errorf("configuration warnings = %d, want 1; log: %s", got, logOutput.String())
	}
	if got := count(t, conn, "SELECT count(*) FROM job_requirements"); got != 0 {
		t.Errorf("job_requirements rows = %d, want 0", got)
	}
}

func TestSaveRequirementsWithoutSkills(t *testing.T) {
	db, conn := testDatabase(t)
	at := time.Date(2026, 12, 3, 3, 0, 0, 0, time.UTC)
	if err := db.SaveRequirements(context.Background(), "hash-1", requirements.Requirements{Field: "software", Level: "mid"}, at); err != nil {
		t.Fatalf("save requirements: %v", err)
	}
	var mustHave string
	var niceToHave []string
	var readAt time.Time
	if err := conn.QueryRow(context.Background(), "SELECT must_have::text, nice_to_have, read_at FROM job_requirements WHERE content_hash = 'hash-1'").Scan(&mustHave, &niceToHave, &readAt); err != nil {
		t.Fatalf("read requirements: %v", err)
	}
	if mustHave != "[]" {
		t.Errorf("must_have = %s, want []", mustHave)
	}
	if len(niceToHave) != 0 {
		t.Errorf("nice_to_have = %v, want empty", niceToHave)
	}
	if !readAt.Equal(at) {
		t.Errorf("read_at = %v, want %v", readAt, at)
	}
}

func aiCompletion(content string) string {
	body, err := json.Marshal(map[string]any{
		"choices": []map[string]any{{
			"finish_reason": "stop",
			"message":       map[string]string{"role": "assistant", "content": content},
		}},
	})
	if err != nil {
		panic(err)
	}
	return string(body)
}

func newAIReplyServer(t *testing.T, content string) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/chat/completions" {
			http.NotFound(w, r)
			return
		}
		requests.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, aiCompletion(content))
	}))
	t.Cleanup(server.Close)
	return server, &requests
}

func testRequirementsReader(server *httptest.Server) *requirements.Reader {
	return &requirements.Reader{
		HTTP:       server.Client(),
		BaseURL:    server.URL,
		Key:        "test-key",
		Model:      "test-model",
		RetryDelay: time.Millisecond,
	}
}

func TestRunKeepsFirstSeenAt(t *testing.T) {
	db, conn := testDatabase(t)
	geocoder := &fakeGeocoder{}
	feed := jobsFeed(jobItem{guid: "job-a", title: "Engineer", city: "TURKU", country: "Finland"})
	site := newFeedSite(t, feed)
	rows := companyRows(site.server.URL)
	csv := careersURLRow(t, site)

	firstRun := time.Date(2026, 11, 26, 3, 0, 0, 0, time.UTC)
	secondRun := firstRun.Add(24 * time.Hour)
	deps := testDepsWithFeeds(t, db, geocoder, rows, csv, localFeeds())
	deps.Now = firstRun

	if _, err := Run(context.Background(), deps); err != nil {
		t.Fatalf("first run: %v", err)
	}
	firstSeen := jobTime(t, conn, "job-a", "first_seen_at")

	deps.Now = secondRun
	report, err := Run(context.Background(), deps)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if report.JobsOpen != 1 || report.OpenedToday != 0 || report.ClosedToday != 0 {
		t.Fatalf("report is %+v, want 1 open and nothing opened or closed", report)
	}
	if got := count(t, conn, "SELECT count(*) FROM jobs"); got != 1 {
		t.Fatalf("jobs in database: %d, want 1", got)
	}
	if got := jobTime(t, conn, "job-a", "first_seen_at"); !got.Equal(firstSeen) {
		t.Errorf("first_seen_at moved from %v to %v", firstSeen, got)
	}
	if got := jobTime(t, conn, "job-a", "last_seen_at"); !got.Equal(secondRun) {
		t.Errorf("last_seen_at is %v, want %v", got, secondRun)
	}
}

func TestRunClosesVanishedJob(t *testing.T) {
	db, conn := testDatabase(t)
	geocoder := &fakeGeocoder{}
	withBoth := jobsFeed(
		jobItem{guid: "job-a", title: "Engineer", city: "TURKU", country: "Finland"},
		jobItem{guid: "job-b", title: "Designer", city: "HELSINKI", country: "Finland"},
	)
	site := newFeedSite(t, withBoth)
	rows := companyRows(site.server.URL)
	csv := careersURLRow(t, site)

	firstRun := time.Date(2026, 11, 26, 3, 0, 0, 0, time.UTC)
	deps := testDepsWithFeeds(t, db, geocoder, rows, csv, localFeeds())
	deps.Now = firstRun

	if _, err := Run(context.Background(), deps); err != nil {
		t.Fatalf("first run: %v", err)
	}
	firstSeen := jobTime(t, conn, "job-b", "first_seen_at")

	site.setFeed(jobsFeed(jobItem{guid: "job-a", title: "Engineer", city: "TURKU", country: "Finland"}))
	deps.Now = firstRun.Add(24 * time.Hour)
	report, err := Run(context.Background(), deps)
	if err != nil {
		t.Fatalf("run without job-b: %v", err)
	}
	if report.ClosedToday != 1 {
		t.Fatalf("closed today: %d, want 1", report.ClosedToday)
	}
	if !jobClosed(t, conn, "job-b") {
		t.Error("job-b is still open")
	}
	if jobClosed(t, conn, "job-a") {
		t.Error("job-a was closed")
	}

	site.setFeed(withBoth)
	deps.Now = firstRun.Add(48 * time.Hour)
	report, err = Run(context.Background(), deps)
	if err != nil {
		t.Fatalf("run with job-b restored: %v", err)
	}
	if report.ClosedToday != 0 || report.OpenedToday != 0 {
		t.Fatalf("report is %+v, want nothing opened or closed", report)
	}
	if jobClosed(t, conn, "job-b") {
		t.Error("job-b was not reopened")
	}
	if got := jobTime(t, conn, "job-b", "first_seen_at"); !got.Equal(firstSeen) {
		t.Errorf("first_seen_at moved from %v to %v", firstSeen, got)
	}
}

func TestRunEmptyCareersRowDropsFeed(t *testing.T) {
	db, conn := testDatabase(t)
	geocoder := &fakeGeocoder{}
	feed := jobsFeed(jobItem{guid: "job-a", title: "Engineer", city: "TURKU", country: "Finland"})
	site := newFeedSite(t, feed)
	rows := companyRows(site.server.URL)
	csv := careersURLRow(t, site)

	firstRun := time.Date(2026, 11, 26, 3, 0, 0, 0, time.UTC)
	deps := testDepsWithFeeds(t, db, geocoder, rows, csv, localFeeds())
	deps.Now = firstRun

	if _, err := Run(context.Background(), deps); err != nil {
		t.Fatalf("first run: %v", err)
	}
	if jobClosed(t, conn, "job-a") {
		t.Fatal("job-a is closed after the first run")
	}
	firstSeen := jobTime(t, conn, "job-a", "first_seen_at")

	ctx := context.Background()
	if _, err := conn.Exec(ctx, "UPDATE companies SET recruitee_feed_url = 'https://acme.example/api/offers/' WHERE id = 1"); err != nil {
		t.Fatalf("set recruitee feed: %v", err)
	}

	deps.CareersPath = writeCareers(t, careersRow{id: "1", name: "Acme Oy", url: ""})
	deps.Now = firstRun.Add(24 * time.Hour)
	if _, err := Run(context.Background(), deps); err != nil {
		t.Fatalf("empty URL run: %v", err)
	}
	if !jobClosed(t, conn, "job-a") {
		t.Error("job-a is still open after the empty careers row")
	}
	var feedKind, feedURL, teamtailorFeedURL, recruiteeFeedURL, checkedURL *string
	if err := conn.QueryRow(ctx, `
SELECT job_feed_kind, job_feed_url, teamtailor_feed_url, recruitee_feed_url, teamtailor_checked_careers_url
FROM companies WHERE id = 1`).Scan(&feedKind, &feedURL, &teamtailorFeedURL, &recruiteeFeedURL, &checkedURL); err != nil {
		t.Fatalf("read company feed: %v", err)
	}
	if feedKind != nil || feedURL != nil || teamtailorFeedURL != nil || recruiteeFeedURL != nil || checkedURL != nil {
		t.Errorf("company feed columns = %v %v %v %v %v, want all NULL", feedKind, feedURL, teamtailorFeedURL, recruiteeFeedURL, checkedURL)
	}

	if err := db.InitSchema(ctx); err != nil {
		t.Fatalf("init schema: %v", err)
	}
	if err := conn.QueryRow(ctx, "SELECT job_feed_url FROM companies WHERE id = 1").Scan(&feedURL); err != nil {
		t.Fatalf("read job feed after init schema: %v", err)
	}
	if feedURL != nil {
		t.Errorf("job_feed_url after init schema = %q, want NULL", *feedURL)
	}

	deps.CareersPath = csv
	deps.Now = firstRun.Add(48 * time.Hour)
	if _, err := Run(context.Background(), deps); err != nil {
		t.Fatalf("restored run: %v", err)
	}
	if jobClosed(t, conn, "job-a") {
		t.Error("job-a is still closed after restoring the careers row")
	}
	if got := jobTime(t, conn, "job-a", "first_seen_at"); !got.Equal(firstSeen) {
		t.Errorf("first_seen_at moved from %v to %v", firstSeen, got)
	}
}

func TestRunEmptyFeedClosesAll(t *testing.T) {
	db, conn := testDatabase(t)
	geocoder := &fakeGeocoder{}
	site := newFeedSite(t, jobsFeed(
		jobItem{guid: "job-a", title: "Engineer", city: "TURKU", country: "Finland"},
		jobItem{guid: "job-b", title: "Designer", city: "HELSINKI", country: "Finland"},
	))
	rows := companyRows(site.server.URL)
	csv := careersURLRow(t, site)

	firstRun := time.Date(2026, 11, 26, 3, 0, 0, 0, time.UTC)
	deps := testDepsWithFeeds(t, db, geocoder, rows, csv, localFeeds())
	deps.Now = firstRun

	if _, err := Run(context.Background(), deps); err != nil {
		t.Fatalf("first run: %v", err)
	}

	site.setFeed(jobsFeed())
	deps.Now = firstRun.Add(24 * time.Hour)
	report, err := Run(context.Background(), deps)
	if err != nil {
		t.Fatalf("empty feed run: %v", err)
	}
	if report.JobsOpen != 0 || report.ClosedToday != 2 {
		t.Fatalf("report is %+v, want 2 closed", report)
	}
	if got := count(t, conn, "SELECT count(*) FROM jobs WHERE closed_at IS NULL"); got != 0 {
		t.Errorf("open jobs: %d, want 0", got)
	}
}

func TestRunFeedFailureChangesNothing(t *testing.T) {
	db, conn := testDatabase(t)
	geocoder := &fakeGeocoder{}
	site := newFeedSite(t, jobsFeed(jobItem{guid: "job-a", title: "Engineer", city: "TURKU", country: "Finland"}))
	rows := companyRows(site.server.URL)
	csv := careersURLRow(t, site)

	firstRun := time.Date(2026, 11, 26, 3, 0, 0, 0, time.UTC)
	deps := testDepsWithFeeds(t, db, geocoder, rows, csv, localFeeds())
	deps.Now = firstRun

	if _, err := Run(context.Background(), deps); err != nil {
		t.Fatalf("first run: %v", err)
	}
	lastSeen := jobTime(t, conn, "job-a", "last_seen_at")

	site.setStatus(http.StatusInternalServerError)
	deps.Now = firstRun.Add(24 * time.Hour)
	report, err := Run(context.Background(), deps)
	if err != nil {
		t.Fatalf("failing feed run: %v", err)
	}
	if report.FeedsFailed != 1 || report.ClosedToday != 0 {
		t.Fatalf("report is %+v, want 1 failed feed and nothing closed", report)
	}
	if jobClosed(t, conn, "job-a") {
		t.Error("a failing feed closed its jobs")
	}
	if got := jobTime(t, conn, "job-a", "last_seen_at"); !got.Equal(lastSeen) {
		t.Errorf("last_seen_at moved from %v to %v", lastSeen, got)
	}
}

func TestRunDiscoversFeedOnce(t *testing.T) {
	db, conn := testDatabase(t)
	geocoder := &fakeGeocoder{}
	site := newFeedSite(t, jobsFeed(jobItem{guid: "job-a", title: "Engineer", city: "TURKU", country: "Finland"}))
	rows := companyRows(site.server.URL)
	csv := careersURLRow(t, site)

	firstRun := time.Date(2026, 11, 26, 3, 0, 0, 0, time.UTC)
	deps := testDepsWithFeeds(t, db, geocoder, rows, csv, localFeeds())
	deps.Now = firstRun

	report, err := Run(context.Background(), deps)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	if report.FeedsFound != 1 {
		t.Fatalf("first run found %d feeds, want 1", report.FeedsFound)
	}

	deps.Now = firstRun.Add(24 * time.Hour)
	report, err = Run(context.Background(), deps)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if report.FeedsFound != 0 {
		t.Fatalf("second run found %d feeds, want 0", report.FeedsFound)
	}
	if got := site.careersRequests.Load(); got != 1 {
		t.Fatalf("careers page fetched %d times, want 1", got)
	}
	if got := count(t, conn, "SELECT count(*) FROM jobs"); got != 1 {
		t.Fatalf("jobs in database: %d, want 1", got)
	}
}

func TestRunRechecksMissingFeed(t *testing.T) {
	db, conn := testDatabase(t)
	geocoder := &fakeGeocoder{}
	site := newFeedSite(t, jobsFeed(jobItem{guid: "job-a", title: "Engineer", city: "TURKU", country: "Finland"}))
	site.setStatus(http.StatusNotFound)
	rows := companyRows(site.server.URL)
	csv := careersURLRow(t, site)

	firstRun := time.Date(2026, 11, 26, 3, 0, 0, 0, time.UTC)
	deps := testDepsWithFeeds(t, db, geocoder, rows, csv, localFeeds())
	deps.Now = firstRun

	report, err := Run(context.Background(), deps)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	if report.FeedsFound != 0 {
		t.Fatalf("first run found %d feeds, want 0", report.FeedsFound)
	}
	careersRequests := site.careersRequests.Load()

	deps.RecheckFeeds = false
	deps.Now = firstRun.Add(24 * time.Hour)
	if _, err := Run(context.Background(), deps); err != nil {
		t.Fatalf("run without recheck: %v", err)
	}
	if got := site.careersRequests.Load(); got != careersRequests {
		t.Fatalf("careers page fetched %d times without recheck, want %d", got, careersRequests)
	}

	site.setStatus(http.StatusOK)
	deps.RecheckFeeds = true
	deps.Now = firstRun.Add(48 * time.Hour)
	report, err = Run(context.Background(), deps)
	if err != nil {
		t.Fatalf("recheck run: %v", err)
	}
	if report.FeedsFound != 1 {
		t.Fatalf("recheck run found %d feeds, want 1", report.FeedsFound)
	}
	if got := count(t, conn, "SELECT count(*) FROM jobs"); got != 1 {
		t.Fatalf("jobs in database: %d, want 1", got)
	}
}

func TestRunMarksUnreachableCareersPage(t *testing.T) {
	db, conn := testDatabase(t)
	geocoder := &fakeGeocoder{}
	site := newFeedSite(t, jobsFeed(jobItem{guid: "job-a", title: "Engineer", city: "TURKU", country: "Finland"}))
	site.setCareersStatus(http.StatusNotFound)
	rows := companyRows(site.server.URL)
	csv := careersURLRow(t, site)

	firstRun := time.Date(2026, 11, 26, 3, 0, 0, 0, time.UTC)
	deps := testDepsWithFeeds(t, db, geocoder, rows, csv, localFeeds())
	deps.Now = firstRun

	report, err := Run(context.Background(), deps)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	if report.FeedsFailed != 1 {
		t.Fatalf("first run failed %d feeds, want 1", report.FeedsFailed)
	}
	if got := count(t, conn, "SELECT count(*) FROM companies WHERE id = 1 AND careers_unreachable_at IS NOT NULL"); got != 1 {
		t.Fatalf("careers_unreachable_at set for %d companies, want 1", got)
	}

	site.setCareersStatus(http.StatusOK)
	deps.Now = firstRun.Add(24 * time.Hour)
	report, err = Run(context.Background(), deps)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if report.FeedsFound != 1 {
		t.Fatalf("second run found %d feeds, want 1", report.FeedsFound)
	}
	if got := count(t, conn, "SELECT count(*) FROM companies WHERE id = 1 AND careers_unreachable_at IS NOT NULL"); got != 0 {
		t.Fatalf("careers_unreachable_at set for %d companies, want 0", got)
	}
}

func TestRunReadsRecruiteeFeed(t *testing.T) {
	db, conn := testDatabase(t)
	geocoder := &fakeGeocoder{}
	website := "https://acme.example"
	rows := []members.Row{
		{
			ID:             1,
			Title:          "Acme Oy",
			Type:           "päätoimipaikka",
			StreetAddress1: "Testikatu 1",
			PostalCode:     "00100",
			City:           "HELSINKI",
			WebsiteURL:     &website,
		},
		{
			ID:             2,
			Title:          "Acme Oy Espoo",
			Type:           "toimipaikka",
			StreetAddress1: "Espookatu 2",
			PostalCode:     "02100",
			City:           "ESPOO",
		},
		{
			ID:             3,
			Title:          "Acme Oy Tampere",
			Type:           "toimipaikka",
			StreetAddress1: "Tamperekatu 3",
			PostalCode:     "33100",
			City:           "TAMPERE",
		},
	}

	fixture, err := os.ReadFile(filepath.Join("..", "feeds", "testdata", "offers.json"))
	if err != nil {
		t.Fatalf("read Recruitee fixture: %v", err)
	}

	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		switch r.URL.Path {
		case "/api/offers/":
			_, _ = w.Write(fixture)
		case "/robots.txt":
			_, _ = io.WriteString(w, "User-agent: *\nAllow: /\n")
		case "/careers":
			_, _ = io.WriteString(w, `<html><body>No feed here.</body></html>`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)

	target, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("parse test server URL: %v", err)
	}
	client := &http.Client{Transport: rewriteTransport{target: target}}

	careersPath := writeCareers(t, careersRow{id: "1", name: "Acme Oy", url: "https://acme.recruitee.com"})
	deps := testDepsWithFeeds(t, db, geocoder, rows, careersPath, &feeds.Client{HTTP: client})
	deps.Now = time.Date(2026, 12, 3, 3, 0, 0, 0, time.UTC)

	report, err := Run(context.Background(), deps)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	if report.FeedsFound != 1 {
		t.Fatalf("feeds found: %d, want 1", report.FeedsFound)
	}
	if report.FeedsFailed != 0 {
		t.Fatalf("feeds failed: %d, want 0", report.FeedsFailed)
	}
	if report.JobsOpen != 4 {
		t.Fatalf("jobs open: %d, want 4", report.JobsOpen)
	}
	if got := count(t, conn, "SELECT count(*) FROM jobs"); got != 4 {
		t.Fatalf("jobs in database: %d, want 4", got)
	}
	if got := requests.Load(); got != 2 {
		t.Fatalf("test server got %d requests, want the validation and fetch of the Recruitee feed", got)
	}

	assertJobLocations(t, conn, "2631808", []int64{1, 2, 3})
	assertJobLocations(t, conn, "2302073", []int64{1, 2, 3})
	assertJobLocations(t, conn, "2440987", nil)

	careersPath = writeCareers(t, careersRow{id: "1", name: "Acme Oy", url: "https://acme.example/careers"})
	deps.CareersPath = careersPath
	deps.Now = deps.Now.Add(24 * time.Hour)

	if _, err := Run(context.Background(), deps); err != nil {
		t.Fatalf("second run: %v", err)
	}

	var recruiteeFeed, jobFeed *string
	if err := conn.QueryRow(context.Background(), "SELECT recruitee_feed_url, job_feed_url FROM companies WHERE id = 1").Scan(&recruiteeFeed, &jobFeed); err != nil {
		t.Fatalf("read recruitee feed: %v", err)
	}
	if recruiteeFeed != nil {
		t.Fatalf("recruitee feed is %q, want it cleared", *recruiteeFeed)
	}
	if jobFeed != nil {
		t.Fatalf("job feed is %q, want it cleared", *jobFeed)
	}
}

func TestRunReadsGreenhouseBoard(t *testing.T) {
	db, conn := testDatabase(t)
	geocoder := &fakeGeocoder{}
	fixture, err := os.ReadFile(filepath.Join("..", "feeds", "testdata", "greenhouse.json"))
	if err != nil {
		t.Fatalf("read Greenhouse fixture: %v", err)
	}
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/boards/smartlyio/jobs" {
			http.NotFound(w, r)
			return
		}
		requests.Add(1)
		_, _ = w.Write(fixture)
	}))
	t.Cleanup(server.Close)

	target, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("parse test server URL: %v", err)
	}
	client := &http.Client{Transport: rewriteTransport{target: target}}
	website := "https://smartly.example"
	rows := []members.Row{{
		ID:             1,
		Title:          "Smartly Oy",
		Type:           "päätoimipaikka",
		StreetAddress1: "Testikatu 1",
		PostalCode:     "00100",
		City:           "HELSINKI",
		WebsiteURL:     &website,
	}}
	careersPath := writeCareers(t, careersRow{id: "1", name: "Smartly Oy", url: "https://job-boards.greenhouse.io/smartlyio"})
	deps := testDepsWithFeeds(t, db, geocoder, rows, careersPath, &feeds.Client{HTTP: client})
	deps.Now = time.Date(2026, 12, 3, 3, 0, 0, 0, time.UTC)

	report, err := Run(context.Background(), deps)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if report.FeedsFound != 1 || report.FeedsFailed != 0 || report.JobsOpen != 3 {
		t.Fatalf("report = %+v, want 1 feed, 0 failed and 3 jobs", report)
	}
	if got := requests.Load(); got != 2 {
		t.Fatalf("feed requested %d times, want validation and fetch", got)
	}
	if got := count(t, conn, "SELECT count(*) FROM jobs"); got != 3 {
		t.Fatalf("jobs in database: %d, want 3", got)
	}
	assertJobLocations(t, conn, "5790147004", []int64{1})
	assertJobLocations(t, conn, "6126653004", []int64{1})
	assertJobLocations(t, conn, "6271887004", nil)
	var feedURL, kind string
	if err := conn.QueryRow(context.Background(), "SELECT job_feed_url, job_feed_kind FROM companies WHERE id = 1").Scan(&feedURL, &kind); err != nil {
		t.Fatalf("read discovered feed: %v", err)
	}
	if feedURL != "https://boards-api.greenhouse.io/v1/boards/smartlyio/jobs?content=true" || kind != "greenhouse" {
		t.Errorf("discovered feed = %q, %q", feedURL, kind)
	}
}

const (
	hubKey          = "hubco"
	hubAdID         = "hub-ad-1"
	hubAdTwoID      = "hub-ad-2"
	hubListOne      = `{"total":1,"docs":[{"id":"hub-ad-1","company":{"key":"hubco"}}]}`
	hubListTwo      = `{"total":2,"docs":[{"id":"hub-ad-1","company":{"key":"hubco"}},{"id":"hub-ad-2","company":{"key":"other"}}]}`
	hubListOther    = `{"total":1,"docs":[{"id":"hub-ad-2","company":{"key":"other"}}]}`
	hubAdOne        = `{"doc":{"id":"hub-ad-1","title":"Hub Engineer","description":"<p>Build things with Go.</p>","isRemote":false,"scraped":false,"publishedAt":"2026-12-01T18:51:32.058Z","location":{"locality":"Helsinki","country":"Finland"}}}`
	hubAdTwo        = `{"doc":{"id":"hub-ad-2","title":"Other Engineer","description":"<p>Build things with Go.</p>","isRemote":false,"scraped":false,"publishedAt":"2026-12-01T18:51:32.058Z","location":{"locality":"Helsinki","country":"Finland"}}}`
	greenhouseBoard = `{"jobs":[{"id":101,"title":"Greenhouse Engineer","absolute_url":"https://job-boards.greenhouse.io/acmeco/jobs/101","location":{"name":"Helsinki, Finland"},"first_published":"2026-12-01T10:00:00Z","content":"<p>Build things with Go.</p>"}]}`
)

func TestRunReadsHubAd(t *testing.T) {
	db, conn := testDatabase(t)
	site := newHubSite(t, hubListOne)
	site.setAd(hubAdID, hubAdOne)
	deps := testDepsWithFeeds(t, db, &fakeGeocoder{}, nil, writeCareers(t), site.client)
	deps.Now = time.Date(2026, 12, 3, 3, 0, 0, 0, time.UTC)
	deps.FetchHub = func(context.Context) ([]thehub.Company, int, error) {
		return []thehub.Company{{Key: hubKey, Name: "Hub Co", Lat: 60.17, Lon: 24.94}}, 0, nil
	}

	report, err := Run(context.Background(), deps)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if report.HubJobsOpen != 1 || report.HubAdsFailed != 0 {
		t.Fatalf("report = %+v, want 1 hub job open and no failures", report)
	}
	if report.JobsOpen != 1 || report.OpenedToday != 1 {
		t.Errorf("report = %+v, want 1 job open and opened today", report)
	}
	if jobClosed(t, conn, hubAdID) {
		t.Fatal("hub job is closed")
	}
	assertJobLocations(t, conn, hubAdID, []int64{hubID(t, conn, hubKey)})
	var title, jobURL string
	if err := conn.QueryRow(context.Background(), "SELECT title, url FROM jobs WHERE guid = $1", hubAdID).Scan(&title, &jobURL); err != nil {
		t.Fatalf("read hub job: %v", err)
	}
	if title != "Hub Engineer" || jobURL != "https://thehub.io/jobs/"+hubAdID {
		t.Errorf("hub job = %q %q", title, jobURL)
	}
}

func TestRunHubAdSkippedWhenCompanyHasFeed(t *testing.T) {
	db, conn := testDatabase(t)
	site := newHubSite(t, hubListOne)
	site.setAd(hubAdID, hubAdOne)
	site.setBoard("acmeco", greenhouseBoard)
	careersPath := writeCareers(t, careersRow{id: "thehub:" + hubKey, name: "Hub Co", url: "https://job-boards.greenhouse.io/acmeco"})
	deps := testDepsWithFeeds(t, db, &fakeGeocoder{}, nil, careersPath, site.client)
	deps.Now = time.Date(2026, 12, 3, 3, 0, 0, 0, time.UTC)
	deps.FetchHub = func(context.Context) ([]thehub.Company, int, error) {
		return []thehub.Company{{Key: hubKey, Name: "Hub Co", Lat: 60.17, Lon: 24.94}}, 0, nil
	}

	report, err := Run(context.Background(), deps)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if report.FeedsFailed != 0 || report.HubAdsFailed != 0 || report.HubJobsOpen != 0 {
		t.Fatalf("report = %+v, want no failures and no hub jobs", report)
	}
	if got := site.adRequestsFor(hubAdID); got != 0 {
		t.Errorf("hub ad requested %d times, want 0", got)
	}
	if got := count(t, conn, "SELECT count(*) FROM jobs"); got != 1 {
		t.Fatalf("jobs in database: %d, want 1", got)
	}
	if got := count(t, conn, "SELECT count(*) FROM jobs WHERE guid = '"+hubAdID+"'"); got != 0 {
		t.Errorf("hub ad jobs in database: %d, want 0", got)
	}
	if jobClosed(t, conn, "101") {
		t.Error("feed job is closed")
	}
}

func TestRunHubAdClosesWhenCareersRowAdded(t *testing.T) {
	db, conn := testDatabase(t)
	site := newHubSite(t, hubListOne)
	site.setAd(hubAdID, hubAdOne)
	site.setBoard("acmeco", greenhouseBoard)
	deps := testDepsWithFeeds(t, db, &fakeGeocoder{}, nil, writeCareers(t), site.client)
	firstRun := time.Date(2026, 12, 3, 3, 0, 0, 0, time.UTC)
	deps.Now = firstRun
	deps.FetchHub = func(context.Context) ([]thehub.Company, int, error) {
		return []thehub.Company{{Key: hubKey, Name: "Hub Co", Lat: 60.17, Lon: 24.94}}, 0, nil
	}
	if _, err := Run(context.Background(), deps); err != nil {
		t.Fatalf("first run: %v", err)
	}
	if jobClosed(t, conn, hubAdID) {
		t.Fatal("hub job is closed after the first run")
	}

	deps.CareersPath = writeCareers(t, careersRow{id: "thehub:" + hubKey, name: "Hub Co", url: "https://job-boards.greenhouse.io/acmeco"})
	deps.Now = firstRun.Add(24 * time.Hour)
	report, err := Run(context.Background(), deps)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if report.HubJobsOpen != 0 || report.HubAdsFailed != 0 || report.FeedsFailed != 0 {
		t.Fatalf("report = %+v, want no failures and no hub jobs", report)
	}
	if !jobClosed(t, conn, hubAdID) {
		t.Error("hub job is still open")
	}
	if jobClosed(t, conn, "101") {
		t.Error("feed job is closed")
	}
	if got := site.adRequestsFor(hubAdID); got != 1 {
		t.Errorf("hub ad requested %d times, want 1", got)
	}
}

func TestRunHubAdClosesWhenLeavesList(t *testing.T) {
	db, conn := testDatabase(t)
	site := newHubSite(t, hubListTwo)
	site.setAd(hubAdID, hubAdOne)
	site.setAd(hubAdTwoID, hubAdTwo)
	deps := testDepsWithFeeds(t, db, &fakeGeocoder{}, nil, writeCareers(t), site.client)
	firstRun := time.Date(2026, 12, 3, 3, 0, 0, 0, time.UTC)
	deps.Now = firstRun
	deps.FetchHub = func(context.Context) ([]thehub.Company, int, error) {
		return []thehub.Company{
			{Key: hubKey, Name: "Hub Co", Lat: 60.17, Lon: 24.94},
			{Key: "other", Name: "Other Oy", Lat: 60.18, Lon: 24.95},
		}, 0, nil
	}
	report, err := Run(context.Background(), deps)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	if report.HubJobsOpen != 2 {
		t.Fatalf("first report = %+v, want 2 hub jobs", report)
	}

	site.setList(hubListOther)
	deps.Now = firstRun.Add(24 * time.Hour)
	report, err = Run(context.Background(), deps)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if report.HubJobsOpen != 1 || report.ClosedToday != 1 || report.HubAdsFailed != 0 {
		t.Fatalf("report = %+v, want 1 hub job open, 1 closed and no failures", report)
	}
	if !jobClosed(t, conn, hubAdID) {
		t.Error("vanished hub job is still open")
	}
	if jobClosed(t, conn, hubAdTwoID) {
		t.Error("remaining hub job is closed")
	}
	if got := site.adRequestsFor(hubAdID); got != 1 {
		t.Errorf("removed hub ad requested %d times, want 1", got)
	}
}

func TestRunHubAdsListFailureKeepsJobs(t *testing.T) {
	db, conn := testDatabase(t)
	site := newHubSite(t, hubListOne)
	site.setAd(hubAdID, hubAdOne)
	deps := testDepsWithFeeds(t, db, &fakeGeocoder{}, nil, writeCareers(t), site.client)
	firstRun := time.Date(2026, 12, 3, 3, 0, 0, 0, time.UTC)
	deps.Now = firstRun
	deps.FetchHub = func(context.Context) ([]thehub.Company, int, error) {
		return []thehub.Company{{Key: hubKey, Name: "Hub Co", Lat: 60.17, Lon: 24.94}}, 0, nil
	}
	if _, err := Run(context.Background(), deps); err != nil {
		t.Fatalf("first run: %v", err)
	}
	lastSeen := jobTime(t, conn, hubAdID, "last_seen_at")

	site.setListStatus(http.StatusInternalServerError)
	deps.Now = firstRun.Add(24 * time.Hour)
	report, err := Run(context.Background(), deps)
	if err != nil {
		t.Fatalf("failing list run: %v", err)
	}
	if report.HubAdsFailed != 1 {
		t.Fatalf("report = %+v, want 1 hub ads failure", report)
	}
	if jobClosed(t, conn, hubAdID) {
		t.Error("failing hub ads list closed its job")
	}
	if got := jobTime(t, conn, hubAdID, "last_seen_at"); !got.Equal(lastSeen) {
		t.Errorf("last_seen_at moved from %v to %v", lastSeen, got)
	}
}

func TestRunHubAdFailureKeepsJobs(t *testing.T) {
	db, conn := testDatabase(t)
	site := newHubSite(t, hubListOne)
	site.setAd(hubAdID, hubAdOne)
	deps := testDepsWithFeeds(t, db, &fakeGeocoder{}, nil, writeCareers(t), site.client)
	firstRun := time.Date(2026, 12, 3, 3, 0, 0, 0, time.UTC)
	deps.Now = firstRun
	deps.FetchHub = func(context.Context) ([]thehub.Company, int, error) {
		return []thehub.Company{{Key: hubKey, Name: "Hub Co", Lat: 60.17, Lon: 24.94}}, 0, nil
	}
	if _, err := Run(context.Background(), deps); err != nil {
		t.Fatalf("first run: %v", err)
	}
	lastSeen := jobTime(t, conn, hubAdID, "last_seen_at")

	site.setAdStatus(hubAdID, http.StatusInternalServerError)
	deps.Now = firstRun.Add(24 * time.Hour)
	report, err := Run(context.Background(), deps)
	if err != nil {
		t.Fatalf("failing ad run: %v", err)
	}
	if report.HubAdsFailed != 1 {
		t.Fatalf("report = %+v, want 1 hub ads failure", report)
	}
	if jobClosed(t, conn, hubAdID) {
		t.Error("failing hub ad closed its job")
	}
	if got := jobTime(t, conn, hubAdID, "last_seen_at"); !got.Equal(lastSeen) {
		t.Errorf("last_seen_at moved from %v to %v", lastSeen, got)
	}
}

func TestRunEmptyCareersRowHasNoHubJob(t *testing.T) {
	db, conn := testDatabase(t)
	site := newHubSite(t, hubListOne)
	site.setAd(hubAdID, hubAdOne)
	careersPath := writeCareers(t, careersRow{id: "thehub:" + hubKey, name: "Hub Co", url: ""})
	deps := testDepsWithFeeds(t, db, &fakeGeocoder{}, nil, careersPath, site.client)
	deps.Now = time.Date(2026, 12, 3, 3, 0, 0, 0, time.UTC)
	deps.FetchHub = func(context.Context) ([]thehub.Company, int, error) {
		return []thehub.Company{{Key: hubKey, Name: "Hub Co", Lat: 60.17, Lon: 24.94}}, 0, nil
	}

	report, err := Run(context.Background(), deps)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if report.HubAdsFailed != 0 || report.HubJobsOpen != 0 {
		t.Fatalf("report = %+v, want no failures and no hub jobs", report)
	}
	if got := count(t, conn, "SELECT count(*) FROM jobs"); got != 0 {
		t.Errorf("jobs in database: %d, want 0", got)
	}
	if got := site.adRequestsFor(hubAdID); got != 0 {
		t.Errorf("hub ad requested %d times, want 0", got)
	}
}

func TestInitSchemaBackfillsLegacyFeedColumns(t *testing.T) {
	db, conn := testDatabase(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 1, 3, 0, 0, 0, time.UTC)
	if _, err := conn.Exec(ctx, `
INSERT INTO companies (id, name, updated_at, teamtailor_feed_url, recruitee_feed_url)
VALUES
    (1, 'Teamtailor Oy', $1, 'https://one.teamtailor.com/jobs.rss', NULL),
    (2, 'Recruitee Oy', $1, NULL, 'https://two.recruitee.com/api/offers/'),
    (3, 'Both Oy', $1, 'https://three.teamtailor.com/jobs.rss', 'https://three.recruitee.com/api/offers/')`, now); err != nil {
		t.Fatalf("insert legacy rows: %v", err)
	}
	if err := db.InitSchema(ctx); err != nil {
		t.Fatalf("init schema again: %v", err)
	}
	want := map[int64][2]string{
		1: {"https://one.teamtailor.com/jobs.rss", "teamtailor"},
		2: {"https://two.recruitee.com/api/offers/", "recruitee"},
		3: {"https://three.recruitee.com/api/offers/", "recruitee"},
	}
	for id, expected := range want {
		var feedURL, kind *string
		if err := conn.QueryRow(ctx, "SELECT job_feed_url, job_feed_kind FROM companies WHERE id = $1", id).Scan(&feedURL, &kind); err != nil {
			t.Fatalf("read company %d: %v", id, err)
		}
		if feedURL == nil || *feedURL != expected[0] || kind == nil || *kind != expected[1] {
			t.Errorf("company %d job feed = %v/%v, want %q/%q", id, feedURL, kind, expected[0], expected[1])
		}
	}
}

type rewriteTransport struct {
	target *url.URL
}

func (t rewriteTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	clone.URL.Scheme = t.target.Scheme
	clone.URL.Host = t.target.Host
	return http.DefaultTransport.RoundTrip(clone)
}

type hubSite struct {
	server     *httptest.Server
	client     *feeds.Client
	mu         sync.Mutex
	listStatus int
	listBody   string
	ads        map[string]hubAdReply
	adRequests map[string]int
	boards     map[string]string
}

type hubAdReply struct {
	status int
	body   string
}

func newHubSite(t *testing.T, list string) *hubSite {
	t.Helper()
	site := &hubSite{
		listBody:   list,
		ads:        make(map[string]hubAdReply),
		adRequests: make(map[string]int),
		boards:     make(map[string]string),
	}
	site.server = httptest.NewServer(http.HandlerFunc(site.handle))
	t.Cleanup(site.server.Close)
	target, err := url.Parse(site.server.URL)
	if err != nil {
		t.Fatalf("parse hub test server URL: %v", err)
	}
	site.client = &feeds.Client{HTTP: &http.Client{Transport: rewriteTransport{target: target}}}
	return site
}

func (s *hubSite) handle(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.URL.Path == "/api/v2/jobs":
		s.mu.Lock()
		status, body := s.listStatus, s.listBody
		s.mu.Unlock()
		if status != 0 && status != http.StatusOK {
			w.WriteHeader(status)
			return
		}
		_, _ = io.WriteString(w, body)
	case strings.HasPrefix(r.URL.Path, "/api/jobs/"):
		id := strings.TrimPrefix(r.URL.Path, "/api/jobs/")
		s.mu.Lock()
		s.adRequests[id]++
		reply, ok := s.ads[id]
		s.mu.Unlock()
		if !ok {
			http.NotFound(w, r)
			return
		}
		if reply.status != 0 && reply.status != http.StatusOK {
			w.WriteHeader(reply.status)
			return
		}
		_, _ = io.WriteString(w, reply.body)
	case strings.HasPrefix(r.URL.Path, "/v1/boards/") && strings.HasSuffix(r.URL.Path, "/jobs"):
		board := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/v1/boards/"), "/jobs")
		s.mu.Lock()
		body, ok := s.boards[board]
		s.mu.Unlock()
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = io.WriteString(w, body)
	default:
		http.NotFound(w, r)
	}
}

func (s *hubSite) setList(body string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.listBody = body
}

func (s *hubSite) setListStatus(status int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.listStatus = status
}

func (s *hubSite) setAd(id, body string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ads[id] = hubAdReply{body: body}
}

func (s *hubSite) setAdStatus(id string, status int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ads[id] = hubAdReply{status: status}
}

func (s *hubSite) setBoard(board, body string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.boards[board] = body
}

func (s *hubSite) adRequestsFor(id string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.adRequests[id]
}

func TestRunReassignsJobsAfterCityChange(t *testing.T) {
	db, conn := testDatabase(t)
	geocoder := &fakeGeocoder{}
	site := newFeedSite(t, jobsFeed(jobItem{guid: "job-a", title: "Engineer", city: "TURKU", country: "Finland"}))
	rows := companyRows(site.server.URL)
	csv := careersURLRow(t, site)

	firstRun := time.Date(2026, 11, 26, 3, 0, 0, 0, time.UTC)
	deps := testDepsWithFeeds(t, db, geocoder, rows, csv, localFeeds())
	deps.Now = firstRun

	if _, err := Run(context.Background(), deps); err != nil {
		t.Fatalf("first run: %v", err)
	}
	assertJobLocations(t, conn, "job-a", []int64{2})

	rows[1].City = "TAMPERE"
	deps.Now = firstRun.Add(24 * time.Hour)
	if _, err := Run(context.Background(), deps); err != nil {
		t.Fatalf("run after city change: %v", err)
	}
	assertJobLocations(t, conn, "job-a", []int64{1})
}

type jobItem struct {
	guid        string
	title       string
	city        string
	country     string
	remote      string
	description string
}

func jobsFeed(items ...jobItem) string {
	var builder strings.Builder
	builder.WriteString(`<?xml version="1.0"?><rss version="2.0" xmlns:tt="https://teamtailor.com/locations"><channel>`)
	for _, item := range items {
		description := ""
		if item.description != "" {
			description = "<description>" + html.EscapeString(item.description) + "</description>"
		}
		_, _ = fmt.Fprintf(&builder, `<item><title>%s</title><link>https://acme.example/jobs/%s</link><guid>%s</guid><pubDate>Tue, 24 Nov 2026 10:00:00 +0200</pubDate><remoteStatus>%s</remoteStatus>%s<tt:locations><tt:location><tt:name>%s</tt:name><tt:city>%s</tt:city><tt:country>%s</tt:country></tt:location></tt:locations></item>`,
			item.title, item.guid, item.guid, item.remote, description, item.city, item.city, item.country)
	}
	builder.WriteString(`</channel></rss>`)
	return builder.String()
}

type feedSite struct {
	server          *httptest.Server
	mu              sync.Mutex
	feed            string
	status          int
	careersStatus   int
	careersRequests atomic.Int32
}

func newFeedSite(t *testing.T, feed string) *feedSite {
	t.Helper()
	site := &feedSite{feed: feed}
	site.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/robots.txt":
			_, _ = io.WriteString(w, "User-agent: *\nAllow: /\n")
		case "/careers":
			site.careersRequests.Add(1)
			site.mu.Lock()
			careersStatus := site.careersStatus
			site.mu.Unlock()
			if careersStatus != 0 && careersStatus != http.StatusOK {
				w.WriteHeader(careersStatus)
				return
			}
			_, _ = io.WriteString(w, `<html><body><script src="https://teamtailor-cdn.com/app.js"></script></body></html>`)
		case "/jobs.rss":
			site.mu.Lock()
			feed, status := site.feed, site.status
			site.mu.Unlock()
			if status != 0 && status != http.StatusOK {
				w.WriteHeader(status)
				return
			}
			_, _ = io.WriteString(w, feed)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(site.server.Close)
	return site
}

func (s *feedSite) setFeed(feed string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.feed = feed
}

func (s *feedSite) setStatus(status int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.status = status
}

func (s *feedSite) setCareersStatus(status int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.careersStatus = status
}

func companyRows(website string) []members.Row {
	return []members.Row{
		{
			ID:             1,
			Title:          "Acme Oy",
			Type:           "päätoimipaikka",
			StreetAddress1: "Testikatu 1",
			PostalCode:     "00100",
			City:           "HELSINKI",
			WebsiteURL:     &website,
		},
		{
			ID:             2,
			Title:          "Acme Oy Turku",
			Type:           "toimipaikka",
			StreetAddress1: "Turkkatu 2",
			PostalCode:     "20100",
			City:           "TURKU",
		},
	}
}

func careersURLRow(t *testing.T, site *feedSite) string {
	t.Helper()
	return writeCareers(t, careersRow{id: "1", name: "Acme Oy", url: site.server.URL + "/careers"})
}

func assertJobLocations(t *testing.T, conn *pgx.Conn, guid string, want []int64) {
	t.Helper()
	rows, err := conn.Query(context.Background(), `
SELECT jl.location_id
FROM job_locations jl
JOIN jobs j ON j.id = jl.job_id
WHERE j.guid = $1
ORDER BY jl.location_id`, guid)
	if err != nil {
		t.Fatalf("read locations for job %s: %v", guid, err)
	}
	defer rows.Close()

	var got []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			t.Fatalf("read location for job %s: %v", guid, err)
		}
		got = append(got, id)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("read locations for job %s: %v", guid, err)
	}
	if len(got) != len(want) {
		t.Fatalf("job %s locations are %v, want %v", guid, got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("job %s locations are %v, want %v", guid, got, want)
		}
	}
}

func jobDescription(t *testing.T, conn *pgx.Conn, guid string) string {
	t.Helper()
	var description string
	if err := conn.QueryRow(context.Background(), "SELECT description FROM jobs WHERE guid = $1", guid).Scan(&description); err != nil {
		t.Fatalf("read description for job %s: %v", guid, err)
	}
	return description
}

func jobSkills(t *testing.T, conn *pgx.Conn, guid string) []string {
	t.Helper()
	var skills []string
	if err := conn.QueryRow(context.Background(), "SELECT skills FROM jobs WHERE guid = $1", guid).Scan(&skills); err != nil {
		t.Fatalf("read skills for job %s: %v", guid, err)
	}
	return skills
}

func jobTime(t *testing.T, conn *pgx.Conn, guid, column string) time.Time {
	t.Helper()
	var value time.Time
	if err := conn.QueryRow(context.Background(), "SELECT "+column+" FROM jobs WHERE guid = $1", guid).Scan(&value); err != nil {
		t.Fatalf("read %s for job %s: %v", column, guid, err)
	}
	return value
}

func jobClosed(t *testing.T, conn *pgx.Conn, guid string) bool {
	t.Helper()
	var closedAt *time.Time
	if err := conn.QueryRow(context.Background(), "SELECT closed_at FROM jobs WHERE guid = $1", guid).Scan(&closedAt); err != nil {
		t.Fatalf("read closed_at for job %s: %v", guid, err)
	}
	return closedAt != nil
}

func testDeps(t *testing.T, db *store.Store, geocoder Geocoder, rows []members.Row) Deps {
	t.Helper()
	return testDepsWithCareers(t, db, geocoder, rows, writeCareers(t), offlineCareers())
}

func testDepsWithCareers(t *testing.T, db *store.Store, geocoder Geocoder, rows []members.Row, careersPath string, careersClient *careers.Client) Deps {
	t.Helper()
	return Deps{
		Store: db,
		Fetch: func(context.Context) ([]members.Row, error) {
			return rows, nil
		},
		Geocoder:     geocoder,
		Careers:      careersClient,
		CareersPath:  careersPath,
		ClosuresPath: writeClosures(t),
		Feeds:        offlineFeeds(),
		Now:          time.Now(),
		Log:          slog.New(slog.DiscardHandler),
	}
}

func testDepsWithFeeds(t *testing.T, db *store.Store, geocoder Geocoder, rows []members.Row, careersPath string, feedClient *feeds.Client) Deps {
	t.Helper()
	return Deps{
		Store: db,
		Fetch: func(context.Context) ([]members.Row, error) {
			return rows, nil
		},
		Geocoder:     geocoder,
		Careers:      offlineCareers(),
		CareersPath:  careersPath,
		ClosuresPath: writeClosures(t),
		Feeds:        feedClient,
		Now:          time.Now(),
		Log:          slog.New(slog.DiscardHandler),
	}
}

func offlineCareers() *careers.Client {
	return &careers.Client{HTTP: &http.Client{Transport: offlineTransport{}}}
}

func offlineFeeds() *feeds.Client {
	return &feeds.Client{HTTP: &http.Client{Transport: offlineTransport{}}}
}

func localFeeds() *feeds.Client {
	return &feeds.Client{HTTP: useragent.Client(0)}
}

type offlineTransport struct{}

func (offlineTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errors.New("tests do not call real websites")
}

func localCareers() *careers.Client {
	return &careers.Client{HTTP: useragent.Client(0)}
}

type careersRow struct {
	id   string
	name string
	url  string
}

type closureRow struct {
	id         string
	name       string
	businessID string
	closedOn   string
	evidence   string
}

func writeClosures(t *testing.T, rows ...closureRow) string {
	t.Helper()
	var builder strings.Builder
	builder.WriteString("company_id,company_name,business_id,closed_on,evidence\n")
	for _, row := range rows {
		_, _ = fmt.Fprintf(&builder, "%s,%s,%s,%s,%s\n", row.id, row.name, row.businessID, row.closedOn, row.evidence)
	}
	path := filepath.Join(t.TempDir(), "closed.csv")
	if err := os.WriteFile(path, []byte(builder.String()), 0o644); err != nil {
		t.Fatalf("write closed.csv: %v", err)
	}
	return path
}

func writeCareers(t *testing.T, rows ...careersRow) string {
	t.Helper()
	var builder strings.Builder
	builder.WriteString("company_id,company_name,careers_url\n")
	for _, row := range rows {
		_, _ = fmt.Fprintf(&builder, "%s,%s,%s\n", row.id, row.name, row.url)
	}
	path := filepath.Join(t.TempDir(), "careers.csv")
	if err := os.WriteFile(path, []byte(builder.String()), 0o644); err != nil {
		t.Fatalf("write careers.csv: %v", err)
	}
	return path
}

func websiteRow(website string) []members.Row {
	return []members.Row{{
		ID:             1,
		Title:          "Acme Oy",
		Type:           "päätoimipaikka",
		StreetAddress1: "Testikatu 1",
		PostalCode:     "00100",
		City:           "HELSINKI",
		WebsiteURL:     &website,
	}}
}

func careersSite(t *testing.T, careersURL string) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/robots.txt":
			_, _ = io.WriteString(w, "User-agent: *\nAllow: /\n")
		case "/":
			requests.Add(1)
			_, _ = fmt.Fprintf(w, `<a href="%s">Careers</a>`, careersURL)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	return server, &requests
}

func careersState(t *testing.T, conn *pgx.Conn, id int64) (url, source, checked *string) {
	t.Helper()
	if err := conn.QueryRow(context.Background(), `
SELECT careers_url, careers_source, careers_checked_website
FROM companies
WHERE id = $1`, id).Scan(&url, &source, &checked); err != nil {
		t.Fatalf("read careers for company %d: %v", id, err)
	}
	return url, source, checked
}

func hubID(t *testing.T, conn *pgx.Conn, key string) int64 {
	t.Helper()
	var id int64
	if err := conn.QueryRow(context.Background(), "SELECT id FROM companies WHERE source = 'thehub' AND source_key = $1", key).Scan(&id); err != nil {
		t.Fatalf("read thehub company %q: %v", key, err)
	}
	return id
}

func assertHubPoint(t *testing.T, conn *pgx.Conn, key string, company thehub.Company) {
	t.Helper()
	var lat, lon float64
	if err := conn.QueryRow(context.Background(), `
SELECT l.lat, l.lon
FROM locations l
JOIN companies c ON c.id = l.company_id
WHERE c.source = 'thehub' AND c.source_key = $1`, key).Scan(&lat, &lon); err != nil {
		t.Fatalf("read thehub location %q: %v", key, err)
	}
	if lat != company.Lat || lon != company.Lon {
		t.Errorf("thehub location %q is at %v, %v; want %v, %v", key, lat, lon, company.Lat, company.Lon)
	}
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

	if _, err := conn.Exec(ctx, "TRUNCATE companies, locations, users, job_requirements RESTART IDENTITY CASCADE"); err != nil {
		t.Fatalf("truncate tables: %v", err)
	}

	t.Cleanup(func() {
		db.Close()
		_ = conn.Close(context.Background())
	})
	return db, conn
}

func fixtureRows(t *testing.T) []members.Row {
	t.Helper()
	var rows []members.Row
	for _, name := range []string{"members-page1.json", "members-page2.json"} {
		data, err := os.ReadFile(filepath.Join("..", "members", "testdata", name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		var page []members.Row
		if err := json.Unmarshal(data, &page); err != nil {
			t.Fatalf("decode %s: %v", name, err)
		}
		rows = append(rows, page...)
	}
	return rows
}

func count(t *testing.T, conn *pgx.Conn, query string) int {
	t.Helper()
	var value int
	if err := conn.QueryRow(context.Background(), query).Scan(&value); err != nil {
		t.Fatalf("query %q: %v", query, err)
	}
	return value
}

func inactive(t *testing.T, conn *pgx.Conn, table string, id int64) bool {
	t.Helper()
	var inactiveAt *time.Time
	if err := conn.QueryRow(context.Background(), "SELECT inactive_at FROM "+table+" WHERE id = $1", id).Scan(&inactiveAt); err != nil {
		t.Fatalf("read %s %d: %v", table, id, err)
	}
	return inactiveAt != nil
}

func inactiveAt(t *testing.T, conn *pgx.Conn, table string, id int64) time.Time {
	t.Helper()
	var value *time.Time
	if err := conn.QueryRow(context.Background(), "SELECT inactive_at FROM "+table+" WHERE id = $1", id).Scan(&value); err != nil {
		t.Fatalf("read %s %d: %v", table, id, err)
	}
	if value == nil {
		t.Fatalf("%s %d is active", table, id)
	}
	return *value
}
