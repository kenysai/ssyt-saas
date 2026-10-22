package recruit

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// sources returns the non-test Go files of this package and, when present, of the report package.
func sources(t *testing.T) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, dir := range []string{".", "../report"} {
		files, _ := filepath.Glob(filepath.Join(dir, "*.go"))
		for _, f := range files {
			if strings.HasSuffix(f, "_test.go") {
				continue
			}
			b, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			out[f] = string(b)
		}
	}
	return out
}

// The pipeline condition is spelled in one place (PipelineOnly), so that no statistic can forget it or spell it
// differently.
func TestPipelineConditionIsSpelledOnlyInScopeGo(t *testing.T) {
	re := regexp.MustCompile(`candidate_scope\s*=\s*'pipeline'`)
	for f, src := range sources(t) {
		if filepath.Base(f) == "scope.go" && filepath.Dir(f) == "." {
			continue
		}
		if re.MatchString(src) {
			t.Errorf("%s spells the pipeline condition itself; use PipelineOnly", f)
		}
	}
}

// site is where something happens in the source: a file of the backend (relative to internal/) and the function
// around it ("" outside any function).
type site struct{ File, Func string }

func (s site) String() string { return s.File + ":" + s.Func + "()" }

// parseBackend parses every non-test Go file under internal/ (this package's grandparent).
func parseBackend(t *testing.T) map[string]*ast.File {
	t.Helper()
	fset := token.NewFileSet()
	files := map[string]*ast.File{}
	err := filepath.WalkDir("../..", func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel("../..", path)
		files[filepath.ToSlash(rel)] = f
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(files) < 20 {
		t.Fatalf("parsed only %d files; the source scan is looking in the wrong place", len(files))
	}
	return files
}

// stringOf evaluates a string expression made of literals joined with "+"; an operand that is not a literal
// (an argument, a function call) becomes "\x00", so that "UPDATE candidates SET "+cols+", current_status = $1"
// reads as one statement. ok is false for an expression that is not a string at all.
func stringOf(e ast.Expr) (string, bool) {
	switch x := e.(type) {
	case *ast.BasicLit:
		if x.Kind != token.STRING {
			return "", false
		}
		v, err := strconv.Unquote(x.Value)
		return v, err == nil
	case *ast.ParenExpr:
		return stringOf(x.X)
	case *ast.BinaryExpr:
		if x.Op != token.ADD {
			return "", false
		}
		l, lok := stringOf(x.X)
		r, rok := stringOf(x.Y)
		if !lok && !rok {
			return "", false
		}
		if !lok {
			l = "\x00"
		}
		if !rok {
			r = "\x00"
		}
		return l + r, true
	}
	return "", false
}

// funcOf names the top-level function declaring the node at pos ("" outside any function).
func funcOf(f *ast.File, pos token.Pos) string {
	for _, d := range f.Decls {
		if fd, ok := d.(*ast.FuncDecl); ok && fd.Pos() <= pos && pos <= fd.End() {
			return fd.Name.Name
		}
	}
	return ""
}

// A statement that updates candidates and assigns current_status anywhere in its SET list (first column or not,
// one line or many).
var statusAssignment = regexp.MustCompile(`(?is)\bUPDATE\s+candidates\b.*?\bSET\b.*?\bcurrent_status\s*=`)

// current_status is written by exactly one statement, Repository.WriteStatus, which only applyStatus calls
// (applyStatusChange, the original entry point, is a wrapper around it); the generic column updater is never handed the status. The scan reads the syntax tree of the whole
// backend (so a statement in another module, or spread over several lines or concatenated strings, counts),
// and asserts where the single site is, not how many statements it has.
func TestStatusHasASingleWritePoint(t *testing.T) {
	files := parseBackend(t)
	writers := map[site]bool{}
	callers := map[site]bool{}
	for name, f := range files {
		ast.Inspect(f, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.BasicLit, *ast.BinaryExpr:
				if v, ok := stringOf(x.(ast.Expr)); ok && statusAssignment.MatchString(v) {
					writers[site{name, funcOf(f, n.Pos())}] = true
				}
			case *ast.CompositeLit: // colVal{"current_status", ...}: the generic updater handed the status
				if id, ok := x.Type.(*ast.Ident); ok && id.Name == "colVal" && len(x.Elts) > 0 {
					if v, ok := stringOf(x.Elts[0]); ok && strings.EqualFold(strings.TrimSpace(v), "current_status") {
						writers[site{name, funcOf(f, n.Pos()) + " (via colVal)"}] = true
					}
				}
			case *ast.CallExpr:
				if sel, ok := x.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "WriteStatus" {
					callers[site{name, funcOf(f, n.Pos())}] = true
				}
			}
			return true
		})
	}
	wantWriter := site{"modules/recruit/candidate_repository.go", "WriteStatus"}
	if len(writers) != 1 || !writers[wantWriter] {
		t.Errorf("only %v may write candidates.current_status, found writes in %v", wantWriter, keys(writers))
	}
	wantCaller := site{"modules/recruit/candidate_service.go", "applyStatus"}
	if len(callers) != 1 || !callers[wantCaller] {
		t.Errorf("only %v may call WriteStatus, found calls in %v", wantCaller, keys(callers))
	}
}

func keys(m map[site]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k.String())
	}
	sort.Strings(out)
	return out
}

// Only the recycle bin purge deletes candidate rows for real.
func TestCandidatesAreOnlyDeletedByPurge(t *testing.T) {
	re := regexp.MustCompile(`(?i)DELETE\s+FROM\s+candidates`)
	n := 0
	for f, src := range sources(t) {
		if filepath.Dir(f) == "." {
			n += len(re.FindAllString(src, -1))
			if re.MatchString(src) && filepath.Base(f) != "candidate_repository.go" {
				t.Errorf("%s deletes candidates", f)
			}
		}
	}
	if n != 1 {
		t.Errorf("want one DELETE FROM candidates (Purge), found %d", n)
	}
}
