package feeds

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/thvphuc246/finding-jobs-around/internal/jobs"
	"github.com/thvphuc246/finding-jobs-around/internal/skills"
	"github.com/thvphuc246/finding-jobs-around/internal/useragent"
)

const teamtailorNamespace = "https://teamtailor.com/locations"

type teamtailorFeed struct {
	XMLName xml.Name          `xml:"rss"`
	Attrs   []xml.Attr        `xml:",any,attr"`
	Channel teamtailorChannel `xml:"channel"`
}

type teamtailorChannel struct {
	Items []teamtailorItem `xml:"item"`
}

type teamtailorItem struct {
	Title        string              `xml:"title"`
	Link         string              `xml:"link"`
	GUID         string              `xml:"guid"`
	PubDate      string              `xml:"pubDate"`
	RemoteStatus string              `xml:"remoteStatus"`
	Description  string              `xml:"description"`
	Locations    teamtailorLocations `xml:"locations"`
}

type teamtailorLocations struct {
	Location []teamtailorLocation `xml:"location"`
}

type teamtailorLocation struct {
	Name    string `xml:"name"`
	City    string `xml:"city"`
	Country string `xml:"country"`
}

func parseTeamtailor(reader io.Reader) ([]jobs.Job, error) {
	var document teamtailorFeed
	if err := xml.NewDecoder(reader).Decode(&document); err != nil {
		return nil, fmt.Errorf("parse feed: %w", err)
	}
	if !hasTeamtailorNamespace(document.Attrs) {
		return nil, errors.New("parse feed: missing the Teamtailor locations namespace")
	}

	parsed := make([]jobs.Job, 0, len(document.Channel.Items))
	for _, entry := range document.Channel.Items {
		title := strings.TrimSpace(entry.Title)
		job := jobs.Job{
			GUID:            strings.TrimSpace(entry.GUID),
			Title:           title,
			URL:             strings.TrimSpace(entry.Link),
			Remote:          strings.TrimSpace(entry.RemoteStatus),
			OpenApplication: jobs.IsOpenApplication(title),
		}
		if !useragent.IsWebURL(job.URL) {
			continue
		}
		if !job.OpenApplication {
			job.Skills = skills.Extract(job.Title, entry.Description)
		}
		job.PublishedAt = parseHTTPDate(entry.PubDate)
		for _, place := range entry.Locations.Location {
			city := strings.TrimSpace(place.City)
			if city == "" {
				city = strings.TrimSpace(place.Name)
			}
			job.Places = append(job.Places, jobs.Place{
				City:    city,
				Country: strings.TrimSpace(place.Country),
			})
		}
		parsed = append(parsed, job)
	}
	return parsed, nil
}

func hasTeamtailorNamespace(attrs []xml.Attr) bool {
	for _, attr := range attrs {
		if attr.Name.Space == "xmlns" && attr.Name.Local == "tt" && attr.Value == teamtailorNamespace {
			return true
		}
	}
	return false
}
