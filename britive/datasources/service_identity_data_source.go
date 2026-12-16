package datasources

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strconv"
	"strings"

	"github.com/britive/terraform-provider-britive/britive-client-go"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ datasource.DataSource              = &ServiceIdentityDataSource{}
	_ datasource.DataSourceWithConfigure = &ServiceIdentityDataSource{}
)

func NewServiceIdentityDataSource() datasource.DataSource {
	return &ServiceIdentityDataSource{}
}

// ServiceIdentityDataSource reads an existing service identity by exact name or by ID. It returns
// every non-sensitive field; Britive never returns a token value, so none is exposed.
type ServiceIdentityDataSource struct {
	client *britive.Client
}

type ServiceIdentityDataSourceModel struct {
	ID                  types.String                        `tfsdk:"id"`
	Name                types.String                        `tfsdk:"name"`
	ServiceIdentityID   types.String                        `tfsdk:"service_identity_id"`
	Description         types.String                        `tfsdk:"description"`
	BusinessUse         types.String                        `tfsdk:"business_use"`
	Category            types.String                        `tfsdk:"category"`
	Disabled            types.Bool                          `tfsdk:"disabled"`
	ServiceIdentityType types.String                        `tfsdk:"service_identity_type"`
	TokenExpirationDays types.Int64                         `tfsdk:"token_expiration_days"`
	TokenExpiresOn      types.String                        `tfsdk:"token_expires_on"`
	TokenStatus         types.String                        `tfsdk:"token_status"`
	OwnerUsers          []ServiceIdentityEntityDataModel    `tfsdk:"owner_user"`
	OwnerTags           []ServiceIdentityEntityDataModel    `tfsdk:"owner_tag"`
	DelegateUsers       []ServiceIdentityEntityDataModel    `tfsdk:"delegate_user"`
	DelegateTags        []ServiceIdentityEntityDataModel    `tfsdk:"delegate_tag"`
	Attributes          []ServiceIdentityAttributeDataModel `tfsdk:"attribute"`
	Federated           []ServiceIdentityFederatedDataModel `tfsdk:"federated"`
}

type ServiceIdentityEntityDataModel struct {
	ID   types.String `tfsdk:"id"`
	Name types.String `tfsdk:"name"`
}

type ServiceIdentityAttributeDataModel struct {
	Name  types.String `tfsdk:"name"`
	Value types.String `tfsdk:"value"`
}

type ServiceIdentityFederatedDataModel struct {
	IdentityProviderID   types.String                               `tfsdk:"identity_provider_id"`
	IdentityProviderName types.String                               `tfsdk:"identity_provider_name"`
	TokenDuration        types.Int64                                `tfsdk:"token_duration"`
	MappingAttributes    []ServiceIdentityMappingAttributeDataModel `tfsdk:"mapping_attribute"`
}

type ServiceIdentityMappingAttributeDataModel struct {
	Name   types.String   `tfsdk:"name"`
	Values []types.String `tfsdk:"values"`
}

func (d *ServiceIdentityDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_service_identity"
}

func (d *ServiceIdentityDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	entityAttribute := func(description string) schema.SetNestedAttribute {
		return schema.SetNestedAttribute{
			Computed:    true,
			Description: description,
			NestedObject: schema.NestedAttributeObject{
				Attributes: map[string]schema.Attribute{
					"id":   schema.StringAttribute{Computed: true, Description: "The ID."},
					"name": schema.StringAttribute{Computed: true, Description: "The name (username for users)."},
				},
			},
		}
	}
	exactlyOne := stringvalidator.ExactlyOneOf(path.MatchRoot("name"), path.MatchRoot("service_identity_id"))

	resp.Schema = schema.Schema{
		Description: "Retrieves an existing Britive service identity by exact name or by ID. The token value is never returned.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:    true,
				Description: "The service identity ID.",
			},
			"name": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Description: "The service identity name. Set name or service_identity_id.",
				Validators:  []validator.String{stringvalidator.LengthAtLeast(1), exactlyOne},
			},
			"service_identity_id": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Description: "The service identity ID. Set name or service_identity_id.",
				Validators:  []validator.String{stringvalidator.LengthAtLeast(1), exactlyOne},
			},
			"description":           schema.StringAttribute{Computed: true, Description: "The description."},
			"business_use":          schema.StringAttribute{Computed: true, Description: "What the service identity is used for."},
			"category":              schema.StringAttribute{Computed: true, Description: "The category."},
			"disabled":              schema.BoolAttribute{Computed: true, Description: "true if the service identity is disabled."},
			"service_identity_type": schema.StringAttribute{Computed: true, Description: "Static or Federated."},
			"token_expiration_days": schema.Int64Attribute{Computed: true, Description: "Static only. Token validity in days. Empty if no token exists."},
			"token_expires_on":      schema.StringAttribute{Computed: true, Description: "Static only. Token expiry date and time. Empty if no token exists."},
			"token_status":          schema.StringAttribute{Computed: true, Description: "Static only. Active or Inactive. Empty if no token exists."},
			"owner_user":            entityAttribute("Users that own the service identity."),
			"owner_tag":             entityAttribute("Tags that own the service identity."),
			"delegate_user":         entityAttribute("On Behalf Of users."),
			"delegate_tag":          entityAttribute("On Behalf Of tags."),
			"attribute": schema.SetNestedAttribute{
				Computed:    true,
				Description: "Custom attributes, one entry per value.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"name":  schema.StringAttribute{Computed: true, Description: "The attribute name."},
						"value": schema.StringAttribute{Computed: true, Description: "The attribute value."},
					},
				},
			},
			"federated": schema.ListNestedAttribute{
				Computed:    true,
				Description: "Federated settings. Empty for a Static service identity.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"identity_provider_id":   schema.StringAttribute{Computed: true, Description: "The workload identity provider ID."},
						"identity_provider_name": schema.StringAttribute{Computed: true, Description: "The workload identity provider name."},
						"token_duration":         schema.Int64Attribute{Computed: true, Description: "Token validity in seconds."},
						"mapping_attribute": schema.SetNestedAttribute{
							Computed:    true,
							Description: "Attributes used to match the workload token.",
							NestedObject: schema.NestedAttributeObject{
								Attributes: map[string]schema.Attribute{
									"name":   schema.StringAttribute{Computed: true, Description: "The attribute name."},
									"values": schema.SetAttribute{Computed: true, ElementType: types.StringType, Description: "Values the workload token must match."},
								},
							},
						},
					},
				},
			},
		},
	}
}

func (d *ServiceIdentityDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

func (d *ServiceIdentityDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config ServiceIdentityDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := config.ServiceIdentityID.ValueString()
	if !config.Name.IsNull() && !config.Name.IsUnknown() {
		name := config.Name.ValueString()
		matches, others, err := d.client.FindServiceIdentitiesByName(name)
		if err != nil {
			resp.Diagnostics.AddError("Failed to search service identities", err.Error())
			return
		}
		switch len(matches) {
		case 0:
			detail := fmt.Sprintf("No service identity is named %q.", name)
			if len(others) == 1 {
				detail += fmt.Sprintf(" Did you mean %q? Names are case-sensitive.", others[0].Name)
			}
			resp.Diagnostics.AddError("Service identity not found", detail)
			return
		case 1:
			id = matches[0].UserID
		default:
			resp.Diagnostics.AddError("Service identity name is not unique",
				fmt.Sprintf("%d service identities are named %q. Use service_identity_id instead.", len(matches), name))
			return
		}
	}

	log.Printf("[INFO] Reading service identity: %s", id)
	si, err := d.client.GetServiceIdentity(id)
	if err != nil {
		if errors.Is(err, britive.ErrNotFound) {
			resp.Diagnostics.AddError("Service identity not found", fmt.Sprintf("No service identity has the ID %q.", id))
			return
		}
		resp.Diagnostics.AddError("Failed to read service identity", err.Error())
		return
	}

	state := ServiceIdentityDataSourceModel{
		ID:                  types.StringValue(si.UserID),
		Name:                types.StringValue(si.Name),
		ServiceIdentityID:   types.StringValue(si.UserID),
		Description:         types.StringValue(si.Description),
		BusinessUse:         types.StringValue(si.BusinessUse),
		Category:            types.StringValue(si.Category),
		Disabled:            types.BoolValue(strings.EqualFold(si.Status, "inactive")),
		TokenExpirationDays: types.Int64Null(),
		TokenExpiresOn:      types.StringNull(),
		TokenStatus:         types.StringNull(),
		OwnerUsers:          []ServiceIdentityEntityDataModel{},
		OwnerTags:           []ServiceIdentityEntityDataModel{},
		DelegateUsers:       []ServiceIdentityEntityDataModel{},
		DelegateTags:        []ServiceIdentityEntityDataModel{},
		Attributes:          []ServiceIdentityAttributeDataModel{},
		Federated:           []ServiceIdentityFederatedDataModel{},
	}

	serviceIdentityType := si.ServiceIdentityType
	if serviceIdentityType == "" {
		serviceIdentityType = britive.ServiceIdentityTypeStatic
	}
	state.ServiceIdentityType = types.StringValue(serviceIdentityType)

	if serviceIdentityType != britive.ServiceIdentityTypeFederated {
		token, err := d.client.GetServiceIdentityToken(si.UserID)
		switch {
		case err == nil:
			if token.TokenExpirationDays > 0 {
				state.TokenExpirationDays = types.Int64Value(token.TokenExpirationDays)
			}
			if token.ExpiresOn != "" {
				state.TokenExpiresOn = types.StringValue(token.ExpiresOn)
			}
			if token.Status != "" {
				state.TokenStatus = types.StringValue(token.Status)
			}
		case errors.Is(err, britive.ErrNotFound):
		default:
			log.Printf("[WARN] Could not read token details of service identity %s: %v", si.UserID, err)
		}
	}

	// For a Federated identity Britive also lists the mapping values as identity attributes; they
	// are returned under federated.mapping_attribute only.
	mappingValues := map[string]map[string]bool{}
	var attributeNames map[string]string
	loadNames := func() bool {
		if attributeNames != nil {
			return true
		}
		names, err := d.attributeNames()
		if err != nil {
			resp.Diagnostics.AddError("Failed to read identity attributes", err.Error())
			return false
		}
		attributeNames = names
		return true
	}
	if serviceIdentityType == britive.ServiceIdentityTypeFederated {
		federated, err := d.client.GetServiceIdentityFederated(si.UserID)
		switch {
		case err == nil:
			if !loadNames() {
				return
			}
			block := ServiceIdentityFederatedDataModel{
				IdentityProviderID:   types.StringNull(),
				IdentityProviderName: types.StringNull(),
				TokenDuration:        types.Int64Value(federated.TokenDuration),
				MappingAttributes:    []ServiceIdentityMappingAttributeDataModel{},
			}
			if federated.Idp != nil {
				block.IdentityProviderID = types.StringValue(strconv.FormatInt(federated.Idp.ID, 10))
				block.IdentityProviderName = types.StringValue(federated.Idp.Name)
			}
			for _, m := range federated.MappingAttributes {
				if mappingValues[m.AttrID] == nil {
					mappingValues[m.AttrID] = map[string]bool{}
				}
				values := []types.String{}
				for _, v := range m.Values {
					if v == "" {
						continue
					}
					mappingValues[m.AttrID][v] = true
					values = append(values, types.StringValue(v))
				}
				name := attributeNames[m.AttrID]
				if name == "" {
					name = m.AttrID
				}
				block.MappingAttributes = append(block.MappingAttributes, ServiceIdentityMappingAttributeDataModel{
					Name:   types.StringValue(name),
					Values: values,
				})
			}
			state.Federated = append(state.Federated, block)
		case errors.Is(err, britive.ErrNotFound):
		default:
			resp.Diagnostics.AddError("Failed to read federated settings of service identity", err.Error())
			return
		}
	}

	for _, a := range si.Attributes {
		if mappingValues[a.AttributeID][a.AttributeValue] {
			continue
		}
		name := a.AttributeName
		if name == "" {
			if !loadNames() {
				return
			}
			if name = attributeNames[a.AttributeID]; name == "" {
				name = a.AttributeID
			}
		}
		state.Attributes = append(state.Attributes, ServiceIdentityAttributeDataModel{
			Name:  types.StringValue(name),
			Value: types.StringValue(a.AttributeValue),
		})
	}

	if si.Relationships != nil {
		state.OwnerUsers, state.OwnerTags = splitServiceIdentityEntities(si.Relationships.Owners)
		state.DelegateUsers, state.DelegateTags = splitServiceIdentityEntities(si.Relationships.Delegates)
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (d *ServiceIdentityDataSource) attributeNames() (map[string]string, error) {
	attributes, err := d.client.GetUserAttributes()
	if err != nil {
		return nil, err
	}
	names := make(map[string]string, len(attributes))
	for _, a := range attributes {
		names[a.ID] = a.Name
	}
	return names, nil
}

func splitServiceIdentityEntities(relationships []britive.ServiceIdentityRelationship) (users, tags []ServiceIdentityEntityDataModel) {
	users = []ServiceIdentityEntityDataModel{}
	tags = []ServiceIdentityEntityDataModel{}
	for _, rel := range relationships {
		entity := ServiceIdentityEntityDataModel{
			ID:   types.StringValue(rel.RelatedEntityID),
			Name: types.StringValue(rel.RelatedEntityName),
		}
		if strings.EqualFold(rel.RelatedEntityType, "Tag") {
			tags = append(tags, entity)
		} else {
			users = append(users, entity)
		}
	}
	return users, tags
}
