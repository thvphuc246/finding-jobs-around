package feeds

import (
	"net/url"
	"strings"
)

func Match(careersURL string) (Kind, string, bool) {
	raw := strings.TrimSpace(careersURL)
	if raw == "" {
		return "", "", false
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return "", "", false
	}
	host := strings.ToLower(parsed.Hostname())
	segments := pathSegments(parsed)

	switch {
	case strings.HasSuffix(host, ".teamtailor.com"):
		if strings.TrimSuffix(host, ".teamtailor.com") == "" {
			return "", "", false
		}
		return Teamtailor, "https://" + parsed.Host + "/jobs.rss", true

	case strings.HasSuffix(host, ".recruitee.com"):
		if strings.TrimSuffix(host, ".recruitee.com") == "" {
			return "", "", false
		}
		return Recruitee, "https://" + parsed.Host + "/api/offers/", true

	case (host == "ats.talentadore.com" || host == "jobilla.talentadore.com") && len(segments) == 3 && segments[0] == "positions" && segments[1] != "" && (segments[2] == "json" || segments[2] == "rss"):
		path := "/positions/" + segments[1] + "/" + segments[2]
		feedURL := "https://" + parsed.Host + path
		if parsed.RawQuery != "" {
			feedURL += "?" + parsed.RawQuery
		}
		return Talentadore, feedURL, true

	case personioHost(host):
		if personioAccount(host) == "" {
			return "", "", false
		}
		return Personio, "https://" + parsed.Host + "/xml", true

	case greenhouseHost(host):
		if len(segments) == 0 || strings.EqualFold(segments[0], "embed") {
			return "", "", false
		}
		board := segments[0]
		return Greenhouse, "https://boards-api.greenhouse.io/v1/boards/" + board + "/jobs?content=true", true

	case host == "jobs.ashbyhq.com":
		if len(segments) == 0 || segments[0] == "" {
			return "", "", false
		}
		org := segments[0]
		return Ashby, "https://api.ashbyhq.com/posting-api/job-board/" + org + "?includeCompensation=false", true

	case host == "apply.workable.com":
		if len(segments) == 0 || segments[0] == "" {
			return "", "", false
		}
		account := segments[0]
		if strings.EqualFold(account, "api") || strings.EqualFold(account, "j") {
			return "", "", false
		}
		return Workable, "https://apply.workable.com/api/v1/widget/accounts/" + account, true

	case strings.HasSuffix(host, ".workable.com") && host != "apply.workable.com":
		account := strings.TrimSuffix(host, ".workable.com")
		if account == "" || strings.Contains(account, ".") || strings.EqualFold(account, "www") {
			return "", "", false
		}
		return Workable, "https://apply.workable.com/api/v1/widget/accounts/" + account, true

	case host == "jobs.lever.co" || host == "jobs.eu.lever.co":
		if len(segments) == 0 || segments[0] == "" {
			return "", "", false
		}
		apiHost := "api.lever.co"
		if host == "jobs.eu.lever.co" {
			apiHost = "api.eu.lever.co"
		}
		return Lever, "https://" + apiHost + "/v0/postings/" + segments[0] + "?mode=json", true

	case host == "careers.smartrecruiters.com" || host == "jobs.smartrecruiters.com":
		company := smartRecruitersCompany(parsed, segments)
		if company == "" {
			return "", "", false
		}
		return SmartRecruiters, "https://api.smartrecruiters.com/v1/companies/" + company + "/postings?country=fi&limit=100&offset=0", true

	case strings.HasSuffix(host, ".breezy.hr"):
		account := strings.TrimSuffix(host, ".breezy.hr")
		if account == "" || strings.Contains(account, ".") || account == "www" {
			return "", "", false
		}
		return Breezy, "https://" + parsed.Host + "/json", true
	}

	return "", "", false
}

func pathSegments(parsed *url.URL) []string {
	trimmed := strings.Trim(parsed.EscapedPath(), "/")
	if trimmed == "" {
		return nil
	}
	parts := strings.Split(trimmed, "/")
	segments := make([]string, 0, len(parts))
	for _, part := range parts {
		decoded, err := url.PathUnescape(part)
		if err != nil {
			decoded = part
		}
		if decoded == "" {
			continue
		}
		segments = append(segments, decoded)
	}
	return segments
}

func personioHost(host string) bool {
	return strings.HasSuffix(host, ".jobs.personio.de") || strings.HasSuffix(host, ".jobs.personio.com")
}

func personioAccount(host string) string {
	for _, suffix := range []string{".jobs.personio.de", ".jobs.personio.com"} {
		if strings.HasSuffix(host, suffix) {
			account := strings.TrimSuffix(host, suffix)
			if account == "" || strings.Contains(account, ".") {
				return ""
			}
			return account
		}
	}
	return ""
}

func greenhouseHost(host string) bool {
	switch host {
	case "boards.greenhouse.io", "job-boards.greenhouse.io", "boards.eu.greenhouse.io", "job-boards.eu.greenhouse.io":
		return true
	}
	return false
}

func smartRecruitersCompany(parsed *url.URL, segments []string) string {
	if len(segments) > 0 && strings.EqualFold(segments[0], "my-applications") {
		if len(segments) > 1 && segments[1] != "" {
			return segments[1]
		}
		return strings.TrimSpace(parsed.Query().Get("dcr_ci"))
	}
	if len(segments) > 0 && segments[0] != "" {
		return segments[0]
	}
	return strings.TrimSpace(parsed.Query().Get("dcr_ci"))
}
