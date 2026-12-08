package resources

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"

	"github.com/britive/terraform-provider-britive/britive-client-go"
	"github.com/britive/terraform-provider-britive/britive/helpers/utils"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/mapplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/objectplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                = &SAMLIdentityProviderResource{}
	_ resource.ResourceWithConfigure   = &SAMLIdentityProviderResource{}
	_ resource.ResourceWithImportState = &SAMLIdentityProviderResource{}
	_ resource.ResourceWithModifyPlan  = &SAMLIdentityProviderResource{}
)

const (
	samlIdentityProviderType     = "SAML"
	identityProviderDefaultValue = "Generic"
	scimMappingOpAdd             = "add"
	scimMappingOpRemove          = "remove"
)

// identityProviderProviders are the values the API accepts for both the SSO
// and the SCIM provider (GET /identity-providers/sso-providers and /scim-providers).
var identityProviderProviders = []string{"Generic", "Azure"}

// scimAttributeNames is the list returned by GET /identity-providers/scim-attributes.
var scimAttributeNames = []string{
	"active",
	`addresses[type eq "other"].country`, `addresses[type eq "work"].country`, `addresses[type eq "home"].country`,
	`addresses[type eq "other"].formatted`, `addresses[type eq "work"].formatted`, `addresses[type eq "home"].formatted`,
	`addresses[type eq "other"].locality`, `addresses[type eq "work"].locality`, `addresses[type eq "home"].locality`,
	`addresses[type eq "other"].postalCode`, `addresses[type eq "work"].postalCode`, `addresses[type eq "home"].postalCode`,
	`addresses[type eq "other"].region`, `addresses[type eq "work"].region`, `addresses[type eq "home"].region`,
	`addresses[type eq "other"].streetAddress`, `addresses[type eq "work"].streetAddress`, `addresses[type eq "home"].streetAddress`,
	"displayName",
	`emails[type eq "other"]`, `emails[type eq "work"]`, `emails[type eq "home"]`,
	"locale", "name.givenName", "name.familyName", "nickName",
	`phoneNumbers[type eq "other"]`, `phoneNumbers[type eq "pager"]`, `phoneNumbers[type eq "work"]`,
	`phoneNumbers[type eq "mobile"]`, `phoneNumbers[type eq "fax"]`, `phoneNumbers[type eq "home"]`,
	"preferredLanguage", "profileUrl", "timezone", "title", "userName", "userType",
	"costCenter", "department", "division", "employeeNumber", "manager.displayName", "manager.value", "organization",
}

func NewSAMLIdentityProviderResource() resource.Resource {
	return &SAMLIdentityProviderResource{}
}

// SAMLIdentityProviderResource manages an identity provider of type SAML.
// Other identity provider types get their own resources.
type SAMLIdentityProviderResource struct {
	client *britive.Client
}

type SAMLIdentityProviderResourceModel struct {
	ID                       types.String `tfsdk:"id"`
	Name                     types.String `tfsdk:"name"`
	Description              types.String `tfsdk:"description"`
	SsoProvider              types.String `tfsdk:"sso_provider"`
	ScimProvider             types.String `tfsdk:"scim_provider"`
	AllowEditingExternalTags types.Bool   `tfsdk:"allow_editing_external_tags"`
	SamlMetadata             types.String `tfsdk:"saml_metadata"`
	SamlMetadataFile         types.String `tfsdk:"saml_metadata_file"`
	SamlMetadataHash         types.String `tfsdk:"saml_metadata_hash"`
	// ScimAttributeMappings is a types.Set, not a Go slice: when the block is
	// built with a dynamic block on a resource that uses for_each/count, the
	// whole collection is unknown during plan, and a slice cannot hold unknown.
	// Use scimMappingsFromSet/scimMappingsToSet to read and write it.
	ScimAttributeMappings        types.Set    `tfsdk:"scim_attribute_mapping"`
	Type                         types.String `tfsdk:"type"`
	ScimEnabled                  types.Bool   `tfsdk:"scim_enabled"`
	SamlMetadataEntityID         types.String `tfsdk:"saml_metadata_entity_id"`
	SamlMetadataSsoURL           types.String `tfsdk:"saml_metadata_sso_url"`
	SamlMetadataCertificateDn    types.String `tfsdk:"saml_metadata_certificate_dn"`
	SsoConfig                    types.Object `tfsdk:"sso_config"`
	BuiltinScimAttributeMappings types.Map    `tfsdk:"builtin_scim_attribute_mappings"`
	ScimToken                    types.Object `tfsdk:"scim_token"`
}

type ScimAttributeMappingModel struct {
	UserAttributeID   types.String `tfsdk:"user_attribute_id"`
	UserAttributeName types.String `tfsdk:"user_attribute_name"`
	ScimAttribute     types.String `tfsdk:"scim_attribute"`
}

var scimAttributeMappingObjectType = types.ObjectType{
	AttrTypes: map[string]attr.Type{
		"user_attribute_id":   types.StringType,
		"user_attribute_name": types.StringType,
		"scim_attribute":      types.StringType,
	},
}

var ssoConfigAttrTypes = map[string]attr.Type{
	"acs_url":   types.StringType,
	"login_url": types.StringType,
	"entity_id": types.StringType,
	"slo_url":   types.StringType,
	"scim_url":  types.StringType,
}

var scimTokenAttrTypes = map[string]attr.Type{
	"status":     types.StringType,
	"expires_on": types.StringType,
	"created_on": types.StringType,
	"created_by": types.StringType,
}

func scimMappingsFromSet(ctx context.Context, set types.Set, diags *diag.Diagnostics) []ScimAttributeMappingModel {
	if set.IsNull() || set.IsUnknown() {
		return nil
	}
	var mappings []ScimAttributeMappingModel
	diags.Append(set.ElementsAs(ctx, &mappings, false)...)
	return mappings
}

func scimMappingsToSet(ctx context.Context, mappings []ScimAttributeMappingModel, diags *diag.Diagnostics) types.Set {
	set, d := types.SetValueFrom(ctx, scimAttributeMappingObjectType, mappings)
	diags.Append(d...)
	return set
}

func (r *SAMLIdentityProviderResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_saml_identity_provider"
}

func (r *SAMLIdentityProviderResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages a SAML identity provider: its SSO and SCIM providers, external tag editing, " +
			"SAML metadata and custom SCIM attribute mappings. The SCIM token is read-only.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:    true,
				Description: "The unique identifier of the identity provider.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				Required:    true,
				Description: "The name of the identity provider. Cannot contain `--`.",
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
					stringvalidator.RegexMatches(regexp.MustCompile(`^(?:[^-]|-[^-])*-?$`), "must not contain \"--\""),
				},
			},
			"description": schema.StringAttribute{
				Optional:    true,
				Description: "The description of the identity provider.",
			},
			"sso_provider": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(identityProviderDefaultValue),
				Description: "The SSO provider. One of `Generic` or `Azure`. Defaults to `Generic`.",
				Validators: []validator.String{
					stringvalidator.OneOf(identityProviderProviders...),
				},
			},
			"scim_provider": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(identityProviderDefaultValue),
				Description: "The SCIM provider. One of `Generic` or `Azure`. Defaults to `Generic`.",
				Validators: []validator.String{
					stringvalidator.OneOf(identityProviderProviders...),
				},
			},
			"allow_editing_external_tags": schema.BoolAttribute{
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
				Description: "Allow the name and description of external tags connected through SCIM to be edited. Defaults to `false`.",
			},
			"saml_metadata": schema.StringAttribute{
				Optional:    true,
				Description: "The identity provider's SAML metadata XML. Conflicts with `saml_metadata_file`.",
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
					stringvalidator.ConflictsWith(path.MatchRoot("saml_metadata_file")),
				},
			},
			"saml_metadata_file": schema.StringAttribute{
				Optional:    true,
				Description: "Path to a file with the identity provider's SAML metadata XML. Conflicts with `saml_metadata`.",
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
					stringvalidator.ConflictsWith(path.MatchRoot("saml_metadata")),
				},
			},
			"saml_metadata_hash": schema.StringAttribute{
				Computed:    true,
				Description: "SHA-256 of the SAML metadata. A change uploads the metadata again.",
			},
			"type": schema.StringAttribute{
				Computed:    true,
				Description: "The identity provider type. Always `SAML`.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"scim_enabled": schema.BoolAttribute{
				Computed:    true,
				Description: "Whether SCIM is enabled for the identity provider.",
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseStateForUnknown(),
				},
			},
			"saml_metadata_entity_id": schema.StringAttribute{
				Computed:    true,
				Description: "The entity ID from the uploaded SAML metadata.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"saml_metadata_sso_url": schema.StringAttribute{
				Computed:    true,
				Description: "The SSO URL from the uploaded SAML metadata.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"saml_metadata_certificate_dn": schema.StringAttribute{
				Computed:    true,
				Description: "The certificate DN from the uploaded SAML metadata.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"sso_config": schema.SingleNestedAttribute{
				Computed:    true,
				Description: "The Britive URLs to configure in the identity provider.",
				PlanModifiers: []planmodifier.Object{
					objectplanmodifier.UseStateForUnknown(),
				},
				Attributes: map[string]schema.Attribute{
					"acs_url":   schema.StringAttribute{Computed: true, Description: "The assertion consumer service (ACS) URL."},
					"login_url": schema.StringAttribute{Computed: true, Description: "The Britive login URL for this identity provider."},
					"entity_id": schema.StringAttribute{Computed: true, Description: "The Britive entity ID."},
					"slo_url":   schema.StringAttribute{Computed: true, Description: "The single logout URL."},
					"scim_url":  schema.StringAttribute{Computed: true, Description: "The SCIM endpoint URL."},
				},
			},
			"builtin_scim_attribute_mappings": schema.MapAttribute{
				Computed:    true,
				ElementType: types.StringType,
				Description: "The built-in SCIM attribute mappings, as user attribute name to SCIM attribute. Read-only.",
				PlanModifiers: []planmodifier.Map{
					mapplanmodifier.UseStateForUnknown(),
				},
			},
			"scim_token": schema.SingleNestedAttribute{
				Computed: true,
				Description: "Details of the identity provider's SCIM token. Read-only: the token is created, regenerated " +
					"and given its expiry in the Britive UI. The token value is never read or stored. Null when there is no token.",
				PlanModifiers: []planmodifier.Object{
					objectplanmodifier.UseStateForUnknown(),
				},
				Attributes: map[string]schema.Attribute{
					"status":     schema.StringAttribute{Computed: true, Description: "The token status, for example `Active`."},
					"expires_on": schema.StringAttribute{Computed: true, Description: "When the token expires."},
					"created_on": schema.StringAttribute{Computed: true, Description: "When the token was created."},
					"created_by": schema.StringAttribute{Computed: true, Description: "Who created the token."},
				},
			},
		},
		Blocks: map[string]schema.Block{
			"scim_attribute_mapping": schema.SetNestedBlock{
				Description: "A custom SCIM attribute mapping. Built-in mappings are not managed here; see `builtin_scim_attribute_mappings`.",
				NestedObject: schema.NestedBlockObject{
					Attributes: map[string]schema.Attribute{
						"user_attribute_id": schema.StringAttribute{
							Required:    true,
							Description: "The ID of the Britive user attribute.",
							Validators: []validator.String{
								stringvalidator.LengthAtLeast(1),
							},
						},
						"user_attribute_name": schema.StringAttribute{
							Computed:    true,
							Description: "The name of the Britive user attribute.",
						},
						"scim_attribute": schema.StringAttribute{
							Required:    true,
							Description: "The SCIM attribute to map to, for example `department`.",
							Validators: []validator.String{
								scimAttributeValidator{},
							},
						},
					},
				},
			},
		},
	}
}

func (r *SAMLIdentityProviderResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

// ModifyPlan sets saml_metadata_hash from the inline XML or the file, so a
// changed file is planned as an update even when its path stays the same.
// When the hash changes, the metadata fields read back from the API are
// marked unknown because the upload changes them.
//
// Only scalar attributes are read: the scim_attribute_mapping block may be an
// unknown collection during plan.
func (r *SAMLIdentityProviderResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		return
	}

	var inline, file types.String
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root("saml_metadata"), &inline)...)
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root("saml_metadata_file"), &file)...)
	if resp.Diagnostics.HasError() {
		return
	}

	planHash := types.StringNull()
	switch {
	case inline.IsUnknown() || file.IsUnknown():
		planHash = types.StringUnknown()
	case !file.IsNull():
		hash, err := utils.HashFileContent(file.ValueString())
		if err != nil {
			resp.Diagnostics.AddAttributeError(
				path.Root("saml_metadata_file"),
				"Cannot Read SAML Metadata File",
				fmt.Sprintf("Could not read %s: %s", file.ValueString(), err.Error()),
			)
			return
		}
		planHash = types.StringValue(hash)
	case !inline.IsNull():
		planHash = types.StringValue(hashString(inline.ValueString()))
	}
	resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("saml_metadata_hash"), planHash)...)

	r.planMappingNames(ctx, req, resp)
	if resp.Diagnostics.HasError() || req.State.Raw.IsNull() {
		return
	}

	// A custom mapping on a built-in user attribute replaces the built-in
	// mapping (removing it does not bring the built-in back), so the built-in
	// map is only known after apply whenever the custom mappings change.
	var planMappings, stateMappings types.Set
	resp.Diagnostics.Append(resp.Plan.GetAttribute(ctx, path.Root("scim_attribute_mapping"), &planMappings)...)
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("scim_attribute_mapping"), &stateMappings)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if !scimMappingsEqual(planMappings, stateMappings) {
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("builtin_scim_attribute_mappings"), types.MapUnknown(types.StringType))...)
	}

	var stateHash types.String
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("saml_metadata_hash"), &stateHash)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if metadataNeedsUpload(planHash, stateHash) {
		for _, name := range []string{"saml_metadata_entity_id", "saml_metadata_sso_url", "saml_metadata_certificate_dn"} {
			resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root(name), types.StringUnknown())...)
		}
	}
}

// planMappingNames fills user_attribute_name in the planned mappings, from
// state when the mapping already exists, otherwise by looking the attribute up.
// Without this every mapping would show its name as known after apply.
func (r *SAMLIdentityProviderResource) planMappingNames(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	var planMappings types.Set
	resp.Diagnostics.Append(resp.Plan.GetAttribute(ctx, path.Root("scim_attribute_mapping"), &planMappings)...)
	if resp.Diagnostics.HasError() || planMappings.IsNull() || planMappings.IsUnknown() {
		return
	}
	planned := scimMappingsFromSet(ctx, planMappings, &resp.Diagnostics)
	if resp.Diagnostics.HasError() || len(planned) == 0 {
		return
	}

	known := map[string]string{}
	if !req.State.Raw.IsNull() {
		var stateMappings types.Set
		resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("scim_attribute_mapping"), &stateMappings)...)
		for _, m := range scimMappingsFromSet(ctx, stateMappings, &resp.Diagnostics) {
			if !m.UserAttributeName.IsNull() && !m.UserAttributeName.IsUnknown() {
				known[m.UserAttributeID.ValueString()] = m.UserAttributeName.ValueString()
			}
		}
		if resp.Diagnostics.HasError() {
			return
		}
	}

	changed := false
	for i, m := range planned {
		if m.UserAttributeID.IsUnknown() || m.UserAttributeID.IsNull() {
			continue
		}
		id := m.UserAttributeID.ValueString()
		name, ok := known[id]
		if !ok && r.client != nil {
			if attribute, err := r.client.GetAttribute(id); err == nil {
				name, ok = attribute.Name, true
				known[id] = name
			}
		}
		if ok && (planned[i].UserAttributeName.IsUnknown() || planned[i].UserAttributeName.ValueString() != name) {
			planned[i].UserAttributeName = types.StringValue(name)
			changed = true
		}
	}
	if changed {
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("scim_attribute_mapping"), scimMappingsToSet(ctx, planned, &resp.Diagnostics))...)
	}
}

// scimMappingsEqual treats a null and an empty mapping set as equal.
func scimMappingsEqual(a, b types.Set) bool {
	if a.IsUnknown() || b.IsUnknown() {
		return false
	}
	if len(a.Elements()) == 0 && len(b.Elements()) == 0 {
		return true
	}
	return a.Equal(b)
}

// scimAttributeValidator checks scim_attribute against the SCIM attributes the
// API accepts, with a short error instead of the full list.
type scimAttributeValidator struct{}

func (v scimAttributeValidator) Description(_ context.Context) string {
	return "must be a SCIM attribute supported by Britive"
}

func (v scimAttributeValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v scimAttributeValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	value := req.ConfigValue.ValueString()
	for _, name := range scimAttributeNames {
		if name == value {
			return
		}
	}
	resp.Diagnostics.AddAttributeError(
		req.Path,
		"Invalid SCIM Attribute",
		fmt.Sprintf("%q is not a SCIM attribute. Use the name of a SCIM attribute, not a value. "+
			"For example: department, costCenter, title, name.givenName, emails[type eq \"work\"], phoneNumbers[type eq \"mobile\"]. "+
			"See the britive_saml_identity_provider documentation for the full list.", value),
	)
}

// metadataNeedsUpload reports whether the configured metadata differs from
// what was last uploaded. Removing the metadata from the configuration does
// not count: there is no call to clear it.
func metadataNeedsUpload(planHash, stateHash types.String) bool {
	if planHash.IsNull() {
		return false
	}
	return planHash.IsUnknown() || planHash.ValueString() != stateHash.ValueString()
}

func (r *SAMLIdentityProviderResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan SAMLIdentityProviderResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	r.resolveMetadataHash(&plan, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	created, err := r.client.CreateIdentityProvider(britive.IdentityProviderCreateRequest{
		Name:        plan.Name.ValueString(),
		Description: plan.Description.ValueString(),
		Type:        samlIdentityProviderType,
	})
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Creating SAML Identity Provider",
			fmt.Sprintf("Could not create identity provider '%s': %s", plan.Name.ValueString(), err.Error()),
		)
		return
	}
	idpID := created.ID

	// Save the id right away: if a later step fails, Terraform keeps the
	// identity provider as tainted and replaces it on the next apply.
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), idpID)...)

	if created.SsoProvider != plan.SsoProvider.ValueString() ||
		created.ScimProvider != plan.ScimProvider.ValueString() ||
		created.AllowEditingExternalTags != plan.AllowEditingExternalTags.ValueBool() {
		if err := r.client.UpdateIdentityProvider(idpID, updateRequestFromPlan(&plan)); err != nil {
			resp.Diagnostics.AddError(
				"Error Creating SAML Identity Provider",
				fmt.Sprintf("Identity provider %s was created, but its settings could not be saved: %s", idpID, err.Error()),
			)
			return
		}
	}

	if err := r.uploadMetadata(idpID, &plan); err != nil {
		resp.Diagnostics.AddError(
			"Error Creating SAML Identity Provider",
			fmt.Sprintf("Identity provider %s was created, but its SAML metadata could not be uploaded: %s", idpID, err.Error()),
		)
		return
	}

	planned := scimMappingsFromSet(ctx, plan.ScimAttributeMappings, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.applyScimMappings(idpID, nil, planned); err != nil {
		resp.Diagnostics.AddError(
			"Error Creating SAML Identity Provider",
			fmt.Sprintf("Identity provider %s was created, but its SCIM attribute mappings could not be saved: %s", idpID, err.Error()),
		)
		return
	}

	plan.ID = types.StringValue(idpID)
	if err := r.refresh(ctx, &plan, &resp.Diagnostics); err != nil {
		resp.Diagnostics.AddError(
			"Error Reading SAML Identity Provider",
			fmt.Sprintf("Could not read identity provider %s after creation: %s", idpID, err.Error()),
		)
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *SAMLIdentityProviderResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state SAMLIdentityProviderResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	err := r.refresh(ctx, &state, &resp.Diagnostics)
	if errors.Is(err, britive.ErrNotFound) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Reading SAML Identity Provider",
			fmt.Sprintf("Could not read identity provider %s: %s", state.ID.ValueString(), err.Error()),
		)
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *SAMLIdentityProviderResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state SAMLIdentityProviderResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	idpID := state.ID.ValueString()
	plan.ID = state.ID
	r.resolveMetadataHash(&plan, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	if !plan.Name.Equal(state.Name) ||
		plan.Description.ValueString() != state.Description.ValueString() ||
		!plan.SsoProvider.Equal(state.SsoProvider) ||
		!plan.ScimProvider.Equal(state.ScimProvider) ||
		!plan.AllowEditingExternalTags.Equal(state.AllowEditingExternalTags) {
		if err := r.client.UpdateIdentityProvider(idpID, updateRequestFromPlan(&plan)); err != nil {
			resp.Diagnostics.AddError(
				"Error Updating SAML Identity Provider",
				fmt.Sprintf("Could not update identity provider %s: %s", idpID, err.Error()),
			)
			return
		}
	}

	if metadataNeedsUpload(plan.SamlMetadataHash, state.SamlMetadataHash) {
		if err := r.uploadMetadata(idpID, &plan); err != nil {
			resp.Diagnostics.AddError(
				"Error Updating SAML Identity Provider",
				fmt.Sprintf("Could not upload SAML metadata for identity provider %s: %s", idpID, err.Error()),
			)
			return
		}
	}

	current := scimMappingsFromSet(ctx, state.ScimAttributeMappings, &resp.Diagnostics)
	planned := scimMappingsFromSet(ctx, plan.ScimAttributeMappings, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.applyScimMappings(idpID, current, planned); err != nil {
		resp.Diagnostics.AddError(
			"Error Updating SAML Identity Provider",
			fmt.Sprintf("Could not update SCIM attribute mappings of identity provider %s: %s", idpID, err.Error()),
		)
		return
	}

	if err := r.refresh(ctx, &plan, &resp.Diagnostics); err != nil {
		resp.Diagnostics.AddError(
			"Error Reading SAML Identity Provider",
			fmt.Sprintf("Could not read identity provider %s after update: %s", idpID, err.Error()),
		)
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *SAMLIdentityProviderResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state SAMLIdentityProviderResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	err := r.client.DeleteIdentityProvider(state.ID.ValueString())
	if err != nil && !errors.Is(err, britive.ErrNotFound) {
		resp.Diagnostics.AddError(
			"Error Deleting SAML Identity Provider",
			fmt.Sprintf("Could not delete identity provider %s: %s", state.ID.ValueString(), err.Error()),
		)
	}
}

// ImportState accepts the identity provider id or name/<name>.
func (r *SAMLIdentityProviderResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	importID := strings.TrimSpace(req.ID)
	if importID == "" {
		resp.Diagnostics.AddError("Invalid Import ID", "Import ID must be the identity provider id or name/<name>.")
		return
	}

	var idp *britive.IdentityProvider
	var err error
	if name, ok := strings.CutPrefix(importID, "name/"); ok {
		idp, err = r.client.GetIdentityProviderByName(name)
	} else {
		idp, err = r.client.GetIdentityProvider(importID)
	}
	if errors.Is(err, britive.ErrNotFound) {
		resp.Diagnostics.AddError("Identity Provider Not Found", fmt.Sprintf("No identity provider matches '%s'.", importID))
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Error Importing SAML Identity Provider", err.Error())
		return
	}
	if !strings.EqualFold(idp.Type, samlIdentityProviderType) {
		resp.Diagnostics.AddError(
			"Not A SAML Identity Provider",
			fmt.Sprintf("Identity provider '%s' is of type %s. This resource only manages SAML identity providers.", idp.Name, idp.Type),
		)
		return
	}

	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), idp.ID)...)
}

// refresh reads the identity provider and its SCIM token into the model.
// Inputs the API does not return (the metadata XML, file path and hash) keep
// their current values.
func (r *SAMLIdentityProviderResource) refresh(ctx context.Context, m *SAMLIdentityProviderResourceModel, diags *diag.Diagnostics) error {
	idp, err := r.client.GetIdentityProvider(m.ID.ValueString())
	if err != nil {
		return err
	}

	m.ID = types.StringValue(idp.ID)
	m.Name = types.StringValue(idp.Name)
	if idp.Description != "" || !m.Description.IsNull() {
		m.Description = types.StringValue(idp.Description)
	}
	m.SsoProvider = types.StringValue(idp.SsoProvider)
	m.ScimProvider = types.StringValue(idp.ScimProvider)
	m.AllowEditingExternalTags = types.BoolValue(idp.AllowEditingExternalTags)
	m.Type = types.StringValue(idp.Type)
	m.ScimEnabled = types.BoolValue(idp.ScimEnabled)

	info := idp.SamlMetadata
	if info == nil {
		info = &britive.IdentityProviderSAMLInfo{}
	}
	m.SamlMetadataEntityID = types.StringValue(info.EntityID)
	m.SamlMetadataSsoURL = types.StringValue(info.SsoURL)
	m.SamlMetadataCertificateDn = types.StringValue(info.CertificateDn)

	ssoConfig := idp.SsoConfig
	if ssoConfig == nil {
		ssoConfig = &britive.IdentityProviderSSOConfig{}
	}
	ssoObj, d := types.ObjectValue(ssoConfigAttrTypes, map[string]attr.Value{
		"acs_url":   types.StringValue(ssoConfig.AcsURL),
		"login_url": types.StringValue(ssoConfig.LoginURL),
		"entity_id": types.StringValue(ssoConfig.EntityID),
		"slo_url":   types.StringValue(ssoConfig.SloURL),
		"scim_url":  types.StringValue(ssoConfig.ScimURL),
	})
	diags.Append(d...)
	m.SsoConfig = ssoObj

	builtins := map[string]attr.Value{}
	custom := make([]ScimAttributeMappingModel, 0)
	for _, mapping := range idp.UserAttributeScimMappings {
		if mapping.BuiltIn {
			builtins[mapping.AttributeName] = types.StringValue(mapping.ScimAttributeName)
			continue
		}
		custom = append(custom, ScimAttributeMappingModel{
			UserAttributeID:   types.StringValue(mapping.AttributeID),
			UserAttributeName: types.StringValue(mapping.AttributeName),
			ScimAttribute:     types.StringValue(mapping.ScimAttributeName),
		})
	}
	builtinMap, d := types.MapValue(types.StringType, builtins)
	diags.Append(d...)
	m.BuiltinScimAttributeMappings = builtinMap

	m.ScimAttributeMappings = scimMappingsToSet(ctx, custom, diags)

	m.ScimToken = r.readScimToken(idp.ID, diags)
	return nil
}

// readScimToken returns the token details, or null when the identity provider
// has no token or the details cannot be read.
func (r *SAMLIdentityProviderResource) readScimToken(idpID string, diags *diag.Diagnostics) types.Object {
	token, err := r.client.GetSCIMToken(idpID)
	if err != nil {
		if !errors.Is(err, britive.ErrNotFound) {
			diags.AddWarning(
				"Could Not Read SCIM Token",
				fmt.Sprintf("The SCIM token details of identity provider %s could not be read, so scim_token is empty: %s", idpID, err.Error()),
			)
		}
		return types.ObjectNull(scimTokenAttrTypes)
	}
	obj, d := types.ObjectValue(scimTokenAttrTypes, map[string]attr.Value{
		"status":     types.StringValue(token.Status),
		"expires_on": types.StringValue(token.ExpiresOn),
		"created_on": types.StringValue(token.CreatedOn),
		"created_by": types.StringValue(token.CreatedBy),
	})
	diags.Append(d...)
	return obj
}

func (r *SAMLIdentityProviderResource) resolveMetadataHash(plan *SAMLIdentityProviderResourceModel, diags *diag.Diagnostics) {
	if !plan.SamlMetadataHash.IsUnknown() {
		return
	}
	hash, err := metadataHash(plan)
	if err != nil {
		diags.AddAttributeError(path.Root("saml_metadata_file"), "Cannot Read SAML Metadata File", err.Error())
		return
	}
	plan.SamlMetadataHash = hash
}

func (r *SAMLIdentityProviderResource) uploadMetadata(idpID string, plan *SAMLIdentityProviderResourceModel) error {
	var xml string
	switch {
	case !plan.SamlMetadataFile.IsNull() && !plan.SamlMetadataFile.IsUnknown():
		data, err := os.ReadFile(plan.SamlMetadataFile.ValueString())
		if err != nil {
			return fmt.Errorf("could not read %s: %w", plan.SamlMetadataFile.ValueString(), err)
		}
		xml = string(data)
	case !plan.SamlMetadata.IsNull() && !plan.SamlMetadata.IsUnknown():
		xml = plan.SamlMetadata.ValueString()
	default:
		return nil
	}
	return r.client.UploadIdentityProviderSAMLMetadata(idpID, xml)
}

// applyScimMappings sends one PATCH that removes the mappings no longer
// configured and adds the new ones.
func (r *SAMLIdentityProviderResource) applyScimMappings(idpID string, current, planned []ScimAttributeMappingModel) error {
	key := func(m ScimAttributeMappingModel) string {
		return m.UserAttributeID.ValueString() + "\x00" + m.ScimAttribute.ValueString()
	}
	plannedKeys := map[string]bool{}
	for _, m := range planned {
		plannedKeys[key(m)] = true
	}
	currentKeys := map[string]bool{}
	for _, m := range current {
		currentKeys[key(m)] = true
	}

	var ops []britive.SCIMAttributeMappingOperation
	for _, m := range current {
		if !plannedKeys[key(m)] {
			op, err := r.mappingOperation(m, scimMappingOpRemove)
			if err != nil {
				return err
			}
			ops = append(ops, op)
		}
	}
	for _, m := range planned {
		if !currentKeys[key(m)] {
			op, err := r.mappingOperation(m, scimMappingOpAdd)
			if err != nil {
				return err
			}
			ops = append(ops, op)
		}
	}
	sort.SliceStable(ops, func(i, j int) bool { return ops[i].Op == scimMappingOpRemove && ops[j].Op != scimMappingOpRemove })

	return r.client.PatchSCIMAttributeMappings(idpID, ops)
}

// mappingOperation builds a mapping PATCH item. The API takes the attribute's
// name as well as its id, so the name is looked up.
func (r *SAMLIdentityProviderResource) mappingOperation(m ScimAttributeMappingModel, op string) (britive.SCIMAttributeMappingOperation, error) {
	attribute, err := r.client.GetAttribute(m.UserAttributeID.ValueString())
	if err != nil {
		return britive.SCIMAttributeMappingOperation{}, fmt.Errorf("could not read user attribute %s: %w", m.UserAttributeID.ValueString(), err)
	}
	return britive.SCIMAttributeMappingOperation{
		AttributeName:     attribute.Name,
		AttributeID:       m.UserAttributeID.ValueString(),
		ScimAttributeName: m.ScimAttribute.ValueString(),
		BuiltIn:           false,
		Op:                op,
	}, nil
}

func updateRequestFromPlan(plan *SAMLIdentityProviderResourceModel) britive.IdentityProviderUpdateRequest {
	return britive.IdentityProviderUpdateRequest{
		Name:                     plan.Name.ValueString(),
		Description:              plan.Description.ValueString(),
		SsoProvider:              plan.SsoProvider.ValueString(),
		ScimProvider:             plan.ScimProvider.ValueString(),
		AllowEditingExternalTags: plan.AllowEditingExternalTags.ValueBool(),
	}
}

// metadataHash hashes the configured metadata at apply time, for when it was
// still unknown during plan (for example a file written by another resource).
func metadataHash(plan *SAMLIdentityProviderResourceModel) (types.String, error) {
	switch {
	case !plan.SamlMetadataFile.IsNull():
		hash, err := utils.HashFileContent(plan.SamlMetadataFile.ValueString())
		if err != nil {
			return types.StringNull(), err
		}
		return types.StringValue(hash), nil
	case !plan.SamlMetadata.IsNull():
		return types.StringValue(hashString(plan.SamlMetadata.ValueString())), nil
	default:
		return types.StringNull(), nil
	}
}

func hashString(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}
