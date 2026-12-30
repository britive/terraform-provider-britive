package britive

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// Member types accepted in a profile policy's members.
const (
	PolicyMemberTypeUsers             = "users"
	PolicyMemberTypeTags              = "tags"
	PolicyMemberTypeServiceIdentities = "serviceIdentities"
	PolicyMemberTypeAIIdentities      = "aiIdentities"
	PolicyMemberTypeTokens            = "tokens"

	AIIdentityUserType = "AIIdentity"
)

// PolicyMemberTypes lists every member type, in the order the API expects them.
var PolicyMemberTypes = []string{
	PolicyMemberTypeUsers,
	PolicyMemberTypeTags,
	PolicyMemberTypeTokens,
	PolicyMemberTypeServiceIdentities,
	PolicyMemberTypeAIIdentities,
}

// PolicyMember is one member of a policy. The policy GET returns both fields; the members
// PATCH takes only the ID.
type PolicyMember struct {
	ID   string `json:"id,omitempty"`
	Name string `json:"name,omitempty"`
}

// PolicyMembers maps a member type (users, tags, ...) to its members.
type PolicyMembers map[string][]PolicyMember

type policyMembersResponse struct {
	Name    string        `json:"name"`
	Members PolicyMembers `json:"members"`
}

type policyMembersRequest struct {
	Members map[string][]PolicyMember `json:"members"`
}

// The members API works in one of two modes, chosen by the policy identifier in the URL (tested
// live): with the policy ID every member must be given by ID, and with the policy name every
// member must be given by name, which the server looks up itself. Mixing names and IDs in one
// request fails with PP-0005.

// GetProfilePolicyMembers returns the members of an application profile policy.
func (c *Client) GetProfilePolicyMembers(profileID, policyID string) (PolicyMembers, error) {
	_, members, err := c.GetProfilePolicyNameAndMembers(profileID, policyID)
	return members, err
}

// GetProfilePolicyNameAndMembers returns the current name and the members of an application
// profile policy.
func (c *Client) GetProfilePolicyNameAndMembers(profileID, policyID string) (string, PolicyMembers, error) {
	requestURL := fmt.Sprintf("%s/paps/%s/policies/%s", c.APIBaseURL, profileID, url.PathEscape(policyID))
	return c.getPolicyMembers(requestURL, profileID)
}

// UpdateProfilePolicyMembers replaces every member of an application profile policy, with the
// members given by ID. Only the members change; the API ignores every other policy field.
func (c *Client) UpdateProfilePolicyMembers(profileID, policyID string, members PolicyMembers) error {
	requestURL := fmt.Sprintf("%s/profile-policies/%s/policies/%s/members", c.APIBaseURL, profileID, url.PathEscape(policyID))
	return c.updatePolicyMembers(requestURL, profileID, members)
}

// UpdateProfilePolicyMembersByName replaces every member of an application profile policy, with
// the policy and every member given by name. Britive looks the names up, so no lookups are needed.
func (c *Client) UpdateProfilePolicyMembersByName(profileID, policyName string, members PolicyMembers) error {
	requestURL := fmt.Sprintf("%s/profile-policies/%s/policies/%s/members", c.APIBaseURL, profileID, url.PathEscape(policyName))
	return c.updatePolicyMembers(requestURL, profileID, members)
}

// GetResourceManagerProfilePolicyMembers returns the members of a resource manager profile policy.
func (c *Client) GetResourceManagerProfilePolicyMembers(profileID, policyID string) (PolicyMembers, error) {
	_, members, err := c.GetResourceManagerProfilePolicyNameAndMembers(profileID, policyID)
	return members, err
}

// GetResourceManagerProfilePolicyNameAndMembers returns the current name and the members of a
// resource manager profile policy.
func (c *Client) GetResourceManagerProfilePolicyNameAndMembers(profileID, policyID string) (string, PolicyMembers, error) {
	requestURL := fmt.Sprintf("%s/resource-manager/profiles/%s/policies/%s", c.APIBaseURL, profileID, url.PathEscape(policyID))
	return c.getPolicyMembers(requestURL, resourceManagerProfilePolicyLock)
}

// UpdateResourceManagerProfilePolicyMembers replaces every member of a resource manager profile
// policy, with the members given by ID. Only the members change; the API ignores every other
// policy field.
func (c *Client) UpdateResourceManagerProfilePolicyMembers(profileID, policyID string, members PolicyMembers) error {
	requestURL := fmt.Sprintf("%s/resource-manager/profiles/%s/policies/%s/members", c.APIBaseURL, profileID, url.PathEscape(policyID))
	return c.updatePolicyMembers(requestURL, resourceManagerProfilePolicyLock, members)
}

// UpdateResourceManagerProfilePolicyMembersByName replaces every member of a resource manager
// profile policy, with the policy and every member given by name.
func (c *Client) UpdateResourceManagerProfilePolicyMembersByName(profileID, policyName string, members PolicyMembers) error {
	requestURL := fmt.Sprintf("%s/resource-manager/profiles/%s/policies/%s/members", c.APIBaseURL, profileID, url.PathEscape(policyName))
	return c.updatePolicyMembers(requestURL, resourceManagerProfilePolicyLock, members)
}

func (c *Client) getPolicyMembers(requestURL, lock string) (string, PolicyMembers, error) {
	req, err := http.NewRequest("GET", requestURL, nil)
	if err != nil {
		return "", nil, err
	}

	body, err := c.DoWithLock(req, lock)
	if err != nil {
		return "", nil, err
	}
	if len(body) == 0 {
		return "", nil, ErrNotFound
	}

	var resp policyMembersResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return "", nil, err
	}
	if resp.Members == nil {
		resp.Members = PolicyMembers{}
	}
	return resp.Name, resp.Members, nil
}

func (c *Client) updatePolicyMembers(requestURL, lock string, members PolicyMembers) error {
	// The API replaces the whole list, so every member type is sent, empty ones as []. Each
	// member is sent as given: by ID if it has one, otherwise by name. Britive rejects a request
	// that mixes the two, and that error is returned as it is.
	payload := policyMembersRequest{Members: make(map[string][]PolicyMember, len(PolicyMemberTypes))}
	for _, memberType := range PolicyMemberTypes {
		items := make([]PolicyMember, 0, len(members[memberType]))
		for _, m := range members[memberType] {
			if m.ID != emptyString {
				items = append(items, PolicyMember{ID: m.ID})
			} else {
				items = append(items, PolicyMember{Name: m.Name})
			}
		}
		payload.Members[memberType] = items
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	req, err := http.NewRequest("PATCH", requestURL, strings.NewReader(string(body)))
	if err != nil {
		return err
	}

	respBody, err := c.DoWithLock(req, lock)
	if err == nil || errors.Is(err, ErrNoContent) {
		return nil
	}
	if errors.Is(err, ErrNotFound) {
		// Show the backend's own 404 message instead of the generic "could not find".
		var apiErr HTTPErrorResponse
		if json.Unmarshal(respBody, &apiErr) == nil && apiErr.Message != emptyString {
			return &notFoundError{message: fmt.Sprintf("%s: %s", apiErr.ErrorCode, apiErr.Message)}
		}
	}
	return err
}

// notFoundError carries the backend's 404 message and still matches errors.Is(err, ErrNotFound).
type notFoundError struct {
	message string
}

func (e *notFoundError) Error() string { return e.message }

func (e *notFoundError) Unwrap() error { return ErrNotFound }

// ResolvePolicyMemberID returns the ID of the member of the given type with the given name.
// It fails when no member, or more than one, has that name.
func (c *Client) ResolvePolicyMemberID(memberType, name string) (string, error) {
	switch memberType {
	case PolicyMemberTypeUsers:
		user, err := c.GetUserByName(name)
		if err != nil {
			if errors.Is(err, ErrNotFound) {
				return "", fmt.Errorf("no user named %q", name)
			}
			return "", err
		}
		if user.UserID == emptyString {
			return "", fmt.Errorf("no user named %q", name)
		}
		return user.UserID, nil

	case PolicyMemberTypeTags:
		tags, err := c.GetTagsByName(name)
		if err != nil {
			if errors.Is(err, ErrNotFound) {
				return "", fmt.Errorf("no tag named %q", name)
			}
			return "", err
		}
		if len(tags) > 1 {
			return "", fmt.Errorf("%d tags are named %q; use the tag ID instead", len(tags), name)
		}
		return tags[0].ID, nil

	case PolicyMemberTypeServiceIdentities, PolicyMemberTypeAIIdentities:
		userType := ServiceIdentityUserType
		label := "service identity"
		if memberType == PolicyMemberTypeAIIdentities {
			userType = AIIdentityUserType
			label = "AI identity"
		}
		matches, err := c.findUsersOfTypeByName(userType, name)
		if err != nil {
			return "", err
		}
		switch len(matches) {
		case 0:
			return "", fmt.Errorf("no %s named %q", label, name)
		case 1:
			return matches[0].UserID, nil
		default:
			return "", fmt.Errorf("%d %s members are named %q; use the ID instead", len(matches), label, name)
		}

	default:
		return "", fmt.Errorf("members of type %q must be given by id", memberType)
	}
}

// findUsersOfTypeByName returns the identities of the given type (ServiceIdentity, AIIdentity)
// whose name matches exactly. Britive's searchText is a "contains" search, so results are
// filtered here.
func (c *Client) findUsersOfTypeByName(userType, name string) ([]ServiceIdentity, error) {
	results := make([]ServiceIdentity, 0)
	query := c.NewQueryRequest().WithSize(100).WithResult(&results)
	query.QueryParams["type"] = userType
	query.QueryParams["searchText"] = url.QueryEscape(name)
	if err := query.Query("users"); err != nil {
		return nil, err
	}

	matches := make([]ServiceIdentity, 0)
	for _, identity := range results {
		if identity.Type == userType && identity.Name == name {
			matches = append(matches, identity)
		}
	}
	return matches, nil
}

// ResolveApplicationID returns the ID of the application with the given name.
func (c *Client) ResolveApplicationID(name string) (string, error) {
	app, err := c.GetApplicationByName(name)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return "", fmt.Errorf("no application named %q", name)
		}
		return "", err
	}
	return app.AppContainerID, nil
}

// ResolveProfileID returns the ID of the application profile with the given name. Profile names
// are unique only within an application, so the application ID is required.
func (c *Client) ResolveProfileID(applicationID, name string) (string, error) {
	profile, err := c.GetProfileByName(applicationID, name)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return "", fmt.Errorf("no profile named %q in application %s", name, applicationID)
		}
		return "", err
	}
	if !strings.EqualFold(profile.Name, name) {
		return "", fmt.Errorf("no profile named %q in application %s", name, applicationID)
	}
	return profile.ProfileID, nil
}

// ResolveProfilePolicyID returns the ID of the application profile policy with the given name.
func (c *Client) ResolveProfilePolicyID(profileID, name string) (string, error) {
	policy, err := c.GetProfilePolicyByName(profileID, url.PathEscape(name))
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return "", fmt.Errorf("no policy named %q in profile %s", name, profileID)
		}
		return "", err
	}
	if policy.PolicyID == emptyString {
		return "", fmt.Errorf("no policy named %q in profile %s", name, profileID)
	}
	return policy.PolicyID, nil
}

// resourceManagerProfileSummary is one item of GET /resource-manager/profiles.
type resourceManagerProfileSummary struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// ResolveResourceManagerProfileID returns the ID of the resource manager profile with the given
// name. The list API's searchText is a "contains" search, so results are filtered here.
func (c *Client) ResolveResourceManagerProfileID(name string) (string, error) {
	results := make([]resourceManagerProfileSummary, 0)
	query := c.NewQueryRequest().WithSize(100).WithResult(&results)
	query.QueryParams["searchText"] = url.QueryEscape(name)
	if err := query.Query("resource-manager/profiles"); err != nil {
		return "", err
	}

	// Prefer exact matches; fall back to matches that differ only in capitals.
	var ids, foldIDs []string
	for _, p := range results {
		switch {
		case p.Name == name:
			ids = append(ids, p.ID)
		case strings.EqualFold(p.Name, name):
			foldIDs = append(foldIDs, p.ID)
		}
	}
	if len(ids) == 0 {
		ids = foldIDs
	}
	switch len(ids) {
	case 0:
		return "", fmt.Errorf("no resource manager profile named %q", name)
	case 1:
		return ids[0], nil
	default:
		return "", fmt.Errorf("%d resource manager profiles are named %q; use profile_id instead", len(ids), name)
	}
}

// ResolveResourceManagerProfilePolicyID returns the ID of the resource manager profile policy
// with the given name.
func (c *Client) ResolveResourceManagerProfilePolicyID(profileID, name string) (string, error) {
	policy, err := c.GetResourceManagerProfilePolicy(profileID, url.PathEscape(name))
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return "", fmt.Errorf("no policy named %q in resource manager profile %s", name, profileID)
		}
		return "", err
	}
	if policy.PolicyID == emptyString {
		return "", fmt.Errorf("no policy named %q in resource manager profile %s", name, profileID)
	}
	return policy.PolicyID, nil
}
