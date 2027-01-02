package feeds

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/thvphuc246/finding-jobs-around/internal/jobs"
)

const (
	theHub Kind = "thehub"

	theHubJobsURL = "https://thehub.io/api/v2/jobs?countryCode=FI&limit=1000"
	theHubJobURL  = "https://thehub.io/api/jobs/"
	theHubPageURL = "https://thehub.io/jobs/"
)

type hubJobsList struct {
	Total int             `json:"total"`
	Docs  []hubJobSummary `json:"docs"`
}

type hubJobSummary struct {
	ID      string `json:"id"`
	Company struct {
		Key string `json:"key"`
	} `json:"company"`
}

type hubJobResponse struct {
	Doc hubJob `json:"doc"`
}

type hubJob struct {
	ID             string      `json:"id"`
	Title          string      `json:"title"`
	Description    string      `json:"description"`
	IsRemote       bool        `json:"isRemote"`
	Scraped        bool        `json:"scraped"`
	PublishedAt    string      `json:"publishedAt"`
	Location       hubLocation `json:"location"`
	ExtraLocations []struct {
		Location hubLocation `json:"location"`
	} `json:"extraLocations"`
}

type hubLocation struct {
	Locality string `json:"locality"`
	Country  string `json:"country"`
}

func (c *Client) HubAds(ctx context.Context) (map[string][]string, error) {
	body, err := c.get(ctx, theHub, theHubJobsURL)
	if err != nil {
		return nil, err
	}

	var list hubJobsList
	if err := json.Unmarshal(body, &list); err != nil {
		return nil, fmt.Errorf("parse thehub ads: %w", err)
	}
	if list.Total < 1 {
		return nil, fmt.Errorf("thehub ads list is empty")
	}

	ads := make(map[string][]string)
	valid := 0
	for _, doc := range list.Docs {
		id := strings.TrimSpace(doc.ID)
		key := strings.TrimSpace(doc.Company.Key)
		if id == "" || key == "" {
			continue
		}
		valid++
		ads[key] = append(ads[key], id)
	}
	if valid < list.Total {
		return nil, fmt.Errorf("thehub ads list has %d of %d ads", valid, list.Total)
	}
	return ads, nil
}

func (c *Client) HubJobs(ctx context.Context, ids []string) ([]jobs.Job, error) {
	parsed := make([]jobs.Job, 0, len(ids))
	notFound := 0
	for _, id := range ids {
		body, err := c.get(ctx, theHub, theHubJobURL+url.PathEscape(id))
		if err != nil {
			if status, ok := asStatusError(err); ok && status.status == http.StatusNotFound {
				notFound++
				continue
			}
			return nil, err
		}

		var response hubJobResponse
		if err := json.Unmarshal(body, &response); err != nil {
			return nil, fmt.Errorf("parse thehub ad %s: %w", id, err)
		}
		ad := response.Doc
		if ad.ID != id {
			return nil, fmt.Errorf("thehub ad %s returned id %q", id, ad.ID)
		}
		title := strings.TrimSpace(ad.Title)
		if title == "" {
			return nil, fmt.Errorf("thehub ad %s has no title", id)
		}

		job := jobs.Job{
			GUID:            id,
			Title:           title,
			URL:             theHubPageURL + id,
			Remote:          jobs.RemoteStatus(ad.IsRemote, false),
			OpenApplication: jobs.IsOpenApplication(title),
		}
		describe(&job, ad.Description)
		job.PublishedAt = parseRFC3339(ad.PublishedAt)
		job.Places = appendPlace(job.Places, jobs.Place{City: ad.Location.Locality, Country: ad.Location.Country})
		for _, extra := range ad.ExtraLocations {
			job.Places = appendPlace(job.Places, jobs.Place{City: extra.Location.Locality, Country: extra.Location.Country})
		}
		if ad.Scraped && len(job.Places) == 0 {
			continue
		}
		parsed = append(parsed, job)
	}
	if len(ids) > 0 && notFound == len(ids) {
		return nil, fmt.Errorf("all %d thehub ads returned 404", len(ids))
	}
	return limitJobs(parsed), nil
}
