package teamtailor

import (
	"bytes"
	"net/url"
	"strings"

	"golang.org/x/net/html"
)

func FeedOrigins(final *url.URL, body []byte) []string {
	if isTeamtailorHost(final.Hostname()) {
		return []string{origin(final)}
	}

	var origins []string
	if bytes.Contains(body, []byte("teamtailor-cdn.com")) && !bytes.Contains(body, []byte("teamtailor-jobs-widget")) {
		origins = append(origins, origin(final))
	}
	for _, linked := range teamtailorLinks(final, body) {
		origins = append(origins, origin(linked))
	}
	return unique(origins)
}

func teamtailorLinks(base *url.URL, body []byte) []*url.URL {
	document, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return nil
	}

	var links []*url.URL
	var walk func(*html.Node)
	walk = func(node *html.Node) {
		if node.Type == html.ElementNode && node.Data == "a" {
			if href, ok := attribute(node, "href"); ok {
				reference, err := url.Parse(strings.TrimSpace(href))
				if err == nil {
					resolved := base.ResolveReference(reference)
					if (resolved.Scheme == "http" || resolved.Scheme == "https") && isTeamtailorHost(resolved.Hostname()) {
						links = append(links, resolved)
					}
				}
			}
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(document)
	return links
}

func attribute(node *html.Node, key string) (string, bool) {
	for _, attr := range node.Attr {
		if attr.Key == key {
			return attr.Val, true
		}
	}
	return "", false
}

func isTeamtailorHost(host string) bool {
	return strings.HasSuffix(strings.ToLower(host), ".teamtailor.com")
}

func origin(parsed *url.URL) string {
	return parsed.Scheme + "://" + parsed.Host
}

func unique(values []string) []string {
	seen := make(map[string]bool, len(values))
	result := values[:0]
	for _, value := range values {
		if seen[value] {
			continue
		}
		seen[value] = true
		result = append(result, value)
	}
	return result
}
