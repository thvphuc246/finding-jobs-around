package feeds

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/thvphuc246/finding-jobs-around/internal/teamtailor"
	"github.com/thvphuc246/finding-jobs-around/internal/useragent"
)

const maxTeamtailorOrigins = 5

func Discover(ctx context.Context, client *Client, careersURL string) (Kind, string, bool, error) {
	ctx, cancel := context.WithTimeout(ctx, companyTimeout)
	defer cancel()
	if kind, feedURL, ok := Match(careersURL); ok {
		actual, found, err := client.validate(ctx, kind, feedURL)
		if err != nil {
			return "", "", false, err
		}
		if !found {
			return "", "", false, nil
		}
		return kind, actual, true, nil
	}

	site, err := parseCareersURL(careersURL)
	if err != nil {
		return "", "", false, err
	}
	fetcher := &useragent.Fetcher{HTTP: client.HTTP, Delay: client.Delay}
	allowed, err := fetcher.RobotsAllowed(ctx, site)
	if err != nil {
		return "", "", false, err
	}
	if !allowed {
		return "", "", false, nil
	}

	status, final, body, err := fetcher.Get(ctx, site.String(), useragent.MaxPageBytes)
	if err != nil {
		return "", "", false, fmt.Errorf("fetch careers page: %w", err)
	}
	if status < http.StatusOK || status >= http.StatusMultipleChoices {
		return "", "", false, fmt.Errorf("careers page returned HTTP %d", status)
	}

	origins := teamtailor.FeedOrigins(final, body)
	if len(origins) > maxTeamtailorOrigins {
		origins = origins[:maxTeamtailorOrigins]
	}
	for _, origin := range origins {
		candidate := origin + "/jobs.rss"
		actual, found, err := client.validate(ctx, Teamtailor, candidate)
		if err != nil {
			return "", "", false, err
		}
		if found {
			return Teamtailor, actual, true, nil
		}
	}

	kind, feedURL, ok := FromPage(final, body)
	if !ok {
		return "", "", false, nil
	}
	actual, found, err := client.validate(ctx, kind, feedURL)
	if err != nil {
		return "", "", false, err
	}
	if !found {
		return "", "", false, nil
	}
	return kind, actual, true, nil
}

func parseCareersURL(raw string) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, fmt.Errorf("careers URL is empty")
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("parse careers URL %q: %w", raw, err)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return nil, fmt.Errorf("careers URL %q is not http(s)", raw)
	}
	if parsed.Host == "" {
		return nil, fmt.Errorf("careers URL %q has no host", raw)
	}
	return parsed, nil
}
