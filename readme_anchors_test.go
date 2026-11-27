package httputil

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// readmeAnchorPattern matches inline links: [text](target).
var readmeLinkPattern = regexp.MustCompile(`\[[^\]]*\]\(([^)\s]+)\)`)

var readmeHeadingPattern = regexp.MustCompile(`(?m)^#{1,6} +(.+?)(?: +#+)?\s*$`)

var readmeFencePattern = regexp.MustCompile("(?s)```.*?```")

var readmeNonSlugPattern = regexp.MustCompile(`[^\p{L}\p{N}_\- ]`)

var readmeTagPattern = regexp.MustCompile("<[^>]*>")

// readmeSlug reproduces the GitHub heading anchor rule: lowercase, tags and
// punctuation removed, spaces turned into hyphens, duplicates numbered.
func readmeSlug(heading string) string {
	heading = strings.ToLower(readmeTagPattern.ReplaceAllString(heading, ""))
	heading = strings.TrimSpace(heading)
	heading = strings.TrimLeft(heading, "# ")
	heading = strings.TrimSpace(heading)
	heading = readmeNonSlugPattern.ReplaceAllString(heading, "")
	heading = strings.ReplaceAll(heading, " ", "-")

	return heading
}

// readmeAnchors returns every anchor a markdown file can be linked by.
func readmeAnchors(t *testing.T, content string) map[string]bool {
	t.Helper()

	body := readmeFencePattern.ReplaceAllString(content, "")
	anchors := map[string]bool{}
	seen := map[string]int{}

	for _, heading := range readmeHeadingPattern.FindAllStringSubmatch(body, -1) {
		slug := readmeSlug(heading[1])
		seen[slug]++
		anchors[slug] = true
		if seen[slug] > 1 {
			anchors[fmt.Sprintf("%s-%d", slug, seen[slug]-1)] = true
		}
	}

	for _, explicit := range regexp.MustCompile(`(?i)(?:id|name)="([^"]+)"`).FindAllStringSubmatch(body, -1) {
		anchors[strings.ToLower(explicit[1])] = true
	}

	return anchors
}

// TestReadme_LinksAndAnchorsResolve pins every relative link in the README
// and the integration guides: the target file exists and the anchor, when
// present, names a heading in it.
func TestReadme_LinksAndAnchorsResolve(t *testing.T) {
	t.Parallel()

	guides, err := filepath.Glob(filepath.Join("docs", "integrations", "*.md"))
	if err != nil {
		t.Fatalf("glob integration guides: %v", err)
	}

	documents := make([]string, 0, len(guides)+1)
	documents = append(documents, "README.md")
	documents = append(documents, guides...)

	cache := map[string]map[string]bool{}

	for _, document := range documents {
		content, err := os.ReadFile(document)
		if err != nil {
			t.Fatalf("read %s: %v", document, err)
		}

		prose := readmeFencePattern.ReplaceAllString(string(content), "")
		for _, link := range readmeLinkPattern.FindAllStringSubmatch(prose, -1) {
			target := strings.TrimSpace(link[1])
			if target == "" || strings.Contains(target, "://") || strings.HasPrefix(target, "mailto:") {
				continue
			}

			file, anchor, _ := strings.Cut(target, "#")
			resolved := filepath.Join(filepath.Dir(document), file)
			if file == "" {
				resolved = document
			}

			if file != "" {
				if _, err := os.Stat(resolved); err != nil {
					t.Errorf("%s: link %q points at a missing file", document, target)

					continue
				}
			}

			if anchor == "" {
				continue
			}

			known, ok := cache[resolved]
			if !ok {
				linked, err := os.ReadFile(resolved)
				if err != nil {
					t.Fatalf("read %s: %v", resolved, err)
				}

				known = readmeAnchors(t, string(linked))
				cache[resolved] = known
			}

			if !known[strings.ToLower(anchor)] {
				t.Errorf("%s: link %q uses an anchor no heading produces", document, target)
			}
		}
	}
}

// TestReadme_AnchorSlugMatchesGitHub pins the slug rule with headings whose
// punctuation the README relies on.
func TestReadme_AnchorSlugMatchesGitHub(t *testing.T) {
	t.Parallel()

	cases := map[string]string{
		"### `CORSConfig` fields":             "corsconfig-fields",
		"### ETag / Conditional Requests":     "etag--conditional-requests",
		"#### Loopback tool, daemon or job":   "loopback-tool-daemon-or-job",
		"## Handling errors from httputil":    "handling-errors-from-httputil",
		"## What's new since your pin":        "whats-new-since-your-pin",
		"## Server-Timing and `ServerTiming`": "server-timing-and-servertiming",
	}

	for heading, want := range cases {
		if got := readmeSlug(heading); got != want {
			t.Errorf("readmeSlug(%q) = %q, want %q", heading, got, want)
		}
	}
}
