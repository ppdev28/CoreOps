package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

const systemFilesSocket = "/run/coreops-files-read/read.sock"
const systemFilesDataDir = "/var/lib/coreops"

var errSystemFileProtected = errors.New("CoreOps private state is protected")
var errSystemFileType = errors.New("only regular files are supported")
var errSystemFilesUnavailable = errors.New("System-wide reading is unavailable. Check coreops-files-read.socket on the server")

type systemFilesClient struct{ client *http.Client }

type systemFile struct {
	Path    string `json:"path"`
	Name    string `json:"name"`
	Version string `json:"version"`
}

type systemFilesError struct {
	status  int
	message string
}

func (e systemFilesError) Error() string { return e.message }

func newSystemFilesClient(socket string) *systemFilesClient {
	return &systemFilesClient{client: newSystemFilesHTTPClient(socket, 12*time.Second)}
}

func newSystemFilesHTTPClient(socket string, responseTimeout time.Duration) *http.Client {
	dialer := net.Dialer{Timeout: 2 * time.Second}
	transport := &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return dialer.DialContext(ctx, "unix", socket)
		},
		ResponseHeaderTimeout: responseTimeout,
		IdleConnTimeout:       15 * time.Second,
		MaxConnsPerHost:       12,
	}
	return &http.Client{Transport: transport,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func (c *systemFilesClient) request(ctx context.Context, method, endpoint string, query url.Values, headers http.Header) (*http.Response, error) {
	u := url.URL{Scheme: "http", Host: "coreops-files-read", Path: endpoint, RawQuery: query.Encode()}
	req, err := http.NewRequestWithContext(ctx, method, u.String(), nil)
	if err != nil {
		return nil, errSystemFilesUnavailable
	}
	for _, name := range []string{"Range", "If-Range"} {
		if value := headers.Get(name); value != "" {
			req.Header.Set(name, value)
		}
	}
	response, err := c.client.Do(req)
	if err != nil {
		return nil, errSystemFilesUnavailable
	}
	if response.StatusCode >= 200 && response.StatusCode < 300 {
		return response, nil
	}
	defer response.Body.Close()
	var report ErrorResponse
	if response.StatusCode >= 400 && response.StatusCode < 600 &&
		json.NewDecoder(io.LimitReader(response.Body, 4096)).Decode(&report) == nil && report.Error != "" {
		return nil, systemFilesError{response.StatusCode, report.Error}
	}
	if response.StatusCode == http.StatusRequestedRangeNotSatisfiable {
		return nil, systemFilesError{response.StatusCode, "The requested byte range is not available"}
	}
	return nil, errSystemFilesUnavailable
}

func writeSystemFilesError(w http.ResponseWriter, err error) {
	var remote systemFilesError
	if errors.As(err, &remote) {
		writeError(w, remote.status, err)
		return
	}
	writeError(w, http.StatusServiceUnavailable, errSystemFilesUnavailable)
}

func (c *systemFilesClient) json(ctx context.Context, endpoint string, query url.Values, dest any) error {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	response, err := c.request(ctx, http.MethodGet, endpoint, query, nil)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if err := json.NewDecoder(io.LimitReader(response.Body, 12<<20)).Decode(dest); err != nil {
		return errSystemFilesUnavailable
	}
	return nil
}

func (c *systemFilesClient) metadata(ctx context.Context, relative string) (systemFile, error) {
	var file systemFile
	err := c.json(ctx, "/metadata", url.Values{"path": {logicalPath(relative)}}, &file)
	return file, err
}

func (f *FileExplorer) listSystemFiles(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	q := r.URL.Query()
	relative, err := filePath(q.Get("path"))
	if err != nil || len(q.Get("path")) > 4096 {
		writeError(w, http.StatusBadRequest, errors.New("invalid directory path"))
		return
	}
	setAuditDetail(r, "list system directory "+logicalPath(relative))
	var listing fileListing
	if err := f.systemRead.json(r.Context(), "/list", q, &listing); err != nil {
		writeSystemFilesError(w, err)
		return
	}
	// Report the active writer’s access independently of the read worker.
	// This is advisory and never replaces write-time checks.
	writable := false
	if f.systemWrite != nil {
		var access struct{ Writable bool }
		writable = f.systemWrite.json(r.Context(), "/writable", url.Values{"path": {logicalPath(relative)}}, &access) == nil && access.Writable
	} else if root, err := f.root.OpenRoot(relative); err == nil {
		defer root.Close()
		writable = unix.Faccessat(unix.AT_FDCWD, logicalPath(relative), unix.W_OK|unix.R_OK|unix.X_OK, unix.AT_EACCESS) == nil
	}
	listing.MaxUploadBytes = f.maxUpload
	listing.WriteAvailable = &writable
	writeJSON(w, http.StatusOK, listing)
}

func (f *FileExplorer) previewSystemFile(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	q := r.URL.Query()
	relative, err := filePath(q.Get("path"))
	if err != nil || len(q.Get("path")) > 4096 {
		writeError(w, http.StatusBadRequest, errors.New("invalid file path"))
		return
	}
	setAuditDetail(r, "preview system file "+logicalPath(relative))
	var preview filePreview
	if err := f.systemRead.json(r.Context(), "/preview", q, &preview); err != nil {
		writeSystemFilesError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, preview)
}

func (f *FileExplorer) downloadSystemFile(w http.ResponseWriter, r *http.Request, file systemFile) {
	ctx, cancel := context.WithTimeout(r.Context(), min(f.timeout, time.Hour))
	defer cancel()
	query := url.Values{"path": {file.Path}, "version": {file.Version}}
	response, err := f.systemRead.request(ctx, r.Method, "/download", query, r.Header)
	if err != nil {
		writeSystemFilesError(w, err)
		return
	}
	defer response.Body.Close()
	for _, name := range []string{"Content-Type", "Content-Length", "Content-Disposition", "Content-Range", "Accept-Ranges", "Last-Modified", "X-Content-Type-Options"} {
		if value := response.Header.Get(name); value != "" {
			w.Header().Set(name, value)
		}
	}
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(min(f.timeout, time.Hour)))
	w.WriteHeader(response.StatusCode)
	if r.Method != http.MethodHead {
		_, _ = io.Copy(w, response.Body)
	}
}

// The read-only worker uses a pinned root for resolution and pins each target
// before reopening it. It rejects procfs magic links and never opens a special
// file for I/O, even if an entry changes between validation and read.
type systemFilesReader struct {
	root  *os.File
	files *FileExplorer
}

func (s systemFilesReader) open(relative string, directory bool) (*os.File, error) {
	return s.openWithFlags(relative, directory, 0)
}

func (s systemFilesReader) openWithFlags(relative string, directory bool, flags uint64) (*os.File, error) {
	if len(relative) > 4096 {
		return nil, syscall.ENAMETOOLONG
	}
	fd, err := unix.Openat2(int(s.root.Fd()), relative, &unix.OpenHow{
		Flags:   unix.O_PATH | unix.O_CLOEXEC | flags,
		Resolve: unix.RESOLVE_IN_ROOT | unix.RESOLVE_NO_MAGICLINKS,
	})
	if err != nil {
		return nil, err
	}
	handle := os.NewFile(uintptr(fd), relative)
	defer handle.Close()
	info, err := handle.Stat()
	if err != nil {
		return nil, err
	}
	if directory && !info.IsDir() {
		return nil, syscall.ENOTDIR
	}
	if !directory && !info.Mode().IsRegular() {
		return nil, errSystemFileType
	}
	fdPath := "/proc/self/fd/" + strconv.Itoa(fd)
	resolved, err := os.Readlink(fdPath)
	if err != nil {
		return nil, err
	}
	for _, blocked := range []string{systemFilesDataDir, "/etc/coreops"} {
		if resolved == blocked || strings.HasPrefix(resolved, blocked+"/") {
			return nil, errSystemFileProtected
		}
	}
	if !directory && (s.files.privateTerminalFile(relative, info) || protectedSystemFileInfo(info)) {
		return nil, errSystemFileProtected
	}
	readFD, err := unix.Open(fdPath, unix.O_RDONLY|unix.O_CLOEXEC|unix.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(readFD), resolved), nil
}

func protectedSystemFileInfo(info os.FileInfo) bool {
	for _, path := range []string{
		filepath.Join(systemFilesDataDir, usersFileName),
		filepath.Join(systemFilesDataDir, sessionsFileName),
		filepath.Join(systemFilesDataDir, ".identity.lock"),
		filepath.Join(systemFilesDataDir, auditFileName),
		"/etc/coreops/coreops.env",
	} {
		if actual, err := os.Stat(path); err == nil && os.SameFile(info, actual) {
			return true
		}
	}
	return false
}

func (s systemFilesReader) handler() http.Handler {
	openFile := func(relative string) (*os.File, error) { return s.open(relative, false) }
	mux := http.NewServeMux()
	mux.HandleFunc("GET /list", func(w http.ResponseWriter, r *http.Request) {
		s.files.listWithDirectory(w, r, func(relative string) (*os.File, error) {
			return s.open(relative, true)
		})
	})
	mux.HandleFunc("GET /preview", s.files.previewWithOpen(systemFilesDataDir, openFile))
	mux.HandleFunc("GET /metadata", func(w http.ResponseWriter, r *http.Request) {
		s.serveFile(w, r, true)
	})
	mux.HandleFunc("GET /download", func(w http.ResponseWriter, r *http.Request) {
		s.serveFile(w, r, false)
	})
	mux.HandleFunc("GET /share-source", s.serveShareSource)
	usage := newStorageUsage(s.files, systemFilesDataDir, func(relative string) (*os.File, error) { return s.open(relative, true) })
	mux.HandleFunc("GET "+storageUsagePath, usage.start)
	mux.HandleFunc("GET "+storageUsagePath+"/{snapshot}", usage.inspect)
	slots := make(chan struct{}, 12)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store, private")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		select {
		case slots <- struct{}{}:
			defer func() { <-slots }()
		default:
			writeError(w, http.StatusTooManyRequests, errors.New("System file reader is busy"))
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func (s systemFilesReader) serveFile(w http.ResponseWriter, r *http.Request, metadata bool) {
	q := r.URL.Query()
	relative, err := filePath(q.Get("path"))
	if err != nil || relative == "." || len(relative) > 4096 {
		writeError(w, http.StatusBadRequest, errors.New("invalid file path"))
		return
	}
	file, err := s.open(relative, false)
	if err != nil {
		fileError(w, err)
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		fileError(w, err)
		return
	}
	version := fileVersion(info)
	if metadata {
		writeJSON(w, http.StatusOK, systemFile{Path: logicalPath(relative), Name: info.Name(), Version: version})
		return
	}
	if version == "" || q.Get("version") != version {
		writeError(w, http.StatusConflict, errors.New("File changed before downloading; create a new download"))
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": info.Name()}))
	http.ServeContent(w, r, info.Name(), info.ModTime(), file)
}

func (s systemFilesReader) serveShareSource(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	relative, err := filePath(q.Get("path"))
	version := q.Get("version")
	if err != nil || relative == "." || !validShareHex(version, 64) {
		writeError(w, 400, errors.New("provide a file from a fresh directory listing"))
		return
	}
	file, err := s.openWithFlags(relative, false, unix.O_NOFOLLOW)
	if err != nil {
		fileError(w, err)
		return
	}
	defer file.Close()
	info, err := checkShareSource(file, systemFilesDataDir, version)
	if err != nil {
		writeShareSourceError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("X-Coreops-Share-Size", strconv.FormatInt(info.Size(), 10))
	w.Header().Set("Last-Modified", info.ModTime().UTC().Format(http.TimeFormat))
	w.Header().Set("Trailer", shareVerifiedTrailer)
	// Flush headers before starting disk I/O. Only a complete, verified
	// stream carries the trailer, including when the file is empty.
	if err = http.NewResponseController(w).Flush(); err != nil {
		return
	}
	if _, err = io.CopyN(w, file, info.Size()); err == nil && shareSourceUnchanged(file, info, version) {
		w.Header().Set(shareVerifiedTrailer, version)
	}
}

func runSystemFilesWorker(writer bool) error {
	name, socket := "coreops-files-read", systemFilesSocket
	if writer {
		name, socket = "coreops-files-write", systemFilesWriteSocket
	}
	listener, err := inheritedUnixListener(name, socket)
	if err != nil {
		return err
	}
	if listener == nil {
		return errors.New("system file worker requires its private systemd socket")
	}
	defer listener.Close()
	root, err := os.Open("/")
	if err != nil {
		return err
	}
	defer root.Close()
	files, err := newFileExplorer("/", 1, time.Hour)
	if err != nil {
		return err
	}
	defer files.close()
	files.privateDir = systemFilesDataDir
	reader := systemFilesReader{root: root, files: files}
	handler := reader.handler()
	if writer {
		handler = reader.writeHandler()
	}
	server := &http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout: 10 * time.Second, IdleTimeout: 15 * time.Second, WriteTimeout: time.Hour,
		MaxHeaderBytes: 16 << 10}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	closeServer := context.AfterFunc(ctx, func() { _ = server.Close() })
	defer closeServer()
	if err := server.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
