package agentapi

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	"planee/api"
)

type contractOperation struct {
	ID        string                      `json:"operationId"`
	Responses map[string]contractResponse `json:"responses"`
}

type contractResponse struct {
	Ref     string `json:"$ref"`
	Content map[string]struct {
		Schema map[string]any `json:"schema"`
	} `json:"content"`
}

type contractDocument struct {
	Paths      map[string]map[string]contractOperation `json:"paths"`
	Components struct {
		Schemas   map[string]map[string]any   `json:"schemas"`
		Responses map[string]contractResponse `json:"responses"`
	} `json:"components"`
}

var loadContract = sync.OnceValues(func() (contractDocument, error) {
	var document contractDocument
	err := json.Unmarshal([]byte(api.OpenAPI), &document)
	return document, err
})

// ResponseSchema returns a standalone JSON Schema for a documented response.
// Each call returns a copy that the adapter can extend with local-only fields.
func ResponseSchema(operationID, status, mediaType string) (map[string]any, error) {
	document, err := loadContract()
	if err != nil {
		return nil, err
	}
	for _, path := range document.Paths {
		for _, operation := range path {
			if operation.ID != operationID {
				continue
			}
			response := operation.Responses[status]
			if name, local := strings.CutPrefix(response.Ref, "#/components/responses/"); local {
				response = document.Components.Responses[name]
			}
			schema := response.Content[mediaType].Schema
			if schema == nil {
				break
			}
			resolved, err := document.resolve(schema, map[string]bool{})
			if err != nil {
				return nil, err
			}
			return resolved.(map[string]any), nil
		}
	}
	return nil, fmt.Errorf("missing OpenAPI schema for %s %s (%s)", operationID, status, mediaType)
}

// These response schemas reference acyclic local components. Expand only
// reachable components so tools/list can advertise a self-contained schema.
func (d contractDocument) resolve(value any, seen map[string]bool) (any, error) {
	switch node := value.(type) {
	case map[string]any:
		if ref, ok := node["$ref"].(string); ok {
			name, local := strings.CutPrefix(ref, "#/components/schemas/")
			target := d.Components.Schemas[name]
			if !local || target == nil || seen[name] || len(node) != 1 {
				return nil, fmt.Errorf("unsupported or cyclic schema reference %q", ref)
			}
			seen[name] = true
			result, err := d.resolve(target, seen)
			delete(seen, name)
			return result, err
		}
		copy := make(map[string]any, len(node))
		for key, child := range node {
			resolved, err := d.resolve(child, seen)
			if err != nil {
				return nil, err
			}
			copy[key] = resolved
		}
		return copy, nil
	case []any:
		copy := make([]any, len(node))
		for index, child := range node {
			resolved, err := d.resolve(child, seen)
			if err != nil {
				return nil, err
			}
			copy[index] = resolved
		}
		return copy, nil
	default:
		return value, nil
	}
}
