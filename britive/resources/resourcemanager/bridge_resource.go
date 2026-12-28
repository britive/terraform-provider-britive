package resourcemanager

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math"
	"strings"

	"github.com/britive/terraform-provider-britive/britive-client-go"
	"github.com/britive/terraform-provider-britive/britive/helpers/bridge"
	"github.com/britive/terraform-provider-britive/britive/helpers/brokerpool"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                   = &BridgeResource{}
	_ resource.ResourceWithConfigure      = &BridgeResource{}
	_ resource.ResourceWithImportState    = &BridgeResource{}
	_ resource.ResourceWithValidateConfig = &BridgeResource{}
	_ resource.ResourceWithModifyPlan     = &BridgeResource{}
)

// BridgeResource manages a Bridge and its tokens (including the "default" token Britive
// creates with every Bridge). The tokens argument is required. Its labels are managed by
// BridgeLabelsResource. The Bridge's brokers, linked resources and cluster reports are not
// exposed by the provider.
//
// It mirrors BrokerPoolResource: a Bridge follows the same token rules as a broker pool, so
// tokens are a map inside the resource and the provider orders the token changes itself (see
// brokerpool.NextTokenStep).
//
// Token values are never kept in the state. The britive_resource_manager_bridge_token
// ephemeral resource reads them.
type BridgeResource struct {
	client *britive.Client
}

// BridgeResourceModel describes the resource data model.
type BridgeResourceModel struct {
	ID                types.String `tfsdk:"id"`
	BridgeID          types.String `tfsdk:"bridge_id"`
	Name              types.String `tfsdk:"name"`
	Description       types.String `tfsdk:"description"`
	KeepAliveSeconds  types.Int64  `tfsdk:"keep_alive_seconds"`
	DisconnectSeconds types.Int64  `tfsdk:"disconnect_seconds"`
	BrokerCount       types.Int64  `tfsdk:"broker_count"`
	Tokens            types.Map    `tfsdk:"tokens"`
}

// NewBridgeResource is a helper function to simplify the provider implementation.
func NewBridgeResource() resource.Resource {
	return &BridgeResource{}
}

// Metadata returns the resource type name.
func (r *BridgeResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_resource_manager_bridge"
}

// Schema defines the schema for the resource.
func (r *BridgeResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages a Britive resource manager Bridge and its tokens. Token values are not stored in the state; read them with the britive_resource_manager_bridge_token ephemeral resource.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "The identifier of the Bridge, in the form resource-manager/bridges/{bridge_id}.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"bridge_id": schema.StringAttribute{
				Description: "The unique identifier of the Bridge.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				Description: "The name of the Bridge. Letters, numbers, underscore, hyphen and space; up to 256 characters. Must be unique across Bridges and broker pools. Can be changed in place.",
				Required:    true,
				Validators: []validator.String{
					stringvalidator.LengthBetween(1, bridge.NameMaxLength),
					stringvalidator.RegexMatches(bridge.NamePattern, "must contain only letters, numbers, underscore, hyphen and space"),
				},
			},
			"description": schema.StringAttribute{
				Description: "The description of the Bridge, up to 1024 characters. Defaults to an empty string; removing it clears the description.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
				Validators: []validator.String{
					stringvalidator.LengthAtMost(bridge.DescriptionMaxLength),
				},
			},
			"keep_alive_seconds": schema.Int64Attribute{
				Description: "How often, in seconds, the Bridge checks in with Britive. 60 to 1200. Defaults to 60; removing it resets it to 60.",
				Optional:    true,
				Computed:    true,
				Default:     staticInt64Default{bridge.KeepAliveSecondsDefault},
				Validators: []validator.Int64{
					brokerpool.Int64Between(bridge.KeepAliveSecondsMin, bridge.KeepAliveSecondsMax),
				},
			},
			"disconnect_seconds": schema.Int64Attribute{
				Description: "After how many seconds without a check-in the Bridge is marked disconnected. Defaults to 86400; removing it resets it to 86400.",
				Optional:    true,
				Computed:    true,
				Default:     staticInt64Default{bridge.DisconnectSecondsDefault},
				Validators: []validator.Int64{
					brokerpool.Int64Between(1, math.MaxInt32),
				},
			},
			"broker_count": schema.Int64Attribute{
				Description: "The number of brokers registered to the Bridge.",
				Computed:    true,
			},
			"tokens": schema.MapNestedAttribute{
				Description: "The tokens of the Bridge, as a map with the token name as the key. The map is the exact set of tokens: a token in Britive that is not in the map is deleted. Use the key \"default\" to keep the default token Britive creates with every Bridge. At least 1 token. At most 3 tokens, at most 2 ACTIVE and at least 1 ACTIVE (Britive's limits, checked in the plan). When the Bridge is created, it must include \"default\"; after that, the default token can be changed or removed like any other token.",
				Required:    true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"status": schema.StringAttribute{
							Description: "The token status: ACTIVE or INACTIVE.",
							Required:    true,
							Validators: []validator.String{
								stringvalidator.OneOf(brokerpool.TokenStatusActive, brokerpool.TokenStatusInactive),
							},
						},
						"description": schema.StringAttribute{
							Description: "The token description. Defaults to an empty string.",
							Optional:    true,
							Computed:    true,
							Default:     stringdefault.StaticString(""),
						},
						"id": schema.StringAttribute{
							Description: "The token ID, in the form {bridge_id}/{token_name}. Pass it to the token_id of the britive_resource_manager_bridge_token ephemeral resource. Unknown until the token exists.",
							Computed:    true,
							PlanModifiers: []planmodifier.String{
								// A token added to an existing Bridge has a null prior value, which
								// must stay unknown.
								stringplanmodifier.UseNonNullStateForUnknown(),
							},
						},
						"created": schema.StringAttribute{
							Description: "When the token was created.",
							Computed:    true,
							PlanModifiers: []planmodifier.String{
								stringplanmodifier.UseNonNullStateForUnknown(),
							},
						},
					},
				},
			},
		},
	}
}

// Configure adds the provider configured client to the resource.
func (r *BridgeResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}

	client, ok := req.ProviderData.(*britive.Client)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Resource Configure Type",
			fmt.Sprintf("Expected *britive.Client, got: %T. Please report this issue to the provider developers.", req.ProviderData),
		)
		return
	}

	r.client = client
}

// ValidateConfig checks the tokens map in the plan, before any API call: token names, and
// Britive's limits (at least 1 token, at most 3 tokens, at most 2 ACTIVE, at least 1 ACTIVE).
// Tokens are changed one call at a time, so Britive would only reject a set that breaks the
// limits part-way through the apply.
func (r *BridgeResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var tokens types.Map
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("tokens"), &tokens)...)
	if resp.Diagnostics.HasError() || tokens.IsNull() || tokens.IsUnknown() {
		return
	}

	desired := make(map[string]brokerpool.TokenSpec, len(tokens.Elements()))
	for name, element := range tokens.Elements() {
		if !brokerpool.NamePattern.MatchString(name) {
			resp.Diagnostics.AddAttributeError(
				path.Root("tokens").AtMapKey(name),
				"Invalid Token Name",
				fmt.Sprintf("Token name %q must contain only letters, numbers, underscore and hyphen.", name),
			)
		}
		spec := brokerpool.TokenSpec{}
		object, ok := element.(types.Object)
		if ok && !object.IsNull() && !object.IsUnknown() {
			if status, ok := object.Attributes()["status"].(types.String); ok && !status.IsNull() && !status.IsUnknown() {
				spec.Status = status.ValueString()
			}
		}
		desired[name] = spec
	}

	for _, problem := range brokerpool.ValidateTokensFor(bridge.Kind, bridge.ShortKind, desired) {
		resp.Diagnostics.AddAttributeError(path.Root("tokens"), "Invalid Bridge Tokens", problem)
	}
}

// ModifyPlan requires the default token in tokens when the Bridge is created. Britive creates
// the default token with every Bridge, so the configuration must say how to keep it.
func (r *BridgeResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	// Only on create: no prior state, and not a destroy.
	if !req.State.Raw.IsNull() || req.Plan.Raw.IsNull() {
		return
	}

	var tokens types.Map
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root("tokens"), &tokens)...)
	if resp.Diagnostics.HasError() || tokens.IsNull() || tokens.IsUnknown() {
		return
	}
	if _, ok := tokens.Elements()[brokerpool.DefaultTokenName]; !ok {
		resp.Diagnostics.AddAttributeError(
			path.Root("tokens"),
			"Missing Default Bridge Token",
			"tokens must include \"default\" when the Bridge is created, for example: default = { status = \"ACTIVE\" }",
		)
	}
}

// Create creates the Bridge with its timings and changes the Bridge's tokens to match tokens.
// Calls: POST bridge, plus GET tokens and one call per token change.
func (r *BridgeResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan BridgeResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	log.Printf("[INFO] Creating Bridge: %s", plan.Name.ValueString())

	created, err := r.client.CreateBridge(bridgeRequest(plan))
	if err != nil {
		resp.Diagnostics.AddError("Error Creating Bridge", err.Error())
		return
	}
	bridgeID := created.BridgeID

	// The planned description (which was sent) is kept: the API leaves an empty one out. The
	// response also carries the value of the default token, which is dropped here.
	description := plan.Description
	applyBridge(bridgeID, created, &plan)
	plan.Description = description

	log.Printf("[INFO] Created Bridge: %s", bridgeID)

	// A token failure keeps the Bridge in the state with the tokens it really has, so the next
	// plan shows what is left to change.
	r.applyTokens(ctx, bridgeID, &plan, &resp.Diagnostics)

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

// Read refreshes the Terraform state with the latest data.
func (r *BridgeResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state BridgeResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	bridgeID := state.BridgeID.ValueString()
	log.Printf("[INFO] Reading Bridge: %s", bridgeID)

	found, err := r.refresh(bridgeID, &state)
	if err != nil {
		resp.Diagnostics.AddError("Error Reading Bridge", err.Error())
		return
	}
	if !found {
		log.Printf("[WARN] Bridge %s not found, removing from state", bridgeID)
		resp.State.RemoveResource(ctx)
		return
	}

	tokens, err := r.client.GetBridgeTokens(bridgeID)
	if errors.Is(err, britive.ErrNotFound) {
		log.Printf("[WARN] Bridge %s not found, removing from state", bridgeID)
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Error Reading Bridge Tokens", err.Error())
		return
	}
	state.Tokens = bridge.TokensToMap(ctx, bridgeID, tokens, &resp.Diagnostics)

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Update changes the Bridge's details. When tokens differs from the state, the Bridge's tokens
// are changed to match it.
// Calls: PUT bridge when name/description/timings changed, then GET bridge (the PUT response
// has no broker_count), plus GET tokens and one call per token change when the tokens changed.
func (r *BridgeResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state BridgeResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	bridgeID := state.BridgeID.ValueString()
	log.Printf("[INFO] Updating Bridge: %s", bridgeID)

	// The update call replaces the whole Bridge, so every field is sent whenever any changed.
	if !plan.Name.Equal(state.Name) || !plan.Description.Equal(state.Description) ||
		!plan.KeepAliveSeconds.Equal(state.KeepAliveSeconds) || !plan.DisconnectSeconds.Equal(state.DisconnectSeconds) {
		if _, err := r.client.UpdateBridge(bridgeID, bridgeRequest(plan)); err != nil {
			resp.Diagnostics.AddError("Error Updating Bridge", err.Error())
			return
		}
	}

	b, err := r.client.GetBridge(bridgeID)
	if err != nil {
		resp.Diagnostics.AddError("Error Reading Bridge", err.Error())
		return
	}

	// The planned description (which was sent) is kept: GET leaves an empty one out.
	description := plan.Description
	applyBridge(bridgeID, b, &plan)
	plan.Description = description

	log.Printf("[INFO] Updated Bridge: %s", bridgeID)

	if plan.Tokens.Equal(state.Tokens) {
		plan.Tokens = state.Tokens
	} else {
		r.applyTokens(ctx, bridgeID, &plan, &resp.Diagnostics)
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

// Delete deletes the Bridge. The API also deletes its tokens, labels and resource links.
func (r *BridgeResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state BridgeResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	bridgeID := state.BridgeID.ValueString()
	log.Printf("[INFO] Deleting Bridge: %s", bridgeID)

	if err := r.client.DeleteBridge(bridgeID); err != nil {
		resp.Diagnostics.AddError("Error Deleting Bridge", err.Error())
		return
	}

	log.Printf("[INFO] Deleted Bridge: %s", bridgeID)
}

// ImportState accepts "resource-manager/bridges/{bridge_id}" or "{bridge_id}". The framework
// calls Read right after, which fills in everything else and fails the import if the Bridge does
// not exist, so no lookup is made here. Read also reads the name, status and description of
// each token (never the value).
func (r *BridgeResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	bridgeID, err := bridge.ParseImportID(req.ID, "")
	if err != nil {
		resp.Diagnostics.AddError("Invalid Import ID", err.Error())
		return
	}

	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), bridge.CompositeID(bridgeID))...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("bridge_id"), bridgeID)...)
}

// Helper functions

// applyTokens changes the Bridge's tokens to match plan.Tokens and puts the tokens Britive
// holds afterwards into plan.Tokens. If a call fails, plan.Tokens holds the tokens Britive
// really has and an error is added, so the next plan shows what is left to change.
func (r *BridgeResource) applyTokens(ctx context.Context, bridgeID string, plan *BridgeResourceModel, diags *diag.Diagnostics) {
	desired := make(map[string]brokerpool.TokenModel, len(plan.Tokens.Elements()))
	diags.Append(plan.Tokens.ElementsAs(ctx, &desired, false)...)
	if diags.HasError() {
		return
	}
	specs := make(map[string]brokerpool.TokenSpec, len(desired))
	for name, token := range desired {
		specs[name] = brokerpool.TokenSpec{Status: token.Status.ValueString(), Description: token.Description.ValueString()}
	}

	// ValidateConfig skips the ACTIVE checks while a status is unknown, so check the set again
	// now that every status is known, before any call changes the tokens.
	if problems := brokerpool.ValidateTokensFor(bridge.Kind, bridge.ShortKind, specs); len(problems) > 0 {
		held, err := r.client.GetBridgeTokens(bridgeID)
		if err == nil {
			plan.Tokens = bridge.TokensToMap(ctx, bridgeID, held, diags)
		}
		diags.AddError("Invalid Bridge Tokens", strings.Join(problems, " "))
		return
	}

	held, err := r.syncTokens(bridgeID, specs)
	plan.Tokens = bridge.TokensToMap(ctx, bridgeID, held, diags)
	if err != nil {
		diags.AddError("Error Updating Bridge Tokens", err.Error())
	}
}

// syncTokens makes one API call at a time until the Bridge's tokens match desired, and returns
// the tokens Britive holds afterwards. The order of the calls comes from
// brokerpool.NextTokenStep, so every call is one Britive accepts. On an error, the tokens are
// read again so the caller can save what Britive really holds; if that read fails too, nil is
// returned, which leaves an empty map in the state until the next refresh reads them.
// Calls: GET tokens, plus one POST, PATCH or DELETE per step.
func (r *BridgeResource) syncTokens(bridgeID string, desired map[string]brokerpool.TokenSpec) ([]britive.BridgeToken, error) {
	held, err := r.client.GetBridgeTokens(bridgeID)
	if err != nil {
		return nil, err
	}

	for i := 0; i < maxTokenSteps; i++ {
		step, ok := brokerpool.NextTokenStep(bridge.TokenSpecs(held), desired)
		if !ok {
			return held, nil
		}
		log.Printf("[INFO] Bridge %s tokens: %s", bridgeID, step)
		held, err = r.applyTokenStep(bridgeID, step, held)
		if err != nil {
			if fresh, readErr := r.client.GetBridgeTokens(bridgeID); readErr == nil {
				held = fresh
			} else {
				held = nil
			}
			return held, fmt.Errorf("Could not %s: %w", step.Describe(), err)
		}
	}
	return held, fmt.Errorf("The tokens still do not match the configuration after %d changes.", maxTokenSteps)
}

// applyTokenStep makes the API call for step and returns held with its result. The planned
// status and description are applied locally, because responses leave out an empty description.
func (r *BridgeResource) applyTokenStep(bridgeID string, step brokerpool.TokenStep, held []britive.BridgeToken) ([]britive.BridgeToken, error) {
	switch step.Op {
	case brokerpool.TokenOpDelete:
		if err := r.client.DeleteBridgeToken(bridgeID, step.Name); err != nil {
			return held, err
		}
		next := make([]britive.BridgeToken, 0, len(held))
		for _, token := range held {
			if token.TokenName != step.Name {
				next = append(next, token)
			}
		}
		return next, nil

	case brokerpool.TokenOpCreate:
		request := britive.RemoteBrokerPoolTokenCreateRequest{TokenName: step.Name}
		if step.Description != nil {
			request.Description = *step.Description
		}
		created, err := r.client.CreateBridgeToken(bridgeID, request)
		if err != nil {
			return held, err
		}
		token := *created
		token.TokenName = step.Name
		token.TokenValue = ""
		if token.Status == "" {
			token.Status = brokerpool.TokenStatusInactive
		}
		token.Description = request.Description
		return append(held, token), nil

	default:
		updated, err := r.client.UpdateBridgeToken(bridgeID, step.Name, britive.RemoteBrokerPoolTokenUpdateRequest{
			Status:      step.Status,
			Description: step.Description,
		})
		if err != nil {
			return held, err
		}
		next := make([]britive.BridgeToken, 0, len(held))
		for _, token := range held {
			if token.TokenName == step.Name {
				merged := token
				if step.Status != nil {
					merged.Status = *step.Status
				} else if updated.Status != "" {
					merged.Status = updated.Status
				}
				if step.Description != nil {
					merged.Description = *step.Description
				}
				if updated.Created != "" {
					merged.Created = updated.Created
				}
				token = merged
			}
			next = append(next, token)
		}
		return next, nil
	}
}

// refresh reads the Bridge into model.
// It returns false when the Bridge no longer exists. Used by Read.
// Calls: GET bridge.
func (r *BridgeResource) refresh(bridgeID string, model *BridgeResourceModel) (bool, error) {
	b, err := r.client.GetBridge(bridgeID)
	if errors.Is(err, britive.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	applyBridge(bridgeID, b, model)

	return true, nil
}

// bridgeRequest builds the create/update body from the plan. Every field has a default, so all
// are known here.
func bridgeRequest(plan BridgeResourceModel) britive.BridgeRequest {
	return britive.BridgeRequest{
		Name:              plan.Name.ValueString(),
		Description:       plan.Description.ValueString(),
		KeepAliveSeconds:  int(int64OrDefault(plan.KeepAliveSeconds, bridge.KeepAliveSecondsDefault)),
		DisconnectSeconds: int(int64OrDefault(plan.DisconnectSeconds, bridge.DisconnectSecondsDefault)),
	}
}

// applyBridge copies the API's Bridge fields onto model.
func applyBridge(bridgeID string, b *britive.Bridge, model *BridgeResourceModel) {
	model.ID = types.StringValue(bridge.CompositeID(bridgeID))
	model.BridgeID = types.StringValue(bridgeID)
	model.Name = types.StringValue(b.Name)
	model.Description = types.StringValue(b.Description)
	model.KeepAliveSeconds = types.Int64Value(int64(b.KeepAliveSeconds))
	model.DisconnectSeconds = types.Int64Value(int64(b.DisconnectSeconds))
	model.BrokerCount = types.Int64Value(int64(b.BrokerCount))
}
