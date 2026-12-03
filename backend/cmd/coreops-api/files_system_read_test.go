package main

import (
	"bytes"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ppdev28/CoreOps/backend/internal/adapters/linuxusage"

	"golang.org/x/sys/unix"
)

func TestSystemFileReadsKeepDownloadsBoundToAdmin(t *testing.T) {
	f := newFileFixture(t)
	readerRoot := t.TempDir()
	if err := os.Mkdir(filepath.Join(readerRoot, "vault"), 0700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(readerRoot, "vault", "note.txt")
	if err := os.WriteFile(file, []byte("private file contents"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/vault", filepath.Join(readerRoot, "alias")); err != nil {
		t.Fatal(err)
	}
	if err := unix.Mkfifo(filepath.Join(readerRoot, "vault", "pipe"), 0600); err != nil {
		t.Fatal(err)
	}
	root, err := os.Open(readerRoot)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	files, err := newFileExplorer(readerRoot, 1, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	defer files.close()
	worker := systemFilesReader{root: root, files: files}
	socket := filepath.Join(t.TempDir(), "read.sock")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	server := &http.Server{Handler: worker.handler()}
	go func() { _ = server.Serve(listener) }()
	defer server.Close()

	f.files.systemRead = newSystemFilesClient(socket)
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
	target := "/api/v1/files?path=/alias"
	if w := f.request("GET", target, nil, operator); w.Code != 403 {
		t.Fatalf("operator reached system reader: %d", w.Code)
	}
	w := f.request("GET", target, nil, f.token)
	var listing fileListing
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &listing) != nil || len(listing.Entries) != 2 ||
		listing.Entries[0].Name != "note.txt" || listing.WriteAvailable == nil || *listing.WriteAvailable {
		t.Fatalf("bad system listing: %d %s", w.Code, w.Body)
	}
	w = f.request("GET", "/api/v1/files/preview?path=/alias/note.txt&version="+listing.Entries[0].Version, nil, f.token)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "private file contents") {
		t.Fatalf("preview: %d %s", w.Code, w.Body)
	}
	w = f.request("POST", "/api/v1/files/download-ticket", bytes.NewBufferString(`{"path":"/vault/pipe"}`), f.token)
	if w.Code != 400 {
		t.Fatalf("system reader opened a named pipe: %d", w.Code)
	}
	ticket := f.ticket(t, "/alias/note.txt")
	r := httptest.NewRequest("GET", "/api/v1/files/download?ticket="+ticket, nil)
	r.Header.Set("Range", "bytes=0-6")
	w = httptest.NewRecorder()
	f.handler.ServeHTTP(w, r)
	if w.Code != 206 || w.Body.String() != "private" || !strings.Contains(w.Header().Get("Content-Disposition"), "attachment") {
		t.Fatalf("range download: %d %s", w.Code, w.Body)
	}
	if w := f.request("GET", "/api/v1/files/download?ticket="+ticket, nil, ""); w.Code != 401 {
		t.Fatalf("system download token was reused: %d", w.Code)
	}
	ticket = f.ticket(t, "/vault/note.txt")
	if err := os.WriteFile(file, []byte("new contents"), 0600); err != nil {
		t.Fatal(err)
	}
	if w := f.request("GET", "/api/v1/files/download?ticket="+ticket, nil, ""); w.Code != 409 {
		t.Fatalf("changed file downloaded: %d", w.Code)
	}
	ticket = f.ticket(t, "/vault/note.txt")
	if err := f.auth.Logout(f.token); err != nil {
		t.Fatal(err)
	}
	if w := f.request("GET", "/api/v1/files/download?ticket="+ticket, nil, ""); w.Code != 401 {
		t.Fatalf("revoked session still downloaded a system file: %d", w.Code)
	}
	w = httptest.NewRecorder()
	worker.handler().ServeHTTP(w, httptest.NewRequest("DELETE", "/download?path=/vault/note.txt", nil))
	if w.Code != 405 {
		t.Fatalf("worker accepted a write method: %d", w.Code)
	}
}

func TestSystemReaderDoesNotOpenCoreOpsPrivateState(t *testing.T) {
	fixture := t.TempDir()
	if err := os.MkdirAll(filepath.Join(fixture, "var/lib/coreops"), 0700); err != nil {
		t.Fatal(err)
	}
	// The package's real directory boundary is tested below. Use symbolic
	// links for the escape test because resolving them must remain rooted.
	if err := os.Symlink("/etc/passwd", filepath.Join(fixture, "outside")); err != nil {
		t.Fatal(err)
	}
	root, err := os.Open(fixture)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	reader := systemFilesReader{root: root}
	if file, err := reader.open("outside", false); err == nil {
		file.Close()
		t.Fatal("absolute link escaped the reader root")
	}
	hostRoot, err := os.Open("/")
	if err != nil {
		t.Fatal(err)
	}
	defer hostRoot.Close()
	reader.root = hostRoot
	if _, err := os.Stat("/etc/coreops"); err == nil {
		if file, err := reader.open("etc/coreops", true); err != errSystemFileProtected {
			if file != nil {
				file.Close()
			}
			t.Fatalf("private CoreOps configuration directory: %v", err)
		}
	}
}

func TestSystemReaderWithLinuxReadCapability(t *testing.T) {
	if os.Getenv("COREOPS_TEST_DAC_READ_SEARCH") != "1" {
		t.Skip("run only in an isolated Linux process with CAP_DAC_READ_SEARCH")
	}
	caps := [2]unix.CapUserData{}
	header := unix.CapUserHeader{Version: unix.LINUX_CAPABILITY_VERSION_3}
	if err := unix.Capget(&header, &caps[0]); err != nil {
		t.Fatal(err)
	}
	if caps[0].Effective != 1<<unix.CAP_DAC_READ_SEARCH || caps[1].Effective != 0 {
		t.Fatalf("test needs exactly CAP_DAC_READ_SEARCH: %#x %#x", caps[0].Effective, caps[1].Effective)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "root-private.txt")
	if err := os.WriteFile(path, []byte("only a disposable fixture"), 0); err != nil {
		t.Fatal(err)
	}
	root, err := os.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	files, err := newFileExplorer(dir, 1, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	defer files.close()
	reader := systemFilesReader{root: root, files: files}
	w := httptest.NewRecorder()
	reader.serveFile(w, httptest.NewRequest("GET", "/metadata?path=/root-private.txt", nil), true)
	var file systemFile
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &file) != nil {
		t.Fatalf("mode-000 metadata: %d %s", w.Code, w.Body)
	}
	w = httptest.NewRecorder()
	reader.serveFile(w, httptest.NewRequest("GET", "/download?path=/root-private.txt&version="+file.Version, nil), false)
	if w.Code != 200 || w.Body.String() != "only a disposable fixture" {
		t.Fatalf("mode-000 read: %d %s", w.Code, w.Body)
	}
	if err := os.WriteFile(path, []byte("must fail"), 0); err == nil {
		t.Fatal("read capability unexpectedly bypassed write permission")
	}
	private := filepath.Join(dir, "private")
	if err := os.Mkdir(private, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(private, "data"), []byte("disk usage fixture"), 0); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(private, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(private, 0700); err != nil {
			t.Error(err)
		}
	})
	w = httptest.NewRecorder()
	reader.handler().ServeHTTP(w, httptest.NewRequest("GET", storageUsagePath+"?path=/private", nil))
	var branch linuxusage.Branch
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &branch) != nil || len(branch.Entries) != 1 ||
		branch.Entries[0].Name != "data" || branch.Node.Incomplete {
		t.Fatalf("disk usage under mode-000 directory: %d %s", w.Code, w.Body)
	}
}

func testSystemFilesWorker(t *testing.T) systemFilesReader {
	t.Helper()
	directory := t.TempDir()
	root, err := os.Open(directory)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { root.Close() })
	files, err := newFileExplorer(directory, 1, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(files.close)
	return systemFilesReader{root: root, files: files}
}

func testSystemFilesClient(t *testing.T, handler http.Handler) *systemFilesClient {
	t.Helper()
	socket := filepath.Join(t.TempDir(), "io")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	server := &http.Server{Handler: handler}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { server.Close() })
	client := newSystemFilesClient(socket)
	t.Cleanup(client.client.CloseIdleConnections)
	return client
}
