package resources

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/britive/terraform-provider-britive/britive-client-go"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                   = &PermissionLabelResource{}
	_ resource.ResourceWithConfigure      = &PermissionLabelResource{}
	_ resource.ResourceWithImportState    = &PermissionLabelResource{}
	_ resource.ResourceWithModifyPlan     = &PermissionLabelResource{}
	_ resource.ResourceWithValidateConfig = &PermissionLabelResource{}
)

const permissionLabelIDPrefix = "permission-labels/"

func NewPermissionLabelResource() resource.Resource {
	return &PermissionLabelResource{}
}

// PermissionLabelResource manages one tenant-wide permission label and its allowed values.
// Its shape follows britive_resource_manager_resource_label: name, description, label_color
// and an ordered values list whose entries carry a computed value_id.
type PermissionLabelResource struct {
	client *britive.Client
}

type PermissionLabelResourceModel struct {
	ID          types.String                `tfsdk:"id"`
	Name        types.String                `tfsdk:"name"`
	Description types.String                `tfsdk:"description"`
	LabelColor  types.String                `tfsdk:"label_color"`
	Values      []PermissionLabelValueModel `tfsdk:"values"`
}

type PermissionLabelValueModel struct {
	ValueID     types.String `tfsdk:"value_id"`
	Name        types.String `tfsdk:"name"`
	Description types.String `tfsdk:"description"`
}

func (r *PermissionLabelResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_permission_label"
}

func (r *PermissionLabelResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages a Britive permission label: a tenant-wide name with a fixed set of allowed values. Labels are applied to application permissions in the Britive console or API, and britive_application_security_policy conditions match on them.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:    true,
				Description: "The resource ID, in the format permission-labels/{label_id}.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				Required:    true,
				Description: "The label name. Security policy conditions reference the label by this name; renaming the label renames it in those policies too.",
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			"description": schema.StringAttribute{
				Optional:    true,
				Description: "The label description.",
			},
			"label_color": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Description: "The label color as a hex code, for example #D7B23A.",
				Validators: []validator.String{
					stringvalidator.RegexMatches(hexColorRegex, "must be a hex color such as #D7B23A"),
				},
			},
		},
		Blocks: map[string]schema.Block{
			"values": schema.ListNestedBlock{
				Description: "The allowed values of the label. At least one is required.",
				Validators: []validator.List{
					listvalidator.IsRequired(),
					listvalidator.SizeAtLeast(1),
				},
				NestedObject: schema.NestedBlockObject{
					Attributes: map[string]schema.Attribute{
						"value_id": schema.StringAttribute{
							Computed:    true,
							Description: "The Britive ID of the value.",
						},
						"name": schema.StringAttribute{
							Required:    true,
							Description: "The value, for example Tier 0. Must be unique within the label. Renaming a value renames it in the security policies that use it.",
							Validators: []validator.String{
								stringvalidator.LengthAtLeast(1),
							},
						},
						"description": schema.StringAttribute{
							Optional:    true,
							Description: "The value description.",
						},
					},
				},
			},
		},
	}
}

func (r *PermissionLabelResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var values types.List
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("values"), &values)...)
	if resp.Diagnostics.HasError() || values.IsUnknown() || values.IsNull() {
		return
	}
	var config PermissionLabelResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	seen := map[string]bool{}
	for i, v := range config.Values {
		if v.Name.IsUnknown() || v.Name.IsNull() {
			continue
		}
		if seen[v.Name.ValueString()] {
			resp.Diagnostics.AddAttributeError(path.Root("values").AtListIndex(i).AtName("name"), "Duplicate Value", fmt.Sprintf("Value %q is listed more than once; values must be unique within a label.", v.Name.ValueString()))
		}
		seen[v.Name.ValueString()] = true
	}
}

func (r *PermissionLabelResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *PermissionLabelResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan PermissionLabelResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	created, err := r.client.CreatePermissionLabel(buildPermissionLabel(&plan))
	if err != nil {
		resp.Diagnostics.AddError("Error Creating Permission Label", err.Error())
		return
	}

	mapPermissionLabelToState(created, &plan, plan.Values)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *PermissionLabelResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state PermissionLabelResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	label, err := r.client.GetPermissionLabel(parsePermissionLabelID(state.ID.ValueString()))
	if errors.Is(err, britive.ErrNotFound) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Error Reading Permission Label", err.Error())
		return
	}

	mapPermissionLabelToState(label, &state, state.Values)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *PermissionLabelResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state PermissionLabelResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	labelID := parsePermissionLabelID(state.ID.ValueString())

	// PATCH replaces the whole values list: a value keeps its identity only when it is sent
	// with its ID. ModifyPlan has put each kept or renamed value's ID into the plan.
	body := buildPermissionLabel(&plan)
	if body.LabelColor == nil {
		// Leaving labelColor out of a PATCH keeps the old color; "" clears it.
		empty := ""
		body.LabelColor = &empty
	}
	updated, err := r.client.UpdatePermissionLabel(labelID, body)
	if err != nil {
		resp.Diagnostics.AddError("Error Updating Permission Label", err.Error())
		return
	}

	plan.ID = state.ID
	mapPermissionLabelToState(updated, &plan, plan.Values)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *PermissionLabelResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state PermissionLabelResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := r.client.DeletePermissionLabel(parsePermissionLabelID(state.ID.ValueString())); err != nil {
		resp.Diagnostics.AddError("Error Deleting Permission Label", err.Error())
	}
}

// ImportState accepts permission-labels/{id}, {id}, or the label's exact name.
func (r *PermissionLabelResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	importID := strings.TrimSpace(req.ID)
	if importID == "" {
		resp.Diagnostics.AddError("Invalid Import ID", "Import ID must be 'permission-labels/{id}', '{id}', or the label name.")
		return
	}

	label, err := r.client.GetPermissionLabel(parsePermissionLabelID(importID))
	if errors.Is(err, britive.ErrNotFound) && !strings.HasPrefix(importID, permissionLabelIDPrefix) {
		label, err = r.client.GetPermissionLabelByName(importID)
	}
	if errors.Is(err, britive.ErrNotFound) {
		resp.Diagnostics.AddError("Permission Label Not Found", fmt.Sprintf("No permission label found with ID or name %q.", importID))
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Error Importing Permission Label", err.Error())
		return
	}

	var state PermissionLabelResourceModel
	mapPermissionLabelToState(label, &state, nil)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// ModifyPlan gives every planned value its value_id. A value is matched to prior state by
// name first. Planned values whose name is new are then paired, in order, with prior values
// whose name is gone: that is a rename, and sending the old value_id makes the API rename
// the value (and every security policy condition that uses it) instead of deleting it,
// which it refuses while the value is in use. Anything left over is a new value.
func (r *PermissionLabelResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		return
	}

	// label_color, as in britive_resource_manager_resource_label: a null config plans null
	// (Update then clears the color), and a configured color always wins.
	var configColor, planColor types.String
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("label_color"), &configColor)...)
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root("label_color"), &planColor)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if !configColor.Equal(planColor) {
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("label_color"), configColor)...)
		if resp.Diagnostics.HasError() {
			return
		}
	}

	var values types.List
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root("values"), &values)...)
	if resp.Diagnostics.HasError() || values.IsUnknown() {
		return
	}

	var plan PermissionLabelResourceModel
	resp.Diagnostics.Append(resp.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var prior []PermissionLabelValueModel
	if !req.State.Raw.IsNull() {
		var state PermissionLabelResourceModel
		resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
		if resp.Diagnostics.HasError() {
			return
		}
		prior = state.Values
	}

	ids := correlatePermissionLabelValueIDs(plan.Values, prior)
	for i := range plan.Values {
		if ids[i] == "" {
			plan.Values[i].ValueID = types.StringUnknown()
		} else {
			plan.Values[i].ValueID = types.StringValue(ids[i])
		}
	}
	resp.Diagnostics.Append(resp.Plan.Set(ctx, &plan)...)
}

// correlatePermissionLabelValueIDs returns, for each planned value, the value_id it keeps
// ("" for a new value). See ModifyPlan.
func correlatePermissionLabelValueIDs(planned, prior []PermissionLabelValueModel) []string {
	ids := make([]string, len(planned))
	priorByName := map[string]int{}
	for i, p := range prior {
		if !p.Name.IsNull() && !p.Name.IsUnknown() && !p.ValueID.IsNull() && !p.ValueID.IsUnknown() {
			priorByName[p.Name.ValueString()] = i
		}
	}

	used := map[int]bool{}
	var unmatched []int
	for i, v := range planned {
		if v.Name.IsUnknown() {
			continue
		}
		if j, ok := priorByName[v.Name.ValueString()]; ok && !used[j] {
			ids[i] = prior[j].ValueID.ValueString()
			used[j] = true
			continue
		}
		unmatched = append(unmatched, i)
	}

	var leftover []int
	for _, j := range priorByName {
		if !used[j] {
			leftover = append(leftover, j)
		}
	}
	sort.Ints(leftover)
	for n, i := range unmatched {
		if n >= len(leftover) {
			break
		}
		ids[i] = prior[leftover[n]].ValueID.ValueString()
	}
	return ids
}

func buildPermissionLabel(plan *PermissionLabelResourceModel) britive.PermissionLabel {
	label := britive.PermissionLabel{
		Name:        plan.Name.ValueString(),
		Description: plan.Description.ValueString(),
		Values:      make([]britive.PermissionLabelValue, 0, len(plan.Values)),
	}
	for _, v := range plan.Values {
		value := britive.PermissionLabelValue{
			Value:       v.Name.ValueString(),
			Description: v.Description.ValueString(),
		}
		if !v.ValueID.IsNull() && !v.ValueID.IsUnknown() {
			value.ID = v.ValueID.ValueString()
		}
		label.Values = append(label.Values, value)
	}
	if !plan.LabelColor.IsNull() && !plan.LabelColor.IsUnknown() {
		color := plan.LabelColor.ValueString()
		label.LabelColor = &color
	}
	return label
}

// mapPermissionLabelToState copies an API label into the model. Values are listed in the
// order of reference (the plan, or prior state on refresh) so the API's own order never
// shows as a diff; values the API has that reference doesn't are appended. An empty
// description maps to null unless reference holds "" for it.
func mapPermissionLabelToState(label *britive.PermissionLabel, state *PermissionLabelResourceModel, reference []PermissionLabelValueModel) {
	state.ID = types.StringValue(permissionLabelIDPrefix + label.ID)
	state.Name = types.StringValue(label.Name)
	state.Description = keepEmptyString(label.Description, state.Description)
	labelColor := ""
	if label.LabelColor != nil {
		labelColor = *label.LabelColor
	}
	state.LabelColor = keepEmptyString(labelColor, state.LabelColor)

	byID := map[string]britive.PermissionLabelValue{}
	byName := map[string]britive.PermissionLabelValue{}
	for _, v := range label.Values {
		byID[v.ID] = v
		byName[v.Value] = v
	}

	seen := map[string]bool{}
	values := make([]PermissionLabelValueModel, 0, len(label.Values))
	for _, ref := range reference {
		v, ok := britive.PermissionLabelValue{}, false
		if !ref.ValueID.IsNull() && !ref.ValueID.IsUnknown() {
			v, ok = byID[ref.ValueID.ValueString()]
		}
		if !ok {
			v, ok = byName[ref.Name.ValueString()]
		}
		if !ok || seen[v.ID] {
			continue
		}
		seen[v.ID] = true
		values = append(values, PermissionLabelValueModel{
			ValueID:     types.StringValue(v.ID),
			Name:        types.StringValue(v.Value),
			Description: keepEmptyString(v.Description, ref.Description),
		})
	}
	for _, v := range label.Values {
		if !seen[v.ID] {
			values = append(values, PermissionLabelValueModel{
				ValueID:     types.StringValue(v.ID),
				Name:        types.StringValue(v.Value),
				Description: optionalString(v.Description),
			})
		}
	}
	state.Values = values
}

// keepEmptyString maps an empty API string to null, unless the reference value is "" (the
// user wrote description = ""), in which case "" is kept so it doesn't show as a diff.
func keepEmptyString(api string, reference types.String) types.String {
	if api == "" && !reference.IsNull() && !reference.IsUnknown() && reference.ValueString() == "" {
		return types.StringValue("")
	}
	return optionalString(api)
}

func parsePermissionLabelID(id string) string {
	return strings.TrimPrefix(id, permissionLabelIDPrefix)
}
