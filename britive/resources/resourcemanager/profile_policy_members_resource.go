package resourcemanager

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"

	"github.com/britive/terraform-provider-britive/britive-client-go"
	"github.com/britive/terraform-provider-britive/britive/helpers/policymembers"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                   = &RMProfilePolicyMembersResource{}
	_ resource.ResourceWithConfigure      = &RMProfilePolicyMembersResource{}
	_ resource.ResourceWithImportState    = &RMProfilePolicyMembersResource{}
	_ resource.ResourceWithValidateConfig = &RMProfilePolicyMembersResource{}
)

func NewRMProfilePolicyMembersResource() resource.Resource {
	return &RMProfilePolicyMembersResource{}
}

type RMProfilePolicyMembersResource struct {
	client *britive.Client
}

type RMProfilePolicyMembersResourceModel struct {
	ID          types.String `tfsdk:"id"`
	ProfileID   types.String `tfsdk:"profile_id"`
	ProfileName types.String `tfsdk:"profile_name"`
	PolicyID    types.String `tfsdk:"policy_id"`
	PolicyName  types.String `tfsdk:"policy_name"`
	Members     types.String `tfsdk:"members"`
}

func (r *RMProfilePolicyMembersResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_resource_manager_profile_policy_members"
}

func (r *RMProfilePolicyMembersResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages only the members of an existing resource manager profile policy. Works for users who can " +
			"change policy members but not other policy settings. Destroying this resource removes every member, which disables the policy.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:    true,
				Description: "The resource ID, in the format `<profile_id>/<policy_id>`.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"profile_id": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Description: "The ID of the resource manager profile that holds the policy. Set this or `profile_name`.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
					stringplanmodifier.RequiresReplaceIfConfigured(),
				},
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			"profile_name": schema.StringAttribute{
				Optional:    true,
				Description: "The name of the resource manager profile that holds the policy. Set this or `profile_id`.",
				PlanModifiers: []planmodifier.String{
					policymembers.RequiresReplaceIfNameChanged(),
				},
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			"policy_id": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Description: "The ID of an existing resource manager profile policy. Set this or `policy_name`.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
					stringplanmodifier.RequiresReplaceIfConfigured(),
				},
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			"policy_name": schema.StringAttribute{
				Optional: true,
				Description: "The name of an existing resource manager profile policy. Set this or `policy_id`. " +
					"The policy is tracked by ID, so renaming it in Britive does not affect this resource.",
				PlanModifiers: []planmodifier.String{
					policymembers.RequiresReplaceIfNameChanged(),
				},
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			"members": schema.StringAttribute{
				Required: true,
				Description: "The full member list of the policy, as a JSON string. Lists `users`, `tags`, " +
					"`serviceIdentities` and `aiIdentities`; each member is `{\"name\": ...}` or `{\"id\": ...}`. " +
					"Replaces every existing member.",
			},
		},
	}
}

func (r *RMProfilePolicyMembersResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *RMProfilePolicyMembersResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config RMProfilePolicyMembersResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	policymembers.ValidateIDOrName(&resp.Diagnostics, "profile", "profile_id", config.ProfileID, "profile_name", config.ProfileName)
	policymembers.ValidateIDOrName(&resp.Diagnostics, "policy", "policy_id", config.PolicyID, "policy_name", config.PolicyName)

	// Members errors are not tied to the attribute, so Terraform does not print the whole
	// members block with them.
	if config.Members.IsNull() || config.Members.IsUnknown() {
		return
	}
	parsed, err := policymembers.Parse(config.Members.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Invalid Members", err.Error())
		return
	}
	if err := policymembers.CheckOneStyle(parsed); err != nil {
		resp.Diagnostics.AddError("Invalid Members", err.Error())
		return
	}
	if policymembers.Count(parsed) == 0 {
		resp.Diagnostics.AddError("No Members",
			"The members list is empty. Add at least one member; a policy with no members is disabled.")
	}
}

func (r *RMProfilePolicyMembersResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan RMProfilePolicyMembersResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	profileID, policyID, err := r.resolveTarget(plan)
	if err != nil {
		resp.Diagnostics.AddError("Error Finding Policy", err.Error())
		return
	}

	if !r.updateMembers(profileID, policyID, plan.Members.ValueString(), &resp.Diagnostics) {
		return
	}

	plan.ProfileID = types.StringValue(profileID)
	plan.PolicyID = types.StringValue(policyID)
	plan.ID = types.StringValue(policymembers.GenerateID(profileID, policyID))
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

func (r *RMProfilePolicyMembersResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state RMProfilePolicyMembersResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	profileID := state.ProfileID.ValueString()
	policyID := state.PolicyID.ValueString()

	actual, err := r.client.GetResourceManagerProfilePolicyMembers(profileID, policyID)
	if errors.Is(err, britive.ErrNotFound) {
		log.Printf("[WARN] Resource manager profile policy %s not found in profile %s, removing from state", policyID, profileID)
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Error Reading Policy Members",
			fmt.Sprintf("Could not read members of resource manager profile policy %s in profile %s: %s", policyID, profileID, err))
		return
	}

	members, err := policymembers.StateValue(r.client, state.Members, actual)
	if err != nil {
		resp.Diagnostics.AddError("Error Reading Policy Members",
			fmt.Sprintf("Could not compare members of resource manager profile policy %s: %s", policyID, err))
		return
	}
	state.Members = members
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

func (r *RMProfilePolicyMembersResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state RMProfilePolicyMembersResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// A changed ID or name replaces the resource, so names added here (after an import, or when
	// switching from an ID) must point at the policy already in state.
	profileID, policyID, err := r.resolveTarget(plan)
	if err != nil {
		resp.Diagnostics.AddError("Error Finding Policy", err.Error())
		return
	}
	if profileID != state.ProfileID.ValueString() || policyID != state.PolicyID.ValueString() {
		resp.Diagnostics.AddError("Different Policy",
			fmt.Sprintf("The configured profile and policy point at policy %s in profile %s, but this resource manages "+
				"policy %s in profile %s. Use the IDs or names of the managed policy, or replace the resource.",
				policyID, profileID, state.PolicyID.ValueString(), state.ProfileID.ValueString()))
		return
	}

	if !r.updateMembers(profileID, policyID, plan.Members.ValueString(), &resp.Diagnostics) {
		return
	}

	plan.ProfileID = types.StringValue(profileID)
	plan.PolicyID = types.StringValue(policyID)
	plan.ID = types.StringValue(policymembers.GenerateID(profileID, policyID))
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

// Delete removes every member from the policy. A policy with no members is disabled.
func (r *RMProfilePolicyMembersResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state RMProfilePolicyMembersResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	profileID := state.ProfileID.ValueString()
	policyID := state.PolicyID.ValueString()

	log.Printf("[INFO] Removing all members of resource manager profile policy %s in profile %s", policyID, profileID)
	err := r.client.UpdateResourceManagerProfilePolicyMembers(profileID, policyID, britive.PolicyMembers{})
	if errors.Is(err, britive.ErrNotFound) {
		log.Printf("[WARN] Resource manager profile policy %s not found in profile %s, nothing to remove", policyID, profileID)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Error Removing Policy Members", err.Error())
	}
}

func (r *RMProfilePolicyMembersResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	profileID, policyID, err := policymembers.ParseID(req.ID)
	if err != nil {
		resp.Diagnostics.AddError("Invalid Import ID", err.Error())
		return
	}

	if _, err := r.client.GetResourceManagerProfilePolicyMembers(profileID, policyID); err != nil {
		if errors.Is(err, britive.ErrNotFound) {
			resp.Diagnostics.AddError("Policy Not Found",
				fmt.Sprintf("No resource manager profile policy %s in profile %s.", policyID, profileID))
			return
		}
		resp.Diagnostics.AddError("Error Importing Policy Members", err.Error())
		return
	}

	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), policymembers.GenerateID(profileID, policyID))...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("profile_id"), profileID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("policy_id"), policyID)...)
}

// resolveTarget returns the profile and policy IDs, looking them up when names are configured.
func (r *RMProfilePolicyMembersResource) resolveTarget(m RMProfilePolicyMembersResourceModel) (string, string, error) {
	profileID := m.ProfileID.ValueString()
	if policymembers.IsSet(m.ProfileName) {
		id, err := r.client.ResolveResourceManagerProfileID(m.ProfileName.ValueString())
		if err != nil {
			return "", "", err
		}
		profileID = id
	}

	policyID := m.PolicyID.ValueString()
	if policymembers.IsSet(m.PolicyName) {
		id, err := r.client.ResolveResourceManagerProfilePolicyID(profileID, m.PolicyName.ValueString())
		if err != nil {
			return "", "", err
		}
		policyID = id
	}
	return profileID, policyID, nil
}

// updateMembers replaces the policy's member list. The policy is read first for its current name
// and members: members given only by name are sent by name with the policy addressed by name, so
// Britive looks them up and no lookup calls are made. Members given only by ID are sent by ID. A
// mix of names and IDs is rejected before any API call.
func (r *RMProfilePolicyMembersResource) updateMembers(profileID, policyID, raw string, diags *diag.Diagnostics) bool {
	policyName, current, err := r.client.GetResourceManagerProfilePolicyNameAndMembers(profileID, policyID)
	if err != nil {
		if errors.Is(err, britive.ErrNotFound) {
			err = fmt.Errorf("no resource manager profile policy %s in profile %s", policyID, profileID)
		}
		diags.AddError("Error Updating Policy Members", err.Error())
		return false
	}

	members, byName, err := policymembers.Prepare(raw)
	if err == nil && byName && (policyName == "" || strings.Contains(policyName, "/")) {
		// The policy cannot be addressed by this name in a URL, so send IDs instead.
		members, err = policymembers.ResolveWithKnown(r.client, members, current)
		byName = false
	}
	if err != nil {
		diags.AddError("Invalid Members", err.Error())
		return false
	}

	if byName {
		log.Printf("[INFO] Updating members of resource manager profile policy %s (%s) in profile %s by name", policyName, policyID, profileID)
		err = r.client.UpdateResourceManagerProfilePolicyMembersByName(profileID, policyName, members)
	} else {
		log.Printf("[INFO] Updating members of resource manager profile policy %s in profile %s by ID", policyID, profileID)
		err = r.client.UpdateResourceManagerProfilePolicyMembers(profileID, policyID, members)
	}
	if err != nil {
		diags.AddError("Error Updating Policy Members", err.Error())
		return false
	}
	return true
}
