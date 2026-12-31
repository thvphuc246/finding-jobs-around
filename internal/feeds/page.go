package feeds

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"golang.org/x/net/html"

	"github.com/thvphuc246/finding-jobs-around/internal/skills"
	"github.com/thvphuc246/finding-jobs-around/internal/useragent"
)

func (c *Client) PageDescription(ctx context.Context, jobURL string) (string, error) {
	parsed, err := url.Parse(jobURL)
	if err != nil {
		return "", fmt.Errorf("parse job page URL: %w", err)
	}
	fetcher := &useragent.Fetcher{HTTP: c.HTTP, Delay: c.Delay}
	allowed, err := fetcher.RobotsAllowed(ctx, parsed)
	if err != nil {
		return "", err
	}
	if !allowed {
		return "", fmt.Errorf("job page blocked by robots.txt")
	}
	status, _, body, err := fetcher.Get(ctx, jobURL, useragent.MaxPageBytes)
	if err != nil {
		return "", fmt.Errorf("fetch job page: %w", err)
	}
	if status < http.StatusOK || status >= http.StatusMultipleChoices {
		return "", fmt.Errorf("job page returned HTTP %d", status)
	}
	document, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("parse job page: %w", err)
	}
	node := descriptionNode(document)
	if node == nil {
		return "", fmt.Errorf("job page has no description")
	}
	var markup bytes.Buffer
	if err := html.Render(&markup, node); err != nil {
		return "", fmt.Errorf("render job description: %w", err)
	}
	return cutText(skills.PlainText(markup.String()), maxDescriptionRunes), nil
}

func descriptionNode(node *html.Node) *html.Node {
	if node.Type == html.ElementNode {
		for _, attribute := range node.Attr {
			if attribute.Key == "itemprop" && strings.EqualFold(attribute.Val, "description") {
				return node
			}
		}
	}
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		if found := descriptionNode(child); found != nil {
			return found
		}
	}
	return nil
}
