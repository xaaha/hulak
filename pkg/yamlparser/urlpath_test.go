package yamlparser

import (
	"strings"
	"testing"

	"github.com/xaaha/hulak/pkg/utils"
)

func TestURLPath(t *testing.T) {
	tests := []struct {
		name    string
		yaml    string
		secrets map[string]any
		wantURL string
		wantErr string
	}{
		{
			name:    "replaces each variable",
			yaml:    "method: GET\nurl: https://e.com/works/{var1}/set/{var2}\nurlpath:\n  var1: 1896615\n  var2: \"202603\"\n",
			wantURL: "https://e.com/works/1896615/set/202603",
		},
		{
			name:    "adjacent variables after a template base",
			yaml:    "method: GET\nurl: \"{{.base_url}}/{var1}-{var2}\"\nurlpath:\n  var1: a\n  var2: b\n",
			secrets: map[string]any{"base_url": "https://e.com"},
			wantURL: "https://e.com/a-b",
		},
		{
			name:    "variable inside a segment",
			yaml:    "method: GET\nurl: https://e.com/report-{year}.csv\nurlpath:\n  year: 2026\n",
			wantURL: "https://e.com/report-2026.csv",
		},
		{
			name:    "variable in the host",
			yaml:    "method: GET\nurl: https://{tenant}.e.com/x\nurlpath:\n  tenant: acme\n",
			wantURL: "https://acme.e.com/x",
		},
		{
			name:    "value from env template",
			yaml:    "method: GET\nurl: \"{{.base}}/users/{id}\"\nurlpath:\n  id: \"{{.uid}}\"\n",
			secrets: map[string]any{"base": "https://e.com", "uid": "42"},
			wantURL: "https://e.com/users/42",
		},
		{
			name:    "flow map urlpath",
			yaml:    "method: GET\nurl: https://e.com/users/{id}\nurlpath: {id: 5}\n",
			wantURL: "https://e.com/users/5",
		},
		{
			name:    "boolean value",
			yaml:    "method: GET\nurl: https://e.com/flags/{on}\nurlpath:\n  on: true\n",
			wantURL: "https://e.com/flags/true",
		},
		{
			name:    "name matches regardless of case",
			yaml:    "method: GET\nurl: https://e.com/users/{userId}\nurlpath:\n  userId: 7\n",
			wantURL: "https://e.com/users/7",
		},
		{
			name:    "digits and dots in names",
			yaml:    "method: GET\nurl: https://e.com/{1id}/{user.id}\nurlpath:\n  1id: a\n  user.id: b\n",
			wantURL: "https://e.com/a/b",
		},
		{
			name:    "value is path escaped",
			yaml:    "method: GET\nurl: https://e.com/files/{name}\nurlpath:\n  name: a b/c\n",
			wantURL: "https://e.com/files/a%20b%2Fc",
		},
		{
			name:    "same variable used twice",
			yaml:    "method: GET\nurl: https://e.com/{id}/copy/{id}\nurlpath:\n  id: 1\n",
			wantURL: "https://e.com/1/copy/1",
		},
		{
			name:    "query string left alone",
			yaml:    "method: GET\nurl: https://e.com/{id}?q={raw}\nurlpath:\n  id: 1\n",
			wantURL: "https://e.com/1?q={raw}",
		},
		{
			name:    "fragment left alone",
			yaml:    "method: GET\nurl: https://e.com/{id}#{raw}\nurlpath:\n  id: 1\n",
			wantURL: "https://e.com/1#{raw}",
		},
		{
			name:    "no urlpath keeps literal braces",
			yaml:    "method: GET\nurl: https://e.com/odata({key})\n",
			wantURL: "https://e.com/odata({key})",
		},
		{
			name:    "no urlpath keeps braces from an env value",
			yaml:    "method: GET\nurl: \"{{.base}}/x\"\n",
			secrets: map[string]any{"base": "https://e.com/{tenant}"},
			wantURL: "https://e.com/{tenant}/x",
		},
		{
			name:    "numbers keep the text written",
			yaml:    "method: GET\nurl: https://e.com/{a}/{b}/{c}/{d}\nurlpath:\n  a: 0123\n  b: 0x1F\n  c: 1.10\n  d: 1e3\n",
			wantURL: "https://e.com/0123/0x1F/1.10/1e3",
		},
		{
			name:    "numbers keep the text written in a flow map",
			yaml:    "method: GET\nurl: https://e.com/u/{id}\nurlpath: {id: 007}\n",
			wantURL: "https://e.com/u/007",
		},
		{
			name:    "braces from an env value are not placeholders",
			yaml:    "method: GET\nurl: \"{{.base}}/u/{id}\"\nurlpath:\n  id: 1\n",
			secrets: map[string]any{"base": "https://e.com/{odata}"},
			wantURL: "https://e.com/{odata}/u/1",
		},
		{
			name:    "variable without a value",
			yaml:    "method: GET\nurl: https://e.com/users/{id}/posts/{post}\nurlpath:\n  id: 1\n",
			wantErr: "url placeholder {post} has no value under urlpath",
		},
		{
			name:    "unused key",
			yaml:    "method: GET\nurl: https://e.com/users/{id}\nurlpath:\n  id: 1\n  extra: 2\n",
			wantErr: `urlpath key "extra" has no {extra} in the url`,
		},
		{
			name:    "key used only in the query string",
			yaml:    "method: GET\nurl: https://e.com/x?q={id}\nurlpath:\n  id: 1\n",
			wantErr: `urlpath key "id" has no {id} in the url`,
		},
		{
			name:    "unused key is named as written",
			yaml:    "method: GET\nurl: https://e.com/users/{id}\nurlpath:\n  id: 1\n  userId: 2\n",
			wantErr: `urlpath key "userId" has no {userId} in the url`,
		},
		{
			name:    "missing placeholder used twice is named once",
			yaml:    "method: GET\nurl: https://e.com/{a}/{b}/{b}\nurlpath:\n  a: 1\n",
			wantErr: "url placeholder {b} has no value under urlpath in",
		},
		{
			name:    "first empty key in name order is reported",
			yaml:    "method: GET\nurl: https://e.com/{b}/{a}\nurlpath:\n  b: \"\"\n  a: \"\"\n",
			wantErr: `urlpath "a" is empty`,
		},
		{
			name:    "dot dot value",
			yaml:    "method: DELETE\nurl: https://e.com/users/{id}\nurlpath:\n  id: \"..\"\n",
			wantErr: `urlpath "id" is ".."`,
		},
		{
			name:    "dot value",
			yaml:    "method: DELETE\nurl: https://e.com/users/{id}\nurlpath:\n  id: .\n",
			wantErr: `urlpath "id" is "."`,
		},
		{
			name:    "empty value",
			yaml:    "method: GET\nurl: https://e.com/users/{id}/x\nurlpath:\n  id: \"\"\n",
			wantErr: `urlpath "id" is empty`,
		},
		{
			name:    "null value",
			yaml:    "method: GET\nurl: https://e.com/users/{id}/x\nurlpath:\n  id:\n",
			wantErr: `urlpath "id" is empty`,
		},
		{
			name:    "template that resolves to nothing",
			yaml:    "method: DELETE\nurl: https://e.com/users/{id}\nurlpath:\n  id: \"{{.uid}}\"\n",
			secrets: map[string]any{"uid": ""},
			wantErr: `urlpath "id" is empty`,
		},
		{
			name:    "unquoted url starting with a placeholder",
			yaml:    "method: GET\nurl: {id}/x\nurlpath:\n  id: 1\n",
			wantErr: "a url that starts with { must be quoted",
		},
		{
			name:    "unquoted url that is only a placeholder",
			yaml:    "method: GET\nurl: {base}\nurlpath:\n  base: 1\n",
			wantErr: "a url that starts with { must be quoted",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			secrets := tc.secrets
			if secrets == nil {
				secrets = map[string]any{}
			}
			path := createTempYAMLFile(t, tc.yaml)
			for _, build := range []func(string, map[string]any) (APICallFile, bool, error){FinalStructForAPI, FinalStructForGraphQL} {
				file, _, err := build(path, secrets)
				if tc.wantErr != "" {
					if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
						t.Fatalf("err = %v, want it to contain %q", err, tc.wantErr)
					}
					continue
				}
				if err != nil {
					t.Fatal(err)
				}
				if string(file.URL) != tc.wantURL {
					t.Errorf("url = %q, want %q", file.URL, tc.wantURL)
				}
			}
		})
	}
}

func TestURLParamsKeepNumberText(t *testing.T) {
	file, _, err := FinalStructForAPI(createTempYAMLFile(t, "method: GET\nurl: https://e.com\nurlparams:\n  id: 0123\n  on: true\n"), map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	if file.URLParams["id"] != "0123" || file.URLParams["on"] != "true" {
		t.Errorf("urlparams = %v, want id 0123 and on true", file.URLParams)
	}
}

func TestURLPathRejectsAttachFile(t *testing.T) {
	err := applyURLPath(map[string]string{"id": utils.FileRef("/tmp/x.png")}, urlPathSource{}, "f.yaml", new(URL))
	if err == nil || !strings.Contains(err.Error(), `urlpath "id" cannot use attachFile`) {
		t.Fatalf("err = %v, want an attachFile error", err)
	}
}

func TestURLPathAuth(t *testing.T) {
	const head = "kind: Auth\nmethod: POST\n"
	tests := []struct {
		name      string
		yaml      string
		wantURL   string
		wantToken string
		wantErr   string
	}{
		{
			name:      "fills url and access_token_url",
			yaml:      head + "url: https://e.com/{tenant}/authorize\nurlpath:\n  tenant: acme\n  ver: v2\nauth:\n  type: OAuth2.0\n  access_token_url: https://e.com/{tenant}/{ver}/token\nbody:\n  urlencodedformdata:\n    client_id: c\n",
			wantURL:   "https://e.com/acme/authorize",
			wantToken: "https://e.com/acme/v2/token",
		},
		{
			name:    "key used in neither url",
			yaml:    head + "url: https://e.com/authorize\nurlpath:\n  tenant: acme\nauth:\n  type: OAuth2.0\n  access_token_url: https://e.com/token\n",
			wantErr: `urlpath key "tenant" has no {tenant} in the url`,
		},
		{
			name:    "unquoted access_token_url starting with a placeholder",
			yaml:    head + "url: https://e.com/authorize\nurlpath:\n  base: x\nauth:\n  type: OAuth2.0\n  access_token_url: {base}/token\n",
			wantErr: "a url that starts with { must be quoted",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			file, err := FinalStructForOAuth2(createTempYAMLFile(t, tc.yaml), map[string]any{})
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("err = %v, want it to contain %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if string(file.URL) != tc.wantURL || string(file.Auth.AccessTokenURL) != tc.wantToken {
				t.Errorf("url = %q, token url = %q, want %q and %q", file.URL, file.Auth.AccessTokenURL, tc.wantURL, tc.wantToken)
			}
		})
	}
}
