package feeds

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/thvphuc246/finding-jobs-around/internal/jobs"
)

func TestParseAshby(t *testing.T) {
	parsed, err := parseAshby(openFixture(t, "ashby.json"))
	if err != nil {
		t.Fatalf("parse fixture: %v", err)
	}
	if len(parsed) != 3 {
		t.Fatalf("got %d jobs, want 3", len(parsed))
	}
	first := parsed[0]
	published := time.Date(2026, 12, 4, 10, 24, 15, 376000000, time.UTC)
	if first.GUID != "15c06195-aafa-4590-8355-c7242eed070a" || first.Title != "Open application, Finland" || first.URL != "https://jobs.ashbyhq.com/distance/15c06195-aafa-4590-8355-c7242eed070a" {
		t.Errorf("first = %+v", first)
	}
	if first.Remote != "none" || !first.OpenApplication {
		t.Errorf("first remote/open = %q/%v", first.Remote, first.OpenApplication)
	}
	if first.PublishedAt == nil || !first.PublishedAt.Equal(published) {
		t.Errorf("PublishedAt = %v, want %v", first.PublishedAt, published)
	}
	if want := []jobs.Place{{City: "Helsinki", Country: "Finland"}}; !reflect.DeepEqual(first.Places, want) {
		t.Errorf("Places = %+v, want %+v", first.Places, want)
	}
	if want := []jobs.Place{{City: "Bath", Country: "United Kingdom"}}; !reflect.DeepEqual(parsed[2].Places, want) {
		t.Errorf("third Places = %+v, want %+v", parsed[2].Places, want)
	}
}

func TestParseAshbyDescriptions(t *testing.T) {
	body := `{"jobs":[{"id":"1","title":"Developer","jobUrl":"https://jobs.ashbyhq.com/acme/1","descriptionPlain":"We use Rust and Docker."},{"id":"2","title":"Open application","jobUrl":"https://jobs.ashbyhq.com/acme/2","descriptionPlain":"Say hello."}]}`
	parsed, err := parseAshby(strings.NewReader(body))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(parsed) != 2 {
		t.Fatalf("parsed %d jobs, want 2", len(parsed))
	}
	if parsed[0].Description != "We use Rust and Docker." || strings.Contains(parsed[0].Description, "<") {
		t.Errorf("normal description = %q", parsed[0].Description)
	}
	if len(parsed[0].Skills) == 0 {
		t.Error("normal job has no skills")
	}
	if parsed[1].Description != "Say hello." || len(parsed[1].Skills) != 0 {
		t.Errorf("open application = %+v", parsed[1])
	}
}

func TestParseAshbySkipsUnlistedAndReadsRemote(t *testing.T) {
	body := `{"jobs":[{"id":"1","title":"Hidden","jobUrl":"https://jobs.ashbyhq.com/acme/1","isListed":false},{"id":"2","title":"Remote Role","jobUrl":"https://jobs.ashbyhq.com/acme/2","isListed":true,"workplaceType":"Remote","isRemote":true},{"id":"3","title":"Hybrid Role","jobUrl":"https://jobs.ashbyhq.com/acme/3","isListed":true,"workplaceType":"Hybrid","isRemote":false}]}`
	parsed, err := parseAshby(strings.NewReader(body))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(parsed) != 2 {
		t.Fatalf("got %d jobs, want 2", len(parsed))
	}
	if parsed[0].Remote != "remote" || parsed[1].Remote != "hybrid" {
		t.Errorf("remote values = %q, %q", parsed[0].Remote, parsed[1].Remote)
	}
	if _, err := parseAshby(strings.NewReader(`{"jobs":`)); err == nil {
		t.Fatal("broken JSON returned no error")
	}
}
