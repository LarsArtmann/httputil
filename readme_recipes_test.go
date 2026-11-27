package httputil

import (
	"go/ast"
	"go/parser"
	"go/scanner"
	"go/token"
	"os"
	"regexp"
	"strings"
	"testing"
)

// recipeExamplePrefix marks the godoc examples the README mirrors verbatim.
const recipeExamplePrefix = "Example_recipes_"

var recipeMirrorMarker = regexp.MustCompile(`<!-- mirrors: (Example_recipes_[A-Za-z0-9]+) -->`)

var recipeFence = regexp.MustCompile("(?s)<!-- mirrors: Example_recipes_[A-Za-z0-9]+ -->\\s*```go\\n(.*?)\n```")

// recipeGoTokens reduces Go source to its token stream, so the README mirror
// is compared on code and comments rather than on indentation.
func recipeGoTokens(t *testing.T, source string) string {
	t.Helper()

	fileSet := token.NewFileSet()
	file := fileSet.AddFile("recipe", -1, len(source))
	var scan scanner.Scanner

	scan.Init(file, []byte(source), nil, scanner.ScanComments)

	var tokens []string

	for {
		position, kind, literal := scan.Scan()
		if kind == token.EOF {
			break
		}

		if kind == token.COMMENT {
			literal = strings.TrimSpace(literal)
		}

		if kind == token.SEMICOLON && literal == "\n" {
			continue
		}

		tokens = append(tokens, literal)

		if kind == token.ILLEGAL {
			t.Fatalf("recipe source has an illegal token at %s: %q", fileSet.Position(position), literal)
		}
	}

	return strings.Join(tokens, "\n")
}

// TestReadme_RecipeBlocksMirrorExamples pins every `Example_recipes_*` body
// in recipes_example_test.go to the README block that follows its marker, so
// the README cannot drift from the code `go test` executes.
func TestReadme_RecipeBlocksMirrorExamples(t *testing.T) {
	t.Parallel()

	examples := recipeExampleBodies(t)
	if len(examples) == 0 {
		t.Fatal("no Example_recipes_* functions found in recipes_example_test.go")
	}

	readme, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatalf("read README.md: %v", err)
	}

	blocks := recipeFence.FindAllStringSubmatch(string(readme), -1)
	mirrored := map[string]string{}
	for _, block := range blocks {
		mirrored[recipeMirrorMarker.FindStringSubmatch(block[0])[1]] = strings.TrimSpace(block[1])
	}

	for name, body := range examples {
		if _, ok := mirrored[name]; !ok {
			t.Errorf("README.md has no `<!-- mirrors: %s -->` block", name)

			continue
		}

		got := recipeGoTokens(t, mirrored[name])
		want := recipeGoTokens(t, body)
		if got != want {
			t.Errorf(
				"README block for %s differs from the example; got %d tokens, want %d",
				name,
				len(strings.Split(got, "\n")),
				len(strings.Split(want, "\n")),
			)
		}
	}

	for name := range mirrored {
		if _, ok := examples[name]; !ok {
			t.Errorf("README.md mirrors %s, which does not exist in recipes_example_test.go", name)
		}
	}
}

// TestReadme_RecipeBlocksDetectDrift proves the mirror comparison is not
// vacuous: a changed token in a block must produce a different token stream.
func TestReadme_RecipeBlocksDetectDrift(t *testing.T) {
	t.Parallel()

	original := "stack.Add(httputil.MiddlewareRecovery, httputil.Recovery(logger))"
	drifted := "stack.Add(httputil.MiddlewareTimeout, httputil.Recovery(logger))"
	reindented := "  stack.Add(httputil.MiddlewareRecovery,\n\t\thttputil.Recovery(logger))"

	if recipeGoTokens(t, original) != recipeGoTokens(t, reindented) {
		t.Error("recipeGoTokens = different for reindented source, want equal")
	}

	if recipeGoTokens(t, original) == recipeGoTokens(t, drifted) {
		t.Error("recipeGoTokens = equal for a changed middleware name, want different")
	}
}

func recipeExampleBodies(t *testing.T) map[string]string {
	t.Helper()

	source, err := os.ReadFile("recipes_example_test.go")
	if err != nil {
		t.Fatalf("read recipes_example_test.go: %v", err)
	}

	file, err := parser.ParseFile(token.NewFileSet(), "recipes_example_test.go", source, 0)
	if err != nil {
		t.Fatalf("parse recipes_example_test.go: %v", err)
	}

	bodies := map[string]string{}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || !strings.HasPrefix(fn.Name.Name, recipeExamplePrefix) || fn.Body == nil {
			continue
		}

		start := fn.Body.Lbrace + 1
		end := fn.Body.Rbrace
		for _, group := range file.Comments {
			if group.Pos() > fn.Body.Lbrace && group.End() < fn.Body.Rbrace &&
				strings.HasPrefix(group.Text(), "Output:") {
				end = group.Pos()
			}
		}

		bodies[fn.Name.Name] = strings.TrimSpace(string(source[start:end]))
	}

	return bodies
}
