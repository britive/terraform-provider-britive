package resources

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/britive/terraform-provider-britive/britive-client-go"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                   = &ApplicationSecurityPolicyPrioritizationResource{}
	_ resource.ResourceWithConfigure      = &ApplicationSecurityPolicyPrioritizationResource{}
	_ resource.ResourceWithImportState    = &ApplicationSecurityPolicyPrioritizationResource{}
	_ resource.ResourceWithValidateConfig = &ApplicationSecurityPolicyPrioritizationResource{}
)

func NewApplicationSecurityPolicyPrioritizationResource() resource.Resource {
	return &ApplicationSecurityPolicyPrioritizationResource{}
}

// ApplicationSecurityPolicyPrioritizationResource turns security policy prioritization on for
// an application and sets the order of its policies. With prioritization on, only the
// highest-priority matching policy applies at checkout. Destroying the resource turns
// prioritization off.
type ApplicationSecurityPolicyPrioritizationResource struct {
	client *britive.Client
}

type ApplicationSecurityPolicyPrioritizationResourceModel struct {
	ID                    types.String                  `tfsdk:"id"`
	ApplicationID         types.String                  `tfsdk:"application_id"`
	PolicyPriorityEnabled types.Bool                    `tfsdk:"policy_priority_enabled"`
	PolicyPriority        []SecurityPolicyPriorityModel `tfsdk:"policy_priority"`
}

type SecurityPolicyPriorityModel struct {
	ID       types.String `tfsdk:"id"`
	Priority types.Int64  `tfsdk:"priority"`
}

func (r *ApplicationSecurityPolicyPrioritizationResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_application_security_policy_prioritization"
}

func (r *ApplicationSecurityPolicyPrioritizationResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Turns security policy prioritization on for a Britive application and sets the priority of its security policies. With prioritization on, only the highest-priority matching security policy applies at checkout. Policies not listed keep their relative order after the listed ones' positions are filled. Destroying this resource turns prioritization off.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:    true,
				Description: "The resource ID, in the format apps/{application_id}/security-policies/priority.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"application_id": schema.StringAttribute{
				Required:    true,
				Description: "The ID of the application.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			"policy_priority_enabled": schema.BoolAttribute{
				Optional:    true,
				Computed:    true,
				Description: "Enable security policy ordering (must be true).",
				Default:     booldefault.StaticBool(true),
			},
		},
		Blocks: map[string]schema.Block{
			"policy_priority": schema.SetNestedBlock{
				Description: "The priority of a security policy.",
				NestedObject: schema.NestedBlockObject{
					Attributes: map[string]schema.Attribute{
						"id": schema.StringAttribute{
							Required:    true,
							Description: "The security policy ID: britive_application_security_policy.<name>.policy_id (the resource id is accepted too).",
							Validators: []validator.String{
								stringvalidator.LengthAtLeast(1),
							},
						},
						"priority": schema.Int64Attribute{
							Required:    true,
							Description: "The priority, starting at 0 (highest). Must be unique and lower than the number of policies on the application.",
							Validators: []validator.Int64{
								int64validator.AtLeast(0),
							},
						},
					},
				},
			},
		},
	}
}

// ValidateConfig requires policy_priority_enabled to be true, as britive_profile_policy_prioritization does:
// prioritization is turned off by destroying the resource.
func (r *ApplicationSecurityPolicyPrioritizationResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var enabled types.Bool
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("policy_priority_enabled"), &enabled)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if !enabled.IsNull() && !enabled.IsUnknown() && !enabled.ValueBool() {
		resp.Diagnostics.AddAttributeError(
			path.Root("policy_priority_enabled"),
			"Invalid Configuration",
			"policy_priority_enabled must be true. Set to true or omit this field to use the default. To turn prioritization off, remove this resource.",
		)
	}
}

func (r *ApplicationSecurityPolicyPrioritizationResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *ApplicationSecurityPolicyPrioritizationResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan ApplicationSecurityPolicyPrioritizationResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	plan.ID = types.StringValue(securityPolicyPriorityID(plan.ApplicationID.ValueString()))
	r.apply(&plan, resp.Diagnostics.AddError)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *ApplicationSecurityPolicyPrioritizationResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan ApplicationSecurityPolicyPrioritizationResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	plan.ID = types.StringValue(securityPolicyPriorityID(plan.ApplicationID.ValueString()))
	r.apply(&plan, resp.Diagnostics.AddError)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

// apply turns prioritization on, sends the full order, and reads the result back into plan.
func (r *ApplicationSecurityPolicyPrioritizationResource) apply(plan *ApplicationSecurityPolicyPrioritizationResourceModel, addError func(string, string)) {
	appID := plan.ApplicationID.ValueString()

	unlock := lockSecurityPolicyApp(appID)
	defer unlock()

	enabled := true
	if _, err := r.client.PatchSecurityPolicySettings(appID, britive.SecurityPolicySettings{PrioritizationEnabled: &enabled}); err != nil {
		addError("Error Enabling Security Policy Prioritization", err.Error())
		return
	}

	// Read the list after enabling, so it is sorted by the current priority.
	policies, err := r.client.GetSecurityPolicies(appID)
	if err != nil {
		addError("Error Reading Security Policies", err.Error())
		return
	}

	order, err := buildSecurityPolicyOrder(plan.PolicyPriority, policies)
	if err != nil {
		addError("Invalid Security Policy Priority", err.Error())
		return
	}

	if len(order) > 0 {
		if _, err := r.client.OrderSecurityPolicies(appID, order); err != nil {
			addError("Error Ordering Security Policies", err.Error())
			return
		}
	}

	policies, err = r.client.GetSecurityPolicies(appID)
	if err != nil {
		addError("Error Reading Security Policies", err.Error())
		return
	}
	plan.PolicyPriorityEnabled = types.BoolValue(true)
	plan.PolicyPriority = mapSecurityPolicyPriorities(plan.PolicyPriority, policies, false)
}

func (r *ApplicationSecurityPolicyPrioritizationResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state ApplicationSecurityPolicyPrioritizationResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	appID := parseSecurityPolicyPriorityID(state.ID.ValueString())

	settings, err := r.client.GetSecurityPolicySettings(appID)
	if errors.Is(err, britive.ErrNotFound) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Error Reading Security Policy Settings", err.Error())
		return
	}
	// Prioritization turned off outside Terraform: the resource no longer exists.
	if settings.PrioritizationEnabled == nil || !*settings.PrioritizationEnabled {
		resp.State.RemoveResource(ctx)
		return
	}

	policies, err := r.client.GetSecurityPolicies(appID)
	if err != nil {
		resp.Diagnostics.AddError("Error Reading Security Policies", err.Error())
		return
	}

	state.ApplicationID = types.StringValue(appID)
	state.PolicyPriorityEnabled = types.BoolValue(true)
	state.PolicyPriority = mapSecurityPolicyPriorities(state.PolicyPriority, policies, false)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *ApplicationSecurityPolicyPrioritizationResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state ApplicationSecurityPolicyPrioritizationResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	appID := parseSecurityPolicyPriorityID(state.ID.ValueString())

	unlock := lockSecurityPolicyApp(appID)
	defer unlock()

	disabled := false
	_, err := r.client.PatchSecurityPolicySettings(appID, britive.SecurityPolicySettings{PrioritizationEnabled: &disabled})
	if err != nil && !errors.Is(err, britive.ErrNotFound) {
		resp.Diagnostics.AddError("Error Disabling Security Policy Prioritization", err.Error())
	}
}

// ImportState accepts apps/{application_id}/security-policies/priority or {application_id}.
// Every policy of the application is imported with its current priority.
func (r *ApplicationSecurityPolicyPrioritizationResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	appID := parseSecurityPolicyPriorityID(strings.TrimSpace(req.ID))
	if appID == "" || strings.Contains(appID, "/") {
		resp.Diagnostics.AddError(
			"Invalid Import ID",
			fmt.Sprintf("Import ID %q must be 'apps/{application_id}/security-policies/priority' or '{application_id}'.", req.ID),
		)
		return
	}

	settings, err := r.client.GetSecurityPolicySettings(appID)
	if err != nil {
		resp.Diagnostics.AddError("Error Importing Security Policy Prioritization", err.Error())
		return
	}
	if settings.PrioritizationEnabled == nil || !*settings.PrioritizationEnabled {
		resp.Diagnostics.AddError("Security Policy Prioritization Not Enabled", fmt.Sprintf("Prioritization is not enabled on application %s, so there is nothing to import.", appID))
		return
	}

	policies, err := r.client.GetSecurityPolicies(appID)
	if err != nil {
		resp.Diagnostics.AddError("Error Importing Security Policy Prioritization", err.Error())
		return
	}

	state := ApplicationSecurityPolicyPrioritizationResourceModel{
		ID:                    types.StringValue(securityPolicyPriorityID(appID)),
		ApplicationID:         types.StringValue(appID),
		PolicyPriorityEnabled: types.BoolValue(true),
		PolicyPriority:        mapSecurityPolicyPriorities(nil, policies, true),
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// buildSecurityPolicyOrder returns the full [{id, order}] body. Listed policies take their
// given position; every other policy fills the remaining positions in its current order.
func buildSecurityPolicyOrder(wanted []SecurityPolicyPriorityModel, policies []britive.SecurityPolicy) ([]britive.PolicyOrder, error) {
	exists := make(map[string]bool, len(policies))
	for _, p := range policies {
		exists[p.ID] = true
	}

	byPosition := make(map[int]string, len(wanted))
	positionOf := make(map[string]int, len(wanted))
	for _, w := range wanted {
		id := lastPathSegment(w.ID.ValueString())
		pos := int(w.Priority.ValueInt64())
		if !exists[id] {
			return nil, fmt.Errorf("security policy %q does not exist on this application", id)
		}
		if pos < 0 || pos >= len(policies) {
			return nil, fmt.Errorf("priority %d of policy %s is out of range: the application has %d policies, so priority must be between 0 and %d", pos, id, len(policies), len(policies)-1)
		}
		if _, dup := positionOf[id]; dup {
			return nil, fmt.Errorf("security policy %s is listed more than once", id)
		}
		if other, dup := byPosition[pos]; dup {
			return nil, fmt.Errorf("priority %d is given to both %s and %s; priorities must be unique", pos, other, id)
		}
		byPosition[pos] = id
		positionOf[id] = pos
	}

	var rest []string
	for _, p := range policies {
		if _, listed := positionOf[p.ID]; !listed {
			rest = append(rest, p.ID)
		}
	}

	order := make([]britive.PolicyOrder, 0, len(policies))
	next := 0
	for pos := 0; pos < len(policies); pos++ {
		id, ok := byPosition[pos]
		if !ok {
			id = rest[next]
			next++
		}
		order = append(order, britive.PolicyOrder{Id: id, Order: pos})
	}
	return order, nil
}

// mapSecurityPolicyPriorities reads priorities back from the API. Normally only the policies
// listed in prior keep a place in state, in the user's ID format; a listed policy that no
// longer exists or has no priority is dropped so the next plan shows the difference. On
// import every policy is returned.
func mapSecurityPolicyPriorities(prior []SecurityPolicyPriorityModel, policies []britive.SecurityPolicy, all bool) []SecurityPolicyPriorityModel {
	result := []SecurityPolicyPriorityModel{}
	if all {
		for _, p := range policies {
			if p.Priority != nil {
				result = append(result, SecurityPolicyPriorityModel{
					ID:       types.StringValue(p.ID),
					Priority: types.Int64Value(int64(*p.Priority)),
				})
			}
		}
		return result
	}

	priorityOf := make(map[string]int, len(policies))
	for _, p := range policies {
		if p.Priority != nil {
			priorityOf[p.ID] = *p.Priority
		}
	}
	for _, w := range prior {
		if pos, ok := priorityOf[lastPathSegment(w.ID.ValueString())]; ok {
			result = append(result, SecurityPolicyPriorityModel{
				ID:       w.ID,
				Priority: types.Int64Value(int64(pos)),
			})
		}
	}
	return result
}

func securityPolicyPriorityID(appID string) string {
	return fmt.Sprintf("apps/%s/security-policies/priority", appID)
}

// parseSecurityPolicyPriorityID accepts apps/{appId}/security-policies/priority or a bare ID.
func parseSecurityPolicyPriorityID(id string) string {
	if strings.HasPrefix(id, "apps/") && strings.HasSuffix(id, "/security-policies/priority") {
		return strings.TrimSuffix(strings.TrimPrefix(id, "apps/"), "/security-policies/priority")
	}
	return id
}
