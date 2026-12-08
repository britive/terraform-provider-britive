package britive

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
)

// GetIdentityProviders - Returns all identity providers
func (c *Client) GetIdentityProviders() (*[]IdentityProvider, error) {
	req, err := http.NewRequest("GET", fmt.Sprintf("%s/identity-providers", c.APIBaseURL), nil)
	if err != nil {
		return nil, err
	}

	body, err := c.Do(req)
	if err != nil {
		return nil, err
	}

	identityProviders := make([]IdentityProvider, 0)
	err = json.Unmarshal(body, &identityProviders)
	if err != nil {
		return nil, err
	}

	return &identityProviders, nil
}

// GetIdentityProvider - Returns identity provider
func (c *Client) GetIdentityProvider(identityProviderID string) (*IdentityProvider, error) {
	resourceURL := fmt.Sprintf("%s/identity-providers/%s", c.APIBaseURL, identityProviderID)
	return c.getIdentityProvider(resourceURL)
}

// GetIdentityProviderByName - Returns identity provider by name
func (c *Client) GetIdentityProviderByName(name string) (*IdentityProvider, error) {
	resourceURL := fmt.Sprintf("%s/identity-providers?metadata=false&name=%s", c.APIBaseURL, url.QueryEscape(name))
	return c.getIdentityProvider(resourceURL)
}

func (c *Client) getIdentityProvider(resourceURL string) (*IdentityProvider, error) {
	req, err := http.NewRequest("GET", resourceURL, nil)
	if err != nil {
		return nil, err
	}

	body, err := c.Do(req)
	if err != nil {
		return nil, err
	}

	if string(body) == emptyString {
		return nil, ErrNotFound
	}

	identityProvider := &IdentityProvider{}
	err = json.Unmarshal(body, identityProvider)
	if err != nil {
		return nil, err
	}

	if identityProvider == nil {
		return nil, ErrNotFound
	}

	return identityProvider, nil
}

// CreateIdentityProvider - Creates an identity provider. The mappings in the
// response can contain duplicates; read the identity provider again for its
// actual state.
func (c *Client) CreateIdentityProvider(createRequest IdentityProviderCreateRequest) (*IdentityProvider, error) {
	body, err := json.Marshal(createRequest)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequest("POST", fmt.Sprintf("%s/identity-providers", c.APIBaseURL), bytes.NewReader(body))
	if err != nil {
		return nil, err
	}

	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}

	identityProvider := &IdentityProvider{}
	if err := json.Unmarshal(resp, identityProvider); err != nil {
		return nil, err
	}
	if identityProvider.ID == emptyString {
		return nil, fmt.Errorf("create identity provider returned no id")
	}

	return identityProvider, nil
}

// UpdateIdentityProvider - Updates an identity provider's name, description,
// SSO/SCIM provider and external tag editing setting
func (c *Client) UpdateIdentityProvider(identityProviderID string, updateRequest IdentityProviderUpdateRequest) error {
	body, err := json.Marshal(updateRequest)
	if err != nil {
		return err
	}

	req, err := http.NewRequest("PATCH", fmt.Sprintf("%s/identity-providers/%s", c.APIBaseURL, identityProviderID), bytes.NewReader(body))
	if err != nil {
		return err
	}

	_, err = c.Do(req)
	if errors.Is(err, ErrNoContent) {
		return nil
	}
	return err
}

// DeleteIdentityProvider - Deletes an identity provider
func (c *Client) DeleteIdentityProvider(identityProviderID string) error {
	req, err := http.NewRequest("DELETE", fmt.Sprintf("%s/identity-providers/%s", c.APIBaseURL, identityProviderID), nil)
	if err != nil {
		return err
	}

	_, err = c.Do(req)
	if errors.Is(err, ErrNoContent) {
		return nil
	}
	return err
}

// PatchSCIMAttributeMappings - Adds and removes custom SCIM attribute mappings
func (c *Client) PatchSCIMAttributeMappings(identityProviderID string, operations []SCIMAttributeMappingOperation) error {
	if len(operations) == 0 {
		return nil
	}

	body, err := json.Marshal(operations)
	if err != nil {
		return err
	}

	req, err := http.NewRequest("PATCH", fmt.Sprintf("%s/identity-providers/%s/scim-attribute-mappings", c.APIBaseURL, identityProviderID), bytes.NewReader(body))
	if err != nil {
		return err
	}

	_, err = c.Do(req)
	if errors.Is(err, ErrNoContent) {
		return nil
	}
	return err
}

// GetSCIMToken - Returns the details of an identity provider's SCIM token, or
// ErrNotFound when it has none. The token value is never returned by this call
// and SCIMToken has no field for it.
func (c *Client) GetSCIMToken(identityProviderID string) (*SCIMToken, error) {
	req, err := http.NewRequest("GET", fmt.Sprintf("%s/identity-providers/%s/scim-token", c.APIBaseURL, identityProviderID), nil)
	if err != nil {
		return nil, err
	}

	body, err := c.Do(req)
	if errors.Is(err, ErrNoContent) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}

	if string(body) == emptyString || string(body) == "null" {
		return nil, ErrNotFound
	}

	token := &SCIMToken{}
	if err := json.Unmarshal(body, token); err != nil {
		return nil, err
	}
	if token.ID == emptyString {
		return nil, ErrNotFound
	}

	return token, nil
}
