package feeds

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/thvphuc246/finding-jobs-around/internal/jobs"
)

func TestParseRecruitee(t *testing.T) {
	parsed, err := parseRecruitee(openFixture(t, "offers.json"))
	if err != nil {
		t.Fatalf("parse fixture: %v", err)
	}
	first := time.Date(2026, 6, 10, 10, 10, 10, 0, time.UTC)
	second := time.Date(2026, 2, 2, 15, 34, 23, 0, time.UTC)
	third := time.Date(2025, 10, 9, 6, 53, 35, 0, time.UTC)
	fourth := time.Date(2026, 10, 20, 11, 55, 43, 0, time.UTC)
	want := []jobs.Job{
		{
			GUID:        "2631808",
			Title:       "AI Solution Architect",
			URL:         "https://careers.norrin.com/o/ai-solution-architect-1",
			PublishedAt: &first,
			Remote:      "hybrid",
			Places:      []jobs.Place{{City: "Espoo", Country: "Finland"}, {City: "Helsinki", Country: "Finland"}, {City: "Tampere", Country: "Finland"}},
			Skills:      []string{},
		},
		{
			GUID:        "2440987",
			Title:       "Software Engineer (Azure)",
			URL:         "https://careers.norrin.com/o/software-engineer-azure",
			PublishedAt: &second,
			Remote:      "hybrid",
			Places:      []jobs.Place{{City: "Ho Chi Minh", Country: "VN"}},
			Skills:      []string{".NET", "Azure", "C#"},
		},
		{
			GUID:            "2302073",
			Title:           "Open Application",
			URL:             "https://careers.norrin.com/o/avoin-hakemus-3",
			PublishedAt:     &third,
			Remote:          "hybrid",
			OpenApplication: true,
			Places:          []jobs.Place{{City: "Helsinki", Country: "Finland"}, {City: "Espoo", Country: "Finland"}, {City: "Tampere", Country: "Finland"}},
		},
		{
			GUID:        "2790634",
			Title:       "Product Consultant (m/w/d) Healthcare Analytics",
			URL:         "https://logex.recruitee.com/o/product-consultant-mwd-healthcare-analytics",
			PublishedAt: &fourth,
			Remote:      "remote",
			Places:      []jobs.Place{{City: "Hamburg", Country: "DE"}, {City: "Cologne", Country: "DE"}},
			Skills:      []string{},
		},
	}
	if !reflect.DeepEqual(parsed, want) {
		t.Fatalf("parsed = %+v,\nwant %+v", parsed, want)
	}
}

func TestParseRecruiteeEmptyAndBroken(t *testing.T) {
	parsed, err := parseRecruitee(strings.NewReader(`{"offers":[]}`))
	if err != nil || len(parsed) != 0 {
		t.Fatalf("empty = %v, %v", parsed, err)
	}
	if _, err := parseRecruitee(strings.NewReader(`{"offers":`)); err == nil {
		t.Fatal("broken JSON returned no error")
	}
}
