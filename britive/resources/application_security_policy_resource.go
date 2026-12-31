package resources

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/britive/terraform-provider-britive/britive-client-go"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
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
	_ resource.Resource                   = &ApplicationSecurityPolicyResource{}
	_ resource.ResourceWithConfigure      = &ApplicationSecurityPolicyResource{}
	_ resource.ResourceWithImportState    = &ApplicationSecurityPolicyResource{}
	_ resource.ResourceWithValidateConfig = &ApplicationSecurityPolicyResource{}
)

// API status values of a security policy.
const (
	securityPolicyStatusEnabled  = "Enabled"
	securityPolicyStatusDisabled = "Disabled"
	securityPolicyStatusDraft    = "Draft"
)

// securityPolicyMinTimeoutMinutes is the API's lower bound for profileTimeoutMinutes. The
// upper bound is the application's maximum checkout time, which only the API knows.
const securityPolicyMinTimeoutMinutes = 15

var (
	securityPolicyTimeRegex = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d:[0-5]\d$`)
	securityPolicyDateRegex = regexp.MustCompile(`^\d{4}-\d{2}-\d{2} ([01]\d|2[0-3]):[0-5]\d:[0-5]\d$`)
	securityPolicyWeekdays  = []string{"MONDAY", "TUESDAY", "WEDNESDAY", "THURSDAY", "FRIDAY", "SATURDAY", "SUNDAY"}
)

func NewApplicationSecurityPolicyResource() resource.Resource {
	return &ApplicationSecurityPolicyResource{}
}

// ApplicationSecurityPolicyResource manages one label-based security policy on an
// application. Its shape follows britive_profile_policy: policy_name, description,
// status (Enabled, Disabled or Draft, as the API names it), and the controls as a JSON string in the same format as a profile
// policy's condition (ipAddress, timeOfAccess) plus stepUpCondition and profileTimeoutMinutes.
// The label condition is a set of blocks, like the profile policy's tag_associations.
type ApplicationSecurityPolicyResource struct {
	client *britive.Client
}

type ApplicationSecurityPolicyResourceModel struct {
	ID            types.String                   `tfsdk:"id"`
	PolicyID      types.String                   `tfsdk:"policy_id"`
	ApplicationID types.String                   `tfsdk:"application_id"`
	PolicyName    types.String                   `tfsdk:"policy_name"`
	Description   types.String                   `tfsdk:"description"`
	Status        types.String                   `tfsdk:"status"`
	Condition     []SecurityPolicyConditionModel `tfsdk:"condition"`
	Controls      types.String                   `tfsdk:"controls"`
}

type SecurityPolicyConditionModel struct {
	Label  types.String `tfsdk:"label"`
	Values types.Set    `tfsdk:"values"`
}

func (r *ApplicationSecurityPolicyResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_application_security_policy"
}

func (r *ApplicationSecurityPolicyResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages a security policy on a Britive application. A security policy matches permissions by their labels and applies its controls at checkout to every profile of the application that contains a matching permission. The application must have permission_label_policies_enabled = true.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:    true,
				Description: "The resource ID, in the format apps/{application_id}/security-policies/{policy_id}.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"policy_id": schema.StringAttribute{
				Computed:    true,
				Description: "The Britive ID of the security policy. Use it in britive_application_security_policy_prioritization.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"application_id": schema.StringAttribute{
				Required:    true,
				Description: "The ID of the application the policy belongs to.",
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"policy_name": schema.StringAttribute{
				Required:    true,
				Description: "The name of the security policy. Must be unique within the application.",
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			"description": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Description: "The description of the security policy.",
				Default:     stringdefault.StaticString(""),
			},
			"status": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Description: "The status of the security policy: Enabled, Disabled or Draft. Defaults to Enabled. Only an Enabled policy applies at checkout, and it needs at least one control.",
				Default:     stringdefault.StaticString(securityPolicyStatusEnabled),
				Validators: []validator.String{
					stringvalidator.OneOf(securityPolicyStatusEnabled, securityPolicyStatusDisabled, securityPolicyStatusDraft),
				},
			},
			"controls": schema.StringAttribute{
				Optional:    true,
				Description: "The controls applied at checkout, as a JSON string: ipAddress, timeOfAccess (dateSchedule and/or daysSchedule), stepUpCondition and profileTimeoutMinutes. An Enabled policy needs at least one control.",
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
		},
		Blocks: map[string]schema.Block{
			"condition": schema.SetNestedBlock{
				Description: "The permission label condition. Values of one label are combined with OR; different labels are combined with AND, and a single permission must meet all of them.",
				Validators: []validator.Set{
					setvalidator.IsRequired(),
					setvalidator.SizeAtLeast(1),
				},
				NestedObject: schema.NestedBlockObject{
					Attributes: map[string]schema.Attribute{
						"label": schema.StringAttribute{
							Required:    true,
							Description: "The permission label name, for example britive_permission_label.sensitivity.name.",
							Validators: []validator.String{
								stringvalidator.LengthAtLeast(1),
							},
						},
						"values": schema.SetAttribute{
							Required:    true,
							ElementType: types.StringType,
							Description: "The label values to match.",
							Validators: []validator.Set{
								setvalidator.SizeAtLeast(1),
								setvalidator.ValueStringsAre(stringvalidator.LengthAtLeast(1)),
							},
						},
					},
				},
			},
		},
	}
}

// ValidateConfig checks the controls JSON and that an active policy has a control.
func (r *ApplicationSecurityPolicyResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var controls types.String
	var status types.String
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("controls"), &controls)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("status"), &status)...)
	if resp.Diagnostics.HasError() || controls.IsUnknown() || status.IsUnknown() {
		return
	}

	empty := true
	if !controls.IsNull() {
		parsed, err := parseSecurityPolicyControls(controls.ValueString())
		if err != nil {
			resp.Diagnostics.AddAttributeError(path.Root("controls"), "Invalid controls", err.Error())
			return
		}
		empty = controlsEmpty(parsed)
	}

	enabled := status.IsNull() || status.ValueString() == securityPolicyStatusEnabled
	if enabled && empty {
		resp.Diagnostics.AddAttributeError(
			path.Root("controls"),
			"Missing Security Policy Control",
			"An Enabled security policy needs at least one control in controls: ipAddress, timeOfAccess, stepUpCondition or profileTimeoutMinutes. Set status to Draft or Disabled to save it without controls.",
		)
	}
}

func (r *ApplicationSecurityPolicyResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *ApplicationSecurityPolicyResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan ApplicationSecurityPolicyResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	appID := plan.ApplicationID.ValueString()
	policy, diags := buildSecurityPolicy(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	unlock := lockSecurityPolicyApp(appID)
	defer unlock()

	created, err := r.client.CreateSecurityPolicy(appID, *policy)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Creating Security Policy",
			fmt.Sprintf("Could not create security policy (the application needs permission_label_policies_enabled = true): %s", err.Error()),
		)
		return
	}

	resp.Diagnostics.Append(mapSecurityPolicyToState(ctx, appID, created, &plan)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *ApplicationSecurityPolicyResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state ApplicationSecurityPolicyResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	appID, policyID := parseSecurityPolicyID(state.ID.ValueString())
	policy, err := r.client.GetSecurityPolicy(appID, policyID)
	if errors.Is(err, britive.ErrNotFound) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Error Reading Security Policy", err.Error())
		return
	}

	resp.Diagnostics.Append(mapSecurityPolicyToState(ctx, appID, policy, &state)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *ApplicationSecurityPolicyResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state ApplicationSecurityPolicyResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	appID, policyID := parseSecurityPolicyID(state.ID.ValueString())
	policy, diags := buildSecurityPolicy(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	unlock := lockSecurityPolicyApp(appID)
	defer unlock()

	// PATCH is a full replace: controls missing from the body are cleared.
	updated, err := r.client.UpdateSecurityPolicy(appID, policyID, *policy)
	if err != nil {
		resp.Diagnostics.AddError("Error Updating Security Policy", err.Error())
		return
	}

	resp.Diagnostics.Append(mapSecurityPolicyToState(ctx, appID, updated, &plan)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *ApplicationSecurityPolicyResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state ApplicationSecurityPolicyResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	appID, policyID := parseSecurityPolicyID(state.ID.ValueString())

	unlock := lockSecurityPolicyApp(appID)
	defer unlock()

	if err := r.client.DeleteSecurityPolicy(appID, policyID); err != nil {
		resp.Diagnostics.AddError("Error Deleting Security Policy", err.Error())
	}
}

// ImportState accepts apps/{application_id}/security-policies/{policy_id or policy_name}.
func (r *ApplicationSecurityPolicyResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts := strings.Split(req.ID, "/")
	if len(parts) < 4 || parts[0] != "apps" || parts[1] == "" || parts[2] != "security-policies" {
		resp.Diagnostics.AddError(
			"Invalid Import ID",
			fmt.Sprintf("Import ID %q must be 'apps/{application_id}/security-policies/{policy_id}' or 'apps/{application_id}/security-policies/{policy_name}'.", req.ID),
		)
		return
	}
	appID := parts[1]
	// A policy name may itself contain "/", so rejoin everything after the prefix.
	idOrName := strings.Join(parts[3:], "/")

	policy, err := r.client.GetSecurityPolicy(appID, idOrName)
	if errors.Is(err, britive.ErrNotFound) {
		policy, err = r.client.GetSecurityPolicyByName(appID, idOrName)
	}
	if errors.Is(err, britive.ErrNotFound) {
		resp.Diagnostics.AddError("Security Policy Not Found", fmt.Sprintf("No security policy with ID or name %q on application %s.", idOrName, appID))
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Error Importing Security Policy", err.Error())
		return
	}

	state := ApplicationSecurityPolicyResourceModel{
		Controls: types.StringNull(),
	}
	resp.Diagnostics.Append(mapSecurityPolicyToState(ctx, appID, policy, &state)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// buildSecurityPolicy converts the plan into the API body.
func buildSecurityPolicy(ctx context.Context, plan *ApplicationSecurityPolicyResourceModel) (*britive.SecurityPolicy, diag.Diagnostics) {
	var diags diag.Diagnostics

	policy := &britive.SecurityPolicy{
		Name:        plan.PolicyName.ValueString(),
		Description: plan.Description.ValueString(),
		Status:      plan.Status.ValueString(),
		Condition:   make([]britive.SecurityPolicyCondition, 0, len(plan.Condition)),
	}

	for _, c := range plan.Condition {
		var values []string
		diags.Append(c.Values.ElementsAs(ctx, &values, false)...)
		sort.Strings(values)
		policy.Condition = append(policy.Condition, britive.SecurityPolicyCondition{
			Name:   c.Label.ValueString(),
			Values: values,
		})
	}

	if !plan.Controls.IsNull() && !plan.Controls.IsUnknown() {
		controls, err := parseSecurityPolicyControls(plan.Controls.ValueString())
		if err != nil {
			diags.AddAttributeError(path.Root("controls"), "Invalid controls", err.Error())
			return nil, diags
		}
		policy.Controls = *controls
	}

	return policy, diags
}

// mapSecurityPolicyToState copies an API policy into the model. controls keeps the prior
// JSON text when it means the same as the API's controls, so formatting, key order and
// whitespace in the configuration never show up as a diff.
func mapSecurityPolicyToState(ctx context.Context, appID string, policy *britive.SecurityPolicy, state *ApplicationSecurityPolicyResourceModel) diag.Diagnostics {
	var diags diag.Diagnostics

	state.ID = types.StringValue(fmt.Sprintf("apps/%s/security-policies/%s", appID, policy.ID))
	state.PolicyID = types.StringValue(policy.ID)
	state.ApplicationID = types.StringValue(appID)
	state.PolicyName = types.StringValue(policy.Name)
	state.Description = types.StringValue(policy.Description)

	state.Status = types.StringValue(policy.Status)

	state.Condition = make([]SecurityPolicyConditionModel, 0, len(policy.Condition))
	for _, c := range policy.Condition {
		values, d := types.SetValueFrom(ctx, types.StringType, c.Values)
		diags.Append(d...)
		state.Condition = append(state.Condition, SecurityPolicyConditionModel{
			Label:  types.StringValue(c.Name),
			Values: values,
		})
	}

	apiControls := normalizeSecurityPolicyControls(policy.Controls)
	switch {
	case controlsEmpty(&apiControls):
		state.Controls = types.StringNull()
	case !state.Controls.IsNull() && !state.Controls.IsUnknown() && securityPolicyControlsEqual(state.Controls.ValueString(), apiControls):
		// Same meaning as the configuration: keep its text.
	default:
		text, err := marshalSecurityPolicyControls(apiControls)
		if err != nil {
			diags.AddError("Error Reading Security Policy Controls", err.Error())
			return diags
		}
		state.Controls = types.StringValue(text)
	}

	return diags
}

// securityPolicyControlsInput is the accepted controls JSON. Pointers let a key be absent or
// null, as in a profile policy's condition; unknown keys are rejected.
type securityPolicyControlsInput struct {
	IPAddress    *string `json:"ipAddress"`
	TimeOfAccess *struct {
		DaysSchedule *britive.SecurityPolicyDaysSchedule `json:"daysSchedule"`
		DateSchedule *britive.SecurityPolicyDateSchedule `json:"dateSchedule"`
	} `json:"timeOfAccess"`
	StepUpCondition *struct {
		Factor       string `json:"factor"`
		AlwaysPrompt bool   `json:"alwaysPrompt"`
	} `json:"stepUpCondition"`
	ProfileTimeoutMinutes *int `json:"profileTimeoutMinutes"`
}

// parseSecurityPolicyControls parses and validates the controls JSON and returns it in the
// API's normalized form.
func parseSecurityPolicyControls(raw string) (*britive.SecurityPolicyControls, error) {
	dec := json.NewDecoder(bytes.NewReader([]byte(raw)))
	dec.DisallowUnknownFields()
	var in securityPolicyControlsInput
	if err := dec.Decode(&in); err != nil {
		return nil, fmt.Errorf("controls must be a JSON object with ipAddress, timeOfAccess, stepUpCondition and/or profileTimeoutMinutes: %s", err)
	}

	var out britive.SecurityPolicyControls
	if in.IPAddress != nil && strings.TrimSpace(*in.IPAddress) != "" {
		ip := *in.IPAddress
		out.IPAddress = &ip
	}
	if t := in.TimeOfAccess; t != nil && (t.DaysSchedule != nil || t.DateSchedule != nil) {
		if d := t.DaysSchedule; d != nil {
			if !securityPolicyTimeRegex.MatchString(d.FromTime) || !securityPolicyTimeRegex.MatchString(d.ToTime) {
				return nil, fmt.Errorf("timeOfAccess.daysSchedule fromTime and toTime must be HH:MM:SS")
			}
			if d.Timezone == "" {
				return nil, fmt.Errorf("timeOfAccess.daysSchedule.timezone is required")
			}
			if len(d.Days) == 0 {
				return nil, fmt.Errorf("timeOfAccess.daysSchedule.days needs at least one day")
			}
			for _, day := range d.Days {
				if !isWeekday(day) {
					return nil, fmt.Errorf("timeOfAccess.daysSchedule.days: %q is not one of %s", day, strings.Join(securityPolicyWeekdays, ", "))
				}
			}
		}
		if d := t.DateSchedule; d != nil {
			if !securityPolicyDateRegex.MatchString(d.FromDate) || !securityPolicyDateRegex.MatchString(d.ToDate) {
				return nil, fmt.Errorf("timeOfAccess.dateSchedule fromDate and toDate must be YYYY-MM-DD HH:MM:SS")
			}
			if d.Timezone == "" {
				return nil, fmt.Errorf("timeOfAccess.dateSchedule.timezone is required")
			}
		}
		out.TimeOfAccess = &britive.SecurityPolicyTimeOfAccess{DaysSchedule: t.DaysSchedule, DateSchedule: t.DateSchedule}
	}
	if s := in.StepUpCondition; s != nil {
		if s.Factor == "" {
			return nil, fmt.Errorf("stepUpCondition.factor is required (TOTP)")
		}
		out.StepUpCondition = &britive.SecurityPolicyStepUp{Factor: s.Factor, AlwaysPrompt: s.AlwaysPrompt}
	}
	if in.ProfileTimeoutMinutes != nil {
		if *in.ProfileTimeoutMinutes < securityPolicyMinTimeoutMinutes {
			return nil, fmt.Errorf("profileTimeoutMinutes must be at least %d", securityPolicyMinTimeoutMinutes)
		}
		minutes := *in.ProfileTimeoutMinutes
		out.ProfileTimeoutMinutes = &minutes
	}

	normalized := normalizeSecurityPolicyControls(out)
	return &normalized, nil
}

// normalizeSecurityPolicyControls puts controls in the form the API returns: IP lists
// without spaces, days in week order, and {} / empty controls removed.
func normalizeSecurityPolicyControls(c britive.SecurityPolicyControls) britive.SecurityPolicyControls {
	var out britive.SecurityPolicyControls
	if c.IPAddress != nil && *c.IPAddress != "" {
		ip := strings.ReplaceAll(*c.IPAddress, " ", "")
		out.IPAddress = &ip
	}
	if t := c.TimeOfAccess; t != nil && (t.DaysSchedule != nil || t.DateSchedule != nil) {
		toa := &britive.SecurityPolicyTimeOfAccess{DateSchedule: t.DateSchedule}
		if t.DaysSchedule != nil {
			days := *t.DaysSchedule
			days.Days = sortWeekdays(days.Days)
			toa.DaysSchedule = &days
		}
		out.TimeOfAccess = toa
	}
	if c.StepUpCondition != nil && c.StepUpCondition.Factor != "" {
		s := *c.StepUpCondition
		out.StepUpCondition = &s
	}
	if c.ProfileTimeoutMinutes != nil {
		m := *c.ProfileTimeoutMinutes
		out.ProfileTimeoutMinutes = &m
	}
	return out
}

func controlsEmpty(c *britive.SecurityPolicyControls) bool {
	return c.IPAddress == nil && c.TimeOfAccess == nil && c.StepUpCondition == nil && c.ProfileTimeoutMinutes == nil
}

// securityPolicyControlsEqual reports whether the configured JSON means the same as the
// API's (already normalized) controls.
func securityPolicyControlsEqual(configured string, api britive.SecurityPolicyControls) bool {
	parsed, err := parseSecurityPolicyControls(configured)
	if err != nil {
		return false
	}
	a, err1 := marshalSecurityPolicyControls(*parsed)
	b, err2 := marshalSecurityPolicyControls(api)
	return err1 == nil && err2 == nil && a == b
}

func marshalSecurityPolicyControls(c britive.SecurityPolicyControls) (string, error) {
	b, err := json.Marshal(c)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func isWeekday(day string) bool {
	for _, d := range securityPolicyWeekdays {
		if d == day {
			return true
		}
	}
	return false
}

// sortWeekdays orders days MONDAY..SUNDAY so comparisons and request bodies are stable.
func sortWeekdays(days []string) []string {
	present := map[string]bool{}
	for _, d := range days {
		present[d] = true
	}
	sorted := make([]string, 0, len(days))
	for _, d := range securityPolicyWeekdays {
		if present[d] {
			sorted = append(sorted, d)
		}
	}
	return sorted
}

// parseSecurityPolicyID splits apps/{appId}/security-policies/{policyId}.
func parseSecurityPolicyID(id string) (string, string) {
	parts := strings.Split(id, "/")
	if len(parts) == 4 {
		return parts[1], parts[3]
	}
	return "", lastPathSegment(id)
}
