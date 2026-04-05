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

func TestDryRunNoMutation(t *testing.T) {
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

	if err := os.WriteFile(filepath.Join(dirA, "a.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	before, err := repoA.LoadIndex()
	if err != nil {
		t.Fatal(err)
	}

	engA := New(repoA)
	engA.In = bufio.NewReader(strings.NewReader("1\n"))
	summary, err := engA.RunWithOptions(dirA, []peer.Peer{{Name: "nodeB", Addr: addrB}}, RunOptions{DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(summary.LocalChanges) == 0 {
		t.Fatal("expected local changes in dry-run")
	}
	after, err := repoA.LoadIndex()
	if err != nil {
		t.Fatal(err)
	}
	if before.Version != after.Version {
		t.Fatalf("dry-run changed local index version: before=%d after=%d", before.Version, after.Version)
	}
	if _, err := os.Stat(filepath.Join(dirB, "a.txt")); !os.IsNotExist(err) {
		t.Fatalf("dry-run should not push to remote: %v", err)
	}
}

func TestIdempotentSync(t *testing.T) {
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

	if err := os.WriteFile(filepath.Join(dirA, "idempotent.txt"), []byte("same"), 0o644); err != nil {
		t.Fatal(err)
	}

	engA := New(repoA)
	engA.In = bufio.NewReader(strings.NewReader("1\n"))
	engB := New(repoB)
	engB.In = bufio.NewReader(strings.NewReader("1\n"))

	if err := engA.Run(dirA, []peer.Peer{{Name: "nodeB", Addr: addrB}}); err != nil {
		t.Fatal(err)
	}
	if err := engB.Run(dirB, []peer.Peer{{Name: "nodeA", Addr: addrA}}); err != nil {
		t.Fatal(err)
	}

	idxBefore, err := repoA.LoadIndex()
	if err != nil {
		t.Fatal(err)
	}
	if err := engA.Run(dirA, []peer.Peer{{Name: "nodeB", Addr: addrB}}); err != nil {
		t.Fatal(err)
	}
	idxAfter, err := repoA.LoadIndex()
	if err != nil {
		t.Fatal(err)
	}
	if idxBefore.Version != idxAfter.Version {
		t.Fatalf("idempotent sync changed index version: before=%d after=%d", idxBefore.Version, idxAfter.Version)
	}
}
