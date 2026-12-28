// Package bridge holds the pieces shared by the britive_resource_manager_bridge resource, the
// Bridge labels resource and the token ephemeral resource: IDs, and the conversion of tokens
// into Terraform values. A Bridge follows the same token rules as a broker
// pool, so the token planner and limits come from the brokerpool package.
package bridge

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/britive/terraform-provider-britive/britive-client-go"
	"github.com/britive/terraform-provider-britive/britive/helpers/brokerpool"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const (
	// Kind and ShortKind name a Bridge in token validation messages.
	Kind      = "Bridge"
	ShortKind = "Bridge"

	// KeepAliveSecondsDefault/Min/Max and DisconnectSecondsDefault are the API's documented
	// values for a Bridge.
	KeepAliveSecondsDefault  = 60
	KeepAliveSecondsMin      = 60
	KeepAliveSecondsMax      = 1200
	DisconnectSecondsDefault = 86400

	// NameMaxLength and DescriptionMaxLength are the API's documented length limits.
	NameMaxLength        = 256
	DescriptionMaxLength = 1024

	compositePrefix = "resource-manager/bridges/"
)

// NamePattern is what the API accepts for a Bridge name: letters, numbers, underscore, hyphen
// and space.
var NamePattern = regexp.MustCompile(`^[a-zA-Z0-9_\- ]+$`)

// CompositeID builds the Bridge resource's `id` value.
func CompositeID(bridgeID string) string {
	return compositePrefix + bridgeID
}

// LabelsCompositeID builds the Bridge labels resource's `id` value.
func LabelsCompositeID(bridgeID string) string {
	return CompositeID(bridgeID) + "/labels"
}

// TokenID builds the id of a token in the tokens map: {bridge_id}/{name}.
func TokenID(bridgeID, name string) string {
	return bridgeID + "/" + name
}

// ParseImportID extracts the Bridge ID from "resource-manager/bridges/{bridge_id}" or a bare
// "{bridge_id}". suffix is "" for the Bridge resource and "labels" for the labels resource,
// which also accepts "resource-manager/bridges/{bridge_id}/labels".
func ParseImportID(id, suffix string) (string, error) {
	parts := strings.Split(id, "/")
	switch {
	case len(parts) == 1 && parts[0] != "":
		return parts[0], nil
	case suffix == "" && len(parts) == 3 && parts[0] == "resource-manager" && parts[1] == "bridges" && parts[2] != "":
		return parts[2], nil
	case suffix != "" && len(parts) == 4 && parts[0] == "resource-manager" && parts[1] == "bridges" && parts[2] != "" && parts[3] == suffix:
		return parts[2], nil
	}
	expected := compositePrefix + "{bridge_id}"
	if suffix != "" {
		expected += "/" + suffix
	}
	return "", fmt.Errorf("import ID must be '%s' or '{bridge_id}', got: %s", expected, id)
}

// ParseTokenID extracts the Bridge ID and token name from "{bridge_id}/{name}" (the id of a
// token in the tokens map) or "resource-manager/bridges/{bridge_id}/tokens/{name}".
func ParseTokenID(id string) (string, string, error) {
	parts := strings.Split(id, "/")
	switch {
	case len(parts) == 2 && parts[0] != "" && parts[1] != "":
		return parts[0], parts[1], nil
	case len(parts) == 5 && parts[0] == "resource-manager" && parts[1] == "bridges" && parts[3] == "tokens" && parts[2] != "" && parts[4] != "":
		return parts[2], parts[4], nil
	default:
		return "", "", fmt.Errorf("must be 'resource-manager/bridges/{bridge_id}/tokens/{name}' or '{bridge_id}/{name}', got: %s", id)
	}
}

// TokenSpecs returns the managed fields of the API's tokens, by name.
func TokenSpecs(tokens []britive.BridgeToken) map[string]brokerpool.TokenSpec {
	specs := make(map[string]brokerpool.TokenSpec, len(tokens))
	for _, token := range tokens {
		specs[token.TokenName] = brokerpool.TokenSpec{Status: token.Status, Description: token.Description}
	}
	return specs
}

// TokensToMap converts the API's tokens into the "tokens" map value, using the same element
// type as the broker pool. The token value is deliberately not copied.
func TokensToMap(ctx context.Context, bridgeID string, tokens []britive.BridgeToken, diags *diag.Diagnostics) types.Map {
	models := make(map[string]brokerpool.TokenModel, len(tokens))
	for _, token := range tokens {
		models[token.TokenName] = brokerpool.TokenModel{
			Status:      types.StringValue(token.Status),
			Description: types.StringValue(token.Description),
			ID:          types.StringValue(TokenID(bridgeID, token.TokenName)),
			Created:     types.StringValue(token.Created),
		}
	}
	value, d := types.MapValueFrom(ctx, brokerpool.TokenObjectType, models)
	diags.Append(d...)
	return value
}
