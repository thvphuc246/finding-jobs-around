package feeds

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"strings"

	"github.com/thvphuc246/finding-jobs-around/internal/jobs"
	"github.com/thvphuc246/finding-jobs-around/internal/skills"
	"github.com/thvphuc246/finding-jobs-around/internal/useragent"
)

type talentadoreFeed struct {
	Jobs []talentadoreJob `json:"jobs"`
}

type talentadoreJob struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	Link            string `json:"link"`
	City            string `json:"city"`
	Country         string `json:"country"`
	Location        string `json:"location"`
	StartDate       string `json:"start_date"`
	DescriptionText string `json:"description_text"`
}

type talentadoreRSS struct {
	Channel struct {
		Items []talentadoreItem `xml:"item"`
	} `xml:"channel"`
}

type talentadoreItem struct {
	Title       string `xml:"title"`
	Link        string `xml:"link"`
	GUID        string `xml:"guid"`
	Identifier  string `xml:"identifier"`
	PubDate     string `xml:"pubDate"`
	Description string `xml:"description"`
	Location    string `xml:"location"`
	Country     string `xml:"country"`
	City        string `xml:"city"`
}

func parseTalentadore(reader io.Reader) ([]jobs.Job, error) {
	body, err := io.ReadAll(reader)
	if err != nil {
		return nil, fmt.Errorf("read talentadore feed: %w", err)
	}
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) > 0 && trimmed[0] == '[' {
		return parseTalentadoreJSON(bytes.NewReader(trimmed))
	}
	if len(trimmed) > 0 && trimmed[0] == '<' {
		return parseTalentadoreRSS(bytes.NewReader(trimmed))
	}
	if len(trimmed) > 0 && trimmed[0] == '{' {
		return parseTalentadoreJSON(bytes.NewReader(trimmed))
	}
	return nil, fmt.Errorf("parse talentadore feed: unexpected document")
}

func parseTalentadoreJSON(reader io.Reader) ([]jobs.Job, error) {
	var document talentadoreFeed
	if err := json.NewDecoder(reader).Decode(&document); err != nil {
		return nil, fmt.Errorf("parse talentadore jobs: %w", err)
	}
	parsed := make([]jobs.Job, 0, len(document.Jobs))
	for _, entry := range document.Jobs {
		title := strings.TrimSpace(entry.Name)
		job := jobs.Job{
			GUID:            strings.TrimSpace(entry.ID),
			Title:           title,
			URL:             strings.TrimSpace(entry.Link),
			Remote:          jobs.RemoteStatus(false, false),
			OpenApplication: jobs.IsOpenApplication(title),
		}
		if !useragent.IsWebURL(job.URL) {
			continue
		}
		if !job.OpenApplication {
			job.Skills = skills.Extract(job.Title, entry.DescriptionText)
		}
		job.PublishedAt = parseTimeLayouts(entry.StartDate, "2006-01-02T15:04:05")
		job.Places = talentadorePlaces(entry.City, entry.Country, entry.Location)
		parsed = append(parsed, job)
	}
	return parsed, nil
}

func parseTalentadoreRSS(reader io.Reader) ([]jobs.Job, error) {
	var document talentadoreRSS
	if err := xml.NewDecoder(reader).Decode(&document); err != nil {
		return nil, fmt.Errorf("parse talentadore rss: %w", err)
	}
	parsed := make([]jobs.Job, 0, len(document.Channel.Items))
	for _, entry := range document.Channel.Items {
		title := strings.TrimSpace(entry.Title)
		guid := strings.TrimSpace(entry.Identifier)
		if guid == "" {
			guid = strings.TrimSpace(entry.GUID)
		}
		job := jobs.Job{
			GUID:            guid,
			Title:           title,
			URL:             strings.TrimSpace(entry.Link),
			Remote:          jobs.RemoteStatus(false, false),
			OpenApplication: jobs.IsOpenApplication(title),
		}
		if !useragent.IsWebURL(job.URL) {
			continue
		}
		if !job.OpenApplication {
			job.Skills = skills.Extract(job.Title, entry.Description)
		}
		job.PublishedAt = parseHTTPDate(entry.PubDate)
		job.Places = talentadorePlaces(entry.City, entry.Country, entry.Location)
		parsed = append(parsed, job)
	}
	return parsed, nil
}

func talentadorePlaces(city, country, location string) []jobs.Place {
	city = strings.TrimSpace(city)
	country = strings.TrimSpace(country)
	if city == "" {
		city = cityFromAddress(location)
	}
	if city == "" && country == "" {
		return nil
	}
	return []jobs.Place{{City: city, Country: country}}
}

func cityFromAddress(location string) string {
	location = strings.TrimSpace(location)
	if location == "" {
		return ""
	}
	last := location
	if comma := strings.LastIndex(location, ","); comma >= 0 {
		last = strings.TrimSpace(location[comma+1:])
	}
	fields := strings.Fields(last)
	var city []string
	for _, field := range fields {
		if isPostalToken(field) {
			continue
		}
		city = append(city, field)
	}
	if len(city) == 0 {
		return last
	}
	return strings.Join(city, " ")
}

func isPostalToken(token string) bool {
	if token == "" {
		return true
	}
	for _, r := range token {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
