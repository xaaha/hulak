package yamlparser

import (
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/goccy/go-yaml/ast"
	"github.com/goccy/go-yaml/parser"

	"github.com/xaaha/hulak/pkg/utils"
)

var (
	pathVarPattern  = regexp.MustCompile(`\{([A-Za-z0-9_.-]+)\}`)
	pathVarName     = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)
	templateActions = regexp.MustCompile(`(?s)\{\{.*?\}\}`)
)

// IsPathVarName reports whether name can be written as {name} in a url.
func IsPathVarName(name string) bool {
	return pathVarName.MatchString(name)
}

// urlPathSource is what the file wrote before templates ran: braces from an env value are not placeholders.
type urlPathSource struct {
	placeholders map[string]bool
	keyNames     map[string]string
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

func readURLPathSource(data map[string]any) urlPathSource {
	src := urlPathSource{placeholders: map[string]bool{}, keyNames: map[string]string{}}
	collect := func(val any) {
		raw, ok := val.(string)
		if !ok {
			return
		}
		raw = templateActions.ReplaceAllString(raw, "")
		if i := strings.IndexAny(raw, "?#"); i >= 0 {
			raw = raw[:i]
		}
		for _, match := range pathVarPattern.FindAllStringSubmatch(raw, -1) {
			src.placeholders[strings.ToLower(match[1])] = true
		}
	}
	for key, val := range data {
		switch strings.ToLower(key) {
		case "url":
			collect(val)
		case "auth":
			if auth, ok := val.(map[string]any); ok {
				for authKey, authVal := range auth {
					if strings.EqualFold(authKey, "access_token_url") {
						collect(authVal)
					}
				}
			}
		case "urlpath":
			if values, ok := val.(map[string]any); ok {
				for name := range values {
					src.keyNames[strings.ToLower(name)] = name
				}
			}
		}
	}
	return src
}

// keepScalarText swaps number and boolean values under keys for the text written, so id 0123 is not sent as octal 83.
func keepScalarText(content []byte, data map[string]any, keys ...string) {
	file, err := parser.ParseBytes(content, 0)
	if err != nil {
		return
	}
	for _, doc := range file.Docs {
		for _, top := range mappingValues(doc.Body) {
			name := top.Key.GetToken().Value
			if !slices.ContainsFunc(keys, func(k string) bool { return strings.EqualFold(k, name) }) {
				continue
			}
			target, ok := data[name].(map[string]any)
			if !ok {
				continue
			}
			for _, entry := range mappingValues(top.Value) {
				switch entry.Value.(type) {
				case *ast.IntegerNode, *ast.FloatNode, *ast.BoolNode, *ast.InfinityNode, *ast.NanNode:
					key := entry.Key.GetToken().Value
					if _, exists := target[key]; exists {
						target[key] = entry.Value.GetToken().Value
					}
				}
			}
		}
	}
}

func mappingValues(node ast.Node) []*ast.MappingValueNode {
	switch n := node.(type) {
	case *ast.MappingNode:
		return n.Values
	case *ast.MappingValueNode:
		return []*ast.MappingValueNode{n}
	}
	return nil
}

func applyURLPath(urlPath map[string]string, src urlPathSource, filePath string, urls ...*URL) error {
	if len(urlPath) == 0 {
		return nil
	}

	names := make([]string, 0, len(urlPath))
	values := make(map[string]string, len(urlPath))
	for key, val := range urlPath {
		name := strings.ToLower(key)
		names = append(names, name)
		values[name] = val
	}
	slices.Sort(names)
	asWritten := func(name string) string {
		if written, ok := src.keyNames[name]; ok {
			return written
		}
		return name
	}

	for _, name := range names {
		switch val := values[name]; {
		case utils.ContainsFileRef(val):
			return fmt.Errorf("urlpath %q cannot use attachFile", asWritten(name))
		case val == "":
			return fmt.Errorf("urlpath %q is empty in '%s': give it a value, or check that its template resolves", asWritten(name), filePath)
		case val == "." || val == "..":
			return fmt.Errorf("urlpath %q is %q in '%s': that would change which path the request goes to", asWritten(name), val, filePath)
		}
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
			if !src.placeholders[name] {
				return match
			}
			val, ok := values[name]
			if !ok {
				if !slices.Contains(missing, match) {
					missing = append(missing, match)
				}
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
	for _, name := range names {
		if !used[name] {
			unused = append(unused, fmt.Sprintf("%q has no {%s}", asWritten(name), asWritten(name)))
		}
	}
	if len(unused) > 0 {
		return fmt.Errorf("urlpath key %s in the url in '%s'", strings.Join(unused, ", "), filePath)
	}
	return nil
}
