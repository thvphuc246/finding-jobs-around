package skills

import (
	"reflect"
	"testing"
)

func TestExtract(t *testing.T) {
	tests := []struct {
		name        string
		title       string
		description string
		want        []string
	}{
		{name: "canonical name", title: "Java Developer", want: []string{"Java"}},
		{name: "ReactJS alias", title: "ReactJS Developer", want: []string{"React"}},
		{name: "ASP.NET alias", title: "ASP.NET Developer", want: []string{".NET"}},
		{
			name:        "Finnish endings",
			title:       "Developer",
			description: "Javaa ja Pythonilla, kokemusta AWS:ssä ja Kubernetesiä",
			want:        []string{"AWS", "Java", "Kubernetes", "Python"},
		},
		{name: "JavaScript does not give Java", title: "JavaScript Developer", want: []string{"JavaScript"}},
		{name: "PostgreSQL does not give SQL", title: "PostgreSQL Developer", want: []string{"PostgreSQL"}},
		{name: "C and C++", title: "C/C++ Developer", want: []string{"C", "C++"}},
		{name: "C-level", title: "C-level experience", want: []string{}},
		{name: "C1 English", title: "C1 English", want: []string{}},
		{name: "Golang", title: "Golang Developer", want: []string{"Go"}},
		{name: "Go developer", title: "Go developer", want: []string{"Go"}},
		{name: "Go-to-market", title: "Go-to-market", want: []string{}},
		{name: "go live", title: "go live", want: []string{}},
		{name: "express your ideas", title: "express your ideas", want: []string{}},
		{name: "spring 2027", title: "spring 2027", want: []string{}},
		{name: "swift onboarding", title: "swift onboarding", want: []string{}},
		{
			name:        "HTML list",
			title:       "Developer",
			description: "<ul><li>Java</li><li>AWS</li></ul>",
			want:        []string{"AWS", "Java"},
		},
		{
			name:        "HTML entities",
			title:       "Developer",
			description: "&nbsp;Docker&amp;Kubernetes",
			want:        []string{"Docker", "Kubernetes"},
		},
		{name: "Sales Manager", title: "Sales Manager", description: "<p>AWS</p>", want: []string{}},
		{name: "Myyntipäällikkö", title: "Myyntipäällikkö", description: "<p>AWS</p>", want: []string{}},
		{name: "Product Owner", title: "Product Owner", description: "<p>AWS</p>", want: []string{}},
		{name: "HR Partner", title: "HR Partner", description: "<p>AWS</p>", want: []string{}},
		{
			name:        "Markkinointipäällikkö",
			title:       "Markkinointipäällikkö",
			description: "<p>AWS</p>",
			want:        []string{},
		},
		{name: "Salesforce Developer", title: "Salesforce Developer", want: []string{"Salesforce"}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := Extract(test.title, test.description)
			if got == nil {
				t.Fatal("Extract returned nil")
			}
			if !reflect.DeepEqual(got, test.want) {
				t.Errorf("Extract(%q, %q) = %v, want %v", test.title, test.description, got, test.want)
			}
		})
	}
}
