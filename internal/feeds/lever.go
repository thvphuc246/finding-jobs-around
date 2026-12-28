package feeds

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/thvphuc246/finding-jobs-around/internal/jobs"
	"github.com/thvphuc246/finding-jobs-around/internal/useragent"
)

type leverPosting struct {
	ID               string          `json:"id"`
	Text             string          `json:"text"`
	HostedURL        string          `json:"hostedUrl"`
	Country          string          `json:"country"`
	WorkplaceType    string          `json:"workplaceType"`
	CreatedAt        int64           `json:"createdAt"`
	DescriptionPlain string          `json:"descriptionPlain"`
	AdditionalPlain  string          `json:"additionalPlain"`
	Lists            []leverList     `json:"lists"`
	Categories       leverCategories `json:"categories"`
}

type leverList struct {
	Text    string `json:"text"`
	Content string `json:"content"`
}

type leverCategories struct {
	AllLocations []string `json:"allLocations"`
}

func parseLever(reader io.Reader) ([]jobs.Job, error) {
	var postings []leverPosting
	if err := json.NewDecoder(reader).Decode(&postings); err != nil {
		return nil, fmt.Errorf("parse lever postings: %w", err)
	}
	parsed := make([]jobs.Job, 0, len(postings))
	for _, entry := range postings {
		title := strings.TrimSpace(entry.Text)
		job := jobs.Job{
			GUID:            strings.TrimSpace(entry.ID),
			Title:           title,
			URL:             strings.TrimSpace(entry.HostedURL),
			Remote:          leverRemote(entry.WorkplaceType),
			OpenApplication: jobs.IsOpenApplication(title),
		}
		if !useragent.IsWebURL(job.URL) {
			continue
		}
		describe(&job, leverDescription(entry))
		if entry.CreatedAt > 0 {
			published := time.UnixMilli(entry.CreatedAt).UTC()
			job.PublishedAt = &published
		}
		job.Places = leverPlaces(entry)
		parsed = append(parsed, job)
	}
	return parsed, nil
}

func leverDescription(entry leverPosting) string {
	parts := []string{entry.DescriptionPlain}
	for _, list := range entry.Lists {
		parts = append(parts, list.Text, list.Content)
	}
	parts = append(parts, entry.AdditionalPlain)
	return strings.Join(parts, "\n")
}

func leverRemote(workplaceType string) string {
	switch strings.ToLower(strings.TrimSpace(workplaceType)) {
	case "remote":
		return jobs.RemoteStatus(true, false)
	case "hybrid":
		return jobs.RemoteStatus(false, true)
	default:
		return jobs.RemoteStatus(false, false)
	}
}

func leverPlaces(entry leverPosting) []jobs.Place {
	country := countryName(entry.Country)
	var places []jobs.Place
	for _, location := range entry.Categories.AllLocations {
		found := jobs.PlacesFromText(location)
		if len(found) == 0 {
			if country != "" {
				places = appendPlace(places, jobs.Place{Country: country})
			}
			continue
		}
		for _, place := range found {
			switch {
			case place.Country == "Finland" || place.Country == "Suomi":
				places = appendPlace(places, place)
			case country == "Finland":
				places = appendPlace(places, jobs.Place{Country: "Finland"})
			case country != "":
				places = appendPlace(places, jobs.Place{Country: country})
			default:
				places = appendPlace(places, place)
			}
		}
	}
	if len(places) == 0 && country != "" {
		places = appendPlace(places, jobs.Place{Country: country})
	}
	return places
}
