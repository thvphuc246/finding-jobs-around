package feeds

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/thvphuc246/finding-jobs-around/internal/jobs"
)

func TestParseGreenhouse(t *testing.T) {
	parsed, err := parseGreenhouse(openFixture(t, "greenhouse.json"))
	if err != nil {
		t.Fatalf("parse fixture: %v", err)
	}
	if len(parsed) != 3 {
		t.Fatalf("got %d jobs, want 3", len(parsed))
	}
	first := parsed[0]
	published := time.Date(2026, 2, 6, 14, 18, 4, 0, time.UTC)
	if first.GUID != "5790147004" || first.Title != "Senior Data Scientist" || first.URL != "https://job-boards.greenhouse.io/smartlyio/jobs/5790147004" {
		t.Errorf("first = %+v", first)
	}
	if first.Remote != "none" || first.OpenApplication {
		t.Errorf("first remote/open = %q/%v", first.Remote, first.OpenApplication)
	}
	if first.PublishedAt == nil || !first.PublishedAt.Equal(published) {
		t.Errorf("PublishedAt = %v, want %v", first.PublishedAt, published)
	}
	if want := []jobs.Place{{City: "Helsinki", Country: "Finland"}}; !reflect.DeepEqual(first.Places, want) {
		t.Errorf("Places = %+v, want %+v", first.Places, want)
	}
	if want := []jobs.Place{{Country: "Philippines"}}; !reflect.DeepEqual(parsed[2].Places, want) {
		t.Errorf("third Places = %+v, want %+v", parsed[2].Places, want)
	}
}

func TestParseGreenhouseExtractsSkillsAfterDoubleUnescape(t *testing.T) {
	body := `{"jobs":[{"id":3,"title":"Data Engineer","absolute_url":"https://boards.greenhouse.io/acme/jobs/3","location":{"name":"Helsinki"},"content":"&amp;lt;p&amp;gt;Python and machine learning&amp;lt;/p&amp;gt;"}]}`
	parsed, err := parseGreenhouse(strings.NewReader(body))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(parsed) != 1 || !reflect.DeepEqual(parsed[0].Skills, []string{"Machine Learning", "Python"}) {
		t.Fatalf("parsed = %+v", parsed)
	}
}

func TestParseGreenhouseRemoteFromText(t *testing.T) {
	body := `{"jobs":[{"id":1,"title":"Engineer","absolute_url":"https://boards.greenhouse.io/acme/jobs/1","location":{"name":"Remote - Finland"},"content":"&lt;p&gt;Hybrid work&lt;/p&gt;"},{"id":2,"title":"Hybrid Engineer","absolute_url":"https://boards.greenhouse.io/acme/jobs/2","location":{"name":"Helsinki"},"content":"&lt;p&gt;Hybrid work&lt;/p&gt;"}]}`
	parsed, err := parseGreenhouse(strings.NewReader(body))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if parsed[0].Remote != "remote" || parsed[1].Remote != "hybrid" {
		t.Errorf("remote values = %q, %q", parsed[0].Remote, parsed[1].Remote)
	}
	if _, err := parseGreenhouse(strings.NewReader(`{"jobs":`)); err == nil {
		t.Fatal("broken JSON returned no error")
	}
}
