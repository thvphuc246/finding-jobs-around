package thehub

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/thvphuc246/finding-jobs-around/internal/useragent"
)

type Company struct {
	Key        string
	Name       string
	WebsiteURL string
	Lat        float64
	Lon        float64
}

type page struct {
	Docs  []record `json:"docs"`
	Pages int      `json:"pages"`
}

type record struct {
	Key       string    `json:"key"`
	Name      string    `json:"name"`
	Website   string    `json:"website"`
	Countries []country `json:"countries"`
}

type country struct {
	CountryCode string `json:"countryCode"`
	GeoLocation struct {
		Center struct {
			Coordinates []float64 `json:"coordinates"`
		} `json:"center"`
	} `json:"geoLocation"`
}

func Fetch(ctx context.Context, fetcher *useragent.Fetcher, baseURL string) ([]Company, int, error) {
	var companies []Company
	skipped := 0
	pages := 1
	for number := 1; number <= pages; number++ {
		pageCompanies, pageSkipped, pageCount, err := fetchPage(ctx, fetcher, baseURL, number)
		if err != nil {
			return nil, 0, err
		}
		companies = append(companies, pageCompanies...)
		skipped += pageSkipped
		pages = pageCount
	}
	return companies, skipped, nil
}

func fetchPage(ctx context.Context, fetcher *useragent.Fetcher, baseURL string, number int) ([]Company, int, int, error) {
	endpoint, err := url.Parse(baseURL)
	if err != nil {
		return nil, 0, 0, fmt.Errorf("parse TheHub URL: %w", err)
	}
	query := endpoint.Query()
	query.Set("page", strconv.Itoa(number))
	endpoint.RawQuery = query.Encode()

	status, _, body, err := fetcher.Get(ctx, endpoint.String(), useragent.MaxPageBytes)
	if err != nil {
		return nil, 0, 0, fmt.Errorf("fetch TheHub page %d: %w", number, err)
	}
	if status != http.StatusOK {
		return nil, 0, 0, fmt.Errorf("TheHub page %d returned HTTP %d", number, status)
	}
	var decoded page
	if err := json.Unmarshal(body, &decoded); err != nil {
		return nil, 0, 0, fmt.Errorf("decode TheHub page %d: %w", number, err)
	}

	companies := make([]Company, 0, len(decoded.Docs))
	skipped := 0
	for _, doc := range decoded.Docs {
		company, ok := doc.company()
		if !ok {
			skipped++
			continue
		}
		companies = append(companies, company)
	}

	pages := decoded.Pages
	if pages < 1 {
		pages = 1
	}
	return companies, skipped, pages, nil
}

func (r record) company() (Company, bool) {
	name := strings.TrimSpace(r.Name)
	website := strings.TrimSpace(r.Website)
	if r.Key == "" || len(r.Key) > 200 || len(name) > 300 || len(website) > 2000 {
		return Company{}, false
	}
	if strings.ContainsRune(r.Key, 0) || strings.ContainsRune(name, 0) || strings.ContainsRune(website, 0) {
		return Company{}, false
	}
	for _, entry := range r.Countries {
		if entry.CountryCode != "FI" || len(entry.GeoLocation.Center.Coordinates) != 2 {
			continue
		}
		return Company{
			Key:        r.Key,
			Name:       name,
			WebsiteURL: website,
			Lon:        entry.GeoLocation.Center.Coordinates[0],
			Lat:        entry.GeoLocation.Center.Coordinates[1],
		}, true
	}
	return Company{}, false
}
