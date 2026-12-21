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

type ashbyBoard struct {
	Jobs []ashbyJob `json:"jobs"`
}

type ashbyJob struct {
	ID                 string            `json:"id"`
	Title              string            `json:"title"`
	Location           string            `json:"location"`
	SecondaryLocations []json.RawMessage `json:"secondaryLocations"`
	PublishedAt        string            `json:"publishedAt"`
	IsListed           *bool             `json:"isListed"`
	IsRemote           *bool             `json:"isRemote"`
	WorkplaceType      *string           `json:"workplaceType"`
	Address            *ashbyAddress     `json:"address"`
	JobURL             string            `json:"jobUrl"`
	DescriptionPlain   string            `json:"descriptionPlain"`
}

type ashbyAddress struct {
	PostalAddress ashbyPostalAddress `json:"postalAddress"`
}

type ashbyPostalAddress struct {
	AddressLocality string `json:"addressLocality"`
	AddressCountry  string `json:"addressCountry"`
}

func parseAshby(reader io.Reader) ([]jobs.Job, error) {
	var board ashbyBoard
	if err := json.NewDecoder(reader).Decode(&board); err != nil {
		return nil, fmt.Errorf("parse ashby jobs: %w", err)
	}
	parsed := make([]jobs.Job, 0, len(board.Jobs))
	for _, entry := range board.Jobs {
		if entry.IsListed != nil && !*entry.IsListed {
			continue
		}
		title := strings.TrimSpace(entry.Title)
		job := jobs.Job{
			GUID:            strings.TrimSpace(entry.ID),
			Title:           title,
			URL:             strings.TrimSpace(entry.JobURL),
			Remote:          ashbyRemote(entry),
			OpenApplication: jobs.IsOpenApplication(title),
		}
		if !useragent.IsWebURL(job.URL) {
			continue
		}
		if !job.OpenApplication {
			job.Skills = skills.Extract(job.Title, entry.DescriptionPlain)
		}
		job.PublishedAt = parseRFC3339(entry.PublishedAt)
		job.Places = ashbyPlaces(entry)
		parsed = append(parsed, job)
	}
	return parsed, nil
}

func ashbyRemote(entry ashbyJob) string {
	if entry.IsRemote != nil && *entry.IsRemote {
		return jobs.RemoteStatus(true, false)
	}
	if entry.WorkplaceType != nil {
		switch strings.ToLower(strings.TrimSpace(*entry.WorkplaceType)) {
		case "remote":
			return jobs.RemoteStatus(true, false)
		case "hybrid":
			return jobs.RemoteStatus(false, true)
		}
	}
	return jobs.RemoteStatus(false, false)
}

func ashbyPlaces(entry ashbyJob) []jobs.Place {
	var places []jobs.Place
	if entry.Address != nil {
		places = appendPlace(places, jobs.Place{
			City:    entry.Address.PostalAddress.AddressLocality,
			Country: entry.Address.PostalAddress.AddressCountry,
		})
	}
	if len(places) == 0 {
		places = appendPlaces(places, jobs.PlacesFromText(entry.Location)...)
	}
	for _, raw := range entry.SecondaryLocations {
		var secondary struct {
			Location string        `json:"location"`
			Address  *ashbyAddress `json:"address"`
		}
		if err := json.Unmarshal(raw, &secondary); err == nil {
			if secondary.Address != nil {
				places = appendPlace(places, jobs.Place{
					City:    secondary.Address.PostalAddress.AddressLocality,
					Country: secondary.Address.PostalAddress.AddressCountry,
				})
			}
			if secondary.Location != "" {
				places = appendPlaces(places, jobs.PlacesFromText(secondary.Location)...)
			}
			continue
		}
		var text string
		if err := json.Unmarshal(raw, &text); err == nil && text != "" {
			places = appendPlaces(places, jobs.PlacesFromText(text)...)
		}
	}
	return places
}
