package agentclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"planee/api/internal/agentapi"
)

var idPattern = regexp.MustCompile(`^[0-9a-f]{32}$`)
var tokenPattern = regexp.MustCompile(`^pln_agent_[A-Za-z0-9_-]{43}$`)

type Client struct {
	profile              Profile
	http                 *http.Client
	maxBody, maxResponse int
}

func New(profile Profile) *Client {
	return &Client{profile: profile, maxBody: agentapi.MaxBody, maxResponse: 8 << 20, http: &http.Client{
		Timeout: 20 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}}
}

func (c *Client) Identity(ctx context.Context) (agentapi.Identity, error) {
	var identity agentapi.Identity
	err := c.request(ctx, http.MethodGet, "/me", "", nil, &identity)
	if err == nil && c.profile.WorkspaceID != "" && identity.WorkspaceID != c.profile.WorkspaceID {
		return agentapi.Identity{}, errors.New("the credential's workspace does not match this profile; configure the profile again")
	}
	return identity, err
}

func (c *Client) call(ctx context.Context, method, path, key string, body any) (map[string]any, error) {
	var result map[string]any
	err := c.request(ctx, method, path, key, body, &result)
	return result, err
}

func (c *Client) request(ctx context.Context, method, path, key string, body any, out any) error {
	return c.requestConditional(ctx, method, path, key, "", body, out)
}

func (c *Client) requestConditional(ctx context.Context, method, path, key, revision string, body any, out any) error {
	var payload []byte
	if body != nil {
		var err error
		payload, err = json.Marshal(body)
		if err != nil {
			return err
		}
		if len(payload) > c.maxBody {
			return errors.New("request exceeds Planee's size limit; split a backlog into smaller batches")
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, c.profile.Origin+"/api/v1/agent"+path, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.profile.Token)
	req.Header.Set("Accept", "application/json, application/problem+json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}
	if revision != "" {
		req.Header.Set("If-Match", strconv.Quote(revision))
	}
	res, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("Planee request failed: %w", err)
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, int64(c.maxResponse)+1))
	if err != nil {
		return fmt.Errorf("read Planee response: %w", err)
	}
	if len(data) > c.maxResponse {
		return errors.New("Planee response is too large; request a smaller page")
	}
	if res.StatusCode >= 300 {
		var problem struct{ Code, Title string }
		if strings.HasPrefix(res.Header.Get("Content-Type"), "application/problem+json") {
			_ = json.Unmarshal(data, &problem)
		}
		if problem.Code == "" {
			return fmt.Errorf("Planee returned HTTP %d", res.StatusCode)
		}
		switch problem.Code {
		case "agentTokenRequired":
			problem.Title += ". Verify the token and profile. If the token changed, configure the profile again and restart MCP."
		case "projectLeadTaken":
			problem.Title += ". Read the current project lead before deciding how to proceed."
		case "agentTaskUnavailable", "agentTaskNotAssigned", "taskConflict":
			problem.Title += ". Reload task detail and check assignment, version, and recent activity before another write."
		case "projectConflict", "boardConflict":
			problem.Title += ". Reload the affected project or board before deciding on another write."
		case "agentProjectGrantRequired":
			problem.Title += ". Check the grants in get_project and ask a human Project Manager for access if needed."
		case "agentRequestConflict":
			problem.Title += ". Use the original key and payload to recover a previous receipt."
		}
		return fmt.Errorf("Planee returned HTTP %d (%s): %s", res.StatusCode, problem.Code, problem.Title)
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if decoder.Decode(out) != nil || decoder.Decode(new(any)) != io.EOF {
		return errors.New("Planee returned invalid JSON; verify the configured origin")
	}
	return nil
}

func (c *Client) projectsPath() string {
	return "/workspaces/" + c.profile.WorkspaceID + "/projects"
}

func (c *Client) projectPath(id string) (string, error) {
	if !idPattern.MatchString(id) {
		return "", errors.New("provide a Planee project ID")
	}
	return c.projectsPath() + "/" + id, nil
}

func (c *Client) taskPath(projectID, taskID string) (string, error) {
	project, err := c.projectPath(projectID)
	if err != nil {
		return "", err
	}
	if !idPattern.MatchString(taskID) {
		return "", errors.New("provide a Planee task ID")
	}
	return project + "/tasks/" + taskID, nil
}

func validateOrigin(value string) (string, error) {
	trimmed := strings.TrimSuffix(value, "/")
	origin, err := url.Parse(trimmed)
	if err != nil || origin.Hostname() == "" || origin.User != nil || origin.Path != "" ||
		origin.RawQuery != "" || origin.ForceQuery || origin.Fragment != "" {
		return "", errors.New("provide a full Planee origin such as https://planee.example.com")
	}
	host := origin.Hostname()
	if origin.Scheme != "https" && !(origin.Scheme == "http" && (host == "127.0.0.1" || host == "localhost" || host == "::1")) {
		return "", errors.New("Planee requires HTTPS except for loopback development")
	}
	return trimmed, nil
}

func (c *Client) projectFromURL(value string) (string, error) {
	location, err := url.Parse(value)
	if err != nil || location.User != nil || location.Scheme+"://"+location.Host != c.profile.Origin {
		return "", errors.New("the project link must use the same origin as the selected Planee profile")
	}
	parts := strings.Split(strings.Trim(location.Path, "/"), "/")
	if len(parts) != 4 || parts[0] != "w" || parts[1] != c.profile.WorkspaceID || parts[2] != "projects" || !idPattern.MatchString(parts[3]) {
		return "", errors.New("provide a Planee project URL in this profile's workspace")
	}
	return parts[3], nil
}
