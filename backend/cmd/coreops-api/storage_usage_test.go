package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/ppdev28/CoreOps/backend/internal/adapters/linuxusage"
)

func TestStorageUsageAdminUsesFileExplorerScopeAndWorker(t *testing.T) {
	f := newFileFixture(t)
	worker := testSystemFilesWorker(t)
	f.files.systemRead = testSystemFilesClient(t, worker.handler())
	api := &API{files: f.files}
	f.handler = withAudit(f.audit, api.routes(f.auth, f.audit))
	defer api.terminals.Close()

	data := filepath.Join(worker.files.rootPath, "media")
	if err := os.Mkdir(data, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(data, "worker-only"), []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := f.auth.AddUser("operator", RoleOperator, testPassword); err != nil {
		t.Fatal(err)
	}
	operator, _, _, err := f.auth.Login("operator", testPassword, "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	const usage = "/api/v1/storage/usage"
	if w := f.request("GET", usage, nil, operator); w.Code != 403 {
		t.Fatalf("operator reached storage scan: %d", w.Code)
	}
	if w := f.request("GET", usage+"?path=/../media", nil, f.token); w.Code != 400 {
		t.Fatalf("path traversal status: %d", w.Code)
	}
	w := f.request("GET", usage+"?path=/", nil, f.token)
	var root linuxusage.Branch
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &root) != nil || len(root.Entries) != 1 || root.Entries[0].Name != "media" {
		t.Fatalf("scan through private socket: %d %s", w.Code, w.Body)
	}
	child := usage + "/" + root.Snapshot + "?node=" + strconv.Itoa(root.Entries[0].ID)
	if w := f.request("GET", child, nil, operator); w.Code != 403 {
		t.Fatalf("operator inspected a storage scan: %d", w.Code)
	}
	w = f.request("GET", child, nil, f.token)
	var branch linuxusage.Branch
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &branch) != nil || len(branch.Entries) != 1 ||
		branch.Entries[0].Name != "worker-only" || branch.Node.Bytes != root.Entries[0].Bytes {
		t.Fatalf("inspect using worker snapshot: %d %s", w.Code, w.Body)
	}
	log, err := os.ReadFile(f.audit.path)
	if err != nil || !bytes.Contains(log, []byte("scan disk usage /")) || bytes.Contains(log, []byte(root.Snapshot)) {
		t.Fatal("expected an audited scan request without its snapshot ID")
	}
}
