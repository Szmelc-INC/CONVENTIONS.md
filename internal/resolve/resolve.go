// Package resolve implements the `conventions resolve` workspace resolver:
// it scans a workspace, matches rule scope globs against the scanned paths,
// expands transitive `requires` prerequisites in load order, and reports the
// selection as paths, JSON, or a Markdown bundle.
package resolve

import (
	"bufio"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Szmelc-INC/CONVENTIONS.md/internal/catalog"
)

const defaultLimit = 20000

// DefaultIgnoreDirs are pruned during the workspace scan.
var DefaultIgnoreDirs = []string{
	".git", "node_modules", "vendor", "target", "dist", "build", ".venv", "venv", "__pycache__",
}

type Options struct {
	Includes   []string // rule IDs forced into the selection
	Excludes   []string // rule IDs removed from the selection
	IgnoreFile string   // one glob pattern per line; `#` starts a comment
	Limit      int      // maximum scanned files; <= 0 uses the default
}

type Selected struct {
	Path   string `json:"path"`
	ID     string `json:"id"`
	Title  string `json:"title"`
	Reason string `json:"reason"`
}

type Result struct {
	Workspace string     `json:"workspace"`
	Scanned   int        `json:"scanned"`
	Truncated bool       `json:"truncated"`
	Selected  []Selected `json:"selected"`
}

// Run resolves the workspace against the collection rules.
func Run(rules []catalog.Rule, workspace string, opt Options) (Result, error) {
	result := Result{Workspace: workspace}
	info, err := os.Stat(workspace)
	if err != nil {
		return result, fmt.Errorf("workspace: %w", err)
	}
	if !info.IsDir() {
		return result, fmt.Errorf("workspace is not a directory: %s", workspace)
	}
	ignores, err := ignorePatterns(opt.IgnoreFile)
	if err != nil {
		return result, err
	}
	limit := opt.Limit
	if limit <= 0 {
		limit = defaultLimit
	}
	paths, truncated, err := scan(workspace, ignores, limit)
	result.Scanned = len(paths)
	result.Truncated = truncated
	if err != nil {
		return result, err
	}

	byID := make(map[string]catalog.Rule, len(rules))
	for _, rule := range rules {
		if rule.ID != "" {
			byID[rule.ID] = rule
		}
	}
	for _, id := range opt.Includes {
		if _, ok := byID[id]; !ok {
			return result, fmt.Errorf("include: unknown rule id %q", id)
		}
	}
	excluded := make(map[string]bool, len(opt.Excludes))
	for _, id := range opt.Excludes {
		if _, ok := byID[id]; !ok {
			return result, fmt.Errorf("exclude: unknown rule id %q", id)
		}
		excluded[id] = true
	}
	for _, id := range opt.Includes {
		if excluded[id] {
			return result, fmt.Errorf("rule %q is both included and excluded", id)
		}
	}

	selection := make(map[string]Selected)
	for _, rule := range rules {
		if rule.ID == "" || excluded[rule.ID] {
			continue
		}
		for _, pattern := range rule.Scope {
			matched := false
			for _, p := range paths {
				if ok, err := MatchGlob(pattern, p); err == nil && ok {
					matched = true
					break
				}
			}
			if matched {
				selection[rule.ID] = Selected{Path: rule.Path, ID: rule.ID, Title: rule.Title, Reason: "matched " + pattern}
				break
			}
		}
	}
	for _, id := range opt.Includes {
		if _, ok := selection[id]; !ok {
			rule := byID[id]
			selection[id] = Selected{Path: rule.Path, ID: rule.ID, Title: rule.Title, Reason: "included"}
		}
	}

	ordered, err := expand(selection, rules, byID, excluded)
	if err != nil {
		return result, err
	}
	if ordered == nil {
		ordered = []Selected{}
	}
	result.Selected = ordered
	return result, nil
}

// scan walks the workspace and returns the collection-relative file paths.
func scan(workspace string, ignores []string, limit int) ([]string, bool, error) {
	var paths []string
	truncated := false
	err := filepath.WalkDir(workspace, func(p string, d fs.DirEntry, e error) error {
		if e != nil {
			return e
		}
		rel, err := filepath.Rel(workspace, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if p == workspace {
				return nil
			}
			for _, ignored := range DefaultIgnoreDirs {
				if d.Name() == ignored {
					return filepath.SkipDir
				}
			}
			for _, pattern := range ignores {
				if ok, err := MatchGlob(pattern, rel); err == nil && ok {
					return filepath.SkipDir
				}
			}
			return nil
		}
		for _, pattern := range ignores {
			if ok, err := MatchGlob(pattern, rel); err == nil && ok {
				return nil
			}
		}
		if len(paths) >= limit {
			truncated = true
			return fs.SkipAll
		}
		paths = append(paths, rel)
		return nil
	})
	if err != nil && err != fs.SkipAll {
		return paths, truncated, err
	}
	return paths, truncated, nil
}

func ignorePatterns(file string) ([]string, error) {
	if file == "" {
		return nil, nil
	}
	f, err := os.Open(file)
	if err != nil {
		return nil, fmt.Errorf("ignore file: %w", err)
	}
	defer f.Close()
	var patterns []string
	s := bufio.NewScanner(f)
	for s.Scan() {
		line := strings.TrimSpace(s.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if err := validPattern(line); err != nil {
			return nil, fmt.Errorf("ignore file: %w", err)
		}
		patterns = append(patterns, line)
	}
	return patterns, s.Err()
}

// expand orders the selection prerequisites-first with a depth-first walk and
// pulls in transitive `requires` targets.
func expand(selection map[string]Selected, rules []catalog.Rule, byID map[string]catalog.Rule, excluded map[string]bool) ([]Selected, error) {
	state := make(map[string]int) // 1 visiting, 2 done
	var stack []string
	var out []Selected

	var visit func(id string, reason string) error
	visit = func(id string, reason string) error {
		switch state[id] {
		case 1:
			start := len(stack) - 1
			for start >= 0 && stack[start] != id {
				start--
			}
			chain := append(append([]string{}, stack[start:]...), id)
			return fmt.Errorf("requires cycle: %s", strings.Join(chain, " -> "))
		case 2:
			return nil
		}
		rule, ok := byID[id]
		if !ok {
			return fmt.Errorf("requires target %q is not defined by any rule", id)
		}
		if excluded[id] {
			return nil
		}
		if _, selected := selection[id]; !selected {
			selection[id] = Selected{Path: rule.Path, ID: rule.ID, Title: rule.Title, Reason: reason}
		}
		state[id] = 1
		stack = append(stack, id)
		for _, target := range rule.Requires {
			if err := visit(target, "prerequisite of "+id); err != nil {
				return err
			}
		}
		stack = stack[:len(stack)-1]
		state[id] = 2
		out = append(out, selection[id])
		return nil
	}

	ids := make([]string, 0, len(selection))
	for id := range selection {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		if err := visit(id, selection[id].Reason); err != nil {
			return nil, err
		}
	}
	return out, nil
}
