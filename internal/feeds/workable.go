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

type workableBoard struct {
	Jobs []workableJob `json:"jobs"`
}

type workableJob struct {
	Title         string             `json:"title"`
	Shortcode     string             `json:"shortcode"`
	URL           string             `json:"url"`
	Shortlink     string             `json:"shortlink"`
	PublishedOn   string             `json:"published_on"`
	Telecommuting bool               `json:"telecommuting"`
	Country       string             `json:"country"`
	City          string             `json:"city"`
	Locations     []workableLocation `json:"locations"`
}

type workableLocation struct {
	Country     string `json:"country"`
	CountryCode string `json:"countryCode"`
	City        string `json:"city"`
}

func parseWorkable(reader io.Reader) ([]jobs.Job, error) {
	var board workableBoard
	if err := json.NewDecoder(reader).Decode(&board); err != nil {
		return nil, fmt.Errorf("parse workable jobs: %w", err)
	}
	parsed := make([]jobs.Job, 0, len(board.Jobs))
	indexByShortcode := make(map[string]int)
	for _, entry := range board.Jobs {
		shortcode := strings.TrimSpace(entry.Shortcode)
		title := strings.TrimSpace(entry.Title)
		link := strings.TrimSpace(entry.Shortlink)
		if link == "" {
			link = strings.TrimSpace(entry.URL)
		}
		places := workablePlaces(entry)
		if existing, ok := indexByShortcode[shortcode]; ok && shortcode != "" {
			parsed[existing].Places = appendPlaces(parsed[existing].Places, places...)
			continue
		}
		job := jobs.Job{
			GUID:            shortcode,
			Title:           title,
			URL:             link,
			Remote:          jobs.RemoteStatus(entry.Telecommuting, false),
			OpenApplication: jobs.IsOpenApplication(title),
			Places:          places,
		}
		if !useragent.IsWebURL(job.URL) {
			continue
		}
		job.PublishedAt = parseTimeLayouts(entry.PublishedOn, "2006-01-02")
		if !job.OpenApplication {
			job.Skills = skills.Extract(job.Title, "")
		}
		if shortcode != "" {
			indexByShortcode[shortcode] = len(parsed)
		}
		parsed = append(parsed, job)
	}
	return parsed, nil
}

func workablePlaces(entry workableJob) []jobs.Place {
	var places []jobs.Place
	places = appendPlace(places, jobs.Place{City: entry.City, Country: entry.Country})
	for _, location := range entry.Locations {
		country := location.Country
		if strings.TrimSpace(country) == "" {
			country = countryName(location.CountryCode)
		}
		places = appendPlace(places, jobs.Place{City: location.City, Country: country})
	}
	return places
}
