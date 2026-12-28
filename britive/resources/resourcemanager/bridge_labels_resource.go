package resourcemanager

import (
	"context"
	"errors"
	"fmt"
	"log"

	"github.com/britive/terraform-provider-britive/britive-client-go"
	"github.com/britive/terraform-provider-britive/britive/helpers/bridge"
	"github.com/britive/terraform-provider-britive/britive/helpers/brokerpool"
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
	_ resource.Resource                   = &BridgeLabelsResource{}
	_ resource.ResourceWithConfigure      = &BridgeLabelsResource{}
	_ resource.ResourceWithImportState    = &BridgeLabelsResource{}
	_ resource.ResourceWithValidateConfig = &BridgeLabelsResource{}
)

// BridgeLabelsResource manages every resource label of a Bridge. The labels decide which
// resources the Bridge serves. It mirrors BrokerPoolLabelsResource: the API returns all of a
// Bridge's labels in one call, so one resource per Bridge holds them all, and label keys that
// are not configured are removed.
type BridgeLabelsResource struct {
	client *britive.Client
}

// BridgeLabelsResourceModel describes the resource data model.
type BridgeLabelsResourceModel struct {
	ID       types.String `tfsdk:"id"`
	BridgeID types.String `tfsdk:"bridge_id"`
	// A types.Set, not a plain Go slice, for the same reason as
	// ScheduleScanResourceModel.ResourceLabels: a dynamic "resource_labels" block inside a
	// for_each resource is unknown as a whole during validate/plan, which a slice can't hold.
	// Elements are ResourceLabelModel; convert with resourceLabelsFromSet/resourceLabelsToSet.
	ResourceLabels types.Set `tfsdk:"resource_labels"`
}

// NewBridgeLabelsResource is a helper function to simplify the provider implementation.
func NewBridgeLabelsResource() resource.Resource {
	return &BridgeLabelsResource{}
}

// Metadata returns the resource type name.
func (r *BridgeLabelsResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_resource_manager_bridge_labels"
}

// Schema defines the schema for the resource.
func (r *BridgeLabelsResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages all resource labels of a Britive resource manager Bridge. The labels decide which resources use the Bridge. Label keys that are not configured are removed.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "The identifier of the Bridge's labels, in the form resource-manager/bridges/{bridge_id}/labels.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"bridge_id": schema.StringAttribute{
				Description: "The ID of the Bridge: the bare ID or the resource's id (resource-manager/bridges/{bridge_id}). Changing to another Bridge creates a new resource.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					requiresReplaceIfOtherParent(),
				},
			},
		},
		Blocks: map[string]schema.Block{
			"resource_labels": schema.SetNestedBlock{
				Description: "Labels assigned to the Bridge. One block per label key; at least one block is required.",
				NestedObject: schema.NestedBlockObject{
					Attributes: map[string]schema.Attribute{
						"label_key": schema.StringAttribute{
							Required:    true,
							Description: "The label key: the name of an existing resource label. Only letters, numbers, underscore and hyphen. Each key can appear in only one block.",
							Validators: []validator.String{
								stringvalidator.RegexMatches(brokerpool.NamePattern, "must contain only letters, numbers, underscore and hyphen"),
							},
						},
						"values": schema.SetAttribute{
							Required:    true,
							ElementType: types.StringType,
							Description: "The label values: values of that resource label. Can be empty.",
						},
					},
				},
			},
		},
	}
}

// Configure adds the provider configured client to the resource.
func (r *BridgeLabelsResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

// ValidateConfig requires at least one resource_labels block and rejects two blocks with the
// same label_key. Only the resource_labels attribute is decoded, and only once it is known, so
// a dynamic block that is still unknown at validate time never fails here.
func (r *BridgeLabelsResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var labelsSet types.Set
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("resource_labels"), &labelsSet)...)
	if resp.Diagnostics.HasError() || labelsSet.IsUnknown() {
		return
	}
	if labelsSet.IsNull() || len(labelsSet.Elements()) == 0 {
		resp.Diagnostics.AddAttributeError(
			path.Root("resource_labels"),
			"Missing resource_labels Block",
			"At least one resource_labels block is required. To remove all labels from the Bridge, remove this resource.",
		)
		return
	}

	labels := resourceLabelsFromSet(ctx, labelsSet, &resp.Diagnostics)
	seen := make(map[string]bool, len(labels))
	for _, label := range labels {
		if label.LabelKey.IsNull() || label.LabelKey.IsUnknown() {
			continue
		}
		key := label.LabelKey.ValueString()
		if seen[key] {
			resp.Diagnostics.AddAttributeError(
				path.Root("resource_labels"),
				"Duplicate resource_labels Block",
				fmt.Sprintf("label_key %q appears in more than one resource_labels block. Merge their values into a single block.", key),
			)
		}
		seen[key] = true
	}
}

// Create makes the configured label keys match the plan. The Bridge may already have labels
// (for example added in the UI), and Britive rejects a POST for a key that exists, so the
// Bridge's labels are read first: configured keys that already exist are updated, the others
// are added. Keys that are not configured are left alone here; the next refresh reads them and
// the plan shows them being removed. Calls: GET labels, then POST per new key and PUT per
// existing key whose values differ.
func (r *BridgeLabelsResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan BridgeLabelsResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	bridgeID := lastPathSegment(plan.BridgeID.ValueString())
	labels := labelsToMap(ctx, plan.ResourceLabels, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	existing, err := r.client.GetBridgeLabels(bridgeID)
	if err != nil {
		resp.Diagnostics.AddError("Error Reading Bridge Labels", err.Error())
		return
	}
	// Only configured keys go in the "old" side, so syncLabels never deletes a key here.
	current := make(map[string][]string)
	for _, label := range existing {
		if _, configured := labels[label.Key]; configured {
			current[label.Key] = nonNilStrings(label.LabelValues)
		}
	}

	log.Printf("[INFO] Setting %d labels on Bridge %s (%d already exist)", len(labels), bridgeID, len(current))

	if err := r.syncLabels(bridgeID, current, labels); err != nil {
		resp.Diagnostics.AddError("Error Adding Bridge Labels", err.Error())
		return
	}

	plan.ID = types.StringValue(bridge.LabelsCompositeID(bridgeID))

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

// Read refreshes the Terraform state with every label on the Bridge, so keys added outside
// Terraform show up as a diff. Calls: GET labels.
func (r *BridgeLabelsResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state BridgeLabelsResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	bridgeID := lastPathSegment(state.BridgeID.ValueString())
	log.Printf("[INFO] Reading labels of Bridge %s", bridgeID)

	labels, err := r.client.GetBridgeLabels(bridgeID)
	if errors.Is(err, britive.ErrNotFound) {
		log.Printf("[WARN] Bridge %s not found, removing its labels from state", bridgeID)
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Error Reading Bridge Labels", err.Error())
		return
	}

	models := make([]ResourceLabelModel, 0, len(labels))
	for _, label := range labels {
		values, d := types.SetValueFrom(ctx, types.StringType, nonNilStrings(label.LabelValues))
		resp.Diagnostics.Append(d...)
		models = append(models, ResourceLabelModel{
			LabelKey: types.StringValue(label.Key),
			Values:   values,
		})
	}

	// bridge_id keeps the form the user configured (bare or composite ID): overwriting it with
	// the bare ID would show a diff on every plan when the config uses the resource's id.
	state.ID = types.StringValue(bridge.LabelsCompositeID(bridgeID))
	state.ResourceLabels = resourceLabelsToSet(ctx, models, &resp.Diagnostics)

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Update makes the Bridge's labels match the plan. Calls: POST per new key, PUT per key whose
// values changed, DELETE per removed key; unchanged keys make no call.
func (r *BridgeLabelsResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state BridgeLabelsResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	bridgeID := lastPathSegment(state.BridgeID.ValueString())
	oldLabels := labelsToMap(ctx, state.ResourceLabels, &resp.Diagnostics)
	newLabels := labelsToMap(ctx, plan.ResourceLabels, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	log.Printf("[INFO] Updating labels of Bridge %s", bridgeID)

	if err := r.syncLabels(bridgeID, oldLabels, newLabels); err != nil {
		resp.Diagnostics.AddError("Error Updating Bridge Labels", err.Error())
		return
	}

	plan.ID = state.ID

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

// Delete removes every label key in state from the Bridge. Labels that are already gone (for
// example because the Bridge was deleted first) count as deleted. Calls: one DELETE per key.
func (r *BridgeLabelsResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state BridgeLabelsResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	bridgeID := lastPathSegment(state.BridgeID.ValueString())
	labels := labelsToMap(ctx, state.ResourceLabels, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	log.Printf("[INFO] Removing labels from Bridge %s", bridgeID)

	if err := r.syncLabels(bridgeID, labels, map[string][]string{}); err != nil {
		resp.Diagnostics.AddError("Error Removing Bridge Labels", err.Error())
		return
	}
}

// ImportState accepts "resource-manager/bridges/{bridge_id}/labels" or "{bridge_id}". The
// framework calls Read right after, which reads every label of the Bridge.
func (r *BridgeLabelsResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	bridgeID, err := bridge.ParseImportID(req.ID, "labels")
	if err != nil {
		resp.Diagnostics.AddError("Invalid Import ID", err.Error())
		return
	}

	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), bridge.LabelsCompositeID(bridgeID))...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("bridge_id"), bridgeID)...)
}

// syncLabels makes the Bridge's labels go from oldLabels to newLabels: keys no longer wanted
// are removed, new keys are added, and keys whose values changed are replaced, in sorted order.
func (r *BridgeLabelsResource) syncLabels(bridgeID string, oldLabels, newLabels map[string][]string) error {
	for _, key := range sortedKeys(oldLabels) {
		if _, keep := newLabels[key]; !keep {
			if err := r.client.DeleteBridgeLabel(bridgeID, key); err != nil {
				return fmt.Errorf("removing label %q: %w", key, err)
			}
		}
	}
	for _, key := range sortedKeys(newLabels) {
		oldValues, existed := oldLabels[key]
		switch {
		case !existed:
			if err := r.client.CreateBridgeLabel(bridgeID, britive.RemoteBrokerPoolLabel{Key: key, LabelValues: newLabels[key]}); err != nil {
				return fmt.Errorf("adding label %q: %w", key, err)
			}
		case !sameStrings(oldValues, newLabels[key]):
			if err := r.client.UpdateBridgeLabel(bridgeID, key, newLabels[key]); err != nil {
				return fmt.Errorf("updating label %q: %w", key, err)
			}
		}
	}
	return nil
}
