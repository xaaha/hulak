package yamlparser

import (
	"fmt"
)

// IsValidForGraphQL validates a GraphQL file and applies defaults.
// Unlike IsValid, this does NOT require a body/query since the TUI will provide it.
// It ensures the file has a valid URL and applies default method (POST) and
// Content-Type header (application/json) if not specified.
func (user *APICallFile) IsValidForGraphQL(filePath string) (bool, error) {
	if user == nil {
		return false, fmt.Errorf("requested api file is not valid")
	}

	// Default method to POST if not specified (GraphQL typically uses POST)
	if user.Method == "" {
		user.Method = POST
	}
	// The redactor holds the value as the file spells it, so the error names
	// that rather than the upper-cased copy.
	asWritten := string(user.Method)
	user.Method.ToUpperCase()

	// Validate method
	if !user.Method.IsValid() {
		return false, fmt.Errorf("invalid HTTP method '%s' in '%s'", asWritten, filePath)
	}

	if err := applyURLPath(user.URLPath, filePath, &user.URL); err != nil {
		return false, err
	}

	// URL is required
	if !user.URL.IsValidURL() {
		return false, fmt.Errorf("missing or invalid URL: %s in file %s", user.URL, filePath)
	}

	// Default Content-Type header to application/json
	if user.Headers == nil {
		user.Headers = make(map[string]string)
	}

	if val, exists := user.Headers["content-type"]; !exists || val != "application/json" {
		user.Headers["content-type"] = "application/json"
	}

	return true, nil
}

// PrepareGraphQLStruct returns APIInfo for a GraphQL request.
// Unlike PrepareStruct, this does not encode body since the query
// will be provided separately (e.g., by TUI or introspection).
func (user *APICallFile) PrepareGraphQLStruct() APIInfo {
	return APIInfo{
		Method:    string(user.Method),
		URL:       string(user.URL),
		URLParams: user.URLParams,
		Headers:   user.Headers,
		Body:      nil, // Body will be set separately for GraphQL
	}
}

// CloneAPIInfo returns a deep copy of src with maps copied and Body set to nil.
// Use this before each API call to avoid mutating the stored template
// and to get a fresh body slot (io.Reader is single-use).
func CloneAPIInfo(src APIInfo) APIInfo {
	clone := APIInfo{
		Method: src.Method,
		URL:    src.URL,
	}
	if src.Headers != nil {
		clone.Headers = make(map[string]string, len(src.Headers))
		for k, v := range src.Headers {
			clone.Headers[k] = v
		}
	}
	if src.URLParams != nil {
		clone.URLParams = make(map[string]string, len(src.URLParams))
		for k, v := range src.URLParams {
			clone.URLParams[k] = v
		}
	}
	return clone
}
