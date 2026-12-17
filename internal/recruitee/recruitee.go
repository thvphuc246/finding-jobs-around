package recruitee

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/thvphuc246/finding-jobs-around/internal/skills"
	"github.com/thvphuc246/finding-jobs-around/internal/teamtailor"
	"github.com/thvphuc246/finding-jobs-around/internal/useragent"
)

const (
	feedSuffix   = ".recruitee.com"
	maxFeedBytes = 4 << 20
)

type Client struct {
	HTTP  *http.Client
	Delay time.Duration
}

type offers struct {
	Offers []offer `json:"offers"`
}

type offer struct {
	ID           int64           `json:"id"`
	Title        string          `json:"title"`
	CareersURL   string          `json:"careers_url"`
	PublishedAt  string          `json:"published_at"`
	Remote       bool            `json:"remote"`
	Hybrid       bool            `json:"hybrid"`
	Description  string          `json:"description"`
	Requirements string          `json:"requirements"`
	Locations    []offerLocation `json:"locations"`
}

type offerLocation struct {
	City        string `json:"city"`
	CountryCode string `json:"country_code"`
}

func FeedURL(careersURL string) (string, bool) {
	parsed, err := url.Parse(strings.TrimSpace(careersURL))
	if err != nil {
		return "", false
	}
	if !strings.HasSuffix(strings.ToLower(parsed.Hostname()), feedSuffix) {
		return "", false
	}
	return "https://" + parsed.Host + "/api/offers/", true
}

func (c *Client) Fetch(ctx context.Context, feedURL string) ([]teamtailor.Job, error) {
	status, _, body, err := (&useragent.Fetcher{HTTP: c.HTTP, Delay: c.Delay}).Get(ctx, feedURL, maxFeedBytes)
	if err != nil {
		return nil, fmt.Errorf("fetch feed: %w", err)
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("feed returned HTTP %d", status)
	}
	return Parse(bytes.NewReader(body))
}

func Parse(reader io.Reader) ([]teamtailor.Job, error) {
	var document offers
	if err := json.NewDecoder(reader).Decode(&document); err != nil {
		return nil, fmt.Errorf("parse offers: %w", err)
	}

	jobs := make([]teamtailor.Job, 0, len(document.Offers))
	for _, entry := range document.Offers {
		title := strings.TrimSpace(entry.Title)
		job := teamtailor.Job{
			GUID:            strconv.FormatInt(entry.ID, 10),
			Title:           title,
			URL:             strings.TrimSpace(entry.CareersURL),
			Remote:          remoteStatus(entry.Remote, entry.Hybrid),
			OpenApplication: teamtailor.IsOpenApplication(title),
		}
		if !useragent.IsWebURL(job.URL) {
			continue
		}
		if !job.OpenApplication {
			job.Skills = skills.Extract(job.Title, entry.Description+"\n"+entry.Requirements)
		}
		job.PublishedAt = parsePublished(entry.PublishedAt)
		for _, place := range entry.Locations {
			job.Places = append(job.Places, teamtailor.Place{
				City:    strings.TrimSpace(place.City),
				Country: countryName(place.CountryCode),
			})
		}
		jobs = append(jobs, job)
	}
	return jobs, nil
}

func remoteStatus(remote, hybrid bool) string {
	switch {
	case remote:
		return "remote"
	case hybrid:
		return "hybrid"
	default:
		return "none"
	}
}

func countryName(code string) string {
	code = strings.TrimSpace(code)
	if strings.EqualFold(code, "FI") {
		return "Finland"
	}
	return code
}

func parsePublished(raw string) *time.Time {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	published, err := time.Parse("2006-01-02 15:04:05 MST", raw)
	if err != nil {
		return nil
	}
	return &published
}
