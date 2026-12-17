package teamtailor

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestParse(t *testing.T) {
	file, err := os.Open(filepath.Join("testdata", "feed.xml"))
	if err != nil {
		t.Fatalf("open feed: %v", err)
	}
	defer func() { _ = file.Close() }()

	jobs, err := Parse(file)
	if err != nil {
		t.Fatalf("Parse returned error: %v", err)
	}
	if len(jobs) != 6 {
		t.Fatalf("got %d jobs, want 6", len(jobs))
	}

	first := jobs[0]
	if first.GUID != "11111111-1111-1111-1111-111111111111" {
		t.Errorf("GUID is %q", first.GUID)
	}
	if first.Title != "Senior Backend Developer" {
		t.Errorf("Title is %q", first.Title)
	}
	if first.URL != "https://acme.teamtailor.com/jobs/11111111-1111-1111-1111-111111111111" {
		t.Errorf("URL is %q", first.URL)
	}
	if first.Remote != "hybrid" {
		t.Errorf("Remote is %q", first.Remote)
	}
	if first.OpenApplication {
		t.Error("a normal title is marked open application")
	}
	if first.PublishedAt == nil {
		t.Fatal("PublishedAt is nil")
	}
	wantPublished := time.Date(2026, 11, 24, 10, 0, 0, 0, time.FixedZone("", 2*60*60))
	if !first.PublishedAt.Equal(wantPublished) {
		t.Errorf("PublishedAt is %v, want %v", first.PublishedAt, wantPublished)
	}
	if len(first.Places) != 3 {
		t.Fatalf("got %d places, want 3", len(first.Places))
	}
	if want := []string{"Go", "Kubernetes", "PostgreSQL"}; !slices.Equal(first.Skills, want) {
		t.Errorf("Skills = %v, want %v", first.Skills, want)
	}
	if first.Places[0].City != "Helsinki" || first.Places[0].Country != "Finland" {
		t.Errorf("first place is %+v", first.Places[0])
	}
	if first.Places[2].City != "Stockholm" {
		t.Errorf("empty city did not fall back to name: %+v", first.Places[2])
	}

	wantOpen := []bool{false, true, true, false, true, true}
	for i, want := range wantOpen {
		if jobs[i].OpenApplication != want {
			t.Errorf("job %d (%q) OpenApplication is %v, want %v", i, jobs[i].Title, jobs[i].OpenApplication, want)
		}
	}

	if jobs[1].Places[0].City != "Espoo" {
		t.Errorf("empty tt:city did not fall back to tt:name: %+v", jobs[1].Places[0])
	}
	if len(jobs[1].Skills) != 0 {
		t.Errorf("open application Skills = %v, want none", jobs[1].Skills)
	}
	if jobs[2].Title != "Avoin hakemus — Data" {
		t.Errorf("title was not trimmed: %q", jobs[2].Title)
	}
}

func TestIsOpenApplication(t *testing.T) {
	tests := []struct {
		title string
		want  bool
	}{
		{title: "OPEN APPLICATION", want: true},
		{title: "Avoin hakemus — Data", want: true},
		{title: "Open application for Druid", want: true},
		{title: "Avoimet hakemukset", want: true},
		{title: "Avoin työhakemus", want: true},
		{title: "Vapaa hakemus", want: true},
		{title: "Data Engineer – avoin hakemus", want: true},
		{title: "Öppen ansökan", want: true},
		{title: "Öppna ansökningar", want: true},
		{title: "Open applications", want: true},
		{title: "Senior Backend Developer", want: false},
		{title: "Freelancer Talent Hub", want: false},
		{title: "Applications Engineer", want: false},
		{title: "Avoimuuskoordinaattori", want: false},
		{title: "Hakemusten käsittelijä", want: false},
		{title: "Reopen applications team", want: false},
	}

	for _, test := range tests {
		t.Run(test.title, func(t *testing.T) {
			if got := IsOpenApplication(test.title); got != test.want {
				t.Errorf("IsOpenApplication(%q) = %v, want %v", test.title, got, test.want)
			}
		})
	}
}

func TestParseSkipsNonWebLinks(t *testing.T) {
	body := `<?xml version="1.0"?><rss version="2.0" xmlns:tt="https://teamtailor.com/locations"><channel><item><title>Bad</title><link>javascript:alert(1)</link><guid>bad</guid></item><item><title>Good</title><link>https://acme.teamtailor.com/jobs/1</link><guid>good</guid></item></channel></rss>`
	jobs, err := Parse(strings.NewReader(body))
	if err != nil {
		t.Fatalf("Parse returned error: %v", err)
	}
	if len(jobs) != 1 {
		t.Fatalf("got %d jobs, want 1", len(jobs))
	}
	if jobs[0].GUID != "good" || jobs[0].URL != "https://acme.teamtailor.com/jobs/1" {
		t.Errorf("job = %+v", jobs[0])
	}
}

func TestParseRejectsNonFeeds(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{
			name: "HTML page",
			body: `<!doctype html><html><body><a href="/jobs">Jobs</a></body></html>`,
		},
		{
			name: "RSS without the Teamtailor namespace",
			body: `<?xml version="1.0"?><rss version="2.0"><channel><item><title>Engineer</title></item></channel></rss>`,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := Parse(strings.NewReader(test.body)); err == nil {
				t.Fatal("Parse accepted a non-Teamtailor document")
			}
		})
	}
}

func TestParseWithoutPubDate(t *testing.T) {
	body := `<?xml version="1.0"?><rss version="2.0" xmlns:tt="https://teamtailor.com/locations"><channel><item><title>Engineer</title><link>https://acme.teamtailor.com/jobs/1</link><guid>g1</guid></item></channel></rss>`
	jobs, err := Parse(strings.NewReader(body))
	if err != nil {
		t.Fatalf("Parse returned error: %v", err)
	}
	if len(jobs) != 1 {
		t.Fatalf("got %d jobs, want 1", len(jobs))
	}
	if jobs[0].PublishedAt != nil {
		t.Errorf("PublishedAt is %v, want nil", jobs[0].PublishedAt)
	}
	if len(jobs[0].Places) != 0 {
		t.Errorf("got %d places, want none", len(jobs[0].Places))
	}
}
