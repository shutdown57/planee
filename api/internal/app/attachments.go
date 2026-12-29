package app

import (
	"bytes"
	"context"
	"html"
	"mime"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"planee/api/internal/agentapi"
	"planee/api/internal/db"

	"github.com/gofiber/fiber/v3"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
)

const (
	maxTaskAttachments = 20
	maxRenderedText    = 64 << 10 // Some hostile Markdown takes time with the square of its size. Larger files open as plain text.
)

// Raw HTML and script links are left out by default.
var markdown = goldmark.New(goldmark.WithExtensions(extension.GFM))

// attachmentType checks a file from its name and content. The type that the sender claims is never used.
func attachmentType(name string, content []byte) (string, error) {
	hidden := func(r rune) bool { // Includes the characters that reverse text and can disguise an extension.
		return unicode.IsControl(r) || r == '/' || r == '\\' || (r >= 0x202A && r <= 0x202E) || (r >= 0x2066 && r <= 0x2069)
	}
	if name == "" || !utf8.ValidString(name) || utf8.RuneCountInString(name) > 200 || strings.ContainsFunc(name, hidden) {
		return "", problem(422, "attachmentName", "Use a file name up to 200 characters without slashes or control characters")
	}
	if len(content) == 0 {
		return "", problem(422, "attachmentEmpty", "This file is empty")
	}
	if len(content) > agentapi.MaxAttachment {
		return "", problem(413, "attachmentSize", "Attach files up to 10 MB")
	}
	mediaType := agentapi.AttachmentTypes[strings.ToLower(filepath.Ext(name))]
	if mediaType == "" {
		return "", problem(422, "attachmentType", "Attach a PNG, JPEG, GIF, WebP, PDF, HTML or Markdown file")
	}
	matches := http.DetectContentType(content) == mediaType
	if strings.HasPrefix(mediaType, "text/") {
		matches = utf8.Valid(content) && !bytes.ContainsRune(content, 0)
	}
	if !matches {
		return "", problem(422, "attachmentContent", "The content of this file does not match its extension")
	}
	return mediaType, nil
}

func (a *App) uploadAttachment(c fiber.Ctx) error {
	var saved db.CreateAttachmentRow
	err := a.scoped(c, "work", func(ctx context.Context, q *db.Queries, p db.Project) error {
		name, err := url.PathUnescape(c.Get("X-File-Name"))
		if err != nil {
			name = ""
		}
		saved, err = a.storeAttachment(ctx, q, c, p, name, c.Request().Body())
		return err
	})
	if err != nil {
		return err
	}
	a.wake.notify()
	return c.Status(201).JSON(saved)
}

func (a *App) agentAttachFile(c fiber.Ctx) error {
	var form agentapi.AttachmentForm
	if err := agentInput(c, &form); err != nil {
		return err
	}
	scope := c.Locals(agentWriteScopeKey).(agentWriteScope)
	saved, err := a.storeAttachment(c.Context(), scope.queries, c, scope.project, form.Name, form.Content)
	if err != nil {
		return err
	}
	return c.Status(201).JSON(saved)
}

func (a *App) storeAttachment(ctx context.Context, q *db.Queries, c fiber.Ctx, p db.Project, name string, content []byte) (db.CreateAttachmentRow, error) {
	var saved db.CreateAttachmentRow
	task, err := q.GetTask(ctx, db.GetTaskParams{ID: c.Params("task"), ProjectID: p.ID})
	if err != nil {
		return saved, err
	}
	if task.Archived {
		return saved, problem(409, "restoreToAttach", "Restore the task before attaching a file")
	}
	name = strings.TrimSpace(name)
	mediaType, err := attachmentType(name, content)
	if err != nil {
		return saved, err
	}
	// The project is locked, so two uploads cannot both take the last place.
	count, err := q.CountAttachments(ctx, task.ID)
	if err != nil {
		return saved, err
	}
	if count >= maxTaskAttachments {
		return saved, problem(422, "attachmentCount", "A task can have up to 20 attachments")
	}
	saved, err = q.CreateAttachment(ctx, db.CreateAttachmentParams{
		ID: newID(), TaskID: task.ID, CreatedBy: actor(c).ID, Name: name, MediaType: mediaType, Size: int32(len(content)), Content: content,
	})
	if err != nil {
		return saved, err
	}
	return saved, a.entry(ctx, q, c, task.ID, "activity", "Attached "+name)
}

func (a *App) attachment(c fiber.Ctx) (db.GetAttachmentRow, error) {
	if _, err := a.require(c, "read"); err != nil {
		return db.GetAttachmentRow{}, err
	}
	return a.q.GetAttachment(c.Context(), db.GetAttachmentParams{ID: c.Params("attachment"), TaskID: c.Params("task"), ProjectID: projectID(c)})
}

// openAttachment sends a file that somebody else made from Planee's own address. The sandbox gives it an origin of its
// own, and the policy blocks scripts and other addresses. HTML is only ever downloaded.
func (a *App) openAttachment(c fiber.Ctx) error {
	file, err := a.attachment(c)
	if err != nil {
		return err
	}
	disposition, contentType, body := "inline", file.MediaType, file.Content
	policy := "sandbox; default-src 'none'; img-src data:; style-src 'unsafe-inline'"
	switch {
	case c.Request().URI().QueryArgs().Has("download") || file.MediaType == "text/html":
		disposition = "attachment"
	case file.MediaType == "application/pdf":
		policy = "" // Browsers cannot show a PDF in a sandbox. Their viewers isolate it themselves.
	case file.MediaType == "text/markdown":
		contentType = "text/plain"
		if len(body) <= maxRenderedText {
			contentType = "text/html"
			if body, err = markdownPage(file.Name, body); err != nil {
				return err
			}
		}
	}
	if strings.HasPrefix(contentType, "text/") {
		contentType += "; charset=utf-8"
	}
	if policy != "" {
		c.Set("Content-Security-Policy", policy)
	}
	c.Set("Cross-Origin-Resource-Policy", "same-origin")
	c.Set("Content-Disposition", mime.FormatMediaType(disposition, map[string]string{"filename": file.Name}))
	c.Set("Content-Type", contentType)
	return c.Send(body)
}

func markdownPage(name string, source []byte) ([]byte, error) {
	var page bytes.Buffer
	page.WriteString(`<!doctype html><html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width"><title>` +
		html.EscapeString(name) + `</title><style>
:root{color-scheme:light dark}
body{max-width:48rem;margin:0 auto;padding:2rem 1.25rem;font:1rem/1.65 system-ui,sans-serif;overflow-wrap:anywhere}
h1,h2,h3,h4,h5,h6,p,li,th,td{unicode-bidi:plaintext;text-align:start}
pre,code{direction:ltr;font-family:ui-monospace,monospace;font-size:.9em}
pre,table{display:block;overflow-x:auto}
pre{padding:1rem;border:1px solid #8886;border-radius:.5rem;overflow-wrap:normal}
table{border-collapse:collapse}th,td{padding:.4rem .75rem;border:1px solid #8886}
blockquote{margin-inline:0;padding-inline-start:1rem;border-inline-start:3px solid #8886}
img{max-width:100%}
</style></head><body dir="auto">`)
	if err := markdown.Convert(source, &page); err != nil {
		return nil, err
	}
	page.WriteString("</body></html>")
	return page.Bytes(), nil
}

func (a *App) agentAttachment(c fiber.Ctx) error {
	file, err := a.attachment(c)
	if err != nil {
		return err
	}
	return c.JSON(file)
}

// deleteAttachment is for the person who attached the file and for Managers, because nothing brings it back.
func (a *App) deleteAttachment(c fiber.Ctx) error {
	err := a.scoped(c, "work", func(ctx context.Context, q *db.Queries, p db.Project) error {
		file, err := q.AttachmentOwner(ctx, db.AttachmentOwnerParams{ID: c.Params("attachment"), TaskID: c.Params("task"), ProjectID: p.ID})
		if err != nil {
			return err
		}
		if file.CreatedBy != actor(c).ID {
			role, err := q.ProjectRole(ctx, db.ProjectRoleParams{ProjectID: p.ID, UserID: actor(c).ID})
			if err != nil {
				return err
			}
			if role != "manager" {
				return problem(403, "attachmentOwner", "Only the person who attached this file or a Manager can delete it")
			}
		}
		if err := q.DeleteAttachment(ctx, c.Params("attachment")); err != nil {
			return err
		}
		return a.entry(ctx, q, c, c.Params("task"), "activity", "Deleted attachment "+file.Name)
	})
	if err != nil {
		return err
	}
	a.wake.notify()
	return c.SendStatus(204)
}
