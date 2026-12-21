package feeds

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/thvphuc246/finding-jobs-around/internal/jobs"
)

func TestParsePersonioXML(t *testing.T) {
	parsed, err := parsePersonio(openFixture(t, "personio.xml"))
	if err != nil {
		t.Fatalf("parse fixture: %v", err)
	}
	if len(parsed) != 3 {
		t.Fatalf("got %d jobs, want 3", len(parsed))
	}
	first := parsed[0]
	published := time.Date(2026, 10, 13, 15, 55, 56, 0, time.UTC)
	if first.GUID != "2840911" || first.Title != "Customer Success Manager Digital - Finland (m/f/d)" || first.URL != "https://matrix42.jobs.personio.com/job/2840911" {
		t.Errorf("first = %+v", first)
	}
	if first.Remote != "none" || first.OpenApplication {
		t.Errorf("first remote/open = %q/%v", first.Remote, first.OpenApplication)
	}
	if first.PublishedAt == nil || !first.PublishedAt.Equal(published) {
		t.Errorf("PublishedAt = %v, want %v", first.PublishedAt, published)
	}
	wantPlaces := []jobs.Place{{City: "Espoo", Country: "Finland"}, {Country: "Finland"}}
	if !reflect.DeepEqual(first.Places, wantPlaces) {
		t.Errorf("Places = %+v, want %+v", first.Places, wantPlaces)
	}
	if parsed[2].Places[0].Country != "Remote (Deutschland)" {
		t.Errorf("third places = %+v", parsed[2].Places)
	}
}

func TestParsePersonioSearch(t *testing.T) {
	parsed, err := parsePersonio(openFixture(t, "personio-search.json"))
	if err != nil {
		t.Fatalf("parse fixture: %v", err)
	}
	if len(parsed) != 3 {
		t.Fatalf("got %d jobs, want 3", len(parsed))
	}
	fillPersonioURLs(parsed, "https://matrix42.jobs.personio.com/search.json")
	first := parsed[0]
	if first.GUID != "2892513" || first.Title != "Senior Key Account Manager" || first.URL != "https://matrix42.jobs.personio.com/job/2892513" {
		t.Errorf("first = %+v", first)
	}
	if first.Remote != "none" || first.OpenApplication || first.PublishedAt != nil {
		t.Errorf("first remote/open/published = %q/%v/%v", first.Remote, first.OpenApplication, first.PublishedAt)
	}
	wantPlaces := []jobs.Place{{City: "Tampere", Country: "Finland"}, {Country: "Finland"}}
	if !reflect.DeepEqual(first.Places, wantPlaces) {
		t.Errorf("Places = %+v, want %+v", first.Places, wantPlaces)
	}
}

func TestFetchPersonioFallsBackToSearch(t *testing.T) {
	searchJSON, err := io.ReadAll(openFixture(t, "personio-search.json"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	var xmlRequests, searchRequests int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/xml":
			xmlRequests++
			http.NotFound(w, r)
		case "/search.json":
			searchRequests++
			_, _ = w.Write(searchJSON)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	client := &Client{HTTP: server.Client()}
	parsed, err := client.Fetch(context.Background(), Personio, server.URL+"/xml")
	if err != nil {
		t.Fatalf("fetch personio: %v", err)
	}
	if xmlRequests != 1 || searchRequests != 1 || len(parsed) != 3 {
		t.Fatalf("requests=%d/%d jobs=%d", xmlRequests, searchRequests, len(parsed))
	}
	if parsed[0].URL != server.URL+"/job/2892513" {
		t.Errorf("URL = %q", parsed[0].URL)
	}
}

func TestParsePersonioRejectsBroken(t *testing.T) {
	if _, err := parsePersonio(strings.NewReader(`[{"id":`)); err == nil {
		t.Fatal("broken search JSON returned no error")
	}
	if _, err := parsePersonio(strings.NewReader(`<workzag-jobs><position>`)); err == nil {
		t.Fatal("broken XML returned no error")
	}
}
