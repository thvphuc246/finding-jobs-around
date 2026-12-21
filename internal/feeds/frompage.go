package feeds

import (
	"bytes"
	"net/url"
	"regexp"
	"strings"

	"golang.org/x/net/html"
)

var urlPattern = regexp.MustCompile(`https?://[^\s"'<>\\]+`)

func FromPage(base *url.URL, body []byte) (Kind, string, bool) {
	for _, candidate := range pageURLs(base, body) {
		if kind, feedURL, ok := greenhouseEmbed(candidate); ok {
			return kind, feedURL, true
		}
		if kind, feedURL, ok := Match(candidate.String()); ok {
			return kind, feedURL, true
		}
	}
	return "", "", false
}

func pageURLs(base *url.URL, body []byte) []*url.URL {
	var urls []*url.URL
	seen := make(map[string]bool)
	add := func(raw string) {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			return
		}
		raw = strings.ReplaceAll(raw, `\/`, `/`)
		raw = html.UnescapeString(raw)
		for _, match := range urlPattern.FindAllString(raw, -1) {
			addOne(base, strings.TrimRight(match, ".,);"), seen, &urls)
		}
		if !strings.Contains(raw, "://") && (strings.HasPrefix(raw, "/") || strings.HasPrefix(raw, "./") || strings.HasPrefix(raw, "../")) {
			addOne(base, raw, seen, &urls)
		}
	}

	if document, err := html.Parse(bytes.NewReader(body)); err == nil {
		var walk func(*html.Node)
		walk = func(node *html.Node) {
			if node.Type == html.ElementNode {
				for _, attr := range node.Attr {
					add(attr.Val)
				}
			}
			for child := node.FirstChild; child != nil; child = child.NextSibling {
				walk(child)
			}
		}
		walk(document)
	}
	normalized := strings.ReplaceAll(string(body), `\/`, `/`)
	normalized = html.UnescapeString(normalized)
	for _, match := range urlPattern.FindAllString(normalized, -1) {
		add(match)
	}
	return urls
}

func addOne(base *url.URL, raw string, seen map[string]bool, urls *[]*url.URL) {
	reference, err := url.Parse(raw)
	if err != nil {
		return
	}
	resolved := base.ResolveReference(reference)
	resolved.Fragment = ""
	if resolved.Scheme != "http" && resolved.Scheme != "https" || resolved.Host == "" {
		return
	}
	key := resolved.String()
	if seen[key] {
		return
	}
	seen[key] = true
	*urls = append(*urls, resolved)
}

func greenhouseEmbed(parsed *url.URL) (Kind, string, bool) {
	host := strings.ToLower(parsed.Hostname())
	if !greenhouseHost(host) {
		return "", "", false
	}
	segments := pathSegments(parsed)
	if len(segments) != 2 || !strings.EqualFold(segments[0], "embed") || !strings.EqualFold(segments[1], "job_board") {
		return "", "", false
	}
	board := strings.TrimSpace(parsed.Query().Get("for"))
	if board == "" {
		return "", "", false
	}
	return Greenhouse, "https://boards-api.greenhouse.io/v1/boards/" + board + "/jobs?content=true", true
}
