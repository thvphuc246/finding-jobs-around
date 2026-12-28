package feeds

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/thvphuc246/finding-jobs-around/internal/jobs"
)

func TestParseBreezy(t *testing.T) {
	parsed, err := parseBreezy(openFixture(t, "breezy.json"))
	if err != nil {
		t.Fatalf("parse fixture: %v", err)
	}
	if len(parsed) != 1 {
		t.Fatalf("got %d jobs, want 1", len(parsed))
	}
	first := parsed[0]
	published := time.Date(2026, 12, 14, 13, 37, 49, 411000000, time.UTC)
	if first.GUID != "c0559b32d49d" || first.Title != "Engineering Director" || first.URL != "https://leaddesk.breezy.hr/p/c0559b32d49d-engineering-director" {
		t.Errorf("first = %+v", first)
	}
	if first.Remote != "remote" || first.OpenApplication {
		t.Errorf("first remote/open = %q/%v", first.Remote, first.OpenApplication)
	}
	if first.PublishedAt == nil || !first.PublishedAt.Equal(published) {
		t.Errorf("PublishedAt = %v, want %v", first.PublishedAt, published)
	}
	if want := []jobs.Place{{City: "Helsinki", Country: "Finland"}}; !reflect.DeepEqual(first.Places, want) {
		t.Errorf("Places = %+v, want %+v", first.Places, want)
	}
}

func TestParseBreezyDescriptions(t *testing.T) {
	body := `[{"id":"1","name":"Developer","url":"https://acme.breezy.hr/p/1","description":"<p>We use Python.</p>","location":{"country":{"id":"FI"}}},{"id":"2","name":"Open application","url":"https://acme.breezy.hr/p/2","description":"<p>Say hello.</p>","location":{"country":{"id":"FI"}}}]`
	parsed, err := parseBreezy(strings.NewReader(body))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(parsed) != 2 {
		t.Fatalf("parsed %d jobs, want 2", len(parsed))
	}
	if parsed[0].Description != "We use Python." || strings.Contains(parsed[0].Description, "<") {
		t.Errorf("normal description = %q", parsed[0].Description)
	}
	if len(parsed[0].Skills) == 0 {
		t.Error("normal job has no skills")
	}
	if parsed[1].Description != "Say hello." || len(parsed[1].Skills) != 0 {
		t.Errorf("open application = %+v", parsed[1])
	}
}

func TestParseBreezyWorldwideIsAbroad(t *testing.T) {
	body := `[{"id":"1","name":"Engineer","url":"https://acme.breezy.hr/p/1","published_date":"2026-12-14T13:37:49.411Z","location":{"city":"Berlin","is_remote":false,"country":{"id":"worldwide"}},"locations":[{"city":"Berlin","country":{"id":"worldwide"}}]}]`
	parsed, err := parseBreezy(strings.NewReader(body))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(parsed) != 1 || parsed[0].Remote != "none" {
		t.Fatalf("parsed = %+v", parsed)
	}
	if want := []jobs.Place{{City: "Berlin", Country: "worldwide"}}; !reflect.DeepEqual(parsed[0].Places, want) {
		t.Errorf("Places = %+v, want %+v", parsed[0].Places, want)
	}
	if _, err := parseBreezy(strings.NewReader(`[`)); err == nil {
		t.Fatal("broken JSON returned no error")
	}
}
