package feeds

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/thvphuc246/finding-jobs-around/internal/jobs"
	"github.com/thvphuc246/finding-jobs-around/internal/skills"
	"github.com/thvphuc246/finding-jobs-around/internal/useragent"
)

type personioFeed struct {
	Positions []personioPosition `xml:"position"`
}

type personioPosition struct {
	ID                string                    `xml:"id"`
	Name              string                    `xml:"name"`
	Office            string                    `xml:"office"`
	AdditionalOffices personioAdditionalOffices `xml:"additionalOffices"`
	CreatedAt         string                    `xml:"createdAt"`
	ApplyURL          string                    `xml:"applyUrl"`
	JobDescriptions   personioJobDescriptions   `xml:"jobDescriptions"`
}

type personioAdditionalOffices struct {
	Office []string `xml:"office"`
}

type personioJobDescriptions struct {
	Descriptions []personioJobDescription `xml:"jobDescription"`
}

type personioJobDescription struct {
	Name  string `xml:"name"`
	Value string `xml:"value"`
}

type personioSearchPosition struct {
	ID          int64    `json:"id"`
	Name        string   `json:"name"`
	Office      string   `json:"office"`
	Offices     []string `json:"offices"`
	Description string   `json:"description"`
}

func parsePersonio(reader io.Reader) ([]jobs.Job, error) {
	body, err := io.ReadAll(reader)
	if err != nil {
		return nil, fmt.Errorf("read personio feed: %w", err)
	}
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) > 0 && trimmed[0] == '[' {
		return parsePersonioSearch(bytes.NewReader(trimmed))
	}
	return parsePersonioXML(bytes.NewReader(trimmed))
}

func parsePersonioXML(reader io.Reader) ([]jobs.Job, error) {
	var document personioFeed
	if err := xml.NewDecoder(reader).Decode(&document); err != nil {
		return nil, fmt.Errorf("parse personio feed: %w", err)
	}
	parsed := make([]jobs.Job, 0, len(document.Positions))
	for _, entry := range document.Positions {
		title := strings.TrimSpace(entry.Name)
		job := jobs.Job{
			GUID:            strings.TrimSpace(entry.ID),
			Title:           title,
			URL:             strings.TrimSpace(entry.ApplyURL),
			Remote:          jobs.RemoteStatus(false, false),
			OpenApplication: jobs.IsOpenApplication(title),
		}
		if !useragent.IsWebURL(job.URL) {
			job.URL = ""
		}
		if !job.OpenApplication {
			job.Skills = skills.Extract(job.Title, personioDescriptions(entry.JobDescriptions))
		}
		job.PublishedAt = parseRFC3339(entry.CreatedAt)
		texts := append([]string{entry.Office}, entry.AdditionalOffices.Office...)
		job.Places = jobs.PlacesFromText(texts...)
		parsed = append(parsed, job)
	}
	return parsed, nil
}

func parsePersonioSearch(reader io.Reader) ([]jobs.Job, error) {
	var entries []personioSearchPosition
	if err := json.NewDecoder(reader).Decode(&entries); err != nil {
		return nil, fmt.Errorf("parse personio search: %w", err)
	}
	parsed := make([]jobs.Job, 0, len(entries))
	for _, entry := range entries {
		title := strings.TrimSpace(entry.Name)
		job := jobs.Job{
			GUID:            fmt.Sprintf("%d", entry.ID),
			Title:           title,
			Remote:          jobs.RemoteStatus(false, false),
			OpenApplication: jobs.IsOpenApplication(title),
		}
		if !job.OpenApplication {
			job.Skills = skills.Extract(job.Title, entry.Description)
		}
		texts := append([]string{entry.Office}, entry.Offices...)
		job.Places = jobs.PlacesFromText(texts...)
		parsed = append(parsed, job)
	}
	return parsed, nil
}

func personioDescriptions(descriptions personioJobDescriptions) string {
	var builder strings.Builder
	for _, description := range descriptions.Descriptions {
		builder.WriteString(description.Name)
		builder.WriteString("\n")
		builder.WriteString(description.Value)
		builder.WriteString("\n")
	}
	return builder.String()
}

func (c *Client) fetchPersonio(ctx context.Context, feedURL string) (string, []jobs.Job, error) {
	parsedURL, err := url.Parse(feedURL)
	if err != nil {
		return "", nil, fmt.Errorf("parse personio feed URL: %w", err)
	}
	if strings.HasSuffix(parsedURL.Path, "/search.json") {
		body, err := c.get(ctx, Personio, feedURL)
		if err != nil {
			return "", nil, err
		}
		parsed, err := parsePersonio(bytes.NewReader(body))
		if err != nil {
			return "", nil, err
		}
		fillPersonioURLs(parsed, feedURL)
		return feedURL, parsed, nil
	}

	body, err := c.get(ctx, Personio, feedURL)
	if err != nil {
		if status, ok := asStatusError(err); ok && status.status == http.StatusNotFound {
			fallback := parsedURL.Scheme + "://" + parsedURL.Host + "/search.json"
			body, err = c.get(ctx, Personio, fallback)
			if err != nil {
				return "", nil, err
			}
			parsed, err := parsePersonio(bytes.NewReader(body))
			if err != nil {
				return "", nil, err
			}
			fillPersonioURLs(parsed, fallback)
			return fallback, parsed, nil
		}
		return "", nil, err
	}
	parsed, err := parsePersonio(bytes.NewReader(body))
	if err != nil {
		return "", nil, err
	}
	fillPersonioURLs(parsed, feedURL)
	return feedURL, parsed, nil
}

func fillPersonioURLs(parsed []jobs.Job, feedURL string) {
	parsedURL, err := url.Parse(feedURL)
	if err != nil {
		return
	}
	base := parsedURL.Scheme + "://" + parsedURL.Host
	for i := range parsed {
		if parsed[i].URL == "" {
			parsed[i].URL = base + "/job/" + url.PathEscape(parsed[i].GUID)
		}
	}
}
