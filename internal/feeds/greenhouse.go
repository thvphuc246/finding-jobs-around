package feeds

import (
	"encoding/json"
	"fmt"
	"html"
	"io"
	"regexp"
	"strconv"
	"strings"

	"github.com/thvphuc246/finding-jobs-around/internal/jobs"
	"github.com/thvphuc246/finding-jobs-around/internal/skills"
	"github.com/thvphuc246/finding-jobs-around/internal/useragent"
)

var (
	remoteWord = regexp.MustCompile(`(?i)\bremote\b`)
	hybridWord = regexp.MustCompile(`(?i)\bhybrid\b`)
)

type greenhouseBoard struct {
	Jobs []greenhouseJob `json:"jobs"`
}

type greenhouseJob struct {
	ID             int64           `json:"id"`
	Title          string          `json:"title"`
	AbsoluteURL    string          `json:"absolute_url"`
	Location       greenhousePlace `json:"location"`
	FirstPublished string          `json:"first_published"`
	Content        string          `json:"content"`
}

type greenhousePlace struct {
	Name string `json:"name"`
}

func parseGreenhouse(reader io.Reader) ([]jobs.Job, error) {
	var board greenhouseBoard
	if err := json.NewDecoder(reader).Decode(&board); err != nil {
		return nil, fmt.Errorf("parse greenhouse jobs: %w", err)
	}
	parsed := make([]jobs.Job, 0, len(board.Jobs))
	for _, entry := range board.Jobs {
		title := strings.TrimSpace(entry.Title)
		content := html.UnescapeString(entry.Content)
		job := jobs.Job{
			GUID:            strconv.FormatInt(entry.ID, 10),
			Title:           title,
			URL:             strings.TrimSpace(entry.AbsoluteURL),
			Remote:          greenhouseRemote(title, entry.Location.Name, content),
			OpenApplication: jobs.IsOpenApplication(title),
		}
		if !useragent.IsWebURL(job.URL) {
			continue
		}
		if !job.OpenApplication {
			job.Skills = skills.Extract(job.Title, content)
		}
		job.PublishedAt = parseRFC3339(entry.FirstPublished)
		job.Places = jobs.PlacesFromText(entry.Location.Name)
		parsed = append(parsed, job)
	}
	return parsed, nil
}

func greenhouseRemote(title, location, content string) string {
	text := title + "\n" + location + "\n" + html.UnescapeString(content)
	if remoteWord.MatchString(text) {
		return jobs.RemoteStatus(true, false)
	}
	if hybridWord.MatchString(text) {
		return jobs.RemoteStatus(false, true)
	}
	return jobs.RemoteStatus(false, false)
}
