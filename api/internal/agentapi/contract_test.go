package agentapi

import (
	"encoding/json"
	"strings"
	"testing"

	"planee/api"

	"github.com/google/jsonschema-go/jsonschema"
)

func TestAgentOpenAPIExamples(t *testing.T) {
	type media struct {
		Schema   map[string]any  `json:"schema"`
		Example  json.RawMessage `json:"example"`
		Examples map[string]struct {
			Value json.RawMessage `json:"value"`
		} `json:"examples"`
	}
	type message struct {
		Content map[string]media `json:"content"`
	}
	var spec struct {
		Paths map[string]map[string]struct {
			ID          string             `json:"operationId"`
			RequestBody message            `json:"requestBody"`
			Responses   map[string]message `json:"responses"`
		} `json:"paths"`
	}
	if err := json.Unmarshal([]byte(api.OpenAPI), &spec); err != nil {
		t.Fatal(err)
	}
	document, err := loadContract()
	if err != nil {
		t.Fatal(err)
	}
	validate := func(t *testing.T, examples media) {
		t.Helper()
		if len(examples.Example) == 0 && len(examples.Examples) == 0 {
			return
		}
		expanded, err := document.resolve(examples.Schema, map[string]bool{})
		if err != nil {
			t.Fatal(err)
		}
		data, err := json.Marshal(expanded)
		if err != nil {
			t.Fatal(err)
		}
		var schema jsonschema.Schema
		if err := json.Unmarshal(data, &schema); err != nil {
			t.Fatal(err)
		}
		resolved, err := schema.Resolve(nil)
		if err != nil {
			t.Fatal(err)
		}
		check := func(t *testing.T, value json.RawMessage) {
			t.Helper()
			var decoded any
			if err := json.Unmarshal(value, &decoded); err != nil {
				t.Fatal(err)
			}
			if err := resolved.Validate(decoded); err != nil {
				t.Fatal(err)
			}
		}
		if len(examples.Example) > 0 {
			check(t, examples.Example)
		}
		for name, example := range examples.Examples {
			t.Run(name, func(t *testing.T) { check(t, example.Value) })
		}
	}
	for path, methods := range spec.Paths {
		if !strings.HasPrefix(path, "/agent/") && !strings.Contains(path, "/agents") && !strings.HasSuffix(path, "/lead") {
			continue
		}
		for _, operation := range methods {
			t.Run(operation.ID, func(t *testing.T) {
				validate(t, operation.RequestBody.Content["application/json"])
				for status, response := range operation.Responses {
					for contentType, content := range response.Content {
						t.Run(status+"/"+contentType, func(t *testing.T) { validate(t, content) })
					}
				}
			})
		}
	}
}
