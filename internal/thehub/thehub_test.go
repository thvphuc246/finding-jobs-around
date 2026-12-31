package thehub

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/thvphuc246/finding-jobs-around/internal/useragent"
)

const hubPath = "/api/companiesProper?industries[]=itsoftware&countryCodes[]=FI"

func TestFetchReturnsEveryPage(t *testing.T) {
	server := fixtureServer(t)
	companies, skipped, err := Fetch(context.Background(), fetcher(), server.URL+hubPath)
	if err != nil {
		t.Fatalf("Fetch returned error: %v", err)
	}
	if len(companies) != 5 {
		t.Fatalf("got %d companies, want 5", len(companies))
	}
	if skipped != 1 {
		t.Errorf("got %d skipped records, want 1", skipped)
	}
	want := []string{"dm-faster", "iceye", "ageras-as", "tiitus-group", "vibecatch"}
	for i, key := range want {
		if companies[i].Key != key {
			t.Errorf("company %d is %q, want %q", i, companies[i].Key, key)
		}
	}
}

func TestFetchReadsFinnishPoint(t *testing.T) {
	server := fixtureServer(t)
	companies, _, err := Fetch(context.Background(), fetcher(), server.URL+hubPath)
	if err != nil {
		t.Fatalf("Fetch returned error: %v", err)
	}
	byKey := make(map[string]Company, len(companies))
	for _, company := range companies {
		byKey[company.Key] = company
	}

	tests := []struct {
		key string
		lat float64
		lon float64
	}{
		{key: "dm-faster", lat: 60.54498630000001, lon: 22.1394063},
		{key: "ageras-as", lat: 60.1788792, lon: 24.8309368},
	}
	for _, test := range tests {
		company, ok := byKey[test.key]
		if !ok {
			t.Fatalf("company %q is missing", test.key)
		}
		if company.Lat != test.lat || company.Lon != test.lon {
			t.Errorf("company %q is at %v, %v; want %v, %v", test.key, company.Lat, company.Lon, test.lat, test.lon)
		}
	}
}

func TestFetchSkipsRecordWithoutFinnishPoint(t *testing.T) {
	server := fixtureServer(t)
	companies, skipped, err := Fetch(context.Background(), fetcher(), server.URL+hubPath)
	if err != nil {
		t.Fatalf("Fetch returned error: %v", err)
	}
	if skipped != 1 {
		t.Errorf("got %d skipped records, want 1", skipped)
	}
	for _, company := range companies {
		if company.Key == "siloai" {
			t.Fatal("record without a Finnish point was kept")
		}
	}
}

func TestFetchSkipsOversizedAndControlRecords(t *testing.T) {
	var location country
	location.CountryCode = "FI"
	location.GeoLocation.Center.Coordinates = []float64{25, 60}
	body, err := json.Marshal(page{
		Docs: []record{
			{Key: strings.Repeat("k", 201), Name: "Acme", Countries: []country{location}},
			{Key: "acme", Name: "Ac\x00me", Countries: []country{location}},
		},
		Pages: 1,
	})
	if err != nil {
		t.Fatalf("marshal page: %v", err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(body)
	}))
	t.Cleanup(server.Close)

	companies, skipped, err := Fetch(context.Background(), fetcher(), server.URL+hubPath)
	if err != nil {
		t.Fatalf("Fetch returned error: %v", err)
	}
	if len(companies) != 0 || skipped != 2 {
		t.Fatalf("got %d companies and %d skipped, want 0 and 2", len(companies), skipped)
	}
}

func TestFetchRejectsBadResponse(t *testing.T) {
	tests := []struct {
		name    string
		handler http.HandlerFunc
		want    string
	}{
		{
			name: "HTML body",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte("<html>fatal error</html>"))
			},
			want: "page 1",
		},
		{
			name: "non-200 status",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusServiceUnavailable)
			},
			want: "HTTP 503",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(test.handler)
			t.Cleanup(server.Close)

			_, _, err := Fetch(context.Background(), fetcher(), server.URL+hubPath)
			if err == nil {
				t.Fatal("Fetch accepted a bad response")
			}
			if !strings.Contains(err.Error(), test.want) {
				t.Fatalf("error %q does not contain %q", err, test.want)
			}
		})
	}
}

func fetcher() *useragent.Fetcher {
	return &useragent.Fetcher{HTTP: useragent.Client(0)}
}

func fixtureServer(t *testing.T) *httptest.Server {
	t.Helper()
	files := map[string]string{
		"1": "testdata/companies-page1.json",
		"2": "testdata/companies-page2.json",
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/companiesProper" {
			http.NotFound(w, r)
			return
		}
		body, err := os.ReadFile(files[r.URL.Query().Get("page")])
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		_, _ = w.Write(body)
	}))
	t.Cleanup(server.Close)
	return server
}
