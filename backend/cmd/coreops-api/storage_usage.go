package main

import (
	"encoding/hex"
	"errors"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"

	"github.com/ppdev28/CoreOps/backend/internal/adapters/linuxusage"
)

const storageUsagePath = "/storage/usage"

type storageUsage struct {
	files *FileExplorer
	local *linuxusage.Store
	open  func(string) (*os.File, error)
}

func newStorageUsage(files *FileExplorer, dataDir string, open func(string) (*os.File, error)) storageUsage {
	protected := []string{dataDir, filepath.Dir(funnelSocket), filepath.Dir(systemFilesSocket), filepath.Dir(systemFilesWriteSocket)}
	for _, name := range []string{
		usersFileName, sessionsFileName, ".identity.lock", auditFileName,
		terminalPasswordFile, terminalPasswordKeyFile, "security-monitor.json", ".audit.lock",
	} {
		protected = append(protected, filepath.Join(dataDir, name))
	}
	if open == nil && files != nil {
		open = func(relative string) (*os.File, error) {
			dir, err := files.root.OpenRoot(relative)
			if err != nil {
				return nil, err
			}
			defer dir.Close()
			return dir.Open(".")
		}
	}
	return storageUsage{files: files, local: linuxusage.NewStore(protected...), open: open}
}

func (u storageUsage) start(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	raw := r.URL.Query().Get("path")
	relative, err := filePath(raw)
	if err != nil || len(raw) > 4096 {
		writeError(w, 400, errors.New("invalid storage directory"))
		return
	}
	path := logicalPath(relative)
	setAuditDetail(r, "scan disk usage "+path)
	if u.open == nil {
		writeError(w, 503, errors.New("File Explorer is unavailable"))
		return
	}
	if u.files.systemRead != nil {
		u.forward(w, r, storageUsagePath, url.Values{"path": {path}})
		return
	}
	branch, err := u.local.Start(r.Context(), path, func() (*os.File, error) { return u.open(relative) })
	writeUsageBranch(w, branch, err)
}

func (u storageUsage) inspect(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	q := r.URL.Query()
	id := r.PathValue("snapshot")
	_, errID := hex.DecodeString(id)
	node, errNode := strconv.Atoi(q.Get("node"))
	offset := 0
	var errOffset error
	if q.Has("offset") {
		offset, errOffset = strconv.Atoi(q.Get("offset"))
	}
	if len(id) != 32 || errID != nil || errNode != nil || errOffset != nil || node < 0 || offset < 0 {
		writeError(w, 400, errors.New("invalid storage snapshot or directory reference"))
		return
	}
	if u.files != nil && u.files.systemRead != nil {
		u.forward(w, r, storageUsagePath+"/"+id, url.Values{"node": {strconv.Itoa(node)}, "offset": {strconv.Itoa(offset)}})
		return
	}
	branch, err := u.local.Get(id, node, offset)
	writeUsageBranch(w, branch, err)
}

func (u storageUsage) forward(w http.ResponseWriter, r *http.Request, endpoint string, query url.Values) {
	var branch linuxusage.Branch
	if err := u.files.systemRead.json(r.Context(), endpoint, query, &branch); err != nil {
		writeSystemFilesError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, branch)
}

func writeUsageBranch(w http.ResponseWriter, branch linuxusage.Branch, err error) {
	switch {
	case err == nil:
		writeJSON(w, http.StatusOK, branch)
	case errors.Is(err, linuxusage.ErrBusy):
		writeError(w, http.StatusTooManyRequests, err)
	case errors.Is(err, linuxusage.ErrExpired):
		writeError(w, http.StatusGone, err)
	case errors.Is(err, linuxusage.ErrProtected):
		writeError(w, http.StatusForbidden, err)
	case errors.Is(err, linuxusage.ErrDirectory):
		writeError(w, http.StatusNotFound, err)
	default:
		fileError(w, err)
	}
}
