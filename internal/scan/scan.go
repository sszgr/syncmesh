package scan

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/sszgr/syncmesh/internal/model"
)

// Snapshot walks root and builds file entries for all regular files except .sync.
func Snapshot(root string) (map[string]model.FileEntry, error) {
	files := map[string]model.FileEntry{}
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}

		normRel := filepath.ToSlash(rel)
		if normRel == ".sync" || strings.HasPrefix(normRel, ".sync/") {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}

		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}

		fi, err := d.Info()
		if err != nil {
			return err
		}
		h, err := fileHash(path)
		if err != nil {
			return err
		}
		files[normRel] = model.FileEntry{
			Path:    normRel,
			Hash:    h,
			Size:    fi.Size(),
			MTime:   fi.ModTime().Unix(),
			Deleted: false,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return files, nil
}

func fileHash(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
