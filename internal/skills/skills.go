package skills

import (
	"regexp"
	"sort"
	"strings"

	"golang.org/x/net/html"
)

type aliasKind int

const (
	wordAlias aliasKind = iota
	exactAlias
	bareAlias
)

type alias struct {
	text string
	kind aliasKind
}

type entry struct {
	canonical     string
	kind          aliasKind
	aliases       []alias
	omitCanonical bool
}

type vocabularyEntry struct {
	canonical string
	patterns  []*regexp.Regexp
}

type denyTerm struct {
	text          string
	caseSensitive bool
}

const (
	aliasPrefix = `(?:^|[^\p{L}\p{N}])`
	aliasEnd    = `(?:$|[^\p{L}\p{N}+#])`
	bareEnd     = `(?:$|[^\p{L}\p{N}+#-])`
	wordEnd     = `(?:i?(?:a|ä|n|na|nä|ksi|lla|llä|lle|lta|ltä|ssa|ssä|sta|stä|hin))?` + aliasEnd
)

var vocabulary = []entry{
	{canonical: "Java"},
	{canonical: "Kotlin"},
	{canonical: "Scala"},
	{canonical: "C#", aliases: []alias{{text: "CSharp"}}},
	{canonical: "C++", aliases: []alias{{text: "Cpp"}}},
	{canonical: "C", kind: bareAlias},
	{canonical: "Go", kind: bareAlias, aliases: []alias{{text: "Golang"}}},
	{canonical: "Rust"},
	{canonical: "Python"},
	{canonical: "JavaScript"},
	{canonical: "TypeScript"},
	{canonical: "PHP"},
	{canonical: "Ruby"},
	{canonical: "Swift", kind: exactAlias},
	{canonical: "Objective-C"},
	{canonical: "Dart"},
	{canonical: "Elixir"},
	{canonical: "Erlang"},
	{canonical: "Haskell"},
	{canonical: "Clojure"},
	{canonical: "F#"},
	{canonical: "Perl"},
	{canonical: "Bash"},
	{canonical: "PowerShell"},
	{canonical: "SQL"},
	{canonical: "ABAP"},
	{canonical: "COBOL"},
	{canonical: "MATLAB"},
	{canonical: "Lua"},
	{canonical: "Groovy"},
	{canonical: "React", aliases: []alias{{text: "React.js"}, {text: "ReactJS"}}},
	{canonical: "Angular", aliases: []alias{{text: "AngularJS"}}},
	{canonical: "Vue", aliases: []alias{{text: "Vue.js"}, {text: "VueJS"}}},
	{canonical: "Svelte"},
	{canonical: "Next.js", aliases: []alias{{text: "NextJS"}}},
	{canonical: "Nuxt"},
	{canonical: "Redux"},
	{canonical: "HTML", aliases: []alias{{text: "HTML5"}}},
	{canonical: "CSS", aliases: []alias{{text: "CSS3"}, {text: "Sass"}, {text: "SCSS"}}},
	{canonical: "Tailwind"},
	{canonical: "Node.js", aliases: []alias{{text: "NodeJS"}}},
	{canonical: "Spring", kind: exactAlias, aliases: []alias{{text: "Spring Boot"}}},
	{canonical: ".NET", aliases: []alias{{text: "ASP.NET"}, {text: ".NET Core"}, {text: "dotnet"}}},
	{canonical: "Django"},
	{canonical: "Flask"},
	{canonical: "FastAPI"},
	{canonical: "Express", omitCanonical: true, aliases: []alias{{text: "Express.js"}, {text: "ExpressJS"}}},
	{canonical: "NestJS"},
	{canonical: "Ruby on Rails", aliases: []alias{{text: "Rails", kind: exactAlias}}},
	{canonical: "Laravel"},
	{canonical: "Symfony"},
	{canonical: "Quarkus"},
	{canonical: "GraphQL"},
	{canonical: "gRPC"},
	{canonical: "Kafka"},
	{canonical: "RabbitMQ"},
	{canonical: "iOS"},
	{canonical: "Android"},
	{canonical: "Flutter"},
	{canonical: "React Native"},
	{canonical: "SwiftUI"},
	{canonical: "AWS", aliases: []alias{{text: "Amazon Web Services"}}},
	{canonical: "Azure"},
	{canonical: "GCP", aliases: []alias{{text: "Google Cloud"}}},
	{canonical: "Docker"},
	{canonical: "Kubernetes", aliases: []alias{{text: "K8s"}}},
	{canonical: "Terraform"},
	{canonical: "Ansible"},
	{canonical: "Helm"},
	{canonical: "OpenShift"},
	{canonical: "Jenkins"},
	{canonical: "GitHub Actions"},
	{canonical: "GitLab CI"},
	{canonical: "CI/CD", aliases: []alias{{text: "CICD"}}},
	{canonical: "Linux"},
	{canonical: "Prometheus"},
	{canonical: "Grafana"},
	{canonical: "PostgreSQL", aliases: []alias{{text: "Postgres"}}},
	{canonical: "MySQL"},
	{canonical: "MariaDB"},
	{canonical: "SQL Server", aliases: []alias{{text: "MSSQL"}}},
	{canonical: "Oracle"},
	{canonical: "MongoDB"},
	{canonical: "Redis"},
	{canonical: "Elasticsearch"},
	{canonical: "Cassandra"},
	{canonical: "DynamoDB"},
	{canonical: "Snowflake"},
	{canonical: "Databricks"},
	{canonical: "BigQuery"},
	{canonical: "Spark", aliases: []alias{{text: "Apache Spark"}}},
	{canonical: "Hadoop"},
	{canonical: "Airflow"},
	{canonical: "dbt"},
	{canonical: "Pandas"},
	{canonical: "PyTorch"},
	{canonical: "TensorFlow"},
	{canonical: "scikit-learn"},
	{canonical: "Machine Learning", aliases: []alias{{text: "koneoppiminen"}}},
	{canonical: "Power BI"},
	{canonical: "Tableau"},
	{canonical: "Qt", kind: exactAlias},
	{canonical: "Yocto"},
	{canonical: "Playwright"},
	{canonical: "Cypress"},
	{canonical: "Selenium"},
	{canonical: "Robot Framework"},
	{canonical: "SAP", kind: exactAlias},
	{canonical: "Salesforce"},
	{canonical: "Dynamics 365", aliases: []alias{{text: "D365"}}},
	{canonical: "ServiceNow"},
	{canonical: "Power Platform", aliases: []alias{{text: "Power Apps"}, {text: "Power Automate"}}},
	{canonical: "SharePoint"},
}

var profileOnly = []string{
	"Finnish",
	"Swedish",
	"Figma",
	"UX Research",
	"UI Design",
	"Project Management",
	"Product Management",
	"Scrum",
	"Requirements Analysis",
	"ITIL",
	"Networking",
	"Cyber Security",
	"Test Automation",
	"Embedded Systems",
	"Electronics",
	"B2B Sales",
	"Account Management",
	"Customer Success",
	"Customer Support",
	"Digital Marketing",
	"Content Marketing",
	"SEO",
	"Communications",
	"Recruiting",
	"HR Management",
	"Payroll",
	"Accounting",
	"Financial Reporting",
	"Procurement",
	"Contract Law",
}

var denyTerms = []denyTerm{
	{text: "sales"},
	{text: "myynti*"},
	{text: "försälj*"},
	{text: "account manager"},
	{text: "account executive"},
	{text: "key account"},
	{text: "product manager"},
	{text: "product owner"},
	{text: "tuotepäällikk*"},
	{text: "tuoteomistaja*"},
	{text: "project manager"},
	{text: "projektipäällikk*"},
	{text: "scrum master"},
	{text: "marketing"},
	{text: "markkinoin*"},
	{text: "recruiter"},
	{text: "rekrytoi*"},
	{text: "talent acquisition"},
	{text: "controller"},
	{text: "accountant"},
	{text: "kirjanpit*"},
	{text: "HR", caseSensitive: true},
	{text: "CEO", caseSensitive: true},
	{text: "CFO", caseSensitive: true},
}

var (
	compiledVocabulary = compileVocabulary()
	compiledDeny       = compileDeny()
)

func compileVocabulary() []vocabularyEntry {
	entries := make([]vocabularyEntry, 0, len(vocabulary))
	for _, item := range vocabulary {
		patterns := make([]*regexp.Regexp, 0, len(item.aliases)+1)
		if !item.omitCanonical {
			patterns = append(patterns, compileAlias(alias{text: item.canonical, kind: item.kind}))
		}
		for _, itemAlias := range item.aliases {
			patterns = append(patterns, compileAlias(itemAlias))
		}
		entries = append(entries, vocabularyEntry{canonical: item.canonical, patterns: patterns})
	}
	return entries
}

func compileAlias(item alias) *regexp.Regexp {
	pattern := aliasPrefix + regexp.QuoteMeta(item.text)
	switch item.kind {
	case exactAlias:
		pattern += aliasEnd
	case bareAlias:
		pattern += bareEnd
	default:
		pattern += wordEnd
		pattern = "(?i)" + pattern
	}
	return regexp.MustCompile(pattern)
}

func compileDeny() []*regexp.Regexp {
	patterns := make([]*regexp.Regexp, 0, len(denyTerms))
	for _, term := range denyTerms {
		body := term.text
		if strings.HasSuffix(body, "*") {
			body = regexp.QuoteMeta(strings.TrimSuffix(body, "*")) + `[\p{L}]*`
		} else {
			body = regexp.QuoteMeta(body)
		}
		pattern := aliasPrefix + body + `(?:$|[^\p{L}\p{N}])`
		if !term.caseSensitive {
			pattern = "(?i)" + pattern
		}
		patterns = append(patterns, regexp.MustCompile(pattern))
	}
	return patterns
}

func Extract(title, descriptionHTML string) []string {
	if isDenied(title) {
		return []string{}
	}
	text := title + "\n" + plainText(descriptionHTML)
	found := make([]string, 0)
	for _, item := range compiledVocabulary {
		for _, pattern := range item.patterns {
			if pattern.MatchString(text) {
				found = append(found, item.canonical)
				break
			}
		}
	}
	sort.Strings(found)
	return found
}

func isDenied(title string) bool {
	for _, pattern := range compiledDeny {
		if pattern.MatchString(title) {
			return true
		}
	}
	return false
}

func plainText(fragment string) string {
	tokenizer := html.NewTokenizer(strings.NewReader(fragment))
	var builder strings.Builder
	for {
		tokenType := tokenizer.Next()
		if tokenType == html.ErrorToken {
			break
		}
		if tokenType == html.TextToken {
			builder.Write(tokenizer.Text())
			builder.WriteByte(' ')
		}
	}
	return builder.String()
}

func PlainText(fragment string) string {
	cleaned := strings.ReplaceAll(strings.ToValidUTF8(fragment, ""), "\x00", "")
	text := plainText(cleaned)
	text = strings.ReplaceAll(text, "\x00", "")
	text = strings.ToValidUTF8(text, "")
	return strings.Join(strings.Fields(text), " ")
}

func Names() []string {
	names := make([]string, 0, len(vocabulary)+len(profileOnly))
	for _, item := range vocabulary {
		names = append(names, item.canonical)
	}
	names = append(names, profileOnly...)
	sort.Slice(names, func(i, j int) bool {
		left, right := strings.ToLower(names[i]), strings.ToLower(names[j])
		if left == right {
			return names[i] < names[j]
		}
		return left < right
	})
	return names
}
