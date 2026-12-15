// Package client provides types and functions for interacting with Warpgate API
package client

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
)

// Secret backend types as the API names them.
const (
	SecretBackendVault         = "vault"
	SecretBackendOpenBao       = "openbao"
	SecretBackendAzureKeyVault = "azurekeyvault"
)

// Secret backend sign-in methods.
const (
	SecretBackendAuthToken      = "Token"
	SecretBackendAuthAppRole    = "AppRole"
	SecretBackendAuthKubernetes = "Kubernetes"
	SecretBackendAuthAzure      = "Azure"
)

// Azure sign-in modes of an Azure Key Vault backend.
const (
	AzureModeManagedIdentity  = "ManagedIdentity"
	AzureModeWorkloadIdentity = "WorkloadIdentity"
	AzureModeServicePrincipal = "ServicePrincipal"
	AzureModeDeveloperTools   = "DeveloperTools"
)

// AzureCredentials is how an Azure Key Vault backend signs in to Entra ID.
// Which fields apply depends on Mode; the rest are left out of the request.
type AzureCredentials struct {
	Mode         string `json:"mode"`
	ClientID     string `json:"client_id"`
	TenantID     string `json:"tenant_id"`
	ClientSecret string `json:"client_secret"`
}

// MarshalJSON sends only the fields the mode takes: the API rejects the others.
func (a AzureCredentials) MarshalJSON() ([]byte, error) {
	body := map[string]any{"mode": a.Mode}

	switch a.Mode {
	case AzureModeManagedIdentity:
		if a.ClientID != "" {
			body["client_id"] = a.ClientID
		}
	case AzureModeServicePrincipal:
		body["tenant_id"] = a.TenantID
		body["client_id"] = a.ClientID
		body["client_secret"] = a.ClientSecret
	}

	return json.Marshal(body)
}

// SecretBackendAuth is how a secret backend signs in. Which fields apply
// depends on Method; the rest are left out of the request. Secrets are blank
// in responses, and a blank one in an update keeps the stored value.
type SecretBackendAuth struct {
	Method      string            `json:"method"`
	Token       string            `json:"token"`
	RoleID      string            `json:"role_id"`
	SecretID    string            `json:"secret_id"`
	Role        string            `json:"role"`
	Mount       string            `json:"mount"`
	Credentials *AzureCredentials `json:"credentials"`
}

// MarshalJSON sends only the fields the method takes: the API rejects the others.
func (a SecretBackendAuth) MarshalJSON() ([]byte, error) {
	body := map[string]any{"method": a.Method}

	switch a.Method {
	case SecretBackendAuthToken:
		body["token"] = a.Token
	case SecretBackendAuthAppRole:
		body["role_id"] = a.RoleID
		body["secret_id"] = a.SecretID
		if a.Mount != "" {
			body["mount"] = a.Mount
		}
	case SecretBackendAuthKubernetes:
		body["role"] = a.Role
		if a.Mount != "" {
			body["mount"] = a.Mount
		}
	case SecretBackendAuthAzure:
		if a.Credentials == nil {
			return nil, fmt.Errorf("azure sign-in needs credentials")
		}
		body["credentials"] = a.Credentials
	}

	return json.Marshal(body)
}

// SecretBackend is a place Warpgate resolves secret:// references from: a
// Vault / OpenBao server or an Azure Key Vault.
type SecretBackend struct {
	ID            string            `json:"id"`
	Name          string            `json:"name"`
	BackendType   string            `json:"backend_type"`
	Address       string            `json:"address"`
	Namespace     string            `json:"namespace,omitempty"`
	Auth          SecretBackendAuth `json:"auth"`
	TLSSkipVerify bool              `json:"tls_skip_verify"`
	AllowedPaths  []string          `json:"allowed_paths"`
	AllowedTags   []string          `json:"allowed_tags"`
}

// SecretBackendRequest is the payload for creating or replacing a secret backend.
type SecretBackendRequest struct {
	Name          string            `json:"name"`
	BackendType   string            `json:"backend_type"`
	Address       string            `json:"address"`
	Namespace     string            `json:"namespace,omitempty"`
	Auth          SecretBackendAuth `json:"auth"`
	TLSSkipVerify bool              `json:"tls_skip_verify"`
	AllowedPaths  []string          `json:"allowed_paths"`
	AllowedTags   []string          `json:"allowed_tags"`
}

// GetSecretBackend retrieves a secret backend by ID. Returns nil if it does not exist.
func (c *Client) GetSecretBackend(ctx context.Context, id string) (*SecretBackend, error) {
	resp, err := c.doRequest(ctx, http.MethodGet, fmt.Sprintf("/secret-backends/%s", id), nil)
	if err != nil {
		return nil, err
	}

	if resp.StatusCode == http.StatusNotFound {
		_ = resp.Body.Close()
		return nil, nil
	}

	var backend SecretBackend
	if err := handleResponse(resp, &backend); err != nil {
		return nil, err
	}

	return &backend, nil
}

// CreateSecretBackend creates a secret backend.
func (c *Client) CreateSecretBackend(ctx context.Context, req *SecretBackendRequest) (*SecretBackend, error) {
	resp, err := c.doRequest(ctx, http.MethodPost, "/secret-backends", req)
	if err != nil {
		return nil, err
	}

	var backend SecretBackend
	if err := handleResponse(resp, &backend); err != nil {
		return nil, err
	}

	return &backend, nil
}

// UpdateSecretBackend replaces a secret backend's settings.
func (c *Client) UpdateSecretBackend(ctx context.Context, id string, req *SecretBackendRequest) (*SecretBackend, error) {
	resp, err := c.doRequest(ctx, http.MethodPut, fmt.Sprintf("/secret-backends/%s", id), req)
	if err != nil {
		return nil, err
	}

	var backend SecretBackend
	if err := handleResponse(resp, &backend); err != nil {
		return nil, err
	}

	return &backend, nil
}

// DeleteSecretBackend removes a secret backend. Warpgate refuses while a
// target or SSH client key still references it.
func (c *Client) DeleteSecretBackend(ctx context.Context, id string) error {
	resp, err := c.doRequest(ctx, http.MethodDelete, fmt.Sprintf("/secret-backends/%s", id), nil)
	if err != nil {
		return err
	}

	return handleResponse(resp, nil)
}
