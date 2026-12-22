package feeds

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/thvphuc246/finding-jobs-around/internal/jobs"
)

func TestParseWorkableDedupesAndMergesPlaces(t *testing.T) {
	parsed, err := parseWorkable(openFixture(t, "workable.json"))
	if err != nil {
		t.Fatalf("parse fixture: %v", err)
	}
	if len(parsed) != 2 {
		t.Fatalf("got %d jobs, want 2", len(parsed))
	}
	first := parsed[0]
	published := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	if first.GUID != "83798859EB" || first.Title != "AI Solutions Engineer - Finland" || first.URL != "https://apply.workable.com/j/83798859EB" {
		t.Errorf("first = %+v", first)
	}
	if first.Remote != "none" || first.OpenApplication {
		t.Errorf("first remote/open = %q/%v", first.Remote, first.OpenApplication)
	}
	if first.PublishedAt == nil || !first.PublishedAt.Equal(published) {
		t.Errorf("PublishedAt = %v, want %v", first.PublishedAt, published)
	}
	wantPlaces := []jobs.Place{{City: "Tampere", Country: "Finland"}, {City: "Helsinki", Country: "Finland"}}
	if !reflect.DeepEqual(first.Places, wantPlaces) {
		t.Errorf("Places = %+v, want %+v", first.Places, wantPlaces)
	}
	second := parsed[1]
	if second.GUID != "EB2510509E" || second.Remote != "remote" || !reflect.DeepEqual(second.Places, []jobs.Place{{Country: "United States"}}) {
		t.Errorf("second = %+v", second)
	}
}

func TestParseWorkableEmptyBrokenAndDelay(t *testing.T) {
	parsed, err := parseWorkable(strings.NewReader(`{"jobs":[]}`))
	if err != nil || len(parsed) != 0 {
		t.Fatalf("empty = %v, %v", parsed, err)
	}
	if _, err := parseWorkable(strings.NewReader(`{"jobs":`)); err == nil {
		t.Fatal("broken JSON returned no error")
	}
	if got := (&Client{}).workableMinDelay(); got < 5*time.Second {
		t.Fatalf("workable delay = %v, want at least 5s", got)
	}
}
