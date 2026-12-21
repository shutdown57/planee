package app

import (
	"encoding/json"
	"strconv"
	"testing"

	"planee/api/internal/agentapi"

	"github.com/google/jsonschema-go/jsonschema"
)

func validateAgentResponse(t *testing.T, operation string, status int, payload []byte) {
	t.Helper()
	mediaType := "application/json"
	if status >= 400 {
		mediaType = "application/problem+json"
	}
	contract, err := agentapi.ResponseSchema(operation, strconv.Itoa(status), mediaType)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(contract)
	if err != nil {
		t.Fatal(err)
	}
	var schema jsonschema.Schema
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatalf("%s %d invalid schema: %v", operation, status, err)
	}
	resolved, err := schema.Resolve(nil)
	if err != nil {
		t.Fatalf("%s %d invalid schema: %v", operation, status, err)
	}
	var result any
	if err := json.Unmarshal(payload, &result); err != nil {
		t.Fatalf("%s %d not valid JSON: %v", operation, status, err)
	}
	if err := resolved.Validate(result); err != nil {
		t.Fatalf("%s %d response does not match OpenAPI: %v", operation, status, err)
	}
}
