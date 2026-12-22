package feeds

import (
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/thvphuc246/finding-jobs-around/internal/jobs"
	"github.com/thvphuc246/finding-jobs-around/internal/skills"
	"github.com/thvphuc246/finding-jobs-around/internal/useragent"
)

type recruiteeOffers struct {
	Offers []recruiteeOffer `json:"offers"`
}

type recruiteeOffer struct {
	ID           int64                    `json:"id"`
	Title        string                   `json:"title"`
	CareersURL   string                   `json:"careers_url"`
	PublishedAt  string                   `json:"published_at"`
	Remote       bool                     `json:"remote"`
	Hybrid       bool                     `json:"hybrid"`
	Description  string                   `json:"description"`
	Requirements string                   `json:"requirements"`
	Locations    []recruiteeOfferLocation `json:"locations"`
}

type recruiteeOfferLocation struct {
	City        string `json:"city"`
	CountryCode string `json:"country_code"`
}

func parseRecruitee(reader io.Reader) ([]jobs.Job, error) {
	var document recruiteeOffers
	if err := json.NewDecoder(reader).Decode(&document); err != nil {
		return nil, fmt.Errorf("parse offers: %w", err)
	}

	parsed := make([]jobs.Job, 0, len(document.Offers))
	for _, entry := range document.Offers {
		title := strings.TrimSpace(entry.Title)
		job := jobs.Job{
			GUID:            strconv.FormatInt(entry.ID, 10),
			Title:           title,
			URL:             strings.TrimSpace(entry.CareersURL),
			Remote:          jobs.RemoteStatus(entry.Remote, entry.Hybrid),
			OpenApplication: jobs.IsOpenApplication(title),
		}
		if !useragent.IsWebURL(job.URL) {
			continue
		}
		if !job.OpenApplication {
			job.Skills = skills.Extract(job.Title, entry.Description+"\n"+entry.Requirements)
		}
		job.PublishedAt = parseTimeLayouts(entry.PublishedAt, "2006-01-02 15:04:05 MST")
		for _, place := range entry.Locations {
			job.Places = append(job.Places, jobs.Place{
				City:    strings.TrimSpace(place.City),
				Country: countryName(place.CountryCode),
			})
		}
		parsed = append(parsed, job)
	}
	return parsed, nil
}
