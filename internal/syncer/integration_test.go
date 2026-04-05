package syncer

import (
	"bufio"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sszgr/syncmesh/internal/netapi"
	"github.com/sszgr/syncmesh/internal/peer"
	"github.com/sszgr/syncmesh/internal/store"
)

func TestTwoNodeSyncLifecycle(t *testing.T) {
	dirA := t.TempDir()
	dirB := t.TempDir()

	repoA := store.New(dirA)
	repoB := store.New(dirB)
	if err := repoA.Init(); err != nil {
		t.Fatal(err)
	}
	if err := repoB.Init(); err != nil {
		t.Fatal(err)
	}

	srvA := httptest.NewServer(netapi.NewHandler(repoA))
	srvB := httptest.NewServer(netapi.NewHandler(repoB))
	t.Cleanup(srvA.Close)
	t.Cleanup(srvB.Close)

	addrA := strings.TrimPrefix(srvA.URL, "http://")
	addrB := strings.TrimPrefix(srvB.URL, "http://")

	if err := os.MkdirAll(filepath.Join(dirA, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dirA, "docs", "a.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}

	engA := New(repoA)
	engA.In = bufio.NewReader(strings.NewReader("1\n"))
	engB := New(repoB)
	engB.In = bufio.NewReader(strings.NewReader("1\n"))

	if err := engA.Run(dirA, []peer.Peer{{Name: "nodeB", Addr: addrB}}); err != nil {
		t.Fatal(err)
	}

	b1, err := os.ReadFile(filepath.Join(dirB, "docs", "a.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(b1) != "hello" {
		t.Fatalf("unexpected content after first sync: %q", string(b1))
	}

	if err := os.WriteFile(filepath.Join(dirB, "docs", "a.txt"), []byte("world"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := engB.Run(dirB, []peer.Peer{{Name: "nodeA", Addr: addrA}}); err != nil {
		t.Fatal(err)
	}

	a2, err := os.ReadFile(filepath.Join(dirA, "docs", "a.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(a2) != "world" {
		t.Fatalf("unexpected content after modify sync: %q", string(a2))
	}

	if err := os.Remove(filepath.Join(dirA, "docs", "a.txt")); err != nil {
		t.Fatal(err)
	}
	if err := engA.Run(dirA, []peer.Peer{{Name: "nodeB", Addr: addrB}}); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(filepath.Join(dirB, "docs", "a.txt")); !os.IsNotExist(err) {
		t.Fatalf("expected file deleted on nodeB, err=%v", err)
	}
}

func TestConflictKeepBoth(t *testing.T) {
	dirA := t.TempDir()
	dirB := t.TempDir()

	repoA := store.New(dirA)
	repoB := store.New(dirB)
	if err := repoA.Init(); err != nil {
		t.Fatal(err)
	}
	if err := repoB.Init(); err != nil {
		t.Fatal(err)
	}

	srvB := httptest.NewServer(netapi.NewHandler(repoB))
	t.Cleanup(srvB.Close)
	addrB := strings.TrimPrefix(srvB.URL, "http://")

	if err := os.WriteFile(filepath.Join(dirA, "same.txt"), []byte("local"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dirB, "same.txt"), []byte("remote"), 0o644); err != nil {
		t.Fatal(err)
	}

	engA := New(repoA)
	engA.In = bufio.NewReader(strings.NewReader("1\n"))
	if err := engA.Run(dirA, nil); err != nil {
		t.Fatal(err)
	}

	engB := New(repoB)
	engB.In = bufio.NewReader(strings.NewReader("1\n"))
	if err := engB.Run(dirB, nil); err != nil {
		t.Fatal(err)
	}

	engA.In = bufio.NewReader(strings.NewReader("3\n"))
	if err := engA.Run(dirA, []peer.Peer{{Name: "nodeB", Addr: addrB}}); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(filepath.Join(dirA, "same.remote_nodeB.txt")); err != nil {
		t.Fatalf("expected renamed remote file locally: %v", err)
	}
}
