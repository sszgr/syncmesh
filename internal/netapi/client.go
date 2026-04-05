package netapi

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/sszgr/syncmesh/internal/model"
)

type Client struct {
	http       *http.Client
	maxRetries int
	backoff    time.Duration
	authToken  string
}

func NewClient() *Client {
	return &Client{
		http:       &http.Client{Timeout: 30 * time.Second},
		maxRetries: 3,
		backoff:    200 * time.Millisecond,
	}
}

func (c *Client) SetAuthToken(token string) {
	c.authToken = strings.TrimSpace(token)
}

func (c *Client) GetIndex(addr string) (model.Index, error) {
	u := "http://" + path.Clean(addr) + "/index"
	var idx model.Index
	err := c.doWithRetry("GET /index", func() error {
		req, err := http.NewRequest(http.MethodGet, u, nil)
		if err != nil {
			return err
		}
		c.attachAuth(req)
		resp, err := c.http.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return httpStatusError{status: resp.StatusCode, body: readBody(resp.Body)}
		}
		if err := json.NewDecoder(resp.Body).Decode(&idx); err != nil {
			return err
		}
		if idx.Files == nil {
			idx.Files = map[string]model.FileEntry{}
		}
		return nil
	})
	if err != nil {
		return model.Index{}, err
	}
	return idx, nil
}

func (c *Client) GetFile(addr, filePath string) ([]byte, error) {
	u := url.URL{Scheme: "http", Host: addr, Path: "/file"}
	q := u.Query()
	q.Set("path", filePath)
	u.RawQuery = q.Encode()

	var out []byte
	err := c.doWithRetry("GET /file", func() error {
		req, err := http.NewRequest(http.MethodGet, u.String(), nil)
		if err != nil {
			return err
		}
		c.attachAuth(req)
		resp, err := c.http.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return httpStatusError{status: resp.StatusCode, body: readBody(resp.Body)}
		}
		b, err := io.ReadAll(resp.Body)
		if err != nil {
			return err
		}
		out = b
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *Client) PostFile(addr, filePath string, entry model.FileEntry, data []byte) error {
	payload := filePostRequest{
		Path:  filePath,
		Data:  base64.StdEncoding.EncodeToString(data),
		Entry: entry,
	}
	return c.postJSON("http://"+addr+"/file", payload)
}

func (c *Client) PostDelete(addr, filePath string, entry model.FileEntry) error {
	payload := deletePostRequest{Path: filePath, Entry: entry}
	return c.postJSON("http://"+addr+"/delete", payload)
}

func (c *Client) postJSON(targetURL string, payload any) error {
	b, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return c.doWithRetry("POST", func() error {
		req, err := http.NewRequest(http.MethodPost, targetURL, bytes.NewReader(b))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		c.attachAuth(req)
		resp, err := c.http.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusNoContent {
			return httpStatusError{status: resp.StatusCode, body: readBody(resp.Body)}
		}
		return nil
	})
}

func (c *Client) attachAuth(req *http.Request) {
	if c.authToken == "" {
		return
	}
	req.Header.Set("Authorization", "Bearer "+c.authToken)
}

func (c *Client) doWithRetry(op string, fn func() error) error {
	var lastErr error
	for attempt := 0; attempt < c.maxRetries; attempt++ {
		err := fn()
		if err == nil {
			return nil
		}
		lastErr = err
		if !shouldRetry(err) || attempt == c.maxRetries-1 {
			break
		}
		time.Sleep(c.backoff * time.Duration(1<<attempt))
	}
	return fmt.Errorf("%s failed: %w", op, lastErr)
}

func shouldRetry(err error) bool {
	var netErr net.Error
	if errors.As(err, &netErr) {
		return true
	}
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		return true
	}
	var statusErr httpStatusError
	if errors.As(err, &statusErr) {
		if statusErr.status == http.StatusTooManyRequests || statusErr.status >= 500 {
			return true
		}
		return false
	}
	return strings.Contains(strings.ToLower(err.Error()), "connection reset")
}

type httpStatusError struct {
	status int
	body   string
}

func (e httpStatusError) Error() string {
	if e.body == "" {
		return fmt.Sprintf("http %d", e.status)
	}
	return fmt.Sprintf("http %d: %s", e.status, e.body)
}

func readBody(r io.Reader) string {
	b, _ := io.ReadAll(r)
	return string(b)
}
