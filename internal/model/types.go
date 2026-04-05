package model

// FileEntry describes one file's sync metadata.
type FileEntry struct {
	Path    string `json:"path"`
	Hash    string `json:"hash"`
	Size    int64  `json:"size"`
	MTime   int64  `json:"mtime"`
	Deleted bool   `json:"deleted"`
	Version int64  `json:"version"`
}

// Index is a node's full view of synced files.
type Index struct {
	NodeID  string               `json:"node_id"`
	Version int64                `json:"version"`
	Files   map[string]FileEntry `json:"files"`
}

// Conflict represents an unresolved path divergence.
type Conflict struct {
	Path   string    `json:"path"`
	Local  FileEntry `json:"local"`
	Remote FileEntry `json:"remote"`
}
