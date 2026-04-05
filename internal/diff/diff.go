package diff

import "github.com/sszgr/syncmesh/internal/model"

type ChangeType string

const (
	Add    ChangeType = "Add"
	Modify ChangeType = "Modify"
	Delete ChangeType = "Delete"
)

type Change struct {
	Type  ChangeType
	Path  string
	Entry model.FileEntry
}

// Compute compares snapshot against index and returns local changes.
func Compute(snapshot map[string]model.FileEntry, idx model.Index) []Change {
	changes := []Change{}

	for path, snapEntry := range snapshot {
		old, ok := idx.Files[path]
		if !ok || old.Deleted {
			changes = append(changes, Change{Type: Add, Path: path, Entry: snapEntry})
			continue
		}
		if old.Hash != snapEntry.Hash || old.Size != snapEntry.Size || old.MTime != snapEntry.MTime {
			changes = append(changes, Change{Type: Modify, Path: path, Entry: snapEntry})
		}
	}

	for path, old := range idx.Files {
		if old.Deleted {
			continue
		}
		if _, ok := snapshot[path]; !ok {
			del := old
			del.Deleted = true
			changes = append(changes, Change{Type: Delete, Path: path, Entry: del})
		}
	}

	return changes
}
