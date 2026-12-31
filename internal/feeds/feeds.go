package feeds

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/thvphuc246/finding-jobs-around/internal/jobs"
	"github.com/thvphuc246/finding-jobs-around/internal/useragent"
)

type Kind string

const (
	Teamtailor      Kind = "teamtailor"
	Recruitee       Kind = "recruitee"
	Talentadore     Kind = "talentadore"
	Personio        Kind = "personio"
	Greenhouse      Kind = "greenhouse"
	Ashby           Kind = "ashby"
	Workable        Kind = "workable"
	Lever           Kind = "lever"
	SmartRecruiters Kind = "smartrecruiters"
	Breezy          Kind = "breezy"
)

const maxFeedBytes = 8 << 20

const (
	workableMinDelay = 5 * time.Second
	companyTimeout   = 2 * time.Minute
)

type Client struct {
	HTTP          *http.Client
	Delay         time.Duration
	workableDelay time.Duration
}

type statusError struct {
	status int
}

func (e *statusError) Error() string {
	return fmt.Sprintf("feed returned HTTP %d", e.status)
}

func (c *Client) fetcher(kind Kind) *useragent.Fetcher {
	delay := c.Delay
	if kind == Workable {
		delay = c.workableMinDelay()
	}
	return &useragent.Fetcher{HTTP: c.HTTP, Delay: delay}
}

func (c *Client) workableMinDelay() time.Duration {
	if c.workableDelay > 0 {
		return c.workableDelay
	}
	if c.Delay > workableMinDelay {
		return c.Delay
	}
	return workableMinDelay
}

func (c *Client) Fetch(ctx context.Context, kind Kind, feedURL string) ([]jobs.Job, error) {
	ctx, cancel := context.WithTimeout(ctx, companyTimeout)
	defer cancel()
	_, found, err := c.fetchJobs(ctx, kind, feedURL, true)
	if err != nil {
		return nil, err
	}
	return limitJobs(found), nil
}

func (c *Client) fetchJobs(ctx context.Context, kind Kind, feedURL string, all bool) (string, []jobs.Job, error) {
	switch kind {
	case Teamtailor:
		return c.fetchAndParse(ctx, kind, feedURL, parseTeamtailor)
	case Recruitee:
		return c.fetchAndParse(ctx, kind, feedURL, parseRecruitee)
	case Talentadore:
		return c.fetchAndParse(ctx, kind, feedURL, parseTalentadore)
	case Personio:
		return c.fetchPersonio(ctx, feedURL)
	case Greenhouse:
		return c.fetchAndParse(ctx, kind, feedURL, parseGreenhouse)
	case Ashby:
		return c.fetchAndParse(ctx, kind, feedURL, parseAshby)
	case Workable:
		return c.fetchAndParse(ctx, kind, feedURL, parseWorkable)
	case Lever:
		return c.fetchAndParse(ctx, kind, feedURL, parseLever)
	case SmartRecruiters:
		return c.fetchSmartRecruiters(ctx, feedURL, all)
	case Breezy:
		return c.fetchAndParse(ctx, kind, feedURL, parseBreezy)
	default:
		return "", nil, fmt.Errorf("unknown feed kind %q", kind)
	}
}

func (c *Client) fetchAndParse(ctx context.Context, kind Kind, feedURL string, parse func(io.Reader) ([]jobs.Job, error)) (string, []jobs.Job, error) {
	body, err := c.get(ctx, kind, feedURL)
	if err != nil {
		return "", nil, err
	}
	parsed, err := parse(bytes.NewReader(body))
	if err != nil {
		return "", nil, err
	}
	return feedURL, parsed, nil
}

func (c *Client) get(ctx context.Context, kind Kind, feedURL string) ([]byte, error) {
	requestURL := feedURL
	switch kind {
	case Workable:
		withDetails, err := withQueryParam(feedURL, "details", "true")
		if err != nil {
			return nil, fmt.Errorf("build workable feed URL: %w", err)
		}
		requestURL = withDetails
	case Breezy:
		withDetails, err := withQueryParam(feedURL, "verbose", "true")
		if err != nil {
			return nil, fmt.Errorf("build breezy feed URL: %w", err)
		}
		requestURL = withDetails
	}
	status, _, body, err := c.fetcher(kind).Get(ctx, requestURL, maxFeedBytes)
	if err != nil {
		return nil, fmt.Errorf("fetch feed: %w", err)
	}
	if status < http.StatusOK || status >= http.StatusMultipleChoices {
		return nil, &statusError{status: status}
	}
	return body, nil
}

func withQueryParam(rawURL, key, value string) (string, error) {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return "", err
	}
	query := parsed.Query()
	query.Set(key, value)
	parsed.RawQuery = query.Encode()
	return parsed.String(), nil
}

func (c *Client) validate(ctx context.Context, kind Kind, feedURL string) (string, bool, error) {
	actual, _, err := c.fetchJobs(ctx, kind, feedURL, false)
	if err != nil {
		if ctx.Err() != nil {
			return "", false, ctx.Err()
		}
		if kind == Workable {
			if status, ok := asStatusError(err); ok && status.status == http.StatusTooManyRequests {
				return "", false, err
			}
		}
		return "", false, nil
	}
	return actual, true, nil
}

func asStatusError(err error) (*statusError, bool) {
	var status *statusError
	if errors.As(err, &status) {
		return status, true
	}
	return nil, false
}
