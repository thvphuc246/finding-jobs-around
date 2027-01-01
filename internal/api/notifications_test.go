package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/thvphuc246/finding-jobs-around/internal/jobs"
	"github.com/thvphuc246/finding-jobs-around/internal/store"
	"github.com/thvphuc246/finding-jobs-around/internal/thehub"
)

func TestNotificationsRequireLogin(t *testing.T) {
	db, _ := testDatabase(t)
	handler := Handler(db, localFeeds(), func() time.Time { return fixedNow })

	tests := []struct {
		name   string
		method string
		target string
		body   string
	}{
		{name: "list", method: http.MethodGet, target: "/api/notifications"},
		{name: "mark seen", method: http.MethodPost, target: "/api/notifications/seen", body: `{"jobIds":[1]}`},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			recorder := authRequest(t, handler, test.method, test.target, test.body, nil)
			if recorder.Code != http.StatusUnauthorized {
				t.Fatalf("status = %d, want 401; body %s", recorder.Code, recorder.Body.String())
			}
		})
	}
}

func TestNotifications(t *testing.T) {
	db, conn := testDatabase(t)
	seed(t, db, conn, fixedNow)
	_, _, hubLocationID := saveHubJob(t, db, conn, "https://hub.example/jobs/1", fixedNow.Add(-time.Hour))

	handler := Handler(db, localFeeds(), func() time.Time { return fixedNow })
	cookie := signupUser(t, handler, "alice", "alice@example.com")

	list := authRequest(t, handler, http.MethodGet, "/api/notifications", "", cookie)
	if list.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body %s", list.Code, list.Body.String())
	}
	if got := list.Header().Get("Cache-Control"); got != "private, no-store" {
		t.Errorf("Cache-Control = %q, want private, no-store", got)
	}

	notifications := decodeNotifications(t, list)
	if len(notifications) != 2 {
		t.Fatalf("notifications = %d, want 2; body %s", len(notifications), list.Body.String())
	}
	byTitle := make(map[string]Notification, len(notifications))
	for _, notification := range notifications {
		byTitle[notification.Title] = notification
	}

	newJob, ok := byTitle["New job"]
	if !ok {
		t.Fatalf("notifications = %+v, want the new job", notifications)
	}
	if newJob.Source != "members" || newJob.CompanyName != "Alpha Oy" {
		t.Errorf("new job = %+v", newJob)
	}
	if newJob.URL != "https://alpha.example/jobs/new" {
		t.Errorf("new job url = %q, want https://alpha.example/jobs/new", newJob.URL)
	}
	if newJob.LocationID != 10 {
		t.Errorf("new job location = %d, want 10", newJob.LocationID)
	}
	if !newJob.FirstSeenAt.Equal(fixedNow.Add(-48 * time.Hour)) {
		t.Errorf("new job first seen = %s, want %s", newJob.FirstSeenAt, fixedNow.Add(-48*time.Hour))
	}
	if newJob.Seen {
		t.Error("new job is marked seen")
	}

	hubJob, ok := byTitle["Hub job"]
	if !ok {
		t.Fatalf("notifications = %+v, want the hub job", notifications)
	}
	if hubJob.Source != "thehub" || hubJob.CompanyName != "ICEYE" {
		t.Errorf("hub job = %+v", hubJob)
	}
	if hubJob.LocationID != hubLocationID {
		t.Errorf("hub job location = %d, want %d", hubJob.LocationID, hubLocationID)
	}
}

func TestNotificationLocationPrefersHeadOffice(t *testing.T) {
	db, conn := testDatabase(t)
	seed(t, db, conn, fixedNow)
	ctx := context.Background()
	handler := Handler(db, localFeeds(), func() time.Time { return fixedNow })
	cookie := signupUser(t, handler, "alice", "alice@example.com")

	var jobID int64
	if err := conn.QueryRow(ctx, "SELECT id FROM jobs WHERE guid = 'new'").Scan(&jobID); err != nil {
		t.Fatalf("read new job: %v", err)
	}
	if _, err := conn.Exec(ctx, "INSERT INTO job_locations (job_id, location_id) VALUES ($1, 11)", jobID); err != nil {
		t.Fatalf("add branch location: %v", err)
	}

	list := authRequest(t, handler, http.MethodGet, "/api/notifications", "", cookie)
	if got := notificationLocation(t, decodeNotifications(t, list)); got != 10 {
		t.Errorf("location with a branch = %d, want head office 10", got)
	}

	if _, err := conn.Exec(ctx, "DELETE FROM job_locations WHERE job_id = $1 AND location_id = 10", jobID); err != nil {
		t.Fatalf("remove head office location: %v", err)
	}

	list = authRequest(t, handler, http.MethodGet, "/api/notifications", "", cookie)
	if got := notificationLocation(t, decodeNotifications(t, list)); got != 11 {
		t.Errorf("location without a head office = %d, want branch 11", got)
	}
}

func TestMarkJobsSeen(t *testing.T) {
	db, conn := testDatabase(t)
	seed(t, db, conn, fixedNow)
	ctx := context.Background()
	handler := Handler(db, localFeeds(), func() time.Time { return fixedNow })
	alice := signupUser(t, handler, "alice", "alice@example.com")
	bob := signupUser(t, handler, "bob", "bob@example.com")

	var jobID int64
	if err := conn.QueryRow(ctx, "SELECT id FROM jobs WHERE guid = 'new'").Scan(&jobID); err != nil {
		t.Fatalf("read new job: %v", err)
	}
	body := `{"jobIds":[` + strconv.FormatInt(jobID, 10) + `,999999]}`

	seen := authRequest(t, handler, http.MethodPost, "/api/notifications/seen", body, alice)
	if seen.Code != http.StatusNoContent {
		t.Fatalf("mark seen status = %d, want 204; body %s", seen.Code, seen.Body.String())
	}
	again := authRequest(t, handler, http.MethodPost, "/api/notifications/seen", body, alice)
	if again.Code != http.StatusNoContent {
		t.Fatalf("second mark seen status = %d, want 204; body %s", again.Code, again.Body.String())
	}
	if got := countRows(t, conn, "SELECT count(*) FROM seen_jobs"); got != 1 {
		t.Fatalf("seen_jobs rows = %d, want 1", got)
	}

	aliceList := authRequest(t, handler, http.MethodGet, "/api/notifications", "", alice)
	if !notificationSeen(t, decodeNotifications(t, aliceList), "New job") {
		t.Error("alice does not see the new job as seen")
	}
	bobList := authRequest(t, handler, http.MethodGet, "/api/notifications", "", bob)
	if notificationSeen(t, decodeNotifications(t, bobList), "New job") {
		t.Error("bob sees alice's seen job as seen")
	}

	empty := authRequest(t, handler, http.MethodPost, "/api/notifications/seen", `{"jobIds":[]}`, alice)
	if empty.Code != http.StatusNoContent {
		t.Fatalf("empty list status = %d, want 204; body %s", empty.Code, empty.Body.String())
	}

	request := httptest.NewRequest(http.MethodPost, "/api/notifications/seen", strings.NewReader(`{"jobIds":[1]}`))
	request.Header.Set("Content-Type", "text/plain")
	request.AddCookie(alice)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("text/plain status = %d, want 415; body %s", recorder.Code, recorder.Body.String())
	}
}

func TestDeletingAccountRemovesSeenJobs(t *testing.T) {
	db, conn := testDatabase(t)
	seed(t, db, conn, fixedNow)
	ctx := context.Background()
	handler := Handler(db, localFeeds(), func() time.Time { return fixedNow })
	cookie := signupUser(t, handler, "alice", "alice@example.com")

	var jobID int64
	if err := conn.QueryRow(ctx, "SELECT id FROM jobs WHERE guid = 'new'").Scan(&jobID); err != nil {
		t.Fatalf("read new job: %v", err)
	}
	seen := authRequest(t, handler, http.MethodPost, "/api/notifications/seen", `{"jobIds":[`+strconv.FormatInt(jobID, 10)+`]}`, cookie)
	if seen.Code != http.StatusNoContent {
		t.Fatalf("mark seen status = %d, want 204; body %s", seen.Code, seen.Body.String())
	}

	deleted := authRequest(t, handler, http.MethodDelete, "/api/auth/me", `{"password":"password123"}`, cookie)
	if deleted.Code != http.StatusNoContent {
		t.Fatalf("delete account status = %d, want 204; body %s", deleted.Code, deleted.Body.String())
	}

	if got := countRows(t, conn, "SELECT count(*) FROM seen_jobs"); got != 0 {
		t.Errorf("seen_jobs left = %d, want 0", got)
	}
}

func saveHubJob(t *testing.T, db *store.Store, conn *pgx.Conn, jobURL string, firstSeenAt time.Time) (int64, int64, int64) {
	t.Helper()
	ctx := context.Background()
	hub := thehub.Company{
		Key:        "iceye",
		Name:       "ICEYE",
		WebsiteURL: "https://www.iceye.com",
		Lat:        60.18734680000001,
		Lon:        24.815301599999998,
	}
	if _, err := db.SaveHub(ctx, []thehub.Company{hub}, fixedNow); err != nil {
		t.Fatalf("save thehub company: %v", err)
	}
	var companyID int64
	if err := conn.QueryRow(ctx, "SELECT id FROM companies WHERE source = 'thehub' AND source_key = $1", hub.Key).Scan(&companyID); err != nil {
		t.Fatalf("read thehub company: %v", err)
	}
	if _, err := db.SaveJobs(ctx, companyID, []jobs.Job{
		{GUID: "hub", Title: "Hub job", URL: jobURL},
	}, firstSeenAt); err != nil {
		t.Fatalf("save hub job: %v", err)
	}
	var jobID int64
	if err := conn.QueryRow(ctx, "SELECT id FROM jobs WHERE company_id = $1 AND guid = 'hub'", companyID).Scan(&jobID); err != nil {
		t.Fatalf("read hub job: %v", err)
	}
	var locationID int64
	if err := conn.QueryRow(ctx, "SELECT location_id FROM job_locations WHERE job_id = $1", jobID).Scan(&locationID); err != nil {
		t.Fatalf("read hub job location: %v", err)
	}
	return companyID, jobID, locationID
}

func TestNotificationsShowMembersCopy(t *testing.T) {
	db, conn := testDatabase(t)
	sharedURL := "https://alpha.example/jobs/new"
	_, hubJobID, _ := saveHubJob(t, db, conn, sharedURL, fixedNow.Add(-72*time.Hour))
	seed(t, db, conn, fixedNow)
	ctx := context.Background()
	var newJobID int64
	if err := conn.QueryRow(ctx, "SELECT id FROM jobs WHERE guid = 'new'").Scan(&newJobID); err != nil {
		t.Fatalf("read new job: %v", err)
	}
	if hubJobID >= newJobID {
		t.Fatalf("hub job id %d is not lower than new job id %d", hubJobID, newJobID)
	}

	handler := Handler(db, localFeeds(), func() time.Time { return fixedNow })
	cookie := signupUser(t, handler, "alice", "alice@example.com")
	notifications := decodeNotifications(t, authRequest(t, handler, http.MethodGet, "/api/notifications", "", cookie))
	if len(notifications) != 1 {
		t.Fatalf("notifications = %d, want 1; %+v", len(notifications), notifications)
	}
	line := notifications[0]
	if line.URL != sharedURL || line.Source != "members" || line.CompanyName != "Alpha Oy" || line.LocationID != 10 || line.JobID != newJobID {
		t.Errorf("line = %+v, want members copy of new job", line)
	}
	if !line.FirstSeenAt.Equal(fixedNow.Add(-72 * time.Hour)) {
		t.Errorf("first seen = %s, want %s", line.FirstSeenAt, fixedNow.Add(-72*time.Hour))
	}
}

func TestNotificationsSkipAdWithOldCopy(t *testing.T) {
	db, conn := testDatabase(t)
	sharedURL := "https://alpha.example/jobs/new"
	saveHubJob(t, db, conn, sharedURL, fixedNow.Add(-8*24*time.Hour))
	seed(t, db, conn, fixedNow)

	handler := Handler(db, localFeeds(), func() time.Time { return fixedNow })
	cookie := signupUser(t, handler, "alice", "alice@example.com")
	notifications := decodeNotifications(t, authRequest(t, handler, http.MethodGet, "/api/notifications", "", cookie))
	for _, line := range notifications {
		if line.URL == sharedURL {
			t.Fatalf("notification for old-copy URL = %+v, want none", line)
		}
	}
}

func TestNotificationsSeenThroughOtherCopy(t *testing.T) {
	db, conn := testDatabase(t)
	sharedURL := "https://alpha.example/jobs/new"
	_, hubJobID, _ := saveHubJob(t, db, conn, sharedURL, fixedNow.Add(-72*time.Hour))
	seed(t, db, conn, fixedNow)

	handler := Handler(db, localFeeds(), func() time.Time { return fixedNow })
	cookie := signupUser(t, handler, "alice", "alice@example.com")
	seen := authRequest(t, handler, http.MethodPost, "/api/notifications/seen", `{"jobIds":[`+strconv.FormatInt(hubJobID, 10)+`]}`, cookie)
	if seen.Code != http.StatusNoContent {
		t.Fatalf("mark seen status = %d, want 204; body %s", seen.Code, seen.Body.String())
	}
	notifications := decodeNotifications(t, authRequest(t, handler, http.MethodGet, "/api/notifications", "", cookie))
	if len(notifications) != 1 {
		t.Fatalf("notifications = %d, want 1; %+v", len(notifications), notifications)
	}
	if !notifications[0].Seen {
		t.Error("members line is not seen through the other copy")
	}
}

func decodeNotifications(t *testing.T, recorder *httptest.ResponseRecorder) []Notification {
	t.Helper()
	if recorder.Code != http.StatusOK {
		t.Fatalf("list status = %d, want 200; body %s", recorder.Code, recorder.Body.String())
	}
	var response NotificationsResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode notifications: %v", err)
	}
	return response.Notifications
}

func notificationLocation(t *testing.T, notifications []Notification) int64 {
	t.Helper()
	for _, notification := range notifications {
		if notification.Title == "New job" {
			return notification.LocationID
		}
	}
	t.Fatalf("notifications = %+v, want the new job", notifications)
	return 0
}

func notificationSeen(t *testing.T, notifications []Notification, title string) bool {
	t.Helper()
	for _, notification := range notifications {
		if notification.Title == title {
			return notification.Seen
		}
	}
	t.Fatalf("notifications = %+v, want %q", notifications, title)
	return false
}
