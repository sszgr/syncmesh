package netapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sszgr/syncmesh/internal/model"
	"github.com/sszgr/syncmesh/internal/store"
)

func TestClientRetryGetIndex(t *testing.T) {
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/index" {
			http.NotFound(w, r)
			return
		}
		n := atomic.AddInt32(&calls, 1)
		if n < 3 {
			http.Error(w, "temporary", http.StatusInternalServerError)
			return
		}
		_ = json.NewEncoder(w).Encode(model.Index{NodeID: "n1", Version: 1, Files: map[string]model.FileEntry{}})
	}))
	defer srv.Close()

	c := NewClient()
	c.backoff = 1 * time.Millisecond
	idx, err := c.GetIndex(srv.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	if idx.NodeID != "n1" {
		t.Fatalf("unexpected node id: %s", idx.NodeID)
	}
	if atomic.LoadInt32(&calls) != 3 {
		t.Fatalf("expected 3 calls, got %d", calls)
	}
}

func TestServerReadOnly(t *testing.T) {
	dir := t.TempDir()
	repo := store.New(dir)
	if err := repo.Init(); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(NewHandler(repo, ServerOptions{ReadOnly: true}))
	defer srv.Close()

	body := filePostRequest{Path: "a.txt", Data: "aGVsbG8=", Entry: model.FileEntry{Path: "a.txt", Version: 1}}
	b, _ := json.Marshal(body)
	resp, err := http.Post(srv.URL+"/file", "application/json", bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", resp.StatusCode)
	}
	if _, err := os.Stat(filepath.Join(dir, "a.txt")); !os.IsNotExist(err) {
		t.Fatalf("file should not be created in read-only mode: %v", err)
	}
}

func TestServerAuthToken(t *testing.T) {
	dir := t.TempDir()
	repo := store.New(dir)
	if err := repo.Init(); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(NewHandler(repo, ServerOptions{AuthToken: "secret123"}))
	defer srv.Close()

	clientNoAuth := NewClient()
	if _, err := clientNoAuth.GetIndex(srv.Listener.Addr().String()); err == nil {
		t.Fatal("expected unauthorized without token")
	}

	clientAuth := NewClient()
	clientAuth.SetAuthToken("secret123")
	idx, err := clientAuth.GetIndex(srv.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	if idx.NodeID == "" {
		t.Fatal("expected index payload")
	}
}
