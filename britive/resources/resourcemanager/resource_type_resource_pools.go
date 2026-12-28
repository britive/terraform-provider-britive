package resourcemanager

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"

	"github.com/britive/terraform-provider-britive/britive-client-go"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// ResourcePoolsResource attaches broker pools or Bridges to a Resource Manager resource. In the
// Britive UI both are managed on the resource's Pools tab. A resource uses one kind only:
// Britive rejects a resource with both broker pools and Bridges.
//
// The deprecated ResourceBrokerPoolsResource reuses this implementation for broker pools only;
// bridgeHint is what its errors tell the user to do with a Bridge.
type ResourcePoolsResource struct {
	client     *britive.Client
	bridgeHint string
}

type ResourcePoolsResourceModel struct {
	ID          types.String `tfsdk:"id"`
	ResourceID  types.String `tfsdk:"resource_id"`
	BrokerPools types.Set    `tfsdk:"broker_pools"`
	Bridges     types.Set    `tfsdk:"bridges"`
}

var _ resource.ResourceWithValidateConfig = &ResourcePoolsResource{}

func NewResourcePoolsResource() resource.Resource {
	return &ResourcePoolsResource{bridgeHint: "Put Bridges in `bridges` instead of `broker_pools`."}
}

func (r *ResourcePoolsResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_resource_manager_resource_pools"
}

func (r *ResourcePoolsResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Attaches broker pools or Bridges to a Resource Manager resource. Set exactly one of broker_pools or bridges.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"resource_id": schema.StringAttribute{
				Required:    true,
				Description: "The ID of the Resource Manager resource.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"broker_pools": schema.SetAttribute{
				Optional:    true,
				ElementType: types.StringType,
				Description: "The broker pools to attach to the resource: the broker pool name or ID. Conflicts with bridges.",
			},
			"bridges": schema.SetAttribute{
				Optional:    true,
				ElementType: types.StringType,
				Description: "The Bridges to be associated to the resource: the Bridge ID, the Bridge resource's id (resource-manager/bridges/{bridge_id}) or the Bridge name. Conflicts with broker_pools.",
			},
		},
	}
}

// ValidateConfig requires exactly one non-empty list: Britive rejects a resource that has both
// broker pools and Bridges. Each attribute is read on its own, so an unknown value (for example
// from for_each) skips the check instead of failing it.
func (r *ResourcePoolsResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var pools, bridges types.Set
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("broker_pools"), &pools)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("bridges"), &bridges)...)
	if resp.Diagnostics.HasError() {
		return
	}

	for name, set := range map[string]types.Set{"broker_pools": pools, "bridges": bridges} {
		if !set.IsNull() && !set.IsUnknown() && len(set.Elements()) == 0 {
			resp.Diagnostics.AddAttributeError(path.Root(name), "Empty List",
				fmt.Sprintf("`%s` must hold at least one value. To attach nothing, remove this resource.", name))
		}
	}

	if pools.IsUnknown() || bridges.IsUnknown() {
		return
	}
	switch {
	case !pools.IsNull() && !bridges.IsNull():
		resp.Diagnostics.AddAttributeError(path.Root("bridges"), "Conflicting Attributes",
			"Set either `broker_pools` or `bridges`, not both: a resource cannot be associated with both Bridges and broker pools.")
	case pools.IsNull() && bridges.IsNull():
		resp.Diagnostics.AddError("Missing Attribute", "Set one of `broker_pools` or `bridges`.")
	}
}

func (r *ResourcePoolsResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	client, ok := req.ProviderData.(*britive.Client)
	if !ok {
		resp.Diagnostics.AddError("Unexpected Resource Configure Type", fmt.Sprintf("Expected *britive.Client, got: %T", req.ProviderData))
		return
	}
	r.client = client
}

func (r *ResourcePoolsResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan ResourcePoolsResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	serverAccessResourceID := plan.ResourceID.ValueString()
	plan.ID = types.StringValue(resourcePoolsID(serverAccessResourceID))

	r.attach(ctx, &plan, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *ResourcePoolsResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state ResourcePoolsResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	serverAccessResourceID, err := r.parseUniqueID(state.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Error Parsing Resource ID", err.Error())
		return
	}

	log.Printf("[INFO] Reading broker pools and Bridges for resource %s", serverAccessResourceID)

	state.ResourceID = types.StringValue(serverAccessResourceID)

	serverAccessResourceName, err := r.client.GetResourceName(serverAccessResourceID)
	if errors.Is(err, britive.ErrNotFound) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Error Getting Resource Name", err.Error())
		return
	}

	if notFound := r.readAttached(ctx, serverAccessResourceName, &state, &resp.Diagnostics); notFound {
		resp.State.RemoveResource(ctx)
		return
	}
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Update replaces the attached list in place: one POST swaps broker pools for Bridges (or the
// reverse) in a single step, so the resource is never left without a broker.
func (r *ResourcePoolsResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state ResourcePoolsResourceModel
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

func (r *ResourcePoolsResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state ResourcePoolsResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	serverAccessResourceID, err := r.parseUniqueID(state.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Error Parsing Resource ID", err.Error())
		return
	}

	log.Printf("[INFO] Removing broker pools and Bridges from resource: %s", serverAccessResourceID)

	err = r.client.DeleteBrokerPoolsResource(serverAccessResourceID)
	if err != nil {
		resp.Diagnostics.AddError("Error Removing Broker Pools and Bridges", err.Error())
		return
	}

	log.Printf("[INFO] Broker pools and Bridges removed from the resource %s", serverAccessResourceID)
}

func (r *ResourcePoolsResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resourceName, ok := parseImportResourceName(req.ID, resourcePoolsSuffix)
	if !ok {
		resp.Diagnostics.AddError("Invalid Import ID", fmt.Sprintf("Import ID must be 'resources/{resource_name}/%[1]s' or '{resource_name}/%[1]s', got: %[2]s", resourcePoolsSuffix, req.ID))
		return
	}

	log.Printf("[INFO] Importing broker pools and Bridges for the resource: %s", resourceName)

	state, ok := r.importState(ctx, resourceName, resourcePoolsID, &resp.Diagnostics)
	if !ok {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// importState looks the resource up by name and reads what is attached to it. idFor builds the
// state id from the resource ID.
func (r *ResourcePoolsResource) importState(ctx context.Context, resourceName string, idFor func(string) string, diags *diag.Diagnostics) (ResourcePoolsResourceModel, bool) {
	serverAccessResource, err := r.client.GetServerAccessResourceByName(resourceName)
	if errors.Is(err, britive.ErrNotFound) {
		diags.AddError("Resource Not Found", fmt.Sprintf("Resource %s not found", resourceName))
		return ResourcePoolsResourceModel{}, false
	}
	if err != nil {
		diags.AddError("Error Getting Resource", err.Error())
		return ResourcePoolsResourceModel{}, false
	}

	serverAccessResourceID := serverAccessResource.ResourceID
	state := ResourcePoolsResourceModel{
		ID:          types.StringValue(idFor(serverAccessResourceID)),
		ResourceID:  types.StringValue(serverAccessResourceID),
		BrokerPools: types.SetNull(types.StringType),
		Bridges:     types.SetNull(types.StringType),
	}

	r.readAttached(ctx, resourceName, &state, diags)
	return state, !diags.HasError()
}

// Helper functions

const (
	resourcePoolsSuffix       = "pools"
	resourceBrokerPoolsSuffix = "broker-pools"
)

// resourcePoolsID builds the id of britive_resource_manager_resource_pools.
func resourcePoolsID(resourceID string) string {
	return fmt.Sprintf("resources/%s/%s", resourceID, resourcePoolsSuffix)
}

// parseImportResourceName reads the resource name from "resources/{resource_name}/{suffix}" or
// "{resource_name}/{suffix}".
func parseImportResourceName(id, suffix string) (string, bool) {
	parts := strings.Split(id, "/")
	if len(parts) == 3 && parts[0] == "resources" {
		parts = parts[1:]
	}
	if len(parts) != 2 || parts[1] != suffix || strings.TrimSpace(parts[0]) == "" {
		return "", false
	}
	return parts[0], true
}

// parseUniqueID reads the resource ID from the state id: resources/{resource_id}/{suffix}.
func (r *ResourcePoolsResource) parseUniqueID(id string) (string, error) {
	parts := strings.Split(id, "/")
	if len(parts) < 3 {
		return "", fmt.Errorf("invalid resource ID format: %s (expected 'resources/{resource_id}/%s')", id, resourcePoolsSuffix)
	}
	return parts[1], nil
}

// attach checks the configured broker pools or Bridges, sends them in one POST (which replaces
// whatever was attached) and reads the result back into m.
func (r *ResourcePoolsResource) attach(ctx context.Context, m *ResourcePoolsResourceModel, diags *diag.Diagnostics) {
	serverAccessResourceID := m.ResourceID.ValueString()

	serverAccessResourceName, err := r.client.GetResourceName(serverAccessResourceID)
	if err != nil {
		diags.AddError("Error Getting Resource Name", err.Error())
		return
	}

	values := r.attachValues(ctx, *m, diags)
	if diags.HasError() {
		return
	}

	if err := r.client.AddBrokerPoolsResource(values, serverAccessResourceName); err != nil {
		diags.AddError("Error Attaching Broker Pools or Bridges to Resource", err.Error())
		return
	}

	log.Printf("[INFO] Submitted %#v for the resource: %s", values, serverAccessResourceID)

	r.readAttached(ctx, serverAccessResourceName, m, diags)
}

// attachValues returns the list to POST. Broker pools are sent as written; Bridges are sent by
// ID. Each value is checked first, so a Bridge put in broker_pools (or the reverse) fails with a
// clear error instead of being attached and then missing from the read-back.
func (r *ResourcePoolsResource) attachValues(ctx context.Context, m ResourcePoolsResourceModel, diags *diag.Diagnostics) []string {
	var (
		pools   []britive.RemoteBrokerPool
		bridges []britive.Bridge
		err     error
	)
	listPools := func() []britive.RemoteBrokerPool {
		if pools == nil && err == nil {
			pools, err = r.client.ListBrokerPools("")
		}
		return pools
	}
	listBridges := func() []britive.Bridge {
		if bridges == nil && err == nil {
			bridges, err = r.client.ListBridges("")
		}
		return bridges
	}

	if !m.BrokerPools.IsNull() {
		// Never nil, so an empty list (allowed by the deprecated resource) is sent as [].
		names := []string{}
		diags.Append(m.BrokerPools.ElementsAs(ctx, &names, false)...)
		if diags.HasError() {
			return nil
		}
		for _, name := range names {
			if findBrokerPool(listPools(), name) != nil {
				continue
			}
			if err != nil {
				diags.AddError("Error Listing Broker Pools", err.Error())
				return nil
			}
			if b := findBridge(listBridges(), name); b != nil {
				diags.AddAttributeError(path.Root("broker_pools"), "Bridge in broker_pools",
					fmt.Sprintf("%q is a Bridge, not a broker pool. %s", name, r.bridgeHint))
				continue
			}
			if err != nil {
				diags.AddError("Error Listing Bridges", err.Error())
				return nil
			}
			diags.AddAttributeError(path.Root("broker_pools"), "Broker Pool Not Found", fmt.Sprintf("Broker pool %q was not found.", name))
		}
		return names
	}

	var configured []string
	diags.Append(m.Bridges.ElementsAs(ctx, &configured, false)...)
	if diags.HasError() {
		return nil
	}
	ids := make([]string, 0, len(configured))
	for _, value := range configured {
		if b := findBridge(listBridges(), value); b != nil {
			ids = append(ids, b.BridgeID)
			continue
		}
		if err != nil {
			diags.AddError("Error Listing Bridges", err.Error())
			return nil
		}
		if findBrokerPool(listPools(), value) != nil {
			diags.AddAttributeError(path.Root("bridges"), "Broker Pool in bridges",
				fmt.Sprintf("%q is a broker pool, not a Bridge. Put broker pools in `broker_pools` instead of `bridges`.", value))
			continue
		}
		if err != nil {
			diags.AddError("Error Listing Broker Pools", err.Error())
			return nil
		}
		diags.AddAttributeError(path.Root("bridges"), "Bridge Not Found", fmt.Sprintf("Bridge %q was not found.", value))
	}
	return ids
}

// readAttached reads the broker pools and the Bridges attached to the resource into m. Each item
// keeps the form m already holds for it (name, ID or composite ID), so the state matches the
// configuration. A list that is null in m and empty in Britive stays null; anything attached of
// the kind the configuration does not set shows as a change, which the next apply removes.
// It returns true when the resource no longer exists.
func (r *ResourcePoolsResource) readAttached(ctx context.Context, serverAccessResourceName string, m *ResourcePoolsResourceModel, diags *diag.Diagnostics) bool {
	brokerPools, err := r.client.GetBrokerPoolsResource(serverAccessResourceName)
	if errors.Is(err, britive.ErrNotFound) {
		return true
	}
	if err != nil {
		diags.AddError("Error Reading Broker Pools", err.Error())
		return false
	}

	bridges, err := r.client.GetBridgesResource(serverAccessResourceName)
	if err != nil {
		diags.AddError("Error Reading Bridges", err.Error())
		return false
	}

	log.Printf("[INFO] Received broker pools %#v and Bridges %#v for resource %s", brokerPools, bridges, serverAccessResourceName)

	var priorPools, priorBridges []string
	if !m.BrokerPools.IsNull() && !m.BrokerPools.IsUnknown() {
		diags.Append(m.BrokerPools.ElementsAs(ctx, &priorPools, false)...)
	}
	if !m.Bridges.IsNull() && !m.Bridges.IsUnknown() {
		diags.Append(m.Bridges.ElementsAs(ctx, &priorBridges, false)...)
	}
	if diags.HasError() {
		return false
	}

	poolValues := make([]string, 0, len(*brokerPools))
	for _, pool := range *brokerPools {
		poolValues = append(poolValues, keepConfiguredForm(priorPools, pool.BrokerPoolID, pool.Name, pool.Name))
	}
	bridgeValues := make([]string, 0, len(bridges))
	for _, bridge := range bridges {
		bridgeValues = append(bridgeValues, keepConfiguredForm(priorBridges, bridge.BridgeID, bridge.Name, bridge.BridgeID))
	}

	m.BrokerPools = attachedSet(ctx, poolValues, m.BrokerPools.IsNull(), diags)
	m.Bridges = attachedSet(ctx, bridgeValues, m.Bridges.IsNull(), diags)
	return false
}

// keepConfiguredForm returns the prior value that names the item (by name, ID, or composite ID
// ending in the ID), or def when none does.
func keepConfiguredForm(prior []string, id, name, def string) string {
	for _, p := range prior {
		if p == name || (id != "" && lastPathSegment(p) == id) {
			return p
		}
	}
	return def
}

// attachedSet builds the state value of one list: null when nothing is attached and the list was
// null before, otherwise the attached values.
func attachedSet(ctx context.Context, values []string, wasNull bool, diags *diag.Diagnostics) types.Set {
	if len(values) == 0 && wasNull {
		return types.SetNull(types.StringType)
	}
	set, d := types.SetValueFrom(ctx, types.StringType, values)
	diags.Append(d...)
	return set
}

func findBrokerPool(pools []britive.RemoteBrokerPool, value string) *britive.RemoteBrokerPool {
	for i := range pools {
		if pools[i].Name == value || pools[i].PoolID == value {
			return &pools[i]
		}
	}
	return nil
}

func findBridge(bridges []britive.Bridge, value string) *britive.Bridge {
	id := lastPathSegment(value)
	for i := range bridges {
		if bridges[i].Name == value || bridges[i].BridgeID == id {
			return &bridges[i]
		}
	}
	return nil
}
