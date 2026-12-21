package feeds

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/thvphuc246/finding-jobs-around/internal/jobs"
)

func TestParseTalentadoreJSON(t *testing.T) {
	parsed, err := parseTalentadore(openFixture(t, "talentadore.json"))
	if err != nil {
		t.Fatalf("parse fixture: %v", err)
	}
	if len(parsed) != 3 {
		t.Fatalf("got %d jobs, want 3", len(parsed))
	}
	first := parsed[0]
	published := time.Date(2024, 12, 31, 22, 0, 0, 0, time.UTC)
	if first.GUID != "K6OlK" || first.Title != "Open application Finland" || first.URL != "https://ats.talentadore.com/apply/open-application-finland/8RbaMJ" {
		t.Errorf("first = %+v", first)
	}
	if first.Remote != "none" || !first.OpenApplication {
		t.Errorf("first remote/open = %q/%v", first.Remote, first.OpenApplication)
	}
	if first.PublishedAt == nil || !first.PublishedAt.Equal(published) {
		t.Errorf("PublishedAt = %v, want %v", first.PublishedAt, published)
	}
	if want := []jobs.Place{{City: "Espoo", Country: "Finland"}}; !reflect.DeepEqual(first.Places, want) {
		t.Errorf("Places = %+v, want %+v", first.Places, want)
	}
	if parsed[2].Title != "Open application Sweden" || !parsed[2].OpenApplication || parsed[2].Places[0] != (jobs.Place{City: "Västerås", Country: "Sverige"}) {
		t.Errorf("third = %+v", parsed[2])
	}
	if parsed[1].OpenApplication {
		t.Errorf("second is open application")
	}
}

func TestParseTalentadoreRSS(t *testing.T) {
	parsed, err := parseTalentadore(openFixture(t, "talentadore.rss"))
	if err != nil {
		t.Fatalf("parse fixture: %v", err)
	}
	if len(parsed) != 3 {
		t.Fatalf("got %d jobs, want 3", len(parsed))
	}
	first := parsed[0]
	if first.GUID != "8RbaMJ" || first.Title != "Open application Finland" || first.URL != "https://ats.talentadore.com/apply/open-application-finland/8RbaMJ" {
		t.Errorf("first = %+v", first)
	}
	if !first.OpenApplication || first.Remote != "none" {
		t.Errorf("first open/remote = %v/%q", first.OpenApplication, first.Remote)
	}
	wantPublished := time.Date(2024, 12, 31, 22, 0, 0, 0, time.UTC)
	if first.PublishedAt == nil || !first.PublishedAt.Equal(wantPublished) {
		t.Errorf("PublishedAt = %v, want %v", first.PublishedAt, wantPublished)
	}
	if want := []jobs.Place{{City: "Espoo", Country: "Finland"}}; !reflect.DeepEqual(first.Places, want) {
		t.Errorf("Places = %+v, want %+v", first.Places, want)
	}
	if parsed[2].Places[0] != (jobs.Place{City: "Västerås", Country: "Sverige"}) {
		t.Errorf("third places = %+v", parsed[2].Places)
	}
}

func TestParseTalentadoreEmptyAndLocationFallback(t *testing.T) {
	parsed, err := parseTalentadore(strings.NewReader(`{"jobs":[]}`))
	if err != nil || len(parsed) != 0 {
		t.Fatalf("empty = %v, %v", parsed, err)
	}
	body := `{"jobs":[{"id":"a","name":"Dev","link":"https://ats.talentadore.com/apply/dev/x","city":"","country":"","location":"Street 1, 02600 Espoo","start_date":"2026-01-02T03:04:05"}]}`
	parsed, err = parseTalentadore(strings.NewReader(body))
	if err != nil {
		t.Fatalf("parse fallback: %v", err)
	}
	if len(parsed) != 1 || parsed[0].Places[0].City != "Espoo" {
		t.Fatalf("fallback places = %+v", parsed)
	}
	if _, err := parseTalentadore(strings.NewReader(`{"jobs":`)); err == nil {
		t.Fatal("broken JSON returned no error")
	}
}
