package closures

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLoad(t *testing.T) {
	path := writeFile(t, "company_id,company_name,business_id,closed_on,evidence\n1,Acme Oy,1234567-1,2026-12-01,PRH: ceased\nthehub:iceye,ICEYE,2345678-2,2026-11-15,PRH: bankrupt (KONK)\n")
	closures, err := Load(path)
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	if len(closures) != 2 {
		t.Fatalf("got %d closures, want 2", len(closures))
	}
	acme, ok := closures["1"]
	if !ok {
		t.Fatal("closure for company 1 is missing")
	}
	if acme.BusinessID != "1234567-1" {
		t.Errorf("company 1 business ID is %q, want 1234567-1", acme.BusinessID)
	}
	if !acme.ClosedOn.Equal(time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("company 1 closed on %v, want 2026-12-01", acme.ClosedOn)
	}
	iceye, ok := closures["thehub:iceye"]
	if !ok {
		t.Fatal("closure for thehub:iceye is missing")
	}
	if iceye.BusinessID != "2345678-2" {
		t.Errorf("thehub:iceye business ID is %q, want 2345678-2", iceye.BusinessID)
	}
	if !iceye.ClosedOn.Equal(time.Date(2026, 11, 15, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("thehub:iceye closed on %v, want 2026-11-15", iceye.ClosedOn)
	}
}

func TestLoadRejectsInvalidFile(t *testing.T) {
	tests := []struct {
		name    string
		content string
		line    string
	}{
		{
			name:    "bad header",
			content: "id,name,business_id,closed_on,evidence\n1,Acme Oy,1234567-1,2026-12-01,PRH\n",
			line:    "line 1",
		},
		{
			name:    "bad key",
			content: "company_id,company_name,business_id,closed_on,evidence\nabc,Acme Oy,1234567-1,2026-12-01,PRH\n",
			line:    "line 2",
		},
		{
			name:    "empty thehub slug",
			content: "company_id,company_name,business_id,closed_on,evidence\nthehub:,Acme Oy,1234567-1,2026-12-01,PRH\n",
			line:    "line 2",
		},
		{
			name:    "duplicate key",
			content: "company_id,company_name,business_id,closed_on,evidence\n1,Acme Oy,1234567-1,2026-12-01,PRH\n1,Acme Oy,1234567-1,2026-12-01,PRH\n",
			line:    "line 3",
		},
		{
			name:    "bad business id",
			content: "company_id,company_name,business_id,closed_on,evidence\n1,Acme Oy,123456-1,2026-12-01,PRH\n",
			line:    "line 2",
		},
		{
			name:    "bad date",
			content: "company_id,company_name,business_id,closed_on,evidence\n1,Acme Oy,1234567-1,01.12.2026,PRH\n",
			line:    "line 2",
		},
		{
			name:    "empty evidence",
			content: "company_id,company_name,business_id,closed_on,evidence\n1,Acme Oy,1234567-1,2026-12-01,\n",
			line:    "line 2",
		},
		{
			name:    "wrong field count",
			content: "company_id,company_name,business_id,closed_on,evidence\n1,Acme Oy,1234567-1,2026-12-01\n",
			line:    "line 2",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := Load(writeFile(t, test.content))
			if err == nil {
				t.Fatal("Load accepted an invalid file")
			}
			if !strings.Contains(err.Error(), test.line) {
				t.Fatalf("error %q does not name %s", err, test.line)
			}
		})
	}
}

func writeFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "closed.csv")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write closed.csv: %v", err)
	}
	return path
}
