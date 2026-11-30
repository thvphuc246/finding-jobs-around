package useragent

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestRobotsAllowed(t *testing.T) {
	tests := []struct {
		name    string
		robots  string
		allowed bool
	}{
		{
			name:    "crawl-delay before user-agent (OpusCapita)",
			robots:  "Crawl-delay: 10\n# START YOAST BLOCK\nUser-agent: *\nDisallow:\n\nSitemap: https://example.com/sitemap.xml\n",
			allowed: true,
		},
		{
			name:    "disallow before user-agent is ignored",
			robots:  "Disallow: /\nUser-agent: *\nAllow: /\n",
			allowed: true,
		},
		{
			name:    "invalid crawl-delay inside a group",
			robots:  "User-agent: *\nCrawl-delay: soon\nDisallow: /careers/\n",
			allowed: false,
		},
		{
			name:    "disallow for our agent still blocks",
			robots:  "User-agent: finding-jobs-around/1.0\nDisallow: /\n",
			allowed: false,
		},
		{
			name:    "no user-agent line allows",
			robots:  "Sitemap: https://example.com/sitemap.xml\n",
			allowed: true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/robots.txt" {
					http.NotFound(w, r)
					return
				}
				_, _ = io.WriteString(w, test.robots)
			}))
			defer server.Close()

			site, err := url.Parse(server.URL + "/careers/")
			if err != nil {
				t.Fatalf("parse site URL: %v", err)
			}
			fetcher := &Fetcher{HTTP: Client(0)}
			allowed, err := fetcher.RobotsAllowed(context.Background(), site)
			if err != nil {
				t.Fatalf("RobotsAllowed returned error: %v", err)
			}
			if allowed != test.allowed {
				t.Errorf("allowed is %v, want %v", allowed, test.allowed)
			}
		})
	}
}
