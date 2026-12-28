package resourcemanager

import (
	"context"
	"errors"
	"fmt"
	"log"

	"github.com/britive/terraform-provider-britive/britive-client-go"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// resourceBrokerPoolsDeprecation is shown by Terraform wherever the resource is used.
const resourceBrokerPoolsDeprecation = "Use britive_resource_manager_resource_pools instead, which attaches broker pools or Bridges. " +
	"britive_resource_manager_resource_broker_pools will be removed in a future version."

// ResourceBrokerPoolsResource is the deprecated britive_resource_manager_resource_broker_pools:
// it attaches broker pools only. It runs on ResourcePoolsResource with no Bridges, so both
// resources check, attach and read broker pools the same way.
type ResourceBrokerPoolsResource struct {
	pools ResourcePoolsResource
}

type ResourceBrokerPoolsResourceModel struct {
	ID          types.String `tfsdk:"id"`
	ResourceID  types.String `tfsdk:"resource_id"`
	BrokerPools types.Set    `tfsdk:"broker_pools"`
}

func NewResourceBrokerPoolsResource() resource.Resource {
	return &ResourceBrokerPoolsResource{pools: ResourcePoolsResource{
		bridgeHint: "To attach Bridges, use the britive_resource_manager_resource_pools resource with `bridges`.",
	}}
}

func (r *ResourceBrokerPoolsResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_resource_manager_resource_broker_pools"
}

func (r *ResourceBrokerPoolsResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description:        "Manages Britive broker pools associated to a server access resource. Deprecated: use britive_resource_manager_resource_pools.",
		DeprecationMessage: resourceBrokerPoolsDeprecation,
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"resource_id": schema.StringAttribute{
				Required:    true,
				Description: "The id of server access resource",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"broker_pools": schema.SetAttribute{
				Required:    true,
				ElementType: types.StringType,
				Description: "The broker pool names to be associated to the resource",
			},
		},
	}
}

func (r *ResourceBrokerPoolsResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.pools.Configure(ctx, req, resp)
}

func (r *ResourceBrokerPoolsResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan ResourceBrokerPoolsResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	plan.ID = types.StringValue(fmt.Sprintf("resources/%s/%s", plan.ResourceID.ValueString(), resourceBrokerPoolsSuffix))

	r.attach(ctx, &plan, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *ResourceBrokerPoolsResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state ResourceBrokerPoolsResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	serverAccessResourceID, err := r.pools.parseUniqueID(state.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Error Parsing Resource ID", err.Error())
		return
	}

	log.Printf("[INFO] Reading broker pools for resource %s", serverAccessResourceID)

	state.ResourceID = types.StringValue(serverAccessResourceID)

	serverAccessResourceName, err := r.pools.client.GetResourceName(serverAccessResourceID)
	if errors.Is(err, britive.ErrNotFound) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Error Getting Resource Name", err.Error())
		return
	}

	m := state.toPools()
	if notFound := r.pools.readAttached(ctx, serverAccessResourceName, &m, &resp.Diagnostics); notFound {
		resp.State.RemoveResource(ctx)
		return
	}
	if resp.Diagnostics.HasError() {
		return
	}
	state.fromPools(m)

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Update replaces the attached broker pools in place.
func (r *ResourceBrokerPoolsResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state ResourceBrokerPoolsResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	plan.ID = state.ID

	r.attach(ctx, &plan, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *ResourceBrokerPoolsResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state ResourceBrokerPoolsResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	serverAccessResourceID, err := r.pools.parseUniqueID(state.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Error Parsing Resource ID", err.Error())
		return
	}

	log.Printf("[INFO] Deleting broker pools resource: %s", serverAccessResourceID)

	if err := r.pools.client.DeleteBrokerPoolsResource(serverAccessResourceID); err != nil {
		resp.Diagnostics.AddError("Error Deleting Broker Pools", err.Error())
		return
	}

	log.Printf("[INFO] Broker pools removed from the resource %s", serverAccessResourceID)
}

func (r *ResourceBrokerPoolsResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resourceName, ok := parseImportResourceName(req.ID, resourceBrokerPoolsSuffix)
	if !ok {
		resp.Diagnostics.AddError("Invalid Import ID", fmt.Sprintf("Import ID must be 'resources/{resource_name}/%[1]s' or '{resource_name}/%[1]s', got: %[2]s", resourceBrokerPoolsSuffix, req.ID))
		return
	}

	log.Printf("[INFO] Importing broker pools for the resource: %s", resourceName)

	m, ok := r.pools.importState(ctx, resourceName, func(id string) string {
		return fmt.Sprintf("resources/%s/%s", id, resourceBrokerPoolsSuffix)
	}, &resp.Diagnostics)
	if !ok {
		return
	}

	var state ResourceBrokerPoolsResourceModel
	state.fromPools(m)
	if state.BrokerPools.IsNull() {
		// broker_pools is required; a resource with no broker pools imports as an empty set.
		state.BrokerPools = types.SetValueMust(types.StringType, nil)
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// attach sends the configured broker pools and reads the result back into m.
func (r *ResourceBrokerPoolsResource) attach(ctx context.Context, m *ResourceBrokerPoolsResourceModel, diags *diag.Diagnostics) {
	pm := m.toPools()
	r.pools.attach(ctx, &pm, diags)
	if diags.HasError() {
		return
	}
	m.fromPools(pm)
}

// toPools converts to the shared model with no Bridges.
func (m ResourceBrokerPoolsResourceModel) toPools() ResourcePoolsResourceModel {
	return ResourcePoolsResourceModel{
		ID:          m.ID,
		ResourceID:  m.ResourceID,
		BrokerPools: m.BrokerPools,
		Bridges:     types.SetNull(types.StringType),
	}
}

// fromPools copies the shared model back. Bridges attached outside Terraform are not part of
// this resource: broker_pools then shows as empty, and the next apply puts the pools back.
func (m *ResourceBrokerPoolsResourceModel) fromPools(p ResourcePoolsResourceModel) {
	m.ID = p.ID
	m.ResourceID = p.ResourceID
	m.BrokerPools = p.BrokerPools
}
