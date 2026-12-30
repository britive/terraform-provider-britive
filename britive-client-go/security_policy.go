package britive

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

func (c *Client) securityPolicyAppURL(appID string) string {
	return fmt.Sprintf("%s/security-policies/apps/%s", c.APIBaseURL, url.PathEscape(appID))
}

// GetSecurityPolicySettings - GET /api/security-policies/apps/{appId}/settings
func (c *Client) GetSecurityPolicySettings(appID string) (*SecurityPolicySettings, error) {
	req, err := http.NewRequest(http.MethodGet, c.securityPolicyAppURL(appID)+"/settings", nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	var settings SecurityPolicySettings
	if err := json.Unmarshal(resp, &settings); err != nil {
		return nil, err
	}
	return &settings, nil
}

// PatchSecurityPolicySettings - PATCH /api/security-policies/apps/{appId}/settings.
// Only the non-nil fields are sent; the API leaves the other flag unchanged.
func (c *Client) PatchSecurityPolicySettings(appID string, settings SecurityPolicySettings) (*SecurityPolicySettings, error) {
	body, err := json.Marshal(settings)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequest(http.MethodPatch, c.securityPolicyAppURL(appID)+"/settings", strings.NewReader(string(body)))
	if err != nil {
		return nil, err
	}
	resp, err := c.DoWithLock(req, securityPolicyLockName)
	if err != nil {
		return nil, err
	}
	var result SecurityPolicySettings
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// CreateSecurityPolicy - POST /api/security-policies/apps/{appId}/policies
func (c *Client) CreateSecurityPolicy(appID string, policy SecurityPolicy) (*SecurityPolicy, error) {
	return c.writeSecurityPolicy(http.MethodPost, c.securityPolicyAppURL(appID)+"/policies", policy)
}

// UpdateSecurityPolicy - PATCH /api/security-policies/apps/{appId}/policies/{id}.
// The body is a full replace: a control left out is cleared.
func (c *Client) UpdateSecurityPolicy(appID, policyID string, policy SecurityPolicy) (*SecurityPolicy, error) {
	return c.writeSecurityPolicy(http.MethodPatch, fmt.Sprintf("%s/policies/%s", c.securityPolicyAppURL(appID), url.PathEscape(policyID)), policy)
}

func (c *Client) writeSecurityPolicy(method, endpoint string, policy SecurityPolicy) (*SecurityPolicy, error) {
	// Server-owned fields are never sent.
	policy.ID = ""
	policy.Priority = nil
	policy.CreatedOn = ""
	policy.UpdatedOn = ""
	body, err := json.Marshal(policy)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequest(method, endpoint, strings.NewReader(string(body)))
	if err != nil {
		return nil, err
	}
	resp, err := c.DoWithLock(req, securityPolicyLockName)
	if err != nil {
		return nil, err
	}
	var result SecurityPolicy
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// GetSecurityPolicy - GET /api/security-policies/apps/{appId}/policies/{id}
func (c *Client) GetSecurityPolicy(appID, policyID string) (*SecurityPolicy, error) {
	req, err := http.NewRequest(http.MethodGet, fmt.Sprintf("%s/policies/%s", c.securityPolicyAppURL(appID), url.PathEscape(policyID)), nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	var policy SecurityPolicy
	if err := json.Unmarshal(resp, &policy); err != nil {
		return nil, err
	}
	return &policy, nil
}

// GetSecurityPolicies - GET /api/security-policies/apps/{appId}/policies. Sorted by
// priority when prioritization is on, by name otherwise.
func (c *Client) GetSecurityPolicies(appID string) ([]SecurityPolicy, error) {
	req, err := http.NewRequest(http.MethodGet, c.securityPolicyAppURL(appID)+"/policies", nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	var list SecurityPolicyList
	if err := json.Unmarshal(resp, &list); err != nil {
		return nil, err
	}
	return list.Data, nil
}

// GetSecurityPolicyByName - finds an application's security policy by exact name.
func (c *Client) GetSecurityPolicyByName(appID, name string) (*SecurityPolicy, error) {
	policies, err := c.GetSecurityPolicies(appID)
	if err != nil {
		return nil, err
	}
	for i := range policies {
		if policies[i].Name == name {
			return &policies[i], nil
		}
	}
	return nil, ErrNotFound
}

// DeleteSecurityPolicy - DELETE /api/security-policies/apps/{appId}/policies/{id}
func (c *Client) DeleteSecurityPolicy(appID, policyID string) error {
	req, err := http.NewRequest(http.MethodDelete, fmt.Sprintf("%s/policies/%s", c.securityPolicyAppURL(appID), url.PathEscape(policyID)), nil)
	if err != nil {
		return err
	}
	_, err = c.DoWithLock(req, securityPolicyLockName)
	if err == nil || errors.Is(err, ErrNoContent) || errors.Is(err, ErrNotFound) {
		return nil
	}
	return err
}

// OrderSecurityPolicies - POST /api/security-policies/apps/{appId}/policies/order with
// [{id, order}], order 0-based.
func (c *Client) OrderSecurityPolicies(appID string, order []PolicyOrder) ([]PolicyOrder, error) {
	body, err := json.Marshal(order)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequest(http.MethodPost, c.securityPolicyAppURL(appID)+"/policies/order", strings.NewReader(string(body)))
	if err != nil {
		return nil, err
	}
	resp, err := c.DoWithLock(req, securityPolicyLockName)
	if err != nil {
		return nil, err
	}
	var result []PolicyOrder
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, err
	}
	return result, nil
}
