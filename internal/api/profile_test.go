package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/thvphuc246/finding-jobs-around/internal/requirements"
	"github.com/thvphuc246/finding-jobs-around/internal/skills"
)

func TestProfileRequiresLogin(t *testing.T) {
	db, _ := testDatabase(t)
	handler := Handler(db, localFeeds(), func() time.Time { return fixedNow })

	tests := []struct {
		name   string
		method string
		target string
		body   string
	}{
		{name: "get", method: http.MethodGet, target: "/api/profile"},
		{name: "put", method: http.MethodPut, target: "/api/profile", body: `{"field":"software","level":"mid","skills":["Go"]}`},
		{name: "delete", method: http.MethodDelete, target: "/api/profile", body: `{}`},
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

func TestProfileSaveReadReplaceDelete(t *testing.T) {
	db, _ := testDatabase(t)
	handler := Handler(db, localFeeds(), func() time.Time { return fixedNow })
	cookie := signupUser(t, handler, "alice", "alice@example.com")

	initial := authRequest(t, handler, http.MethodGet, "/api/profile", "", cookie)
	if initial.Code != http.StatusOK {
		t.Fatalf("initial GET status = %d, want 200; body %s", initial.Code, initial.Body.String())
	}
	if got := initial.Header().Get("Cache-Control"); got != "private, no-store" {
		t.Errorf("Cache-Control = %q, want private, no-store", got)
	}
	data := decodeProfile(t, initial)
	if data.Profile != nil {
		t.Errorf("initial profile = %+v, want nil", data.Profile)
	}
	if !reflect.DeepEqual(data.Skills, skills.Names()) {
		t.Errorf("initial skills = %v, want all skill names", data.Skills)
	}

	save := authRequest(t, handler, http.MethodPut, "/api/profile", `{"field":"software","level":"mid","skills":["Go","React","Go"]}`, cookie)
	if save.Code != http.StatusNoContent {
		t.Fatalf("save status = %d, want 204; body %s", save.Code, save.Body.String())
	}
	data = decodeProfile(t, authRequest(t, handler, http.MethodGet, "/api/profile", "", cookie))
	want := &Profile{Field: "software", Level: "mid", Skills: []string{"Go", "React"}}
	if !reflect.DeepEqual(data.Profile, want) {
		t.Errorf("saved profile = %+v, want %+v", data.Profile, want)
	}

	replace := authRequest(t, handler, http.MethodPut, "/api/profile", `{"field":"data","level":"senior","skills":["Python"]}`, cookie)
	if replace.Code != http.StatusNoContent {
		t.Fatalf("replace status = %d, want 204; body %s", replace.Code, replace.Body.String())
	}
	data = decodeProfile(t, authRequest(t, handler, http.MethodGet, "/api/profile", "", cookie))
	want = &Profile{Field: "data", Level: "senior", Skills: []string{"Python"}}
	if !reflect.DeepEqual(data.Profile, want) {
		t.Errorf("replaced profile = %+v, want %+v", data.Profile, want)
	}

	remove := authRequest(t, handler, http.MethodDelete, "/api/profile", `{}`, cookie)
	if remove.Code != http.StatusNoContent {
		t.Fatalf("delete status = %d, want 204; body %s", remove.Code, remove.Body.String())
	}
	data = decodeProfile(t, authRequest(t, handler, http.MethodGet, "/api/profile", "", cookie))
	if data.Profile != nil {
		t.Errorf("profile after delete = %+v, want nil", data.Profile)
	}
	again := authRequest(t, handler, http.MethodDelete, "/api/profile", `{}`, cookie)
	if again.Code != http.StatusNoContent {
		t.Fatalf("second delete status = %d, want 204; body %s", again.Code, again.Body.String())
	}
}

func TestProfileInvalidInput(t *testing.T) {
	db, _ := testDatabase(t)
	handler := Handler(db, localFeeds(), func() time.Time { return fixedNow })
	cookie := signupUser(t, handler, "alice", "alice@example.com")

	tests := []struct {
		name string
		body string
	}{
		{name: "unknown field", body: `{"field":"astrology","level":"mid","skills":["Go"]}`},
		{name: "wrong field case", body: `{"field":"Software","level":"mid","skills":["Go"]}`},
		{name: "unknown level", body: `{"field":"software","level":"boss","skills":["Go"]}`},
		{name: "unknown skill", body: `{"field":"software","level":"mid","skills":["Unknown Skill"]}`},
		{name: "no skills", body: `{"field":"software","level":"mid","skills":[]}`},
		{name: "missing skills", body: `{"field":"software","level":"mid"}`},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			recorder := authRequest(t, handler, http.MethodPut, "/api/profile", test.body, cookie)
			if recorder.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400; body %s", recorder.Code, recorder.Body.String())
			}
			var reply map[string]string
			if err := json.Unmarshal(recorder.Body.Bytes(), &reply); err != nil {
				t.Fatalf("decode reply: %v", err)
			}
			if reply["error"] == "" {
				t.Error("400 reply has no error message")
			}
		})
	}
}

func TestProfileAllSkillsFitBody(t *testing.T) {
	db, _ := testDatabase(t)
	handler := Handler(db, localFeeds(), func() time.Time { return fixedNow })
	cookie := signupUser(t, handler, "alice", "alice@example.com")

	body, err := json.Marshal(profileBody{Field: "software", Level: "mid", Skills: skills.Names()})
	if err != nil {
		t.Fatalf("marshal body: %v", err)
	}
	if len(body) > maxBodyBytes {
		t.Fatalf("body size = %d, want at most %d", len(body), maxBodyBytes)
	}
	recorder := authRequest(t, handler, http.MethodPut, "/api/profile", string(body), cookie)
	if recorder.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204; body %s", recorder.Code, recorder.Body.String())
	}
	data := decodeProfile(t, authRequest(t, handler, http.MethodGet, "/api/profile", "", cookie))
	if data.Profile == nil || !reflect.DeepEqual(data.Profile.Skills, skills.Names()) {
		t.Errorf("stored skills = %+v, want all skill names", data.Profile)
	}
}

func TestProfileIsPerUser(t *testing.T) {
	db, _ := testDatabase(t)
	handler := Handler(db, localFeeds(), func() time.Time { return fixedNow })
	alice := signupUser(t, handler, "alice", "alice@example.com")
	bob := signupUser(t, handler, "bob", "bob@example.com")

	if recorder := authRequest(t, handler, http.MethodPut, "/api/profile", `{"field":"software","level":"mid","skills":["Go"]}`, alice); recorder.Code != http.StatusNoContent {
		t.Fatalf("alice save status = %d", recorder.Code)
	}
	if recorder := authRequest(t, handler, http.MethodPut, "/api/profile", `{"field":"data","level":"junior","skills":["Python"]}`, bob); recorder.Code != http.StatusNoContent {
		t.Fatalf("bob save status = %d", recorder.Code)
	}

	aliceData := decodeProfile(t, authRequest(t, handler, http.MethodGet, "/api/profile", "", alice))
	bobData := decodeProfile(t, authRequest(t, handler, http.MethodGet, "/api/profile", "", bob))
	if aliceData.Profile == nil || aliceData.Profile.Field != "software" {
		t.Errorf("alice profile = %+v", aliceData.Profile)
	}
	if bobData.Profile == nil || bobData.Profile.Field != "data" {
		t.Errorf("bob profile = %+v", bobData.Profile)
	}

	if recorder := authRequest(t, handler, http.MethodDelete, "/api/profile", `{}`, alice); recorder.Code != http.StatusNoContent {
		t.Fatalf("alice delete status = %d", recorder.Code)
	}
	aliceData = decodeProfile(t, authRequest(t, handler, http.MethodGet, "/api/profile", "", alice))
	if aliceData.Profile != nil {
		t.Errorf("alice profile after delete = %+v, want nil", aliceData.Profile)
	}
	bobData = decodeProfile(t, authRequest(t, handler, http.MethodGet, "/api/profile", "", bob))
	if bobData.Profile == nil || bobData.Profile.Field != "data" {
		t.Errorf("bob profile changed to %+v", bobData.Profile)
	}
}

func TestDeletingAccountRemovesProfile(t *testing.T) {
	db, conn := testDatabase(t)
	handler := Handler(db, localFeeds(), func() time.Time { return fixedNow })
	cookie := signupUser(t, handler, "alice", "alice@example.com")

	if recorder := authRequest(t, handler, http.MethodPut, "/api/profile", `{"field":"software","level":"mid","skills":["Go"]}`, cookie); recorder.Code != http.StatusNoContent {
		t.Fatalf("save status = %d", recorder.Code)
	}
	deleted := authRequest(t, handler, http.MethodDelete, "/api/auth/me", `{"password":"password123"}`, cookie)
	if deleted.Code != http.StatusNoContent {
		t.Fatalf("delete account status = %d, want 204; body %s", deleted.Code, deleted.Body.String())
	}
	if got := countRows(t, conn, "SELECT count(*) FROM profiles"); got != 0 {
		t.Errorf("profiles left = %d, want 0", got)
	}
}

func TestLocationsIncludeRequirements(t *testing.T) {
	db, conn := testDatabase(t)
	seed(t, db, conn, fixedNow)
	handler := Handler(db, localFeeds(), func() time.Time { return fixedNow })
	ctx := context.Background()

	hashOf := func(title string) string {
		t.Helper()
		var hash string
		if err := conn.QueryRow(ctx, "SELECT content_hash FROM jobs WHERE title = $1", title).Scan(&hash); err != nil {
			t.Fatalf("read content_hash for %q: %v", title, err)
		}
		return hash
	}
	if err := db.SaveRequirements(ctx, hashOf("New job"), requirements.Requirements{
		Field:    "software",
		Level:    "mid",
		MustHave: [][]string{{"Go", "React"}},
	}, fixedNow); err != nil {
		t.Fatalf("save new job requirements: %v", err)
	}
	if err := db.SaveRequirements(ctx, hashOf("Boundary job"), requirements.Requirements{
		Field: "data",
		Level: "junior",
	}, fixedNow); err != nil {
		t.Fatalf("save boundary job requirements: %v", err)
	}
	if err := db.SaveRequirements(ctx, hashOf("Old job"), requirements.Requirements{
		Field: "unclear",
		Level: "mid",
	}, fixedNow); err != nil {
		t.Fatalf("save old job requirements: %v", err)
	}
	if err := db.SaveRequirements(ctx, hashOf("Open application"), requirements.Requirements{
		Field: "software",
		Level: "mid",
	}, fixedNow); err != nil {
		t.Fatalf("save open application requirements: %v", err)
	}

	cookie := signupUser(t, handler, "alice", "alice@example.com")
	if recorder := authRequest(t, handler, http.MethodPut, "/api/profile", `{"field":"sales","level":"lead","skills":["Figma"]}`, cookie); recorder.Code != http.StatusNoContent {
		t.Fatalf("save profile status = %d", recorder.Code)
	}

	recorder := get(t, handler)
	if recorder.Code != http.StatusOK {
		t.Fatalf("locations status = %d, want 200; body %s", recorder.Code, recorder.Body.String())
	}
	body := recorder.Body.String()
	for _, leaked := range []string{"profile", "Figma", "sales"} {
		if strings.Contains(body, leaked) {
			t.Errorf("locations body contains profile data %q", leaked)
		}
	}
	if !strings.Contains(body, `"requirements":null`) {
		t.Errorf("locations body has no null requirements; body %s", body)
	}
	if !strings.Contains(body, `"mustHave":[]`) {
		t.Errorf("locations body has no empty mustHave array; body %s", body)
	}

	var response Response
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	byTitle := make(map[string]Job)
	for _, location := range response.Locations {
		for _, job := range location.Jobs {
			byTitle[job.Title] = job
		}
	}

	newJob, ok := byTitle["New job"]
	if !ok {
		t.Fatal("New job missing from response")
	}
	want := &JobRequirements{Field: "software", Level: "mid", MustHave: [][]string{{"Go", "React"}}}
	if !reflect.DeepEqual(newJob.Requirements, want) {
		t.Errorf("New job requirements = %+v, want %+v", newJob.Requirements, want)
	}

	boundary, ok := byTitle["Boundary job"]
	if !ok {
		t.Fatal("Boundary job missing from response")
	}
	want = &JobRequirements{Field: "data", Level: "junior", MustHave: [][]string{}}
	if !reflect.DeepEqual(boundary.Requirements, want) {
		t.Errorf("Boundary job requirements = %+v, want empty mustHave", boundary.Requirements)
	}

	if old := byTitle["Old job"]; old.Requirements != nil {
		t.Errorf("Old job (unclear) requirements = %+v, want nil", old.Requirements)
	}
	if open := byTitle["Open application"]; open.Requirements != nil {
		t.Errorf("Open application requirements = %+v, want nil", open.Requirements)
	}
}

func decodeProfile(t *testing.T, recorder *httptest.ResponseRecorder) ProfileResponse {
	t.Helper()
	if recorder.Code != http.StatusOK {
		t.Fatalf("profile status = %d, want 200; body %s", recorder.Code, recorder.Body.String())
	}
	var response ProfileResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode profile: %v", err)
	}
	return response
}
