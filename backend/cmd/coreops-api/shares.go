package main

import (
	"context"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/ppdev28/CoreOps/backend/internal/adapters/tailscalelocal"
	"github.com/ppdev28/CoreOps/backend/internal/security"
)

const (
	funnelSocket = "/run/coreops-funnel/download.sock"
	maxShares    = 16
	maxShareSize = 2 << 30
	maxShareDisk = 8 << 30
)

type shareRequest struct {
	Path      string `json:"path"`
	Version   string `json:"version"`
	ExpiresIn int    `json:"expiresIn"`
}

type fileShare struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Size      int64     `json:"size"`
	URL       string    `json:"url"`
	ExpiresAt time.Time `json:"expiresAt"`
	token     string
	file      *os.File
	modified  time.Time
	ctx       context.Context
	cancel    context.CancelFunc
}

type shareTunnel struct {
	url  string
	done <-chan struct{}
	stop func()
}

type shareManager struct {
	ctx       context.Context
	files     *FileExplorer
	dataDir   string
	check     func(context.Context) error
	start     func(context.Context) (*shareTunnel, error)
	mu        sync.Mutex
	shares    map[string]*fileShare
	bytes     int64
	tunnel    *shareTunnel
	serving   bool
	creating  chan struct{}
	checking  chan struct{}
	downloads chan struct{}
}

func newShareManager(ctx context.Context, files *FileExplorer, dir string) *shareManager {
	return &shareManager{
		ctx: ctx, files: files, dataDir: dir,
		check: tailscalelocal.CheckFunnel, start: func(ctx context.Context) (*shareTunnel, error) {
			session, err := tailscalelocal.StartFunnel(ctx)
			if err != nil {
				return nil, err
			}
			return &shareTunnel{url: session.URL, done: session.Done, stop: session.Close}, nil
		},
		shares: make(map[string]*fileShare), creating: make(chan struct{}, 1),
		checking: make(chan struct{}, 1), downloads: make(chan struct{}, 8),
	}
}

func (m *shareManager) run() {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			m.mu.Lock()
			m.expireLocked(time.Now())
			m.mu.Unlock()
		case <-m.ctx.Done():
			m.mu.Lock()
			for id := range m.shares {
				m.removeLocked(id)
			}
			m.stopIdleLocked()
			m.mu.Unlock()
			return
		}
	}
}

func (m *shareManager) removeLocked(id string) {
	s := m.shares[id]
	delete(m.shares, id)
	m.bytes -= s.Size
	s.cancel()
	_ = s.file.Close()
}

func (m *shareManager) stopIdleLocked() {
	if len(m.shares) == 0 && m.tunnel != nil {
		m.tunnel.stop()
	}
}

func (m *shareManager) expireLocked(now time.Time) {
	for id, s := range m.shares {
		if !now.Before(s.ExpiresAt) {
			m.removeLocked(id)
		}
	}
	m.stopIdleLocked()
}

// The packaged service inherits a socket created by systemd in a root-owned
// directory. The API account can accept requests but cannot retarget the proxy.
func inheritedFunnelListener() (net.Listener, error) {
	if os.Getenv("LISTEN_PID") != strconv.Itoa(os.Getpid()) || os.Getenv("LISTEN_FDS") != "1" ||
		os.Getenv("LISTEN_FDNAMES") != "coreops-funnel" {
		return nil, nil
	}
	fd := os.NewFile(3, "coreops-funnel")
	defer fd.Close()
	listener, err := net.FileListener(fd)
	if err != nil {
		return nil, err
	}
	if listener.Addr().Network() != "unix" || listener.Addr().String() != funnelSocket {
		listener.Close()
		return nil, errors.New("unexpected listener for Funnel file sharing")
	}
	return listener, nil
}

func (m *shareManager) listen(listener net.Listener) {
	server := &http.Server{
		Handler: http.HandlerFunc(m.download), ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout: 10 * time.Second, IdleTimeout: 15 * time.Second, MaxHeaderBytes: 8192,
	}
	m.mu.Lock()
	m.serving = true
	m.mu.Unlock()
	go func() {
		stop := context.AfterFunc(m.ctx, func() { _ = server.Close() })
		defer stop()
		_ = server.Serve(listener)
		m.mu.Lock()
		defer m.mu.Unlock()
		m.serving = false
		for id := range m.shares {
			m.removeLocked(id)
		}
		m.stopIdleLocked()
	}()
}

func (m *shareManager) openTunnel(ctx context.Context) error {
	tunnel, err := m.start(ctx)
	if err != nil {
		return err
	}
	m.tunnel = tunnel
	go func() {
		<-tunnel.done
		m.mu.Lock()
		defer m.mu.Unlock()
		for id := range m.shares {
			m.removeLocked(id)
		}
		m.tunnel = nil
	}()
	return nil
}

func (m *shareManager) list(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store, private")
	m.mu.Lock()
	m.expireLocked(time.Now())
	shares := make([]fileShare, 0, len(m.shares))
	for _, s := range m.shares {
		shares = append(shares, *s)
	}
	draining := m.tunnel != nil && len(shares) == 0
	serving := m.serving
	m.mu.Unlock()
	sort.Slice(shares, func(i, j int) bool { return shares[i].ExpiresAt.Before(shares[j].ExpiresAt) })
	reason := ""
	switch {
	case !serving:
		reason = errShareListener.Error()
	case draining:
		reason = "The previous Funnel is closing. Refresh shortly."
	case len(shares) == 0:
		select {
		case m.checking <- struct{}{}:
			if err := m.check(r.Context()); err != nil {
				reason = err.Error()
			}
			<-m.checking
		default:
			reason = "Checking Tailscale Funnel. Refresh shortly."
		}
	}
	writeJSON(w, http.StatusOK, struct {
		Ready  bool        `json:"ready"`
		Reason string      `json:"reason,omitempty"`
		Shares []fileShare `json:"shares"`
	}{reason == "", reason, shares})
}

func (m *shareManager) create(auth *AuthStore, audit *AuditLog) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store, private")
		var input shareRequest
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
		dec.DisallowUnknownFields()
		if dec.Decode(&input) != nil || dec.Decode(&struct{}{}) != io.EOF || r.URL.RawQuery != "" ||
			len(input.Path) > 4096 || !validShareHex(input.Version, 64) ||
			input.ExpiresIn < 300 || input.ExpiresIn > 86400 {
			writeError(w, 400, errors.New("provide a file from a fresh listing and an expiry from 5 minutes to 24 hours"))
			return
		}
		relative, err := filePath(input.Path)
		if err != nil || relative == "." || !fileName(path.Base(relative)) {
			writeError(w, 400, errors.New("invalid file path"))
			return
		}
		select {
		case m.creating <- struct{}{}:
			defer func() { <-m.creating }()
		default:
			writeError(w, 409, errors.New("another link is being created; try again shortly"))
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		file, info := m.copyShare(ctx, w, relative, input.Version)
		if file == nil {
			return
		}
		published := false
		defer func() {
			if !published {
				file.Close()
			}
		}()

		id, token := randomFileToken()[:32], randomFileToken()
		setAuditDetail(r, "create public file link id="+id)
		var share *fileShare
		guard := securityOperationGuard(auth, audit, r, "create public file link id="+id)
		err = guard(func() error {
			m.mu.Lock()
			defer m.mu.Unlock()
			m.expireLocked(time.Now())
			if len(m.shares) >= maxShares || m.bytes+info.Size() > maxShareDisk {
				return errShareCapacity
			}
			if !m.serving {
				return errShareListener
			}
			if m.ctx.Err() != nil || ctx.Err() != nil {
				return errors.New("Link creation timed out. Try again.")
			}
			if m.tunnel == nil {
				if err := m.openTunnel(ctx); err != nil {
					return err
				}
			} else if len(m.shares) == 0 {
				return errShareClosing
			}
			if ctx.Err() != nil || m.ctx.Err() != nil {
				m.stopIdleLocked()
				return errors.New("Link creation timed out. Try again.")
			}
			select {
			case <-m.tunnel.done:
				return errShareClosing
			default:
			}
			expires := time.Now().Add(time.Duration(input.ExpiresIn) * time.Second).UTC()
			shareCtx, closeShare := context.WithDeadline(m.ctx, expires)
			share = &fileShare{
				ID: id, Name: path.Base(relative), Size: info.Size(),
				URL: m.tunnel.url + "/download/" + id + "/" + token, ExpiresAt: expires,
				token: token, file: file, modified: info.ModTime(), ctx: shareCtx, cancel: closeShare,
			}
			m.shares[id] = share
			m.bytes += share.Size
			published = true
			return nil
		})
		if err != nil {
			shareActionError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, share)
	}
}

var (
	errShareListener = errors.New("The private download socket is unavailable. Use the packaged CoreOps system service")
	errShareCapacity = errors.New("the active file link limit or temporary storage budget has been reached")
	errShareClosing  = errors.New("the previous Funnel is closing; try again shortly")
	errShareMissing  = errors.New("file link has already expired or been revoked")
)

func shareActionError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, security.ErrPermission):
		writeError(w, 403, errors.New("administrator session required"))
	case errors.Is(err, security.ErrUnavailable):
		writeError(w, 503, errors.New("could not authorize and audit the public file operation"))
	case errors.Is(err, errShareCapacity), errors.Is(err, errShareClosing):
		writeError(w, 409, err)
	case errors.Is(err, errShareMissing):
		writeError(w, 404, err)
	default:
		writeError(w, 503, err)
	}
}

func validShareHex(s string, size int) bool {
	if len(s) != size {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}

func (m *shareManager) copyShare(ctx context.Context, w http.ResponseWriter, relative, version string) (*os.File, os.FileInfo) {
	source, err := m.files.openPreview(relative)
	if err != nil {
		fileError(w, err)
		return nil, nil
	}
	defer source.Close()
	info, err := source.Stat()
	if err != nil {
		fileError(w, err)
		return nil, nil
	}
	if !info.Mode().IsRegular() {
		writeError(w, 400, errors.New("only regular files can be shared"))
		return nil, nil
	}
	sourcePath, err := os.Readlink("/proc/self/fd/" + strconv.FormatUint(uint64(source.Fd()), 10))
	if err != nil || m.protected(sourcePath) || info.Sys().(*syscall.Stat_t).Nlink != 1 {
		writeError(w, 403, errors.New("CoreOps private files and files with hard links cannot be shared"))
		return nil, nil
	}
	if fileVersion(info) != version {
		writeError(w, 409, errors.New("file changed since it was listed; refresh the folder before sharing"))
		return nil, nil
	}
	if info.Size() > maxShareSize {
		writeError(w, 413, errors.New("file exceeds the 2 GiB limit for public links"))
		return nil, nil
	}
	m.mu.Lock()
	m.expireLocked(time.Now())
	serving := m.serving
	full := len(m.shares) >= maxShares || m.bytes+info.Size() > maxShareDisk
	m.mu.Unlock()
	if !serving {
		writeError(w, 503, errShareListener)
		return nil, nil
	}
	if full {
		writeError(w, 409, errShareCapacity)
		return nil, nil
	}

	copy, err := os.CreateTemp(m.dataDir, fileUploadPrefix+"share-")
	if err != nil {
		fileError(w, err)
		return nil, nil
	}
	if err = os.Remove(copy.Name()); err != nil {
		copy.Close()
		fileError(w, err)
		return nil, nil
	}
	if _, err = io.CopyN(copy, &shareReader{ctx, source}, info.Size()); err != nil {
		copy.Close()
		if errors.Is(err, io.EOF) {
			writeError(w, 409, errors.New("file changed while preparing the link"))
		} else if ctx.Err() != nil {
			writeError(w, 503, errors.New("preparing the file timed out"))
		} else {
			fileError(w, err)
		}
		return nil, nil
	}
	after, err := source.Stat()
	if err != nil || fileVersion(after) != version || after.Sys().(*syscall.Stat_t).Ctim != info.Sys().(*syscall.Stat_t).Ctim {
		copy.Close()
		writeError(w, 409, errors.New("file changed while preparing the link; refresh the folder before sharing"))
		return nil, nil
	}
	return copy, info
}

func (m *shareManager) protected(source string) bool {
	for _, dir := range []string{m.dataDir, "/etc/coreops", filepath.Dir(funnelSocket)} {
		absolute, err := filepath.Abs(dir)
		if err != nil {
			return true
		}
		if canonical, err := filepath.EvalSymlinks(absolute); err == nil {
			absolute = canonical
		} else if !errors.Is(err, os.ErrNotExist) {
			return true
		}
		relative, err := filepath.Rel(absolute, source)
		if err == nil && relative != ".." && !strings.HasPrefix(relative, "../") {
			return true
		}
	}
	return false
}

func (m *shareManager) revoke(auth *AuthStore, audit *AuditLog) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store, private")
		id := r.PathValue("id")
		if !validShareHex(id, 32) || r.URL.RawQuery != "" || r.ContentLength != 0 {
			writeError(w, 400, errors.New("invalid file link ID"))
			return
		}
		setAuditDetail(r, "revoke public file link id="+id)
		err := securityOperationGuard(auth, audit, r, "revoke public file link id="+id)(func() error {
			m.mu.Lock()
			defer m.mu.Unlock()
			m.expireLocked(time.Now())
			if _, ok := m.shares[id]; !ok {
				return errShareMissing
			}
			m.removeLocked(id)
			m.stopIdleLocked()
			return nil
		})
		if err != nil {
			shareActionError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}
}

type shareReader struct {
	ctx context.Context
	io.Reader
}

func (r *shareReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.Reader.Read(p)
}

// This handler only runs on the private Unix socket used by Funnel.
func (m *shareManager) download(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store, private")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	raw, ok := strings.CutPrefix(r.URL.EscapedPath(), "/download/")
	id, token, split := strings.Cut(raw, "/")
	if (r.Method != http.MethodGet && r.Method != http.MethodHead) || !ok || !split ||
		r.URL.RawQuery != "" || !validShareHex(id, 32) || !validShareHex(token, 64) {
		http.NotFound(w, r)
		return
	}
	m.mu.Lock()
	s := m.shares[id]
	if s == nil || s.ctx.Err() != nil || subtle.ConstantTimeCompare([]byte(s.token), []byte(token)) != 1 {
		m.mu.Unlock()
		http.NotFound(w, r)
		return
	}
	m.mu.Unlock()

	select {
	case m.downloads <- struct{}{}:
		defer func() { <-m.downloads }()
	default:
		w.Header().Set("Retry-After", "5")
		http.Error(w, "Too many downloads", http.StatusTooManyRequests)
		return
	}
	controller := http.NewResponseController(w)
	deadline := time.Now().Add(m.files.timeout)
	if s.ExpiresAt.Before(deadline) {
		deadline = s.ExpiresAt
	}
	_ = controller.SetWriteDeadline(deadline)
	deadlineSet := make(chan struct{})
	stop := context.AfterFunc(s.ctx, func() {
		_ = controller.SetWriteDeadline(time.Now())
		close(deadlineSet)
	})
	defer func() {
		if !stop() {
			<-deadlineSet
		}
	}()

	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": s.Name}))
	http.ServeContent(w, r, s.Name, s.modified, io.NewSectionReader(s.file, 0, s.Size))
}
