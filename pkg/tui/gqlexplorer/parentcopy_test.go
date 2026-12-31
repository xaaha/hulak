package gqlexplorer

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/xaaha/hulak/pkg/features/graphql"
	"github.com/xaaha/hulak/pkg/utils"
)

var parentSecrets = map[string]any{
	"base":   "https://api.example.com",
	"key":    "s3cret-key",
	"tenant": "acme",
	"token":  "s3cret-token",
}

func saveInProject(t *testing.T, parent string, files map[string]string) (m *Model, parentPath, savedPath string) {
	t.Helper()
	dir := t.TempDir()
	t.Chdir(dir)
	if err := os.Mkdir(filepath.Join(dir, utils.EnvironmentFolder), utils.DirPer); err != nil {
		t.Fatal(err)
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	parentPath = filepath.Join(dir, "parent.hk.yaml")
	if err := os.WriteFile(parentPath, []byte(parent), 0o600); err != nil {
		t.Fatal(err)
	}
	m = &Model{
		filtered: []UnifiedOperation{{Name: "getUser", Endpoint: "e"}},
		parents:  map[string]ParentRequest{"e": LoadParentRequest(parentPath)},
	}
	m.createHulakRequestFile()
	return m, parentPath, filepath.Join(dir, "getUser.hk.yaml")
}

func runURL(t *testing.T, path string) string {
	t.Helper()
	info, err := graphql.ProcessGraphQLFile(path, parentSecrets)
	if err != nil {
		t.Fatalf("running %s: %v", filepath.Base(path), err)
	}
	return info.URL
}

func readSaved(t *testing.T, m *Model, path string) string {
	t.Helper()
	saved, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("no request file saved: %v (notification %q)", err, m.notification.CopyText())
	}
	return string(saved)
}

func TestCreateHulakRequestFile_277_SavedRequestRunsLikeParent(t *testing.T) {
	tests := []struct {
		name    string
		parent  string
		files   map[string]string
		wantURL string
	}{
		{
			name:    "urlparams mapping",
			parent:  "kind: GraphQL\nurl: \"{{.base}}/gql\"\nurlparams:\n  api_key: \"{{.key}}\"\n  id: 0123\n",
			wantURL: "https://api.example.com/gql?api_key=s3cret-key&id=0123",
		},
		{
			name:    "urlparams template string",
			parent:  "kind: GraphQL\nurl: \"{{.base}}/gql\"\nurlparams: '{{getValueOf \"qp\" \"qp.json\"}}'\n",
			files:   map[string]string{"qp.json": `{"qp": {"api_key": "s3cret-key"}}`},
			wantURL: "https://api.example.com/gql?api_key=s3cret-key",
		},
		{
			name:    "urlpath mapping",
			parent:  "kind: GraphQL\nurl: https://{tenant}.e.com/graphql\nurlpath:\n  tenant: \"{{.tenant}}\"\n",
			wantURL: "https://acme.e.com/graphql",
		},
		{
			name:    "urlpath template string",
			parent:  "kind: GraphQL\nurl: https://{tenant}.e.com/graphql\nurlpath: '{{getValueOf \"p\" \"p.json\"}}'\n",
			files:   map[string]string{"p.json": `{"p": {"tenant": "acme"}}`},
			wantURL: "https://acme.e.com/graphql",
		},
		{
			name:    "urlpath number keeps its text",
			parent:  "kind: GraphQL\nurl: https://e.com/v/{id}/graphql\nurlpath:\n  id: 0123\n",
			wantURL: "https://e.com/v/0123/graphql",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			m, parentPath, savedPath := saveInProject(t, tc.parent, tc.files)
			readSaved(t, m, savedPath)
			if got := runURL(t, parentPath); got != tc.wantURL {
				t.Fatalf("parent runs as %q, want %q", got, tc.wantURL)
			}
			if got := runURL(t, savedPath); got != tc.wantURL {
				t.Errorf("saved request runs as %q, want %q like the parent", got, tc.wantURL)
			}
		})
	}
}

func TestCreateHulakRequestFile_277_KeepsTemplatesUnresolved(t *testing.T) {
	m, _, savedPath := saveInProject(t, "kind: GraphQL\nurl: \"https://{tenant}.e.com/{{.base}}\"\nurlpath:\n  tenant: \"{{.tenant}}\"\nurlparams:\n  api_key: \"{{.key}}\"\nheaders:\n  Authorization: \"Bearer {{.token}}\"\n", nil)
	saved := readSaved(t, m, savedPath)
	for _, tmpl := range []string{"{{.base}}", "{{.tenant}}", "{{.key}}", "{{.token}}"} {
		if !strings.Contains(saved, tmpl) {
			t.Errorf("saved request lost %s:\n%s", tmpl, saved)
		}
	}
	for _, secret := range parentSecrets {
		if strings.Contains(saved, secret.(string)) {
			t.Errorf("saved request holds the resolved value %q:\n%s", secret, saved)
		}
	}
}

func TestCreateHulakRequestFile_277_RefusesListShapes(t *testing.T) {
	for _, field := range []string{"urlparams", "urlpath"} {
		t.Run(field, func(t *testing.T) {
			m, parentPath, savedPath := saveInProject(t, "kind: GraphQL\nurl: https://e.com/gql\n"+field+":\n  - a\n", nil)
			want := "Save failed: " + parentPath + ": " + field + " must be a mapping or a template string"
			if got := m.notification.CopyText(); got != want {
				t.Errorf("notification = %q, want %q", got, want)
			}
			if _, err := os.Stat(savedPath); err == nil {
				t.Error("a refused save wrote getUser.hk.yaml")
			}
		})
	}
}

func TestCreateHulakRequestFile_277_UsesParentAsLoaded(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	if err := os.Mkdir(filepath.Join(dir, utils.EnvironmentFolder), utils.DirPer); err != nil {
		t.Fatal(err)
	}
	parentPath := filepath.Join(dir, "parent.hk.yaml")
	if err := os.WriteFile(parentPath, []byte("kind: GraphQL\nurl: https://loaded.example.com/gql\nurlparams:\n  v: loaded\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	m := &Model{
		filtered: []UnifiedOperation{{Name: "getUser", Endpoint: "e"}},
		parents:  map[string]ParentRequest{"e": LoadParentRequest(parentPath)},
	}
	if err := os.WriteFile(parentPath, []byte("kind: GraphQL\nurl: https://edited.example.com/gql\nurlparams:\n  v: edited\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	m.createHulakRequestFile()
	if got := runURL(t, filepath.Join(dir, "getUser.hk.yaml")); got != "https://loaded.example.com/gql?v=loaded" {
		t.Errorf("saved request runs as %q, want the parent as it was loaded", got)
	}
}

func TestCreateHulakRequestFile_277_ReportsLoadErrorAtSave(t *testing.T) {
	dir := t.TempDir()
	parentPath := filepath.Join(dir, "parent.hk.yaml")
	if err := os.WriteFile(parentPath, []byte("kind: GraphQL\nheaders:\n  A: b\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	m := &Model{
		filtered: []UnifiedOperation{{Name: "getUser", Endpoint: "e"}},
		parents:  map[string]ParentRequest{"e": LoadParentRequest(parentPath)},
	}
	if err := os.WriteFile(parentPath, []byte("kind: GraphQL\nurl: https://e.com/gql\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	m.createHulakRequestFile()
	want := "Save failed: " + parentPath + ": url must be a non-empty string"
	if got := m.notification.CopyText(); got != want {
		t.Errorf("notification = %q, want %q", got, want)
	}
	if _, err := os.Stat(filepath.Join(dir, "getUser.hk.yaml")); err == nil {
		t.Error("a refused save wrote getUser.hk.yaml")
	}
}
