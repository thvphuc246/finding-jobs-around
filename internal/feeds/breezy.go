package feeds

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/thvphuc246/finding-jobs-around/internal/jobs"
	"github.com/thvphuc246/finding-jobs-around/internal/skills"
	"github.com/thvphuc246/finding-jobs-around/internal/useragent"
)

type breezyLocation struct {
	City     string `json:"city"`
	IsRemote bool   `json:"is_remote"`
	Country  struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"country"`
}

type breezyJob struct {
	ID            string           `json:"id"`
	Name          string           `json:"name"`
	URL           string           `json:"url"`
	PublishedDate string           `json:"published_date"`
	Location      breezyLocation   `json:"location"`
	Locations     []breezyLocation `json:"locations"`
}

func parseBreezy(reader io.Reader) ([]jobs.Job, error) {
	var entries []breezyJob
	if err := json.NewDecoder(reader).Decode(&entries); err != nil {
		return nil, fmt.Errorf("parse breezy jobs: %w", err)
	}
	parsed := make([]jobs.Job, 0, len(entries))
	for _, entry := range entries {
		title := strings.TrimSpace(entry.Name)
		job := jobs.Job{
			GUID:            strings.TrimSpace(entry.ID),
			Title:           title,
			URL:             strings.TrimSpace(entry.URL),
			Remote:          jobs.RemoteStatus(entry.Location.IsRemote, false),
			OpenApplication: jobs.IsOpenApplication(title),
		}
		if !useragent.IsWebURL(job.URL) {
			continue
		}
		if !job.OpenApplication {
			job.Skills = skills.Extract(job.Title, "")
		}
		job.PublishedAt = parseRFC3339(entry.PublishedDate)
		job.Places = breezyPlaces(entry)
		parsed = append(parsed, job)
	}
	return parsed, nil
}

func breezyPlaces(entry breezyJob) []jobs.Place {
	var places []jobs.Place
	add := func(location breezyLocation) {
		country := countryName(location.Country.ID)
		if strings.TrimSpace(country) == "" {
			country = "worldwide"
		}
		places = appendPlace(places, jobs.Place{City: location.City, Country: country})
	}
	add(entry.Location)
	for _, location := range entry.Locations {
		add(location)
	}
	return places
}
