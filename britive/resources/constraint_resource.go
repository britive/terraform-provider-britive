package resources

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/britive/terraform-provider-britive/britive-client-go"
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
	_ resource.Resource                   = &ConstraintResource{}
	_ resource.ResourceWithConfigure      = &ConstraintResource{}
	_ resource.ResourceWithImportState    = &ConstraintResource{}
	_ resource.ResourceWithValidateConfig = &ConstraintResource{}
	_ resource.ResourceWithUpgradeState   = &ConstraintResource{}
	_ resource.ResourceWithModifyPlan     = &ConstraintResource{}
)

const (
	conditionConstraintType   = "condition"
	conditionInvalidErrHeader = "Invalid Condition"
	// conditionExpressionInvalidErrHeader is the error for a title/expression
	// condition that Britive rejects during plan.
	conditionExpressionInvalidErrHeader = "Invalid Condition Expression"
)

func NewConstraintResource() resource.Resource {
	return &ConstraintResource{}
}

type ConstraintResource struct {
	client *britive.Client
}

type ConstraintResourceModel struct {
	ID             types.String `tfsdk:"id"`
	ProfileID      types.String `tfsdk:"profile_id"`
	PermissionName types.String `tfsdk:"permission_name"`
	PermissionType types.String `tfsdk:"permission_type"`
	ConstraintType types.String `tfsdk:"constraint_type"`
	Name           types.String `tfsdk:"name"`
	Title          types.String `tfsdk:"title"`
	Expression     types.String `tfsdk:"expression"`
	Description    types.String `tfsdk:"description"`
	// Condition and ConditionVersion hold the permission's single condition.
	// When Condition is set the resource manages that condition instead of a
	// named constraint or a title/expression condition.
	Condition        types.String `tfsdk:"condition"`
	ConditionVersion types.String `tfsdk:"condition_version"`
}

// constraintResourceModelV0 is the state model of schema version 0, which had
// no condition or condition_version attributes.
type constraintResourceModelV0 struct {
	ID             types.String `tfsdk:"id"`
	ProfileID      types.String `tfsdk:"profile_id"`
	PermissionName types.String `tfsdk:"permission_name"`
	PermissionType types.String `tfsdk:"permission_type"`
	ConstraintType types.String `tfsdk:"constraint_type"`
	Name           types.String `tfsdk:"name"`
	Title          types.String `tfsdk:"title"`
	Expression     types.String `tfsdk:"expression"`
	Description    types.String `tfsdk:"description"`
}

func (r *ConstraintResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_constraint"
}

func (r *ConstraintResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Version:     1,
		Description: "Manages a Britive profile permission constraint.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:    true,
				Description: "The unique identifier of the constraint.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"profile_id": schema.StringAttribute{
				Required:    true,
				Description: "The identifier of the profile.",
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"permission_name": schema.StringAttribute{
				Required:    true,
				Description: "Name of the permission associated with the profile.",
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"permission_type": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString("role"),
				Description: "The type of permission.",
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"constraint_type": schema.StringAttribute{
				Required:    true,
				Description: "The constraint type for a given profile permission.",
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"name": schema.StringAttribute{
				Optional:    true,
				Description: "Name of the constraint. Cannot be set if title, expression, or description are set.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"title": schema.StringAttribute{
				Optional:    true,
				Description: "Title of the condition constraint. Cannot be set if name is set.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"expression": schema.StringAttribute{
				Optional:    true,
				Description: "Expression of the condition constraint. Cannot be set if name is set.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"description": schema.StringAttribute{
				Optional:    true,
				Description: "Description of the condition constraint. Cannot be set if name is set.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"condition": schema.StringAttribute{
				Optional: true,
				Description: "Condition for the permission. Requires `constraint_type = \"condition\"`. " +
					"Cannot be set with name, title, expression, or description. Changes are applied in place.",
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
					stringvalidator.ConflictsWith(
						path.MatchRoot("name"),
						path.MatchRoot("title"),
						path.MatchRoot("expression"),
						path.MatchRoot("description"),
					),
				},
				PlanModifiers: []planmodifier.String{
					// Editing the text is in place, but adding or removing the
					// attribute switches to another constraint kind, which is a
					// different API object.
					stringplanmodifier.RequiresReplaceIf(
						func(_ context.Context, req planmodifier.StringRequest, resp *stringplanmodifier.RequiresReplaceIfFuncResponse) {
							resp.RequiresReplace = req.StateValue.IsNull() != req.PlanValue.IsNull()
						},
						"Adding or removing condition replaces the constraint.",
						"Adding or removing `condition` replaces the constraint.",
					),
				},
			},
			"condition_version": schema.StringAttribute{
				Optional: true,
				Computed: true,
				Description: "Version of the condition syntax. Only used with condition. " +
					"When not set, Britive uses its default and the stored value is shown here. Britive checks the value.",
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
		},
	}
}

func (r *ConstraintResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

// ValidateConfig implements custom validation logic
func (r *ConstraintResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var data ConstraintResourceModel

	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// condition rules. Conflicts with name/title/expression/description
	// are enforced by the condition attribute's ConflictsWith validator.
	if !data.Condition.IsNull() && !data.ConstraintType.IsUnknown() &&
		!strings.EqualFold(data.ConstraintType.ValueString(), conditionConstraintType) {
		resp.Diagnostics.AddAttributeError(
			path.Root("constraint_type"),
			"Invalid Constraint Configuration",
			fmt.Sprintf("'condition' requires constraint_type = %q, got %q.", conditionConstraintType, data.ConstraintType.ValueString()),
		)
	}
	if !data.ConditionVersion.IsNull() && data.Condition.IsNull() {
		resp.Diagnostics.AddAttributeError(
			path.Root("condition_version"),
			"Invalid Constraint Configuration",
			"'condition_version' can only be set together with 'condition'.",
		)
	}

	// Unknown values cannot be validated at this stage; defer to apply time.
	if data.Name.IsUnknown() || data.Title.IsUnknown() ||
		data.Expression.IsUnknown() || data.Description.IsUnknown() {
		return
	}

	// Check mutual exclusivity: name vs condition fields (title, expression, description)
	nameSet := !data.Name.IsNull() && data.Name.ValueString() != ""
	titleSet := !data.Title.IsNull() && data.Title.ValueString() != ""
	expressionSet := !data.Expression.IsNull() && data.Expression.ValueString() != ""
	descriptionSet := !data.Description.IsNull() && data.Description.ValueString() != ""

	if nameSet && (titleSet || expressionSet || descriptionSet) {
		resp.Diagnostics.AddError(
			"Invalid Constraint Configuration",
			"If 'name' is set, then 'title', 'expression', and 'description' cannot be set, and vice versa.",
		)
	}

	// A "condition" constraint has either condition (with optional
	// condition_version) or title and expression (with optional description).
	// The title is also the identifier in the resource ID and on delete.
	if data.ConstraintType.IsUnknown() || data.Condition.IsUnknown() ||
		!strings.EqualFold(data.ConstraintType.ValueString(), conditionConstraintType) || !data.Condition.IsNull() {
		return
	}
	if !titleSet || !expressionSet {
		resp.Diagnostics.AddAttributeError(
			path.Root("constraint_type"),
			"Invalid Constraint Configuration",
			"constraint_type \"condition\" needs either 'condition' (with optional 'condition_version') "+
				"or both 'title' and 'expression' (with optional 'description').",
		)
	}
}

// UpgradeState normalizes states from prior schema versions.
// Version 0 (v2.x SDKv2): unset Optional-only string fields (name, title,
// expression, description) were stored as "" in the flatmap; normalize to null.
func (r *ConstraintResource) UpgradeState(_ context.Context) map[int64]resource.StateUpgrader {
	priorSchema := schema.Schema{
		Attributes: map[string]schema.Attribute{
			"id":              schema.StringAttribute{Computed: true},
			"profile_id":      schema.StringAttribute{Required: true},
			"permission_name": schema.StringAttribute{Required: true},
			"permission_type": schema.StringAttribute{Optional: true, Computed: true},
			"constraint_type": schema.StringAttribute{Required: true},
			"name":            schema.StringAttribute{Optional: true},
			"title":           schema.StringAttribute{Optional: true},
			"expression":      schema.StringAttribute{Optional: true},
			"description":     schema.StringAttribute{Optional: true},
		},
	}
	return map[int64]resource.StateUpgrader{
		0: {
			PriorSchema: &priorSchema,
			StateUpgrader: func(ctx context.Context, req resource.UpgradeStateRequest, resp *resource.UpgradeStateResponse) {
				var priorState constraintResourceModelV0
				resp.Diagnostics.Append(req.State.Get(ctx, &priorState)...)
				if resp.Diagnostics.HasError() {
					return
				}
				nullIfEmpty := func(s types.String) types.String {
					if !s.IsNull() && s.ValueString() == "" {
						return types.StringNull()
					}
					return s
				}
				upgraded := ConstraintResourceModel{
					ID:               priorState.ID,
					ProfileID:        priorState.ProfileID,
					PermissionName:   priorState.PermissionName,
					PermissionType:   priorState.PermissionType,
					ConstraintType:   priorState.ConstraintType,
					Name:             nullIfEmpty(priorState.Name),
					Title:            nullIfEmpty(priorState.Title),
					Expression:       nullIfEmpty(priorState.Expression),
					Description:      nullIfEmpty(priorState.Description),
					Condition:        types.StringNull(),
					ConditionVersion: types.StringNull(),
				}
				resp.Diagnostics.Append(resp.State.Set(ctx, &upgraded)...)
			},
		},
	}
}

// ModifyPlan clears condition_version when condition is not set, and validates
// condition with the Britive API, so an invalid condition fails at plan
// instead of at apply.
func (r *ConstraintResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	// Destroy plan: nothing to do.
	if req.Plan.Raw.IsNull() {
		return
	}

	var config, plan ConstraintResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// condition_version is Computed so it can show the version Britive stores
	// when it is not configured. Without condition it has no value; otherwise
	// name and title/expression constraints would plan it as unknown.
	if plan.Condition.IsNull() {
		if !plan.ConditionVersion.IsNull() {
			resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("condition_version"), types.StringNull())...)
		}
		r.validateConditionConstraintPlan(ctx, req, resp, &plan)
		return
	}

	// Plan-time validation needs every value of the call to be known.
	if r.client == nil || plan.Condition.IsUnknown() || plan.ProfileID.IsUnknown() ||
		plan.PermissionName.IsUnknown() || plan.PermissionType.IsUnknown() {
		return
	}

	// Skip an unchanged condition, so plans of untouched resources make no call.
	if !req.State.Raw.IsNull() {
		var state ConstraintResourceModel
		resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
		if resp.Diagnostics.HasError() {
			return
		}
		if state.Condition.Equal(plan.Condition) && state.ProfileID.Equal(plan.ProfileID) &&
			state.PermissionName.Equal(plan.PermissionName) && state.PermissionType.Equal(plan.PermissionType) {
			return
		}
	}

	validation, err := r.client.ValidatePermissionCondition(
		plan.ProfileID.ValueString(), plan.PermissionName.ValueString(), plan.PermissionType.ValueString(), plan.Condition.ValueString())
	if err != nil {
		// The call can fail when the permission is added to the profile in the
		// same apply. Create and Update validate again, so do not fail the plan.
		return
	}
	if !validation.Success {
		resp.Diagnostics.AddAttributeError(path.Root("condition"), conditionInvalidErrHeader, conditionInvalidMessage(validation))
	}
}

// validateConditionConstraintPlan checks a title/expression condition with
// Britive during plan. Every change to it replaces the resource, which
// removes the old condition before the new one is added; without this
// check, an invalid expression would leave the permission with no condition.
func (r *ConstraintResource) validateConditionConstraintPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse, plan *ConstraintResourceModel) {
	if r.client == nil || plan.ConstraintType.IsUnknown() ||
		!strings.EqualFold(plan.ConstraintType.ValueString(), conditionConstraintType) ||
		plan.Title.IsUnknown() || plan.Expression.IsUnknown() || plan.Description.IsUnknown() ||
		plan.ProfileID.IsUnknown() || plan.PermissionName.IsUnknown() || plan.PermissionType.IsUnknown() ||
		plan.Title.IsNull() || plan.Expression.IsNull() {
		return
	}

	// Skip an unchanged condition, so plans of untouched resources make no call.
	if !req.State.Raw.IsNull() {
		var state ConstraintResourceModel
		resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
		if resp.Diagnostics.HasError() {
			return
		}
		if state.Title.Equal(plan.Title) && state.Expression.Equal(plan.Expression) &&
			state.Description.Equal(plan.Description) && state.ProfileID.Equal(plan.ProfileID) &&
			state.PermissionName.Equal(plan.PermissionName) && state.PermissionType.Equal(plan.PermissionType) {
			return
		}
	}

	validation, err := r.client.ValidateConditionConstraint(
		plan.ProfileID.ValueString(), plan.PermissionName.ValueString(), plan.PermissionType.ValueString(),
		britive.ConditionConstraint{
			Title:       plan.Title.ValueString(),
			Expression:  plan.Expression.ValueString(),
			Description: plan.Description.ValueString(),
		})
	if err != nil {
		// The call can fail when the permission is added to the profile in the
		// same apply. Create checks again, so do not fail the plan.
		return
	}
	if !validation.Success {
		resp.Diagnostics.AddAttributeError(path.Root("expression"), conditionExpressionInvalidErrHeader, conditionLintMessage(validation.Message))
	}
}

// conditionLintMessage turns the lint results Britive returns for an
// invalid title/expression condition into readable text: the debug message
// of each ERROR result. Other messages are returned as they are.
func conditionLintMessage(message string) string {
	var lint struct {
		LintResults []struct {
			DebugMessage string `json:"debugMessage"`
			Severity     string `json:"severity"`
		} `json:"lintResults"`
	}
	if err := json.Unmarshal([]byte(message), &lint); err != nil || len(lint.LintResults) == 0 {
		if message == "" {
			return "Britive rejected the condition."
		}
		return message
	}
	var lintErrors []string
	for _, l := range lint.LintResults {
		if strings.EqualFold(l.Severity, "ERROR") && l.DebugMessage != "" {
			lintErrors = append(lintErrors, l.DebugMessage)
		}
	}
	if len(lintErrors) == 0 {
		return message
	}
	return strings.Join(lintErrors, "\n\n")
}

// conditionErrorText shortens an error that carries lint results, such as
// "E1001: {"lintResults":[...]}", to the lint errors.
func conditionErrorText(err error) string {
	msg := err.Error()
	i := strings.Index(msg, "{")
	if i < 0 || !strings.Contains(msg[i:], "lintResults") {
		return msg
	}
	return strings.TrimSpace(msg[:i]) + " " + conditionLintMessage(msg[i:])
}

func (r *ConstraintResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan ConstraintResourceModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	profileID := plan.ProfileID.ValueString()
	permissionName := plan.PermissionName.ValueString()
	permissionType := plan.PermissionType.ValueString()
	constraintType := plan.ConstraintType.ValueString()

	// Check if this is a condition constraint or regular constraint
	if strings.EqualFold(constraintType, "condition") {
		// A condition constraint uses either condition and condition_version,
		// or title, expression and description. ValidateConfig makes sure
		// only one of them is set.
		if !plan.Condition.IsNull() {
			// Create condition
			r.setPermissionCondition(&plan, &resp.Diagnostics, "Error Creating Condition")
			if resp.Diagnostics.HasError() {
				return
			}
			resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
			return
		}

		// Create title/expression condition constraint
		constraint := britive.ConditionConstraint{
			Title:       plan.Title.ValueString(),
			Expression:  plan.Expression.ValueString(),
			Description: plan.Description.ValueString(),
		}

		created, err := r.client.CreateConditionConstraint(profileID, permissionName, permissionType, constraintType, constraint)
		if err != nil {
			resp.Diagnostics.AddError(
				"Error Creating Condition Constraint",
				fmt.Sprintf("Could not create condition constraint: %s", conditionErrorText(err)),
			)
			return
		}

		plan.ID = types.StringValue(generateConstraintID(profileID, permissionName, permissionType, constraintType, created.Title))
	} else {
		// Create regular constraint
		constraint := britive.Constraint{
			Name: plan.Name.ValueString(),
		}

		created, err := r.client.CreateConstraint(profileID, permissionName, permissionType, constraintType, constraint)
		if err != nil {
			resp.Diagnostics.AddError(
				"Error Creating Constraint",
				fmt.Sprintf("Could not create constraint: %s", err.Error()),
			)
			return
		}

		plan.ID = types.StringValue(generateConstraintID(profileID, permissionName, permissionType, constraintType, created.Name))
	}

	// Read back to populate any computed fields
	if err := r.populateStateFromAPI(ctx, &plan); err != nil {
		resp.Diagnostics.AddError(
			"Error Reading Constraint",
			fmt.Sprintf("Could not read constraint after creation: %s", err.Error()),
		)
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *ConstraintResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state ConstraintResourceModel

	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	profileID, permissionName, permissionType, constraintType, constraintName, err := parseConstraintID(state.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Parsing Constraint ID",
			fmt.Sprintf("Could not parse constraint ID: %s", err.Error()),
		)
		return
	}

	if isPermissionConditionID(constraintType, constraintName) {
		permissionCondition, err := r.client.GetPermissionCondition(profileID, permissionName, permissionType)
		if errors.Is(err, britive.ErrNotFound) {
			resp.State.RemoveResource(ctx)
			return
		}
		if err != nil {
			resp.Diagnostics.AddError(
				"Error Reading Condition",
				fmt.Sprintf("Could not read condition: %s", err.Error()),
			)
			return
		}
		applyPermissionConditionToState(&state, permissionCondition)
		resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
		return
	}

	// Look the constraint up by the name or title in its ID. When it is not
	// there any more (removed outside Terraform, or its permission or
	// profile is gone), drop it from state so the next apply creates it.
	found, err := r.readConstraintIntoState(&state, profileID, permissionName, permissionType, constraintType, constraintName)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Reading Constraint",
			fmt.Sprintf("Could not read constraint %s: %s", constraintName, err.Error()),
		)
		return
	}
	if !found {
		resp.State.RemoveResource(ctx)
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *ConstraintResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan ConstraintResourceModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Only condition and condition_version are updated in
	// place. Every other field requires replacement.
	if plan.Condition.IsNull() {
		resp.Diagnostics.AddError(
			"Update Not Supported",
			"Only condition and condition_version can be updated in place. Other constraint fields require replacement. This should not happen.",
		)
		return
	}

	r.setPermissionCondition(&plan, &resp.Diagnostics, "Error Updating Condition")
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

// setPermissionCondition validates the planned condition, adds it (which
// replaces any existing one), confirms it was saved and sets the plan's ID.
func (r *ConstraintResource) setPermissionCondition(plan *ConstraintResourceModel, diags *diag.Diagnostics, errSummary string) {
	profileID := plan.ProfileID.ValueString()
	permissionName := plan.PermissionName.ValueString()
	permissionType := plan.PermissionType.ValueString()
	condition := plan.Condition.ValueString()

	// Send a version only when one is known; otherwise Britive uses its default.
	conditionVersion := ""
	if !plan.ConditionVersion.IsNull() && !plan.ConditionVersion.IsUnknown() {
		conditionVersion = plan.ConditionVersion.ValueString()
	}

	validation, err := r.client.ValidatePermissionCondition(profileID, permissionName, permissionType, condition)
	if err != nil {
		diags.AddError(errSummary, fmt.Sprintf("Could not validate condition: %s", err.Error()))
		return
	}
	if !validation.Success {
		diags.AddAttributeError(path.Root("condition"), conditionInvalidErrHeader, conditionInvalidMessage(validation))
		return
	}

	err = r.client.AddPermissionCondition(profileID, permissionName, permissionType, britive.PermissionCondition{
		Condition:        condition,
		ConditionVersion: conditionVersion,
	})
	if err != nil {
		diags.AddError(errSummary, fmt.Sprintf("Could not save condition: %s", err.Error()))
		return
	}

	plan.ID = types.StringValue(generatePermissionConditionID(profileID, permissionName, permissionType))

	// Keep the planned condition text in state: Britive stores it exactly as
	// sent, and Read reports any later drift. Take the version from Britive
	// when none was planned.
	saved, err := r.client.GetPermissionCondition(profileID, permissionName, permissionType)
	if err != nil {
		diags.AddError(errSummary, fmt.Sprintf("Could not read condition after saving it: %s", err.Error()))
		return
	}
	if conditionVersion == "" {
		plan.ConditionVersion = stringOrNull(saved.ConditionVersion)
	}
}

func (r *ConstraintResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state ConstraintResourceModel

	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	profileID, permissionName, permissionType, constraintType, constraintName, err := parseConstraintID(state.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Parsing Constraint ID",
			fmt.Sprintf("Could not parse constraint ID: %s", err.Error()),
		)
		return
	}

	if isPermissionConditionID(constraintType, constraintName) {
		err = r.client.DeletePermissionCondition(profileID, permissionName, permissionType)
		// Removing the permission from the profile, or deleting the profile,
		// also removes its condition.
		if err != nil && !errors.Is(err, britive.ErrNotFound) {
			resp.Diagnostics.AddError(
				"Error Deleting Condition",
				fmt.Sprintf("Could not delete condition: %s", err.Error()),
			)
		}
		return
	}

	err = r.client.DeleteConstraint(profileID, permissionName, permissionType, constraintType, constraintName)
	// Already gone, or its permission or profile is gone: nothing to delete.
	if err != nil && !errors.Is(err, britive.ErrNotFound) {
		resp.Diagnostics.AddError(
			"Error Deleting Constraint",
			fmt.Sprintf("Could not delete constraint %s: %s", constraintName, err.Error()),
		)
		return
	}
}

func (r *ConstraintResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	// A condition set with `condition` has no name or title, so its IDs end at the
	// constraint type:
	// 1. paps/{profile_id}/permissions/{permission_name}/{permission_type}/constraints/condition
	// 2. {profile_id}/{permission_name}/{permission_type}/condition
	if profileID, permissionName, permissionType, ok := parsePermissionConditionImportID(req.ID); ok {
		r.importPermissionCondition(ctx, profileID, permissionName, permissionType, resp)
		return
	}

	// Support two import formats:
	// 1. paps/{profile_id}/permissions/{permission_name}/{permission_type}/constraints/{constraint_type}/{name_or_title}
	// 2. {profile_id}/{permission_name}/{permission_type}/{constraint_type}/{name_or_title}
	idRegexes := []string{
		`^paps/(?P<profile_id>[^/]+)/permissions/(?P<permission_name>[^/]+)/(?P<permission_type>[^/]+)/constraints/(?P<constraint_type>[^/]+)/(?P<name>[^/]+)$`,
		`^(?P<profile_id>[^/]+)/(?P<permission_name>[^/]+)/(?P<permission_type>[^/]+)/(?P<constraint_type>[^/]+)/(?P<name>[^/]+)$`,
	}

	var profileID, permissionName, permissionType, constraintType, nameOrTitle string

	for _, pattern := range idRegexes {
		re := regexp.MustCompile(pattern)
		if matches := re.FindStringSubmatch(req.ID); matches != nil {
			for i, matchName := range re.SubexpNames() {
				if i == 0 {
					continue
				}
				switch matchName {
				case "profile_id":
					profileID = matches[i]
				case "permission_name":
					permissionName = matches[i]
				case "permission_type":
					permissionType = matches[i]
				case "constraint_type":
					constraintType = matches[i]
				case "name":
					nameOrTitle = matches[i]
				}
			}
			break
		}
	}

	if profileID == "" || permissionName == "" || permissionType == "" || constraintType == "" || nameOrTitle == "" {
		resp.Diagnostics.AddError(
			"Invalid Import ID",
			fmt.Sprintf("Import ID %q doesn't match expected formats", req.ID),
		)
		return
	}

	// Validate fields
	if strings.TrimSpace(profileID) == "" {
		resp.Diagnostics.AddError("Invalid Import ID", "profile_id cannot be empty or whitespace")
		return
	}
	if strings.TrimSpace(permissionName) == "" {
		resp.Diagnostics.AddError("Invalid Import ID", "permission_name cannot be empty or whitespace")
		return
	}
	if strings.TrimSpace(permissionType) == "" {
		resp.Diagnostics.AddError("Invalid Import ID", "permission_type cannot be empty or whitespace")
		return
	}
	if strings.TrimSpace(constraintType) == "" {
		resp.Diagnostics.AddError("Invalid Import ID", "constraint_type cannot be empty or whitespace")
		return
	}
	if strings.TrimSpace(nameOrTitle) == "" {
		resp.Diagnostics.AddError("Invalid Import ID", "constraint name/title cannot be empty or whitespace")
		return
	}

	// Determine if it's a condition constraint
	if strings.EqualFold(constraintType, "condition") {
		// Get condition constraint
		result, err := r.client.GetConditionConstraint(profileID, permissionName, permissionType, constraintType)
		if errors.Is(err, britive.ErrNotFound) {
			resp.Diagnostics.AddError(
				"Constraint Not Found",
				fmt.Sprintf("Constraint type '%s' not found for profile '%s', permission '%s'", constraintType, profileID, permissionName),
			)
			return
		}
		if err != nil {
			resp.Diagnostics.AddError(
				"Error Importing Constraint",
				fmt.Sprintf("Could not import constraint: %s", err.Error()),
			)
			return
		}

		// Find matching condition constraint
		found := false
		for _, rule := range result.Result {
			if rule.Title == nameOrTitle {
				resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), generateConstraintID(profileID, permissionName, permissionType, constraintType, nameOrTitle))...)
				resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("profile_id"), profileID)...)
				resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("permission_name"), permissionName)...)
				resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("permission_type"), permissionType)...)
				resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("constraint_type"), constraintType)...)
				resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("title"), rule.Title)...)
				resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("expression"), rule.Expression)...)
				resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("description"), rule.Description)...)
				found = true
				break
			}
		}

		if !found {
			resp.Diagnostics.AddError(
				"Constraint Not Found",
				fmt.Sprintf("Condition constraint '%s' not found for profile '%s', permission '%s'", nameOrTitle, profileID, permissionName),
			)
		}
	} else {
		// Get regular constraint
		result, err := r.client.GetConstraint(profileID, permissionName, permissionType, constraintType)
		if errors.Is(err, britive.ErrNotFound) {
			resp.Diagnostics.AddError(
				"Constraint Not Found",
				fmt.Sprintf("Constraint type '%s' not found for profile '%s', permission '%s'", constraintType, profileID, permissionName),
			)
			return
		}
		if err != nil {
			resp.Diagnostics.AddError(
				"Error Importing Constraint",
				fmt.Sprintf("Could not import constraint: %s", err.Error()),
			)
			return
		}

		// Find matching constraint
		if !britive.ConstraintEqual(nameOrTitle, result) {
			resp.Diagnostics.AddError(
				"Constraint Not Found",
				fmt.Sprintf("Constraint '%s' not found for profile '%s', permission '%s'", nameOrTitle, profileID, permissionName),
			)
			return
		}

		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), generateConstraintID(profileID, permissionName, permissionType, constraintType, nameOrTitle))...)
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("profile_id"), profileID)...)
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("permission_name"), permissionName)...)
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("permission_type"), permissionType)...)
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("constraint_type"), constraintType)...)
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("name"), nameOrTitle)...)
	}
}

func (r *ConstraintResource) importPermissionCondition(ctx context.Context, profileID, permissionName, permissionType string, resp *resource.ImportStateResponse) {
	permissionCondition, err := r.client.GetPermissionCondition(profileID, permissionName, permissionType)
	if errors.Is(err, britive.ErrNotFound) {
		resp.Diagnostics.AddError(
			"Constraint Not Found",
			fmt.Sprintf("No condition found for profile '%s', permission '%s'", profileID, permissionName),
		)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Importing Constraint",
			fmt.Sprintf("Could not import condition: %s", err.Error()),
		)
		return
	}

	state := ConstraintResourceModel{
		ID:             types.StringValue(generatePermissionConditionID(profileID, permissionName, permissionType)),
		ProfileID:      types.StringValue(profileID),
		PermissionName: types.StringValue(permissionName),
		PermissionType: types.StringValue(permissionType),
		ConstraintType: types.StringValue(conditionConstraintType),
		Name:           types.StringNull(),
		Title:          types.StringNull(),
		Expression:     types.StringNull(),
		Description:    types.StringNull(),
	}
	applyPermissionConditionToState(&state, permissionCondition)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// applyPermissionConditionToState copies a condition read from the API into state.
func applyPermissionConditionToState(state *ConstraintResourceModel, permissionCondition *britive.PermissionCondition) {
	state.Condition = types.StringValue(permissionCondition.Condition)
	state.ConditionVersion = stringOrNull(permissionCondition.ConditionVersion)
}

// stringOrNull maps an empty API string to null.
func stringOrNull(v string) types.String {
	if v == "" {
		return types.StringNull()
	}
	return types.StringValue(v)
}

// conditionInvalidMessage builds the error shown for a rejected condition.
func conditionInvalidMessage(validation *britive.PermissionConditionValidation) string {
	msg := validation.Message
	if msg == "" {
		msg = "Britive rejected the condition."
	}
	// Some permissions (GCP roles) use title/expression conditions, and
	// Britive answers a condition body there with "required field
	// 'expression' is missing".
	return msg + "\n\nIf this permission uses title and expression conditions, set title, expression and description instead of condition."
}

// populateStateFromAPI fetches constraint data from API and populates the state model
func (r *ConstraintResource) populateStateFromAPI(_ context.Context, state *ConstraintResourceModel) error {
	profileID, permissionName, permissionType, constraintType, constraintName, err := parseConstraintID(state.ID.ValueString())
	if err != nil {
		return err
	}
	found, err := r.readConstraintIntoState(state, profileID, permissionName, permissionType, constraintType, constraintName)
	if err != nil {
		return err
	}
	if !found {
		return fmt.Errorf("constraint %s not found after it was saved", constraintName)
	}
	return nil
}

// readConstraintIntoState reads a name constraint, or a title/expression
// condition, and copies it into state. It reports false when the
// constraint, its permission or its profile no longer exists.
func (r *ConstraintResource) readConstraintIntoState(state *ConstraintResourceModel, profileID, permissionName, permissionType, constraintType, constraintName string) (bool, error) {
	if strings.EqualFold(constraintType, conditionConstraintType) {
		result, err := r.client.GetConditionConstraint(profileID, permissionName, permissionType, constraintType)
		if errors.Is(err, britive.ErrNotFound) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		rule := findConditionConstraint(result, constraintName)
		if rule == nil {
			return false, nil
		}
		applyConditionConstraintToState(state, rule)
		return true, nil
	}

	result, err := r.client.GetConstraint(profileID, permissionName, permissionType, constraintType)
	if errors.Is(err, britive.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !hasNamedConstraint(result, constraintName) {
		return false, nil
	}
	state.Name = types.StringValue(constraintName)
	return true, nil
}

// findConditionConstraint returns the title/expression condition with the
// given title, or nil.
func findConditionConstraint(result *britive.ConditionConstraintResult, title string) *britive.ConditionConstraint {
	if result == nil {
		return nil
	}
	for i := range result.Result {
		if result.Result[i].Title == title {
			return &result.Result[i]
		}
	}
	return nil
}

// hasNamedConstraint reports whether a constraint with the given name exists.
func hasNamedConstraint(result *britive.ConstraintResult, name string) bool {
	if result == nil {
		return false
	}
	for _, c := range result.Result {
		if c.Name == name {
			return true
		}
	}
	return false
}

// applyConditionConstraintToState copies a title/expression condition into
// state, keeping null where the API returns "" and state was null.
func applyConditionConstraintToState(state *ConstraintResourceModel, rule *britive.ConditionConstraint) {
	state.Title = preserveEmptyConstraintString(rule.Title, state.Title)
	state.Expression = preserveEmptyConstraintString(rule.Expression, state.Expression)
	state.Description = preserveEmptyConstraintString(rule.Description, state.Description)
}

// preserveEmptyConstraintString maps an API string field back into state,
// preserving the null vs "" distinction of the prior value when the API
// returns "". Every constraint field is RequiresReplace, so materializing ""
// where the plan/prior state was null would force a spurious destroy+recreate.
func preserveEmptyConstraintString(apiValue string, priorState types.String) types.String {
	if apiValue == "" {
		if priorState.IsNull() {
			return types.StringNull()
		}
		return types.StringValue("")
	}
	return types.StringValue(apiValue)
}

// Helper functions
func generateConstraintID(profileID, permissionName, permissionType, constraintType, constraintName string) string {
	return fmt.Sprintf("paps/%s/permissions/%s/%s/constraints/%s/%s", profileID, permissionName, permissionType, constraintType, constraintName)
}

// generatePermissionConditionID builds the ID of a condition. A permission
// has at most one, so the ID has no name or title segment.
func generatePermissionConditionID(profileID, permissionName, permissionType string) string {
	return fmt.Sprintf("paps/%s/permissions/%s/%s/constraints/%s", profileID, permissionName, permissionType, conditionConstraintType)
}

// isPermissionConditionID reports whether parsed ID parts belong to a
// condition set with `condition`: constraint type "condition" with no name or
// title segment.
func isPermissionConditionID(constraintType, constraintName string) bool {
	return constraintType == conditionConstraintType && constraintName == ""
}

// parseConstraintID parses a constraint ID. A permission condition ID has 7
// segments and returns an empty constraintName; all other IDs have 8.
func parseConstraintID(id string) (profileID, permissionName, permissionType, constraintType, constraintName string, err error) {
	parts := strings.Split(id, "/")
	isPermissionCondition := len(parts) == 7 && parts[6] == conditionConstraintType
	if len(parts) < 8 && !isPermissionCondition {
		err = fmt.Errorf("invalid constraint ID format: %s", id)
		return
	}

	profileID = parts[1]
	permissionName = parts[3]
	permissionType = parts[4]
	constraintType = parts[6]
	if !isPermissionCondition {
		constraintName = parts[7]
	}
	return
}

var permissionConditionImportIDRegexes = []*regexp.Regexp{
	regexp.MustCompile(`^paps/(?P<profile_id>[^/]+)/permissions/(?P<permission_name>[^/]+)/(?P<permission_type>[^/]+)/constraints/condition$`),
	regexp.MustCompile(`^(?P<profile_id>[^/]+)/(?P<permission_name>[^/]+)/(?P<permission_type>[^/]+)/condition$`),
}

// parsePermissionConditionImportID matches the import ID formats of a permission condition.
func parsePermissionConditionImportID(id string) (profileID, permissionName, permissionType string, ok bool) {
	for _, re := range permissionConditionImportIDRegexes {
		m := re.FindStringSubmatch(id)
		if m == nil {
			continue
		}
		profileID = strings.TrimSpace(m[re.SubexpIndex("profile_id")])
		permissionName = strings.TrimSpace(m[re.SubexpIndex("permission_name")])
		permissionType = strings.TrimSpace(m[re.SubexpIndex("permission_type")])
		if profileID == "" || permissionName == "" || permissionType == "" {
			return "", "", "", false
		}
		return profileID, permissionName, permissionType, true
	}
	return "", "", "", false
}
