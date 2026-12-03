// Package linuxusage takes bounded, metadata-only snapshots of Linux disk usage.
package linuxusage

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/unix"
)

const (
	maxEntries   = 200000
	maxDepth     = 64
	scanTimeout  = 8 * time.Second
	snapshotTTL  = 10 * time.Minute
	maxSnapshots = 3
	pageSize     = 50
)

var (
	ErrBusy      = errors.New("A disk usage scan is already running. Try again shortly.")
	ErrExpired   = errors.New("This disk usage snapshot has expired. Scan the directory again.")
	ErrDirectory = errors.New("Directory was not found in the disk usage snapshot.")
	ErrProtected = errors.New("This directory is outside the disk usage scan scope.")
)

type Node struct {
	ID               int    `json:"id"`
	Name             string `json:"name"`
	Bytes            uint64 `json:"bytes"`
	Directory        bool   `json:"directory"`
	ChildCount       int    `json:"childCount"`
	Incomplete       bool   `json:"incomplete"`
	CountedElsewhere bool   `json:"countedElsewhere,omitempty"`
}

type Branch struct {
	Snapshot string    `json:"snapshot"`
	Path     string    `json:"path"`
	Scanned  time.Time `json:"scannedAt"`
	Node     Node      `json:"node"`
	Entries  []Node    `json:"entries"`
	Offset   int       `json:"offset"`
	Visited  int       `json:"visited"`
	Limited  bool      `json:"limited"`
}

type directory struct {
	node    Node
	entries []Node
}

type snapshot struct {
	id, path    string
	at          time.Time
	directories map[int]*directory
	visited     int
	limited     bool
}

type Store struct {
	gate      chan struct{}
	mu        sync.Mutex
	snapshots []*snapshot
	protected []string
}

func NewStore(protected ...string) *Store {
	return &Store{
		gate:      make(chan struct{}, 1),
		protected: append(protected, "/proc", "/sys", "/dev", "/etc/coreops", "/var/lib/coreops"),
	}
}

// Start acquires the scan slot before opening the selected directory. The caller
// supplies an opener that confines the path to its authorized file explorer root.
func (s *Store) Start(ctx context.Context, path string, open func() (*os.File, error)) (Branch, error) {
	select {
	case s.gate <- struct{}{}:
		defer func() { <-s.gate }()
	default:
		return Branch{}, ErrBusy
	}
	dir, err := open()
	if err != nil {
		return Branch{}, err
	}
	defer dir.Close()
	result, err := scan(ctx, path, dir, s.protected)
	if err != nil {
		return Branch{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.snapshots = append(s.snapshots, result)
	if len(s.snapshots) > maxSnapshots {
		s.snapshots = append([]*snapshot(nil), s.snapshots[1:]...)
	}
	return result.branch(0, 0)
}

func (s *Store) Get(id string, node, offset int) (Branch, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, snap := range s.snapshots {
		if snap.id == id && time.Since(snap.at) <= snapshotTTL {
			return snap.branch(node, offset)
		}
	}
	return Branch{}, ErrExpired
}

func (s *snapshot) branch(id, offset int) (Branch, error) {
	dir := s.directories[id]
	if dir == nil {
		return Branch{}, ErrDirectory
	}
	offset = min(max(0, offset), len(dir.entries))
	entries := dir.entries[offset:min(offset+pageSize, len(dir.entries))]
	if entries == nil {
		entries = []Node{}
	}
	return Branch{s.id, s.path, s.at, dir.node, entries, offset, s.visited, s.limited}, nil
}

type fileID struct {
	major, minor uint32
	inode        uint64
}

func identity(stat unix.Statx_t) fileID {
	return fileID{stat.Dev_major, stat.Dev_minor, stat.Ino}
}

type walker struct {
	ctx       context.Context
	result    *snapshot
	mount     unix.Statx_t
	protected map[fileID]bool
	seenLinks map[fileID]bool
}

func statAt(dir int, name string, extra int) (unix.Statx_t, error) {
	var stat unix.Statx_t
	err := unix.Statx(dir, name, extra|unix.AT_SYMLINK_NOFOLLOW|unix.AT_NO_AUTOMOUNT|unix.AT_STATX_DONT_SYNC, unix.STATX_BASIC_STATS|unix.STATX_MNT_ID, &stat)
	return stat, err
}

func scan(ctx context.Context, path string, dir *os.File, protected []string) (*snapshot, error) {
	root, err := statAt(int(dir.Fd()), "", unix.AT_EMPTY_PATH)
	if err != nil {
		return nil, err
	}
	if root.Mode&unix.S_IFMT != unix.S_IFDIR {
		return nil, unix.ENOTDIR
	}
	ctxScan, cancel := context.WithTimeout(ctx, scanTimeout)
	defer cancel()
	var token [16]byte
	if _, err := rand.Read(token[:]); err != nil {
		return nil, err
	}
	result := &snapshot{id: hex.EncodeToString(token[:]), path: path, directories: make(map[int]*directory)}
	walk := walker{ctxScan, result, root, make(map[fileID]bool), make(map[fileID]bool)}
	var canonical []string
	for _, name := range protected {
		if name == "" {
			continue
		}
		resolved, err := filepath.EvalSymlinks(name)
		if err != nil {
			continue
		}
		canonical = append(canonical, resolved)
		if stat, err := statAt(unix.AT_FDCWD, resolved, 0); err == nil {
			walk.protected[identity(stat)] = true
		}
	}
	resolved, err := os.Readlink("/proc/self/fd/" + strconv.FormatUint(uint64(dir.Fd()), 10))
	if err != nil {
		return nil, err
	}
	for _, name := range canonical {
		if resolved == name || strings.HasPrefix(resolved, name+"/") {
			return nil, ErrProtected
		}
	}
	// The same protected directory can be reachable through a bind mount.
	if walk.protected[identity(root)] {
		return nil, ErrProtected
	}
	for parent := filepath.Dir(resolved); parent != "/"; parent = filepath.Dir(parent) {
		if stat, err := statAt(unix.AT_FDCWD, parent, 0); err == nil && walk.protected[identity(stat)] {
			return nil, ErrProtected
		}
	}
	top := Node{ID: 0, Name: path, Bytes: root.Blocks * 512, Directory: true}
	walk.readDirectory(dir, top, 0)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	result.at = time.Now().UTC()
	return result, nil
}

func (w *walker) sameMount(stat unix.Statx_t) bool {
	if (w.mount.Mask & stat.Mask & unix.STATX_MNT_ID) != 0 {
		return stat.Mnt_id == w.mount.Mnt_id
	}
	return stat.Dev_major == w.mount.Dev_major && stat.Dev_minor == w.mount.Dev_minor
}

func (w *walker) readDirectory(file *os.File, node Node, depth int) Node {
	dir := &directory{node: node}
	w.result.directories[node.ID] = dir
	defer func() {
		sort.Slice(dir.entries, func(i, j int) bool {
			a, b := dir.entries[i], dir.entries[j]
			if a.Bytes != b.Bytes {
				return a.Bytes > b.Bytes
			}
			return a.Name < b.Name
		})
	}()
	if depth >= maxDepth {
		w.result.limited = true
		dir.node.Incomplete = true
		return dir.node
	}
	fd := int(file.Fd())
	for {
		if w.exhausted() {
			dir.node.Incomplete = true
			return dir.node
		}
		entries, err := file.Readdirnames(128)
		for _, name := range entries {
			if w.exhausted() {
				dir.node.Incomplete = true
				return dir.node
			}
			w.result.visited++
			stat, statErr := statAt(fd, name, 0)
			if statErr != nil {
				dir.node.Incomplete = true
				continue
			}
			if !w.sameMount(stat) || w.protected[identity(stat)] {
				continue
			}
			kind := stat.Mode & unix.S_IFMT
			if kind != unix.S_IFDIR && kind != unix.S_IFREG {
				continue
			}
			child := Node{ID: w.result.visited, Name: name, Bytes: stat.Blocks * 512, Directory: kind == unix.S_IFDIR}
			if child.Directory {
				child = w.descend(fd, child, stat, depth+1)
			} else if stat.Nlink > 1 {
				key := identity(stat)
				if w.seenLinks[key] {
					child.Bytes = 0
					child.CountedElsewhere = true
				}
				w.seenLinks[key] = true
			}
			dir.entries = append(dir.entries, child)
			dir.node.Bytes += child.Bytes
			dir.node.Incomplete = dir.node.Incomplete || child.Incomplete
			dir.node.ChildCount++
		}
		if err != nil {
			dir.node.Incomplete = dir.node.Incomplete || !errors.Is(err, io.EOF)
			return dir.node
		}
	}
}

func (w *walker) exhausted() bool {
	if w.ctx.Err() == nil && w.result.visited < maxEntries {
		return false
	}
	w.result.limited = true
	return true
}

func (w *walker) descend(parent int, node Node, expected unix.Statx_t, depth int) Node {
	fd, err := unix.Openat(parent, node.Name, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err == nil {
		file := os.NewFile(uintptr(fd), node.Name)
		defer file.Close()
		stat, statErr := statAt(fd, "", unix.AT_EMPTY_PATH)
		if statErr == nil && w.sameMount(stat) && identity(stat) == identity(expected) {
			return w.readDirectory(file, node, depth)
		}
	}
	node.Incomplete = true
	w.result.directories[node.ID] = &directory{node: node}
	return node
}
