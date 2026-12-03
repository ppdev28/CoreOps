package linuxusage

import (
	"context"
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestUsageCountsAllocatedBlocksAndKeepsSortedBranches(t *testing.T) {
	root := t.TempDir()
	data := filepath.Join(root, "data")
	hidden := filepath.Join(root, "internal")
	for _, dir := range []string{data, hidden} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	big := filepath.Join(data, "video")
	content := make([]byte, 96<<10)
	if _, err := rand.Read(content); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(big, content, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "small"), []byte("one block"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(big, filepath.Join(data, "video-alias")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(data, filepath.Join(root, "symbolic-link")); err != nil {
		t.Fatal(err)
	}
	sparse := filepath.Join(root, "sparse")
	if err := os.WriteFile(sparse, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(sparse, 1<<30); err != nil {
		t.Fatal(err)
	}
	store := NewStore(hidden)
	branch, err := store.Start(context.Background(), "/", func() (*os.File, error) { return os.Open(root) })
	if err != nil || branch.Node.Incomplete || len(branch.Entries) != 3 {
		t.Fatalf("invalid scan: %+v, %v", branch, err)
	}
	entries := branch.Entries
	if entries[0].Name != "data" || entries[1].Name != "small" || entries[2].Name != "sparse" || entries[2].Bytes != 0 {
		t.Fatalf("unexpected order or allocated bytes: %+v", entries)
	}
	folder, err := store.Get(branch.Snapshot, entries[0].ID, 0)
	if err != nil || len(folder.Entries) != 2 || folder.Node.Bytes != entries[0].Bytes ||
		folder.Entries[0].Bytes < 96<<10 || folder.Entries[1].Bytes != 0 || !folder.Entries[1].CountedElsewhere {
		t.Fatalf("inconsistent hard link accounting: %+v, %v", folder, err)
	}
	if _, err := store.Start(context.Background(), "/internal", func() (*os.File, error) { return os.Open(hidden) }); !errors.Is(err, ErrProtected) {
		t.Fatalf("protected root: %v", err)
	}
	store.snapshots[0].at = time.Now().Add(-snapshotTTL - time.Second)
	if _, err := store.Get(branch.Snapshot, 0, 0); !errors.Is(err, ErrExpired) {
		t.Fatalf("expired snapshot: %v", err)
	}
}
