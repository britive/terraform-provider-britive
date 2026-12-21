package resources

import (
	"strings"
	"testing"

	"github.com/britive/terraform-provider-britive/britive-client-go"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func entity(id, name string) ServiceIdentityEntityModel {
	e := ServiceIdentityEntityModel{ID: types.StringNull(), Name: types.StringNull()}
	if id != "" {
		e.ID = types.StringValue(id)
	}
	if name != "" {
		e.Name = types.StringValue(name)
	}
	return e
}

func rel(id, name string) britive.ServiceIdentityRelationship {
	return britive.ServiceIdentityRelationship{RelatedEntityID: id, RelatedEntityName: name, RelatedEntityType: "User"}
}

func TestMatchServiceIdentityEntities(t *testing.T) {
	current := []britive.ServiceIdentityRelationship{rel("u1", "alice"), rel("u2", "bob"), rel("u3", "carol")}

	t.Run("keeps the form of each prior entry and adds unmatched ones by id", func(t *testing.T) {
		got, problems := matchServiceIdentityEntities("owner_user", []ServiceIdentityEntityModel{
			entity("", "ALICE"), entity("u2", ""), entity("u3", "carol"),
		}, append(current, rel("u4", "dave")))
		if len(problems) != 0 {
			t.Fatalf("unexpected problems: %v", problems)
		}
		want := []ServiceIdentityEntityModel{entity("", "ALICE"), entity("u2", ""), entity("u3", "carol"), entity("u4", "")}
		if len(got) != len(want) {
			t.Fatalf("got %d entries, want %d", len(got), len(want))
		}
		for i := range want {
			if !got[i].ID.Equal(want[i].ID) || !got[i].Name.Equal(want[i].Name) {
				t.Errorf("entry %d: got %v, want %v", i, got[i], want[i])
			}
		}
	})

	t.Run("reports a missing entry and a name that does not match the id", func(t *testing.T) {
		got, problems := matchServiceIdentityEntities("owner_user", []ServiceIdentityEntityModel{
			entity("", "zoe"), entity("u2", "not-bob"),
		}, current[:2])
		if len(problems) != 2 {
			t.Fatalf("got %d problems, want 2: %v", len(problems), problems)
		}
		if !strings.Contains(problems[1], "does not match the id") {
			t.Errorf("unexpected problem: %s", problems[1])
		}
		// The mismatched entry takes Britive's name so the plan shows the difference.
		if got[0].Name.ValueString() != "bob" {
			t.Errorf("got name %q, want bob", got[0].Name.ValueString())
		}
	})

	t.Run("the same user twice matches only once", func(t *testing.T) {
		_, problems := matchServiceIdentityEntities("owner_user", []ServiceIdentityEntityModel{
			entity("", "alice"), entity("u1", ""),
		}, current[:1])
		if len(problems) != 1 {
			t.Fatalf("got %d problems, want 1: %v", len(problems), problems)
		}
	})
}

func TestWithServiceIdentityMappingValues(t *testing.T) {
	request := britive.ServiceIdentityUpdateRequest{Attributes: []britive.ServiceIdentityAttribute{{AttributeID: "a", AttributeValue: "x"}}}
	if got := withServiceIdentityMappingValues(request, nil); len(got.Attributes) != 1 {
		t.Fatalf("without federated settings the request must not change, got %v", got.Attributes)
	}
	got := withServiceIdentityMappingValues(request, &britive.ServiceIdentityFederatedRequest{
		MappingAttributes: []britive.ServiceIdentityMappingAttribute{{AttrID: "m", Values: []string{"1", "2"}}},
	})
	if len(got.Attributes) != 3 {
		t.Fatalf("got %d attributes, want 3: %v", len(got.Attributes), got.Attributes)
	}
	if len(request.Attributes) != 1 {
		t.Fatal("the original request must not be modified")
	}
}

func testLookup() *serviceIdentityAttributeLookup {
	attributes := []britive.UserAttribute{
		{ID: "single", Name: "Manager Id", IdentityTypes: []string{"ServiceIdentity"}},
		{ID: "multi", Name: "UserId", MultiValued: true, IdentityTypes: []string{"ServiceIdentity"}},
		{ID: "user", Name: "Native", IdentityTypes: []string{"User"}},
		{ID: "legacy", Name: "Legacy"}, // no identityTypes returned: not checked
	}
	l := &serviceIdentityAttributeLookup{loaded: true, providersLoaded: true,
		byName: map[string]britive.UserAttribute{}, byID: map[string]britive.UserAttribute{},
		providers: []britive.WorkloadIdentityProvider{
			{ID: 16, Name: "Doc-OIDC", AttributesMap: []britive.WorkloadIdentityProviderAttributeMap{{UserAttr: "multi"}}},
			{ID: 12, Name: "Abhi", AttributesMap: []britive.WorkloadIdentityProviderAttributeMap{{UserAttr: "single"}}},
			{ID: 1, Name: "Empty"},
		}}
	for _, a := range attributes {
		l.byName[a.Name] = a
		l.byID[a.ID] = a
	}
	return l
}

func attrs(pairs ...string) []britive.ServiceIdentityAttribute {
	var out []britive.ServiceIdentityAttribute
	for i := 0; i < len(pairs); i += 2 {
		out = append(out, britive.ServiceIdentityAttribute{AttributeID: pairs[i], AttributeValue: pairs[i+1]})
	}
	return out
}

func federated(idp int64, mappings ...britive.ServiceIdentityMappingAttribute) *britive.ServiceIdentityFederatedRequest {
	return &britive.ServiceIdentityFederatedRequest{IdpID: idp, TokenDuration: 300, MappingAttributes: mappings}
}

func mapping(id string, values ...string) britive.ServiceIdentityMappingAttribute {
	return britive.ServiceIdentityMappingAttribute{AttrID: id, Values: values}
}

func TestServiceIdentityValidate(t *testing.T) {
	cases := []struct {
		name      string
		update    []britive.ServiceIdentityAttribute
		federated *britive.ServiceIdentityFederatedRequest
		want      []string // substrings of the expected errors; none means valid
	}{
		{name: "valid static", update: attrs("single", "a", "multi", "1", "multi", "2", "legacy", "x")},
		{name: "attribute for users only", update: attrs("user", "a"), want: []string{`"Native" can be used by User identities only`}},
		{name: "single-valued twice is left to Britive", update: attrs("single", "a", "single", "b")},
		{name: "valid federated", update: attrs("single", "a"), federated: federated(16, mapping("multi", "u1", "u2"))},
		{name: "unknown provider", federated: federated(999, mapping("multi", "u1")), want: []string{"No workload identity provider has the ID 999", "Doc-OIDC (16)"}},
		{name: "not mapped and mapped missing", federated: federated(16, mapping("single", "x")),
			want: []string{`does not map attribute "Manager Id". It maps: "UserId"`, `maps attribute "UserId", so federated needs`}},
		{name: "provider with no mappings", federated: federated(1, mapping("multi", "u1")), want: []string{"It maps: no attributes"}},
		{name: "single-valued mapping twice", federated: federated(12, mapping("single", "a", "b")), want: []string{`"Manager Id" is single-valued but mapping_attribute gives it 2 values`}},
		{name: "set twice", update: attrs("multi", "u1"), federated: federated(16, mapping("multi", "u1")), want: []string{`"UserId" is set in an attribute block and in federated.mapping_attribute`}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var diags diag.Diagnostics
			testLookup().validate(britive.ServiceIdentityUpdateRequest{Attributes: c.update}, c.federated, &diags)
			var details []string
			for _, d := range diags.Errors() {
				details = append(details, d.Detail())
			}
			all := strings.Join(details, "\n")
			if len(c.want) == 0 && len(details) > 0 {
				t.Fatalf("expected no errors, got:\n%s", all)
			}
			if len(c.want) > 0 && len(details) == 0 {
				t.Fatalf("expected errors %q, got none", c.want)
			}
			for _, w := range c.want {
				if !strings.Contains(all, w) {
					t.Errorf("missing %q in:\n%s", w, all)
				}
			}
		})
	}
}

func TestServiceIdentityAttributeNameIsCaseSensitive(t *testing.T) {
	var diags diag.Diagnostics
	l := testLookup()
	if id := l.idFor("Manager Id", &diags); id != "single" || diags.HasError() {
		t.Fatalf("exact name: got %q, %v", id, diags)
	}
	if id := l.idFor("manager id", &diags); id != "" || !diags.HasError() || !strings.Contains(diags.Errors()[0].Detail(), `Did you mean "Manager Id"`) {
		t.Fatalf("other case: got %q, %v", id, diags)
	}
}

func TestServiceIdentityOptionalString(t *testing.T) {
	for _, tc := range []struct {
		name  string
		value string
		prior types.String
		want  types.String
	}{
		{"unset stays null", "", types.StringNull(), types.StringNull()},
		{"unset while unknown", "", types.StringUnknown(), types.StringNull()},
		{"explicit empty kept", "", types.StringValue(""), types.StringValue("")},
		{"cleared outside Terraform reads as null", "", types.StringValue("old"), types.StringNull()},
		{"value read", "new", types.StringNull(), types.StringValue("new")},
		{"value replaces empty", "new", types.StringValue(""), types.StringValue("new")},
	} {
		if got := serviceIdentityOptionalString(tc.value, tc.prior); !got.Equal(tc.want) {
			t.Errorf("%s: serviceIdentityOptionalString(%q, %s) = %s, want %s", tc.name, tc.value, tc.prior, got, tc.want)
		}
	}
}

func TestServiceIdentityRequireFederated(t *testing.T) {
	block := types.ObjectValueMust(serviceIdentityFederatedObjectType.AttrTypes, map[string]attr.Value{
		"identity_provider_id": types.StringValue("16"),
		"token_duration":       types.Int64Value(300),
		"mapping_attribute":    types.SetValueMust(serviceIdentityMappingAttributeObjectType, []attr.Value{}),
	})
	cases := []struct {
		name    string
		list    types.List
		wantErr bool
	}{
		{"no block", types.ListValueMust(serviceIdentityFederatedObjectType, []attr.Value{}), true},
		{"null", types.ListNull(serviceIdentityFederatedObjectType), true},
		{"unknown (dynamic block)", types.ListUnknown(serviceIdentityFederatedObjectType), false},
		{"one block", types.ListValueMust(serviceIdentityFederatedObjectType, []attr.Value{block}), false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var diags diag.Diagnostics
			serviceIdentityRequireFederated(c.list, &diags)
			if diags.HasError() != c.wantErr {
				t.Fatalf("HasError() = %t, want %t: %v", diags.HasError(), c.wantErr, diags)
			}
			if c.wantErr && !strings.Contains(diags.Errors()[0].Detail(), "Static service identities") {
				t.Errorf("unexpected detail: %s", diags.Errors()[0].Detail())
			}
		})
	}
}

func TestWithServiceIdentityAttributeRowIDs(t *testing.T) {
	id := func(n int64) *int64 { return &n }
	stored := []britive.ServiceIdentityAttribute{
		{ID: id(1), AttributeID: "sub", AttributeValue: "repo:x/.*"},
		{ID: id(2), AttributeID: "multi", AttributeValue: "v"},
		{ID: id(3), AttributeID: "multi", AttributeValue: "v"},
		{AttributeID: "noid", AttributeValue: "n"},
	}
	got := withServiceIdentityAttributeRowIDs([]britive.ServiceIdentityAttribute{
		{AttributeID: "sub", AttributeValue: "repo:x/.*"},
		{AttributeID: "multi", AttributeValue: "v"},
		{AttributeID: "multi", AttributeValue: "v"},
		{AttributeID: "multi", AttributeValue: "v"},
		{AttributeID: "sub", AttributeValue: "repo:y/.*"},
		{AttributeID: "noid", AttributeValue: "n"},
		{ID: id(9), AttributeID: "dept", AttributeValue: "qa"},
	}, stored)
	want := []*int64{id(1), id(2), id(3), nil, nil, nil, nil}
	for i, a := range got {
		switch {
		case want[i] == nil && a.ID != nil:
			t.Errorf("attribute %d (%s=%s): got row ID %d, want none", i, a.AttributeID, a.AttributeValue, *a.ID)
		case want[i] != nil && (a.ID == nil || *a.ID != *want[i]):
			t.Errorf("attribute %d (%s=%s): got row ID %v, want %d", i, a.AttributeID, a.AttributeValue, a.ID, *want[i])
		}
	}
}
