package feeds

import (
	"net/url"
	"strings"
	"testing"
)

func TestMatch(t *testing.T) {
	tests := []struct {
		name       string
		careersURL string
		wantKind   Kind
		wantFeed   string
		wantOK     bool
	}{
		{name: "teamtailor", careersURL: "https://acme.teamtailor.com/jobs", wantKind: Teamtailor, wantFeed: "https://acme.teamtailor.com/jobs.rss", wantOK: true},
		{name: "teamtailor bare host rejected", careersURL: "https://teamtailor.com/jobs", wantOK: false},
		{name: "recruitee root", careersURL: "https://acme.recruitee.com", wantKind: Recruitee, wantFeed: "https://acme.recruitee.com/api/offers/", wantOK: true},
		{name: "recruitee job page", careersURL: "https://acme.recruitee.com/o/engineer", wantKind: Recruitee, wantFeed: "https://acme.recruitee.com/api/offers/", wantOK: true},
		{name: "recruitee http upgraded", careersURL: "http://acme.recruitee.com", wantKind: Recruitee, wantFeed: "https://acme.recruitee.com/api/offers/", wantOK: true},
		{name: "recruitee uppercase host preserved", careersURL: "https://ACME.Recruitee.com", wantKind: Recruitee, wantFeed: "https://ACME.Recruitee.com/api/offers/", wantOK: true},
		{name: "recruitee custom domain rejected", careersURL: "https://careers.norrin.com", wantOK: false},
		{name: "recruitee lookalike rejected", careersURL: "https://recruitee.com.evil.example", wantOK: false},
		{name: "talentadore ats json", careersURL: "https://ats.talentadore.com/positions/4wjIOSk/json", wantKind: Talentadore, wantFeed: "https://ats.talentadore.com/positions/4wjIOSk/json", wantOK: true},
		{name: "talentadore jobilla query kept", careersURL: "https://jobilla.talentadore.com/positions/z1eLwspT3/json?businessUnits=pj0Z", wantKind: Talentadore, wantFeed: "https://jobilla.talentadore.com/positions/z1eLwspT3/json?businessUnits=pj0Z", wantOK: true},
		{name: "talentadore rss", careersURL: "https://ats.talentadore.com/positions/4wjIOSk/rss", wantKind: Talentadore, wantFeed: "https://ats.talentadore.com/positions/4wjIOSk/rss", wantOK: true},
		{name: "talentadore apply rejected", careersURL: "https://jobilla.talentadore.com/apply/open-application/KLmWV3", wantOK: false},
		{name: "talentadore talent community rejected", careersURL: "https://ats.talentadore.com/talent-community/abc", wantOK: false},
		{name: "personio com keeps tld", careersURL: "https://matrix42.jobs.personio.com/?language=en", wantKind: Personio, wantFeed: "https://matrix42.jobs.personio.com/xml", wantOK: true},
		{name: "personio de keeps tld", careersURL: "https://myneva-group.jobs.personio.de/?language=en", wantKind: Personio, wantFeed: "https://myneva-group.jobs.personio.de/xml", wantOK: true},
		{name: "greenhouse job boards", careersURL: "https://job-boards.greenhouse.io/smartlyio", wantKind: Greenhouse, wantFeed: "https://boards-api.greenhouse.io/v1/boards/smartlyio/jobs?content=true", wantOK: true},
		{name: "greenhouse boards", careersURL: "https://boards.greenhouse.io/acme/jobs/1", wantKind: Greenhouse, wantFeed: "https://boards-api.greenhouse.io/v1/boards/acme/jobs?content=true", wantOK: true},
		{name: "greenhouse eu boards", careersURL: "https://boards.eu.greenhouse.io/acme", wantKind: Greenhouse, wantFeed: "https://boards-api.greenhouse.io/v1/boards/acme/jobs?content=true", wantOK: true},
		{name: "greenhouse embed is not a board", careersURL: "https://boards.greenhouse.io/embed/job_board?for=acme", wantOK: false},
		{name: "ashby", careersURL: "https://jobs.ashbyhq.com/hoxhunt", wantKind: Ashby, wantFeed: "https://api.ashbyhq.com/posting-api/job-board/hoxhunt?includeCompensation=false", wantOK: true},
		{name: "workable", careersURL: "https://apply.workable.com/m-files", wantKind: Workable, wantFeed: "https://apply.workable.com/api/v1/widget/accounts/m-files", wantOK: true},
		{name: "workable legacy host", careersURL: "https://m-files.workable.com", wantKind: Workable, wantFeed: "https://apply.workable.com/api/v1/widget/accounts/m-files", wantOK: true},
		{name: "workable api rejected", careersURL: "https://apply.workable.com/api/v1/widget/accounts/m-files", wantOK: false},
		{name: "workable j rejected", careersURL: "https://apply.workable.com/j/83798859EB", wantOK: false},
		{name: "lever", careersURL: "https://jobs.lever.co/keyloop", wantKind: Lever, wantFeed: "https://api.lever.co/v0/postings/keyloop?mode=json", wantOK: true},
		{name: "lever eu", careersURL: "https://jobs.eu.lever.co/keyloop", wantKind: Lever, wantFeed: "https://api.eu.lever.co/v0/postings/keyloop?mode=json", wantOK: true},
		{name: "lever api host rejected", careersURL: "https://api.lever.co/v0/postings/keyloop", wantOK: false},
		{name: "smartrecruiters careers", careersURL: "https://careers.smartrecruiters.com/Tieto2", wantKind: SmartRecruiters, wantFeed: "https://api.smartrecruiters.com/v1/companies/Tieto2/postings?country=fi&limit=100&offset=0", wantOK: true},
		{name: "smartrecruiters my applications next segment", careersURL: "https://jobs.smartrecruiters.com/my-applications/IFS1?x=1", wantKind: SmartRecruiters, wantFeed: "https://api.smartrecruiters.com/v1/companies/IFS1/postings?country=fi&limit=100&offset=0", wantOK: true},
		{name: "smartrecruiters dcr_ci", careersURL: "https://jobs.smartrecruiters.com/my-applications?dcr_ci=Tieto2", wantKind: SmartRecruiters, wantFeed: "https://api.smartrecruiters.com/v1/companies/Tieto2/postings?country=fi&limit=100&offset=0", wantOK: true},
		{name: "smartrecruiters my applications alone rejected", careersURL: "https://jobs.smartrecruiters.com/my-applications", wantOK: false},
		{name: "breezy", careersURL: "https://leaddesk.breezy.hr/p/abc", wantKind: Breezy, wantFeed: "https://leaddesk.breezy.hr/json", wantOK: true},
		{name: "breezy bare host rejected", careersURL: "https://breezy.hr/p/abc", wantOK: false},
		{name: "unparseable rejected", careersURL: "://bad", wantOK: false},
		{name: "empty rejected", careersURL: "", wantOK: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			kind, feedURL, ok := Match(test.careersURL)
			if ok != test.wantOK || kind != test.wantKind || feedURL != test.wantFeed {
				t.Fatalf("Match(%q) = %q, %q, %v; want %q, %q, %v", test.careersURL, kind, feedURL, ok, test.wantKind, test.wantFeed, test.wantOK)
			}
		})
	}
}

func TestFromPage(t *testing.T) {
	base, err := url.Parse("https://acme.example/careers")
	if err != nil {
		t.Fatalf("parse base: %v", err)
	}
	tests := []struct {
		name     string
		body     string
		wantKind Kind
		wantFeed string
		wantOK   bool
	}{
		{
			name:     "talentadore embed",
			body:     `<html><body><script src="https://jobilla.talentadore.com/positions/z1eLwspT3/json?businessUnits=pj0Z"></script></body></html>`,
			wantKind: Talentadore,
			wantFeed: "https://jobilla.talentadore.com/positions/z1eLwspT3/json?businessUnits=pj0Z",
			wantOK:   true,
		},
		{
			name:     "greenhouse embed iframe",
			body:     `<html><body><iframe src="https://boards.greenhouse.io/embed/job_board?for=smartlyio"></iframe></body></html>`,
			wantKind: Greenhouse,
			wantFeed: "https://boards-api.greenhouse.io/v1/boards/smartlyio/jobs?content=true",
			wantOK:   true,
		},
		{
			name:     "greenhouse embed escaped query",
			body:     `<html><body><iframe src="https://boards.greenhouse.io/embed/job_board?for=smartlyio&amp;b=1"></iframe></body></html>`,
			wantKind: Greenhouse,
			wantFeed: "https://boards-api.greenhouse.io/v1/boards/smartlyio/jobs?content=true",
			wantOK:   true,
		},
		{
			name:     "personio link",
			body:     `<html><body><a href="https://myneva-group.jobs.personio.de/?language=en">Jobs</a></body></html>`,
			wantKind: Personio,
			wantFeed: "https://myneva-group.jobs.personio.de/xml",
			wantOK:   true,
		},
		{
			name:     "smartrecruiters my applications dcr_ci",
			body:     `<html><body><script src="https://jobs.smartrecruiters.com/my-applications?dcr_ci=Tieto2"></script></body></html>`,
			wantKind: SmartRecruiters,
			wantFeed: "https://api.smartrecruiters.com/v1/companies/Tieto2/postings?country=fi&limit=100&offset=0",
			wantOK:   true,
		},
		{
			name:   "talentadore apply and talent community only",
			body:   `<html><body><a href="https://jobilla.talentadore.com/apply/open-application/KLmWV3">Apply</a><a href="https://ats.talentadore.com/talent-community/abc">Community</a></body></html>`,
			wantOK: false,
		},
		{
			name:   "plain links",
			body:   `<html><body><a href="/about">About</a></body></html>`,
			wantOK: false,
		},
		{
			name:   "greenhouse embed without for",
			body:   `<html><body><iframe src="https://boards.greenhouse.io/embed/job_board"></iframe></body></html>`,
			wantOK: false,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			kind, feedURL, ok := FromPage(base, []byte(test.body))
			if ok != test.wantOK || kind != test.wantKind || feedURL != test.wantFeed {
				t.Fatalf("FromPage() = %q, %q, %v; want %q, %q, %v", kind, feedURL, ok, test.wantKind, test.wantFeed, test.wantOK)
			}
		})
	}
}

func TestFromPageFindsEscapedScriptURL(t *testing.T) {
	base, _ := url.Parse("https://acme.example/careers")
	body := `<html><body><script>var board = "https:\/\/job-boards.greenhouse.io\/smartlyio";</script></body></html>`
	kind, feedURL, ok := FromPage(base, []byte(body))
	if !ok || kind != Greenhouse || !strings.Contains(feedURL, "/smartlyio/") {
		t.Fatalf("FromPage() = %q, %q, %v", kind, feedURL, ok)
	}
}
