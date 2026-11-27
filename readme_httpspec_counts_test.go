package httputil_test

import (
	"os"
	"regexp"
	"strconv"
	"testing"

	"github.com/larsartmann/httputil/httpspec"
)

// readmePackRowPattern captures the spec count cell of a pack row.
var readmePackRowPattern = regexp.MustCompile("(?m)^\\| `([A-Za-z]+Specs\\(\\))`\\s*\\|\\s*(\\d+)\\s*\\|")

// TestReadme_HttpspecPackCountsMatchSource pins the pack table in the README
// to the number of specs each pack function returns today.
func TestReadme_HttpspecPackCountsMatchSource(t *testing.T) {
	t.Parallel()

	packs := map[string]int{
		"CORSSpecs()":           len(httpspec.CORSSpecs()),
		"RateLimitSpecs()":      len(httpspec.RateLimitSpecs()),
		"PrivateNetworkSpecs()": len(httpspec.PrivateNetworkSpecs()),
		"LanguageSpecs()":       len(httpspec.LanguageSpecs()),
		"TracingSpecs()":        len(httpspec.TracingSpecs()),
	}

	readme, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatalf("read README.md: %v", err)
	}

	rows := readmePackRowPattern.FindAllStringSubmatch(string(readme), -1)
	if len(rows) != len(packs) {
		t.Fatalf("README lists %d pack rows, want %d", len(rows), len(packs))
	}

	for _, row := range rows {
		documented, err := strconv.Atoi(row[2])
		if err != nil {
			t.Fatalf("parse %s count %q: %v", row[1], row[2], err)
		}

		if documented != packs[row[1]] {
			t.Errorf("README says %s has %d specs, source returns %d", row[1], documented, packs[row[1]])
		}
	}
}
