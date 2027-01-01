package feeds

import (
	"context"
	"encoding/json"
	"fmt"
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
	if first.GUID != "REF10924E" || first.Title != "Talent Acquisition Specialist" || first.URL != "https://jobs.smartrecruiters.com/IFS1/744000168167359" {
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
		first.RefNumber = ""
		first.Company.Identifier = "IFS1"
		respPage := smartRecruitersPage{TotalFound: 250, Content: make([]smartRecruitersJob, 100)}
		for i := range respPage.Content {
			item := first
			item.ID = fmt.Sprintf("job-%s-%d", offset, i)
			respPage.Content[i] = item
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

func TestSmartRecruitersMergesPostingsOfOneOpening(t *testing.T) {
	postings := []smartRecruitersJob{
		{ID: "1", RefNumber: "R1", Name: "Engineer", Location: smartRecruitersLocation{City: "Tampere", Country: "fi"}},
		{ID: "2", RefNumber: "R2", Name: "Designer", Location: smartRecruitersLocation{City: "Espoo", Country: "fi"}},
		{ID: "3", RefNumber: "R1", Name: "Engineer", Location: smartRecruitersLocation{City: "Oulu", Country: "fi", Hybrid: true}},
		{ID: "4", RefNumber: "R1", Name: "Engineer", Location: smartRecruitersLocation{City: "Tampere", Country: "fi"}},
		{ID: "5", Name: "Sales", Location: smartRecruitersLocation{City: "Espoo", Country: "fi"}},
	}

	parsed := smartRecruitersJobs(postings, "ACME")

	if len(parsed) != 3 {
		t.Fatalf("got %d jobs, want 3: %+v", len(parsed), parsed)
	}
	if parsed[0].GUID != "R1" || parsed[1].GUID != "R2" || parsed[2].GUID != "5" {
		t.Fatalf("GUIDs = %q, %q, %q; want R1, R2, 5", parsed[0].GUID, parsed[1].GUID, parsed[2].GUID)
	}
	r1 := parsed[0]
	if r1.URL != "https://jobs.smartrecruiters.com/ACME/1" {
		t.Errorf("R1 URL = %q, want posting 1 URL", r1.URL)
	}
	wantPlaces := []jobs.Place{{City: "Tampere", Country: "Finland"}, {City: "Oulu", Country: "Finland"}}
	if !reflect.DeepEqual(r1.Places, wantPlaces) {
		t.Errorf("R1 Places = %+v, want %+v", r1.Places, wantPlaces)
	}
	if r1.Remote != "hybrid" {
		t.Errorf("R1 Remote = %q, want hybrid", r1.Remote)
	}
}

func TestFetchSmartRecruitersMergesAcrossPages(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var content []smartRecruitersJob
		if r.URL.Query().Get("offset") == "100" {
			content = []smartRecruitersJob{{
				ID:        "p-100",
				RefNumber: "SHARED",
				Name:      "Engineer",
				Location:  smartRecruitersLocation{City: "Oulu", Country: "fi"},
				Company: struct {
					Identifier string `json:"identifier"`
				}{Identifier: "ACME"},
			}}
		} else {
			content = make([]smartRecruitersJob, 100)
			for i := range content {
				content[i] = smartRecruitersJob{
					ID:        fmt.Sprintf("p-%d", i),
					RefNumber: fmt.Sprintf("R-%d", i),
					Name:      "Engineer",
					Location:  smartRecruitersLocation{City: "Tampere", Country: "fi"},
					Company: struct {
						Identifier string `json:"identifier"`
					}{Identifier: "ACME"},
				}
			}
			content[99].RefNumber = "SHARED"
			content[99].ID = "p-99"
		}
		_ = json.NewEncoder(w).Encode(smartRecruitersPage{TotalFound: 101, Content: content})
	}))
	t.Cleanup(server.Close)
	client := &Client{HTTP: server.Client()}
	feedURL := server.URL + "/v1/companies/ACME/postings?country=fi&limit=100&offset=0"

	parsed, err := client.Fetch(context.Background(), SmartRecruiters, feedURL)
	if err != nil {
		t.Fatalf("fetch: %v", err)
	}
	if len(parsed) != 100 {
		t.Fatalf("got %d jobs, want 100", len(parsed))
	}
	var shared *jobs.Job
	for i := range parsed {
		if parsed[i].GUID == "SHARED" {
			shared = &parsed[i]
		}
	}
	if shared == nil {
		t.Fatal("no SHARED job in result")
	}
	wantPlaces := []jobs.Place{{City: "Tampere", Country: "Finland"}, {City: "Oulu", Country: "Finland"}}
	if !reflect.DeepEqual(shared.Places, wantPlaces) {
		t.Errorf("SHARED Places = %+v, want %+v", shared.Places, wantPlaces)
	}
}
