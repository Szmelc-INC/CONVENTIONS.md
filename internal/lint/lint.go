package lint

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

var stableIDPattern = regexp.MustCompile(`^[a-z0-9]+([.-][a-z0-9]+)*$`)

type indexDocument struct {
	Entries []struct {
		Path string `json:"path"`
		Kind string `json:"kind"`
		ID   string `json:"id"`
	} `json:"entries"`
}

type ruleIdentity struct {
	id   string
	line int
}

type depEdge struct {
	from     string
	fromPath string
	to       string
	line     int
}

type Finding struct {
	ID      string `json:"ruleId"`
	Message string `json:"message"`
	File    string `json:"file"`
	Line    int    `json:"line"`
}
type Report struct {
	Findings []Finding `json:"findings"`
	Files    int       `json:"files"`
}

func Run(root string) (Report, error) {
	report := Report{}
	identities := make(map[string]ruleIdentity)
	seenIDs := make(map[string]string)
	var requires, links []depEdge
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if d.IsDir() {
			if p != root && (d.Name() == ".git" || d.Name() == "vendor" || d.Name() == "node_modules") {
				return filepath.SkipDir
			}
			return nil
		}
		if filepath.Ext(p) != ".md" {
			return nil
		}
		report.Files++
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		text := string(b)
		rel, _ := filepath.Rel(root, p)
		rel = filepath.ToSlash(rel)
		if !isRuleDocument(rel, text) {
			return nil
		}
		lines := strings.Split(text, "\n")
		docID, docIDLine := frontMatterID(lines)
		if requiresStableID(rel) {
			if docID == "" {
				report.Findings = append(report.Findings, Finding{"CONV005", "Missing stable rule ID", rel, 1})
			} else {
				if !stableIDPattern.MatchString(docID) {
					report.Findings = append(report.Findings, Finding{"CONV006", "Invalid stable rule ID", rel, docIDLine})
				}
				if previous, ok := seenIDs[docID]; ok {
					report.Findings = append(report.Findings, Finding{"CONV007", fmt.Sprintf("Duplicate stable rule ID %q (also used by %s)", docID, previous), rel, docIDLine})
				} else {
					seenIDs[docID] = rel
				}
				identities[rel] = ruleIdentity{id: docID, line: docIDLine}
			}
		}
		if docID != "" {
			targets, _ := frontMatterList(lines, "requires")
			for _, v := range targets {
				requires = append(requires, depEdge{from: docID, fromPath: rel, to: v, line: docIDLine})
			}
			related, _ := frontMatterList(lines, "links")
			for _, v := range related {
				links = append(links, depEdge{from: docID, fromPath: rel, to: v, line: docIDLine})
			}
		}
		titleLine, triggerLine := -1, -1
		front := len(lines) > 0 && strings.TrimSpace(lines[0]) == "---"
		closed := !front
		for i, line := range lines {
			t := strings.TrimSpace(line)
			if front {
				if i > 0 && t == "---" {
					front = false
					closed = true
				}
				continue
			}
			if titleLine < 0 && strings.HasPrefix(t, "# ") {
				titleLine = i
			}
			if triggerLine < 0 && strings.HasPrefix(t, "> Load when: ") {
				triggerLine = i
			}
		}
		if titleLine < 0 {
			report.Findings = append(report.Findings, Finding{"CONV002", "Missing Markdown title", rel, 1})
		}
		if triggerLine < 0 {
			report.Findings = append(report.Findings, Finding{"CONV003", "Missing load trigger", rel, 1})
		} else if titleLine < 0 || triggerLine != titleLine+1 {
			report.Findings = append(report.Findings, Finding{"CONV001", "Load-when line must follow the title", rel, triggerLine + 1})
		}
		if !closed {
			report.Findings = append(report.Findings, Finding{"CONV004", "Unclosed YAML front matter", rel, 1})
		}
		return nil
	})
	if err != nil {
		return report, err
	}
	if err := checkIndexIdentities(root, identities, &report); err != nil {
		return report, err
	}
	checkDependencies(requires, links, seenIDs, &report)
	return report, nil
}

func checkDependencies(requires, links []depEdge, defined map[string]string, report *Report) {
	sortEdges(requires)
	sortEdges(links)
	for _, e := range requires {
		if e.to == e.from {
			report.Findings = append(report.Findings, Finding{"CONV009", fmt.Sprintf("Rule %q requires itself", e.from), e.fromPath, e.line})
		} else if _, ok := defined[e.to]; !ok {
			report.Findings = append(report.Findings, Finding{"CONV010", fmt.Sprintf("requires target %q is not defined by any rule", e.to), e.fromPath, e.line})
		}
	}
	for _, e := range links {
		if e.to == e.from {
			report.Findings = append(report.Findings, Finding{"CONV009", fmt.Sprintf("Rule %q links to itself", e.from), e.fromPath, e.line})
		} else if _, ok := defined[e.to]; !ok {
			report.Findings = append(report.Findings, Finding{"CONV012", fmt.Sprintf("links target %q is not defined by any rule", e.to), e.fromPath, e.line})
		}
	}
	checkRequiresCycles(requires, defined, report)
}

func sortEdges(edges []depEdge) {
	sort.Slice(edges, func(i, j int) bool {
		if edges[i].fromPath != edges[j].fromPath {
			return edges[i].fromPath < edges[j].fromPath
		}
		if edges[i].to != edges[j].to {
			return edges[i].to < edges[j].to
		}
		return edges[i].from < edges[j].from
	})
}

func checkRequiresCycles(requires []depEdge, defined map[string]string, report *Report) {
	adjacency := make(map[string][]string)
	nodeLine := make(map[string]depEdge)
	for _, e := range requires {
		if _, ok := defined[e.to]; !ok || e.to == e.from {
			continue
		}
		adjacency[e.from] = append(adjacency[e.from], e.to)
		if _, ok := nodeLine[e.from]; !ok {
			nodeLine[e.from] = e
		}
	}
	for _, targets := range adjacency {
		sort.Strings(targets)
	}
	color := make(map[string]int)
	reported := make(map[string]bool)
	var stack []string
	var visit func(node string)
	visit = func(node string) {
		color[node] = 1
		stack = append(stack, node)
		for _, target := range adjacency[node] {
			switch color[target] {
			case 0:
				visit(target)
			case 1:
				start := len(stack) - 1
				for start >= 0 && stack[start] != target {
					start--
				}
				if start < 0 {
					continue
				}
				chain := append(append([]string{}, stack[start:]...), target)
				key := strings.Join(chain, " -> ")
				if !reported[key] {
					reported[key] = true
					e := nodeLine[node]
					report.Findings = append(report.Findings, Finding{"CONV011", "Requires cycle: " + strings.Join(chain, " -> "), e.fromPath, e.line})
				}
			}
		}
		stack = stack[:len(stack)-1]
		color[node] = 2
	}
	for _, node := range sortedKeys(adjacency) {
		if color[node] == 0 {
			visit(node)
		}
	}
}

func sortedKeys(m map[string][]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func frontMatterList(lines []string, key string) ([]string, int) {
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return nil, 0
	}
	prefix := key + ":"
	flow := regexp.MustCompile(`^` + regexp.QuoteMeta(prefix) + `\s*\[(.*)\]\s*$`)
	scalar := regexp.MustCompile(`^` + regexp.QuoteMeta(prefix) + `\s*(\S.*)$`)
	item := regexp.MustCompile(`^[ \t]*-[ \t]*(.*?)\s*$`)
	for i := 1; i < len(lines); i++ {
		t := strings.TrimSpace(lines[i])
		if t == "---" {
			break
		}
		if strings.HasPrefix(t, prefix) {
			if m := flow.FindStringSubmatch(t); m != nil {
				return splitFlow(m[1]), i + 1
			}
			if m := scalar.FindStringSubmatch(t); m != nil {
				return []string{unquote(m[1])}, i + 1
			}
			var values []string
			for j := i + 1; j < len(lines); j++ {
				inner := strings.TrimSpace(lines[j])
				if inner == "---" {
					break
				}
				if inner == "" {
					continue
				}
				m := item.FindStringSubmatch(lines[j])
				if m == nil {
					break
				}
				if v := unquote(m[1]); v != "" {
					values = append(values, v)
				}
			}
			return values, i + 1
		}
	}
	return nil, 0
}

func splitFlow(s string) []string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if v := unquote(p); v != "" {
			out = append(out, v)
		}
	}
	return out
}

func unquote(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && ((s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'')) {
		return s[1 : len(s)-1]
	}
	return s
}

func requiresStableID(path string) bool {
	coreDocument := false
	for _, prefix := range []string{"CONVENTIONS/", "AGENTS/", "HUMANS/", "CONTRIBUTING/", "META/", "TEMPLATES/"} {
		if strings.HasPrefix(path, prefix) {
			coreDocument = true
			break
		}
	}
	if !coreDocument {
		return false
	}
	if filepath.Base(path) == "README.md" {
		return false
	}
	for _, prefix := range []string{
		"AGENTS/adapters/", "AGENTS/global/", "AGENTS/skills/", "TEMPLATES/",
		"META/tools/", "META/schema/", "META/compat/", "META/assets/", "CONVENTIONS/LEGACY/",
	} {
		if strings.HasPrefix(path, prefix) {
			return false
		}
	}
	return true
}

func frontMatterID(lines []string) (string, int) {
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return "", 1
	}
	for i := 1; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		if line == "---" {
			break
		}
		if strings.HasPrefix(line, "id:") {
			return strings.TrimSpace(strings.TrimPrefix(line, "id:")), i + 1
		}
	}
	return "", 1
}

func checkIndexIdentities(root string, identities map[string]ruleIdentity, report *Report) error {
	path := filepath.Join(root, "index.json")
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	var index indexDocument
	if err := json.Unmarshal(b, &index); err != nil {
		return fmt.Errorf("parse index.json: %w", err)
	}
	indexed := make(map[string]string)
	for _, entry := range index.Entries {
		if entry.Kind == "rule" {
			indexed[entry.Path] = entry.ID
		}
	}
	for path, identity := range identities {
		if strings.HasPrefix(path, "AGENTS/modes/") {
			continue
		}
		indexedID, ok := indexed[path]
		if !ok || indexedID != identity.id {
			report.Findings = append(report.Findings, Finding{"CONV008", fmt.Sprintf("index.json ID %q does not match source ID %q", indexedID, identity.id), path, identity.line})
		}
	}
	return nil
}

func isRuleDocument(path, text string) bool {
	if strings.HasPrefix(path, "CONVENTIONS/LEGACY/") {
		return false
	}
	if strings.Contains(path, "/tests/invalid/") || strings.Contains(path, "/fixtures/invalid/") {
		return false
	}
	if strings.HasPrefix(text, "---\n") && strings.Contains(text, "\nid:") {
		return true
	}
	for _, prefix := range []string{"CONVENTIONS/", "HUMANS/", "CONTRIBUTING/", "AGENTS/PROMPT/", "AGENTS/RULES/", "AGENTS/modes/"} {
		if strings.HasPrefix(path, prefix) && path != prefix+"README.md" {
			return true
		}
	}
	if path == "CONVENTIONS/README.md" || path == "HUMANS/README.md" || path == "CONTRIBUTING/README.md" {
		return true
	}
	return false
}
func SARIF(r Report) []byte {
	type loc struct {
		Physical struct {
			ArtifactLocation struct {
				URI string `json:"uri"`
			} `json:"artifactLocation"`
			Region struct {
				StartLine int `json:"startLine"`
			} `json:"region"`
		} `json:"physicalLocation"`
	}
	type result struct {
		RuleID  string `json:"ruleId"`
		Level   string `json:"level"`
		Message struct {
			Text string `json:"text"`
		} `json:"message"`
		Locations []loc `json:"locations"`
	}
	results := make([]result, 0, len(r.Findings))
	for _, f := range r.Findings {
		x := result{RuleID: f.ID, Level: "error", Locations: []loc{{}}}
		x.Message.Text = f.Message
		x.Locations[0].Physical.ArtifactLocation.URI = f.File
		x.Locations[0].Physical.Region.StartLine = f.Line
		results = append(results, x)
	}
	payload := map[string]any{"$schema": "https://json.schemastore.org/sarif-2.1.0.json", "version": "2.1.0", "runs": []any{map[string]any{"tool": map[string]any{"driver": map[string]any{"name": "conventions", "informationUri": "https://github.com/Szmelc-INC/CONVENTIONS.md"}}, "results": results}}}
	b, e := json.MarshalIndent(payload, "", "  ")
	if e != nil {
		return []byte(fmt.Sprint(e))
	}
	return append(b, '\n')
}
