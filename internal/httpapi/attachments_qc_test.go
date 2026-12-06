package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"testing"

	"wada-feedback/internal/httpapi"
	"wada-feedback/internal/service"
	"wada-feedback/internal/store"
)

func qcAttachmentServer(t *testing.T) (*httptest.Server, *http.Client, *captureMail) {
	t.Helper()
	st, err := store.Open(context.Background(), ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	cm := &captureMail{}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	svc := service.New(st, cm, service.Options{
		BaseURL: "http://example.test", SiteName: "Acme",
		SessionSecret: "test-secret-0123456789abcdef0123456789abcdef",
		UploadsDir:    t.TempDir(),
	}, log)
	ts := httptest.NewServer(httpapi.NewRouter(httpapi.Options{Service: svc, DB: st.DB, Log: log}))
	t.Cleanup(ts.Close)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	qcSignIn(t, client, ts.URL, cm, "author@example.com")
	return ts, client, cm
}

func qcSignIn(t *testing.T, client *http.Client, base string, cm *captureMail, email string) {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"email": email})
	res, err := client.Post(base+"/api/auth/magic-link", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	completeSignIn(t, client, base, cm.last.Body)
}

func qcUpload(t *testing.T, client *http.Client, base, filename string, data []byte) (*http.Response, map[string]any) {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, err := mw.CreateFormFile("file", filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fw.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	req, _ := http.NewRequest("POST", base+"/api/attachments", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("X-Requested-With", "fetch")
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(res.Body).Decode(&out)
	return res, out
}

func qcPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	img.Set(0, 0, color.RGBA{R: 10, G: 20, B: 30, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestAttachmentHTTPResponseHeadersAndRange(t *testing.T) {
	ts, client, _ := qcAttachmentServer(t)
	// The filename extension and part Content-Type are not trusted: this is a PNG.
	res, att := qcUpload(t, client, ts.URL, "payload.txt", qcPNG(t, 40, 30))
	if res.StatusCode != http.StatusCreated || att["mime"] != "image/png" {
		t.Fatalf("upload = %d %+v", res.StatusCode, att)
	}
	url, _ := att["url"].(string)
	if !strings.Contains(url, "?v=") {
		t.Fatalf("attachment URL is not versioned: %q", url)
	}

	res, err := client.Get(ts.URL + url)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("get attachment = %d", res.StatusCode)
	}
	if got := res.Header.Get("Content-Type"); got != "image/png" {
		t.Fatalf("Content-Type = %q", got)
	}
	if got := res.Header.Get("X-Content-Type-Options"); got != "nosniff" {
		t.Fatalf("X-Content-Type-Options = %q", got)
	}
	if got := res.Header.Get("Cache-Control"); got != "private, max-age=86400" {
		t.Fatalf("Cache-Control = %q", got)
	}
	if got := res.Header.Get("Content-Disposition"); got != "inline" {
		t.Fatalf("Content-Disposition = %q", got)
	}
	if len(body) == 0 {
		t.Fatal("empty attachment body")
	}

	req, _ := http.NewRequest("GET", ts.URL+url, nil)
	req.Header.Set("Range", "bytes=0-7")
	res, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	part, _ := io.ReadAll(res.Body)
	if res.StatusCode != http.StatusPartialContent || len(part) != 8 {
		t.Fatalf("range = %d, %d bytes", res.StatusCode, len(part))
	}
	if got := res.Header.Get("Content-Range"); !strings.HasPrefix(got, "bytes 0-7/") {
		t.Fatalf("Content-Range = %q", got)
	}
}

func TestAttachmentUploadOverBodyLimit(t *testing.T) {
	ts, client, _ := qcAttachmentServer(t)
	// Larger than MaxBytesReader allows for the whole multipart request.
	big := bytes.Repeat([]byte{0x42}, service.MaxUploadBytes+(128<<10))
	res, out := qcUpload(t, client, ts.URL, "big.png", big)
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("oversized upload = %d %+v", res.StatusCode, out)
	}
	if code := qcErrorCode(out); code != "file_too_large" {
		t.Fatalf("oversized upload code = %q, body %+v", code, out)
	}

	// Just over the file limit (but inside the multipart limit) is rejected too.
	over := bytes.Repeat([]byte{0x42}, service.MaxUploadBytes+1)
	res, out = qcUpload(t, client, ts.URL, "big.png", over)
	if res.StatusCode != http.StatusBadRequest || qcErrorCode(out) != "file_too_large" {
		t.Fatalf("over-file upload = %d %+v", res.StatusCode, out)
	}
}

func TestAttachmentUploadMalformedMultipart(t *testing.T) {
	ts, client, _ := qcAttachmentServer(t)
	req, _ := http.NewRequest("POST", ts.URL+"/api/attachments", strings.NewReader("not multipart"))
	req.Header.Set("Content-Type", "multipart/form-data") // no boundary
	req.Header.Set("X-Requested-With", "fetch")
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(res.Body).Decode(&out)
	if res.StatusCode != http.StatusBadRequest || qcErrorCode(out) != "invalid_image" {
		t.Fatalf("malformed multipart = %d %+v", res.StatusCode, out)
	}
}

func qcErrorCode(body map[string]any) string {
	e, _ := body["error"].(map[string]any)
	code, _ := e["code"].(string)
	return code
}

func TestAttachmentDownloadIsOwnerOnlyWhileDraft(t *testing.T) {
	ts, owner, cm := qcAttachmentServer(t)
	_, att := qcUpload(t, owner, ts.URL, "draft.png", qcPNG(t, 10, 10))
	if att["url"] == nil {
		t.Fatalf("upload response: %+v", att)
	}
	url := fmt.Sprintf("%s%s", ts.URL, att["url"])
	res, err := owner.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("owner draft = %d", res.StatusCode)
	}

	// A second signed-in member cannot read another member's unattached draft.
	jar, _ := cookiejar.New(nil)
	other := &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	qcSignIn(t, other, ts.URL, cm, "other@example.com")
	res, err = other.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusNotFound {
		t.Fatalf("other user draft = %d, want 404", res.StatusCode)
	}
}
