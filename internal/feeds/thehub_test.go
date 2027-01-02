package feeds

import (
	"context"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/thvphuc246/finding-jobs-around/internal/jobs"
)

func TestHubAds(t *testing.T) {
	server, _ := serveRoutes(t, map[string]testResponse{
		"/api/v2/jobs": {body: loadFixtureString(t, "thehub-ads.json")},
	})
	client := clientForServer(t, server)

	ads, err := client.HubAds(context.Background())
	if err != nil {
		t.Fatalf("HubAds: %v", err)
	}
	want := map[string][]string{
		"brella-oy":         {"6b213d2ec216f7d8b2fcafc6"},
		"ventura-labs-oy-1": {"6b0f1732919e9cc91c909738"},
		"aivalus":           {"6b21c5798c09c9d95328287b"},
		"crave-now":         {"6b2a54a9609ea38889e63a8a", "6b2a5ba4609ea38889e6a068"},
	}
	if !reflect.DeepEqual(ads, want) {
		t.Errorf("HubAds = %v, want %v", ads, want)
	}
}

func TestHubAdsErrors(t *testing.T) {
	tests := []struct {
		name     string
		response testResponse
	}{
		{name: "total zero", response: testResponse{body: `{"total":0,"docs":[]}`}},
		{name: "fewer docs than total", response: testResponse{body: `{"total":2,"docs":[{"id":"a","company":{"key":"acme"}}]}`}},
		{name: "doc without company key", response: testResponse{body: `{"total":1,"docs":[{"id":"a","company":{}}]}`}},
		{name: "http 500", response: testResponse{status: http.StatusInternalServerError, body: `{}`}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			server, _ := serveRoutes(t, map[string]testResponse{"/api/v2/jobs": test.response})
			client := clientForServer(t, server)
			if _, err := client.HubAds(context.Background()); err == nil {
				t.Fatal("HubAds returned no error")
			}
		})
	}
}

func TestHubJobs(t *testing.T) {
	const id = "6b0f1732919e9cc91c909738"
	server, hits := serveRoutes(t, map[string]testResponse{
		"/api/jobs/" + id: {body: loadFixtureString(t, "thehub-ad.json")},
	})
	client := clientForServer(t, server)

	parsed, err := client.HubJobs(context.Background(), []string{id})
	if err != nil {
		t.Fatalf("HubJobs: %v", err)
	}
	if len(parsed) != 1 {
		t.Fatalf("got %d jobs, want 1", len(parsed))
	}
	job := parsed[0]
	if job.GUID != id || job.URL != "https://thehub.io/jobs/"+id {
		t.Errorf("GUID/URL = %q/%q", job.GUID, job.URL)
	}
	if job.Title != "Software Engineer (Full-Stack Developer)" {
		t.Errorf("Title = %q", job.Title)
	}
	published := time.Date(2026, 12, 1, 18, 51, 32, 58000000, time.UTC)
	if job.PublishedAt == nil || !job.PublishedAt.Equal(published) {
		t.Errorf("PublishedAt = %v, want %v", job.PublishedAt, published)
	}
	if want := []jobs.Place{{City: "Helsinki", Country: "Finland"}}; !reflect.DeepEqual(job.Places, want) {
		t.Errorf("Places = %+v, want %+v", job.Places, want)
	}
	if job.Remote != "none" || job.OpenApplication {
		t.Errorf("Remote/OpenApplication = %q/%v", job.Remote, job.OpenApplication)
	}
	if strings.Contains(job.Description, "<") || !strings.Contains(job.Description, "About the role") {
		t.Errorf("Description = %q", job.Description)
	}
	if !slices.Contains(job.Skills, "TypeScript") {
		t.Errorf("Skills = %v, want TypeScript", job.Skills)
	}
	if got := hits.get("/api/jobs/" + id); got != 1 {
		t.Errorf("ad requested %d times, want 1", got)
	}
}

func TestHubJobsEdgeCases(t *testing.T) {
	tests := []struct {
		name       string
		ids        []string
		routes     map[string]testResponse
		wantCount  int
		wantPlaces []jobs.Place
		wantErr    bool
	}{
		{
			name: "extra locations are added",
			ids:  []string{"ad-1"},
			routes: map[string]testResponse{
				"/api/jobs/ad-1": {body: `{"doc":{"id":"ad-1","title":"Engineer","description":"<p>Build things.</p>","location":{"locality":"Helsinki","country":"Finland"},"extraLocations":[{"location":{"locality":"Tampere","country":"Finland"}}]}}`},
			},
			wantCount:  1,
			wantPlaces: []jobs.Place{{City: "Helsinki", Country: "Finland"}, {City: "Tampere", Country: "Finland"}},
		},
		{
			name: "posted ad without a location is kept",
			ids:  []string{"ad-1"},
			routes: map[string]testResponse{
				"/api/jobs/ad-1": {body: `{"doc":{"id":"ad-1","title":"Engineer","description":"<p>Build things.</p>","scraped":false,"location":{}}}`},
			},
			wantCount:  1,
			wantPlaces: []jobs.Place{},
		},
		{
			name: "copied ad without a location is skipped",
			ids:  []string{"ad-1"},
			routes: map[string]testResponse{
				"/api/jobs/ad-1": {body: `{"doc":{"id":"ad-1","title":"Engineer","description":"<p>Build things.</p>","scraped":true,"location":{}}}`},
			},
			wantCount: 0,
		},
		{
			name: "copied ad with a location is kept",
			ids:  []string{"ad-1"},
			routes: map[string]testResponse{
				"/api/jobs/ad-1": {body: `{"doc":{"id":"ad-1","title":"Engineer","description":"<p>Build things.</p>","scraped":true,"location":{"locality":"Helsinki","country":"Finland"}}}`},
			},
			wantCount:  1,
			wantPlaces: []jobs.Place{{City: "Helsinki", Country: "Finland"}},
		},
		{
			name: "one 404 among two ads is skipped",
			ids:  []string{"ad-1", "missing"},
			routes: map[string]testResponse{
				"/api/jobs/ad-1": {body: `{"doc":{"id":"ad-1","title":"Engineer","description":"<p>Build things.</p>","location":{"locality":"Helsinki","country":"Finland"}}}`},
			},
			wantCount:  1,
			wantPlaces: []jobs.Place{{City: "Helsinki", Country: "Finland"}},
		},
		{
			name:    "all ads 404",
			ids:     []string{"missing-1", "missing-2"},
			routes:  map[string]testResponse{},
			wantErr: true,
		},
		{
			name: "an ad returns 500",
			ids:  []string{"ad-1"},
			routes: map[string]testResponse{
				"/api/jobs/ad-1": {status: http.StatusInternalServerError, body: `{}`},
			},
			wantErr: true,
		},
		{
			name: "a mismatched id",
			ids:  []string{"ad-1"},
			routes: map[string]testResponse{
				"/api/jobs/ad-1": {body: `{"doc":{"id":"other","title":"Engineer","description":"<p>Build things.</p>","location":{"locality":"Helsinki","country":"Finland"}}}`},
			},
			wantErr: true,
		},
		{
			name: "an empty title",
			ids:  []string{"ad-1"},
			routes: map[string]testResponse{
				"/api/jobs/ad-1": {body: `{"doc":{"id":"ad-1","title":"   ","description":"<p>Build things.</p>","location":{"locality":"Helsinki","country":"Finland"}}}`},
			},
			wantErr: true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			server, _ := serveRoutes(t, test.routes)
			client := clientForServer(t, server)
			parsed, err := client.HubJobs(context.Background(), test.ids)
			if test.wantErr {
				if err == nil {
					t.Fatal("HubJobs returned no error")
				}
				return
			}
			if err != nil {
				t.Fatalf("HubJobs: %v", err)
			}
			if len(parsed) != test.wantCount {
				t.Fatalf("got %d jobs, want %d", len(parsed), test.wantCount)
			}
			if test.wantCount == 0 {
				return
			}
			if !reflect.DeepEqual(parsed[0].Places, test.wantPlaces) {
				t.Errorf("Places = %+v, want %+v", parsed[0].Places, test.wantPlaces)
			}
		})
	}
}
