package britive

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

// GetSupportedConstraintTypes - Returns a set of supported constraint types for a given profile permission
func (c *Client) GetSupportedConstraintTypes(profileId, permissionName, permissionType string) ([]string, error) {
	resourceURL := fmt.Sprintf(`%s/paps/%s/permissions/%s/%s/supported-constraint-types`, c.APIBaseURL, profileId, permissionName, permissionType)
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

	supportedConstraintTypes := make([]string, 0)

	err = json.Unmarshal(body, &supportedConstraintTypes)
	if err != nil {
		return nil, err
	}

	if supportedConstraintTypes == nil {
		return nil, ErrNotFound
	}

	return supportedConstraintTypes, nil
}

// CreateConstraint - Add new permission constraint
func (c *Client) CreateConstraint(profileID, permissionName, permissionType, constraintType string, constraint Constraint) (*Constraint, error) {
	rc, err := json.Marshal(constraint)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequest("PUT", fmt.Sprintf("%v/paps/%s/permissions/%s/%s/constraints/%s?operation=add", c.APIBaseURL, profileID, permissionName, permissionType, constraintType), strings.NewReader(string(rc)))
	if err != nil {
		return nil, err
	}

	_, err = c.DoWithLock(req, constraintLockName)
	if errors.Is(err, ErrNoContent) || err == nil {
		return &constraint, nil
	}

	return nil, err
}

// CreateConditionConstraint - Add new permission constraint of condition type
func (c *Client) CreateConditionConstraint(profileID, permissionName, permissionType, constraintType string, constraint ConditionConstraint) (*ConditionConstraint, error) {
	rc, err := json.Marshal(constraint)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequest("PUT", fmt.Sprintf("%v/paps/%s/permissions/%s/%s/constraints/%s?operation=add", c.APIBaseURL, profileID, permissionName, permissionType, constraintType), strings.NewReader(string(rc)))
	if err != nil {
		return nil, err
	}

	_, err = c.DoWithLock(req, constraintLockName)
	if errors.Is(err, ErrNoContent) || err == nil {
		return &constraint, nil
	}

	return nil, err
}

// GetConstraint - Get permission constraint
func (c *Client) GetConstraint(profileID, permissionName, permissionType, constraintType string) (*ConstraintResult, error) {
	req, err := http.NewRequest("GET", fmt.Sprintf("%s/paps/%s/permissions/%s/%s/constraints/%s", c.APIBaseURL, profileID, permissionName, permissionType, constraintType), nil)
	if err != nil {
		return nil, err
	}

	body, err := c.Do(req)
	if err != nil {
		return nil, constraintGone(err)
	}

	if string(body) == emptyString {
		return nil, ErrNotFound
	}

	constraint := &ConstraintResult{}
	err = json.Unmarshal([]byte(body), &constraint)
	if err != nil {
		return nil, err
	}

	if constraint == nil {
		return nil, ErrNotFound
	}

	return constraint, nil
}

// GetConditionConstraint - Get permission constraint of condition type
func (c *Client) GetConditionConstraint(profileID, permissionName, permissionType, constraintType string) (*ConditionConstraintResult, error) {
	req, err := http.NewRequest("GET", fmt.Sprintf("%s/paps/%s/permissions/%s/%s/constraints/%s", c.APIBaseURL, profileID, permissionName, permissionType, constraintType), nil)
	if err != nil {
		return nil, err
	}

	body, err := c.Do(req)
	if err != nil {
		return nil, constraintGone(err)
	}

	if string(body) == emptyString {
		return nil, ErrNotFound
	}

	constraint := &ConditionConstraintResult{}
	err = json.Unmarshal([]byte(body), &constraint)
	if err != nil {
		return nil, err
	}

	if constraint == nil {
		return nil, ErrNotFound
	}

	return constraint, nil
}

// DeleteConstraint - Delete permission constraint
func (c *Client) DeleteConstraint(profileID, permissionName, permissionType, constraintType, constraintName string) error {
	if strings.EqualFold(constraintType, "condition") {
		co := ConditionConstraint{}
		co.Title = constraintName

		rc, err := json.Marshal(co)
		if err != nil {
			return err
		}

		req, err := http.NewRequest("PUT", fmt.Sprintf("%v/paps/%s/permissions/%s/%s/constraints/%s?operation=remove", c.APIBaseURL, profileID, permissionName, permissionType, constraintType), strings.NewReader(string(rc)))
		if err != nil {
			return err
		}

		_, err = c.DoWithLock(req, constraintLockName)
		if errors.Is(err, ErrNoContent) || err == nil {
			return nil
		}

		return constraintGone(err)
	} else {
		co := Constraint{}
		co.Name = constraintName

		rc, err := json.Marshal(co)
		if err != nil {
			return err
		}

		req, err := http.NewRequest("PUT", fmt.Sprintf("%v/paps/%s/permissions/%s/%s/constraints/%s?operation=remove", c.APIBaseURL, profileID, permissionName, permissionType, constraintType), strings.NewReader(string(rc)))
		if err != nil {
			return err
		}

		_, err = c.DoWithLock(req, constraintLockName)
		if errors.Is(err, ErrNoContent) || err == nil {
			return nil
		}

		return constraintGone(err)
	}
}

// Error codes Britive returns with HTTP 400, not 404, when the object a
// constraint call names is gone.
const (
	errCodePermissionNotFound = "E1003"  // "Permission and permission-type not found."
	errCodeProfileNotFound    = "P-0002" // "Error in getting numeric id for profile."
)

// constraintGone turns Britive's "permission not found" and "profile not
// found" errors into ErrNotFound: either way the constraint no longer exists.
// Other errors are returned unchanged.
func constraintGone(err error) error {
	if err == nil {
		return nil
	}
	for _, code := range []string{errCodePermissionNotFound, errCodeProfileNotFound} {
		if strings.HasPrefix(err.Error(), code+": ") {
			return fmt.Errorf("%w: %s", ErrNotFound, err.Error())
		}
	}
	return err
}

// permissionConditionURL - URL of the condition of a profile permission.
// It uses the "condition" constraint type with a {condition, conditionVersion} body.
func (c *Client) permissionConditionURL(profileID, permissionName, permissionType, operation string) string {
	u := fmt.Sprintf("%s/paps/%s/permissions/%s/%s/constraints/condition", c.APIBaseURL, profileID, permissionName, permissionType)
	if operation != "" {
		u += "?operation=" + operation
	}
	return u
}

// GetPermissionCondition - Get the condition of a profile permission.
// Returns ErrNotFound when the permission has no condition.
func (c *Client) GetPermissionCondition(profileID, permissionName, permissionType string) (*PermissionCondition, error) {
	req, err := http.NewRequest("GET", c.permissionConditionURL(profileID, permissionName, permissionType, ""), nil)
	if err != nil {
		return nil, err
	}

	body, err := c.Do(req)
	if err != nil {
		return nil, constraintGone(err)
	}

	if string(body) == emptyString {
		return nil, ErrNotFound
	}

	result := PermissionConditionResult{}
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, err
	}

	// The API answers {"result": null} before a condition was ever added and
	// {"result": []} after one was removed.
	if len(result.Result) == 0 {
		return nil, ErrNotFound
	}

	return &result.Result[0], nil
}

// ValidatePermissionCondition - Ask Britive whether a condition is valid.
// An invalid condition is not an error: check the Success field.
func (c *Client) ValidatePermissionCondition(profileID, permissionName, permissionType, condition string) (*PermissionConditionValidation, error) {
	return c.validateCondition(profileID, permissionName, permissionType, PermissionCondition{Condition: condition})
}

// ValidateConditionConstraint - Ask Britive whether a title/expression
// condition is valid. An invalid condition is not an error: check the
// Success field; Message then holds the lint results.
func (c *Client) ValidateConditionConstraint(profileID, permissionName, permissionType string, constraint ConditionConstraint) (*PermissionConditionValidation, error) {
	return c.validateCondition(profileID, permissionName, permissionType, constraint)
}

// validateCondition sends a condition body to the "condition" constraint
// type with operation=validate.
func (c *Client) validateCondition(profileID, permissionName, permissionType string, condition interface{}) (*PermissionConditionValidation, error) {
	rb, err := json.Marshal(condition)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequest("PUT", c.permissionConditionURL(profileID, permissionName, permissionType, "validate"), strings.NewReader(string(rb)))
	if err != nil {
		return nil, err
	}

	body, err := c.Do(req)
	if err != nil {
		return nil, err
	}

	validation := PermissionConditionValidation{}
	if err := json.Unmarshal(body, &validation); err != nil {
		return nil, err
	}

	return &validation, nil
}

// AddPermissionCondition - Set the condition of a profile permission.
// Used for both create and update: adding replaces any existing condition.
func (c *Client) AddPermissionCondition(profileID, permissionName, permissionType string, condition PermissionCondition) error {
	rb, err := json.Marshal(condition)
	if err != nil {
		return err
	}

	req, err := http.NewRequest("POST", c.permissionConditionURL(profileID, permissionName, permissionType, "add"), strings.NewReader(string(rb)))
	if err != nil {
		return err
	}

	_, err = c.DoWithLock(req, constraintLockName)
	if errors.Is(err, ErrNoContent) {
		return nil
	}

	return err
}

// DeletePermissionCondition - Remove the condition of a profile permission.
func (c *Client) DeletePermissionCondition(profileID, permissionName, permissionType string) error {
	req, err := http.NewRequest("PUT", c.permissionConditionURL(profileID, permissionName, permissionType, "remove"), strings.NewReader("{}"))
	if err != nil {
		return err
	}

	_, err = c.DoWithLock(req, constraintLockName)
	if errors.Is(err, ErrNoContent) {
		return nil
	}

	return constraintGone(err)
}
