package britive

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// CreatePermissionLabel - POST /api/permission-labels
func (c *Client) CreatePermissionLabel(label PermissionLabel) (*PermissionLabel, error) {
	return c.writePermissionLabel(http.MethodPost, fmt.Sprintf("%s/permission-labels", c.APIBaseURL), label)
}

// UpdatePermissionLabel - PATCH /api/permission-labels/{id}. values is a full replace:
// keep a value by sending its ID, add one by leaving the ID out, remove one by omitting it.
func (c *Client) UpdatePermissionLabel(labelID string, label PermissionLabel) (*PermissionLabel, error) {
	label.ID = ""
	return c.writePermissionLabel(http.MethodPatch, fmt.Sprintf("%s/permission-labels/%s", c.APIBaseURL, url.PathEscape(labelID)), label)
}

func (c *Client) writePermissionLabel(method, endpoint string, label PermissionLabel) (*PermissionLabel, error) {
	if label.Values == nil {
		label.Values = []PermissionLabelValue{}
	}
	body, err := json.Marshal(label)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequest(method, endpoint, strings.NewReader(string(body)))
	if err != nil {
		return nil, err
	}
	resp, err := c.DoWithLock(req, permissionLabelLockName)
	if err != nil {
		return nil, err
	}
	var result PermissionLabel
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// GetPermissionLabel - GET /api/permission-labels/{id}
func (c *Client) GetPermissionLabel(labelID string) (*PermissionLabel, error) {
	req, err := http.NewRequest(http.MethodGet, fmt.Sprintf("%s/permission-labels/%s", c.APIBaseURL, url.PathEscape(labelID)), nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	var label PermissionLabel
	if err := json.Unmarshal(resp, &label); err != nil {
		return nil, err
	}
	return &label, nil
}

// GetPermissionLabelByName - finds a label by exact name using GET /api/permission-labels?searchText=.
// Returns ErrNotFound when no label has that exact name.
func (c *Client) GetPermissionLabelByName(name string) (*PermissionLabel, error) {
	req, err := http.NewRequest(http.MethodGet, fmt.Sprintf("%s/permission-labels?searchText=%s", c.APIBaseURL, url.QueryEscape(name)), nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	var list PermissionLabelList
	if err := json.Unmarshal(resp, &list); err != nil {
		return nil, err
	}
	for i := range list.Data {
		if list.Data[i].Name == name {
			return &list.Data[i], nil
		}
	}
	return nil, ErrNotFound
}

// DeletePermissionLabel - DELETE /api/permission-labels/{id}
func (c *Client) DeletePermissionLabel(labelID string) error {
	req, err := http.NewRequest(http.MethodDelete, fmt.Sprintf("%s/permission-labels/%s", c.APIBaseURL, url.PathEscape(labelID)), nil)
	if err != nil {
		return err
	}
	_, err = c.DoWithLock(req, permissionLabelLockName)
	if err == nil || errors.Is(err, ErrNoContent) || errors.Is(err, ErrNotFound) {
		return nil
	}
	return err
}
