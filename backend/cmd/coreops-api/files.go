package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

const fileUploadPrefix = ".coreops-upload-"
const maxDirectoryEntries = 50000

// FileExplorer owns a descriptor-based root. os.Root keeps path resolution inside
// this directory even when another process changes directories or symlinks.
type FileExplorer struct {
	root        *os.Root
	rootPath    string
	maxUpload   int64
	timeout     time.Duration
	mu          sync.Mutex
	tickets     map[string]fileTicket
	stop        chan struct{}
	previews    chan struct{}
	privateDir  string
	systemRead  *systemFilesClient
	systemWrite *systemFilesClient
}
type fileTicket struct {
	file    *os.File
	system  *systemFile
	name    string
	session string
	expires time.Time
}

func (ticket fileTicket) close() {
	if ticket.file != nil {
		_ = ticket.file.Close()
	}
}

type fileEntry struct {
	Name     string    `json:"name"`
	Path     string    `json:"path"`
	Kind     string    `json:"kind"`
	Size     int64     `json:"size"`
	Modified time.Time `json:"modified"`
	Mode     string    `json:"mode"`
	Version  string    `json:"version,omitempty"`
}
type fileListing struct {
	Path           string      `json:"path"`
	Root           string      `json:"root"`
	Entries        []fileEntry `json:"entries"`
	Total          int         `json:"total"`
	Offset         int         `json:"offset"`
	Limit          int         `json:"limit"`
	MaxUploadBytes int64       `json:"maxUploadBytes"`
	WriteAvailable *bool       `json:"writeAvailable,omitempty"`
}

func newFileExplorer(rootPath string, maxUpload int64, timeout time.Duration) (*FileExplorer, error) {
	absolute, err := filepath.Abs(rootPath)
	if err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(absolute)
	if err != nil {
		return nil, err
	}
	f := &FileExplorer{root: root, rootPath: absolute, maxUpload: maxUpload, timeout: timeout, tickets: make(map[string]fileTicket), stop: make(chan struct{}), previews: make(chan struct{}, 4)}
	go func() {
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				f.mu.Lock()
				f.expireTickets()
				f.mu.Unlock()
			case <-f.stop:
				return
			}
		}
	}()
	return f, nil
}
func (f *FileExplorer) close() {
	close(f.stop)
	f.mu.Lock()
	defer f.mu.Unlock()
	for key, ticket := range f.tickets {
		ticket.close()
		delete(f.tickets, key)
	}
	f.root.Close()
}
func (f *FileExplorer) expireTickets() {
	for key, ticket := range f.tickets {
		if time.Now().After(ticket.expires) {
			ticket.close()
			delete(f.tickets, key)
		}
	}
}

// API paths are relative to the configured root, expressed with a leading slash.
// Reject traversal rather than silently normalizing it into a different target.
func filePath(raw string) (string, error) {
	if strings.ContainsAny(raw, "\\\x00") {
		return "", errors.New("invalid path")
	}
	for _, part := range strings.Split(raw, "/") {
		if part == ".." || strings.HasPrefix(part, fileUploadPrefix) {
			return "", errors.New("path is not accessible")
		}
	}
	clean := strings.TrimPrefix(path.Clean("/"+raw), "/")
	if clean == "" {
		clean = "."
	}
	return clean, nil
}
func fileName(name string) bool {
	return name != "" && name != "." && name != ".." && !strings.ContainsAny(name, "/\\\x00\r\n") && !strings.HasPrefix(name, fileUploadPrefix) && len(name) <= 255
}
func logicalPath(relative string) string {
	if relative == "." {
		return "/"
	}
	return "/" + relative
}
func fileError(w http.ResponseWriter, err error) {
	status, message := http.StatusInternalServerError, "filesystem operation failed"
	switch {
	case errors.Is(err, errSystemFileProtected):
		status, message = http.StatusForbidden, "CoreOps private state is protected."
	case errors.Is(err, errSystemFileType):
		status, message = http.StatusBadRequest, "only regular files are supported"
	case errors.Is(err, syscall.EROFS):
		status, message = http.StatusForbidden, "This filesystem is mounted read-only."
	case errors.Is(err, fs.ErrPermission):
		status, message = http.StatusForbidden, "Linux denied access to this path."
	case errors.Is(err, syscall.ELOOP), errors.Is(err, syscall.EXDEV), errors.Unwrap(err) != nil && errors.Unwrap(err).Error() == "path escapes from parent":
		status, message = http.StatusForbidden, "This symbolic link is outside the file explorer root or is unsafe."
	case errors.Is(err, fs.ErrNotExist):
		status, message = http.StatusNotFound, "file or directory no longer exists"
	case errors.Is(err, fs.ErrExist):
		status, message = http.StatusConflict, "a file with this name already exists; rename it before uploading"
	case errors.Is(err, syscall.ENOTDIR):
		status, message = http.StatusBadRequest, "path is not a directory"
	case errors.Is(err, syscall.ENOSPC), errors.Is(err, syscall.EDQUOT):
		status, message = http.StatusInsufficientStorage, "not enough space on the server"
	}
	writeError(w, status, errors.New(message))
}
func (f *FileExplorer) list(w http.ResponseWriter, r *http.Request) {
	if f.systemRead != nil {
		f.listSystemFiles(w, r)
		return
	}
	f.listWithDirectory(w, r, func(relative string) (*os.File, error) {
		return f.root.OpenFile(relative, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	})
}

func (f *FileExplorer) listWithDirectory(w http.ResponseWriter, r *http.Request, open func(string) (*os.File, error)) {
	w.Header().Set("Cache-Control", "no-store")
	relative, err := filePath(r.URL.Query().Get("path"))
	if err != nil {
		writeError(w, 400, err)
		return
	}
	setAuditDetail(r, "list "+logicalPath(relative))
	dir, err := open(relative)
	if err != nil {
		fileError(w, err)
		return
	}
	defer dir.Close()
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if offset < 0 {
		offset = 0
	}
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	query := strings.ToLower(r.URL.Query().Get("q"))
	hidden := r.URL.Query().Get("hidden") == "true"
	entries := make([]fileEntry, 0)
	scanned := 0
	for {
		batch, readErr := dir.ReadDir(256)
		if readErr != nil && readErr != io.EOF {
			fileError(w, readErr)
			return
		}
		for _, entry := range batch {
			scanned++
			if scanned > maxDirectoryEntries {
				writeError(w, 422, errors.New("directory exceeds 50,000 entries; open a smaller directory"))
				return
			}
			name := entry.Name()
			if strings.HasPrefix(name, fileUploadPrefix) || (!hidden && strings.HasPrefix(name, ".")) || !strings.Contains(strings.ToLower(name), query) {
				continue
			}
			info, err := entry.Info()
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			if err != nil {
				fileError(w, err)
				return
			}
			kind := "special"
			switch {
			case info.IsDir():
				kind = "directory"
			case info.Mode().IsRegular():
				kind = "file"
			case info.Mode()&os.ModeSymlink != 0:
				kind = "symlink"
			}
			entries = append(entries, fileEntry{Name: name, Path: logicalPath(path.Join(relative, name)), Kind: kind, Size: info.Size(), Modified: info.ModTime(), Mode: info.Mode().String(), Version: fileVersion(info)})
		}
		if r.Context().Err() != nil {
			return
		}
		if readErr == io.EOF {
			break
		}
	}
	sortBy, descending := r.URL.Query().Get("sort"), r.URL.Query().Get("order") == "desc"
	slices.SortFunc(entries, func(a, b fileEntry) int {
		if (a.Kind == "directory") != (b.Kind == "directory") {
			if a.Kind == "directory" {
				return -1
			}
			return 1
		}
		cmp := 0
		switch sortBy {
		case "size":
			if a.Size < b.Size {
				cmp = -1
			} else if a.Size > b.Size {
				cmp = 1
			}
		case "modified":
			cmp = a.Modified.Compare(b.Modified)
		}
		if cmp == 0 {
			cmp = strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
			if cmp == 0 {
				cmp = strings.Compare(a.Name, b.Name)
			}
		}
		if descending {
			return -cmp
		}
		return cmp
	})
	total := len(entries)
	offset = min(offset, total)
	writeJSON(w, 200, fileListing{Path: logicalPath(relative), Root: f.rootPath, Entries: entries[offset:min(offset+limit, total)], Total: total, Offset: offset, Limit: limit, MaxUploadBytes: f.maxUpload})
}

func (f *FileExplorer) upload(w http.ResponseWriter, r *http.Request) {
	f.uploadTo(w, r, f.root.OpenRoot, false)
}

func (f *FileExplorer) uploadTo(w http.ResponseWriter, r *http.Request, openParent func(string) (*os.Root, error), elevated bool) {
	relative, err := filePath(r.URL.Query().Get("path"))
	name := r.URL.Query().Get("name")
	if err != nil || !fileName(name) {
		writeError(w, 400, errors.New("invalid destination path or filename"))
		return
	}
	setAuditDetail(r, "upload "+logicalPath(path.Join(relative, name)))
	if f.privateTerminalFile(path.Join(relative, name), nil) {
		writeError(w, 403, errors.New("terminal password storage cannot be changed through Files"))
		return
	}
	if r.ContentLength > f.maxUpload {
		writeError(w, 413, errors.New("file exceeds the upload size limit"))
		return
	}
	// Pin the destination directory for the entire transfer and publish using
	// linkat: a completed upload appears atomically and never replaces a file.
	dir, err := openParent(relative)
	if err != nil {
		fileError(w, err)
		return
	}
	defer dir.Close()
	dirFile, err := dir.Open(".")
	if err != nil {
		fileError(w, err)
		return
	}
	defer dirFile.Close()
	fd := int(dirFile.Fd())
	temporary := fileUploadPrefix + randomFileToken()
	var file *os.File
	if elevated {
		// Keep the staging inode unnamed: a user controlling the destination
		// directory cannot replace it before the privileged link operation.
		temporaryFD, openErr := unix.Openat(fd, ".", unix.O_TMPFILE|unix.O_WRONLY|unix.O_CLOEXEC, 0600)
		if errors.Is(openErr, syscall.EOPNOTSUPP) || errors.Is(openErr, syscall.EINVAL) {
			writeError(w, 409, errors.New("this filesystem does not support safe system-wide uploads"))
			return
		}
		if openErr != nil {
			fileError(w, openErr)
			return
		}
		file = os.NewFile(uintptr(temporaryFD), name)
	} else {
		file, err = dir.OpenFile(temporary, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			fileError(w, err)
			return
		}
		defer dir.Remove(temporary)
	}
	defer file.Close()
	controller := http.NewResponseController(w)
	_ = controller.SetReadDeadline(time.Now().Add(f.timeout))
	_ = controller.SetWriteDeadline(time.Now().Add(f.timeout))
	r.Body = http.MaxBytesReader(w, r.Body, f.maxUpload)
	_, err = io.Copy(file, r.Body)
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeError(w, 413, errors.New("file exceeds the upload size limit"))
		} else if errors.Is(err, syscall.ENOSPC) || errors.Is(err, syscall.EDQUOT) {
			fileError(w, err)
		} else {
			writeError(w, 400, errors.New("upload interrupted; no file was saved"))
		}
		return
	}
	if r.Context().Err() != nil {
		return
	}
	if err = file.Sync(); err != nil {
		fileError(w, err)
		return
	}
	if elevated {
		// Following this procfs link links the pinned inode. The destination
		// still uses a no-replacement link and a pinned directory descriptor.
		err = unix.Linkat(unix.AT_FDCWD, "/proc/self/fd/"+strconv.FormatUint(uint64(file.Fd()), 10), fd, name, unix.AT_SYMLINK_FOLLOW)
	} else if err = file.Close(); err == nil {
		err = unix.Linkat(fd, temporary, fd, name, 0)
	}
	if err != nil {
		fileError(w, err)
		return
	}
	writeJSON(w, 201, map[string]string{"path": logicalPath(path.Join(relative, name))})
}
func randomFileToken() string {
	var data [32]byte
	if _, err := rand.Read(data[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(data[:])
}

// Mint a short-lived, single-use capability. The browser/Android save handler
// streams the download directly to disk without putting the file in a JS blob
// or exposing the session token in a URL.
func (f *FileExplorer) downloadTicket(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 8192)
	var input struct {
		Path string `json:"path"`
	}
	if json.NewDecoder(r.Body).Decode(&input) != nil {
		writeError(w, 400, errors.New("invalid download request"))
		return
	}
	relative, err := filePath(input.Path)
	if err != nil {
		writeError(w, 400, err)
		return
	}
	setAuditDetail(r, "download ticket "+logicalPath(relative))
	if f.systemRead != nil {
		file, err := f.systemRead.metadata(r.Context(), relative)
		if err != nil {
			writeSystemFilesError(w, err)
			return
		}
		f.addFileTicket(w, r, fileTicket{system: &file, name: file.Name})
		return
	}
	file, err := f.root.OpenFile(relative, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		fileError(w, err)
		return
	}
	info, err := file.Stat()
	if err != nil {
		file.Close()
		fileError(w, err)
		return
	}
	if !info.Mode().IsRegular() {
		file.Close()
		writeError(w, 400, errors.New("only regular files can be downloaded"))
		return
	}
	if f.privateTerminalFile(relative, info) {
		file.Close()
		writeError(w, 403, errors.New("terminal password storage cannot be downloaded"))
		return
	}
	f.addFileTicket(w, r, fileTicket{file: file, name: info.Name()})
}

func (f *FileExplorer) addFileTicket(w http.ResponseWriter, r *http.Request, ticket fileTicket) {
	token := randomFileToken()
	f.mu.Lock()
	defer f.mu.Unlock()
	f.expireTickets()
	if len(f.tickets) >= 128 {
		ticket.close()
		writeError(w, 429, errors.New("too many pending downloads; try again in a minute"))
		return
	}
	ticket.session = bearerToken(r)
	ticket.expires = time.Now().Add(5 * time.Minute)
	f.tickets[token] = ticket
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, map[string]string{"ticket": token})
}
func (f *FileExplorer) download(auth *AuthStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		f.mu.Lock()
		f.expireTickets()
		ticket, ok := f.tickets[r.URL.Query().Get("ticket")]
		if ok {
			delete(f.tickets, r.URL.Query().Get("ticket"))
		}
		f.mu.Unlock()
		if !ok {
			writeError(w, 401, errors.New("download link expired or already used; start a new download"))
			return
		}
		defer ticket.close()
		user, ok := auth.Authenticate(ticket.session)
		if !ok || user.Role != RoleAdmin {
			writeError(w, 401, errors.New("session expired"))
			return
		}
		if entry, ok := r.Context().Value(auditCtxKey).(*auditEntry); ok {
			entry.User = user.Name
			entry.Role = user.Role
		}
		setAuditDetail(r, "download "+ticket.name)
		if ticket.system != nil {
			f.downloadSystemFile(w, r, *ticket.system)
			return
		}
		info, err := ticket.file.Stat()
		if err != nil {
			fileError(w, err)
			return
		}
		_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(f.timeout))
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": ticket.name}))
		http.ServeContent(w, r, ticket.name, info.ModTime(), ticket.file)
	}
}

func filesUploadLimit() (int64, error) {
	value := envString("COREOPS_FILES_MAX_UPLOAD_BYTES", "10737418240")
	limit, err := strconv.ParseInt(value, 10, 64)
	if err != nil || limit < 1 {
		return 0, fmt.Errorf("invalid COREOPS_FILES_MAX_UPLOAD_BYTES: %q", value)
	}
	return limit, nil
}
