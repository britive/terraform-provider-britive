package ephemeralresources

import (
	"context"
	"errors"
	"fmt"
	"log"

	"github.com/britive/terraform-provider-britive/britive-client-go"
	"github.com/britive/terraform-provider-britive/britive/helpers/bridge"
	"github.com/hashicorp/terraform-plugin-framework/ephemeral"
	"github.com/hashicorp/terraform-plugin-framework/ephemeral/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ ephemeral.EphemeralResource              = &BridgeTokenEphemeralResource{}
	_ ephemeral.EphemeralResourceWithConfigure = &BridgeTokenEphemeralResource{}
)

// BridgeTokenEphemeralResource reads the value of a Bridge token, including the Bridge's
// "default" token. The Bridge resource does not keep token values in the state; this is the
// only way to get one in Terraform.
type BridgeTokenEphemeralResource struct {
	client *britive.Client
}

// BridgeTokenEphemeralResourceModel describes the ephemeral resource data model.
type BridgeTokenEphemeralResourceModel struct {
	TokenID    types.String `tfsdk:"token_id"`
	BridgeID   types.String `tfsdk:"bridge_id"`
	Name       types.String `tfsdk:"name"`
	Status     types.String `tfsdk:"status"`
	TokenValue types.String `tfsdk:"token_value"`
}

// NewBridgeTokenEphemeralResource is a helper function to simplify the provider implementation.
func NewBridgeTokenEphemeralResource() ephemeral.EphemeralResource {
	return &BridgeTokenEphemeralResource{}
}

// Metadata returns the ephemeral resource type name.
func (r *BridgeTokenEphemeralResource) Metadata(_ context.Context, req ephemeral.MetadataRequest, resp *ephemeral.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_resource_manager_bridge_token"
}

// Schema defines the schema for the ephemeral resource.
func (r *BridgeTokenEphemeralResource) Schema(_ context.Context, _ ephemeral.SchemaRequest, resp *ephemeral.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Reads the value of a Britive resource manager Bridge token. The value is never stored in the state or in a plan file.",
		Attributes: map[string]schema.Attribute{
			"token_id": schema.StringAttribute{
				Description: "The token to read, as {bridge_id}/{token_name}: the id of a token in the tokens map of the britive_resource_manager_bridge resource. Use {bridge_id}/default for the Bridge's default token.",
				Required:    true,
			},
			"bridge_id": schema.StringAttribute{
				Description: "The ID of the Bridge.",
				Computed:    true,
			},
			"name": schema.StringAttribute{
				Description: "The token name.",
				Computed:    true,
			},
			"status": schema.StringAttribute{
				Description: "The token status: ACTIVE or INACTIVE.",
				Computed:    true,
			},
			"token_value": schema.StringAttribute{
				Description: "The secret value the Bridge uses to connect to Britive.",
				Computed:    true,
				Sensitive:   true,
			},
		},
	}
}

// Configure adds the provider configured client to the ephemeral resource.
func (r *BridgeTokenEphemeralResource) Configure(_ context.Context, req ephemeral.ConfigureRequest, resp *ephemeral.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}

	client, ok := req.ProviderData.(*britive.Client)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Ephemeral Resource Configure Type",
			fmt.Sprintf("Expected *britive.Client, got: %T. Please report this issue to the provider developers.", req.ProviderData),
		)
		return
	}

	r.client = client
}

// Open reads the token. The token list does not return values, so the one token is read.
// Calls: GET tokens/{name} (plus GET tokens if that call fails, to tell a missing token apart).
func (r *BridgeTokenEphemeralResource) Open(ctx context.Context, req ephemeral.OpenRequest, resp *ephemeral.OpenResponse) {
	var data BridgeTokenEphemeralResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	bridgeID, name, err := bridge.ParseTokenID(data.TokenID.ValueString())
	if err != nil {
		resp.Diagnostics.AddAttributeError(
			pathTokenID, "Invalid Token ID", fmt.Sprintf("token_id %s", err.Error()),
		)
		return
	}

	log.Printf("[INFO] Reading value of Bridge token %s in Bridge %s", name, bridgeID)

	token, err := r.client.GetBridgeToken(bridgeID, name)
	if errors.Is(err, britive.ErrNotFound) {
		resp.Diagnostics.AddError(
			"Bridge Token Not Found",
			fmt.Sprintf("Bridge %s has no token named %q. Add it to the Bridge's tokens, or read a token that exists.", bridgeID, name),
		)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Error Reading Bridge Token", err.Error())
		return
	}
	if token.TokenValue == "" {
		resp.Diagnostics.AddError(
			"Bridge Token Value Not Returned",
			fmt.Sprintf("Britive did not return a value for token %q of Bridge %s.", name, bridgeID),
		)
		return
	}

	data.BridgeID = types.StringValue(bridgeID)
	data.Name = types.StringValue(name)
	data.Status = types.StringValue(token.Status)
	data.TokenValue = types.StringValue(token.TokenValue)

	resp.Diagnostics.Append(resp.Result.Set(ctx, &data)...)
}
