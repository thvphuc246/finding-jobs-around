package jobs

import (
	"regexp"
	"strings"
	"time"
	"unicode"
)

var openApplicationPattern = regexp.MustCompile(`(?i)(?:^|[^\p{L}])(?:open applications?|spontaneous application|avoi(?:n|met) (?:työ)?hakemu(?:s|kset)|vapaa(?:muotoinen)? hakemus|yleinen hakemus|öppen ansökan|öppna ansökningar|spontanansökan)(?:$|[^\p{L}])`)

const headOfficeKind = "head_office"

var finnishCities = []string{
	"Helsinki",
	"Espoo",
	"Vantaa",
	"Tampere",
	"Turku",
	"Oulu",
	"Jyväskylä",
	"Kuopio",
	"Lahti",
	"Pori",
	"Joensuu",
	"Vaasa",
	"Lappeenranta",
	"Hämeenlinna",
	"Seinäjoki",
	"Rovaniemi",
	"Kotka",
	"Kokkola",
	"Mikkeli",
	"Porvoo",
	"Salo",
	"Kajaani",
	"Kouvola",
	"Rauma",
	"Hyvinkää",
	"Järvenpää",
	"Kerava",
	"Lohja",
	"Tuusula",
	"Nurmijärvi",
}

var finnishCityNames = buildCityNames()

type Job struct {
	GUID            string
	Title           string
	URL             string
	PublishedAt     *time.Time
	Remote          string
	OpenApplication bool
	Places          []Place
	Skills          []string
	Description     string
}

type Place struct {
	City    string
	Country string
}

type Location struct {
	ID   int64
	Kind string
	City string
}

func buildCityNames() map[string]string {
	names := make(map[string]string, len(finnishCities))
	for _, city := range finnishCities {
		names[strings.ToLower(city)] = city
	}
	return names
}

func IsOpenApplication(title string) bool {
	return openApplicationPattern.MatchString(title)
}

func RemoteStatus(remote, hybrid bool) string {
	switch {
	case remote:
		return "remote"
	case hybrid:
		return "hybrid"
	default:
		return "none"
	}
}

func Assign(job Job, locations []Location) []int64 {
	var matched []int64
	for _, location := range locations {
		if matchesPlace(location.City, job.Places) {
			matched = append(matched, location.ID)
		}
	}
	if len(matched) > 0 {
		return matched
	}
	if allAbroad(job.Places) {
		return nil
	}
	for _, location := range locations {
		if location.Kind == headOfficeKind {
			return []int64{location.ID}
		}
	}
	return nil
}

func matchesPlace(city string, places []Place) bool {
	for _, place := range places {
		if place.City == "" {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(city), strings.TrimSpace(place.City)) {
			return true
		}
	}
	return false
}

func allAbroad(places []Place) bool {
	if len(places) == 0 {
		return false
	}
	for _, place := range places {
		country := strings.TrimSpace(place.Country)
		if country == "" || strings.EqualFold(country, "Finland") || strings.EqualFold(country, "Suomi") {
			return false
		}
	}
	return true
}

func PlacesFromText(texts ...string) []Place {
	places := make([]Place, 0)
	seen := make(map[string]bool)
	for _, text := range texts {
		parts := strings.FieldsFunc(text, func(r rune) bool {
			return r == ';' || r == '|'
		})
		for _, part := range parts {
			place, ok := placeFromText(strings.TrimSpace(part))
			if !ok {
				continue
			}
			key := strings.ToLower(place.City) + "\x00" + strings.ToLower(place.Country)
			if seen[key] {
				continue
			}
			seen[key] = true
			places = append(places, place)
		}
	}
	return places
}

func placeFromText(text string) (Place, bool) {
	if text == "" {
		return Place{}, false
	}
	tokens := textTokens(text)
	for _, token := range tokens {
		if city, ok := finnishCityNames[token]; ok {
			return Place{City: city, Country: "Finland"}, true
		}
	}
	for _, token := range tokens {
		if token == "finland" || token == "suomi" {
			return Place{Country: "Finland"}, true
		}
	}
	return Place{Country: text}, true
}

func textTokens(text string) []string {
	return strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r)
	})
}
