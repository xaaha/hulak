package utils

import (
	"bytes"
	"fmt"
	"regexp"

	"github.com/goccy/go-yaml/ast"
	"github.com/goccy/go-yaml/parser"
)

// ValidateSingleYAMLDoc returns an error when content holds more than one
// non-empty YAML document, so a leading or trailing `---` stays legal. name
// identifies the content in the error, which also carries the 1-based line the
// second document starts on.
func ValidateSingleYAMLDoc(name string, content []byte) error {
	file, err := parser.ParseBytes(LFLineBreaks(content), 0)
	if err != nil {
		return fmt.Errorf("parsing %s: %w%s", name, err, QuoteURLHint(content))
	}
	seen := false
	for _, doc := range file.Docs {
		if emptyYAMLDoc(doc.Body) {
			continue
		}
		if seen {
			return fmt.Errorf(
				"%s: a request file must be a single YAML document, but a second document starts at line %d",
				name, yamlDocLine(doc),
			)
		}
		seen = true
	}
	return nil
}

// LFLineBreaks keeps go-yaml's line numbers right: it counts a comment ended by CRLF as two lines.
func LFLineBreaks(content []byte) []byte {
	return bytes.ReplaceAll(content, []byte("\r\n"), []byte("\n"))
}

func emptyYAMLDoc(body ast.Node) bool {
	switch node := body.(type) {
	case nil, *ast.DirectiveNode:
		return true
	case *ast.DocumentNode:
		return emptyYAMLDoc(node.Body)
	default:
		return false
	}
}

func yamlDocLine(doc *ast.DocumentNode) int {
	if doc.Start != nil {
		return doc.Start.Position.Line
	}
	return doc.Body.GetToken().Position.Line
}

var unquotedBraceURL = regexp.MustCompile(`(?mi)^(url|[ \t]+access_token_url)[ \t]*:[ \t]*\{`)

// QuoteURLHint returns advice to append to a YAML error when a url value starts with an unquoted brace.
func QuoteURLHint(content []byte) string {
	if unquotedBraceURL.Match(content) {
		return "\nhint: a url that starts with { must be quoted, e.g. url: \"{{.base_url}}/users/{id}\""
	}
	return ""
}
