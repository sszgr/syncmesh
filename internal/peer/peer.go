package peer

import (
	"encoding/json"
	"os"
	"path/filepath"
)

type Peer struct {
	Name string `json:"name"`
	Addr string `json:"addr"`
}

type File struct {
	Peers []Peer `json:"peers"`
}

func filePath(root string) string {
	return filepath.Join(root, ".sync", "peers.json")
}

func Load(root string) (File, error) {
	fp := filePath(root)
	b, err := os.ReadFile(fp)
	if err != nil {
		return File{}, err
	}
	var p File
	if err := json.Unmarshal(b, &p); err != nil {
		return File{}, err
	}
	if p.Peers == nil {
		p.Peers = []Peer{}
	}
	return p, nil
}

func Save(root string, pf File) error {
	if pf.Peers == nil {
		pf.Peers = []Peer{}
	}
	b, err := json.MarshalIndent(pf, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filePath(root), b, 0o644)
}
