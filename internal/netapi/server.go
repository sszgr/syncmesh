package netapi

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/sszgr/syncmesh/internal/model"
	"github.com/sszgr/syncmesh/internal/store"
)

type filePostRequest struct {
	Path  string          `json:"path"`
	Data  string          `json:"data"`
	Entry model.FileEntry `json:"entry"`
}

type deletePostRequest struct {
	Path  string          `json:"path"`
	Entry model.FileEntry `json:"entry"`
}

type ServerOptions struct {
	ReadOnly  bool
	AuthToken string
}

// NewHandler returns HTTP handlers for sync mesh operations.
func NewHandler(repo *store.Repo, opts ...ServerOptions) http.Handler {
	options := ServerOptions{}
	if len(opts) > 0 {
		options = opts[0]
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/index", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !authorized(r, options.AuthToken) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		idx, err := repo.LoadIndex()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, idx)
	})

	mux.HandleFunc("/file", func(w http.ResponseWriter, r *http.Request) {
		if !authorized(r, options.AuthToken) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if r.Method == http.MethodGet {
			path := filepath.ToSlash(r.URL.Query().Get("path"))
			if path == "" {
				http.Error(w, "missing path", http.StatusBadRequest)
				return
			}
			b, _, err := repo.ReadFile(path)
			if err != nil {
				http.Error(w, err.Error(), http.StatusNotFound)
				return
			}
			w.Header().Set("Content-Type", "application/octet-stream")
			_, _ = w.Write(b)
			return
		}
		if r.Method == http.MethodPost {
			if options.ReadOnly {
				http.Error(w, "read-only mode", http.StatusForbidden)
				return
			}
			req, err := decodeFilePost(r.Body)
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			if err := repo.WriteFile(req.Path, []byte(req.Data)); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			idx, err := repo.LoadIndex()
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			entry := req.Entry
			entry.Path = req.Path
			entry.Deleted = false
			if old, ok := idx.Files[req.Path]; ok && entry.Version <= old.Version {
				entry.Version = old.Version + 1
			}
			idx.Files[req.Path] = entry
			idx.Version++
			if err := repo.SaveIndex(idx); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			w.WriteHeader(http.StatusNoContent)
			return
		}
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	})

	mux.HandleFunc("/delete", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !authorized(r, options.AuthToken) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if options.ReadOnly {
			http.Error(w, "read-only mode", http.StatusForbidden)
			return
		}
		var req deletePostRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if req.Path == "" {
			http.Error(w, "missing path", http.StatusBadRequest)
			return
		}
		if err := repo.DeleteFile(req.Path); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		idx, err := repo.LoadIndex()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		entry := req.Entry
		entry.Path = req.Path
		entry.Deleted = true
		if old, ok := idx.Files[req.Path]; ok && entry.Version <= old.Version {
			entry.Version = old.Version + 1
		}
		idx.Files[req.Path] = entry
		idx.Version++
		if err := repo.SaveIndex(idx); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})

	return mux
}

func decodeFilePost(body io.Reader) (filePostRequest, error) {
	var in filePostRequest
	if err := json.NewDecoder(body).Decode(&in); err != nil {
		return filePostRequest{}, err
	}
	if in.Path == "" {
		return filePostRequest{}, errors.New("missing path")
	}
	if in.Data == "" {
		return filePostRequest{}, errors.New("missing data")
	}
	b, err := base64.StdEncoding.DecodeString(in.Data)
	if err != nil {
		return filePostRequest{}, err
	}
	in.Data = string(b)
	return in, nil
}

func authorized(r *http.Request, token string) bool {
	if token == "" {
		return true
	}
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	if !strings.HasPrefix(auth, "Bearer ") {
		return false
	}
	return strings.TrimPrefix(auth, "Bearer ") == token
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}
