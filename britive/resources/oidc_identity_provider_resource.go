package resources

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/britive/terraform-provider-britive/britive-client-go"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/defaults"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                   = &OIDCIdentityProviderResource{}
	_ resource.ResourceWithConfigure      = &OIDCIdentityProviderResource{}
	_ resource.ResourceWithImportState    = &OIDCIdentityProviderResource{}
	_ resource.ResourceWithValidateConfig = &OIDCIdentityProviderResource{}
)

const (
	oidcDefaultValidationWindow = 30
	oidcMatchTypeExact          = "EXACT"
	oidcMatchTypeRegex          = "REGEX"
)

func NewOIDCIdentityProviderResource() resource.Resource {
	return &OIDCIdentityProviderResource{}
}

// OIDCIdentityProviderResource manages an OIDC workload identity provider,
// which lets service identities authenticate with an OIDC token issued by an
// external system. Other workload identity provider types get their own resources.
type OIDCIdentityProviderResource struct {
	client *britive.Client
}

type OIDCIdentityProviderResourceModel struct {
	ID               types.String `tfsdk:"id"`
	Name             types.String `tfsdk:"name"`
	Description      types.String `tfsdk:"description"`
	IssuerURL        types.String `tfsdk:"issuer_url"`
	AllowedAudiences types.Set    `tfsdk:"allowed_audiences"`
	ValidationWindow types.Int64  `tfsdk:"validation_window"`
	// AttributeMappings is a types.Set, not a Go slice: when the block is
	// built with a dynamic block on a resource that uses for_each/count, the
	// whole collection is unknown during plan, and a slice cannot hold unknown.
	// Use oidcMappingsFromSet/oidcMappingsToSet to read and write it.
	AttributeMappings types.Set `tfsdk:"attribute_mapping"`
}

type OIDCAttributeMappingModel struct {
	IdpAttribute    types.String `tfsdk:"idp_attribute"`
	UserAttributeID types.String `tfsdk:"user_attribute_id"`
	MatchType       types.String `tfsdk:"match_type"`
}

var oidcAttributeMappingObjectType = types.ObjectType{
	AttrTypes: map[string]attr.Type{
		"idp_attribute":     types.StringType,
		"user_attribute_id": types.StringType,
		"match_type":        types.StringType,
	},
}

func oidcMappingsFromSet(ctx context.Context, set types.Set, diags *diag.Diagnostics) []OIDCAttributeMappingModel {
	if set.IsNull() || set.IsUnknown() {
		return nil
	}
	var mappings []OIDCAttributeMappingModel
	diags.Append(set.ElementsAs(ctx, &mappings, false)...)
	return mappings
}

func oidcMappingsToSet(ctx context.Context, mappings []OIDCAttributeMappingModel, diags *diag.Diagnostics) types.Set {
	if mappings == nil {
		mappings = []OIDCAttributeMappingModel{}
	}
	set, d := types.SetValueFrom(ctx, oidcAttributeMappingObjectType, mappings)
	diags.Append(d...)
	return set
}

func (r *OIDCIdentityProviderResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_oidc_identity_provider"
}

func (r *OIDCIdentityProviderResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages a Britive OIDC workload identity provider. Service identities use it to authenticate with an OIDC token issued by an external system.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:    true,
				Description: "The ID of the identity provider.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				Required:    true,
				Description: "The name of the identity provider. Must be unique in the tenant.",
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			"description": schema.StringAttribute{
				Optional:    true,
				Description: "The description of the identity provider.",
			},
			"issuer_url": schema.StringAttribute{
				Required:    true,
				Description: "The issuer URL of the OIDC tokens, matched against the token's `iss` claim. Must be unique in the tenant.",
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			"allowed_audiences": schema.SetAttribute{
				Optional:    true,
				ElementType: types.StringType,
				Description: "The audiences accepted in the token's `aud` claim.",
			},
			"validation_window": schema.Int64Attribute{
				Optional:    true,
				Computed:    true,
				Default:     staticInt64Default{value: oidcDefaultValidationWindow},
				Description: "How long, in seconds, a token is accepted after it is issued (its `iat` claim). Defaults to `30`.",
				Validators: []validator.Int64{
					int64AtLeastValidator{min: 1},
				},
			},
		},
		Blocks: map[string]schema.Block{
			"attribute_mapping": schema.SetNestedBlock{
				Description: "Maps a token claim to a Britive identity attribute. A service identity matches the provider when its attribute values match the claims.",
				NestedObject: schema.NestedBlockObject{
					Attributes: map[string]schema.Attribute{
						"idp_attribute": schema.StringAttribute{
							Required:    true,
							Description: "The name of the claim in the OIDC token, for example `repository`.",
							Validators: []validator.String{
								stringvalidator.LengthAtLeast(1),
							},
						},
						"user_attribute_id": schema.StringAttribute{
							Required:    true,
							Description: "The ID of the Britive identity attribute. Use the `britive_user_attribute` data source to look it up by name.",
							Validators: []validator.String{
								stringvalidator.LengthAtLeast(1),
							},
						},
						"match_type": schema.StringAttribute{
							Optional:    true,
							Computed:    true,
							Default:     stringdefault.StaticString(oidcMatchTypeExact),
							Description: "How the attribute value is compared with the claim: `EXACT` or `REGEX`. Defaults to `EXACT`.",
							Validators: []validator.String{
								stringvalidator.OneOf(oidcMatchTypeExact, oidcMatchTypeRegex),
							},
						},
					},
				},
			},
		},
	}
}

func (r *OIDCIdentityProviderResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

// ValidateConfig rejects two mappings to the same identity attribute: the API
// fails on create and silently keeps only one on update.
//
// Only the attribute_mapping set is read: it may be unknown during validation
// when built with a dynamic block on a resource that uses for_each/count.
func (r *OIDCIdentityProviderResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var mappingSet types.Set
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("attribute_mapping"), &mappingSet)...)
	if resp.Diagnostics.HasError() {
		return
	}

	seen := map[string]bool{}
	for _, m := range oidcMappingsFromSet(ctx, mappingSet, &resp.Diagnostics) {
		if m.UserAttributeID.IsNull() || m.UserAttributeID.IsUnknown() {
			continue
		}
		id := m.UserAttributeID.ValueString()
		if seen[id] {
			resp.Diagnostics.AddAttributeError(
				path.Root("attribute_mapping"),
				"Duplicate Identity Attribute",
				fmt.Sprintf("Identity attribute %q is used in more than one attribute_mapping block. Each identity attribute can be mapped only once.", id),
			)
			return
		}
		seen[id] = true
	}
}

func (r *OIDCIdentityProviderResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan OIDCIdentityProviderResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	request := oidcRequestFromPlan(ctx, &plan, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	created, err := r.client.CreateWorkloadIdentityProvider(request)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Creating OIDC Identity Provider",
			fmt.Sprintf("Could not create identity provider '%s': %s", plan.Name.ValueString(), err.Error()),
		)
		return
	}

	plan.ID = types.StringValue(strconv.FormatInt(created.ID, 10))
	oidcStateFromAPI(ctx, created, &plan, &resp.Diagnostics)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *OIDCIdentityProviderResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state OIDCIdentityProviderResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	idp, err := r.client.GetWorkloadIdentityProvider(state.ID.ValueString())
	if errors.Is(err, britive.ErrNotFound) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Reading OIDC Identity Provider",
			fmt.Sprintf("Could not read identity provider %s: %s", state.ID.ValueString(), err.Error()),
		)
		return
	}

	oidcStateFromAPI(ctx, idp, &state, &resp.Diagnostics)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *OIDCIdentityProviderResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state OIDCIdentityProviderResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	plan.ID = state.ID
	id, err := strconv.ParseInt(state.ID.ValueString(), 10, 64)
	if err != nil {
		resp.Diagnostics.AddError("Invalid Identity Provider ID", fmt.Sprintf("ID %q is not a number.", state.ID.ValueString()))
		return
	}

	request := oidcRequestFromPlan(ctx, &plan, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	request.ID = id

	updated, err := r.client.UpdateWorkloadIdentityProvider(request)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Updating OIDC Identity Provider",
			fmt.Sprintf("Could not update identity provider %s: %s", state.ID.ValueString(), err.Error()),
		)
		return
	}

	oidcStateFromAPI(ctx, updated, &plan, &resp.Diagnostics)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *OIDCIdentityProviderResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state OIDCIdentityProviderResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	err := r.client.DeleteWorkloadIdentityProvider(state.ID.ValueString())
	if err != nil && !errors.Is(err, britive.ErrNotFound) {
		resp.Diagnostics.AddError(
			"Error Deleting OIDC Identity Provider",
			fmt.Sprintf("Could not delete identity provider %s: %s", state.ID.ValueString(), err.Error()),
		)
	}
}

// ImportState accepts the numeric identity provider id.
func (r *OIDCIdentityProviderResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	importID := strings.TrimSpace(req.ID)
	if _, err := strconv.ParseInt(importID, 10, 64); err != nil {
		resp.Diagnostics.AddError("Invalid Import ID", fmt.Sprintf("Import ID must be the numeric identity provider id, got %q.", req.ID))
		return
	}

	idp, err := r.client.GetWorkloadIdentityProvider(importID)
	if errors.Is(err, britive.ErrNotFound) {
		resp.Diagnostics.AddError("Identity Provider Not Found", fmt.Sprintf("No workload identity provider has id %s.", importID))
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Error Importing OIDC Identity Provider", err.Error())
		return
	}
	if !strings.EqualFold(idp.IdpType, britive.WorkloadIdentityProviderTypeOIDC) {
		resp.Diagnostics.AddError(
			"Not An OIDC Identity Provider",
			fmt.Sprintf("Workload identity provider '%s' is of type %s. This resource only manages OIDC identity providers.", idp.Name, idp.IdpType),
		)
		return
	}

	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), importID)...)
}

// oidcRequestFromPlan builds the full API object. The update call replaces
// the whole provider, so every field, including each mapping's match type,
// is always sent.
func oidcRequestFromPlan(ctx context.Context, plan *OIDCIdentityProviderResourceModel, diags *diag.Diagnostics) britive.WorkloadIdentityProvider {
	request := britive.WorkloadIdentityProvider{
		IdpType:          britive.WorkloadIdentityProviderTypeOIDC,
		Name:             plan.Name.ValueString(),
		Description:      plan.Description.ValueString(),
		IssuerURL:        plan.IssuerURL.ValueString(),
		AllowedAudiences: []string{},
		ValidationWindow: plan.ValidationWindow.ValueInt64(),
		AttributesMap:    []britive.WorkloadAttributeMap{},
	}

	if !plan.AllowedAudiences.IsNull() && !plan.AllowedAudiences.IsUnknown() {
		diags.Append(plan.AllowedAudiences.ElementsAs(ctx, &request.AllowedAudiences, false)...)
	}

	for _, m := range oidcMappingsFromSet(ctx, plan.AttributeMappings, diags) {
		matchType := m.MatchType.ValueString()
		if matchType == "" {
			matchType = oidcMatchTypeExact
		}
		request.AttributesMap = append(request.AttributesMap, britive.WorkloadAttributeMap{
			IdpAttr:   m.IdpAttribute.ValueString(),
			UserAttr:  m.UserAttributeID.ValueString(),
			MatchType: matchType,
		})
	}

	return request
}

// oidcStateFromAPI copies the API object into the model. An empty description
// or audience list stays null when the model has it null, so an unset argument
// does not show a diff.
func oidcStateFromAPI(ctx context.Context, idp *britive.WorkloadIdentityProvider, model *OIDCIdentityProviderResourceModel, diags *diag.Diagnostics) {
	model.Name = types.StringValue(idp.Name)
	model.IssuerURL = types.StringValue(idp.IssuerURL)
	model.ValidationWindow = types.Int64Value(idp.ValidationWindow)

	if idp.Description != "" || !model.Description.IsNull() {
		model.Description = types.StringValue(idp.Description)
	}

	if len(idp.AllowedAudiences) > 0 {
		audiences, d := types.SetValueFrom(ctx, types.StringType, idp.AllowedAudiences)
		diags.Append(d...)
		model.AllowedAudiences = audiences
	} else {
		model.AllowedAudiences = types.SetNull(types.StringType)
	}

	mappings := make([]OIDCAttributeMappingModel, 0, len(idp.AttributesMap))
	for _, m := range idp.AttributesMap {
		mappings = append(mappings, OIDCAttributeMappingModel{
			IdpAttribute:    types.StringValue(m.IdpAttr),
			UserAttributeID: types.StringValue(m.UserAttr),
			MatchType:       types.StringValue(m.MatchType),
		})
	}
	model.AttributeMappings = oidcMappingsToSet(ctx, mappings, diags)
}

// staticInt64Default sets an Int64 attribute to a fixed value when it is not
// configured. The vendored framework does not include int64default.
type staticInt64Default struct {
	value int64
}

var _ defaults.Int64 = staticInt64Default{}

func (d staticInt64Default) Description(_ context.Context) string {
	return fmt.Sprintf("value defaults to %d", d.value)
}

func (d staticInt64Default) MarkdownDescription(ctx context.Context) string {
	return d.Description(ctx)
}

func (d staticInt64Default) DefaultInt64(_ context.Context, _ defaults.Int64Request, resp *defaults.Int64Response) {
	resp.PlanValue = types.Int64Value(d.value)
}

// int64AtLeastValidator checks that an Int64 attribute is at least min. The
// vendored validators module does not include int64validator.
type int64AtLeastValidator struct {
	min int64
}

func (v int64AtLeastValidator) Description(_ context.Context) string {
	return fmt.Sprintf("value must be at least %d", v.min)
}

func (v int64AtLeastValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v int64AtLeastValidator) ValidateInt64(_ context.Context, req validator.Int64Request, resp *validator.Int64Response) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if req.ConfigValue.ValueInt64() < v.min {
		resp.Diagnostics.AddAttributeError(
			req.Path,
			"Invalid Attribute Value",
			fmt.Sprintf("Attribute %s %s, got: %d", req.Path, v.Description(context.Background()), req.ConfigValue.ValueInt64()),
		)
	}
}
