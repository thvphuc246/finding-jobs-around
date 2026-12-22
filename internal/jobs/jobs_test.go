package jobs

import (
	"reflect"
	"testing"
)

func TestAssign(t *testing.T) {
	locations := []Location{
		{ID: 1, Kind: "head_office", City: "HELSINKI"},
		{ID: 2, Kind: "branch", City: "TURKU"},
		{ID: 3, Kind: "branch", City: "ESPOO"},
	}

	tests := []struct {
		name   string
		places []Place
		want   []int64
	}{
		{
			name:   "one city against an upper-case location",
			places: []Place{{City: "Helsinki", Country: "Finland"}},
			want:   []int64{1},
		},
		{
			name:   "several cities match several offices",
			places: []Place{{City: "Helsinki", Country: "Finland"}, {City: "Turku", Country: "Finland"}, {City: "Oulu", Country: "Finland"}},
			want:   []int64{1, 2},
		},
		{
			name:   "city comparison ignores case and spaces",
			places: []Place{{City: "  helsinki ", Country: "Finland"}},
			want:   []int64{1},
		},
		{
			name:   "no city match falls back to the head office",
			places: []Place{{City: "Oulu", Country: "Finland"}},
			want:   []int64{1},
		},
		{
			name:   "no places falls back to the head office",
			places: nil,
			want:   []int64{1},
		},
		{
			name:   "Suomi counts as Finland",
			places: []Place{{City: "Oulu", Country: "Suomi"}},
			want:   []int64{1},
		},
		{
			name:   "all places abroad assign nothing",
			places: []Place{{City: "Stockholm", Country: "Sweden"}},
			want:   nil,
		},
		{
			name:   "one Finnish place keeps the head office fallback",
			places: []Place{{City: "Stockholm", Country: "Sweden"}, {City: "Oulu", Country: "Finland"}},
			want:   []int64{1},
		},
		{
			name:   "unknown country keeps the head office fallback",
			places: []Place{{City: "Stockholm", Country: ""}},
			want:   []int64{1},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := Assign(Job{Places: test.places}, locations)
			if len(got) != len(test.want) {
				t.Fatalf("got %v, want %v", got, test.want)
			}
			for i := range test.want {
				if got[i] != test.want[i] {
					t.Fatalf("got %v, want %v", got, test.want)
				}
			}
		})
	}
}

func TestAssignWithoutHeadOffice(t *testing.T) {
	locations := []Location{{ID: 2, Kind: "branch", City: "TURKU"}}
	if got := Assign(Job{Places: []Place{{City: "Oulu", Country: "Finland"}}}, locations); len(got) != 0 {
		t.Fatalf("got %v, want no locations", got)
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

func TestPlacesFromText(t *testing.T) {
	tests := []struct {
		name  string
		texts []string
		want  []Place
	}{
		{
			name:  "Finnish city becomes a Finnish place",
			texts: []string{"Helsinki, Uusimaa, Finland"},
			want:  []Place{{City: "Helsinki", Country: "Finland"}},
		},
		{
			name:  "country-only text becomes Finland without a city",
			texts: []string{"Remote Finland"},
			want:  []Place{{Country: "Finland"}},
		},
		{
			name:  "suomi and finland mix with foreign country",
			texts: []string{"Finland - Tampere", "Germany - Essen"},
			want:  []Place{{City: "Tampere", Country: "Finland"}, {Country: "Germany - Essen"}},
		},
		{
			name:  "semicolons and pipes split places",
			texts: []string{"Espoo; Turku|Stockholm"},
			want:  []Place{{City: "Espoo", Country: "Finland"}, {City: "Turku", Country: "Finland"}, {Country: "Stockholm"}},
		},
		{
			name:  "duplicates are dropped",
			texts: []string{"Espoo Hybrid", "espoo", "Sverige", "Sverige"},
			want:  []Place{{City: "Espoo", Country: "Finland"}, {Country: "Sverige"}},
		},
		{
			name:  "empty texts add nothing",
			texts: []string{"", "   ", " ; | "},
			want:  []Place{},
		},
		{
			name:  "cities use their canonical spelling",
			texts: []string{"hämeenlinna"},
			want:  []Place{{City: "Hämeenlinna", Country: "Finland"}},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := PlacesFromText(test.texts...)
			if !reflect.DeepEqual(got, test.want) {
				t.Fatalf("PlacesFromText(%v) = %+v, want %+v", test.texts, got, test.want)
			}
		})
	}
}

func TestRemoteStatus(t *testing.T) {
	tests := []struct {
		remote bool
		hybrid bool
		want   string
	}{
		{remote: false, hybrid: false, want: "none"},
		{remote: true, hybrid: false, want: "remote"},
		{remote: false, hybrid: true, want: "hybrid"},
		{remote: true, hybrid: true, want: "remote"},
	}
	for _, test := range tests {
		if got := RemoteStatus(test.remote, test.hybrid); got != test.want {
			t.Errorf("RemoteStatus(%v, %v) = %q, want %q", test.remote, test.hybrid, got, test.want)
		}
	}
}
