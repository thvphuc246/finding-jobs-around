package feeds

import (
	"strings"
	"time"

	"github.com/thvphuc246/finding-jobs-around/internal/jobs"
	"github.com/thvphuc246/finding-jobs-around/internal/skills"
)

func describe(job *jobs.Job, content string) {
	job.Description = skills.PlainText(content)
	if !job.OpenApplication {
		job.Skills = skills.Extract(job.Title, content)
	}
}

func parseTimeLayouts(raw string, layouts ...string) *time.Time {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	for _, layout := range layouts {
		if parsed, err := time.Parse(layout, raw); err == nil {
			utc := parsed.UTC()
			return &utc
		}
	}
	return nil
}

func parseRFC3339(raw string) *time.Time {
	return parseTimeLayouts(raw, time.RFC3339Nano, time.RFC3339)
}

func parseHTTPDate(raw string) *time.Time {
	return parseTimeLayouts(raw, time.RFC1123Z, time.RFC1123)
}

func countryName(code string) string {
	code = strings.TrimSpace(code)
	if strings.EqualFold(code, "FI") {
		return "Finland"
	}
	return code
}

func appendPlace(places []jobs.Place, place jobs.Place) []jobs.Place {
	place.City = strings.TrimSpace(place.City)
	place.Country = strings.TrimSpace(place.Country)
	if place.City == "" && place.Country == "" {
		return places
	}
	for _, existing := range places {
		if strings.EqualFold(existing.City, place.City) && strings.EqualFold(existing.Country, place.Country) {
			return places
		}
	}
	return append(places, place)
}

func appendPlaces(places []jobs.Place, more ...jobs.Place) []jobs.Place {
	for _, place := range more {
		places = appendPlace(places, place)
	}
	return places
}
