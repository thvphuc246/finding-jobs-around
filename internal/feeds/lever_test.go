package feeds

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/thvphuc246/finding-jobs-around/internal/jobs"
)

func TestParseLever(t *testing.T) {
	parsed, err := parseLever(openFixture(t, "lever.json"))
	if err != nil {
		t.Fatalf("parse fixture: %v", err)
	}
	if len(parsed) != 3 {
		t.Fatalf("got %d jobs, want 3", len(parsed))
	}
	first := parsed[0]
	published := time.Date(2026, 10, 14, 13, 29, 3, 128000000, time.UTC)
	if first.GUID != "bb541133-3100-4440-bab3-de49455ce5d3" || first.Title != "Director of Sales, Western Canada" || first.URL != "https://jobs.lever.co/keyloop/bb541133-3100-4440-bab3-de49455ce5d3" {
		t.Errorf("first = %+v", first)
	}
	if first.Remote != "remote" || first.OpenApplication {
		t.Errorf("first remote/open = %q/%v", first.Remote, first.OpenApplication)
	}
	if first.PublishedAt == nil || !first.PublishedAt.Equal(published) {
		t.Errorf("PublishedAt = %v, want %v", first.PublishedAt, published)
	}
	if want := []jobs.Place{{Country: "CA"}}; !reflect.DeepEqual(first.Places, want) {
		t.Errorf("Places = %+v, want %+v", first.Places, want)
	}
	if parsed[1].Places[0].Country != "DE" || parsed[1].Remote != "remote" {
		t.Errorf("second = %+v", parsed[1])
	}
	if parsed[2].Places[0].Country != "IN" || parsed[2].Remote != "hybrid" {
		t.Errorf("third = %+v", parsed[2])
	}
}

func TestParseLeverFinnishCountryOrCity(t *testing.T) {
	body := `[{"id":"1","text":"Engineer","hostedUrl":"https://jobs.lever.co/acme/1","country":"FI","workplaceType":"onsite","categories":{"allLocations":["Remote"]},"descriptionPlain":"Go developer"},{"id":"2","text":"Engineer","hostedUrl":"https://jobs.lever.co/acme/2","country":"SE","createdAt":1791984543128,"categories":{"allLocations":["Helsinki, Finland"]}}]`
	parsed, err := parseLever(strings.NewReader(body))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(parsed) != 2 {
		t.Fatalf("got %d jobs", len(parsed))
	}
	if want := []jobs.Place{{Country: "Finland"}}; !reflect.DeepEqual(parsed[0].Places, want) {
		t.Errorf("first Places = %+v, want %+v", parsed[0].Places, want)
	}
	if want := []jobs.Place{{City: "Helsinki", Country: "Finland"}}; !reflect.DeepEqual(parsed[1].Places, want) {
		t.Errorf("second Places = %+v, want %+v", parsed[1].Places, want)
	}
	if parsed[0].Remote != "none" || parsed[1].PublishedAt == nil {
		t.Errorf("first remote = %q, second published = %v", parsed[0].Remote, parsed[1].PublishedAt)
	}
	if _, err := parseLever(strings.NewReader(`[`)); err == nil {
		t.Fatal("broken JSON returned no error")
	}
}
