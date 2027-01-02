package api

import "testing"

func TestStatus(t *testing.T) {
	tests := []struct {
		name            string
		careersReadable bool
		hasFeed         bool
		jobs            []Job
		want            string
	}{
		{name: "no careers page and no feed", careersReadable: false, hasFeed: false, jobs: nil, want: StatusUnknown},
		{name: "broken careers page and no feed", careersReadable: false, hasFeed: false, jobs: nil, want: StatusUnknown},
		{name: "readable careers page and no feed", careersReadable: true, hasFeed: false, jobs: nil, want: StatusNoOpenings},
		{name: "feed but no jobs here", careersReadable: true, hasFeed: true, jobs: nil, want: StatusNoOpenings},
		{name: "feed with no jobs on a broken careers page", careersReadable: false, hasFeed: true, jobs: nil, want: StatusNoOpenings},
		{name: "hiring", careersReadable: true, hasFeed: true, jobs: []Job{{OpenApplication: false}}, want: StatusHiring},
		{name: "only open application", careersReadable: true, hasFeed: true, jobs: []Job{{OpenApplication: true}}, want: StatusOpenApplicationOnly},
		{name: "hiring among open applications", careersReadable: true, hasFeed: true, jobs: []Job{{OpenApplication: true}, {OpenApplication: false}}, want: StatusHiring},
		{name: "hiring without a feed on a readable careers page", careersReadable: true, hasFeed: false, jobs: []Job{{OpenApplication: false}}, want: StatusHiring},
		{name: "hiring without a feed or readable careers page", careersReadable: false, hasFeed: false, jobs: []Job{{OpenApplication: false}}, want: StatusHiring},
		{name: "only open application without a feed on a readable careers page", careersReadable: true, hasFeed: false, jobs: []Job{{OpenApplication: true}}, want: StatusOpenApplicationOnly},
		{name: "only open application without a feed or readable careers page", careersReadable: false, hasFeed: false, jobs: []Job{{OpenApplication: true}}, want: StatusOpenApplicationOnly},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := Status(test.careersReadable, test.hasFeed, test.jobs); got != test.want {
				t.Errorf("Status(%v, %v, %d jobs) = %q, want %q", test.careersReadable, test.hasFeed, len(test.jobs), got, test.want)
			}
		})
	}
}
