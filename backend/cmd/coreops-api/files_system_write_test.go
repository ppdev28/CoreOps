package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

func TestSystemWriterRequiresAdminAndPreservesFileSemantics(t *testing.T) {
	f := newFileFixture(t)
	worker := testSystemFilesWorker(t)
	root := worker.files.rootPath
	if err := os.Mkdir(filepath.Join(root, "vault"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/vault", filepath.Join(root, "alias")); err != nil {
		t.Fatal(err)
	}
	f.files.systemRead = testSystemFilesClient(t, worker.handler())
	f.files.systemWrite = testSystemFilesClient(t, worker.writeHandler())
	api := &API{files: f.files}
	f.handler = withAudit(f.audit, api.routes(f.auth, f.audit))
	defer api.terminals.Close()

	if err := f.auth.AddUser("operator", RoleOperator, testPassword); err != nil {
		t.Fatal(err)
	}
	operator, _, _, err := f.auth.Login("operator", testPassword, "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	target := "/api/v1/files/upload?path=/alias&name=report.txt"
	if w := f.request("POST", target, strings.NewReader("denied"), operator); w.Code != 403 {
		t.Fatalf("operator reached writer: %d", w.Code)
	}
	if w := f.request("POST", target, strings.NewReader("payload"), f.token); w.Code != 201 {
		t.Fatalf("upload: %d %s", w.Code, w.Body)
	}
	if w := f.request("POST", target, strings.NewReader("replacement"), f.token); w.Code != 409 {
		t.Fatalf("overwrite: %d %s", w.Code, w.Body)
	}
	if got, err := os.ReadFile(filepath.Join(root, "vault", "report.txt")); err != nil || string(got) != "payload" {
		t.Fatalf("unexpected stored file: %q %v", got, err)
	}
	tooLarge := io.LimitReader(strings.NewReader(strings.Repeat("x", 2048)), 2048)
	if w := f.request("POST", "/api/v1/files/upload?path=/alias&name=overflow", tooLarge, f.token); w.Code != 413 {
		t.Fatalf("oversized chunked upload: %d %s", w.Code, w.Body)
	}
	if _, err := os.Stat(filepath.Join(root, "vault", "overflow")); !os.IsNotExist(err) {
		t.Fatalf("partial upload was saved: %v", err)
	}
	w := f.request("GET", "/api/v1/files?path=/alias", nil, f.token)
	var listing fileListing
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &listing) != nil || listing.WriteAvailable == nil ||
		!*listing.WriteAvailable || len(listing.Entries) != 1 {
		t.Fatalf("listing with writer: %d %s", w.Code, w.Body)
	}
	payload := func(version string) io.Reader {
		encoded, _ := json.Marshal(map[string]string{"path": "/alias/report.txt", "version": version})
		return bytes.NewReader(encoded)
	}
	if w := f.request("DELETE", "/api/v1/files", payload(strings.Repeat("0", 64)), f.token); w.Code != 409 {
		t.Fatalf("stale delete version: %d %s", w.Code, w.Body)
	}
	if w := f.request("DELETE", "/api/v1/files", payload(listing.Entries[0].Version), f.token); w.Code != 200 {
		t.Fatalf("delete: %d %s", w.Code, w.Body)
	}
	if _, err := os.Stat(filepath.Join(root, "vault", "report.txt")); !os.IsNotExist(err) {
		t.Fatalf("file still exists: %v", err)
	}
	if data, err := os.ReadFile(f.audit.path); err != nil ||
		!bytes.Contains(data, []byte("Security dispatch requested delete file /alias/report.txt")) {
		t.Fatal("privileged mutation was not audited")
	}
}

func TestSystemWriterWithLinuxWriteCapabilities(t *testing.T) {
	if os.Getenv("COREOPS_TEST_DAC_WRITE") != "1" {
		t.Skip("run only in an isolated Linux process with CAP_DAC_OVERRIDE and CAP_FOWNER")
	}
	caps := [2]unix.CapUserData{}
	header := unix.CapUserHeader{Version: unix.LINUX_CAPABILITY_VERSION_3}
	if err := unix.Capget(&header, &caps[0]); err != nil {
		t.Fatal(err)
	}
	if caps[0].Effective != (1<<unix.CAP_DAC_OVERRIDE)|(1<<unix.CAP_FOWNER) || caps[1].Effective != 0 {
		t.Fatalf("unexpected effective capabilities: %#x %#x", caps[0].Effective, caps[1].Effective)
	}
	worker := testSystemFilesWorker(t)
	vault := filepath.Join(worker.files.rootPath, "vault")
	if err := os.Mkdir(vault, 0); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	request := httptest.NewRequest("POST", "/upload?path=/vault&name=fixture&limit=10&timeout=5s", strings.NewReader("text"))
	worker.writeHandler().ServeHTTP(w, request)
	if w.Code != 201 {
		t.Fatalf("upload in mode-000 directory: %d %s", w.Code, w.Body)
	}
	info, err := os.Stat(filepath.Join(vault, "fixture"))
	if err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(map[string]string{"path": "/vault/fixture", "version": fileVersion(info)})
	w = httptest.NewRecorder()
	worker.writeHandler().ServeHTTP(w, httptest.NewRequest("DELETE", "/delete", bytes.NewReader(body)))
	if w.Code != 200 {
		t.Fatalf("delete in mode-000 directory: %d %s", w.Code, w.Body)
	}
}
