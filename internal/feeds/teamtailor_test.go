package feeds

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/thvphuc246/finding-jobs-around/internal/jobs"
)

func TestParseTeamtailor(t *testing.T) {
	parsed, err := parseTeamtailor(openFixture(t, "feed.xml"))
	if err != nil {
		t.Fatalf("parse fixture: %v", err)
	}
	if len(parsed) != 6 {
		t.Fatalf("got %d jobs, want 6", len(parsed))
	}
	first := parsed[0]
	if first.GUID != "11111111-1111-1111-1111-111111111111" || first.Title != "Senior Backend Developer" || first.URL != "https://acme.teamtailor.com/jobs/11111111-1111-1111-1111-111111111111" {
		t.Errorf("first job = %+v", first)
	}
	if first.Remote != "hybrid" || first.OpenApplication {
		t.Errorf("first remote/open = %q/%v", first.Remote, first.OpenApplication)
	}
	if first.PublishedAt == nil || !first.PublishedAt.Equal(time.Date(2026, 11, 24, 10, 0, 0, 0, time.FixedZone("", 2*60*60))) {
		t.Errorf("PublishedAt = %v", first.PublishedAt)
	}
	if want := []string{"Go", "Kubernetes", "PostgreSQL"}; !slices.Equal(first.Skills, want) {
		t.Errorf("Skills = %v, want %v", first.Skills, want)
	}
	wantPlaces := []jobs.Place{{City: "Helsinki", Country: "Finland"}, {City: "Turku", Country: "Finland"}, {City: "Stockholm", Country: "Sweden"}}
	if len(first.Places) != len(wantPlaces) {
		t.Fatalf("Places = %+v, want %+v", first.Places, wantPlaces)
	}
	for i := range wantPlaces {
		if first.Places[i] != wantPlaces[i] {
			t.Errorf("Places[%d] = %+v, want %+v", i, first.Places[i], wantPlaces[i])
		}
	}
	wantOpen := []bool{false, true, true, false, true, true}
	for i, want := range wantOpen {
		if parsed[i].OpenApplication != want {
			t.Errorf("job %d open = %v, want %v", i, parsed[i].OpenApplication, want)
		}
	}
	if parsed[1].Places[0].City != "Espoo" || len(parsed[1].Skills) != 0 {
		t.Errorf("second job = %+v", parsed[1])
	}
	if parsed[2].Title != "Avoin hakemus — Data" {
		t.Errorf("title = %q", parsed[2].Title)
	}
}

func TestParseTeamtailorSkipsNonWebLinksAndRejectsNonFeeds(t *testing.T) {
	body := `<?xml version="1.0"?><rss version="2.0" xmlns:tt="https://teamtailor.com/locations"><channel><item><title>Bad</title><link>javascript:alert(1)</link><guid>bad</guid></item><item><title>Good</title><link>https://acme.teamtailor.com/jobs/1</link><guid>good</guid></item></channel></rss>`
	parsed, err := parseTeamtailor(strings.NewReader(body))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(parsed) != 1 || parsed[0].GUID != "good" {
		t.Fatalf("parsed = %+v", parsed)
	}
	for _, bad := range []string{`<html></html>`, `<?xml version="1.0"?><rss version="2.0"><channel></channel></rss>`} {
		if _, err := parseTeamtailor(strings.NewReader(bad)); err == nil {
			t.Errorf("parse accepted %q", bad)
		}
	}
}
