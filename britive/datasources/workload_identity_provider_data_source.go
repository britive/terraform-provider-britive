package datasources

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strconv"

	"github.com/britive/terraform-provider-britive/britive-client-go"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ datasource.DataSource              = &WorkloadIdentityProviderDataSource{}
	_ datasource.DataSourceWithConfigure = &WorkloadIdentityProviderDataSource{}
)

func NewWorkloadIdentityProviderDataSource() datasource.DataSource {
	return &WorkloadIdentityProviderDataSource{}
}

// WorkloadIdentityProviderDataSource reads a workload identity provider (OIDC or AWS) by exact
// name. Its ID is used in the federated block of britive_service_identity. These providers are
// separate from the sign-in identity providers read by britive_identity_provider.
type WorkloadIdentityProviderDataSource struct {
	client *britive.Client
}

type WorkloadIdentityProviderDataSourceModel struct {
	ID               types.String                                    `tfsdk:"id"`
	Name             types.String                                    `tfsdk:"name"`
	IdpType          types.String                                    `tfsdk:"idp_type"`
	Description      types.String                                    `tfsdk:"description"`
	ValidationWindow types.Int64                                     `tfsdk:"validation_window"`
	MaxDuration      types.Int64                                     `tfsdk:"max_duration"`
	AttributesMap    []WorkloadIdentityProviderAttributeMapDataModel `tfsdk:"attributes_map"`
}

type WorkloadIdentityProviderAttributeMapDataModel struct {
	IdpAttr   types.String `tfsdk:"idp_attr"`
	UserAttr  types.String `tfsdk:"user_attr"`
	MatchType types.String `tfsdk:"match_type"`
}

func (d *WorkloadIdentityProviderDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_workload_identity_provider"
}

func (d *WorkloadIdentityProviderDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Retrieves an existing workload identity provider (OIDC or AWS) by exact name, for use in the federated block of britive_service_identity.",
		Attributes: map[string]schema.Attribute{
			"name": schema.StringAttribute{
				Required:    true,
				Description: "The workload identity provider name.",
				Validators:  []validator.String{stringvalidator.LengthAtLeast(1)},
			},
			"id":                schema.StringAttribute{Computed: true, Description: "The workload identity provider ID."},
			"idp_type":          schema.StringAttribute{Computed: true, Description: "The provider type, for example AWS or OIDC."},
			"description":       schema.StringAttribute{Computed: true, Description: "The description."},
			"validation_window": schema.Int64Attribute{Computed: true, Description: "Time in seconds during which Britive accepts a workload token after it is issued."},
			"max_duration":      schema.Int64Attribute{Computed: true, Description: "Maximum token duration in hours, as shown in the Britive UI. Note: token_duration of britive_service_identity is in seconds."},
			"attributes_map": schema.ListNestedAttribute{
				Computed:    true,
				Description: "Attributes the provider can match on.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"idp_attr":   schema.StringAttribute{Computed: true, Description: "Attribute name in the workload token, for example UserId."},
						"user_attr":  schema.StringAttribute{Computed: true, Description: "The Britive identity attribute ID it maps to."},
						"match_type": schema.StringAttribute{Computed: true, Description: "How values are matched, for example EXACT."},
					},
				},
			},
		},
	}
}

func (d *WorkloadIdentityProviderDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	client, ok := req.ProviderData.(*britive.Client)
	if !ok {
		resp.Diagnostics.AddError("Unexpected Data Source Configure Type",
			fmt.Sprintf("Expected *britive.Client, got: %T", req.ProviderData))
		return
	}
	d.client = client
}

func (d *WorkloadIdentityProviderDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config WorkloadIdentityProviderDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	name := config.Name.ValueString()
	log.Printf("[INFO] Reading workload identity provider: %s", name)
	provider, err := d.client.GetWorkloadIdentityProviderByName(name)
	if err != nil {
		if errors.Is(err, britive.ErrNotFound) {
			resp.Diagnostics.AddError("Workload identity provider not found", fmt.Sprintf("No workload identity provider is named %q.", name))
			return
		}
		resp.Diagnostics.AddError("Failed to read workload identity provider", err.Error())
		return
	}

	state := WorkloadIdentityProviderDataSourceModel{
		ID:               types.StringValue(strconv.FormatInt(provider.ID, 10)),
		Name:             types.StringValue(provider.Name),
		IdpType:          types.StringValue(provider.IdpType),
		Description:      types.StringValue(provider.Description),
		ValidationWindow: types.Int64Value(provider.ValidationWindow),
		MaxDuration:      types.Int64Value(provider.MaxDuration),
		AttributesMap:    []WorkloadIdentityProviderAttributeMapDataModel{},
	}
	for _, m := range provider.AttributesMap {
		state.AttributesMap = append(state.AttributesMap, WorkloadIdentityProviderAttributeMapDataModel{
			IdpAttr:   types.StringValue(m.IdpAttr),
			UserAttr:  types.StringValue(m.UserAttr),
			MatchType: types.StringValue(m.MatchType),
		})
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}
