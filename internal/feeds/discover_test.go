package feeds

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

const robotsAllow = "User-agent: *\nAllow: /\n"

type testResponse struct {
	status int
	body   string
}

type testHits struct {
	mu    sync.Mutex
	count map[string]int
}

func (h *testHits) add(path string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.count[path]++
}

func (h *testHits) get(path string) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.count[path]
}

func serveRoutes(t *testing.T, routes map[string]testResponse) (*httptest.Server, *testHits) {
	t.Helper()
	hits := &testHits{count: make(map[string]int)}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.add(r.URL.Path)
		response, ok := routes[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		status := response.status
		if status == 0 {
			status = http.StatusOK
		}
		w.WriteHeader(status)
		_, _ = io.WriteString(w, response.body)
	}))
	t.Cleanup(server.Close)
	return server, hits
}

type rewriteTransport struct {
	target *url.URL
}

func (t rewriteTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	clone.URL.Scheme = t.target.Scheme
	clone.URL.Host = t.target.Host
	return http.DefaultTransport.RoundTrip(clone)
}

func clientForServer(t *testing.T, server *httptest.Server) *Client {
	t.Helper()
	target, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("parse server URL: %v", err)
	}
	return &Client{HTTP: &http.Client{Transport: rewriteTransport{target: target}}}
}

func loadFixtureString(t *testing.T, name string) string {
	t.Helper()
	body, err := io.ReadAll(openFixture(t, name))
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	return string(body)
}

func TestDiscoverMatchedTeamtailorAndGreenhouse(t *testing.T) {
	feedXML := loadFixtureString(t, "feed.xml")
	greenhouseJSON := loadFixtureString(t, "greenhouse.json")
	server, hits := serveRoutes(t, map[string]testResponse{
		"/jobs.rss":                 {body: feedXML},
		"/v1/boards/smartlyio/jobs": {body: greenhouseJSON},
	})
	client := clientForServer(t, server)

	kind, feedURL, found, err := Discover(context.Background(), client, "https://acme.teamtailor.com/careers")
	if err != nil || !found || kind != Teamtailor || feedURL != "https://acme.teamtailor.com/jobs.rss" {
		t.Fatalf("teamtailor discover = %q, %q, %v, %v", kind, feedURL, found, err)
	}
	if hits.get("/robots.txt") != 0 || hits.get("/careers") != 0 {
		t.Errorf("matched teamtailor fetched page: robots=%d careers=%d", hits.get("/robots.txt"), hits.get("/careers"))
	}

	kind, feedURL, found, err = Discover(context.Background(), client, "https://job-boards.greenhouse.io/smartlyio")
	want := "https://boards-api.greenhouse.io/v1/boards/smartlyio/jobs?content=true"
	if err != nil || !found || kind != Greenhouse || feedURL != want {
		t.Fatalf("greenhouse discover = %q, %q, %v, %v", kind, feedURL, found, err)
	}
}

func TestDiscoverMatchedCandidateInvalidIsNoFeed(t *testing.T) {
	server, _ := serveRoutes(t, map[string]testResponse{})
	client := clientForServer(t, server)
	kind, feedURL, found, err := Discover(context.Background(), client, "https://job-boards.greenhouse.io/missing")
	if err != nil || found || kind != "" || feedURL != "" {
		t.Fatalf("discover = %q, %q, %v, %v", kind, feedURL, found, err)
	}
}

func TestDiscoverFromGreenhouseEmbedPage(t *testing.T) {
	greenhouseJSON := loadFixtureString(t, "greenhouse.json")
	server, hits := serveRoutes(t, map[string]testResponse{
		"/robots.txt":               {body: robotsAllow},
		"/careers":                  {body: `<html><body><iframe src="https://boards.greenhouse.io/embed/job_board?for=smartlyio"></iframe></body></html>`},
		"/v1/boards/smartlyio/jobs": {body: greenhouseJSON},
	})
	client := clientForServer(t, server)
	kind, feedURL, found, err := Discover(context.Background(), client, "https://acme.example/careers")
	want := "https://boards-api.greenhouse.io/v1/boards/smartlyio/jobs?content=true"
	if err != nil || !found || kind != Greenhouse || feedURL != want {
		t.Fatalf("discover = %q, %q, %v, %v", kind, feedURL, found, err)
	}
	if hits.get("/careers") != 1 || hits.get("/robots.txt") != 1 {
		t.Errorf("requests careers=%d robots=%d", hits.get("/careers"), hits.get("/robots.txt"))
	}
}

func TestDiscoverChecksTeamtailorBeforeFromPage(t *testing.T) {
	feedXML := loadFixtureString(t, "feed.xml")
	greenhouseJSON := loadFixtureString(t, "greenhouse.json")
	page := `<html><body><script src="https://teamtailor-cdn.com/app.js"></script><iframe src="https://boards.greenhouse.io/embed/job_board?for=smartlyio"></iframe></body></html>`
	server, _ := serveRoutes(t, map[string]testResponse{
		"/robots.txt":               {body: robotsAllow},
		"/careers":                  {body: page},
		"/jobs.rss":                 {body: feedXML},
		"/v1/boards/smartlyio/jobs": {body: greenhouseJSON},
	})
	client := clientForServer(t, server)
	kind, feedURL, found, err := Discover(context.Background(), client, "https://acme.example/careers")
	if err != nil || !found || kind != Teamtailor || !strings.HasSuffix(feedURL, "/jobs.rss") {
		t.Fatalf("discover = %q, %q, %v, %v", kind, feedURL, found, err)
	}
}

func TestDiscoverChecksAtMostFiveTeamtailorOrigins(t *testing.T) {
	var page strings.Builder
	page.WriteString("<html><body>")
	for i := 1; i <= 20; i++ {
		_, _ = fmt.Fprintf(&page, `<a href="https://acme%d.teamtailor.com/">Jobs</a>`, i)
	}
	page.WriteString("</body></html>")
	server, hits := serveRoutes(t, map[string]testResponse{
		"/robots.txt": {body: robotsAllow},
		"/careers":    {body: page.String()},
	})
	client := clientForServer(t, server)

	if _, _, _, err := Discover(context.Background(), client, "https://acme.example/careers"); err != nil {
		t.Fatalf("Discover returned error: %v", err)
	}
	if got := hits.get("/jobs.rss"); got != 6 {
		t.Errorf("/jobs.rss requests = %d, want 6", got)
	}
}

func TestDiscoverCancelledContextIsError(t *testing.T) {
	server, _ := serveRoutes(t, map[string]testResponse{})
	client := clientForServer(t, server)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, _, found, err := Discover(ctx, client, "https://job-boards.greenhouse.io/smartlyio"); err == nil || found {
		t.Fatalf("Discover found=%v err=%v, want error", found, err)
	}
}

func TestDiscoverRobotsDisallowed(t *testing.T) {
	server, hits := serveRoutes(t, map[string]testResponse{
		"/robots.txt": {body: "User-agent: finding-jobs-around/1.0\nDisallow: /\n"},
	})
	client := clientForServer(t, server)
	kind, feedURL, found, err := Discover(context.Background(), client, "https://acme.example/careers")
	if err != nil || found || kind != "" || feedURL != "" {
		t.Fatalf("discover = %q, %q, %v, %v", kind, feedURL, found, err)
	}
	if hits.get("/careers") != 0 {
		t.Errorf("careers requested despite robots disallow")
	}
}

func TestDiscoverPageFailureIsError(t *testing.T) {
	server, _ := serveRoutes(t, map[string]testResponse{
		"/robots.txt": {body: robotsAllow},
		"/careers":    {status: http.StatusInternalServerError},
	})
	client := clientForServer(t, server)
	if _, _, _, err := Discover(context.Background(), client, "https://acme.example/careers"); err == nil {
		t.Fatal("page failure returned no error")
	}
}

func TestDiscoverAshby404MeansNoBoard(t *testing.T) {
	page := `<html><body><a href="https://jobs.ashbyhq.com/missing">Jobs</a></body></html>`
	server, _ := serveRoutes(t, map[string]testResponse{
		"/robots.txt": {body: robotsAllow},
		"/careers":    {body: page},
	})
	client := clientForServer(t, server)
	kind, feedURL, found, err := Discover(context.Background(), client, "https://acme.example/careers")
	if err != nil || found || kind != "" || feedURL != "" {
		t.Fatalf("discover = %q, %q, %v, %v", kind, feedURL, found, err)
	}
}

func TestDiscoverCandidateNotParsingIsNoFeed(t *testing.T) {
	page := `<html><body><iframe src="https://boards.greenhouse.io/embed/job_board?for=smartlyio"></iframe></body></html>`
	server, _ := serveRoutes(t, map[string]testResponse{
		"/robots.txt":               {body: robotsAllow},
		"/careers":                  {body: page},
		"/v1/boards/smartlyio/jobs": {body: `<html>not a feed</html>`},
	})
	client := clientForServer(t, server)
	if _, _, found, err := Discover(context.Background(), client, "https://acme.example/careers"); err != nil || found {
		t.Fatalf("discover found=%v err=%v", found, err)
	}
}

func TestDiscoverWorkable429IsFailedFeed(t *testing.T) {
	server, _ := serveRoutes(t, map[string]testResponse{
		"/api/v1/widget/accounts/m-files": {status: http.StatusTooManyRequests},
	})
	client := clientForServer(t, server)
	client.workableDelay = time.Nanosecond
	if _, _, found, err := Discover(context.Background(), client, "https://apply.workable.com/m-files"); err == nil || found {
		t.Fatalf("discover found=%v err=%v, want error", found, err)
	}
}
