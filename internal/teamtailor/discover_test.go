package teamtailor

import (
	"net/url"
	"reflect"
	"testing"
)

func TestFeedOrigins(t *testing.T) {
	base, err := url.Parse("https://acme.example/careers")
	if err != nil {
		t.Fatalf("parse base: %v", err)
	}
	tests := []struct {
		name string
		base *url.URL
		body string
		want []string
	}{
		{
			name: "teamtailor host uses its origin",
			base: mustParse(t, "https://ACME.teamtailor.com/careers?x=1"),
			body: `<html></html>`,
			want: []string{"https://ACME.teamtailor.com"},
		},
		{
			name: "cdn marker uses the page origin",
			base: base,
			body: `<html><script src="https://teamtailor-cdn.com/app.js"></script></html>`,
			want: []string{"https://acme.example"},
		},
		{
			name: "jobs widget is not a teamtailor site",
			base: base,
			body: `<html><script src="https://teamtailor-cdn.com/app.js"></script><div class="teamtailor-jobs-widget"></div></html>`,
			want: nil,
		},
		{
			name: "links to teamtailor hosts become origins",
			base: base,
			body: `<html><a href="https://one.teamtailor.com/openings">One</a><a href="https://two.teamtailor.com/jobs/1">Two</a><a href="https://one.teamtailor.com/other">Again</a><a href="https://not-teamtailor.example">No</a></html>`,
			want: []string{"https://one.teamtailor.com", "https://two.teamtailor.com"},
		},
		{
			name: "relative links resolve against the page",
			base: base,
			body: `<html><a href="/about">About</a></html>`,
			want: nil,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := FeedOrigins(test.base, []byte(test.body))
			if !reflect.DeepEqual(got, test.want) {
				t.Fatalf("FeedOrigins() = %v, want %v", got, test.want)
			}
		})
	}
}

func mustParse(t *testing.T, raw string) *url.URL {
	t.Helper()
	parsed, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("parse URL: %v", err)
	}
	return parsed
}
