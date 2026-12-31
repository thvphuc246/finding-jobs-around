package feeds

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/thvphuc246/finding-jobs-around/internal/jobs"
)

func leverServer(t *testing.T, postings []map[string]any) *httptest.Server {
	t.Helper()
	body, err := json.Marshal(postings)
	if err != nil {
		t.Fatalf("marshal lever feed: %v", err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(body)
	}))
	t.Cleanup(server.Close)
	return server
}

func testLeverPosting(id, title string) map[string]any {
	return map[string]any{
		"id":        id,
		"text":      title,
		"hostedUrl": "https://jobs.lever.co/acme/" + id,
	}
}

func TestFetchKeepsAtMostMaxJobs(t *testing.T) {
	postings := make([]map[string]any, 0, MaxJobs+1)
	for i := 0; i <= MaxJobs; i++ {
		postings = append(postings, testLeverPosting(fmt.Sprintf("job-%04d", i), "Engineer"))
	}
	server := leverServer(t, postings)
	client := &Client{HTTP: server.Client()}

	got, err := client.Fetch(context.Background(), Lever, server.URL+"/jobs")
	if err != nil {
		t.Fatalf("Fetch returned error: %v", err)
	}
	if len(got) != MaxJobs {
		t.Fatalf("got %d jobs, want %d", len(got), MaxJobs)
	}
	if got[0].GUID != "job-0000" || got[len(got)-1].GUID != "job-0999" {
		t.Errorf("kept from %q to %q, want job-0000 to job-0999", got[0].GUID, got[len(got)-1].GUID)
	}
}

func TestFetchSkipsInvalidJobIdentity(t *testing.T) {
	server := leverServer(t, []map[string]any{
		testLeverPosting("job-1", "First"),
		testLeverPosting(strings.Repeat("g", 201), "Overlong GUID"),
		testLeverPosting("job-2", "Second"),
	})
	client := &Client{HTTP: server.Client()}

	got, err := client.Fetch(context.Background(), Lever, server.URL+"/jobs")
	if err != nil {
		t.Fatalf("Fetch returned error: %v", err)
	}
	if len(got) != 2 || got[0].GUID != "job-1" || got[1].GUID != "job-2" {
		t.Fatalf("got %+v, want job-1 and job-2", got)
	}
}

func TestFetchRemovesNULFromLeverTitle(t *testing.T) {
	server := leverServer(t, []map[string]any{
		testLeverPosting("job-1", "Engineer\x00"),
	})
	client := &Client{HTTP: server.Client()}

	got, err := client.Fetch(context.Background(), Lever, server.URL+"/jobs")
	if err != nil {
		t.Fatalf("Fetch returned error: %v", err)
	}
	if len(got) != 1 || got[0].Title != "Engineer" {
		t.Fatalf("got %+v, want title Engineer", got)
	}
}

func TestFetchCutsLongTitleAndPlace(t *testing.T) {
	server := leverServer(t, []map[string]any{{
		"id":         "job-1",
		"text":       strings.Repeat("ä", 301),
		"hostedUrl":  "https://jobs.lever.co/acme/job-1",
		"categories": map[string]any{"allLocations": []string{strings.Repeat("b", 101)}},
	}})
	client := &Client{HTTP: server.Client()}

	got, err := client.Fetch(context.Background(), Lever, server.URL+"/jobs")
	if err != nil {
		t.Fatalf("Fetch returned error: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("got %d jobs, want 1", len(got))
	}
	if utf8.RuneCountInString(got[0].Title) != 300 {
		t.Errorf("title has %d runes, want 300", utf8.RuneCountInString(got[0].Title))
	}
	if len(got[0].Places) != 1 || utf8.RuneCountInString(got[0].Places[0].Country) != 100 {
		t.Errorf("places = %+v, want one country of 100 runes", got[0].Places)
	}
}

func TestLimitJobsCutsFieldsAndPlaces(t *testing.T) {
	places := make([]jobs.Place, 51)
	for i := range places {
		places[i] = jobs.Place{City: strings.Repeat("c", 101), Country: strings.Repeat("k", 101)}
	}
	job := jobs.Job{
		GUID:        "job-1",
		URL:         "https://acme.example/job-1",
		Title:       strings.Repeat("t", 301),
		Remote:      strings.Repeat("r", 51),
		Description: strings.Repeat("d", 20001),
		Places:      places,
	}

	got := limitJobs([]jobs.Job{job})
	if len(got) != 1 {
		t.Fatalf("got %d jobs, want 1", len(got))
	}
	if utf8.RuneCountInString(got[0].Title) != 300 || utf8.RuneCountInString(got[0].Remote) != 50 || utf8.RuneCountInString(got[0].Description) != 20000 {
		t.Errorf("cut lengths = %d/%d/%d, want 300/50/20000",
			utf8.RuneCountInString(got[0].Title), utf8.RuneCountInString(got[0].Remote), utf8.RuneCountInString(got[0].Description))
	}
	if len(got[0].Places) != 50 {
		t.Fatalf("got %d places, want 50", len(got[0].Places))
	}
	if utf8.RuneCountInString(got[0].Places[0].City) != 100 || utf8.RuneCountInString(got[0].Places[0].Country) != 100 {
		t.Errorf("place lengths = %d/%d, want 100/100",
			utf8.RuneCountInString(got[0].Places[0].City), utf8.RuneCountInString(got[0].Places[0].Country))
	}
}

func TestLimitJobsDropsInvalidUTF8(t *testing.T) {
	job := jobs.Job{
		GUID:        "job-1",
		URL:         "https://acme.example/job-1",
		Title:       "A\xffB",
		Description: "C\xffD",
	}
	got := limitJobs([]jobs.Job{job})
	if len(got) != 1 || got[0].Title != "AB" || got[0].Description != "CD" {
		t.Fatalf("got %+v, want title AB and description CD", got)
	}
}
