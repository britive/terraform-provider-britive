package resources

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/britive/terraform-provider-britive/britive-client-go"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// Responses captured from the Britive API (Policy_inheritance_bira_11.har).
const harPolicyAllControls = `{
  "id" : "h4045w1ontom8rp1p6oy", "name" : "YS_security_policy 1", "description" : "desc",
  "status" : "Enabled", "priority" : null,
  "condition" : [ {"name" : "YS_Permission_label 11", "values" : [ "val2", "val4" ]},
                  {"name" : "BDLabel", "values" : [ "Group1", "Group3", "Group2" ]} ],
  "controls" : {
    "ipAddress" : "164.128.1.3",
    "timeOfAccess" : {"daysSchedule" : {"days" : [ "TUESDAY", "MONDAY" ], "toTime" : "23:00:00", "fromTime" : "05:00:00", "timezone" : "Etc/GMT+12"}},
    "stepUpCondition" : {"factor" : "TOTP", "alwaysPrompt" : false, "enforceFactor" : false, "forRegistration" : false},
    "profileTimeoutMinutes" : 60
  }
}`

const harPolicyEmptyControls = `{
  "id" : "p2", "name" : "p", "description" : null, "status" : "Draft", "priority" : 1,
  "condition" : [ {"name" : "sw", "values" : [ "sw" ]} ],
  "controls" : {"ipAddress" : null, "timeOfAccess" : { }, "stepUpCondition" : { }, "profileTimeoutMinutes" : null}
}`

func decodePolicy(t *testing.T, raw string) *britive.SecurityPolicy {
	t.Helper()
	var p britive.SecurityPolicy
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return &p
}

func TestSecurityPolicyMapKeepsEquivalentControlsText(t *testing.T) {
	ctx := context.Background()
	// Configured with different key order, spaces in nothing relevant, days in another order.
	configured := `{"profileTimeoutMinutes":60,"stepUpCondition":{"factor":"TOTP"},"ipAddress":"164.128.1.3",
	  "timeOfAccess":{"daysSchedule":{"fromTime":"05:00:00","toTime":"23:00:00","timezone":"Etc/GMT+12","days":["MONDAY","TUESDAY"]}}}`
	state := ApplicationSecurityPolicyResourceModel{Controls: types.StringValue(configured)}
	if d := mapSecurityPolicyToState(ctx, "app1", decodePolicy(t, harPolicyAllControls), &state); d.HasError() {
		t.Fatalf("map: %v", d)
	}
	if state.Controls.ValueString() != configured {
		t.Errorf("equivalent controls must keep the configured text, got %s", state.Controls.ValueString())
	}
	if state.ID.ValueString() != "apps/app1/security-policies/h4045w1ontom8rp1p6oy" || state.Status.ValueString() != "Enabled" {
		t.Errorf("id/status = %v %v", state.ID, state.Status)
	}
	if len(state.Condition) != 2 {
		t.Errorf("condition = %+v", state.Condition)
	}

	// A real difference replaces the text with the API's normalized JSON.
	state.Controls = types.StringValue(`{"profileTimeoutMinutes":30}`)
	mapSecurityPolicyToState(ctx, "app1", decodePolicy(t, harPolicyAllControls), &state)
	want := `{"ipAddress":"164.128.1.3","timeOfAccess":{"daysSchedule":{"fromTime":"05:00:00","toTime":"23:00:00","timezone":"Etc/GMT+12","days":["MONDAY","TUESDAY"]}},"stepUpCondition":{"factor":"TOTP","alwaysPrompt":false},"profileTimeoutMinutes":60}`
	if state.Controls.ValueString() != want {
		t.Errorf("controls\n got %s\nwant %s", state.Controls.ValueString(), want)
	}
}

func TestSecurityPolicyMapDraftEmptyControls(t *testing.T) {
	state := ApplicationSecurityPolicyResourceModel{Controls: types.StringNull()}
	mapSecurityPolicyToState(context.Background(), "app1", decodePolicy(t, harPolicyEmptyControls), &state)
	if !state.Controls.IsNull() {
		t.Errorf("{} controls must map to null, got %v", state.Controls)
	}
	if state.Status.ValueString() != "Draft" {
		t.Errorf("status = %v, want Draft", state.Status)
	}
	if state.Description.ValueString() != "" {
		t.Errorf("null description must map to \"\", got %v", state.Description)
	}
}

func TestParseSecurityPolicyControls(t *testing.T) {
	// IP lists lose their spaces (the API strips them); null keys are allowed.
	c, err := parseSecurityPolicyControls(`{"ipAddress":"10.0.0.1, 10.0.0.2/32","timeOfAccess":null,"stepUpCondition":null}`)
	if err != nil {
		t.Fatal(err)
	}
	if *c.IPAddress != "10.0.0.1,10.0.0.2/32" || c.TimeOfAccess != nil || c.StepUpCondition != nil {
		t.Errorf("parsed = %+v", c)
	}
	// Both schedules together are accepted, as in profile policies.
	if _, err := parseSecurityPolicyControls(`{"timeOfAccess":{"dateSchedule":{"fromDate":"2027-01-02 03:30:00","toDate":"2027-01-05 23:30:00","timezone":"UTC"},"daysSchedule":{"fromTime":"05:00:00","toTime":"23:00:00","timezone":"UTC","days":["SUNDAY"]}}}`); err != nil {
		t.Errorf("both schedules: %v", err)
	}
	for name, raw := range map[string]string{
		"unknown key":   `{"approval":{}}`,
		"lower day":     `{"timeOfAccess":{"daysSchedule":{"fromTime":"05:00:00","toTime":"23:00:00","timezone":"UTC","days":["monday"]}}}`,
		"bad time":      `{"timeOfAccess":{"daysSchedule":{"fromTime":"5:00","toTime":"23:00:00","timezone":"UTC","days":["MONDAY"]}}}`,
		"bad date":      `{"timeOfAccess":{"dateSchedule":{"fromDate":"2027-01-02","toDate":"2027-01-05 23:30:00","timezone":"UTC"}}}`,
		"no factor":     `{"stepUpCondition":{"alwaysPrompt":true}}`,
		"short timeout": `{"profileTimeoutMinutes":5}`,
		"not json":      `ip=1.2.3.4`,
	} {
		if _, err := parseSecurityPolicyControls(raw); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestBuildSecurityPolicyBody(t *testing.T) {
	values, _ := types.SetValueFrom(context.Background(), types.StringType, []string{"Tier 1", "Tier 0"})
	plan := ApplicationSecurityPolicyResourceModel{
		PolicyName:  types.StringValue("p"),
		Description: types.StringValue(""),
		Status:      types.StringValue("Enabled"),
		Condition:   []SecurityPolicyConditionModel{{Label: types.StringValue("Sensitivity"), Values: values}},
		Controls:    types.StringValue(`{"profileTimeoutMinutes":60}`),
	}
	policy, d := buildSecurityPolicy(context.Background(), &plan)
	if d.HasError() {
		t.Fatal(d)
	}
	body, _ := json.Marshal(policy)
	want := `{"name":"p","description":"","status":"Enabled","condition":[{"name":"Sensitivity","values":["Tier 0","Tier 1"]}],"controls":{"profileTimeoutMinutes":60}}`
	if string(body) != want {
		t.Errorf("body\n got %s\nwant %s", body, want)
	}
}

func TestCorrelatePermissionLabelValueIDs(t *testing.T) {
	v := func(id, name string) PermissionLabelValueModel {
		m := PermissionLabelValueModel{Name: types.StringValue(name), ValueID: types.StringNull()}
		if id != "" {
			m.ValueID = types.StringValue(id)
		}
		return m
	}
	prior := []PermissionLabelValueModel{v("id0", "T0"), v("id1", "T1"), v("id2", "T2")}
	// Keep T1, rename T0 -> T0x (takes id0, the first leftover), drop T2, reorder.
	planned := []PermissionLabelValueModel{v("", "T1"), v("", "T0x")}
	got := correlatePermissionLabelValueIDs(planned, prior)
	if !reflect.DeepEqual(got, []string{"id1", "id0"}) {
		t.Errorf("got %v", got)
	}
	// A brand-new value with nothing left to rename gets no ID.
	got = correlatePermissionLabelValueIDs([]PermissionLabelValueModel{v("", "T0"), v("", "New")}, prior[:1])
	if !reflect.DeepEqual(got, []string{"id0", ""}) {
		t.Errorf("got %v", got)
	}
}

func TestMapPermissionLabelKeepsReferenceOrder(t *testing.T) {
	label := &britive.PermissionLabel{ID: "l1", Name: "S", Values: []britive.PermissionLabelValue{
		{ID: "a", Value: "A"}, {ID: "b", Value: "B", Description: "bd"}, {ID: "c", Value: "C"},
	}}
	ref := []PermissionLabelValueModel{
		{ValueID: types.StringValue("b"), Name: types.StringValue("B"), Description: types.StringValue("bd")},
		{ValueID: types.StringUnknown(), Name: types.StringValue("A"), Description: types.StringValue("")},
	}
	var state PermissionLabelResourceModel
	mapPermissionLabelToState(label, &state, ref)
	var names []string
	for _, v := range state.Values {
		names = append(names, v.Name.ValueString())
	}
	if !reflect.DeepEqual(names, []string{"B", "A", "C"}) {
		t.Errorf("order = %v", names)
	}
	if state.Values[1].Description.ValueString() != "" || state.Values[1].Description.IsNull() {
		t.Errorf("explicit \"\" description must stay \"\", got %v", state.Values[1].Description)
	}
	if !state.Values[2].Description.IsNull() || state.ID.ValueString() != "permission-labels/l1" {
		t.Errorf("unexpected %v %v", state.Values[2].Description, state.ID)
	}
}

func TestSortWeekdays(t *testing.T) {
	got := sortWeekdays([]string{"SUNDAY", "MONDAY", "THURSDAY"})
	if !reflect.DeepEqual(got, []string{"MONDAY", "THURSDAY", "SUNDAY"}) {
		t.Errorf("got %v", got)
	}
}

func TestParseSecurityPolicyIDs(t *testing.T) {
	if a, p := parseSecurityPolicyID("apps/a1/security-policies/p1"); a != "a1" || p != "p1" {
		t.Errorf("policy id parse = %s %s", a, p)
	}
	if got := parseSecurityPolicyPriorityID("apps/a1/security-policies/priority"); got != "a1" {
		t.Errorf("priority id parse = %s", got)
	}
	if got := parseSecurityPolicyPriorityID("a1"); got != "a1" {
		t.Errorf("bare priority id parse = %s", got)
	}
	if got := parsePermissionLabelID("permission-labels/l1"); got != "l1" {
		t.Errorf("label id parse = %s", got)
	}
}

func prio(id string, p int64) SecurityPolicyPriorityModel {
	return SecurityPolicyPriorityModel{ID: types.StringValue(id), Priority: types.Int64Value(p)}
}

func policies(ids ...string) []britive.SecurityPolicy {
	out := make([]britive.SecurityPolicy, 0, len(ids))
	for _, id := range ids {
		out = append(out, britive.SecurityPolicy{ID: id})
	}
	return out
}

func TestBuildSecurityPolicyOrder(t *testing.T) {
	order, err := buildSecurityPolicyOrder([]SecurityPolicyPriorityModel{prio("c", 0)}, policies("a", "b", "c"))
	if err != nil {
		t.Fatal(err)
	}
	want := []britive.PolicyOrder{{Id: "c", Order: 0}, {Id: "a", Order: 1}, {Id: "b", Order: 2}}
	if !reflect.DeepEqual(order, want) {
		t.Errorf("order = %+v", order)
	}

	order, err = buildSecurityPolicyOrder([]SecurityPolicyPriorityModel{prio("apps/x/security-policies/a", 2)}, policies("a", "b", "c"))
	if err != nil {
		t.Fatal(err)
	}
	want = []britive.PolicyOrder{{Id: "b", Order: 0}, {Id: "c", Order: 1}, {Id: "a", Order: 2}}
	if !reflect.DeepEqual(order, want) {
		t.Errorf("order = %+v", order)
	}

	for name, wanted := range map[string][]SecurityPolicyPriorityModel{
		"out of range":   {prio("a", 3)},
		"duplicate prio": {prio("a", 0), prio("b", 0)},
		"duplicate id":   {prio("a", 0), prio("a", 1)},
		"unknown policy": {prio("zzz", 0)},
	} {
		if _, err := buildSecurityPolicyOrder(wanted, policies("a", "b", "c")); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestMapSecurityPolicyPriorities(t *testing.T) {
	zero, one := 0, 1
	api := []britive.SecurityPolicy{{ID: "a", Priority: &one}, {ID: "b", Priority: &zero}, {ID: "c"}}

	got := mapSecurityPolicyPriorities([]SecurityPolicyPriorityModel{prio("apps/x/security-policies/a", 9), prio("gone", 1)}, api, false)
	if len(got) != 1 || got[0].ID.ValueString() != "apps/x/security-policies/a" || got[0].Priority.ValueInt64() != 1 {
		t.Errorf("got %+v", got)
	}
	if all := mapSecurityPolicyPriorities(nil, api, true); len(all) != 2 {
		t.Errorf("import got %+v", all)
	}
}
