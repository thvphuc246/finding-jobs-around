package useragent

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"sync/atomic"
	"testing"
	"time"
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

func TestIsPublic(t *testing.T) {
	tests := []struct {
		address string
		public  bool
	}{
		{address: "8.8.8.8", public: true},
		{address: "2a00:1450:4001::1", public: true},
		{address: "127.0.0.1", public: false},
		{address: "10.1.2.3", public: false},
		{address: "172.16.0.1", public: false},
		{address: "192.168.1.1", public: false},
		{address: "169.254.169.254", public: false},
		{address: "100.64.0.1", public: false},
		{address: "0.0.0.0", public: false},
		{address: "0.1.2.3", public: false},
		{address: "::1", public: false},
		{address: "fe80::1", public: false},
		{address: "fc00::1", public: false},
		{address: "::ffff:127.0.0.1", public: false},
		{address: "224.0.0.1", public: false},
	}

	for _, test := range tests {
		t.Run(test.address, func(t *testing.T) {
			if got := isPublic(netip.MustParseAddr(test.address)); got != test.public {
				t.Errorf("isPublic(%s) is %v, want %v", test.address, got, test.public)
			}
		})
	}
}

func TestIsWebURL(t *testing.T) {
	tests := []struct {
		raw string
		web bool
	}{
		{raw: "https://x.teamtailor.com/jobs/1", web: true},
		{raw: "HTTP://Example.com/a", web: true},
		{raw: "javascript:alert(1)", web: false},
		{raw: "data:text/html,x", web: false},
		{raw: "/jobs/1", web: false},
		{raw: "https://", web: false},
		{raw: "", web: false},
		{raw: "ftp://x.com", web: false},
	}

	for _, test := range tests {
		t.Run(test.raw, func(t *testing.T) {
			if got := IsWebURL(test.raw); got != test.web {
				t.Errorf("IsWebURL(%q) is %v, want %v", test.raw, got, test.web)
			}
		})
	}
}

func TestPublicClientRefusesLoopback(t *testing.T) {
	var hit atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hit.Store(true)
	}))
	defer server.Close()

	resp, err := PublicClient(5 * time.Second).Get(server.URL)
	if resp != nil {
		_ = resp.Body.Close()
	}
	if !errors.Is(err, errBlockedAddress) {
		t.Fatalf("Get error is %v, want %v", err, errBlockedAddress)
	}
	if hit.Load() {
		t.Error("server handler was called")
	}
}
