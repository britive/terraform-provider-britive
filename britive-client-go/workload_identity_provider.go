package britive

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
)

// WorkloadIdentityProviderTypeOIDC is the idpType of an OIDC workload identity provider.
const WorkloadIdentityProviderTypeOIDC = "OIDC"

// WorkloadAttributeMap maps a claim of the workload token to a Britive identity attribute.
type WorkloadAttributeMap struct {
	IdpAttr   string `json:"idpAttr"`
	UserAttr  string `json:"userAttr"`
	MatchType string `json:"matchType"`
}

// WorkloadIdentityProvider is a workload identity provider. Only the OIDC
// fields are modeled.
type WorkloadIdentityProvider struct {
	ID               int64                  `json:"id,omitempty"`
	IdpType          string                 `json:"idpType"`
	Name             string                 `json:"name"`
	Description      string                 `json:"description"`
	IssuerURL        string                 `json:"issuerUrl,omitempty"`
	AllowedAudiences []string               `json:"allowedAudiences"`
	ValidationWindow int64                  `json:"validationWindow,omitempty"`
	AttributesMap    []WorkloadAttributeMap `json:"attributesMap"`
}

// CreateWorkloadIdentityProvider creates a workload identity provider.
func (c *Client) CreateWorkloadIdentityProvider(idp WorkloadIdentityProvider) (*WorkloadIdentityProvider, error) {
	return c.sendWorkloadIdentityProvider("POST", idp)
}

// UpdateWorkloadIdentityProvider replaces a workload identity provider. The
// request carries the whole object, including its id.
func (c *Client) UpdateWorkloadIdentityProvider(idp WorkloadIdentityProvider) (*WorkloadIdentityProvider, error) {
	return c.sendWorkloadIdentityProvider("PUT", idp)
}

func (c *Client) sendWorkloadIdentityProvider(method string, idp WorkloadIdentityProvider) (*WorkloadIdentityProvider, error) {
	body, err := json.Marshal(idp)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequest(method, fmt.Sprintf("%s/workload/identity-providers", c.APIBaseURL), bytes.NewReader(body))
	if err != nil {
		return nil, err
	}

	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}

	result := &WorkloadIdentityProvider{}
	if err := json.Unmarshal(resp, result); err != nil {
		return nil, err
	}
	return result, nil
}

// GetWorkloadIdentityProvider returns a workload identity provider by id.
func (c *Client) GetWorkloadIdentityProvider(id string) (*WorkloadIdentityProvider, error) {
	req, err := http.NewRequest("GET", fmt.Sprintf("%s/workload/identity-providers/%s", c.APIBaseURL, url.PathEscape(id)), nil)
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

	idp := &WorkloadIdentityProvider{}
	if err := json.Unmarshal(body, idp); err != nil {
		return nil, err
	}
	return idp, nil
}

// DeleteWorkloadIdentityProvider deletes a workload identity provider by id.
func (c *Client) DeleteWorkloadIdentityProvider(id string) error {
	req, err := http.NewRequest("DELETE", fmt.Sprintf("%s/workload/identity-providers/%s", c.APIBaseURL, url.PathEscape(id)), nil)
	if err != nil {
		return err
	}

	_, err = c.Do(req)
	if errors.Is(err, ErrNoContent) {
		return nil
	}
	return err
}
