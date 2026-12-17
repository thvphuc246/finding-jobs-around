package recruitee

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/thvphuc246/finding-jobs-around/internal/teamtailor"
)

func TestFeedURL(t *testing.T) {
	tests := []struct {
		name       string
		careersURL string
		want       string
		ok         bool
	}{
		{name: "subdomain root", careersURL: "https://acme.recruitee.com", want: "https://acme.recruitee.com/api/offers/", ok: true},
		{name: "job page path", careersURL: "https://acme.recruitee.com/o/engineer", want: "https://acme.recruitee.com/api/offers/", ok: true},
		{name: "http is upgraded", careersURL: "http://acme.recruitee.com", want: "https://acme.recruitee.com/api/offers/", ok: true},
		{name: "uppercase host", careersURL: "https://ACME.Recruitee.com", want: "https://ACME.Recruitee.com/api/offers/", ok: true},
		{name: "custom domain", careersURL: "https://careers.norrin.com", ok: false},
		{name: "lookalike domain", careersURL: "https://recruitee.com.evil.example", ok: false},
		{name: "unparseable", careersURL: "://bad", ok: false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, ok := FeedURL(test.careersURL)
			if ok != test.ok || got != test.want {
				t.Fatalf("FeedURL(%q) = %q, %v; want %q, %v", test.careersURL, got, ok, test.want, test.ok)
			}
		})
	}
}

func TestParse(t *testing.T) {
	file, err := os.Open("testdata/offers.json")
	if err != nil {
		t.Fatalf("open fixture: %v", err)
	}
	defer func() { _ = file.Close() }()

	jobs, err := Parse(file)
	if err != nil {
		t.Fatalf("parse fixture: %v", err)
	}

	first := time.Date(2026, 6, 10, 10, 10, 10, 0, time.UTC)
	second := time.Date(2026, 2, 2, 15, 34, 23, 0, time.UTC)
	third := time.Date(2025, 10, 9, 6, 53, 35, 0, time.UTC)
	fourth := time.Date(2026, 10, 20, 11, 55, 43, 0, time.UTC)

	want := []teamtailor.Job{
		{
			GUID:        "2631808",
			Title:       "AI Solution Architect",
			URL:         "https://careers.norrin.com/o/ai-solution-architect-1",
			PublishedAt: &first,
			Remote:      "hybrid",
			Places: []teamtailor.Place{
				{City: "Espoo", Country: "Finland"},
				{City: "Helsinki", Country: "Finland"},
				{City: "Tampere", Country: "Finland"},
			},
			Skills: []string{},
		},
		{
			GUID:        "2440987",
			Title:       "Software Engineer (Azure)",
			URL:         "https://careers.norrin.com/o/software-engineer-azure",
			PublishedAt: &second,
			Remote:      "hybrid",
			Places: []teamtailor.Place{
				{City: "Ho Chi Minh", Country: "VN"},
			},
			Skills: []string{".NET", "Azure", "C#"},
		},
		{
			GUID:            "2302073",
			Title:           "Open Application",
			URL:             "https://careers.norrin.com/o/avoin-hakemus-3",
			PublishedAt:     &third,
			Remote:          "hybrid",
			OpenApplication: true,
			Places: []teamtailor.Place{
				{City: "Helsinki", Country: "Finland"},
				{City: "Espoo", Country: "Finland"},
				{City: "Tampere", Country: "Finland"},
			},
		},
		{
			GUID:        "2790634",
			Title:       "Product Consultant (m/w/d) Healthcare Analytics",
			URL:         "https://logex.recruitee.com/o/product-consultant-mwd-healthcare-analytics",
			PublishedAt: &fourth,
			Remote:      "remote",
			Places: []teamtailor.Place{
				{City: "Hamburg", Country: "DE"},
				{City: "Cologne", Country: "DE"},
			},
			Skills: []string{},
		},
	}

	if !reflect.DeepEqual(jobs, want) {
		t.Fatalf("jobs = %+v,\nwant %+v", jobs, want)
	}
}

func TestParseSkipsNonWebLinks(t *testing.T) {
	body := `{"offers":[{"id":1,"title":"Bad","careers_url":"javascript:alert(1)"},{"id":2,"title":"Good","careers_url":"https://logex.recruitee.com/o/good"}]}`
	jobs, err := Parse(strings.NewReader(body))
	if err != nil {
		t.Fatalf("parse offers: %v", err)
	}
	if len(jobs) != 1 {
		t.Fatalf("got %d jobs, want 1", len(jobs))
	}
	if jobs[0].GUID != "2" || jobs[0].URL != "https://logex.recruitee.com/o/good" {
		t.Errorf("job = %+v", jobs[0])
	}
}

func TestParseEmptyFeed(t *testing.T) {
	jobs, err := Parse(strings.NewReader(`{"offers":[]}`))
	if err != nil {
		t.Fatalf("parse empty feed: %v", err)
	}
	if len(jobs) != 0 {
		t.Fatalf("jobs = %+v, want none", jobs)
	}
}

func TestParseRejectsBrokenJSON(t *testing.T) {
	if _, err := Parse(strings.NewReader(`{"offers":`)); err == nil {
		t.Fatal("parse broken JSON returned no error")
	}
}

func TestFetch(t *testing.T) {
	fixture, err := os.ReadFile("testdata/offers.json")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/offers/" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(fixture)
	}))
	t.Cleanup(server.Close)

	jobs, err := (&Client{HTTP: server.Client()}).Fetch(context.Background(), server.URL+"/api/offers/")
	if err != nil {
		t.Fatalf("fetch offers: %v", err)
	}
	if len(jobs) != 4 {
		t.Fatalf("jobs = %d, want 4", len(jobs))
	}
}

func TestFetchReturnsErrorOnFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(server.Close)

	if _, err := (&Client{HTTP: server.Client()}).Fetch(context.Background(), server.URL+"/api/offers/"); err == nil {
		t.Fatal("fetch of a 500 response returned no error")
	}
}
