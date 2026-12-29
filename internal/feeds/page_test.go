package feeds

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPageDescriptionParsesFixture(t *testing.T) {
	fixture, err := io.ReadAll(openFixture(t, "smartrecruiters-job.html"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/robots.txt":
			_, _ = io.WriteString(w, "User-agent: *\nAllow: /\n")
		case "/IFS1/744000168167359":
			_, _ = w.Write(fixture)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)

	client := &Client{HTTP: server.Client()}
	description, err := client.PageDescription(context.Background(), server.URL+"/IFS1/744000168167359")
	if err != nil {
		t.Fatalf("page description: %v", err)
	}
	if description == "" || strings.Contains(description, "<") {
		t.Fatalf("description = %q, want plain text", description)
	}
	if !strings.Contains(description, "IFS is a billion-dollar revenue company") {
		t.Errorf("description = %q, want the page text", description)
	}
}

func TestPageDescriptionErrors(t *testing.T) {
	tests := []struct {
		name    string
		robots  string
		status  int
		body    string
		wantErr string
	}{
		{
			name:    "missing element",
			robots:  "User-agent: *\nAllow: /\n",
			status:  http.StatusOK,
			body:    `<html><body><div class="other">No description here</div></body></html>`,
			wantErr: "no description",
		},
		{
			name:    "robots disallow",
			robots:  "User-agent: *\nDisallow: /\n",
			status:  http.StatusOK,
			body:    `<html><body><div itemprop="description">Hidden</div></body></html>`,
			wantErr: "robots.txt",
		},
		{
			name:    "not found",
			robots:  "User-agent: *\nAllow: /\n",
			status:  http.StatusNotFound,
			body:    `<html><body><div itemprop="description">Missing</div></body></html>`,
			wantErr: "HTTP 404",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/robots.txt":
					_, _ = io.WriteString(w, test.robots)
				default:
					w.WriteHeader(test.status)
					_, _ = io.WriteString(w, test.body)
				}
			}))
			t.Cleanup(server.Close)

			client := &Client{HTTP: server.Client()}
			if _, err := client.PageDescription(context.Background(), server.URL+"/IFS1/1"); err == nil || !strings.Contains(err.Error(), test.wantErr) {
				t.Errorf("error = %v, want %q", err, test.wantErr)
			}
		})
	}
}
