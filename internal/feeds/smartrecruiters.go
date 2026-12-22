package feeds

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"strconv"
	"strings"

	"github.com/thvphuc246/finding-jobs-around/internal/jobs"
	"github.com/thvphuc246/finding-jobs-around/internal/skills"
	"github.com/thvphuc246/finding-jobs-around/internal/useragent"
)

const smartRecruitersLimit = 100

type smartRecruitersPage struct {
	TotalFound int                  `json:"totalFound"`
	Content    []smartRecruitersJob `json:"content"`
}

type smartRecruitersJob struct {
	ID           string                  `json:"id"`
	Name         string                  `json:"name"`
	ReleasedDate string                  `json:"releasedDate"`
	Location     smartRecruitersLocation `json:"location"`
	Company      struct {
		Identifier string `json:"identifier"`
	} `json:"company"`
}

type smartRecruitersLocation struct {
	City         string `json:"city"`
	Country      string `json:"country"`
	Remote       bool   `json:"remote"`
	Hybrid       bool   `json:"hybrid"`
	FullLocation string `json:"fullLocation"`
}

func parseSmartRecruiters(reader io.Reader) ([]jobs.Job, error) {
	var page smartRecruitersPage
	if err := json.NewDecoder(reader).Decode(&page); err != nil {
		return nil, fmt.Errorf("parse smartrecruiters postings: %w", err)
	}
	return smartRecruitersJobs(page.Content), nil
}

func smartRecruitersJobs(entries []smartRecruitersJob) []jobs.Job {
	parsed := make([]jobs.Job, 0, len(entries))
	for _, entry := range entries {
		title := strings.TrimSpace(entry.Name)
		job := jobs.Job{
			GUID:            strings.TrimSpace(entry.ID),
			Title:           title,
			Remote:          jobs.RemoteStatus(entry.Location.Remote, entry.Location.Hybrid),
			OpenApplication: jobs.IsOpenApplication(title),
		}
		company := strings.TrimSpace(entry.Company.Identifier)
		if company != "" && job.GUID != "" {
			job.URL = "https://jobs.smartrecruiters.com/" + company + "/" + url.PathEscape(job.GUID)
		}
		if !job.OpenApplication {
			job.Skills = skills.Extract(job.Title, "")
		}
		job.PublishedAt = parseRFC3339(entry.ReleasedDate)
		job.Places = smartRecruitersPlaces(entry.Location)
		parsed = append(parsed, job)
	}
	return parsed
}

func smartRecruitersPlaces(location smartRecruitersLocation) []jobs.Place {
	country := countryName(location.Country)
	city := strings.TrimSpace(location.City)
	if city == "" && location.FullLocation != "" {
		return jobs.PlacesFromText(location.FullLocation)
	}
	if city == "" && country == "" {
		return nil
	}
	return []jobs.Place{{City: city, Country: country}}
}

func (c *Client) fetchSmartRecruiters(ctx context.Context, feedURL string, all bool) (string, []jobs.Job, error) {
	parsedURL, err := url.Parse(feedURL)
	if err != nil {
		return "", nil, fmt.Errorf("parse smartrecruiters feed URL: %w", err)
	}
	company := smartRecruitersCompany(parsedURL, pathSegments(parsedURL))
	offset := 0
	if raw := parsedURL.Query().Get("offset"); raw != "" {
		if parsedOffset, err := strconv.Atoi(raw); err == nil && parsedOffset > 0 {
			offset = parsedOffset
		}
	}

	collected := make([]jobs.Job, 0)
	for {
		pageURL := feedURL
		if offset > 0 {
			next := *parsedURL
			query := next.Query()
			query.Set("offset", strconv.Itoa(offset))
			next.RawQuery = query.Encode()
			pageURL = next.String()
		}
		body, err := c.get(ctx, SmartRecruiters, pageURL)
		if err != nil {
			return "", nil, err
		}
		var page smartRecruitersPage
		if err := json.NewDecoder(bytes.NewReader(body)).Decode(&page); err != nil {
			return "", nil, fmt.Errorf("parse smartrecruiters postings: %w", err)
		}
		pageJobs := smartRecruitersJobs(page.Content)
		for i := range pageJobs {
			if pageJobs[i].URL == "" && company != "" && pageJobs[i].GUID != "" {
				pageJobs[i].URL = "https://jobs.smartrecruiters.com/" + company + "/" + url.PathEscape(pageJobs[i].GUID)
			}
			if !useragent.IsWebURL(pageJobs[i].URL) {
				continue
			}
			collected = append(collected, pageJobs[i])
		}
		offset += smartRecruitersLimit
		if !all || len(page.Content) == 0 || len(page.Content) < smartRecruitersLimit || offset >= page.TotalFound {
			break
		}
	}
	return feedURL, collected, nil
}
