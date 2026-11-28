package resolve

import (
	"fmt"
	"regexp"
	"strings"
)

// MatchGlob reports whether a collection-relative path matches a Format 1.0
// path-glob pattern: `*` and `?` do not cross `/`, bracket classes match one
// non-`/` character, `**` matches zero or more characters including `/`, and
// every other character matches itself. Matching is case-sensitive.
func MatchGlob(pattern, path string) (bool, error) {
	if err := validPattern(pattern); err != nil {
		return false, err
	}
	re, err := globRegexp(pattern)
	if err != nil {
		return false, err
	}
	return re.MatchString(path), nil
}

func validPattern(pattern string) error {
	if pattern == "" {
		return fmt.Errorf("empty glob pattern")
	}
	if strings.HasPrefix(pattern, "/") {
		return fmt.Errorf("glob pattern %q must not begin with /", pattern)
	}
	for _, segment := range strings.Split(pattern, "/") {
		if segment == ".." {
			return fmt.Errorf("glob pattern %q must not contain a .. segment", pattern)
		}
	}
	return nil
}

func globRegexp(pattern string) (*regexp.Regexp, error) {
	var b strings.Builder
	b.WriteString(`^`)
	for i := 0; i < len(pattern); i++ {
		c := pattern[i]
		switch c {
		case '*':
			if i+1 < len(pattern) && pattern[i+1] == '*' {
				b.WriteString(`.*`)
				i++
			} else {
				b.WriteString(`[^/]*`)
			}
		case '?':
			b.WriteString(`[^/]`)
		case '[':
			end := strings.IndexByte(pattern[i+1:], ']')
			if end < 0 {
				return nil, fmt.Errorf("unclosed bracket class in glob pattern %q", pattern)
			}
			class := pattern[i+1 : i+1+end]
			class = strings.TrimPrefix(class, "!")
			if class == "" {
				return nil, fmt.Errorf("empty bracket class in glob pattern %q", pattern)
			}
			b.WriteString("[")
			if strings.HasPrefix(pattern[i+1:], "!") {
				b.WriteString("^")
			}
			b.WriteString(regexp.QuoteMeta(strings.ReplaceAll(class, `\`, ``)))
			b.WriteString("]")
			i += end + 1
		default:
			b.WriteString(regexp.QuoteMeta(string(c)))
		}
	}
	b.WriteString(`$`)
	return regexp.Compile(b.String())
}
