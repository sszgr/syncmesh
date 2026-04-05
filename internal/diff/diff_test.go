package diff

import (
	"testing"

	"github.com/sszgr/syncmesh/internal/model"
)

func TestCompute(t *testing.T) {
	idx := model.Index{
		NodeID:  "nodeA",
		Version: 1,
		Files: map[string]model.FileEntry{
			"a.txt": {Path: "a.txt", Hash: "h1", Size: 1, MTime: 10, Deleted: false, Version: 1},
			"b.txt": {Path: "b.txt", Hash: "h2", Size: 2, MTime: 11, Deleted: false, Version: 1},
		},
	}
	snapshot := map[string]model.FileEntry{
		"a.txt": {Path: "a.txt", Hash: "h1-new", Size: 3, MTime: 20},
		"c.txt": {Path: "c.txt", Hash: "h3", Size: 3, MTime: 30},
	}

	changes := Compute(snapshot, idx)
	if len(changes) != 3 {
		t.Fatalf("expected 3 changes, got %d", len(changes))
	}

	seen := map[ChangeType]map[string]bool{}
	for _, ch := range changes {
		if seen[ch.Type] == nil {
			seen[ch.Type] = map[string]bool{}
		}
		seen[ch.Type][ch.Path] = true
	}
	if !seen[Modify]["a.txt"] {
		t.Fatalf("missing modify for a.txt")
	}
	if !seen[Add]["c.txt"] {
		t.Fatalf("missing add for c.txt")
	}
	if !seen[Delete]["b.txt"] {
		t.Fatalf("missing delete for b.txt")
	}
}
