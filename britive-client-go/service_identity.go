package britive

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

const (
	// ServiceIdentityUserType is the user type Britive uses for service identities.
	ServiceIdentityUserType = "ServiceIdentity"
	// ServiceIdentityTypeStatic - signs in with a Britive API token.
	ServiceIdentityTypeStatic = "Static"
	// ServiceIdentityTypeFederated - signs in with a token from a workload identity provider.
	ServiceIdentityTypeFederated = "Federated"
)

// CreateServiceIdentity creates a service identity with POST /api/users. Britive does not create a
// token for it; tokens are created in the Britive UI.
func (c *Client) CreateServiceIdentity(request ServiceIdentityCreateRequest) (*ServiceIdentity, error) {
	body, err := json.Marshal(request)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequest("POST", fmt.Sprintf("%s/users", c.APIBaseURL), strings.NewReader(string(body)))
	if err != nil {
		return nil, err
	}

	respBody, err := c.Do(req)
	if err != nil {
		return nil, err
	}

	serviceIdentity := &ServiceIdentity{}
	if err := json.Unmarshal(respBody, serviceIdentity); err != nil {
		return nil, err
	}
	if serviceIdentity.UserID == emptyString {
		return nil, fmt.Errorf("creating service identity %s: response did not contain a userId", request.Name)
	}
	return serviceIdentity, nil
}

// GetServiceIdentity returns a service identity by ID. It returns ErrNotFound when the ID does not
// exist or belongs to an identity that is not a service identity.
func (c *Client) GetServiceIdentity(serviceIdentityID string) (*ServiceIdentity, error) {
	req, err := http.NewRequest("GET", fmt.Sprintf("%s/users/%s", c.APIBaseURL, url.PathEscape(serviceIdentityID)), nil)
	if err != nil {
		return nil, err
	}

	body, err := c.Do(req)
	if err != nil {
		if errors.Is(err, ErrNoContent) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if string(body) == emptyString {
		return nil, ErrNotFound
	}

	serviceIdentity := &ServiceIdentity{}
	if err := json.Unmarshal(body, serviceIdentity); err != nil {
		return nil, err
	}
	if serviceIdentity.UserID == emptyString || serviceIdentity.Type != ServiceIdentityUserType {
		return nil, ErrNotFound
	}
	return serviceIdentity, nil
}

// GetServiceIdentitiesByName returns every service identity whose name exactly matches name.
func (c *Client) GetServiceIdentitiesByName(name string) ([]ServiceIdentity, error) {
	exact, _, err := c.FindServiceIdentitiesByName(name)
	return exact, err
}

// FindServiceIdentitiesByName returns the service identities whose name exactly matches name, and
// those whose name matches it only when case is ignored. Britive keeps names unique ignoring case,
// so the second list lets callers suggest the right spelling.
//
// Britive's searchText is a "contains" search, so results are filtered here.
func (c *Client) FindServiceIdentitiesByName(name string) (exact, caseInsensitive []ServiceIdentity, err error) {
	results := make([]ServiceIdentity, 0)
	query := c.NewQueryRequest().WithSize(100).WithResult(&results)
	query.QueryParams["type"] = ServiceIdentityUserType
	query.QueryParams["searchText"] = url.QueryEscape(name)
	if err := query.Query("users"); err != nil {
		return nil, nil, err
	}

	exact = make([]ServiceIdentity, 0)
	caseInsensitive = make([]ServiceIdentity, 0)
	for _, si := range results {
		if si.Type != ServiceIdentityUserType {
			continue
		}
		switch {
		case si.Name == name:
			exact = append(exact, si)
		case strings.EqualFold(si.Name, name):
			caseInsensitive = append(caseInsensitive, si)
		}
	}
	return exact, caseInsensitive, nil
}

// UpdateServiceIdentity replaces the name, description, business use, category, relationships and
// attributes of a service identity with PATCH /api/users/{id}.
func (c *Client) UpdateServiceIdentity(serviceIdentityID string, request ServiceIdentityUpdateRequest) error {
	if request.Relationships.Owners == nil {
		request.Relationships.Owners = []ServiceIdentityRelationship{}
	}
	if request.Relationships.Delegates == nil {
		request.Relationships.Delegates = []ServiceIdentityRelationship{}
	}
	if request.Attributes == nil {
		request.Attributes = []ServiceIdentityAttribute{}
	}

	body, err := json.Marshal(request)
	if err != nil {
		return err
	}

	req, err := http.NewRequest("PATCH", fmt.Sprintf("%s/users/%s", c.APIBaseURL, url.PathEscape(serviceIdentityID)), strings.NewReader(string(body)))
	if err != nil {
		return err
	}

	_, err = c.Do(req)
	if err != nil && !errors.Is(err, ErrNoContent) {
		return err
	}
	return nil
}

// DeleteServiceIdentity deletes a service identity. A missing identity is not an error.
func (c *Client) DeleteServiceIdentity(serviceIdentityID string) error {
	req, err := http.NewRequest("DELETE", fmt.Sprintf("%s/users/%s", c.APIBaseURL, url.PathEscape(serviceIdentityID)), nil)
	if err != nil {
		return err
	}

	_, err = c.Do(req)
	if err != nil && !errors.Is(err, ErrNoContent) && !errors.Is(err, ErrNotFound) {
		return err
	}
	return nil
}

// SetServiceIdentityDisabled enables or disables a service identity.
func (c *Client) SetServiceIdentityDisabled(serviceIdentityID string, disabled bool) error {
	endpoint := "enabled-statuses"
	if disabled {
		endpoint = "disabled-statuses"
	}

	req, err := http.NewRequest("POST", fmt.Sprintf("%s/users/%s/%s", c.APIBaseURL, url.PathEscape(serviceIdentityID), endpoint), strings.NewReader("{}"))
	if err != nil {
		return err
	}

	_, err = c.Do(req)
	if err != nil && !errors.Is(err, ErrNoContent) {
		return err
	}
	return nil
}

// GetServiceIdentityToken returns the token details (never the value) of a Static service
// identity. It returns ErrNotFound when the identity has no token.
func (c *Client) GetServiceIdentityToken(serviceIdentityID string) (*ServiceIdentityToken, error) {
	req, err := http.NewRequest("GET", fmt.Sprintf("%s/users/%s/tokens", c.APIBaseURL, url.PathEscape(serviceIdentityID)), nil)
	if err != nil {
		return nil, err
	}

	body, err := c.Do(req)
	if err != nil {
		if errors.Is(err, ErrNoContent) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if strings.TrimSpace(string(body)) == emptyString || strings.TrimSpace(string(body)) == "null" {
		return nil, ErrNotFound
	}

	token := &ServiceIdentityToken{}
	if err := json.Unmarshal(body, token); err != nil {
		return nil, err
	}
	if token.ID == emptyString && token.ExpiresOn == emptyString && token.Status == emptyString {
		return nil, ErrNotFound
	}
	return token, nil
}

// GetServiceIdentityFederated returns the federated settings of a service identity. It returns
// ErrNotFound when the identity is not federated.
func (c *Client) GetServiceIdentityFederated(serviceIdentityID string) (*ServiceIdentityFederated, error) {
	req, err := http.NewRequest("GET", fmt.Sprintf("%s/workload/users/%s/identity-provider", c.APIBaseURL, url.PathEscape(serviceIdentityID)), nil)
	if err != nil {
		return nil, err
	}

	body, err := c.Do(req)
	if err != nil {
		if errors.Is(err, ErrNoContent) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if strings.TrimSpace(string(body)) == emptyString || strings.TrimSpace(string(body)) == "null" {
		return nil, ErrNotFound
	}

	federated := &ServiceIdentityFederated{}
	if err := json.Unmarshal(body, federated); err != nil {
		return nil, err
	}
	if federated.Idp == nil {
		return nil, ErrNotFound
	}
	return federated, nil
}

// SetServiceIdentityFederated assigns or updates the federated settings of a service identity.
// A Static identity becomes Federated.
func (c *Client) SetServiceIdentityFederated(serviceIdentityID string, request ServiceIdentityFederatedRequest) (*ServiceIdentityFederated, error) {
	if request.MappingAttributes == nil {
		request.MappingAttributes = []ServiceIdentityMappingAttribute{}
	}

	body, err := json.Marshal(request)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequest("POST", fmt.Sprintf("%s/workload/users/%s/identity-provider", c.APIBaseURL, url.PathEscape(serviceIdentityID)), strings.NewReader(string(body)))
	if err != nil {
		return nil, err
	}

	respBody, err := c.Do(req)
	if err != nil {
		if errors.Is(err, ErrNoContent) {
			return nil, nil
		}
		return nil, err
	}

	federated := &ServiceIdentityFederated{}
	if err := json.Unmarshal(respBody, federated); err != nil {
		return nil, err
	}
	return federated, nil
}

// DeleteServiceIdentityFederated removes the federated settings of a service identity. The
// identity becomes Static with no token and keeps its ID, owners, delegates and attributes.
func (c *Client) DeleteServiceIdentityFederated(serviceIdentityID string) error {
	req, err := http.NewRequest("DELETE", fmt.Sprintf("%s/workload/users/%s/identity-provider", c.APIBaseURL, url.PathEscape(serviceIdentityID)), nil)
	if err != nil {
		return err
	}

	_, err = c.Do(req)
	if err != nil && !errors.Is(err, ErrNoContent) && !errors.Is(err, ErrNotFound) {
		return err
	}
	return nil
}

// GetWorkloadIdentityProviders returns all workload identity providers.
func (c *Client) GetWorkloadIdentityProviders() ([]WorkloadIdentityProvider, error) {
	req, err := http.NewRequest("GET", fmt.Sprintf("%s/workload/identity-providers", c.APIBaseURL), nil)
	if err != nil {
		return nil, err
	}

	body, err := c.Do(req)
	if err != nil {
		if errors.Is(err, ErrNoContent) {
			return []WorkloadIdentityProvider{}, nil
		}
		return nil, err
	}

	providers := make([]WorkloadIdentityProvider, 0)
	if strings.TrimSpace(string(body)) == emptyString {
		return providers, nil
	}
	if err := json.Unmarshal(body, &providers); err != nil {
		return nil, err
	}
	return providers, nil
}

// GetWorkloadIdentityProviderByName returns the workload identity provider with exactly this name.
func (c *Client) GetWorkloadIdentityProviderByName(name string) (*WorkloadIdentityProvider, error) {
	providers, err := c.GetWorkloadIdentityProviders()
	if err != nil {
		return nil, err
	}

	var matches []WorkloadIdentityProvider
	for _, p := range providers {
		if p.Name == name {
			matches = append(matches, p)
		}
	}
	switch len(matches) {
	case 0:
		return nil, ErrNotFound
	case 1:
		return &matches[0], nil
	default:
		return nil, fmt.Errorf("found %d workload identity providers named %q", len(matches), name)
	}
}

// GetUserAttributes returns every identity attribute (built-in and custom). Service identity
// attributes and federated mapping attributes reference these by ID.
func (c *Client) GetUserAttributes() ([]UserAttribute, error) {
	req, err := http.NewRequest("GET", fmt.Sprintf("%s/users/attributes", c.APIBaseURL), nil)
	if err != nil {
		return nil, err
	}

	body, err := c.Do(req)
	if err != nil {
		if errors.Is(err, ErrNoContent) {
			return []UserAttribute{}, nil
		}
		return nil, err
	}

	attributes := make([]UserAttribute, 0)
	if strings.TrimSpace(string(body)) == emptyString {
		return attributes, nil
	}
	if err := json.Unmarshal(body, &attributes); err != nil {
		return nil, err
	}
	return attributes, nil
}
