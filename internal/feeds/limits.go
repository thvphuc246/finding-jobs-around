package feeds

import (
	"strings"
	"unicode/utf8"

	"github.com/thvphuc246/finding-jobs-around/internal/jobs"
)

const (
	MaxJobs             = 1000
	maxGUIDBytes        = 200
	maxURLBytes         = 2000
	maxTitleRunes       = 300
	maxRemoteRunes      = 50
	maxDescriptionRunes = 20000
	maxPlaceRunes       = 100
	maxPlacesPerJob     = 50
)

func limitJobs(entries []jobs.Job) []jobs.Job {
	limited := make([]jobs.Job, 0, min(len(entries), MaxJobs))
	for _, job := range entries {
		if !validJobIdentity(job) {
			continue
		}
		job.Title = cutText(job.Title, maxTitleRunes)
		job.Remote = cutText(job.Remote, maxRemoteRunes)
		job.Description = cutText(job.Description, maxDescriptionRunes)
		job.Places = limitPlaces(job.Places)
		limited = append(limited, job)
		if len(limited) == MaxJobs {
			break
		}
	}
	return limited
}

func validJobIdentity(job jobs.Job) bool {
	if len(job.GUID) > maxGUIDBytes || len(job.URL) > maxURLBytes {
		return false
	}
	if !utf8.ValidString(job.GUID) || !utf8.ValidString(job.URL) {
		return false
	}
	return !strings.ContainsRune(job.GUID, 0) && !strings.ContainsRune(job.URL, 0)
}

func limitPlaces(places []jobs.Place) []jobs.Place {
	if len(places) > maxPlacesPerJob {
		places = places[:maxPlacesPerJob]
	}
	limited := make([]jobs.Place, len(places))
	for i, place := range places {
		limited[i] = jobs.Place{
			City:    cutText(place.City, maxPlaceRunes),
			Country: cutText(place.Country, maxPlaceRunes),
		}
	}
	return limited
}

func cutText(value string, limit int) string {
	value = strings.ReplaceAll(value, "\x00", "")
	value = strings.ToValidUTF8(value, "")
	if utf8.RuneCountInString(value) <= limit {
		return value
	}
	return string([]rune(value)[:limit])
}
