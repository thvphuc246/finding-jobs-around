package feeds

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestFetchAsksForDescriptions(t *testing.T) {
	var requested []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requested = append(requested, r.URL.RequestURI())
		switch r.URL.Path {
		case "/workable":
			_, _ = io.WriteString(w, `{"jobs":[]}`)
		case "/breezy":
			_, _ = io.WriteString(w, `[]`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)

	client := &Client{HTTP: server.Client()}
	workableURL := server.URL + "/workable?account=acme"
	breezyURL := server.URL + "/breezy?token=abc"

	if _, err := client.Fetch(context.Background(), Workable, workableURL); err != nil {
		t.Fatalf("fetch workable: %v", err)
	}
	if _, err := client.Fetch(context.Background(), Breezy, breezyURL); err != nil {
		t.Fatalf("fetch breezy: %v", err)
	}
	actual, ok, err := client.validate(context.Background(), Workable, workableURL)
	if err != nil || !ok || actual != workableURL {
		t.Errorf("validate workable = %q, %v, %v; want the original URL %q", actual, ok, err, workableURL)
	}
	actual, ok, err = client.validate(context.Background(), Breezy, breezyURL)
	if err != nil || !ok || actual != breezyURL {
		t.Errorf("validate breezy = %q, %v, %v; want the original URL %q", actual, ok, err, breezyURL)
	}

	want := []string{
		"/workable?account=acme&details=true",
		"/breezy?token=abc&verbose=true",
		"/workable?account=acme&details=true",
		"/breezy?token=abc&verbose=true",
	}
	if len(requested) != len(want) {
		t.Fatalf("requested = %v, want %v", requested, want)
	}
	for i := range want {
		if requested[i] != want[i] {
			t.Errorf("request %d = %q, want %q", i, requested[i], want[i])
		}
	}
}
