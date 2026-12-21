package agentclient

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"planee/api/internal/agentapi"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func registerProjectTools(server *mcp.Server, client *Client) {
	tools, err := agentapi.ProjectTools()
	if err != nil {
		panic(err)
	}
	for _, tool := range tools {
		output, err := agentapi.ResponseSchema(tool.Operation, tool.Status, "application/json")
		if err != nil {
			panic(err)
		}
		mcp.AddTool(server, &mcp.Tool{
			Name: tool.Name, Description: tool.Description, InputSchema: tool.Input, OutputSchema: output,
			Annotations: &mcp.ToolAnnotations{ReadOnlyHint: !tool.Write, DestructiveHint: boolPtr(tool.Write && !tool.Additive),
				IdempotentHint: tool.Write, OpenWorldHint: boolPtr(false)},
		}, func(ctx context.Context, _ *mcp.CallToolRequest, input map[string]json.RawMessage) (*mcp.CallToolResult, mcpOutput, error) {
			ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
			defer cancel()
			result, err := client.callProjectTool(ctx, tool, input)
			return nil, result, err
		})
	}
}

func (c *Client) callProjectTool(ctx context.Context, tool agentapi.ProjectTool, input map[string]json.RawMessage) (mcpOutput, error) {
	take := func(key string) string {
		raw := input[key]
		delete(input, key)
		var value string
		if json.Unmarshal(raw, &value) == nil {
			return value
		}
		return string(raw)
	}
	path, err := c.projectPath(take("project_id"))
	if err != nil {
		return nil, err
	}
	suffix := tool.Path
	for _, arg := range tool.PathArgs {
		value := take(arg)
		if !idPattern.MatchString(value) {
			return nil, fmt.Errorf("provide a Planee ID for %s", arg)
		}
		suffix = strings.ReplaceAll(suffix, "{"+arg+"}", value)
	}
	key, revision := take("request_key"), take("revision")
	query := url.Values{}
	for _, arg := range tool.QueryArgs {
		if value := take(arg); value != "" {
			query.Set(arg, value)
		}
	}
	if len(query) > 0 {
		suffix += "?" + query.Encode()
	}
	path += suffix
	var body any
	if tool.Write && tool.Method != http.MethodDelete {
		body = input
	}
	var result mcpOutput
	err = c.requestConditional(ctx, tool.Method, path, key, revision, body, &result)
	return result, err
}
