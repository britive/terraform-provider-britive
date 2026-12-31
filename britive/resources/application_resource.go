package resources

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/britive/terraform-provider-britive/britive-client-go"
	"github.com/britive/terraform-provider-britive/britive/helpers/applicationscan"
	"github.com/britive/terraform-provider-britive/britive/planmodifiers"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"golang.org/x/crypto/argon2"
)

var (
	_ resource.Resource                   = &ApplicationResource{}
	_ resource.ResourceWithConfigure      = &ApplicationResource{}
	_ resource.ResourceWithImportState    = &ApplicationResource{}
	_ resource.ResourceWithValidateConfig = &ApplicationResource{}
	_ resource.ResourceWithModifyPlan     = &ApplicationResource{}
)

// scanEnabledManagedPrivateKey records, in private state, whether scan_enabled has ever been
// explicitly set in this resource's config. ModifyPlan reads it back to decide whether removing
// the argument from config should turn scanning off (it was being actively managed here) or
// just stop tracking it (never set through this provider - e.g. an application that predates
// this field, or has scanning toggled some other way, like the UI). See ModifyPlan's doc
// comment for the full rationale. Mirrors resourcemanager.ResourceTypeResource.
const scanEnabledManagedPrivateKey = "scan_enabled_managed"

func NewApplicationResource() resource.Resource {
	return &ApplicationResource{}
}

type ApplicationResource struct {
	client *britive.Client
}

type ApplicationResourceModel struct {
	ID                           types.String `tfsdk:"id"`
	ApplicationType              types.String `tfsdk:"application_type"`
	Version                      types.String `tfsdk:"version"`
	CatalogAppID                 types.Int64  `tfsdk:"catalog_app_id"`
	EntityRootEnvironmentGroupID types.String `tfsdk:"entity_root_environment_group_id"`
	TaskServiceID                types.String `tfsdk:"task_service_id"`
	ScanEnabled                  types.Bool   `tfsdk:"scan_enabled"`
	// PermissionLabelPoliciesEnabled maps to the application's security policy settings
	// (GET/PATCH /api/security-policies/apps/{appId}/settings, field "enabled").
	PermissionLabelPoliciesEnabled types.Bool `tfsdk:"permission_label_policies_enabled"`
	// Properties, SensitiveProperties, and UserAccountMappings are types.Set (rather than a plain
	// Go slice) because the underlying blocks can arrive as unknown during ValidateResourceConfig
	// (e.g. when built from a value that is only known after apply). A plain slice type cannot
	// represent "unknown" and the framework will error attempting to convert it.
	Properties          types.Set `tfsdk:"properties"`
	SensitiveProperties types.Set `tfsdk:"sensitive_properties"`
	UserAccountMappings types.Set `tfsdk:"user_account_mappings"`
}

type PropertyModel struct {
	Name  types.String `tfsdk:"name"`
	Value types.String `tfsdk:"value"`
}

type UserAccountMappingModel struct {
	Name        types.String `tfsdk:"name"`
	Description types.String `tfsdk:"description"`
}

func propertyElementType() attr.Type {
	return types.ObjectType{AttrTypes: map[string]attr.Type{
		"name":  types.StringType,
		"value": types.StringType,
	}}
}

func userAccountMappingElementType() attr.Type {
	return types.ObjectType{AttrTypes: map[string]attr.Type{
		"name":        types.StringType,
		"description": types.StringType,
	}}
}

// propertiesFromSet converts a types.Set of properties into a slice. A null or unknown set
// yields an empty slice so callers can treat "not yet known" the same as "not set".
func propertiesFromSet(ctx context.Context, set types.Set) ([]PropertyModel, diag.Diagnostics) {
	var props []PropertyModel
	if set.IsNull() || set.IsUnknown() {
		return props, nil
	}
	diags := set.ElementsAs(ctx, &props, false)
	return props, diags
}

func setFromProperties(ctx context.Context, props []PropertyModel) (types.Set, diag.Diagnostics) {
	return types.SetValueFrom(ctx, propertyElementType(), props)
}

// userMappingsFromSet converts a types.Set of user account mappings into a slice. A null or
// unknown set yields an empty slice.
func userMappingsFromSet(ctx context.Context, set types.Set) ([]UserAccountMappingModel, diag.Diagnostics) {
	var mappings []UserAccountMappingModel
	if set.IsNull() || set.IsUnknown() {
		return mappings, nil
	}
	diags := set.ElementsAs(ctx, &mappings, false)
	return mappings, diags
}

func setFromUserMappings(ctx context.Context, mappings []UserAccountMappingModel) (types.Set, diag.Diagnostics) {
	return types.SetValueFrom(ctx, userAccountMappingElementType(), mappings)
}

func (r *ApplicationResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_application"
}

func (r *ApplicationResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages a Britive application.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:    true,
				Description: "The unique identifier of the application.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"application_type": schema.StringAttribute{
				Required:    true,
				Description: "Britive application type. Supported types: 'Snowflake', 'Snowflake Standalone', 'GCP', 'GCP Standalone', 'GCP WIF', 'Google Workspace', 'AWS', 'AWS Standalone', 'Azure', 'Azure WIF', 'Okta', 'Britive', 'Oracle WIF', 'Kubernetes'.",
				Validators: []validator.String{
					stringvalidator.OneOfCaseInsensitive("Snowflake", "Snowflake Standalone", "GCP", "GCP Standalone", "GCP WIF", "Google Workspace", "AWS", "AWS Standalone", "Azure", "Azure WIF", "Okta", "Britive", "Oracle WIF", "Kubernetes"),
				},
			},
			"version": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Description: "Britive application version.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"catalog_app_id": schema.Int64Attribute{
				Computed:    true,
				Description: "Britive application base catalog id.",
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.UseStateForUnknown(),
				},
			},
			"entity_root_environment_group_id": schema.StringAttribute{
				Computed:    true,
				Description: "Britive application root environment ID for AWS Standalone, Okta, Snowflake Standalone, Britive and Kubernetes applications.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"task_service_id": schema.StringAttribute{
				Description: "The ID of this application's scan task service. Registered automatically when the application is created - not independently managed by this provider. Used internally to operate on scan_enabled and britive_application_scan_schedule.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"scan_enabled": schema.BoolAttribute{
				Description: "Whether scheduled scanning is enabled for this application. Left unmanaged until explicitly set in config: an application that has never had scan_enabled set here (including one created before this field existed, or with scanning toggled on some other way, e.g. the UI) always has this simply reflect the backend's current status, with no diff, regardless of whether the argument is present. Once set here, Terraform actively manages it going forward, and removing the argument afterwards turns scanning off rather than releasing it back to 'unmanaged'.",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseStateForUnknown(),
				},
			},
			"permission_label_policies_enabled": schema.BoolAttribute{
				Description: "Whether Permission Label Policies are enabled for this application. When true, permissions can be labeled and britive_application_security_policy resources can be created for the application. Defaults to false, so removing the attribute turns the feature off. The API refuses to turn it off while any security policy exists on the application.",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
			},
		},
		Blocks: map[string]schema.Block{
			"properties": schema.SetNestedBlock{
				Description: "Britive application overwrite properties.",
				NestedObject: schema.NestedBlockObject{
					Attributes: map[string]schema.Attribute{
						"name": schema.StringAttribute{
							Required:    true,
							Description: "Britive application property name.",
						},
						"value": schema.StringAttribute{
							Required:    true,
							Description: "Britive application property value.",
						},
					},
				},
			},
			"sensitive_properties": schema.SetNestedBlock{
				Description: "Britive application overwrite sensitive properties.",
				NestedObject: schema.NestedBlockObject{
					Attributes: map[string]schema.Attribute{
						"name": schema.StringAttribute{
							Required:    true,
							Description: "Britive application property name.",
						},
						"value": schema.StringAttribute{
							Required:    true,
							Sensitive:   true,
							Description: "Britive application property value.",
							PlanModifiers: []planmodifier.String{
								planmodifiers.SensitiveHash(),
							},
						},
					},
				},
			},
			"user_account_mappings": schema.SetNestedBlock{
				Description: "Application user account (max 1).",
				NestedObject: schema.NestedBlockObject{
					Attributes: map[string]schema.Attribute{
						"name": schema.StringAttribute{
							Required:    true,
							Description: "Application user account name.",
						},
						"description": schema.StringAttribute{
							Required:    true,
							Description: "Application user account description.",
						},
					},
				},
			},
		},
	}
}

func (r *ApplicationResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var data ApplicationResourceModel

	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	properties, diags := propertiesFromSet(ctx, data.Properties)
	resp.Diagnostics.Append(diags...)
	userMappings, diags := userMappingsFromSet(ctx, data.UserAccountMappings)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Validate that properties contains displayName. If properties is not yet known (e.g. it is
	// built from a value only available after apply), skip this check - it will be re-validated
	// on a subsequent plan once the value is known.
	if !data.Properties.IsUnknown() && len(properties) > 0 {
		hasDisplayName := false
		for _, prop := range properties {
			if prop.Name.ValueString() == "displayName" {
				hasDisplayName = true
				break
			}
		}

		if !hasDisplayName {
			resp.Diagnostics.AddAttributeError(
				path.Root("properties"),
				"Missing Required Property",
				"The 'displayName' property is required in properties.",
			)
		}
	}

	// Validate user_account_mappings max 1
	if !data.UserAccountMappings.IsUnknown() && len(userMappings) > 1 {
		resp.Diagnostics.AddAttributeError(
			path.Root("user_account_mappings"),
			"Too Many Mappings",
			"user_account_mappings can contain at most 1 mapping.",
		)
	}

	// Validate properties against system apps
	if err := r.validatePropertiesAgainstSystemApps(ctx, &data); err != nil {
		resp.Diagnostics.AddError(
			"Invalid Properties",
			fmt.Sprintf("Property validation failed: %s", err.Error()),
		)
	}
}

func (r *ApplicationResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

// ModifyPlan handles the scan_enabled transition that UseStateForUnknown's own carry-forward
// gets wrong, but only for applications actively managed through Terraform: removing the
// argument from config after it was previously *set here* plans an explicit transition to
// false. Whether scan_enabled has ever been explicitly set in config is tracked in private
// state (scanEnabledManagedPrivateKey), deliberately not inferred from prior state alone -
// that's what lets an application that already had scanning on before this provider version
// supported scan_enabled (or that has it toggled some other way, e.g. the UI) keep omitting
// the argument with no diff, ever, right up until a user actually writes `scan_enabled = ...`
// in config for it. Only from that point does a later removal count as "turn it off". In every
// other case (never configured, or configured and unchanged) the attribute is left alone here.
// Mirrors resourcemanager.ResourceTypeResource.ModifyPlan.
func (r *ApplicationResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() || req.State.Raw.IsNull() {
		// Destroy, or Create - nothing to have "removed" yet; Create itself records whether
		// scan_enabled was configured, since CreateResponse.Private always starts empty.
		return
	}

	var plan, config, state ApplicationResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if !config.ScanEnabled.IsNull() {
		// Explicitly set (whether for the first time or not) - remember that scan_enabled is
		// now actively managed here, so a future removal is treated as "turn it off".
		resp.Diagnostics.Append(resp.Private.SetKey(ctx, scanEnabledManagedPrivateKey, []byte("true"))...)
		return
	}

	managed, diags := req.Private.GetKey(ctx, scanEnabledManagedPrivateKey)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	if len(managed) > 0 && !state.ScanEnabled.IsNull() && state.ScanEnabled.ValueBool() {
		plan.ScanEnabled = types.BoolValue(false)
		resp.Diagnostics.Append(resp.Plan.Set(ctx, &plan)...)
	}
}

func (r *ApplicationResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan ApplicationResourceModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// scan_enabled's managed-by-Terraform flag (see ModifyPlan) must be recorded here, not
	// just in ModifyPlan, because CreateResponse.Private always starts empty - whatever
	// ModifyPlan computed while planning a not-yet-existing resource is discarded by the
	// framework and never reaches Create.
	if !plan.ScanEnabled.IsUnknown() {
		resp.Diagnostics.Append(resp.Private.SetKey(ctx, scanEnabledManagedPrivateKey, []byte("true"))...)
	}

	// Read config to get plaintext sensitive values (plan has hashed values from SensitiveHash modifier)
	var config ApplicationResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Validate and get app catalog details
	appCatalogDetails, err := r.getAppCatalogDetails(ctx, &plan)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Validating Application Type",
			fmt.Sprintf("Could not validate application type: %s", err.Error()),
		)
		return
	}

	// Get application name from displayName property
	applicationName, err := r.getApplicationName(ctx, &plan)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Getting Application Name",
			fmt.Sprintf("Could not get application name: %s", err.Error()),
		)
		return
	}

	// Create application request
	application := britive.ApplicationRequest{
		CatalogAppId:          appCatalogDetails.CatalogAppId,
		CatalogAppDisplayName: applicationName,
	}

	appResponse, err := r.client.CreateApplication(application)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Creating Application",
			fmt.Sprintf("Could not create application: %s", err.Error()),
		)
		return
	}

	plan.ID = types.StringValue(appResponse.AppContainerId)
	plan.CatalogAppID = types.Int64Value(int64(appResponse.CatalogAppId))

	// Use plaintext sensitive values from config for the API call; plan retains hashes for state
	planForAPI := plan
	planForAPI.SensitiveProperties = config.SensitiveProperties

	// Patch properties
	properties, err := r.buildPropertiesForAPI(ctx, &planForAPI, appResponse, false)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Building Properties",
			fmt.Sprintf("Could not build properties: %s", err.Error()),
		)
		return
	}

	_, err = r.client.PatchApplicationPropertyTypes(appResponse.AppContainerId, *properties)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Patching Application Properties",
			fmt.Sprintf("Could not patch application properties: %s", err.Error()),
		)
		return
	}

	// Configure user account mappings
	userMappings, err := r.buildUserMappings(ctx, &plan)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Building User Mappings",
			fmt.Sprintf("Could not build user mappings: %s", err.Error()),
		)
		return
	}

	err = r.client.ConfigureUserMappings(appResponse.AppContainerId, *userMappings)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Configuring User Mappings",
			fmt.Sprintf("Could not configure user mappings: %s", err.Error()),
		)
		return
	}

	// Create root environment group for certain app types
	allowedEnvGroupApps := map[int]string{
		2:  "AWS Standalone",
		8:  "Okta",
		9:  "Snowflake Standalone",
		12: "Britive",
		14: "Kubernetes",
	}
	if _, ok := allowedEnvGroupApps[appResponse.CatalogAppId]; ok {
		err = r.client.CreateRootEnvironmentGroup(appResponse.AppContainerId, appResponse.CatalogAppId)
		if err != nil {
			resp.Diagnostics.AddError(
				"Error Creating Root Environment Group",
				fmt.Sprintf("Could not create root environment group: %s", err.Error()),
			)
			return
		}

		rootEnvID, err := r.client.GetRootEnvID(appResponse.AppContainerId)
		if err != nil {
			resp.Diagnostics.AddError(
				"Error Getting Root Environment ID",
				fmt.Sprintf("Could not get root environment ID: %s", err.Error()),
			)
			return
		}
		plan.EntityRootEnvironmentGroupID = types.StringValue(rootEnvID)
	}

	// Permission Label Policies: apply when configured, otherwise reflect the backend's value.
	// A failure doesn't roll back the application, which already exists; state is still written.
	if err := r.applyPermissionLabelPolicies(&plan, types.BoolNull()); err != nil {
		resp.Diagnostics.AddError("Error Setting Permission Label Policies", err.Error())
	}

	// The backend registers this application's scan task service automatically at creation
	// time, but asynchronously - a lookup this soon after creation can transiently 404/error
	// (e.g. "E1004: Task service does not exist ...") before it exists yet. Retried with a
	// short, bounded backoff via applicationscan.GetTaskServiceWithRetry (shared with
	// ApplicationScanScheduleResource.Create, which hits the exact same race) rather than
	// deleting the application we just created (which risks racing a manual retry's
	// CreateApplication into a "duplicate object" conflict before the backend finishes tearing
	// the deleted one down). If every retry is exhausted, everything already known is still
	// written to state below with task_service_id/scan_enabled left unresolved (empty/false) -
	// Read's own task_service_id backfill (see its doc comment) picks both up on the routine
	// refresh of any later terraform apply, once the task service actually exists.
	taskService, err := applicationscan.GetTaskServiceWithRetry(r.client, appResponse.AppContainerId)
	if err != nil {
		resp.Diagnostics.AddError("Error Reading Application Scan Task Service", err.Error())
		plan.TaskServiceID = types.StringValue("")
		plan.ScanEnabled = types.BoolValue(false)
		if popErr := r.populateStateFromAPI(ctx, &plan); popErr != nil {
			resp.Diagnostics.AddError(
				"Error Reading Application",
				fmt.Sprintf("Could not read application after creation: %s", popErr.Error()),
			)
		}
		resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
		return
	}
	plan.TaskServiceID = types.StringValue(taskService.TaskServiceID)

	// scan_enabled has no schema Default, so plan.ScanEnabled is Unknown here precisely when
	// the user didn't set it in config. When it IS configured, apply it directly - the task
	// service was just resolved in this same Create call, so nothing else could have touched
	// its status yet. A failure setting it doesn't roll back the application itself, which was
	// already created successfully; state is still written below so the application stays
	// tracked. Only the "never configured" branch reflects the task service's real status.
	if !plan.ScanEnabled.IsUnknown() {
		enabled, err := r.setScanEnabled(taskService.TaskServiceID, plan.ScanEnabled.ValueBool())
		if err != nil {
			resp.Diagnostics.AddError("Error Setting Application Scan Status", err.Error())
			plan.ScanEnabled = types.BoolValue(false)
		} else {
			plan.ScanEnabled = types.BoolValue(enabled)
		}
	} else {
		plan.ScanEnabled = types.BoolValue(taskService.Enabled)
	}

	// Read back to populate all fields
	if err := r.populateStateFromAPI(ctx, &plan); err != nil {
		resp.Diagnostics.AddError(
			"Error Reading Application",
			fmt.Sprintf("Could not read application after creation: %s", err.Error()),
		)
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *ApplicationResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state ApplicationResourceModel

	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	applicationID := state.ID.ValueString()

	application, err := r.client.GetApplication(applicationID)
	if errors.Is(err, britive.ErrNotFound) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Reading Application",
			fmt.Sprintf("Could not read application: %s", err.Error()),
		)
		return
	}

	// Set basic fields
	if state.ApplicationType.IsNull() {
		state.ApplicationType = types.StringValue(application.CatalogAppName)
	}
	state.CatalogAppID = types.Int64Value(int64(application.CatalogAppId))
	state.Version = types.StringValue(application.Properties.Version)

	// Handle root environment group ID for certain app types
	allowedEnvGroupApps := map[int]string{
		2:  "AWS Standalone",
		8:  "Okta",
		9:  "Snowflake Standalone",
		12: "Britive",
		14: "Kubernetes",
	}
	if _, ok := allowedEnvGroupApps[application.CatalogAppId]; ok {
		rootGroupID := ""
		if application.RootEnvironmentGroup != nil && application.RootEnvironmentGroup.EnvironmentGroups != nil {
			for _, envGroup := range application.RootEnvironmentGroup.EnvironmentGroups {
				if envGroup.Name == "root" {
					rootGroupID = envGroup.ID
					break
				}
			}
		}
		if rootGroupID != "" {
			state.EntityRootEnvironmentGroupID = types.StringValue(rootGroupID)
		}
	}

	// Map properties and sensitive properties
	if err := r.mapPropertiesFromAPI(ctx, &state, application); err != nil {
		resp.Diagnostics.AddError(
			"Error Mapping Properties",
			fmt.Sprintf("Could not map properties: %s", err.Error()),
		)
		return
	}

	// Map user account mappings - handle interface{} type
	var mappings []UserAccountMappingModel
	for _, mapping := range application.UserAccountMappings {
		m, ok := mapping.(map[string]interface{})
		if !ok {
			continue
		}
		name, _ := m["name"].(string)
		description, _ := m["description"].(string)
		mappings = append(mappings, UserAccountMappingModel{
			Name:        types.StringValue(name),
			Description: types.StringValue(description),
		})
	}
	mappingsSet, diags := setFromUserMappings(ctx, mappings)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	state.UserAccountMappings = mappingsSet

	// The task service is registered automatically alongside the application and deleted along
	// with it, so this call is expected to always succeed here. It's still needed on every
	// refresh for scan_enabled's live status (which can change outside Terraform), but
	// taskServiceId itself never changes for the application's lifetime - it was already set
	// correctly at Create/Import, so it's only backfilled here for state that predates
	// task_service_id being tracked at all, not re-derived on every read.
	taskService, err := r.client.GetApplicationScanTaskService(applicationID)
	if err != nil {
		resp.Diagnostics.AddError("Error Reading Application Scan Task Service", err.Error())
		return
	}
	if state.TaskServiceID.IsNull() || state.TaskServiceID.ValueString() == "" {
		state.TaskServiceID = types.StringValue(taskService.TaskServiceID)
	}
	state.ScanEnabled = types.BoolValue(taskService.Enabled)

	state.PermissionLabelPoliciesEnabled = r.readPermissionLabelPolicies(applicationID, state.PermissionLabelPoliciesEnabled)

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *ApplicationResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan ApplicationResourceModel
	var state ApplicationResourceModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Read config to get plaintext sensitive values (plan has hashed values from SensitiveHash modifier)
	var config ApplicationResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	applicationID := plan.ID.ValueString()

	// Validate properties against system apps
	_, err := r.getAppCatalogDetails(ctx, &plan)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Validating Application Type",
			fmt.Sprintf("Could not validate application type: %s", err.Error()),
		)
		return
	}

	// Get current application
	application, err := r.client.GetApplication(applicationID)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Reading Application",
			fmt.Sprintf("Could not read application: %s", err.Error()),
		)
		return
	}

	// Compare plan vs state to see whether properties/mappings actually changed
	planProperties, diags := propertiesFromSet(ctx, plan.Properties)
	resp.Diagnostics.Append(diags...)
	planSensitiveProperties, diags := propertiesFromSet(ctx, plan.SensitiveProperties)
	resp.Diagnostics.Append(diags...)
	stateProperties, diags := propertiesFromSet(ctx, state.Properties)
	resp.Diagnostics.Append(diags...)
	stateSensitiveProperties, diags := propertiesFromSet(ctx, state.SensitiveProperties)
	resp.Diagnostics.Append(diags...)
	planMappings, diags := userMappingsFromSet(ctx, plan.UserAccountMappings)
	resp.Diagnostics.Append(diags...)
	stateMappings, diags := userMappingsFromSet(ctx, state.UserAccountMappings)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Update properties if changed
	if !propertySliceEqual(planProperties, stateProperties) || !propertySliceEqual(planSensitiveProperties, stateSensitiveProperties) {
		// Use plaintext sensitive values from config for the API call; plan retains hashes for state
		planForAPI := plan
		planForAPI.SensitiveProperties = config.SensitiveProperties

		// Build properties including removed ones
		properties, err := r.buildPropertiesForUpdate(ctx, &planForAPI, &state, application)
		if err != nil {
			resp.Diagnostics.AddError(
				"Error Building Properties",
				fmt.Sprintf("Could not build properties: %s", err.Error()),
			)
			return
		}

		_, err = r.client.PatchApplicationPropertyTypes(applicationID, *properties)
		if err != nil {
			resp.Diagnostics.AddError(
				"Error Patching Application Properties",
				fmt.Sprintf("Could not patch application properties: %s", err.Error()),
			)
			return
		}
	}

	// Update user account mappings if changed
	if !userMappingSliceEqual(planMappings, stateMappings) {
		userMappings, err := r.buildUserMappings(ctx, &plan)
		if err != nil {
			resp.Diagnostics.AddError(
				"Error Building User Mappings",
				fmt.Sprintf("Could not build user mappings: %s", err.Error()),
			)
			return
		}

		err = r.client.ConfigureUserMappings(applicationID, *userMappings)
		if err != nil {
			resp.Diagnostics.AddError(
				"Error Configuring User Mappings",
				fmt.Sprintf("Could not configure user mappings: %s", err.Error()),
			)
			return
		}
	}

	// Handle scan_enabled separately. plan.ScanEnabled only differs from state.ScanEnabled here
	// when config explicitly sets a value that doesn't match reality, or when ModifyPlan planned
	// an explicit false because a previously-managed scan_enabled was removed from config - in
	// the steady "never configured" (or "never managed") case UseStateForUnknown carries state
	// forward unchanged, so no API call happens. A failure here doesn't abort the update -
	// property/mapping changes above already succeeded, so surface the error but still read back
	// and persist accurate state below.
	if !plan.ScanEnabled.Equal(state.ScanEnabled) {
		taskServiceID := state.TaskServiceID.ValueString()
		if taskServiceID == "" {
			// Defensive: state predates task_service_id being tracked, or refresh was skipped -
			// resolve it now rather than failing outright.
			taskService, getErr := r.client.GetApplicationScanTaskService(applicationID)
			if getErr != nil {
				resp.Diagnostics.AddError("Error Reading Application Scan Task Service", getErr.Error())
			} else {
				taskServiceID = taskService.TaskServiceID
				plan.TaskServiceID = types.StringValue(taskServiceID)
			}
		}
		if taskServiceID != "" {
			enabled, err := r.setScanEnabled(taskServiceID, plan.ScanEnabled.ValueBool())
			if err != nil {
				resp.Diagnostics.AddError("Error Updating Application Scan Status", err.Error())
				plan.ScanEnabled = state.ScanEnabled
			} else {
				plan.ScanEnabled = types.BoolValue(enabled)
			}
		}
	}

	// Permission Label Policies: only calls the API when the planned value differs from state.
	if err := r.applyPermissionLabelPolicies(&plan, state.PermissionLabelPoliciesEnabled); err != nil {
		resp.Diagnostics.AddError("Error Updating Permission Label Policies", err.Error())
	}

	// Read back to populate all fields
	if err := r.populateStateFromAPI(ctx, &plan); err != nil {
		resp.Diagnostics.AddError(
			"Error Reading Application",
			fmt.Sprintf("Could not read application after update: %s", err.Error()),
		)
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *ApplicationResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state ApplicationResourceModel

	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	applicationID := state.ID.ValueString()

	err := r.client.DeleteApplication(applicationID)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Deleting Application",
			fmt.Sprintf("Could not delete application: %s", err.Error()),
		)
		return
	}
}

func (r *ApplicationResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	// Support two import formats:
	// 1. apps/{id}
	// 2. {id}
	idRegexes := []string{
		`^apps/(?P<id>[^/]+)$`,
		`^(?P<id>[^/]+)$`,
	}

	var applicationID string

	for _, pattern := range idRegexes {
		re := regexp.MustCompile(pattern)
		if matches := re.FindStringSubmatch(req.ID); matches != nil {
			for i, matchName := range re.SubexpNames() {
				if matchName == "id" && i < len(matches) {
					applicationID = matches[i]
					break
				}
			}
			if applicationID != "" {
				break
			}
		}
	}

	if applicationID == "" || strings.TrimSpace(applicationID) == "" {
		resp.Diagnostics.AddError(
			"Invalid Import ID",
			fmt.Sprintf("Import ID %q doesn't match expected formats: 'apps/{id}' or '{id}'", req.ID),
		)
		return
	}

	// Get application
	application, err := r.client.GetApplication(applicationID)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Importing Application",
			fmt.Sprintf("Could not import application: %s", err.Error()),
		)
		return
	}

	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), applicationID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("application_type"), application.CatalogAppName)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("version"), application.Properties.Version)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("catalog_app_id"), int64(application.CatalogAppId))...)

	// Handle root environment group ID
	allowedEnvGroupApps := map[int]string{
		2:  "AWS Standalone",
		8:  "Okta",
		9:  "Snowflake Standalone",
		12: "Britive",
		14: "Kubernetes",
	}
	if _, ok := allowedEnvGroupApps[application.CatalogAppId]; ok {
		rootGroupID := ""
		if application.RootEnvironmentGroup != nil && application.RootEnvironmentGroup.EnvironmentGroups != nil {
			for _, envGroup := range application.RootEnvironmentGroup.EnvironmentGroups {
				if envGroup.Name == "root" {
					rootGroupID = envGroup.ID
					break
				}
			}
		}
		if rootGroupID != "" {
			resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("entity_root_environment_group_id"), rootGroupID)...)
		}
	}

	// Create temporary state to map properties
	var state ApplicationResourceModel
	state.ID = types.StringValue(applicationID)
	state.ApplicationType = types.StringValue(application.CatalogAppName)

	// Map properties
	if err := r.mapPropertiesFromAPI(ctx, &state, application); err != nil {
		resp.Diagnostics.AddError(
			"Error Mapping Properties",
			fmt.Sprintf("Could not map properties during import: %s", err.Error()),
		)
		return
	}

	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("properties"), state.Properties)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("sensitive_properties"), state.SensitiveProperties)...)

	// Map user account mappings - handle interface{} type
	var mappings []UserAccountMappingModel
	for _, mapping := range application.UserAccountMappings {
		m, ok := mapping.(map[string]interface{})
		if !ok {
			continue
		}
		name, _ := m["name"].(string)
		description, _ := m["description"].(string)
		mappings = append(mappings, UserAccountMappingModel{
			Name:        types.StringValue(name),
			Description: types.StringValue(description),
		})
	}
	if len(mappings) > 0 {
		mappingsSet, diags := setFromUserMappings(ctx, mappings)
		resp.Diagnostics.Append(diags...)
		if resp.Diagnostics.HasError() {
			return
		}
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("user_account_mappings"), mappingsSet)...)
	}

	// Unlike Read (which already has taskServiceId from prior state and only refreshes
	// scan_enabled), import has no prior state at all, so taskServiceId must be derived fresh
	// here - this and Create are the only two places that do so.
	taskService, err := r.client.GetApplicationScanTaskService(applicationID)
	if err != nil {
		resp.Diagnostics.AddError("Error Reading Application Scan Task Service", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("task_service_id"), taskService.TaskServiceID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("scan_enabled"), taskService.Enabled)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("permission_label_policies_enabled"), r.readPermissionLabelPolicies(applicationID, types.BoolNull()))...)
}

// Helper functions

// applyPermissionLabelPolicies reconciles permission_label_policies_enabled after a create or
// update. The planned value (default false) is sent with PATCH .../settings {"enabled": v}
// when it differs from prior; only "enabled" is sent so the prioritization flag, owned by
// britive_application_security_policy_prioritization, is left alone. On create, prior is
// null and a new application starts with the feature off, so false needs no call.
func (r *ApplicationResource) applyPermissionLabelPolicies(plan *ApplicationResourceModel, prior types.Bool) error {
	applicationID := plan.ID.ValueString()
	desired := plan.PermissionLabelPoliciesEnabled

	if desired.IsUnknown() || desired.IsNull() {
		desired = types.BoolValue(false)
		plan.PermissionLabelPoliciesEnabled = desired
	}
	if prior.IsNull() || prior.IsUnknown() {
		prior = types.BoolValue(false)
	}
	if desired.Equal(prior) {
		return nil
	}

	enabled := desired.ValueBool()
	settings, err := r.client.PatchSecurityPolicySettings(applicationID, britive.SecurityPolicySettings{Enabled: &enabled})
	if err != nil {
		// Record what the backend actually has, not the value that failed to apply.
		plan.PermissionLabelPoliciesEnabled = r.readPermissionLabelPolicies(applicationID, prior)
		if !enabled {
			return fmt.Errorf("could not disable Permission Label Policies (delete every security policy of the application first): %w", err)
		}
		return fmt.Errorf("could not enable Permission Label Policies: %w", err)
	}
	if settings.Enabled != nil {
		plan.PermissionLabelPoliciesEnabled = types.BoolValue(*settings.Enabled)
	}
	return nil
}

// readPermissionLabelPolicies returns the application's current Permission Label Policies
// flag. The settings endpoint may not be available for every tenant or application type;
// a failed read must not break applications that never use this feature, so on error the
// fallback value is returned, or false (the attribute's default) when there is none.
func (r *ApplicationResource) readPermissionLabelPolicies(applicationID string, fallback types.Bool) types.Bool {
	settings, err := r.client.GetSecurityPolicySettings(applicationID)
	if err != nil || settings == nil || settings.Enabled == nil {
		if fallback.IsUnknown() || fallback.IsNull() {
			return types.BoolValue(false)
		}
		return fallback
	}
	return types.BoolValue(*settings.Enabled)
}

// setScanEnabled enables or disables scheduled scanning for an application's scan task
// service, given its already-resolved taskServiceID, and returns the resulting actual enabled
// state from the API's own response.
func (r *ApplicationResource) setScanEnabled(taskServiceID string, enabled bool) (bool, error) {
	var taskService *britive.ScheduleScanTaskService
	var err error
	if enabled {
		taskService, err = r.client.EnableApplicationScanTaskService(taskServiceID)
	} else {
		taskService, err = r.client.DisableApplicationScanTaskService(taskServiceID)
	}
	if err != nil {
		return false, err
	}
	return taskService.Enabled, nil
}

func (r *ApplicationResource) validatePropertiesAgainstSystemApps(ctx context.Context, data *ApplicationResourceModel) error {
	if data.ApplicationType.IsNull() {
		return fmt.Errorf("application_type is required")
	}

	_, err := r.getAppCatalogDetails(ctx, data)
	return err
}

func (r *ApplicationResource) getAppCatalogDetails(ctx context.Context, data *ApplicationResourceModel) (*britive.SystemApp, error) {
	if r.client == nil {
		// Provider not yet configured; skip validation
		return nil, nil
	}

	appType := strings.ToLower(data.ApplicationType.ValueString())

	systemApps, err := r.client.GetSystemApps()
	if err != nil {
		return nil, fmt.Errorf("failed to fetch system apps: %w", err)
	}

	// Get latest version or use specified version
	latestVersion, allVersions := getLatestAppVersion(systemApps, appType)
	var appVersion string
	if !data.Version.IsNull() && data.Version.ValueString() != "" {
		appVersion = data.Version.ValueString()
	} else {
		appVersion = latestVersion
	}

	// Find matching system app
	var foundApp *britive.SystemApp
	for _, app := range systemApps {
		if strings.ToLower(app.Name) == appType && app.Version == appVersion {
			foundApp = &app
			break
		}
	}

	if foundApp == nil {
		return nil, fmt.Errorf("application_type '%s' with version '%s' not supported by britive. Try versions: %v", appType, appVersion, allVersions)
	}

	// Validate properties. If not yet known, propertiesFromSet returns an empty slice and
	// validation is simply skipped until the value is known.
	properties, diags := propertiesFromSet(ctx, data.Properties)
	if diags.HasError() {
		return nil, fmt.Errorf("failed to read properties: %s", diags.Errors()[0].Summary())
	}
	if len(properties) > 0 {
		allowedProps := make(map[string]britive.SystemAppPropertyType)
		for _, pt := range foundApp.PropertyTypes {
			if pt.Type != "com.britive.pab.api.Secret" && pt.Type != "com.britive.pab.api.SecretFile" {
				allowedProps[pt.Name] = pt
			}
		}

		for _, prop := range properties {
			name := prop.Name.ValueString()
			value := prop.Value.ValueString()

			pt, ok := allowedProps[name]
			if !ok {
				return nil, fmt.Errorf("property '%s' is not supported for application type '%s'", name, foundApp.Name)
			}

			if err := validateAppPropertyValueType(value, pt.Type, name); err != nil {
				return nil, err
			}
		}
	}

	// Validate sensitive properties
	sensitiveProperties, diags := propertiesFromSet(ctx, data.SensitiveProperties)
	if diags.HasError() {
		return nil, fmt.Errorf("failed to read sensitive properties: %s", diags.Errors()[0].Summary())
	}
	if len(sensitiveProperties) > 0 {
		allowedSensitive := make(map[string]bool)
		for _, pt := range foundApp.PropertyTypes {
			if pt.Type == "com.britive.pab.api.Secret" || pt.Type == "com.britive.pab.api.SecretFile" {
				allowedSensitive[pt.Name] = true
			}
		}

		for _, prop := range sensitiveProperties {
			name := prop.Name.ValueString()
			if !allowedSensitive[name] {
				return nil, fmt.Errorf("sensitive property '%s' is not supported for application type '%s'", name, foundApp.Name)
			}
		}
	}

	return foundApp, nil
}

func (r *ApplicationResource) getApplicationName(ctx context.Context, data *ApplicationResourceModel) (string, error) {
	properties, diags := propertiesFromSet(ctx, data.Properties)
	if diags.HasError() {
		return "", fmt.Errorf("failed to read properties: %s", diags.Errors()[0].Summary())
	}
	if len(properties) == 0 {
		return "", fmt.Errorf("properties are required")
	}

	for _, prop := range properties {
		if prop.Name.ValueString() == "displayName" {
			return prop.Value.ValueString(), nil
		}
	}

	return "", fmt.Errorf("missing mandatory property displayName")
}

func (r *ApplicationResource) buildPropertiesForAPI(ctx context.Context, plan *ApplicationResourceModel, appResponse *britive.ApplicationResponse, isUpdate bool) (*britive.Properties, error) {
	properties := &britive.Properties{}

	// Build property type map for type conversion
	propertiesMap := make(map[string]string)
	for _, property := range appResponse.Properties.PropertyTypes {
		propertiesMap[property.Name] = fmt.Sprintf("%v", property.Type)
	}

	planProperties, diags := propertiesFromSet(ctx, plan.Properties)
	if diags.HasError() {
		return nil, fmt.Errorf("failed to read properties: %s", diags.Errors()[0].Summary())
	}

	// Add regular properties
	for _, prop := range planProperties {
		propertyName := prop.Name.ValueString()
		propertyValue := prop.Value.ValueString()

		// Skip iconUrl
		if propertyName == "iconUrl" {
			continue
		}

		propertyType := britive.PropertyTypes{
			Name: propertyName,
		}

		// Handle boolean conversion
		if propertiesMap[propertyName] == "java.lang.Boolean" {
			boolValue, err := strconv.ParseBool(propertyValue)
			if err != nil {
				return nil, err
			}
			propertyType.Value = boolValue
		} else {
			propertyType.Value = propertyValue
		}

		properties.PropertyTypes = append(properties.PropertyTypes, propertyType)
	}

	planSensitiveProperties, diags := propertiesFromSet(ctx, plan.SensitiveProperties)
	if diags.HasError() {
		return nil, fmt.Errorf("failed to read sensitive properties: %s", diags.Errors()[0].Summary())
	}

	// Add sensitive properties
	// Deduplicate sensitive properties by name
	sensitivePropertiesMap := make(map[string]string)
	for _, prop := range planSensitiveProperties {
		propertyName := prop.Name.ValueString()
		propertyValue := prop.Value.ValueString()

		if existingValue, ok := sensitivePropertiesMap[propertyName]; ok {
			// Check if one is hash of the other
			if isAppHashValue(existingValue, propertyValue) {
				continue
			} else if isAppHashValue(propertyValue, existingValue) {
				sensitivePropertiesMap[propertyName] = propertyValue
				continue
			} else {
				return nil, fmt.Errorf("duplicate sensitive property with different values: %s", propertyName)
			}
		} else {
			sensitivePropertiesMap[propertyName] = propertyValue
		}
	}

	for name, value := range sensitivePropertiesMap {
		properties.PropertyTypes = append(properties.PropertyTypes, britive.PropertyTypes{
			Name:  name,
			Value: value,
		})
	}

	return properties, nil
}

func (r *ApplicationResource) buildPropertiesForUpdate(ctx context.Context, plan *ApplicationResourceModel, state *ApplicationResourceModel, application *britive.ApplicationResponse) (*britive.Properties, error) {
	properties := &britive.Properties{}

	// Get system app details for defaults
	appCatalogDetails, err := r.getAppCatalogDetails(ctx, plan)
	if err != nil {
		return nil, err
	}

	planProperties, diags := propertiesFromSet(ctx, plan.Properties)
	if diags.HasError() {
		return nil, fmt.Errorf("failed to read properties: %s", diags.Errors()[0].Summary())
	}
	planSensitiveProperties, diags := propertiesFromSet(ctx, plan.SensitiveProperties)
	if diags.HasError() {
		return nil, fmt.Errorf("failed to read sensitive properties: %s", diags.Errors()[0].Summary())
	}

	// Build map of current plan properties
	newPropertyNames := make(map[string]bool)
	for _, prop := range planProperties {
		newPropertyNames[prop.Name.ValueString()] = true
	}
	for _, prop := range planSensitiveProperties {
		newPropertyNames[prop.Name.ValueString()] = true
	}

	// Build property type map from system catalog defaults (mirrors main branch getRemovedProperties).
	// Using catalog defaults instead of current application values ensures removed properties are
	// reset to their true defaults, so mapPropertiesFromAPI correctly excludes them from state.
	propertyTypeMap := make(map[string]interface{})
	if appCatalogDetails != nil {
		for _, foundProp := range appCatalogDetails.PropertyTypes {
			propertyTypeMap[foundProp.Name] = map[string]interface{}{
				"value": foundProp.Value,
				"type":  foundProp.Type,
			}
		}
	}

	stateProperties, diags := propertiesFromSet(ctx, state.Properties)
	if diags.HasError() {
		return nil, fmt.Errorf("failed to read state properties: %s", diags.Errors()[0].Summary())
	}
	stateSensitiveProperties, diags := propertiesFromSet(ctx, state.SensitiveProperties)
	if diags.HasError() {
		return nil, fmt.Errorf("failed to read state sensitive properties: %s", diags.Errors()[0].Summary())
	}

	// Add removed properties back to their catalog default values
	allOldProps := append(stateProperties, stateSensitiveProperties...)
	for _, prop := range allOldProps {
		propName := prop.Name.ValueString()
		if !newPropertyNames[propName] {
			// Property was removed; reset to catalog default so it is excluded from state on read-back
			if valueAndType, ok := propertyTypeMap[propName]; ok {
				propValue := valueAndType.(map[string]interface{})["value"]
				properties.PropertyTypes = append(properties.PropertyTypes, britive.PropertyTypes{
					Name:  propName,
					Value: propValue,
				})
			}
		}
	}

	// Add new/updated properties
	newProps, err := r.buildPropertiesForAPI(ctx, plan, application, true)
	if err != nil {
		return nil, err
	}
	properties.PropertyTypes = append(properties.PropertyTypes, newProps.PropertyTypes...)

	return properties, nil
}

func (r *ApplicationResource) buildUserMappings(ctx context.Context, plan *ApplicationResourceModel) (*britive.UserMappings, error) {
	userMappings := &britive.UserMappings{}

	mappings, diags := userMappingsFromSet(ctx, plan.UserAccountMappings)
	if diags.HasError() {
		return nil, fmt.Errorf("failed to read user account mappings: %s", diags.Errors()[0].Summary())
	}

	for _, mapping := range mappings {
		userMappings.UserAccountMappings = append(userMappings.UserAccountMappings, britive.UserMapping{
			Name:        mapping.Name.ValueString(),
			Description: mapping.Description.ValueString(),
		})
	}

	return userMappings, nil
}

func (r *ApplicationResource) mapPropertiesFromAPI(ctx context.Context, state *ApplicationResourceModel, application *britive.ApplicationResponse) error {
	// Get system app details
	systemApps, err := r.client.GetSystemApps()
	if err != nil {
		return fmt.Errorf("failed to fetch system apps: %w", err)
	}

	var foundApp *britive.SystemApp
	for _, app := range systemApps {
		if app.CatalogAppId == application.CatalogAppId {
			foundApp = &app
			break
		}
	}
	if foundApp == nil {
		return fmt.Errorf("system app not found for catalog ID: %d", application.CatalogAppId)
	}

	// Build system property map
	systemPropertyTypeMap := make(map[string]map[string]interface{})
	for _, foundProp := range foundApp.PropertyTypes {
		systemPropertyTypeMap[foundProp.Name] = map[string]interface{}{
			"value": foundProp.Value,
			"type":  foundProp.Type,
		}
	}

	// Build user property map from state
	existingProperties, diags := propertiesFromSet(ctx, state.Properties)
	if diags.HasError() {
		return fmt.Errorf("failed to read properties: %s", diags.Errors()[0].Summary())
	}
	userProperties := make(map[string]interface{})
	for _, prop := range existingProperties {
		userProperties[prop.Name.ValueString()] = prop.Value.ValueString()
	}

	// Get existing sensitive properties from state
	existingSensitivePropertiesList, diags := propertiesFromSet(ctx, state.SensitiveProperties)
	if diags.HasError() {
		return fmt.Errorf("failed to read sensitive properties: %s", diags.Errors()[0].Summary())
	}
	existingSensitiveProps := make(map[string]string)
	for _, prop := range existingSensitivePropertiesList {
		existingSensitiveProps[prop.Name.ValueString()] = prop.Value.ValueString()
	}

	var stateProperties []PropertyModel
	var stateSensitiveProperties []PropertyModel

	for _, property := range application.Properties.PropertyTypes {
		propertyName := property.Name
		propertyValType := property.Type
		propertyValue := property.Value

		// Skip if not in user properties or is iconUrl
		if _, ok := userProperties[propertyName]; !ok || propertyName == "iconUrl" {
			if propertyValue == nil || propertyValue == "" || propertyName == "iconUrl" {
				continue
			}
		}

		// Convert value to string
		if propertyValue == nil {
			propertyValue = ""
		} else {
			propertyValue = fmt.Sprintf("%v", propertyValue)
		}

		// Handle sensitive properties
		if propertyValType == "com.britive.pab.api.Secret" || propertyValType == "com.britive.pab.api.SecretFile" {
			// If API returns "*", preserve user's hash from state
			if propertyValue == "*" {
				if existingValue, ok := existingSensitiveProps[propertyName]; ok {
					propertyValue = existingValue
				}
			}
			stateSensitiveProperties = append(stateSensitiveProperties, PropertyModel{
				Name:  types.StringValue(propertyName),
				Value: types.StringValue(propertyValue.(string)),
			})
		} else {
			// Regular property - only include if different from system default or was specified by user
			if systemPropertyTypeMap[propertyName]["value"] != property.Value {
				stateProperties = append(stateProperties, PropertyModel{
					Name:  types.StringValue(propertyName),
					Value: types.StringValue(propertyValue.(string)),
				})
			} else {
				if _, ok := userProperties[propertyName]; ok {
					stateProperties = append(stateProperties, PropertyModel{
						Name:  types.StringValue(propertyName),
						Value: types.StringValue(propertyValue.(string)),
					})
				}
			}
		}
	}

	propertiesSet, diags := setFromProperties(ctx, stateProperties)
	if diags.HasError() {
		return fmt.Errorf("failed to build properties set: %s", diags.Errors()[0].Summary())
	}
	sensitivePropertiesSet, diags := setFromProperties(ctx, stateSensitiveProperties)
	if diags.HasError() {
		return fmt.Errorf("failed to build sensitive properties set: %s", diags.Errors()[0].Summary())
	}

	state.Properties = propertiesSet
	state.SensitiveProperties = sensitivePropertiesSet

	return nil
}

func (r *ApplicationResource) populateStateFromAPI(ctx context.Context, state *ApplicationResourceModel) error {
	applicationID := state.ID.ValueString()

	application, err := r.client.GetApplication(applicationID)
	if err != nil {
		return err
	}

	if state.ApplicationType.IsNull() {
		state.ApplicationType = types.StringValue(application.CatalogAppName)
	}
	state.CatalogAppID = types.Int64Value(int64(application.CatalogAppId))
	state.Version = types.StringValue(application.Properties.Version)

	// Handle root environment group ID
	allowedEnvGroupApps := map[int]string{
		2:  "AWS Standalone",
		8:  "Okta",
		9:  "Snowflake Standalone",
		12: "Britive",
		14: "Kubernetes",
	}
	if _, ok := allowedEnvGroupApps[application.CatalogAppId]; ok {
		rootGroupID := ""
		if application.RootEnvironmentGroup != nil && application.RootEnvironmentGroup.EnvironmentGroups != nil {
			for _, envGroup := range application.RootEnvironmentGroup.EnvironmentGroups {
				if envGroup.Name == "root" {
					rootGroupID = envGroup.ID
					break
				}
			}
		}
		if rootGroupID != "" {
			state.EntityRootEnvironmentGroupID = types.StringValue(rootGroupID)
		}
	}

	// For non-eligible apps, entity_root_environment_group_id is not applicable; set to empty string.
	// Empty string (not null) is used so UseStateForUnknown plan modifier can preserve the value on subsequent plans.
	if state.EntityRootEnvironmentGroupID.IsUnknown() {
		state.EntityRootEnvironmentGroupID = types.StringValue("")
	}

	return r.mapPropertiesFromAPI(ctx, state, application)
}

// Utility functions

func getLatestAppVersion(systemApps []britive.SystemApp, appType string) (string, []string) {
	latestVersionParts := []string{"0", "0", "0", "0", "0"}
	var latestVersion string
	var allAppVersions []string

	for _, app := range systemApps {
		if strings.ToLower(app.Name) == appType {
			appVersionStr := strings.TrimPrefix(app.Version, "Custom-")
			appVersionParts := strings.Split(appVersionStr, ".")

			size := len(appVersionParts)
			if len(latestVersionParts) < size {
				size = len(latestVersionParts)
			}

			for i := 0; i < size; i++ {
				if appVersionParts[i] > latestVersionParts[i] {
					latestVersionParts = appVersionParts
					latestVersion = app.Version
					break
				}
			}
			allAppVersions = append(allAppVersions, app.Version)
		}
	}

	return latestVersion, allAppVersions
}

func validateAppPropertyValueType(val string, typ string, name string) error {
	switch typ {
	case "java.lang.Boolean":
		if _, err := strconv.ParseBool(val); err != nil {
			return fmt.Errorf("property '%s' value '%s' is not a valid boolean", name, val)
		}
	case "java.lang.Integer", "java.lang.Long", "java.time.Duration":
		if _, err := strconv.ParseInt(val, 10, 64); err != nil {
			return fmt.Errorf("property '%s' value '%s' is not a valid integer", name, val)
		}
	case "java.lang.Float", "java.lang.Double":
		if _, err := strconv.ParseFloat(val, 64); err != nil {
			return fmt.Errorf("property '%s' value '%s' is not a valid float", name, val)
		}
	}
	return nil
}

func getAppHash(val string) string {
	hash := argon2.IDKey([]byte(val), []byte{}, 1, 64*1024, 4, 32)
	return base64.RawStdEncoding.EncodeToString(hash)
}

func isAppHashValue(val string, hash string) bool {
	return hash == getAppHash(val)
}

// propertySliceEqual compares two PropertyModel slices for equality
func propertySliceEqual(a, b []PropertyModel) bool {
	if len(a) != len(b) {
		return false
	}
	aMap := make(map[string]string, len(a))
	for _, p := range a {
		aMap[p.Name.ValueString()] = p.Value.ValueString()
	}
	for _, p := range b {
		if aMap[p.Name.ValueString()] != p.Value.ValueString() {
			return false
		}
	}
	return true
}

// userMappingSliceEqual compares two UserAccountMappingModel slices for equality
func userMappingSliceEqual(a, b []UserAccountMappingModel) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Name.ValueString() != b[i].Name.ValueString() ||
			a[i].Description.ValueString() != b[i].Description.ValueString() {
			return false
		}
	}
	return true
}
