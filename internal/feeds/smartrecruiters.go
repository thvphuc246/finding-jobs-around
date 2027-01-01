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
	"github.com/thvphuc246/finding-jobs-around/internal/useragent"
)

const smartRecruitersLimit = 100

type smartRecruitersPage struct {
	TotalFound int                  `json:"totalFound"`
	Content    []smartRecruitersJob `json:"content"`
}

type smartRecruitersJob struct {
	ID           string                  `json:"id"`
	RefNumber    string                  `json:"refNumber"`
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
	return smartRecruitersJobs(page.Content, ""), nil
}

func smartRecruitersJobs(postings []smartRecruitersJob, feedCompany string) []jobs.Job {
	parsed := make([]jobs.Job, 0, len(postings))
	positions := make(map[string]int, len(postings))
	for _, posting := range postings {
		id := strings.TrimSpace(posting.ID)
		if id == "" {
			continue
		}
		company := strings.TrimSpace(posting.Company.Identifier)
		if company == "" {
			company = strings.TrimSpace(feedCompany)
		}
		jobURL := ""
		if company != "" {
			jobURL = "https://jobs.smartrecruiters.com/" + company + "/" + url.PathEscape(id)
		}
		if !useragent.IsWebURL(jobURL) {
			continue
		}
		guid := strings.TrimSpace(posting.RefNumber)
		if guid == "" {
			guid = id
		}
		remote := jobs.RemoteStatus(posting.Location.Remote, posting.Location.Hybrid)
		places := smartRecruitersPlaces(posting.Location)
		if position, ok := positions[guid]; ok {
			existing := &parsed[position]
			existing.Places = appendPlaces(existing.Places, places...)
			existing.Remote = mergeRemote(existing.Remote, remote)
			continue
		}
		title := strings.TrimSpace(posting.Name)
		job := jobs.Job{
			GUID:            guid,
			Title:           title,
			URL:             jobURL,
			Remote:          remote,
			OpenApplication: jobs.IsOpenApplication(title),
			Places:          places,
		}
		describe(&job, "")
		job.PublishedAt = parseRFC3339(posting.ReleasedDate)
		positions[guid] = len(parsed)
		parsed = append(parsed, job)
	}
	return parsed
}

func mergeRemote(current, next string) string {
	if current == "remote" || next == "remote" {
		return "remote"
	}
	if current == "hybrid" || next == "hybrid" {
		return "hybrid"
	}
	return "none"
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

	postings := make([]smartRecruitersJob, 0)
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
		postings = append(postings, page.Content...)
		offset += smartRecruitersLimit
		if !all || len(page.Content) == 0 || len(page.Content) < smartRecruitersLimit || offset >= page.TotalFound {
			break
		}
	}
	return feedURL, smartRecruitersJobs(postings, company), nil
}
