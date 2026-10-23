package report

import (
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/dgt-saas/backend/internal/pkg/datascope"
)

func TestCandScope(t *testing.T) {
	scoped := func(o datascope.Owner) context.Context { return datascope.WithOwner(context.Background(), o) }
	cases := []struct {
		name    string
		ctx     context.Context
		kind    scopeKind
		must    []string
		mustNot []string
		args    int
	}{
		{"no scope in the context sees nothing, never everything", context.Background(), scopeEvent, []string{"c.deleted_at IS NULL", "FALSE"}, nil, 0},
		{"no scope, stock", context.Background(), scopeStock, []string{"c.deleted_at IS NULL", "FALSE", "c.candidate_scope"}, nil, 0},
		{"an event figure keeps the talent pool", scoped(datascope.Owner{Mode: datascope.OwnerAll}), scopeEvent, []string{"c.deleted_at IS NULL"}, []string{"candidate_scope", "FALSE", "created_by_user_id"}, 0},
		{"a stock figure leaves it out", scoped(datascope.Owner{Mode: datascope.OwnerAll}), scopeStock, []string{"c.deleted_at IS NULL", "c.candidate_scope"}, []string{"FALSE", "created_by_user_id"}, 0},
		{"own", scoped(datascope.Owner{Mode: datascope.OwnerSelf, UserID: "u1"}), scopeEvent, []string{"c.created_by_user_id = $1"}, []string{"FALSE"}, 1},
		{"department", scoped(datascope.Owner{Mode: datascope.OwnerDepartment, UserID: "u1", DeptIDs: []int{1, 2}}), scopeStock, []string{"c.created_by_user_id = $1", "department_id = ANY($2)"}, []string{"FALSE"}, 2},
		{"an unknown mode sees nothing", scoped(datascope.Owner{Mode: "weird"}), scopeEvent, []string{"FALSE"}, nil, 0},
	}
	for _, c := range cases {
		var a rqArgs
		got := candScope(c.ctx, &a, c.kind)
		for _, m := range c.must {
			if !strings.Contains(got, m) {
				t.Errorf("%s: %q lacks %q", c.name, got, m)
			}
		}
		for _, m := range c.mustNot {
			if strings.Contains(got, m) {
				t.Errorf("%s: %q must not contain %q", c.name, got, m)
			}
		}
		if len(a.vals) != c.args {
			t.Errorf("%s: %d arguments, want %d (values go through placeholders)", c.name, len(a.vals), c.args)
		}
	}
	// the user id never gets into the SQL text
	var a rqArgs
	if got := candScope(scoped(datascope.Owner{Mode: datascope.OwnerSelf, UserID: "x'; DROP TABLE candidates; --"}), &a, scopeEvent); strings.Contains(got, "DROP") {
		t.Errorf("a user id reached the SQL text: %s", got)
	}
}

// Every query that reads candidates, or a table that hangs off them, takes the candidate conditions (the recycle bin,
// the pool and the data scope) from candScope: nothing is read around it, and nothing filters a person's data by
// the author column of the interview or the offer instead of through the candidate (a scope that held for resumes
// and not for what happened to them would show a recruiter the interviews of everybody else's candidates).
func TestEveryCandidateQueryGoesThroughCandScope(t *testing.T) {
	files, _ := filepath.Glob("recruit_*.go")
	checked := 0
	fset := token.NewFileSet()
	reCandidates := regexp.MustCompile(`\bcandidates c\b`)
	reChild := regexp.MustCompile(`\bFROM (interviews|offers|candidate_timeline_events)\s+\w+`)
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, f, nil, parser.ParseComments)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range file.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			var lits []string
			callsScope := false
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				switch x := n.(type) {
				case *ast.BasicLit:
					if x.Kind == token.STRING {
						if s, err := strconv.Unquote(x.Value); err == nil {
							lits = append(lits, s)
						}
					}
				case *ast.CallExpr:
					if id, ok := x.Fun.(*ast.Ident); ok && id.Name == "candScope" {
						callsScope = true
					}
				}
				return true
			})
			text := strings.Join(lits, " ")
			readsCandidates := reCandidates.MatchString(text) || strings.Contains(text, "reachedInterview") // joined by the caller
			readsChildren := reChild.MatchString(text)
			if !readsCandidates && !readsChildren {
				continue
			}
			checked++
			name := f + ":" + fn.Name.Name
			if !callsScope {
				t.Errorf("%s reads candidates (or what hangs off them) without candScope", name)
			}
			if readsChildren && !reCandidates.MatchString(text) {
				t.Errorf("%s reads interviews, offers or time-line events without joining their candidate", name)
			}
			// it says whether its figures are stock or event
			said := false
			if fn.Doc != nil && regexp.MustCompile(`(?i)\b(stock|event)\b`).MatchString(fn.Doc.Text()) {
				said = true
			}
			for _, cg := range file.Comments {
				if cg.Pos() >= fn.Body.Pos() && cg.End() <= fn.Body.End() && regexp.MustCompile(`(?i)\b(stock|event)\b`).MatchString(cg.Text()) {
					said = true
				}
			}
			if !said {
				t.Errorf("%s does not say in a comment whether it is a stock or an event figure", name)
			}
		}
	}
	if checked < 20 {
		t.Fatalf("only %d query functions found: the scan is looking at the wrong files", checked)
	}
}
