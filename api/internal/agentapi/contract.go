package agentapi

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"

	"planee/api"
)

type contractOperation struct {
	MCPName     string `json:"x-mcp-tool"`
	MCPStatus   string `json:"x-mcp-status"`
	MCPAdditive bool   `json:"x-mcp-additive"`
	Description string `json:"description"`
	Parameters  []struct {
		Name     string
		In       string
		Required bool
		Schema   map[string]any
	}
	RequestBody contractResponse            `json:"requestBody"`
	ID          string                      `json:"operationId"`
	Responses   map[string]contractResponse `json:"responses"`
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

// ProjectTool describes the transport binding for a new project tool in OpenAPI.
type ProjectTool struct {
	Name, Operation, Method, Path, Description, Status string
	Input                                              map[string]any
	PathArgs, QueryArgs                                []string
	Write, Additive, Revision                          bool
}

// ProjectTools uses the same schemas as direct HTTP integrations.
func ProjectTools() ([]ProjectTool, error) {
	document, err := loadContract()
	if err != nil {
		return nil, err
	}
	var tools []ProjectTool
	for path, methods := range document.Paths {
		for method, operation := range methods {
			if operation.MCPName == "" {
				continue
			}
			tool := ProjectTool{Name: operation.MCPName, Operation: operation.ID, Method: strings.ToUpper(method),
				Path:        strings.TrimPrefix(path, "/agent/workspaces/{workspace}/projects/{project}"),
				Description: operation.Description, Status: operation.MCPStatus, Write: method != "get", Additive: operation.MCPAdditive}
			properties := map[string]any{}
			required := []string{}
			if raw := operation.RequestBody.Content["application/json"].Schema; raw != nil {
				resolved, err := document.resolve(raw, map[string]bool{})
				if err != nil {
					return nil, err
				}
				schema := resolved.(map[string]any)
				for key, value := range schema["properties"].(map[string]any) {
					properties[key] = value
				}
				if fields, ok := schema["required"].([]any); ok {
					for _, field := range fields {
						required = append(required, field.(string))
					}
				}
			}
			for _, parameter := range operation.Parameters {
				name := parameter.Name
				switch name {
				case "workspace":
					continue
				case "project":
					name = "project_id"
				case "Idempotency-Key":
					name = "request_key"
				case "If-Match":
					name = "revision"
					tool.Revision = true
				}
				switch parameter.In {
				case "path":
					if parameter.Name != "project" {
						tool.PathArgs = append(tool.PathArgs, name)
					}
				case "query":
					tool.QueryArgs = append(tool.QueryArgs, name)
				}
				schema := parameter.Schema
				if tool.Revision && name == "revision" {
					schema = map[string]any{"type": "integer", "minimum": 1, "description": "Current revision from get_project"}
				}
				properties[name] = schema
				if parameter.Required {
					required = append(required, name)
				}
			}
			tool.Input = map[string]any{"type": "object", "properties": properties, "required": required, "additionalProperties": false}
			tools = append(tools, tool)
		}
	}
	sort.Slice(tools, func(i, j int) bool { return tools[i].Name < tools[j].Name })
	return tools, nil
}
