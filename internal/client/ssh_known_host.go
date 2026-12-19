// Package client provides types and functions for interacting with Warpgate API
package client

import (
	"context"
	"fmt"
	"net/http"
)

// SSHKnownHost is a host key Warpgate trusts for SSH targets at host:port
type SSHKnownHost struct {
	ID        string `json:"id"`
	Host      string `json:"host"`
	Port      int    `json:"port"`
	KeyType   string `json:"key_type"`
	KeyBase64 string `json:"key_base64"`
}

// SSHKnownHostRequest is the payload for trusting a host key
type SSHKnownHostRequest struct {
	Host      string `json:"host"`
	Port      int    `json:"port"`
	KeyType   string `json:"key_type"`
	KeyBase64 string `json:"key_base64"`
}

// SSHHostKey is the host key an SSH target presents
type SSHHostKey struct {
	KeyType   string `json:"remote_key_type"`
	KeyBase64 string `json:"remote_key_base64"`
}

// GetSSHKnownHosts lists every trusted host key.
func (c *Client) GetSSHKnownHosts(ctx context.Context) ([]SSHKnownHost, error) {
	resp, err := c.doRequest(ctx, http.MethodGet, "/ssh/known-hosts", nil)
	if err != nil {
		return nil, err
	}

	var hosts []SSHKnownHost
	if err := handleResponse(resp, &hosts); err != nil {
		return nil, err
	}

	return hosts, nil
}

// GetSSHKnownHost returns the trusted host key with the given ID, or nil when
// there is none. The API has no endpoint for a single entry.
func (c *Client) GetSSHKnownHost(ctx context.Context, id string) (*SSHKnownHost, error) {
	hosts, err := c.GetSSHKnownHosts(ctx)
	if err != nil {
		return nil, err
	}

	for _, host := range hosts {
		if host.ID == id {
			return &host, nil
		}
	}

	return nil, nil
}

// AddSSHKnownHost trusts a host key.
func (c *Client) AddSSHKnownHost(ctx context.Context, req *SSHKnownHostRequest) (*SSHKnownHost, error) {
	resp, err := c.doRequest(ctx, http.MethodPost, "/ssh/known-hosts", req)
	if err != nil {
		return nil, err
	}

	var host SSHKnownHost
	if err := handleResponse(resp, &host); err != nil {
		return nil, err
	}

	return &host, nil
}

// DeleteSSHKnownHost stops trusting a host key.
func (c *Client) DeleteSSHKnownHost(ctx context.Context, id string) error {
	resp, err := c.doRequest(ctx, http.MethodDelete, fmt.Sprintf("/ssh/known-hosts/%s", id), nil)
	if err != nil {
		return err
	}

	if resp.StatusCode == http.StatusNotFound {
		_ = resp.Body.Close()
		return nil
	}

	return handleResponse(resp, nil)
}

// CheckSSHHostKey has Warpgate connect to an SSH target, through its jump
// hosts, and return the host key the target presents.
func (c *Client) CheckSSHHostKey(ctx context.Context, targetID string) (*SSHHostKey, error) {
	resp, err := c.doRequest(ctx, http.MethodPost, "/ssh/check-host-key", map[string]string{"target_id": targetID})
	if err != nil {
		return nil, err
	}

	var key SSHHostKey
	if err := handleResponse(resp, &key); err != nil {
		return nil, err
	}

	return &key, nil
}
