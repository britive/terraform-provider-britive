package britive

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// Bridges live under /resource-manager/bridge. A Bridge is a special kind of broker pool: it
// owns its tokens and labels with the same rules and body shapes as a pool (at most 3 tokens,
// at most 2 ACTIVE, at least 1 ACTIVE). Its labels decide which resources it serves. Brokers,
// cluster reports and matched resources are reported by Britive, so they are read-only here.
//
// Every write to a Bridge, or to anything under it, takes a per-Bridge lock, so parallel token
// or label changes on the same Bridge never race each other.

const bridgePath = "resource-manager/bridge"

func bridgeLock(bridgeID string) string {
	return fmt.Sprintf("%s/%s", bridgeLockName, bridgeID)
}

func (c *Client) bridgeURL(bridgeID string, parts ...string) string {
	u := fmt.Sprintf("%s/%s/%s", c.APIBaseURL, bridgePath, url.PathEscape(bridgeID))
	for _, p := range parts {
		u += "/" + url.PathEscape(p)
	}
	return u
}

// ---------------------------------------------------------------------------
// Bridges
// ---------------------------------------------------------------------------

// CreateBridge creates a Bridge. Britive also creates its "default" token, whose value comes
// back in AuthenticationToken.
func (c *Client) CreateBridge(request BridgeRequest) (*Bridge, error) {
	request.BridgeID = emptyString
	body, err := json.Marshal(request)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequest("POST", fmt.Sprintf("%s/%s", c.APIBaseURL, bridgePath), strings.NewReader(string(body)))
	if err != nil {
		return nil, err
	}

	respBody, err := c.DoWithLock(req, bridgeLockName)
	if err != nil {
		return nil, err
	}

	result := &Bridge{}
	if err := json.Unmarshal(respBody, result); err != nil {
		return nil, err
	}
	return result, nil
}

// GetBridge returns one Bridge. Returns ErrNotFound when the Bridge does not exist.
func (c *Client) GetBridge(bridgeID string) (*Bridge, error) {
	req, err := http.NewRequest("GET", c.bridgeURL(bridgeID), nil)
	if err != nil {
		return nil, err
	}

	body, err := c.Do(req)
	if err = poolGone(err); err != nil {
		return nil, err
	}
	if strings.TrimSpace(string(body)) == emptyString {
		return nil, ErrNotFound
	}

	result := &Bridge{}
	if err := json.Unmarshal(body, result); err != nil {
		return nil, err
	}
	if result.BridgeID == emptyString {
		return nil, ErrNotFound
	}
	return result, nil
}

// ListBridges returns every Bridge whose name starts with namePrefix (all Bridges when
// namePrefix is empty), following the pagination key until the last page.
func (c *Client) ListBridges(namePrefix string) ([]Bridge, error) {
	bridges := make([]Bridge, 0)
	startKey := emptyString

	for i := 0; i < remoteBrokerMaxPages; i++ {
		query := url.Values{}
		query.Set("pageSize", strconv.Itoa(remoteBrokerPageSize))
		if namePrefix != emptyString {
			query.Set("name", namePrefix)
		}
		if startKey != emptyString {
			query.Set("exclusiveStartKey", startKey)
		}

		req, err := http.NewRequest("GET", fmt.Sprintf("%s/%s?%s", c.APIBaseURL, bridgePath, query.Encode()), nil)
		if err != nil {
			return nil, err
		}

		body, err := c.Do(req)
		if errors.Is(err, ErrNotFound) {
			return bridges, nil
		}
		if err != nil {
			return nil, err
		}

		page := BridgePage{}
		if err := json.Unmarshal(body, &page); err != nil {
			return nil, err
		}
		bridges = append(bridges, page.Data...)

		if page.LastEvaluatedKey == emptyString || page.LastEvaluatedKey == startKey {
			return bridges, nil
		}
		startKey = page.LastEvaluatedKey
	}
	return bridges, nil
}

// UpdateBridge replaces a Bridge's name, description and timings.
func (c *Client) UpdateBridge(bridgeID string, request BridgeRequest) (*Bridge, error) {
	request.BridgeID = bridgeID
	body, err := json.Marshal(request)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequest("PUT", c.bridgeURL(bridgeID), strings.NewReader(string(body)))
	if err != nil {
		return nil, err
	}

	respBody, err := c.DoWithLock(req, bridgeLock(bridgeID))
	if err != nil {
		return nil, err
	}

	result := &Bridge{}
	if err := json.Unmarshal(respBody, result); err != nil {
		return nil, err
	}
	return result, nil
}

// DeleteBridge deletes a Bridge. Britive also deletes its tokens, labels, resource links and
// cluster reports. A Bridge that is already gone is treated as deleted.
func (c *Client) DeleteBridge(bridgeID string) error {
	req, err := http.NewRequest("DELETE", c.bridgeURL(bridgeID), nil)
	if err != nil {
		return err
	}

	_, err = c.DoWithLock(req, bridgeLock(bridgeID))
	err = poolGone(err)
	if err == nil || errors.Is(err, ErrNoContent) || errors.Is(err, ErrNotFound) {
		return nil
	}
	return err
}

// ---------------------------------------------------------------------------
// Tokens
// ---------------------------------------------------------------------------

// GetBridgeTokens returns every token of a Bridge, including the "default" token. Returns
// ErrNotFound when the Bridge does not exist.
func (c *Client) GetBridgeTokens(bridgeID string) ([]BridgeToken, error) {
	req, err := http.NewRequest("GET", c.bridgeURL(bridgeID, "tokens"), nil)
	if err != nil {
		return nil, err
	}

	body, err := c.Do(req)
	if err = poolGone(err); err != nil {
		return nil, err
	}

	tokens := make([]BridgeToken, 0)
	if strings.TrimSpace(string(body)) == emptyString {
		return tokens, nil
	}
	if err := json.Unmarshal(body, &tokens); err != nil {
		return nil, err
	}
	return tokens, nil
}

// GetBridgeToken returns one token of a Bridge by name, with its value. The token list does
// not return token values, so this reads GET tokens/{name}. When that call fails with anything
// but ErrNotFound, the list is read to tell a missing token (ErrNotFound) from another error.
// Returns ErrNotFound when the Bridge or the token does not exist.
func (c *Client) GetBridgeToken(bridgeID, tokenName string) (*BridgeToken, error) {
	req, err := http.NewRequest("GET", c.bridgeURL(bridgeID, "tokens", tokenName), nil)
	if err != nil {
		return nil, err
	}

	body, err := c.Do(req)
	if err = poolGone(err); err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, ErrNotFound
		}
		tokens, listErr := c.GetBridgeTokens(bridgeID)
		if listErr != nil {
			return nil, err
		}
		for i := range tokens {
			if tokens[i].TokenName == tokenName {
				return nil, err
			}
		}
		return nil, ErrNotFound
	}
	if strings.TrimSpace(string(body)) == emptyString || strings.TrimSpace(string(body)) == "" {
		return nil, ErrNotFound
	}

	token := &BridgeToken{}
	if err := json.Unmarshal(body, token); err != nil {
		return nil, err
	}
	if token.TokenValue == "" {
		// Not every response uses the list's key for the value.
		fields := map[string]interface{}{}
		if err := json.Unmarshal(body, &fields); err == nil {
			for _, key := range []string{"tokenValue", "token", "value"} {
				if v, ok := fields[key].(string); ok && v != "" {
					token.TokenValue = v
					break
				}
			}
		}
	}
	if token.TokenName == "" {
		token.TokenName = tokenName
	}
	return token, nil
}

// CreateBridgeToken creates a token in a Bridge. The API always creates new tokens with
// status INACTIVE.
func (c *Client) CreateBridgeToken(bridgeID string, request RemoteBrokerPoolTokenCreateRequest) (*BridgeToken, error) {
	body, err := json.Marshal(request)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequest("POST", c.bridgeURL(bridgeID, "tokens"), strings.NewReader(string(body)))
	if err != nil {
		return nil, err
	}

	respBody, err := c.DoWithLock(req, bridgeLock(bridgeID))
	if err != nil {
		return nil, err
	}

	result := &BridgeToken{}
	if err := json.Unmarshal(respBody, result); err != nil {
		return nil, err
	}
	return result, nil
}

// UpdateBridgeToken changes a token's status and/or description. This works for the Bridge's
// "default" token too.
func (c *Client) UpdateBridgeToken(bridgeID, tokenName string, request RemoteBrokerPoolTokenUpdateRequest) (*BridgeToken, error) {
	body, err := json.Marshal(request)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequest("PATCH", c.bridgeURL(bridgeID, "tokens", tokenName), strings.NewReader(string(body)))
	if err != nil {
		return nil, err
	}

	respBody, err := c.DoWithLock(req, bridgeLock(bridgeID))
	if err != nil {
		return nil, err
	}

	result := &BridgeToken{}
	if err := json.Unmarshal(respBody, result); err != nil {
		return nil, err
	}
	return result, nil
}

// DeleteBridgeToken deletes a token. A token (or Bridge) that is already gone is treated as
// deleted, because deleting a Bridge also deletes its tokens.
func (c *Client) DeleteBridgeToken(bridgeID, tokenName string) error {
	req, err := http.NewRequest("DELETE", c.bridgeURL(bridgeID, "tokens", tokenName), nil)
	if err != nil {
		return err
	}

	_, err = c.DoWithLock(req, bridgeLock(bridgeID))
	err = poolGone(err)
	if err == nil || errors.Is(err, ErrNoContent) || errors.Is(err, ErrNotFound) {
		return nil
	}
	return err
}

// ---------------------------------------------------------------------------
// Labels (same body shape as broker pool labels)
// ---------------------------------------------------------------------------

// GetBridgeLabels returns every label assigned to a Bridge. Returns ErrNotFound when the
// Bridge does not exist.
func (c *Client) GetBridgeLabels(bridgeID string) ([]RemoteBrokerPoolLabel, error) {
	req, err := http.NewRequest("GET", c.bridgeURL(bridgeID, "labels"), nil)
	if err != nil {
		return nil, err
	}

	body, err := c.Do(req)
	if err = poolGone(err); err != nil {
		return nil, err
	}

	labels := make([]RemoteBrokerPoolLabel, 0)
	if strings.TrimSpace(string(body)) == emptyString {
		return labels, nil
	}
	if err := json.Unmarshal(body, &labels); err != nil {
		return nil, err
	}
	return labels, nil
}

// CreateBridgeLabel adds a label key, with its values, to a Bridge.
func (c *Client) CreateBridgeLabel(bridgeID string, label RemoteBrokerPoolLabel) error {
	if label.LabelValues == nil {
		label.LabelValues = []string{}
	}
	body, err := json.Marshal(label)
	if err != nil {
		return err
	}

	req, err := http.NewRequest("POST", c.bridgeURL(bridgeID, "labels"), strings.NewReader(string(body)))
	if err != nil {
		return err
	}

	_, err = c.DoWithLock(req, bridgeLock(bridgeID))
	return err
}

// UpdateBridgeLabel replaces the values of a label key on a Bridge.
func (c *Client) UpdateBridgeLabel(bridgeID, key string, values []string) error {
	if values == nil {
		values = []string{}
	}
	body, err := json.Marshal(RemoteBrokerPoolLabel{LabelValues: values})
	if err != nil {
		return err
	}

	req, err := http.NewRequest("PUT", c.bridgeURL(bridgeID, "labels", key), strings.NewReader(string(body)))
	if err != nil {
		return err
	}

	_, err = c.DoWithLock(req, bridgeLock(bridgeID))
	return err
}

// DeleteBridgeLabel removes a label key from a Bridge. A label (or Bridge) that is already
// gone is treated as deleted.
func (c *Client) DeleteBridgeLabel(bridgeID, key string) error {
	req, err := http.NewRequest("DELETE", c.bridgeURL(bridgeID, "labels", key), nil)
	if err != nil {
		return err
	}

	_, err = c.DoWithLock(req, bridgeLock(bridgeID))
	err = poolGone(err)
	if err == nil || errors.Is(err, ErrNoContent) || errors.Is(err, ErrNotFound) {
		return nil
	}
	return err
}

// GetBridgesResource returns the Bridges attached to a resource (given by name or ID). Bridges
// are attached with AddBrokerPoolsResource, the same call as broker pools, but only this call
// lists them: GET .../broker-pools returns broker pools only.
func (c *Client) GetBridgesResource(serverAccessResourceName string) ([]ResourceBridge, error) {
	req, err := http.NewRequest("GET", fmt.Sprintf("%s/resource-manager/resources/%s/bridge", c.APIBaseURL, serverAccessResourceName), nil)
	if err != nil {
		return nil, err
	}

	body, err := c.Do(req)
	if err = poolGone(err); err != nil {
		return nil, err
	}

	bridges := make([]ResourceBridge, 0)
	if len(body) == 0 {
		return bridges, nil
	}
	if err := json.Unmarshal(body, &bridges); err != nil {
		return nil, err
	}
	return bridges, nil
}
