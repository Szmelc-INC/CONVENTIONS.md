// Package frontmatter parses list-valued keys from Conventions Format 1.1
// rule front matter. The format restricts front matter to a flat YAML mapping
// with string and string-list values, so this parser accepts the three
// documented shapes: a flow list `key: [a, b]`, a block sequence, and the
// single-scalar shorthand `key: a.b`.
package frontmatter

import (
	"regexp"
	"strings"
)

// List returns the string values of <key> in the given front matter lines, or
// nil when the key is absent. Lines are raw file lines; the front matter block
// is delimited by lines containing exactly `---`.
func List(lines []string, key string) []string {
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return nil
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
		if !strings.HasPrefix(t, prefix) {
			continue
		}
		if m := flow.FindStringSubmatch(t); m != nil {
			return splitFlow(m[1])
		}
		if m := scalar.FindStringSubmatch(t); m != nil {
			return []string{unquote(m[1])}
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
		return values
	}
	return nil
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
