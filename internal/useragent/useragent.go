package useragent

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"syscall"
	"time"

	"github.com/temoto/robotstxt"
)

const (
	Agent        = "finding-jobs-around/1.0"
	MaxPageBytes = 1 << 20
)

var errBlockedAddress = errors.New("refusing to connect to a non-public address")

var blockedPrefixes = []netip.Prefix{netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10")}

type transport struct {
	base http.RoundTripper
}

func (t transport) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	clone.Header.Set("User-Agent", Agent)
	return t.base.RoundTrip(clone)
}

func Client(timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout:   timeout,
		Transport: transport{base: http.DefaultTransport},
	}
}

func IsWebURL(raw string) bool {
	parsed, err := url.Parse(raw)
	if err != nil {
		return false
	}
	return (parsed.Scheme == "http" || parsed.Scheme == "https") && parsed.Host != ""
}

func isPublic(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() {
		return false
	}
	for _, prefix := range blockedPrefixes {
		if prefix.Contains(ip) {
			return false
		}
	}
	return true
}

func refuseNonPublic(_, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return fmt.Errorf("%w: %s", errBlockedAddress, address)
	}
	ip, err := netip.ParseAddr(host)
	if err != nil || !isPublic(ip) {
		return fmt.Errorf("%w: %s", errBlockedAddress, address)
	}
	return nil
}

func PublicClient(timeout time.Duration) *http.Client {
	cloned := http.DefaultTransport.(*http.Transport).Clone()
	cloned.Proxy = nil
	cloned.DialContext = (&net.Dialer{
		Timeout:   30 * time.Second,
		KeepAlive: 30 * time.Second,
		Control:   refuseNonPublic,
	}).DialContext
	return &http.Client{
		Timeout:   timeout,
		Transport: transport{base: cloned},
	}
}

type Fetcher struct {
	HTTP  *http.Client
	Delay time.Duration
}

func (f *Fetcher) Get(ctx context.Context, rawURL string, limit int64) (int, *url.URL, []byte, error) {
	if f.Delay > 0 {
		select {
		case <-ctx.Done():
			return 0, nil, nil, ctx.Err()
		case <-time.After(f.Delay):
		}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return 0, nil, nil, err
	}
	resp, err := f.HTTP.Do(req)
	if err != nil {
		return 0, nil, nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(io.LimitReader(resp.Body, limit))
	if err != nil {
		return 0, nil, nil, err
	}
	return resp.StatusCode, resp.Request.URL, body, nil
}

func (f *Fetcher) RobotsAllowed(ctx context.Context, site *url.URL) (bool, error) {
	robotsURL := &url.URL{Scheme: site.Scheme, Host: site.Host, Path: "/robots.txt"}
	status, _, body, err := f.Get(ctx, robotsURL.String(), MaxPageBytes)
	if err != nil {
		return false, fmt.Errorf("fetch robots.txt: %w", err)
	}
	robots, err := robotstxt.FromStatusAndBytes(status, groupedRules(body))
	if err != nil {
		return false, fmt.Errorf("parse robots.txt: %w", err)
	}
	return robots.FindGroup(Agent).Test(site.RequestURI()), nil
}

func groupedRules(body []byte) []byte {
	var kept [][]byte
	inGroup := false
	for _, line := range bytes.Split(body, []byte("\n")) {
		field := strings.ToLower(strings.TrimSpace(string(line)))
		if strings.HasPrefix(field, "user-agent") {
			inGroup = true
		}
		if inGroup && !strings.HasPrefix(field, "crawl-delay") {
			kept = append(kept, line)
		}
	}
	return bytes.Join(kept, []byte("\n"))
}
