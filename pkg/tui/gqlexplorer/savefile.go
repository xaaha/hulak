package gqlexplorer

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	yaml "github.com/goccy/go-yaml"
	"github.com/xaaha/hulak/pkg/tui"
	"github.com/xaaha/hulak/pkg/utils"
	"github.com/xaaha/hulak/pkg/yamlparser"
)

func (m *Model) saveQueryAndVariables() tea.Cmd {
	if len(m.filtered) == 0 || m.cursor >= len(m.filtered) {
		return nil
	}
	op := &m.filtered[m.cursor]

	dir := m.responseSaveDir(op.Endpoint)
	if dir == "" {
		return m.enqueueNotification(tui.NotificationError, "Cannot determine save directory")
	}

	query := BuildQueryString(op, m.detailForm)
	if query == "" {
		return m.enqueueNotification(tui.NotificationError, "Empty query")
	}

	var sb strings.Builder
	sb.WriteString(query)

	vars := BuildVariablesString(op, m.detailForm)
	if vars != "" {
		sb.WriteString("\n\n# Variables:\n")
		for line := range strings.SplitSeq(vars, "\n") {
			sb.WriteString("# ")
			sb.WriteString(line)
			sb.WriteString("\n")
		}
	}

	fileName := op.Name + ".gql"
	fullPath := filepath.Join(dir, fileName)

	if err := os.WriteFile(fullPath, []byte(sb.String()), utils.FilePer); err != nil {
		return m.enqueueNotification(tui.NotificationError, "Save failed: "+err.Error())
	}
	return m.enqueueNotification(tui.NotificationInfo, "Saved "+relativePath(fullPath))
}

func (m *Model) createHulakRequestFile() tea.Cmd {
	if len(m.filtered) == 0 || m.cursor >= len(m.filtered) {
		return nil
	}
	op := &m.filtered[m.cursor]

	dir := m.responseSaveDir(op.Endpoint)
	if dir == "" {
		return m.enqueueNotification(tui.NotificationError, "Cannot determine save directory")
	}

	query := BuildQueryString(op, m.detailForm)
	if query == "" {
		return m.enqueueNotification(tui.NotificationError, "Empty query")
	}

	// The request and its query file share one basename so the getFile "*.gql"
	// sibling shorthand in the generated YAML always resolves. If either name is
	// taken, stamp both together to keep the pair matched.
	base := op.Name
	if fileExists(filepath.Join(dir, base+".gql")) ||
		fileExists(filepath.Join(dir, base+".hk.yaml")) {
		base = op.Name + "-" + time.Now().Format("20060102-150405")
	}
	gqlPath := filepath.Join(dir, base+".gql")
	yamlPath := filepath.Join(dir, base+".hk.yaml")

	var raw rawParentFields
	if parent, ok := m.parents[op.Endpoint]; ok && parent.Path != "" {
		if parent.err != nil {
			return m.enqueueNotification(tui.NotificationError, "Save failed: "+parent.err.Error())
		}
		raw = parent.fields
	}

	if err := os.WriteFile(gqlPath, []byte(query), utils.FilePer); err != nil {
		return m.enqueueNotification(tui.NotificationError, "Save .gql failed: "+err.Error())
	}

	yamlContent := buildHkYaml(op, m.detailForm, m.apiInfos, &raw)
	if err := os.WriteFile(yamlPath, []byte(yamlContent), utils.FilePer); err != nil {
		return m.enqueueNotification(tui.NotificationError, "Save failed: "+err.Error())
	}

	return m.enqueueNotification(
		tui.NotificationInfo,
		fmt.Sprintf("Created %s and %s", relativePath(yamlPath), relativePath(gqlPath)),
	)
}

func buildHkYaml(
	op *UnifiedOperation,
	df *DetailForm,
	apiInfos map[string]yamlparser.APIInfo,
	raw *rawParentFields,
) string {
	var sb strings.Builder
	sb.WriteString("---\nmethod: POST\nkind: GraphQL\n")

	url := raw.url
	if url == "" {
		url = op.Endpoint
	}
	fmt.Fprintf(&sb, "url: %q\n", url)

	switch {
	case raw.urlParamsTemplate != "":
		fmt.Fprintf(&sb, "urlparams: %q\n", raw.urlParamsTemplate)
	case len(raw.urlParams) > 0:
		sb.WriteString("urlparams:\n")
		for _, k := range sortedKeys(raw.urlParams) {
			fmt.Fprintf(&sb, "  %q: %q\n", k, raw.urlParams[k])
		}
	}

	switch {
	case raw.urlPathTemplate != "":
		fmt.Fprintf(&sb, "urlpath: %q\n", raw.urlPathTemplate)
	case len(raw.urlPath) > 0:
		sb.WriteString("urlpath:\n")
		for _, k := range sortedKeys(raw.urlPath) {
			fmt.Fprintf(&sb, "  %q: %q\n", k, raw.urlPath[k])
		}
	}

	headers := raw.headers
	if !raw.fromParent {
		if info, ok := apiInfos[op.Endpoint]; ok && len(info.Headers) > 0 {
			headers = info.Headers
		}
	}
	switch {
	case raw.headersTemplate != "":
		fmt.Fprintf(&sb, "headers: %q\n", raw.headersTemplate)
	case len(headers) > 0:
		sb.WriteString("headers:\n")
		for _, k := range sortedKeys(headers) {
			fmt.Fprintf(&sb, "  %q: %q\n", k, headers[k])
		}
	default:
		sb.WriteString("headers:\n  Content-Type: application/json\n")
	}

	sb.WriteString("body:\n  graphql:\n")
	// The generated .gql sits next to this request file with the same basename,
	// so the "*" sibling shorthand keeps the pair rename/move-safe.
	sb.WriteString("    query: '{{getFile \"*.gql\"}}'\n")

	varsMap := BuildVariablesMap(op, df)
	if len(varsMap) > 0 {
		sb.WriteString("    variables:\n")
		for _, arg := range op.Arguments {
			v, ok := varsMap[arg.Name]
			if !ok {
				continue
			}
			fmt.Fprintf(&sb, "      %s: %s\n", arg.Name, yamlScalar(v))
		}
	} else if len(op.Arguments) > 0 {
		sb.WriteString("    variables:\n")
		for _, arg := range op.Arguments {
			fmt.Fprintf(&sb, "      %s: \"\"\n", arg.Name)
		}
	}

	return sb.String()
}

type ParentRequest struct {
	Path   string
	fields rawParentFields
	err    error
}

func LoadParentRequest(path string) ParentRequest {
	fields, err := readRawParentFields(path)
	return ParentRequest{Path: path, fields: fields, err: err}
}

type rawParentFields struct {
	fromParent        bool
	url               string
	headers           map[string]string
	headersTemplate   string
	urlParams         map[string]string
	urlParamsTemplate string
	urlPath           map[string]string
	urlPathTemplate   string
}

func readRawParentFields(filePath string) (rawParentFields, error) {
	content, err := os.ReadFile(filePath)
	if err != nil {
		return rawParentFields{}, err
	}
	content = utils.LFLineBreaks(content)
	if err := utils.ValidateSingleYAMLDoc(filePath, content); err != nil {
		return rawParentFields{}, err
	}

	var data map[string]any
	if err := yaml.Unmarshal(content, &data); err != nil {
		return rawParentFields{}, err
	}
	if data == nil {
		return rawParentFields{}, fmt.Errorf("%s: the first YAML document is empty", filePath)
	}
	yamlparser.KeepScalarText(content, data, "urlparams", "urlpath")

	raw := rawParentFields{fromParent: true}
	for k, v := range data {
		switch strings.ToLower(k) {
		case "url":
			if s, ok := v.(string); ok {
				raw.url = s
			}
		case "headers":
			var err error
			if raw.headers, raw.headersTemplate, err = rawStringMap(v); err != nil {
				return rawParentFields{}, fmt.Errorf("%s: headers %w", filePath, err)
			}
		case "urlparams":
			var err error
			if raw.urlParams, raw.urlParamsTemplate, err = rawStringMap(v); err != nil {
				return rawParentFields{}, fmt.Errorf("%s: urlparams %w", filePath, err)
			}
		case "urlpath":
			var err error
			if raw.urlPath, raw.urlPathTemplate, err = rawStringMap(v); err != nil {
				return rawParentFields{}, fmt.Errorf("%s: urlpath %w", filePath, err)
			}
		}
	}
	if raw.url == "" {
		return rawParentFields{}, fmt.Errorf("%s: url must be a non-empty string", filePath)
	}
	return raw, nil
}

func rawStringMap(v any) (map[string]string, string, error) {
	switch val := v.(type) {
	case nil:
		return nil, "", nil
	case string:
		return nil, val, nil
	case map[string]any:
		out := make(map[string]string, len(val))
		for k, item := range val {
			if item == nil {
				out[k] = ""
				continue
			}
			out[k] = fmt.Sprintf("%v", item)
		}
		return out, "", nil
	default:
		return nil, "", errors.New("must be a mapping or a template string")
	}
}

func yamlScalar(v any) string {
	switch val := v.(type) {
	case string:
		return fmt.Sprintf("%q", val)
	case bool:
		if val {
			return "true"
		}
		return "false"
	case int:
		return fmt.Sprintf("%d", val)
	case float64:
		if val == float64(int(val)) {
			return fmt.Sprintf("%d", int(val))
		}
		return fmt.Sprintf("%g", val)
	case nil:
		return "null"
	default:
		b, err := json.Marshal(val)
		if err != nil {
			return fmt.Sprintf("%v", val)
		}
		return string(b)
	}
}

func relativePath(absPath string) string {
	if wd, err := os.Getwd(); err == nil {
		if rel, err := filepath.Rel(wd, absPath); err == nil {
			return rel
		}
	}
	return absPath
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
