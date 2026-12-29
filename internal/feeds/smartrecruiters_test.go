package feeds

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/thvphuc246/finding-jobs-around/internal/jobs"
)

func TestParseSmartRecruiters(t *testing.T) {
	parsed, err := parseSmartRecruiters(openFixture(t, "smartrecruiters.json"))
	if err != nil {
		t.Fatalf("parse fixture: %v", err)
	}
	if len(parsed) != 3 {
		t.Fatalf("got %d jobs, want 3", len(parsed))
	}
	first := parsed[0]
	published := time.Date(2026, 12, 21, 6, 38, 21, 679000000, time.UTC)
	if first.GUID != "744000168167359" || first.Title != "Talent Acquisition Specialist" || first.URL != "https://jobs.smartrecruiters.com/IFS1/744000168167359" {
		t.Errorf("first = %+v", first)
	}
	if first.Remote != "none" || first.OpenApplication {
		t.Errorf("first remote/open = %q/%v", first.Remote, first.OpenApplication)
	}
	if first.Description != "" {
		t.Errorf("first Description = %q, want empty", first.Description)
	}
	if first.PublishedAt == nil || !first.PublishedAt.Equal(published) {
		t.Errorf("PublishedAt = %v, want %v", first.PublishedAt, published)
	}
	if want := []jobs.Place{{City: "Colombo", Country: "lk"}}; !reflect.DeepEqual(first.Places, want) {
		t.Errorf("Places = %+v, want %+v", first.Places, want)
	}
	if parsed[2].Remote != "remote" || parsed[2].Places[0].Country != "us" {
		t.Errorf("third = %+v", parsed[2])
	}
}

func TestFetchSmartRecruitersPagesUntilTotalFound(t *testing.T) {
	fixture, err := io.ReadAll(openFixture(t, "smartrecruiters.json"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	var page smartRecruitersPage
	if err := json.Unmarshal(fixture, &page); err != nil {
		t.Fatalf("decode fixture: %v", err)
	}
	var requestedOffsets []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		offset := r.URL.Query().Get("offset")
		requestedOffsets = append(requestedOffsets, offset)
		if r.URL.Query().Get("country") != "fi" || r.URL.Query().Get("limit") != "100" {
			t.Errorf("query = %s", r.URL.RawQuery)
		}
		first := page.Content[0]
		first.ID = "job-" + offset
		first.Company.Identifier = "IFS1"
		respPage := smartRecruitersPage{TotalFound: 250, Content: make([]smartRecruitersJob, 100)}
		for i := range respPage.Content {
			respPage.Content[i] = first
		}
		if offset == "200" {
			respPage.Content = respPage.Content[:50]
		}
		_ = json.NewEncoder(w).Encode(respPage)
	}))
	t.Cleanup(server.Close)
	client := &Client{HTTP: server.Client()}
	feedURL := server.URL + "/v1/companies/IFS1/postings?country=fi&limit=100&offset=0"
	parsed, err := client.Fetch(context.Background(), SmartRecruiters, feedURL)
	if err != nil {
		t.Fatalf("fetch: %v", err)
	}
	if len(requestedOffsets) != 3 || requestedOffsets[0] != "0" || requestedOffsets[1] != "100" || requestedOffsets[2] != "200" {
		t.Fatalf("requested offsets = %v", requestedOffsets)
	}
	if len(parsed) != 250 {
		t.Fatalf("got %d jobs, want 250", len(parsed))
	}
	if _, err := parseSmartRecruiters(strings.NewReader(`{"content":`)); err == nil {
		t.Fatal("broken JSON returned no error")
	}
}
