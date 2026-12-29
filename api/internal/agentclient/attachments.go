package agentclient

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"planee/api/internal/agentapi"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	attachmentTimeout = 2 * time.Minute
	maxInlineImage    = 3 << 20
	maxInlineText     = 64 << 10
)

type attachmentInput struct {
	taskInput
	AttachmentID string `json:"attachment_id" jsonschema:"Attachment ID from get_task"`
}

type attachFileInput struct {
	taskInput
	Path       string `json:"path" jsonschema:"Absolute path of the PNG, JPEG, GIF, WebP, PDF, HTML or Markdown file to attach, up to 10 MB"`
	RequestKey string `json:"request_key" jsonschema:"A unique key for this intended upload; reuse the identical key and file after an uncertain outcome"`
}

// forFiles returns a client with room and time for the largest attachment.
func (c *Client) forFiles() *Client {
	transport := *c.http
	transport.Timeout = attachmentTimeout
	return &Client{profile: c.profile, http: &transport, maxBody: agentapi.MaxUpload, maxResponse: agentapi.MaxUpload}
}

func (c *Client) attachFile(ctx context.Context, in attachFileInput) (mcpOutput, error) {
	path, err := c.taskPath(in.ProjectID, in.TaskID)
	if err != nil {
		return nil, err
	}
	content, err := readAttachment(in.Path)
	if err != nil {
		return nil, err
	}
	return c.forFiles().call(ctx, http.MethodPost, path+"/attachments", in.RequestKey, agentapi.AttachmentForm{Name: filepath.Base(in.Path), Content: content})
}

// readAttachment checks the file a link points to, so a link named report.md cannot send a private file.
func readAttachment(path string) ([]byte, error) {
	if !filepath.IsAbs(path) {
		return nil, errors.New("provide an absolute file path")
	}
	target, err := filepath.EvalSymlinks(path)
	if err != nil {
		return nil, err
	}
	for _, name := range []string{path, target} {
		if agentapi.AttachmentTypes[strings.ToLower(filepath.Ext(name))] == "" {
			return nil, errors.New("attach a PNG, JPEG, GIF, WebP, PDF, HTML or Markdown file")
		}
	}
	info, err := os.Stat(target)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("attach a regular file")
	}
	file, err := os.Open(target)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	content, err := io.ReadAll(io.LimitReader(file, agentapi.MaxAttachment+1))
	if err == nil && len(content) > agentapi.MaxAttachment {
		err = errors.New("attach files up to 10 MB")
	}
	return content, err
}

// getAttachment shows small images and text in the reply. Anything else is saved for the coding client to open.
func (c *Client) getAttachment(ctx context.Context, in attachmentInput) (*mcp.CallToolResult, mcpOutput, error) {
	path, err := c.taskPath(in.ProjectID, in.TaskID)
	if err != nil {
		return nil, nil, err
	}
	if !idPattern.MatchString(in.AttachmentID) {
		return nil, nil, errors.New("provide a Planee attachment ID")
	}
	result, err := c.forFiles().call(ctx, http.MethodGet, path+"/attachments/"+in.AttachmentID, "", nil)
	if err != nil {
		return nil, nil, err
	}
	encoded, _ := result["content"].(string)
	mediaType, _ := result["media_type"].(string)
	delete(result, "content")
	content, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, nil, fmt.Errorf("read the attachment: %w", err)
	}
	var image *mcp.ImageContent
	switch {
	case strings.HasPrefix(mediaType, "image/") && len(content) <= maxInlineImage:
		image = &mcp.ImageContent{Data: content, MIMEType: mediaType}
	case strings.HasPrefix(mediaType, "text/") && len(content) <= maxInlineText:
		result["text"] = string(content)
	default:
		if result["path"], err = saveAttachment(in.AttachmentID, mediaType, content); err != nil {
			return nil, nil, err
		}
	}
	if image == nil {
		return nil, result, nil
	}
	details, err := json.Marshal(result)
	if err != nil {
		return nil, nil, err
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(details)}, image}}, result, nil
}

// saveAttachment names the file itself, so the name in Planee cannot choose where it goes.
func saveAttachment(id, mediaType string, content []byte) (string, error) {
	extension := map[string]string{"image/png": ".png", "image/jpeg": ".jpg", "image/gif": ".gif", "image/webp": ".webp",
		"application/pdf": ".pdf", "text/html": ".html", "text/markdown": ".md"}[mediaType]
	if extension == "" {
		return "", errors.New("Planee returned an unknown file type")
	}
	directory, err := os.MkdirTemp("", "planee-attachment-")
	if err != nil {
		return "", err
	}
	path := filepath.Join(directory, id+extension)
	return path, os.WriteFile(path, content, 0o600)
}
