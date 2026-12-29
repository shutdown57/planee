package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"planee/api/internal/agentapi"
	"planee/api/internal/db"

	"github.com/gofiber/fiber/v3"
	"github.com/valyala/fasthttp"
)

func testPNG(t *testing.T) []byte {
	t.Helper()
	var picture bytes.Buffer
	if err := png.Encode(&picture, image.NewGray(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	return picture.Bytes()
}

type attachResult struct{ ID, Name, Code string }

func attach(t *testing.T, server *fiber.App, cookie, task, name string, content []byte, status int, headers ...string) attachResult {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), "POST", "http://planee.test/api/v1"+task+"/attachments", bytes.NewReader(content))
	req.Header.Set("Origin", "http://planee.test")
	req.Header.Set("Cookie", cookie)
	req.Header.Set("X-File-Name", url.PathEscape(name))
	for i := 0; i < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	response, err := server.Test(req, fiber.TestConfig{Timeout: 10 * time.Second, FailOnTimeout: true})
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	var result attachResult
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil || response.StatusCode != status {
		t.Fatalf("attach %q got %d %+v, want %d: %v", name, response.StatusCode, result, status, err)
	}
	return result
}

func TestAttachments(t *testing.T) {
	server, owner, workspace := openTestWorkspace(t, "Attachments")
	service := testService(t)
	var project, other, first, second struct{ ID string }
	invoke(t, server, owner, "POST", workspace+"/projects", map[string]string{"name": "Files"}, 201, &project)
	invoke(t, server, owner, "POST", workspace+"/projects", map[string]string{"name": "Other"}, 201, &other)
	path := workspace + "/projects/" + project.ID
	invoke(t, server, owner, "POST", path+"/tasks", map[string]string{"title": "First"}, 201, &first)
	invoke(t, server, owner, "POST", path+"/tasks", map[string]string{"title": "Second"}, 201, &second)
	task := path + "/tasks/" + first.ID
	join := func(name string) string {
		t.Helper()
		var invitation struct {
			Link string `json:"invitation_link"`
		}
		email := newID() + "@example.test"
		invoke(t, server, owner, "POST", workspace+"/invites", map[string]string{"email": email}, 201, &invitation)
		cookie, _ := verifyInvitation(t, server, invitation.Link, name, "")
		invoke(t, server, owner, "POST", path+"/invites", map[string]string{"email": email, "role": "contributor"}, 201, &invitation)
		cookie, _ = verifyInvitation(t, server, invitation.Link, "", cookie)
		return cookie
	}
	helper, colleague := join("Helper"), join("Colleague")
	open := func(target string) (http.Header, string) {
		t.Helper()
		response, err := request(server, helper, "GET", target, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		content, err := io.ReadAll(response.Body)
		if err != nil || response.StatusCode != 200 {
			t.Fatalf("open %s: %d %s %v", target, response.StatusCode, content, err)
		}
		return response.Header, string(content)
	}
	kept := func(t *testing.T, count int) []db.ListAttachmentsRow {
		t.Helper()
		var detail struct {
			Attachments []db.ListAttachmentsRow
		}
		invoke(t, server, owner, "GET", task, nil, 200, &detail)
		if len(detail.Attachments) != count {
			t.Fatalf("the task has %d attachments, want %d", len(detail.Attachments), count)
		}
		return detail.Attachments
	}

	t.Run("types and headers", func(t *testing.T) {
		const page = "<!doctype html><script>alert(1)</script>"
		const notes = "# سلام\n\n<script>alert(1)</script>\n\n[link](javascript:alert(1)) [site](https://example.test)\n\n| a | b |\n|---|---|\n| 1 | 2 |\n"
		for _, file := range []struct{ name, content, mediaType, contentType, disposition string }{
			{"picture.PNG", string(testPNG(t)), "image/png", "image/png", "inline"},
			{"photo.jpeg", "\xff\xd8\xff\xe0 photo", "image/jpeg", "image/jpeg", "inline"},
			{"moving.gif", "GIF89a", "image/gif", "image/gif", "inline"},
			{"modern.webp", "RIFF\x00\x00\x00\x00WEBPVP8 ", "image/webp", "image/webp", "inline"},
			{"گزارش نهایی.pdf", "%PDF-1.7", "application/pdf", "application/pdf", "inline"},
			{"page.html", page, "text/html", "text/html; charset=utf-8", "attachment"},
			{"notes.md", notes, "text/markdown", "text/html; charset=utf-8", "inline"},
		} {
			saved := attach(t, server, helper, task, file.name, []byte(file.content), 201)
			target := task + "/attachments/" + saved.ID
			header, content := open(target)
			if header.Get("Content-Type") != file.contentType || !strings.HasPrefix(header.Get("Content-Disposition"), file.disposition) ||
				header.Get("X-Content-Type-Options") != "nosniff" || header.Get("Cache-Control") != "no-store" {
				t.Errorf("%s has unexpected headers: %v", file.name, header)
			}
			if policy := header.Get("Content-Security-Policy"); strings.HasPrefix(policy, "sandbox; default-src 'none'") == (file.mediaType == "application/pdf") || strings.Contains(policy, "allow-") {
				t.Errorf("%s has the policy %q", file.name, policy)
			}
			if file.mediaType == "text/markdown" {
				if !strings.Contains(content, "<h1>سلام</h1>") || !strings.Contains(content, "<table>") || !strings.Contains(content, "https://example.test") ||
					strings.Contains(content, "<script") || strings.Contains(content, "javascript:") {
					t.Errorf("unexpected Markdown page: %s", content)
				}
			} else if content != file.content {
				t.Errorf("%s changed", file.name)
			}
			header, content = open(target + "?download")
			if content != file.content || !strings.HasPrefix(header.Get("Content-Disposition"), "attachment") || header.Get("Content-Security-Policy") == "" {
				t.Errorf("the download of %s differs: %v", file.name, header)
			}
			if file.name == "گزارش نهایی.pdf" && !strings.Contains(header.Get("Content-Disposition"), "filename*=utf-8''"+url.PathEscape(file.name)) {
				t.Errorf("the Persian name is lost: %s", header.Get("Content-Disposition"))
			}
		}
		if items := kept(t, 7); items[0].Name != "picture.PNG" || items[0].ActorName != "Helper" || items[0].MediaType != "image/png" {
			t.Fatalf("unexpected attachment: %+v", items[0])
		}
	})

	t.Run("large Markdown", func(t *testing.T) {
		target := path + "/tasks/" + second.ID
		content := strings.Repeat("[a](", maxRenderedText/4) + "\n"
		saved := attach(t, server, helper, target, "large.md", []byte(content), 201)
		if header, shown := open(target + "/attachments/" + saved.ID); header.Get("Content-Type") != "text/plain; charset=utf-8" || shown != content {
			t.Errorf("large Markdown should open as plain text: %v", header)
		}
	})

	t.Run("refused files", func(t *testing.T) {
		big := append([]byte("%PDF-"), make([]byte, agentapi.MaxAttachment-4)...)
		for _, file := range []struct {
			name    string
			content []byte
			status  int
			code    string
		}{
			{"drawing.svg", []byte("<svg/>"), 422, "attachmentType"},
			{"program.pdf.exe", []byte("%PDF-"), 422, "attachmentType"},
			{"noextension", []byte("text"), 422, "attachmentType"},
			{"page.png", []byte("<html><script>"), 422, "attachmentContent"},
			{"picture.gif", testPNG(t), 422, "attachmentContent"},
			{"binary.md", []byte("a\x00b"), 422, "attachmentContent"},
			{"latin.html", []byte("caf\xe9"), 422, "attachmentContent"},
			{"empty.md", nil, 422, "attachmentEmpty"},
			{"", []byte("text"), 422, "attachmentName"},
			{"../notes.md", []byte("text"), 422, "attachmentName"},
			{"a\r\nX-Injected: 1.md", []byte("text"), 422, "attachmentName"},
			{"gnp.\u202egnp.md", []byte("text"), 422, "attachmentName"},
			{strings.Repeat("n", 198) + ".md", []byte("text"), 422, "attachmentName"},
			{"big.pdf", big, 413, "attachmentSize"},
		} {
			if result := attach(t, server, helper, task, file.name, file.content, file.status); result.Code != file.code {
				t.Errorf("%q was refused with %q, want %q", file.name, result.Code, file.code)
			}
		}
		kept(t, 7)
		// The server stops reading here. Requests that are not uploads keep the small limit.
		for target, size := range map[string]int{task + "/attachments": agentapi.MaxUpload, task + "/comments": agentapi.MaxBody, task + "/attachments/" + newID(): agentapi.MaxBody} {
			if _, err := request(server, helper, "POST", target, strings.Repeat("a", size)); !errors.Is(err, fasthttp.ErrBodyTooLarge) {
				t.Errorf("%s accepted %d bytes: %v", target, size, err)
			}
		}
	})

	t.Run("access", func(t *testing.T) {
		id := kept(t, 7)[0].ID
		target := task + "/attachments/" + id
		attach(t, server, "", task, "notes.md", []byte("text"), 401)
		if result := attach(t, server, helper, task, "notes.md", []byte("text"), 403, "Origin", "https://elsewhere.test"); result.Code != "invalidOrigin" {
			t.Errorf("another origin got %q", result.Code)
		}
		invoke(t, server, "", "GET", target, nil, 401, nil)
		invoke(t, server, owner, "GET", path+"/tasks/"+second.ID+"/attachments/"+id, nil, 404, nil)
		invoke(t, server, owner, "GET", workspace+"/projects/"+other.ID+"/tasks/"+first.ID+"/attachments/"+id, nil, 404, nil)
		invoke(t, server, owner, "DELETE", path+"/tasks/"+second.ID+"/attachments/"+id, nil, 404, nil)
		var failure struct{ Code string }
		invoke(t, server, colleague, "DELETE", target, nil, 403, &failure)
		if failure.Code != "attachmentOwner" {
			t.Errorf("another Contributor got %q", failure.Code)
		}
		invoke(t, server, helper, "DELETE", target, nil, 204, nil)
		invoke(t, server, helper, "GET", target, nil, 404, nil)
		invoke(t, server, owner, "DELETE", task+"/attachments/"+kept(t, 6)[0].ID, nil, 204, nil)
		var detail struct {
			Task    db.Task
			Entries []db.ListEntriesRow
		}
		invoke(t, server, owner, "GET", task, nil, 200, &detail)
		if detail.Task.Version != 1 || detail.Entries[0].Body != "Deleted attachment photo.jpeg" || detail.Entries[len(detail.Entries)-2].Body != "Attached picture.PNG" {
			t.Errorf("unexpected version or activity: %d %+v", detail.Task.Version, detail.Entries)
		}
	})

	t.Run("limit and archive", func(t *testing.T) {
		for range maxTaskAttachments - 5 {
			attach(t, server, helper, task, "notes.md", []byte("text"), 201)
		}
		if result := attach(t, server, helper, task, "notes.md", []byte("text"), 422); result.Code != "attachmentCount" {
			t.Errorf("one file too many got %q", result.Code)
		}
		archive := func(table, id string, archived bool) {
			t.Helper()
			if _, err := service.pool.Exec(t.Context(), "UPDATE "+table+" SET archived = $2 WHERE id = $1", id, archived); err != nil {
				t.Fatal(err)
			}
		}
		target := path + "/tasks/" + second.ID
		saved := attach(t, server, helper, target, "notes.md", []byte("text"), 201)
		archive("tasks", second.ID, true)
		if result := attach(t, server, helper, target, "notes.md", []byte("text"), 409); result.Code != "restoreToAttach" {
			t.Errorf("an archived task got %q", result.Code)
		}
		archive("projects", project.ID, true)
		attach(t, server, helper, task, "notes.md", []byte("text"), 409)
		invoke(t, server, helper, "DELETE", target+"/attachments/"+saved.ID, nil, 409, nil)
		open(target + "/attachments/" + saved.ID)
	})
}
