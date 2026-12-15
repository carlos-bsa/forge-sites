// Package client talks to forgesitesd's local API.
package client

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"forgesites/internal/config"
	"forgesites/internal/paths"
)

// Client is an API client.
type Client struct {
	Base  string
	Token string
	HTTP  *http.Client
}

// Local builds a client from the data directory's config and token.
func Local(root string) (*Client, error) {
	store, err := config.Open(paths.Config(root))
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(paths.Token(root))
	if err != nil {
		return nil, fmt.Errorf("ForgeSites isn't set up or hasn't started yet (%v). Run `forgesites setup`, or `forgesites daemon` to run it in this terminal", err)
	}
	return &Client{
		Base:  fmt.Sprintf("http://127.0.0.1:%d", store.Get().Ports.API),
		Token: strings.TrimSpace(string(data)),
		HTTP:  &http.Client{Timeout: 60 * time.Second},
	}, nil
}

// Do sends a request with an optional JSON body and decodes the JSON reply into out.
func (c *Client) Do(method, path string, in, out any) error {
	var body io.Reader
	if in != nil {
		data, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, c.Base+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("ForgeSites' daemon isn't running (%v). Start it with `forgesites start`", err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode >= 300 {
		var e struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(data, &e) == nil && e.Error != "" {
			return fmt.Errorf("%s", e.Error)
		}
		return fmt.Errorf("%s: %s", resp.Status, strings.TrimSpace(string(data)))
	}
	if out != nil {
		return json.Unmarshal(data, out)
	}
	return nil
}

// New builds a client for a known address and token (the Windows app reads
// both from WSL).
func New(base, token string) *Client {
	return &Client{Base: base, Token: token, HTTP: &http.Client{Timeout: 60 * time.Second}}
}
