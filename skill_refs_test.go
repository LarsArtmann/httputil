package httputil

import (
	"go/ast"
	"go/doc"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// skillPath is the repository-local Crush skill for this library.
const skillPath = ".agents/skills/httputil/SKILL.md"

// skillReadmeLinkPattern captures links of the form README.md#anchor.
var skillReadmeLinkPattern = regexp.MustCompile(`README\.md#([A-Za-z0-9-]+)`)

// skillSymbolPattern captures qualified library identifiers in prose.
var skillSymbolPattern = regexp.MustCompile(`httputil\.([A-Z][A-Za-z0-9]*)`)

// TestSkill_LinksResolveToReadmeHeadings pins every README anchor the skill
// routes to, so the skill cannot point agents at a section that moved.
func TestSkill_LinksResolveToReadmeHeadings(t *testing.T) {
	t.Parallel()

	skill, err := os.ReadFile(skillPath)
	if err != nil {
		t.Fatalf("read %s: %v", skillPath, err)
	}

	readme, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatalf("read README.md: %v", err)
	}

	anchors := readmeAnchors(t, string(readme))
	links := skillReadmeLinkPattern.FindAllStringSubmatch(string(skill), -1)
	if len(links) == 0 {
		t.Fatal("the skill links no README section")
	}

	for _, link := range links {
		if !anchors[link[1]] {
			t.Errorf("skill links README.md#%s, which no heading produces", link[1])
		}
	}
}

// TestSkill_GuideLinksExist pins the relative guide links in the skill.
func TestSkill_GuideLinksExist(t *testing.T) {
	t.Parallel()

	skill, err := os.ReadFile(skillPath)
	if err != nil {
		t.Fatalf("read %s: %v", skillPath, err)
	}

	pattern := regexp.MustCompile(`\]\((\.\./\.\./[^)#]+)\)`)
	for _, link := range pattern.FindAllStringSubmatch(string(skill), -1) {
		resolved := filepath.Join(filepath.Dir(skillPath), link[1])
		if _, err := os.Stat(resolved); err != nil {
			t.Errorf("skill link %q resolves to %s, which does not exist", link[1], resolved)
		}
	}
}

// TestSkill_NamesOnlyExportedSymbols pins that every qualified identifier
// the skill mentions in backticks is an exported root-package identifier
// (`httpspec.Run` is the one subpackage call the skill makes and is not checked).
func TestSkill_NamesOnlyExportedSymbols(t *testing.T) {
	t.Parallel()

	skill, err := os.ReadFile(skillPath)
	if err != nil {
		t.Fatalf("read %s: %v", skillPath, err)
	}

	fileSet := token.NewFileSet()
	parsedFiles := []*ast.File{}
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatalf("glob root package files: %v", err)
	}

	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}

		parsed, err := parser.ParseFile(fileSet, file, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", file, err)
		}

		parsedFiles = append(parsedFiles, parsed)
	}

	packageDoc, err := doc.NewFromFiles(fileSet, parsedFiles, "./", doc.Mode(0))
	if err != nil {
		t.Fatalf("build package doc: %v", err)
	}

	exported := map[string]bool{}
	for _, fn := range packageDoc.Funcs {
		exported[fn.Name] = true
	}

	for _, typ := range packageDoc.Types {
		exported[typ.Name] = true

		for _, spec := range typ.Consts {
			for _, name := range spec.Names {
				exported[name] = true
			}
		}

		for _, spec := range typ.Vars {
			for _, name := range spec.Names {
				exported[name] = true
			}
		}
	}

	for _, spec := range packageDoc.Consts {
		for _, name := range spec.Names {
			exported[name] = true
		}
	}

	for _, spec := range packageDoc.Vars {
		for _, name := range spec.Names {
			exported[name] = true
		}
	}

	for _, symbol := range skillSymbolPattern.FindAllStringSubmatch(string(skill), -1) {
		if !exported[symbol[1]] {
			t.Errorf("skill names `httputil.%s`, which is not exported by the root package", symbol[1])
		}
	}
}

// TestSkill_FrontmatterNamesTheFolder pins the loader's name rule: the
// frontmatter name matches the directory.
func TestSkill_FrontmatterNamesTheFolder(t *testing.T) {
	t.Parallel()

	skill, err := os.ReadFile(skillPath)
	if err != nil {
		t.Fatalf("read %s: %v", skillPath, err)
	}

	if !strings.HasPrefix(string(skill), "---\nname: httputil\n") {
		t.Errorf("skill frontmatter does not start with `name: httputil`")
	}

	description := regexp.MustCompile(`(?s)^---\n.*?description: (.*?)\n(?:user-invocable|license|metadata|allowed-tools|---)`).
		FindStringSubmatch(string(skill))
	if description == nil {
		t.Fatal("no description in the skill frontmatter")
	}

	if len(description[1]) > 1024 {
		t.Errorf("description is %d characters, want 1024 or fewer", len(description[1]))
	}
}
