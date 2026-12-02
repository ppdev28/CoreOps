package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func shareFixture(t *testing.T) (*fileFixture, *shareManager, string) {
	t.Helper()
	f := newFileFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	m := newShareManager(ctx, f.files, f.auth.dir)
	listener, err := net.Listen("unix", filepath.Join(t.TempDir(), "d"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	m.listen(listener)
	m.check = func(context.Context) error { return nil }
	m.start = func(context.Context) (*shareTunnel, error) {
		done := make(chan struct{})
		var once sync.Once
		return &shareTunnel{
			url: "https://node.example.ts.net:10000", done: done,
			stop: func() { once.Do(func() { close(done) }) },
		}, nil
	}
	api := &API{files: f.files, shares: m}
	f.handler = withAudit(f.audit, api.routes(f.auth, f.audit))
	t.Cleanup(api.terminals.Close)
	t.Cleanup(cancel)
	go m.run()
	return f, m, listener.Addr().String()
}

func sharePayload(t *testing.T, name, actual string) io.Reader {
	t.Helper()
	info, err := os.Stat(actual)
	if err != nil {
		t.Fatal(err)
	}
	body, err := json.Marshal(shareRequest{Path: name, Version: fileVersion(info), ExpiresIn: 300})
	if err != nil {
		t.Fatal(err)
	}
	return bytes.NewReader(body)
}

func TestShareDownloadSnapshotAndRevocation(t *testing.T) {
	f, m, socket := shareFixture(t)
	filename := "report.html"
	original := filepath.Join(f.root, filename)
	content := "<html>demo</html>"
	if err := os.WriteFile(original, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	add := func() fileShare {
		t.Helper()
		w := f.request("POST", "/api/v1/shares", sharePayload(t, "/"+filename, original), f.token)
		if w.Code != 201 {
			t.Fatalf("create: %d %s", w.Code, w.Body)
		}
		var share fileShare
		if err := json.Unmarshal(w.Body.Bytes(), &share); err != nil {
			t.Fatal(err)
		}
		return share
	}
	share := add()
	if err := os.WriteFile(original, []byte("new private version"), 0600); err != nil {
		t.Fatal(err)
	}
	other := add() // Keep the tunnel alive while verifying the first link is revoked.
	target, err := url.Parse(share.URL)
	if err != nil {
		t.Fatal(err)
	}
	transport := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", socket)
	}}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 3 * time.Second}
	get := func(path, rangeHeader string) (*http.Response, string) {
		t.Helper()
		r, _ := http.NewRequest("GET", "http://share"+path, nil)
		r.Header.Set("Range", rangeHeader)
		resp, err := client.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		return resp, string(body)
	}
	resp, body := get(target.Path, "")
	if resp.StatusCode != 200 || body != content ||
		resp.Header.Get("Content-Type") != "application/octet-stream" ||
		resp.Header.Get("Content-Disposition") != "attachment; filename=report.html" ||
		resp.Header.Get("Cache-Control") != "no-store, private" {
		t.Fatalf("unexpected public download: %d %s", resp.StatusCode, body)
	}
	resp, body = get(target.Path, "bytes=6-9")
	if resp.StatusCode != 206 || body != "demo" {
		t.Fatalf("range: %d %q", resp.StatusCode, body)
	}
	for _, path := range []string{"/", "/api/v1/health", target.Path[:len(target.Path)-64] + strings.Repeat("0", 64)} {
		if resp, _ := get(path, ""); resp.StatusCode != 404 {
			t.Fatalf("download socket exposed an unexpected route: %s (%d)", path, resp.StatusCode)
		}
	}
	if w := f.request("GET", target.Path, nil, f.token); w.Code != 404 {
		t.Fatalf("management API served a public link: %d", w.Code)
	}
	if w := f.request("DELETE", "/api/v1/shares/"+share.ID, nil, f.token); w.Code != 200 {
		t.Fatalf("revoke: %d %s", w.Code, w.Body)
	}
	if resp, _ := get(target.Path, ""); resp.StatusCode != 404 {
		t.Fatalf("revoked link returned %d", resp.StatusCode)
	}
	m.mu.Lock()
	m.shares[other.ID].ExpiresAt = time.Now().Add(-time.Second)
	m.expireLocked(time.Now())
	done := m.tunnel.done
	m.mu.Unlock()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("idle tunnel was not stopped")
	}
	if audit, err := os.ReadFile(f.audit.path); err != nil || bytes.Contains(audit, []byte(share.URL)) ||
		!bytes.Contains(audit, []byte("revoke public file link id="+share.ID)) {
		t.Fatal("share audit missing or contains the public URL")
	}
}

func TestShareBlocksRolesPrivateFilesAndAuditFailure(t *testing.T) {
	f, _, _ := shareFixture(t)
	if err := f.auth.AddUser("operator", RoleOperator, testPassword); err != nil {
		t.Fatal(err)
	}
	operator, _, _, err := f.auth.Login("operator", testPassword, "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	for _, method := range []string{"GET", "POST", "DELETE"} {
		url := "/api/v1/shares"
		if method == "DELETE" {
			url += "/" + strings.Repeat("0", 32)
		}
		if w := f.request(method, url, nil, ""); w.Code != 401 {
			t.Fatalf("%s anonymous: %d", method, w.Code)
		}
		if w := f.request(method, url, nil, operator); w.Code != 403 {
			t.Fatalf("%s operator: %d", method, w.Code)
		}
	}
	alias := filepath.Join(f.root, "identity")
	if err := os.Link(filepath.Join(f.auth.dir, usersFileName), alias); err != nil {
		t.Fatal(err)
	}
	if w := f.request("POST", "/api/v1/shares", sharePayload(t, "/identity", alias), f.token); w.Code != 403 {
		t.Fatalf("identity hard link: %d %s", w.Code, w.Body)
	}
	file := filepath.Join(f.root, "safe.txt")
	if err := os.WriteFile(file, []byte("demo"), 0600); err != nil {
		t.Fatal(err)
	}
	stale := sharePayload(t, "/safe.txt", file)
	if err := os.WriteFile(file, []byte("edited"), 0600); err != nil {
		t.Fatal(err)
	}
	if w := f.request("POST", "/api/v1/shares", stale, f.token); w.Code != 409 {
		t.Fatalf("stale file: %d %s", w.Code, w.Body)
	}
	if err := os.Symlink("safe.txt", filepath.Join(f.root, "link")); err != nil {
		t.Fatal(err)
	}
	if w := f.request("POST", "/api/v1/shares", sharePayload(t, "/link", file), f.token); w.Code != 403 {
		t.Fatalf("symbolic link: %d %s", w.Code, w.Body)
	}
	f.audit.path = filepath.Join(file, "audit")
	if w := f.request("POST", "/api/v1/shares", sharePayload(t, "/safe.txt", file), f.token); w.Code != 503 {
		t.Fatalf("audit failure: %d %s", w.Code, w.Body)
	}
	if w := f.request("GET", "/api/v1/shares", nil, f.token); w.Code != 200 || !strings.Contains(w.Body.String(), `"shares":[]`) {
		t.Fatalf("audit failure still published a link: %d %s", w.Code, w.Body)
	}
}

func TestShareSystemSnapshotChecksSourceAndCompleteness(t *testing.T) {
	f, m, _ := shareFixture(t)
	worker := testSystemFilesWorker(t)
	f.files.systemRead = testSystemFilesClient(t, worker.handler())
	original := filepath.Join(worker.files.rootPath, "private file")
	const contents = "contents only readable by the worker fixture"
	if err := os.WriteFile(original, []byte(contents), 0600); err != nil {
		t.Fatal(err)
	}
	selection := sharePayload(t, "/private file", original)
	if w := f.request("POST", "/api/v1/shares", selection, f.token); w.Code != 201 {
		t.Fatalf("share via system reader: %d %s", w.Code, w.Body)
	}
	m.mu.Lock()
	for _, share := range m.shares {
		if actual, err := io.ReadAll(io.NewSectionReader(share.file, 0, share.Size)); err != nil || string(actual) != contents {
			t.Errorf("wrong snapshot: %q, %v", actual, err)
		}
	}
	m.mu.Unlock()
	empty := filepath.Join(worker.files.rootPath, "empty")
	if err := os.WriteFile(empty, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if w := f.request("POST", "/api/v1/shares", sharePayload(t, "/empty", empty), f.token); w.Code != 201 {
		t.Fatalf("share empty file via system reader: %d %s", w.Code, w.Body)
	}
	stale := sharePayload(t, "/private file", original)
	if err := os.WriteFile(original, []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	if w := f.request("POST", "/api/v1/shares", stale, f.token); w.Code != 409 {
		t.Fatalf("stale version: %d %s", w.Code, w.Body)
	}
	if err := os.Symlink("private file", filepath.Join(worker.files.rootPath, "alias")); err != nil {
		t.Fatal(err)
	}
	if w := f.request("POST", "/api/v1/shares", sharePayload(t, "/alias", original), f.token); w.Code != 400 {
		t.Fatalf("symbolic link was accepted: %d %s", w.Code, w.Body)
	}
	if err := os.Link(original, filepath.Join(worker.files.rootPath, "hardlink")); err != nil {
		t.Fatal(err)
	}
	if w := f.request("POST", "/api/v1/shares", sharePayload(t, "/private file", original), f.token); w.Code != 403 {
		t.Fatalf("hard-linked original was accepted: %d %s", w.Code, w.Body)
	}
	f.files.systemRead = testSystemFilesClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("X-Coreops-Share-Size", "4")
		w.Header().Set("Last-Modified", time.Now().UTC().Format(http.TimeFormat))
		w.Header().Set("Trailer", shareVerifiedTrailer)
		_, _ = io.WriteString(w, "data")
	}))
	if w := f.request("POST", "/api/v1/shares", sharePayload(t, "/private file", original), f.token); w.Code != 409 {
		t.Fatalf("unverified copy was accepted: %d %s", w.Code, w.Body)
	}
}
