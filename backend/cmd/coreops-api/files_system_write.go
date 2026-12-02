package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/ppdev28/CoreOps/backend/internal/security"
	"golang.org/x/sys/unix"
)

const systemFilesWriteSocket = "/run/coreops-files-write/write.sock"

var errSystemFilesWriteUnavailable = errors.New("System-wide writing is unavailable. Check coreops-files-write.socket on the server")

func writeSystemFilesWriteError(w http.ResponseWriter, err error) {
	if errors.Is(err, errSystemFilesUnavailable) {
		err = errSystemFilesWriteUnavailable
	}
	var report systemFilesError
	if errors.As(err, &report) {
		writeError(w, report.status, err)
	} else {
		writeError(w, http.StatusServiceUnavailable, err)
	}
}

func (f *FileExplorer) mutateSystemFiles(auth *AuthStore, audit *AuditLog, endpoint string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		q := r.URL.Query()
		body, size := io.Reader(r.Body), r.ContentLength
		operation := "upload"
		if endpoint == "/delete" {
			operation = "delete file"
			raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 8192))
			var selection struct{ Path string }
			if err != nil || json.Unmarshal(raw, &selection) != nil || r.URL.RawQuery != "" {
				writeError(w, 400, errors.New("provide path and the version from a fresh directory listing"))
				return
			}
			q = url.Values{"path": {selection.Path}}
			body, size = bytes.NewReader(raw), int64(len(raw))
		}
		relative, err := filePath(q.Get("path"))
		if err != nil || len(relative) > 4096 || (endpoint == "/upload" && !fileName(q.Get("name"))) {
			writeError(w, 400, errors.New("invalid destination path or filename"))
			return
		}
		detail := operation + " " + logicalPath(path.Join(relative, q.Get("name")))
		setAuditDetail(r, detail)
		if err = securityOperationGuard(auth, audit, r, detail)(func() error { return nil }); err != nil {
			if errors.Is(err, security.ErrPermission) {
				writeError(w, 403, errors.New("administrator session required"))
			} else {
				writeError(w, 503, errors.New("could not authorize and audit the system file operation"))
			}
			return
		}

		timeout := 15 * time.Second
		if endpoint == "/upload" {
			if size > f.maxUpload {
				writeError(w, 413, errors.New("file exceeds the upload size limit"))
				return
			}
			timeout = f.timeout
			q.Set("limit", strconv.FormatInt(f.maxUpload, 10))
			q.Set("timeout", timeout.String())
			controller := http.NewResponseController(w)
			_ = controller.SetReadDeadline(time.Now().Add(timeout))
			_ = controller.SetWriteDeadline(time.Now().Add(timeout))
		} else {
			q = nil
		}
		ctx, cancel := context.WithTimeout(r.Context(), timeout)
		defer cancel()
		target := url.URL{Scheme: "http", Host: "coreops-files-write", Path: endpoint, RawQuery: q.Encode()}
		request, err := http.NewRequestWithContext(ctx, r.Method, target.String(), body)
		if err != nil {
			writeSystemFilesWriteError(w, errSystemFilesWriteUnavailable)
			return
		}
		request.ContentLength = size
		reply, err := f.systemWrite.client.Do(request)
		if err != nil {
			writeSystemFilesWriteError(w, errSystemFilesWriteUnavailable)
			return
		}
		defer reply.Body.Close()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(reply.StatusCode)
		_, _ = io.Copy(w, io.LimitReader(reply.Body, 8192))
	}
}

func (s systemFilesReader) writableParent(relative string) (*os.Root, error) {
	dir, err := s.open(relative, true)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	for _, exclusive := range []string{"/run/coreops-files-read", "/run/coreops-files-write", path.Dir(funnelSocket)} {
		if dir.Name() == exclusive || strings.HasPrefix(dir.Name(), exclusive+"/") {
			return nil, errSystemFileProtected
		}
	}
	var stat unix.Statfs_t
	if err := unix.Fstatfs(int(dir.Fd()), &stat); err != nil {
		return nil, err
	}
	if stat.Flags&unix.ST_RDONLY != 0 {
		return nil, unix.EROFS
	}
	return os.OpenRoot("/proc/self/fd/" + strconv.FormatUint(uint64(dir.Fd()), 10))
}

func (s systemFilesReader) writeHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /writable", func(w http.ResponseWriter, r *http.Request) {
		relative, err := filePath(r.URL.Query().Get("path"))
		if err != nil {
			writeError(w, 400, errors.New("invalid directory path"))
			return
		}
		parent, err := s.writableParent(relative)
		if err == nil {
			parent.Close()
		}
		writeJSON(w, 200, map[string]bool{"writable": err == nil})
	})
	mux.HandleFunc("DELETE /delete", s.files.removeFrom(systemFilesDataDir, s.writableParent))
	mux.HandleFunc("POST /upload", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		limit, limitErr := strconv.ParseInt(q.Get("limit"), 10, 64)
		timeout, timeoutErr := time.ParseDuration(q.Get("timeout"))
		if limitErr != nil || limit <= 0 || timeoutErr != nil || timeout <= 0 {
			writeError(w, 400, errors.New("invalid transfer limits"))
			return
		}
		file := &FileExplorer{root: s.files.root, privateDir: systemFilesDataDir, maxUpload: limit, timeout: timeout}
		file.uploadTo(w, r, s.writableParent, true)
	})
	slots := make(chan struct{}, 4)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case slots <- struct{}{}:
			defer func() { <-slots }()
		default:
			writeError(w, 429, errors.New("System file writer is busy"))
			return
		}
		mux.ServeHTTP(w, r)
	})
}
