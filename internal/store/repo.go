package store

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"

	"github.com/sszgr/syncmesh/internal/model"
)

const syncDirName = ".sync"

type Config struct {
	AuthToken string `json:"auth_token"`
}

type Repo struct {
	root string
	mu   sync.Mutex
}

func New(root string) *Repo {
	return &Repo{root: root}
}

func (r *Repo) SyncDir() string {
	return filepath.Join(r.root, syncDirName)
}

func (r *Repo) NodeIDPath() string {
	return filepath.Join(r.SyncDir(), "node_id")
}

func (r *Repo) IndexPath() string {
	return filepath.Join(r.SyncDir(), "index.json")
}

func (r *Repo) PeersPath() string {
	return filepath.Join(r.SyncDir(), "peers.json")
}

func (r *Repo) ConfigPath() string {
	return filepath.Join(r.SyncDir(), "config.json")
}

func (r *Repo) IsInitialized() bool {
	_, err := os.Stat(r.SyncDir())
	return err == nil
}

func (r *Repo) Init() error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if err := os.MkdirAll(r.SyncDir(), 0o755); err != nil {
		return err
	}

	nodeID, err := newNodeID()
	if err != nil {
		return err
	}
	if err := os.WriteFile(r.NodeIDPath(), []byte(nodeID), 0o644); err != nil {
		return err
	}

	idx := model.Index{NodeID: nodeID, Version: 1, Files: map[string]model.FileEntry{}}
	if err := writeJSON(r.IndexPath(), idx); err != nil {
		return err
	}

	peers := map[string]any{"peers": []any{}}
	if err := writeJSON(r.PeersPath(), peers); err != nil {
		return err
	}

	if err := writeJSON(r.ConfigPath(), Config{}); err != nil {
		return err
	}
	return nil
}

func (r *Repo) ReadNodeID() (string, error) {
	b, err := os.ReadFile(r.NodeIDPath())
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func (r *Repo) LoadIndex() (model.Index, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	var idx model.Index
	b, err := os.ReadFile(r.IndexPath())
	if err != nil {
		return model.Index{}, err
	}
	if err := json.Unmarshal(b, &idx); err != nil {
		return model.Index{}, err
	}
	if idx.Files == nil {
		idx.Files = map[string]model.FileEntry{}
	}
	if idx.NodeID == "" {
		return model.Index{}, errors.New("index missing node_id")
	}
	return idx, nil
}

func (r *Repo) SaveIndex(idx model.Index) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if idx.Files == nil {
		idx.Files = map[string]model.FileEntry{}
	}
	return writeJSON(r.IndexPath(), idx)
}

func (r *Repo) LoadConfig() (Config, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	b, err := os.ReadFile(r.ConfigPath())
	if err != nil {
		return Config{}, err
	}
	var cfg Config
	if err := json.Unmarshal(b, &cfg); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func (r *Repo) SaveConfig(cfg Config) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return writeJSON(r.ConfigPath(), cfg)
}

func (r *Repo) ReadFile(relPath string) ([]byte, fs.FileInfo, error) {
	abs := filepath.Join(r.root, relPath)
	fi, err := os.Stat(abs)
	if err != nil {
		return nil, nil, err
	}
	if fi.IsDir() {
		return nil, nil, fmt.Errorf("path is a directory: %s", relPath)
	}
	b, err := os.ReadFile(abs)
	if err != nil {
		return nil, nil, err
	}
	return b, fi, nil
}

func (r *Repo) WriteFile(relPath string, data []byte) error {
	abs := filepath.Join(r.root, relPath)
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return err
	}
	return os.WriteFile(abs, data, 0o644)
}

func (r *Repo) DeleteFile(relPath string) error {
	abs := filepath.Join(r.root, relPath)
	err := os.Remove(abs)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func writeJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}

func newNodeID() (string, error) {
	var buf [16]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf[:]), nil
}
