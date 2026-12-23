package closures

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var header = []string{"company_id", "company_name", "business_id", "closed_on", "evidence"}

var businessIDPattern = regexp.MustCompile(`^\d{7}-\d$`)

const closedOnLayout = "2006-01-02"

type Closure struct {
	BusinessID string
	ClosedOn   time.Time
}

func Load(path string) (map[string]Closure, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open closures file: %w", err)
	}
	defer func() { _ = file.Close() }()

	reader := csv.NewReader(file)
	first, err := reader.Read()
	if err != nil {
		return nil, fmt.Errorf("%s line 1: read header: %w", path, err)
	}
	if !sameFields(first, header) {
		return nil, fmt.Errorf("%s line 1: header must be %s", path, strings.Join(header, ","))
	}

	closures := make(map[string]Closure)
	for {
		record, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		line, _ := reader.FieldPos(0)
		if len(record) != len(header) {
			return nil, fmt.Errorf("%s line %d: got %d fields, want %d", path, line, len(record), len(header))
		}

		key := record[0]
		if !validKey(key) {
			return nil, fmt.Errorf("%s line %d: company_id %q is not an integer or a thehub:<slug> key", path, line, key)
		}
		if _, exists := closures[key]; exists {
			return nil, fmt.Errorf("%s line %d: duplicate company_id %s", path, line, key)
		}

		businessID := strings.TrimSpace(record[2])
		if !businessIDPattern.MatchString(businessID) {
			return nil, fmt.Errorf("%s line %d: business_id %q is not a Finnish business ID", path, line, businessID)
		}
		closedOn, err := time.Parse(closedOnLayout, strings.TrimSpace(record[3]))
		if err != nil {
			return nil, fmt.Errorf("%s line %d: closed_on %q is not a YYYY-MM-DD date", path, line, record[3])
		}
		if strings.TrimSpace(record[4]) == "" {
			return nil, fmt.Errorf("%s line %d: evidence is empty", path, line)
		}

		closures[key] = Closure{BusinessID: businessID, ClosedOn: closedOn}
	}

	return closures, nil
}

func validKey(key string) bool {
	if slug, isHub := strings.CutPrefix(key, "thehub:"); isHub {
		return slug != ""
	}
	_, err := strconv.ParseInt(key, 10, 64)
	return err == nil
}

func sameFields(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range want {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}
