package resolve

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Szmelc-INC/CONVENTIONS.md/internal/catalog"
)

func TestMatchGlob(t *testing.T) {
	cases := []struct {
		pattern, path string
		want          bool
		wantErr       bool
	}{
		{"*.go", "main.go", true, false},
		{"*.go", "cmd/main.go", false, false},
		{"src/*.go", "src/main.go", true, false},
		{"src/**", "src/a/b.go", true, false},
		{"src/**/x.go", "src/a/x.go", true, false},
		{"src/**/x.go", "src/x.go", false, false},
		{"?at", "cat", true, false},
		{"?at", "at", false, false},
		{"[a-c]at", "bat", true, false},
		{"[!a-c]at", "bat", false, false},
		{"[!a-c]at", "fat", true, false},
		{"/abs", "abs", false, true},
		{"a/../b", "b", false, true},
		{"[unclosed", "x", false, true},
		{"[]", "x", false, true},
	}
	for _, c := range cases {
		got, err := MatchGlob(c.pattern, c.path)
		if c.wantErr {
			if err == nil {
				t.Errorf("MatchGlob(%q, %q): expected error", c.pattern, c.path)
			}
			continue
		}
		if err != nil {
			t.Errorf("MatchGlob(%q, %q): %v", c.pattern, c.path, err)
			continue
		}
		if got != c.want {
			t.Errorf("MatchGlob(%q, %q) = %v, want %v", c.pattern, c.path, got, c.want)
		}
	}
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
}

func rule(id, path, scope, requires string) catalog.Rule {
	body := "---\nid: " + id + "\n"
	if scope != "" {
		body += "scope: [" + scope + "]\n"
	}
	if requires != "" {
		body += "requires: [" + requires + "]\n"
	}
	body += "---\n# Rule " + id + "\n> Load when: testing.\n"
	return catalog.Rule{Path: path, ID: id, Title: "Rule " + id, Body: body, Scope: parseList(scope), Requires: parseList(requires)}
}

func parseList(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(s, ",")
}

func TestRunOrdersPrerequisitesFirst(t *testing.T) {
	rules := []catalog.Rule{
		rule("conventions.c", "CONVENTIONS/C.md", "docs/**", "conventions.b"),
		rule("conventions.a", "CONVENTIONS/A.md", "", ""),
		rule("conventions.b", "CONVENTIONS/B.md", "src/**", "conventions.a"),
	}
	root := t.TempDir()
	write(t, filepath.Join(root, "src", "main.go"), "package main\n")
	write(t, filepath.Join(root, "docs", "README.md"), "docs\n")
	r, err := Run(rules, root, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if r.Truncated || r.Scanned != 2 {
		t.Fatalf("unexpected scan: %#v", r)
	}
	var order []string
	for _, s := range r.Selected {
		order = append(order, s.ID)
	}
	want := []string{"conventions.a", "conventions.b", "conventions.c"}
	if strings.Join(order, ",") != strings.Join(want, ",") {
		t.Fatalf("order = %v, want %v (%#v)", order, want, r.Selected)
	}
	if r.Selected[0].Reason != "prerequisite of conventions.b" {
		t.Errorf("reason = %q", r.Selected[0].Reason)
	}
	if r.Selected[1].Reason != "matched src/**" {
		t.Errorf("reason = %q", r.Selected[1].Reason)
	}
}

func TestRunIgnoresAndTruncates(t *testing.T) {
	rules := []catalog.Rule{rule("conventions.a", "CONVENTIONS/A.md", "**", "")}
	root := t.TempDir()
	write(t, filepath.Join(root, "keep.go"), "x")
	write(t, filepath.Join(root, "drop.go"), "x")
	write(t, filepath.Join(root, "node_modules", "dep", "x.go"), "x")
	ign := filepath.Join(t.TempDir(), "ignore.conf")
	write(t, ign, "# comment\nkeep.go\n")
	r, err := Run(rules, root, Options{IgnoreFile: ign})
	if err != nil {
		t.Fatal(err)
	}
	if r.Scanned != 1 || r.Truncated {
		t.Fatalf("expected only drop.go scanned (node_modules pruned), got %#v", r)
	}
	if len(r.Selected) != 1 || r.Selected[0].Reason != "matched **" {
		t.Fatalf("expected one selection, got %#v", r.Selected)
	}
	r, err = Run(rules, root, Options{Limit: 1})
	if err != nil {
		t.Fatal(err)
	}
	if !r.Truncated || r.Scanned != 1 {
		t.Fatalf("expected truncated scan, got %#v", r)
	}
	if len(r.Selected) != 1 || r.Selected[0].Path != "CONVENTIONS/A.md" {
		t.Fatalf("expected one selection, got %#v", r.Selected)
	}
}

func TestRunIncludesExcludesAndCycle(t *testing.T) {
	rules := []catalog.Rule{
		rule("conventions.a", "CONVENTIONS/A.md", "", ""),
		rule("conventions.b", "CONVENTIONS/B.md", "", "conventions.c"),
		rule("conventions.c", "CONVENTIONS/C.md", "", "conventions.b"),
	}
	if _, err := Run(rules, t.TempDir(), Options{Includes: []string{"conventions.b"}}); err == nil || !strings.Contains(err.Error(), "requires cycle") {
		t.Fatalf("expected cycle error, got %v", err)
	}
	acyclic := []catalog.Rule{
		rule("conventions.a", "CONVENTIONS/A.md", "", ""),
		rule("conventions.b", "CONVENTIONS/B.md", "", "conventions.a"),
	}
	r, err := Run(acyclic, t.TempDir(), Options{Includes: []string{"conventions.b"}, Excludes: []string{"conventions.a"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Selected) != 1 || r.Selected[0].ID != "conventions.b" {
		t.Fatalf("exclude must remove the rule and its subtree pull, got %#v", r.Selected)
	}
	if _, err := Run(acyclic, t.TempDir(), Options{Includes: []string{"conventions.missing"}}); err == nil {
		t.Fatal("expected unknown include error")
	}
	if _, err := Run(acyclic, t.TempDir(), Options{Excludes: []string{"conventions.missing"}}); err == nil {
		t.Fatal("expected unknown exclude error")
	}
}
