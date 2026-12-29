package yamlparser

import (
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/xaaha/hulak/pkg/utils"
)

var (
	pathVarPattern = regexp.MustCompile(`\{([A-Za-z0-9_.-]+)\}`)
	pathVarName    = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)
)

// IsPathVarName reports whether name can be written as {name} in a url.
func IsPathVarName(name string) bool {
	return pathVarName.MatchString(name)
}

func hasMapURL(data map[string]any) bool {
	for key, val := range data {
		switch strings.ToLower(key) {
		case "url", "access_token_url":
			if _, ok := val.(map[string]any); ok {
				return true
			}
		case "auth":
			if auth, ok := val.(map[string]any); ok && hasMapURL(auth) {
				return true
			}
		}
	}
	return false
}

func applyURLPath(urlPath map[string]string, filePath string, urls ...*URL) error {
	if len(urlPath) == 0 {
		return nil
	}

	values := make(map[string]string, len(urlPath))
	for key, val := range urlPath {
		if utils.ContainsFileRef(val) {
			return fmt.Errorf("urlpath %q cannot use attachFile", key)
		}
		if val == "" {
			return fmt.Errorf("urlpath %q is empty in '%s': give it a value, or check that its template resolves", key, filePath)
		}
		values[strings.ToLower(key)] = val
	}

	used := make(map[string]bool, len(values))
	var missing []string
	for _, target := range urls {
		raw := string(*target)
		head, rest := raw, ""
		if i := strings.IndexAny(raw, "?#"); i >= 0 {
			head, rest = raw[:i], raw[i:]
		}
		head = pathVarPattern.ReplaceAllStringFunc(head, func(match string) string {
			name := strings.ToLower(match[1 : len(match)-1])
			val, ok := values[name]
			if !ok {
				missing = append(missing, match)
				return match
			}
			used[name] = true
			return url.PathEscape(val)
		})
		*target = URL(head + rest)
	}

	if len(missing) > 0 {
		return fmt.Errorf("url placeholder %s has no value under urlpath in '%s'", strings.Join(missing, ", "), filePath)
	}
	var unused []string
	for name := range values {
		if !used[name] {
			unused = append(unused, fmt.Sprintf("%q has no {%s}", name, name))
		}
	}
	if len(unused) > 0 {
		slices.Sort(unused)
		return fmt.Errorf("urlpath key %s in the url in '%s'", strings.Join(unused, ", "), filePath)
	}
	return nil
}
