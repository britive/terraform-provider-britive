package tests

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/britive/terraform-provider-britive/britive-client-go"
	"github.com/britive/terraform-provider-britive/britive/helpers/errs"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// Acceptance tests for policy inheritance: britive_permission_label,
// britive_application.permission_label_policies_enabled, britive_application_security_policy
// and britive_application_security_policy_prioritization.
//
//   - TestBritivePermissionLabel: label lifecycle, value IDs across renames, color, imports,
//     deletion outside Terraform.
//   - TestBritiveApplicationSecurityPolicy: the application switch, policies, prioritization,
//     changes made outside Terraform, API-side errors, and turning everything off in one apply.
//   - TestBritiveSecurityPolicyValidation: plan-time validation; creates nothing.

// ---------------------------------------------------------------------------------------------
// britive_permission_label
// ---------------------------------------------------------------------------------------------

func TestBritivePermissionLabel(t *testing.T) {
	client := testAccBritiveClient(t)
	labelName := "AT-Britive_Permission_Label"
	addr := "britive_permission_label.label"
	var labelID, tier0ID, tier1ID, tier2ID string

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckPermissionLabelGone(client, &labelID),
		Steps: []resource.TestStep{
			// Create with a color and two values.
			{
				Config: testAccPermissionLabelConfig(labelName, "AT label", `label_color = "#D7B23A"`, "Tier 1"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckSecurityPolicyResourceExists(addr),
					testAccCaptureAttr(addr, "id", &labelID),
					resource.TestCheckResourceAttr(addr, "name", labelName),
					resource.TestCheckResourceAttr(addr, "description", "AT label"),
					resource.TestCheckResourceAttr(addr, "label_color", "#D7B23A"),
					resource.TestCheckResourceAttr(addr, "values.#", "2"),
					resource.TestCheckResourceAttr(addr, "values.0.name", "Tier 0"),
					resource.TestCheckResourceAttr(addr, "values.0.description", "Most sensitive"),
					resource.TestCheckResourceAttr(addr, "values.1.name", "Tier 1"),
					resource.TestCheckNoResourceAttr(addr, "values.1.description"),
					testAccCaptureAttr(addr, "values.0.value_id", &tier0ID),
					testAccCaptureAttr(addr, "values.1.value_id", &tier1ID),
				),
			},
			// The same configuration plans no changes.
			{
				Config:   testAccPermissionLabelConfig(labelName, "AT label", `label_color = "#D7B23A"`, "Tier 1"),
				PlanOnly: true,
			},
			// Rename the label and the second value, change the description and color, and add
			// a third value: the renamed value keeps its value_id, the new one gets its own.
			{
				Config: testAccPermissionLabelConfig(labelName+"-Updated", "AT label updated", `label_color = "#1A73E8"`, "Tier One", "Tier 2"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(addr, "name", labelName+"-Updated"),
					resource.TestCheckResourceAttr(addr, "description", "AT label updated"),
					resource.TestCheckResourceAttr(addr, "label_color", "#1A73E8"),
					resource.TestCheckResourceAttr(addr, "values.#", "3"),
					resource.TestCheckResourceAttr(addr, "values.1.name", "Tier One"),
					testAccCheckAttrEquals(addr, "values.0.value_id", &tier0ID),
					testAccCheckAttrEquals(addr, "values.1.value_id", &tier1ID),
					testAccCaptureAttr(addr, "values.2.value_id", &tier2ID),
					testAccCheckAttrNotEquals(addr, "values.2.value_id", &tier1ID),
				),
			},
			// Remove the unused third value and label_color: Britive clears the color.
			{
				Config: testAccPermissionLabelConfig(labelName+"-Updated", "AT label updated", "", "Tier One"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(addr, "values.#", "2"),
					testAccCheckAttrEquals(addr, "values.1.value_id", &tier1ID),
					resource.TestCheckNoResourceAttr(addr, "label_color"),
					testAccCheckPermissionLabelAPI(client, &labelID, func(l *britive.PermissionLabel) error {
						if l.LabelColor != nil && *l.LabelColor != "" {
							return fmt.Errorf("labelColor = %q in Britive, want none", *l.LabelColor)
						}
						if len(l.Values) != 2 {
							return fmt.Errorf("Britive has %d values, want 2", len(l.Values))
						}
						return nil
					}),
				),
			},
			// Import by the resource ID, by the bare label ID, and by name.
			{
				ResourceName:      addr,
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				ResourceName:      addr,
				ImportState:       true,
				ImportStateIdFunc: testAccAttrImportID(addr, "id", "", "permission-labels/"),
				ImportStateVerify: true,
			},
			{
				ResourceName:      addr,
				ImportState:       true,
				ImportStateId:     labelName + "-Updated",
				ImportStateVerify: true,
			},
			// Deleted outside Terraform: the next apply creates it again.
			{
				PreConfig: func() {
					if err := client.DeletePermissionLabel(strings.TrimPrefix(labelID, "permission-labels/")); err != nil {
						t.Fatalf("deleting label outside Terraform: %v", err)
					}
				},
				Config: testAccPermissionLabelConfig(labelName+"-Updated", "AT label updated", "", "Tier One"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckAttrNotEquals(addr, "id", &labelID),
					testAccCaptureAttr(addr, "id", &labelID),
					resource.TestCheckResourceAttr(addr, "values.#", "2"),
				),
			},
		},
	})
}

// testAccPermissionLabelConfig builds a label with "Tier 0" plus the given extra values.
// colorLine is the label_color line as is ("" leaves the attribute out).
func testAccPermissionLabelConfig(name, description, colorLine string, extraValues ...string) string {
	var values strings.Builder
	for _, v := range extraValues {
		fmt.Fprintf(&values, `
		values {
			name = %q
		}`, v)
	}
	return fmt.Sprintf(`
	resource "britive_permission_label" "label" {
		name        = %q
		description = %q
		%s

		values {
			name        = "Tier 0"
			description = "Most sensitive"
		}%s
	}`, name, description, colorLine, values.String())
}

// ---------------------------------------------------------------------------------------------
// britive_application_security_policy, its prioritization, and the application switch
// ---------------------------------------------------------------------------------------------

func TestBritiveApplicationSecurityPolicy(t *testing.T) {
	client := testAccBritiveClient(t)
	appName := "AT-Britive_Security_Policy_App"
	labelName := "AT-Britive_Security_Policy_Label"
	appAddr := "britive_application.app"
	labelAddr := "britive_permission_label.sensitivity"
	tier0Addr := "britive_application_security_policy.tier0"
	windowAddr := "britive_application_security_policy.window"
	draftAddr := "britive_application_security_policy.draft"
	priorityAddr := "britive_application_security_policy_prioritization.priority"

	var appID, labelID, tier0ID, windowID, draftID string

	// The starting point: the switch on, a label with two values, three policies (one per
	// status) and all three listed in the prioritization.
	base := securityPolicyTestConfig{
		AppName:     appName,
		LabelName:   labelName,
		Switch:      "permission_label_policies_enabled = true",
		Tier0Value:  "Tier 0",
		WithTier1:   true,
		Policies:    true,
		Tier0Name:   "AT tier0 policy",
		StepUp:      true,
		DraftStatus: "Draft",
		Priority:    securityPolicyPriorityAll(0, 1, 2),
	}
	// After the update step: the value renamed, step-up dropped, tier0 renamed, the draft
	// enabled, and the order reversed.
	updated := base
	updated.Tier0Value = "Tier Zero"
	updated.StepUp = false
	updated.Tier0Name = "AT tier0 policy renamed"
	updated.DraftStatus = "Enabled"
	updated.Priority = securityPolicyPriorityAll(2, 0, 1)
	// Only the draft policy listed: the others keep their relative order after it.
	partial := updated
	partial.Priority = securityPolicyPriorityOnly("draft", 0)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckPermissionLabelGone(client, &labelID),
		Steps: []resource.TestStep{
			// 1. Create everything.
			{
				Config: base.String(),
				Check: resource.ComposeTestCheckFunc(
					testAccCaptureAttr(appAddr, "id", &appID),
					testAccCaptureAttr(labelAddr, "id", &labelID),
					testAccCaptureAttr(tier0Addr, "policy_id", &tier0ID),
					testAccCaptureAttr(windowAddr, "policy_id", &windowID),
					testAccCaptureAttr(draftAddr, "policy_id", &draftID),
					resource.TestCheckResourceAttr(appAddr, "permission_label_policies_enabled", "true"),
					resource.TestCheckResourceAttr(tier0Addr, "status", "Enabled"),
					resource.TestCheckResourceAttr(tier0Addr, "policy_name", "AT tier0 policy"),
					resource.TestCheckResourceAttr(tier0Addr, "description", "AT tier0 policy description"),
					resource.TestCheckResourceAttr(tier0Addr, "condition.#", "1"),
					resource.TestCheckResourceAttr(windowAddr, "status", "Disabled"),
					resource.TestCheckResourceAttr(windowAddr, "description", ""),
					resource.TestCheckResourceAttr(draftAddr, "status", "Draft"),
					resource.TestCheckNoResourceAttr(draftAddr, "controls"),
					resource.TestCheckResourceAttr(priorityAddr, "policy_priority_enabled", "true"),
					resource.TestCheckResourceAttr(priorityAddr, "policy_priority.#", "3"),
					testAccCheckSecurityPolicySettings(client, &appID, true, true),
					// Britive stores the IP list without spaces and the step-up as configured.
					testAccCheckSecurityPolicyAPI(client, &appID, &tier0ID, func(p *britive.SecurityPolicy) error {
						c := p.Controls
						switch {
						case c.IPAddress == nil || *c.IPAddress != "164.128.1.3,10.0.0.0/24":
							return fmt.Errorf("ipAddress = %v", c.IPAddress)
						case c.StepUpCondition == nil || c.StepUpCondition.Factor != "TOTP":
							return fmt.Errorf("stepUpCondition = %+v", c.StepUpCondition)
						case c.ProfileTimeoutMinutes == nil || *c.ProfileTimeoutMinutes != 60:
							return fmt.Errorf("profileTimeoutMinutes = %v", c.ProfileTimeoutMinutes)
						case c.TimeOfAccess == nil || c.TimeOfAccess.DaysSchedule == nil:
							return fmt.Errorf("timeOfAccess = %+v", c.TimeOfAccess)
						}
						return nil
					}),
					// Both schedules are kept together.
					testAccCheckSecurityPolicyAPI(client, &appID, &windowID, func(p *britive.SecurityPolicy) error {
						if p.Controls.TimeOfAccess == nil || p.Controls.TimeOfAccess.DaysSchedule == nil || p.Controls.TimeOfAccess.DateSchedule == nil {
							return fmt.Errorf("timeOfAccess = %+v, want both schedules", p.Controls.TimeOfAccess)
						}
						return nil
					}),
					testAccCheckSecurityPolicyOrder(client, &appID, map[*string]int{&tier0ID: 0, &windowID: 1, &draftID: 2}),
				),
			},
			// 2. The same configuration plans no changes (IP spacing, day order, key order).
			{
				Config:   base.String(),
				PlanOnly: true,
			},
			// 3. Update in place: rename the label value the policies use, drop step-up, rename
			// a policy, enable the draft, and reverse the order.
			{
				Config: updated.String(),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckAttrEquals(tier0Addr, "policy_id", &tier0ID),
					testAccCheckAttrEquals(draftAddr, "policy_id", &draftID),
					resource.TestCheckResourceAttr(tier0Addr, "policy_name", "AT tier0 policy renamed"),
					resource.TestCheckTypeSetElemAttr(tier0Addr, "condition.*.values.*", "Tier Zero"),
					resource.TestCheckResourceAttr(draftAddr, "status", "Enabled"),
					resource.TestCheckResourceAttrSet(draftAddr, "controls"),
					testAccCheckSecurityPolicyAPI(client, &appID, &tier0ID, func(p *britive.SecurityPolicy) error {
						if p.Controls.StepUpCondition != nil && p.Controls.StepUpCondition.Factor != "" {
							return fmt.Errorf("stepUpCondition still set: %+v", p.Controls.StepUpCondition)
						}
						if len(p.Condition) != 1 || len(p.Condition[0].Values) != 1 || p.Condition[0].Values[0] != "Tier Zero" {
							return fmt.Errorf("condition = %+v", p.Condition)
						}
						return nil
					}),
					testAccCheckSecurityPolicyOrder(client, &appID, map[*string]int{&tier0ID: 2, &windowID: 0, &draftID: 1}),
				),
			},
			{
				Config:   updated.String(),
				PlanOnly: true,
			},
			// 4. Imports: a policy by ID and by name, the label, and the prioritization.
			{
				ResourceName:      tier0Addr,
				ImportState:       true,
				ImportStateVerify: true,
				// The import writes the API's normalized JSON; config keeps its own text.
				ImportStateVerifyIgnore: []string{"controls"},
			},
			{
				ResourceName:            windowAddr,
				ImportState:             true,
				ImportStateIdFunc:       testAccAttrImportID(appAddr, "id", "apps/%s/security-policies/AT window policy", ""),
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"controls"},
			},
			{
				ResourceName:      labelAddr,
				ImportState:       true,
				ImportStateVerify: true,
				// An import lists values in the API's order (by name: "Tier 1" before "Tier
				// Zero"), not the configuration's; names and IDs are the same.
				ImportStateVerifyIgnore: []string{"values.0", "values.1"},
			},
			{
				ResourceName:      priorityAddr,
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				ResourceName:      priorityAddr,
				ImportState:       true,
				ImportStateIdFunc: testAccAttrImportID(appAddr, "id", "", ""),
				ImportStateVerify: true,
			},
			// 5. List one policy only: the others fill the remaining places in their current order.
			{
				Config: partial.String(),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(priorityAddr, "policy_priority.#", "1"),
					testAccCheckSecurityPolicyOrder(client, &appID, map[*string]int{&draftID: 0, &windowID: 1, &tier0ID: 2}),
				),
			},
			// 6. A policy deleted outside Terraform is created again.
			{
				PreConfig: func() {
					if err := client.DeleteSecurityPolicy(appID, tier0ID); err != nil {
						t.Fatalf("deleting policy outside Terraform: %v", err)
					}
				},
				Config: partial.String(),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckAttrNotEquals(tier0Addr, "policy_id", &tier0ID),
					testAccCaptureAttr(tier0Addr, "policy_id", &tier0ID),
					testAccCheckSecurityPolicyAPI(client, &appID, &tier0ID, func(p *britive.SecurityPolicy) error {
						if p.Name != "AT tier0 policy renamed" {
							return fmt.Errorf("name = %q", p.Name)
						}
						return nil
					}),
				),
			},
			// 7. Prioritization turned off outside Terraform is turned on again.
			{
				PreConfig: func() {
					off := false
					if _, err := client.PatchSecurityPolicySettings(appID, britive.SecurityPolicySettings{PrioritizationEnabled: &off}); err != nil {
						t.Fatalf("turning prioritization off outside Terraform: %v", err)
					}
				},
				Config: partial.String(),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckSecurityPolicySettings(client, &appID, true, true),
					testAccCheckSecurityPolicyOrder(client, &appID, map[*string]int{&draftID: 0}),
				),
			},
			// 8. Errors from Britive are reported; the state stays usable afterwards.
			// A condition on a label that does not exist.
			{
				Config:      partial.With(securityPolicyUnknownLabel),
				ExpectError: regexp.MustCompile(`Unknown permission label`),
			},
			// A priority past the number of policies.
			{
				Config:      updated.WithPriority(securityPolicyPriorityAll(0, 1, 5)),
				ExpectError: regexp.MustCompile(`out of range`),
			},
			// Removing a label value a policy still uses.
			{
				Config:      partial.WithoutTier1(),
				ExpectError: regexp.MustCompile(`can't be removed|cannot be removed`),
			},
			// Turning the switch off while policies exist.
			{
				Config:      partial.WithSwitch("permission_label_policies_enabled = false"),
				ExpectError: regexp.MustCompile(`delete every security policy`),
			},
			// Nothing was changed by the failed steps.
			{
				Config:   partial.String(),
				PlanOnly: true,
			},
			// 9. One apply removes every policy and the prioritization and drops the switch
			// line: the policies go first, then the switch falls back to its default, false.
			{
				Config: securityPolicyTestConfig{AppName: appName, LabelName: labelName, Tier0Value: "Tier Zero", WithTier1: true}.String(),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(appAddr, "permission_label_policies_enabled", "false"),
					testAccCheckSecurityPolicySettings(client, &appID, false, false),
				),
			},
			// 10. Setting the switch again turns it on.
			{
				Config: securityPolicyTestConfig{AppName: appName, LabelName: labelName, Switch: "permission_label_policies_enabled = true", Tier0Value: "Tier Zero", WithTier1: true}.String(),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(appAddr, "permission_label_policies_enabled", "true"),
					testAccCheckSecurityPolicySettings(client, &appID, true, false),
				),
			},
		},
	})
}

// securityPolicyTestConfig builds the application, label, policies and prioritization of
// TestBritiveApplicationSecurityPolicy.
type securityPolicyTestConfig struct {
	AppName     string
	LabelName   string
	Switch      string // the permission_label_policies_enabled line, "" to leave it out
	Tier0Value  string // the label's first value, used by the tier0 policy
	WithTier1   bool   // add the value "Tier 1", used by the window and draft policies
	Policies    bool   // add the three policies
	Tier0Name   string
	StepUp      bool   // add step-up to the tier0 policy
	DraftStatus string // status of the draft policy: Draft (no controls) or Enabled
	Priority    string // the prioritization resource, "" for none
	Extra       string // more HCL, as is
}

func (c securityPolicyTestConfig) With(extra string) string {
	c.Extra = extra
	return c.String()
}

func (c securityPolicyTestConfig) WithPriority(priority string) string {
	c.Priority = priority
	return c.String()
}

func (c securityPolicyTestConfig) WithSwitch(line string) string {
	c.Switch = line
	return c.String()
}

func (c securityPolicyTestConfig) WithoutTier1() string {
	c.WithTier1 = false
	return c.String()
}

func (c securityPolicyTestConfig) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, `
	resource "britive_application" "app" {
		application_type = "Britive"
		%[2]s
		user_account_mappings {
			name        = "Mobile"
			description = "Mobile"
		}
		properties {
			name  = "displayName"
			value = %[1]q
		}
		properties {
			name  = "description"
			value = "%[1]s Description"
		}
		properties {
			name  = "maxSessionDurationForProfiles"
			value = 604800
		}
	}
	`, c.AppName, c.Switch)

	tier1 := ""
	if c.WithTier1 {
		tier1 = `
		values {
			name = "Tier 1"
		}`
	}
	fmt.Fprintf(&b, `
	resource "britive_permission_label" "sensitivity" {
		name = %q
		values {
			name = %q
		}%s
	}
	`, c.LabelName, c.Tier0Value, tier1)

	if c.Policies {
		stepUp := ""
		if c.StepUp {
			stepUp = `
				stepUpCondition = {
					factor       = "TOTP"
					alwaysPrompt = false
				}`
		}
		draftControls := ""
		if c.DraftStatus != "Draft" {
			draftControls = `controls = jsonencode({ profileTimeoutMinutes = 30 })`
		}
		fmt.Fprintf(&b, `
	resource "britive_application_security_policy" "tier0" {
		application_id = britive_application.app.id
		policy_name    = %[1]q
		description    = "AT tier0 policy description"

		condition {
			label  = britive_permission_label.sensitivity.name
			values = [britive_permission_label.sensitivity.values[0].name]
		}

		controls = jsonencode({
			ipAddress = "164.128.1.3, 10.0.0.0/24"
			timeOfAccess = {
				daysSchedule = {
					fromTime = "05:00:00"
					toTime   = "23:00:00"
					timezone = "Etc/GMT+12"
					days     = ["FRIDAY", "MONDAY", "TUESDAY", "WEDNESDAY", "THURSDAY"]
				}
			}%[2]s
			profileTimeoutMinutes = 60
		})
	}

	resource "britive_application_security_policy" "window" {
		application_id = britive_application.app.id
		policy_name    = "AT window policy"
		status         = "Disabled"

		condition {
			label  = britive_permission_label.sensitivity.name
			values = [for v in britive_permission_label.sensitivity.values : v.name]
		}

		controls = jsonencode({
			timeOfAccess = {
				dateSchedule = {
					fromDate = "2027-01-02 03:30:00"
					toDate   = "2027-01-05 23:30:00"
					timezone = "Etc/GMT+12"
				}
				daysSchedule = {
					fromTime = "08:00:00"
					toTime   = "18:00:00"
					timezone = "UTC"
					days     = ["SATURDAY", "SUNDAY"]
				}
			}
		})
	}

	resource "britive_application_security_policy" "draft" {
		application_id = britive_application.app.id
		policy_name    = "AT draft policy"
		status         = %[3]q

		condition {
			label  = britive_permission_label.sensitivity.name
			values = ["Tier 1"]
		}
		%[4]s
	}
	`, c.Tier0Name, stepUp, c.DraftStatus, draftControls)
	}

	b.WriteString(c.Priority)
	b.WriteString(c.Extra)
	return b.String()
}

// securityPolicyPriorityAll lists all three policies of securityPolicyTestConfig.
func securityPolicyPriorityAll(tier0, window, draft int) string {
	return fmt.Sprintf(`
	resource "britive_application_security_policy_prioritization" "priority" {
		application_id = britive_application.app.id

		policy_priority {
			id       = britive_application_security_policy.tier0.policy_id
			priority = %d
		}
		policy_priority {
			id       = britive_application_security_policy.window.policy_id
			priority = %d
		}
		policy_priority {
			id       = britive_application_security_policy.draft.policy_id
			priority = %d
		}
	}
	`, tier0, window, draft)
}

// securityPolicyPriorityOnly lists a single policy of securityPolicyTestConfig.
func securityPolicyPriorityOnly(policy string, priority int) string {
	return fmt.Sprintf(`
	resource "britive_application_security_policy_prioritization" "priority" {
		application_id = britive_application.app.id

		policy_priority {
			id       = britive_application_security_policy.%s.policy_id
			priority = %d
		}
	}
	`, policy, priority)
}

const securityPolicyUnknownLabel = `
	resource "britive_application_security_policy" "unknown_label" {
		application_id = britive_application.app.id
		policy_name    = "AT unknown label policy"
		status         = "Draft"

		condition {
			label  = "AT-No-Such-Permission-Label"
			values = ["x"]
		}
	}
	`

// ---------------------------------------------------------------------------------------------
// Plan-time validation (nothing is created)
// ---------------------------------------------------------------------------------------------

func TestBritiveSecurityPolicyValidation(t *testing.T) {
	policy := func(status, controls string) string {
		return fmt.Sprintf(`
	resource "britive_application_security_policy" "p" {
		application_id = "app-id"
		policy_name    = "validation"
		%s
		condition {
			label  = "label"
			values = ["value"]
		}
		%s
	}`, status, controls)
	}
	days := func(day, from string) string {
		return fmt.Sprintf(`controls = jsonencode({ timeOfAccess = { daysSchedule = { fromTime = %q, toTime = "23:00:00", timezone = "UTC", days = [%q] } } })`, from, day)
	}

	cases := []struct {
		name   string
		config string
		err    string
	}{
		{"enabled policy without controls", policy("", ""), `Missing Security Policy Control`},
		{"enabled policy with empty controls", policy(`status = "Enabled"`, `controls = jsonencode({})`), `Missing Security Policy Control`},
		{"unknown status", policy(`status = "Active"`, ""), `value must be one of`},
		{"lower-case status", policy(`status = "draft"`, ""), `value must be one of`},
		{"unknown controls key", policy("", `controls = jsonencode({ approval = {} })`), `controls must be a JSON object`},
		{"controls not JSON", policy("", `controls = "ip=1.2.3.4"`), `controls must be a JSON object`},
		{"lower-case day", policy("", days("monday", "05:00:00")), `is not one of`},
		{"bad time", policy("", days("MONDAY", "5:00")), `must be HH:MM:SS`},
		{"bad date", policy("", `controls = jsonencode({ timeOfAccess = { dateSchedule = { fromDate = "2027-01-02", toDate = "2027-01-05 23:30:00", timezone = "UTC" } } })`), `must be YYYY-MM-DD HH:MM:SS`},
		{"missing timezone", policy("", `controls = jsonencode({ timeOfAccess = { daysSchedule = { fromTime = "05:00:00", toTime = "23:00:00", timezone = "", days = ["MONDAY"] } } })`), `timezone is required`},
		{"step-up without factor", policy("", `controls = jsonencode({ stepUpCondition = { alwaysPrompt = true } })`), `factor is required`},
		{"timeout under 15 minutes", policy("", `controls = jsonencode({ profileTimeoutMinutes = 5 })`), `at least 15`},
		{"prioritization turned off", `
	resource "britive_application_security_policy_prioritization" "p" {
		application_id          = "app-id"
		policy_priority_enabled = false
	}`, `must be true`},
		{"duplicate label values", `
	resource "britive_permission_label" "l" {
		name = "validation"
		values { name = "A" }
		values { name = "A" }
	}`, `listed more than once`},
		{"label color not hex", `
	resource "britive_permission_label" "l" {
		name        = "validation"
		label_color = "gold"
		values { name = "A" }
	}`, `must be a hex color`},
		{"label without values", `
	resource "britive_permission_label" "l" {
		name = "validation"
	}`, `values`},
	}

	steps := make([]resource.TestStep, 0, len(cases))
	for _, c := range cases {
		steps = append(steps, resource.TestStep{
			Config:      c.config,
			PlanOnly:    true,
			ExpectError: regexp.MustCompile(c.err),
		})
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps:                    steps,
	})
}

// ---------------------------------------------------------------------------------------------
// Checks
// ---------------------------------------------------------------------------------------------

func testAccCheckSecurityPolicyResourceExists(n string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[n]
		if !ok {
			return errs.NewNotFoundErrorf("%s in state", n)
		}
		if rs.Primary.ID == "" {
			return errs.NewNotFoundErrorf("ID for %s in state", n)
		}
		return nil
	}
}

// testAccCheckPermissionLabelAPI reads the label from Britive and runs check on it.
func testAccCheckPermissionLabelAPI(client *britive.Client, labelID *string, check func(*britive.PermissionLabel) error) resource.TestCheckFunc {
	return func(*terraform.State) error {
		label, err := client.GetPermissionLabel(strings.TrimPrefix(*labelID, "permission-labels/"))
		if err != nil {
			return fmt.Errorf("reading label %s: %w", *labelID, err)
		}
		return check(label)
	}
}

// testAccCheckPermissionLabelGone checks that the label is deleted from Britive.
func testAccCheckPermissionLabelGone(client *britive.Client, labelID *string) resource.TestCheckFunc {
	return func(*terraform.State) error {
		if *labelID == "" {
			return nil
		}
		_, err := client.GetPermissionLabel(strings.TrimPrefix(*labelID, "permission-labels/"))
		if errors.Is(err, britive.ErrNotFound) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("reading label %s: %w", *labelID, err)
		}
		return fmt.Errorf("label %s still exists", *labelID)
	}
}

// testAccCheckSecurityPolicyAPI reads the policy from Britive and runs check on it.
func testAccCheckSecurityPolicyAPI(client *britive.Client, appID, policyID *string, check func(*britive.SecurityPolicy) error) resource.TestCheckFunc {
	return func(*terraform.State) error {
		policy, err := client.GetSecurityPolicy(*appID, *policyID)
		if err != nil {
			return fmt.Errorf("reading security policy %s: %w", *policyID, err)
		}
		return check(policy)
	}
}

// testAccCheckSecurityPolicySettings checks the application's two flags in Britive.
func testAccCheckSecurityPolicySettings(client *britive.Client, appID *string, enabled, prioritized bool) resource.TestCheckFunc {
	return func(*terraform.State) error {
		settings, err := client.GetSecurityPolicySettings(*appID)
		if err != nil {
			return fmt.Errorf("reading security policy settings: %w", err)
		}
		if settings.Enabled == nil || *settings.Enabled != enabled {
			return fmt.Errorf("enabled = %v in Britive, want %v", settings.Enabled, enabled)
		}
		if got := settings.PrioritizationEnabled != nil && *settings.PrioritizationEnabled; got != prioritized {
			return fmt.Errorf("prioritizationEnabled = %v in Britive, want %v", got, prioritized)
		}
		return nil
	}
}

// testAccCheckSecurityPolicyOrder checks the priority Britive holds for each listed policy.
func testAccCheckSecurityPolicyOrder(client *britive.Client, appID *string, want map[*string]int) resource.TestCheckFunc {
	return func(*terraform.State) error {
		policies, err := client.GetSecurityPolicies(*appID)
		if err != nil {
			return fmt.Errorf("listing security policies: %w", err)
		}
		got := map[string]*int{}
		for _, p := range policies {
			got[p.ID] = p.Priority
		}
		for id, priority := range want {
			p, ok := got[*id]
			if !ok {
				return fmt.Errorf("policy %s not found in Britive", *id)
			}
			if p == nil || *p != priority {
				return fmt.Errorf("policy %s has priority %v in Britive, want %d", *id, p, priority)
			}
		}
		return nil
	}
}

// testAccAttrImportID builds an import ID from an attribute of a resource in state: the
// value with trimPrefix removed, placed into format's %s (or used as is when format is "").
func testAccAttrImportID(addr, attr, format, trimPrefix string) resource.ImportStateIdFunc {
	return func(s *terraform.State) (string, error) {
		rs, ok := s.RootModule().Resources[addr]
		if !ok {
			return "", errs.NewNotFoundErrorf("%s in state", addr)
		}
		value := strings.TrimPrefix(rs.Primary.Attributes[attr], trimPrefix)
		if value == "" {
			return "", errs.NewNotFoundErrorf("%s of %s in state", attr, addr)
		}
		if format == "" {
			return value, nil
		}
		return strings.Replace(format, "%s", value, 1), nil
	}
}

// ---------------------------------------------------------------------------------------------
// britive_permission_label: optional fields
// ---------------------------------------------------------------------------------------------

// TestBritivePermissionLabelOptionalFields adds and removes every optional field, keeps an
// explicit "" description, renames one value while removing another, and reorders values.
func TestBritivePermissionLabelOptionalFields(t *testing.T) {
	client := testAccBritiveClient(t)
	addr := "britive_permission_label.label"
	name := "AT-Britive_Permission_Label_Optional"
	var labelID, aID, bID string

	minimal := fmt.Sprintf(`
	resource "britive_permission_label" "label" {
		name = %q
		values { name = "A" }
	}`, name)
	full := fmt.Sprintf(`
	resource "britive_permission_label" "label" {
		name        = %q
		description = "label description"
		label_color = "#D7B23A"
		values {
			name        = "A"
			description = "A description"
		}
		values {
			name        = "B"
			description = "B description"
		}
		values {
			name = "C"
		}
	}`, name)
	// Optional fields removed again; B's description set to "" on purpose.
	stripped := fmt.Sprintf(`
	resource "britive_permission_label" "label" {
		name = %q
		values { name = "A" }
		values {
			name        = "B"
			description = ""
		}
		values { name = "C" }
	}`, name)
	// B renamed to B2 while C is removed: B2 keeps B's value_id.
	renameAndRemove := fmt.Sprintf(`
	resource "britive_permission_label" "label" {
		name = %q
		values { name = "A" }
		values { name = "B2" }
	}`, name)
	// The values in another order: the IDs stay with their names.
	reordered := fmt.Sprintf(`
	resource "britive_permission_label" "label" {
		name = %q
		values { name = "B2" }
		values { name = "A" }
	}`, name)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckPermissionLabelGone(client, &labelID),
		Steps: []resource.TestStep{
			{
				Config: minimal,
				Check: resource.ComposeTestCheckFunc(
					testAccCaptureAttr(addr, "id", &labelID),
					testAccCaptureAttr(addr, "values.0.value_id", &aID),
					resource.TestCheckNoResourceAttr(addr, "description"),
					resource.TestCheckNoResourceAttr(addr, "label_color"),
					resource.TestCheckNoResourceAttr(addr, "values.0.description"),
				),
			},
			{Config: minimal, PlanOnly: true},
			{
				Config: full,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(addr, "description", "label description"),
					resource.TestCheckResourceAttr(addr, "label_color", "#D7B23A"),
					resource.TestCheckResourceAttr(addr, "values.0.description", "A description"),
					resource.TestCheckResourceAttr(addr, "values.#", "3"),
					testAccCheckAttrEquals(addr, "values.0.value_id", &aID),
					testAccCaptureAttr(addr, "values.1.value_id", &bID),
				),
			},
			{Config: full, PlanOnly: true},
			{
				Config: stripped,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckNoResourceAttr(addr, "description"),
					resource.TestCheckNoResourceAttr(addr, "label_color"),
					resource.TestCheckNoResourceAttr(addr, "values.0.description"),
					resource.TestCheckResourceAttr(addr, "values.1.description", ""),
					testAccCheckPermissionLabelAPI(client, &labelID, func(l *britive.PermissionLabel) error {
						if l.Description != "" {
							return fmt.Errorf("description = %q in Britive, want none", l.Description)
						}
						if l.LabelColor != nil && *l.LabelColor != "" {
							return fmt.Errorf("labelColor = %q in Britive, want none", *l.LabelColor)
						}
						for _, v := range l.Values {
							if v.Description != "" {
								return fmt.Errorf("value %s description = %q in Britive, want none", v.Value, v.Description)
							}
						}
						return nil
					}),
				),
			},
			{Config: stripped, PlanOnly: true},
			{
				Config: renameAndRemove,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(addr, "values.#", "2"),
					resource.TestCheckResourceAttr(addr, "values.1.name", "B2"),
					testAccCheckAttrEquals(addr, "values.0.value_id", &aID),
					testAccCheckAttrEquals(addr, "values.1.value_id", &bID),
				),
			},
			{Config: renameAndRemove, PlanOnly: true},
			{
				Config: reordered,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(addr, "values.0.name", "B2"),
					resource.TestCheckResourceAttr(addr, "values.1.name", "A"),
					testAccCheckAttrEquals(addr, "values.0.value_id", &bID),
					testAccCheckAttrEquals(addr, "values.1.value_id", &aID),
				),
			},
			{Config: reordered, PlanOnly: true},
		},
	})
}

// ---------------------------------------------------------------------------------------------
// britive_application_security_policy: every field, added and removed
// ---------------------------------------------------------------------------------------------

// securityPolicyFieldsBase is two applications with the switch on and two labels.
func securityPolicyFieldsBase(appName, labelName string) string {
	var b strings.Builder
	for _, app := range []string{"app", "app2"} {
		fmt.Fprintf(&b, `
	resource "britive_application" %[1]q {
		application_type                  = "Britive"
		permission_label_policies_enabled = true
		user_account_mappings {
			name        = "Mobile"
			description = "Mobile"
		}
		properties {
			name  = "displayName"
			value = "%[2]s-%[1]s"
		}
		properties {
			name  = "description"
			value = "%[2]s-%[1]s"
		}
		properties {
			name  = "maxSessionDurationForProfiles"
			value = 604800
		}
	}
	`, app, appName)
	}
	fmt.Fprintf(&b, `
	resource "britive_permission_label" "sensitivity" {
		name = "%[1]s-Sensitivity"
		values { name = "Tier 0" }
		values { name = "Tier 1" }
	}

	resource "britive_permission_label" "env" {
		name = "%[1]s-Env"
		values { name = "Prod" }
		values { name = "Dev" }
	}
	`, labelName)
	return b.String()
}

// securityPolicyFieldsPolicy is the policy under test; body holds everything after policy_name.
func securityPolicyFieldsPolicy(app, body string) string {
	return fmt.Sprintf(`
	resource "britive_application_security_policy" "p" {
		application_id = britive_application.%s.id
		policy_name    = "AT fields policy"
		%s
	}
	`, app, body)
}

const securityPolicyTier0Condition = `
		condition {
			label  = britive_permission_label.sensitivity.name
			values = ["Tier 0"]
		}`

// TestBritiveApplicationSecurityPolicyFields takes one policy from the minimum to every field
// set and back, through every status, into Britive's own errors, and onto another application.
func TestBritiveApplicationSecurityPolicyFields(t *testing.T) {
	client := testAccBritiveClient(t)
	base := securityPolicyFieldsBase("AT-Britive_SP_Fields", "AT-Britive_SP_Fields")
	addr := "britive_application_security_policy.p"
	var appID, app2ID, policyID string

	minimal := base + securityPolicyFieldsPolicy("app", securityPolicyTier0Condition+`
		controls = jsonencode({ profileTimeoutMinutes = 60 })`)

	full := base + securityPolicyFieldsPolicy("app", `
		description = "every field set"
		condition {
			label  = britive_permission_label.sensitivity.name
			values = ["Tier 0", "Tier 1"]
		}
		condition {
			label  = britive_permission_label.env.name
			values = ["Prod"]
		}
		controls = jsonencode({
			ipAddress = "10.0.0.1, 10.0.0.2/32, 192.168.0.0/16"
			timeOfAccess = {
				daysSchedule = {
					fromTime = "05:00:00"
					toTime   = "23:00:00"
					timezone = "Asia/Kolkata"
					days     = ["SUNDAY", "MONDAY"]
				}
				dateSchedule = {
					fromDate = "2027-01-02 03:30:00"
					toDate   = "2027-01-05 23:30:00"
					timezone = "Asia/Kolkata"
				}
			}
			stepUpCondition = {
				factor       = "TOTP"
				alwaysPrompt = true
			}
			profileTimeoutMinutes = 120
		})`)

	// Description, the env condition, a value, and every control but ipAddress removed.
	stripped := base + securityPolicyFieldsPolicy("app", securityPolicyTier0Condition+`
		controls = jsonencode({ ipAddress = "10.0.0.1" })`)

	// The removed controls written as explicit nulls: same meaning, no diff.
	explicitNulls := base + securityPolicyFieldsPolicy("app", securityPolicyTier0Condition+`
		controls = jsonencode({
			ipAddress             = "10.0.0.1"
			timeOfAccess          = null
			stepUpCondition       = null
			profileTimeoutMinutes = null
		})`)

	draftWithControls := base + securityPolicyFieldsPolicy("app", `status = "Draft"`+securityPolicyTier0Condition+`
		controls = jsonencode({ ipAddress = "10.0.0.1" })`)
	draftNoControls := base + securityPolicyFieldsPolicy("app", `status = "Draft"`+securityPolicyTier0Condition)
	disabledNoControls := base + securityPolicyFieldsPolicy("app", `status = "Disabled"`+securityPolicyTier0Condition)
	enabledAgain := base + securityPolicyFieldsPolicy("app", `status = "Enabled"`+securityPolicyTier0Condition+`
		controls = jsonencode({ profileTimeoutMinutes = 15 })`)

	// A second policy with one bad value, checked by Britive rather than the provider.
	badPolicy := func(name, controls string) string {
		return enabledAgain + fmt.Sprintf(`
	resource "britive_application_security_policy" "bad" {
		application_id = britive_application.app.id
		policy_name    = %q
		%s
		controls = jsonencode(%s)
	}
	`, name, securityPolicyTier0Condition, controls)
	}

	moved := base + securityPolicyFieldsPolicy("app2", `status = "Enabled"`+securityPolicyTier0Condition+`
		controls = jsonencode({ profileTimeoutMinutes = 15 })`)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// Only the required fields and one control.
			{
				Config: minimal,
				Check: resource.ComposeTestCheckFunc(
					testAccCaptureAttr("britive_application.app", "id", &appID),
					testAccCaptureAttr("britive_application.app2", "id", &app2ID),
					testAccCaptureAttr(addr, "policy_id", &policyID),
					resource.TestCheckResourceAttr(addr, "description", ""),
					resource.TestCheckResourceAttr(addr, "status", "Enabled"),
					resource.TestCheckResourceAttr(addr, "condition.#", "1"),
					testAccCheckSecurityPolicyAPI(client, &appID, &policyID, func(p *britive.SecurityPolicy) error {
						if p.Status != "Enabled" || p.Controls.ProfileTimeoutMinutes == nil || *p.Controls.ProfileTimeoutMinutes != 60 {
							return fmt.Errorf("status %s, controls %+v", p.Status, p.Controls)
						}
						return nil
					}),
				),
			},
			{Config: minimal, PlanOnly: true},
			// Every field set: two labels (AND), several values (OR), every control.
			{
				Config: full,
				Check: resource.ComposeTestCheckFunc(
					testAccCheckAttrEquals(addr, "policy_id", &policyID),
					resource.TestCheckResourceAttr(addr, "description", "every field set"),
					resource.TestCheckResourceAttr(addr, "condition.#", "2"),
					testAccCheckSecurityPolicyAPI(client, &appID, &policyID, func(p *britive.SecurityPolicy) error {
						c := p.Controls
						switch {
						case len(p.Condition) != 2:
							return fmt.Errorf("condition = %+v", p.Condition)
						case c.IPAddress == nil || *c.IPAddress != "10.0.0.1,10.0.0.2/32,192.168.0.0/16":
							return fmt.Errorf("ipAddress = %v", c.IPAddress)
						case c.TimeOfAccess == nil || c.TimeOfAccess.DaysSchedule == nil || c.TimeOfAccess.DateSchedule == nil:
							return fmt.Errorf("timeOfAccess = %+v", c.TimeOfAccess)
						case c.StepUpCondition == nil || !c.StepUpCondition.AlwaysPrompt:
							return fmt.Errorf("stepUpCondition = %+v", c.StepUpCondition)
						case c.ProfileTimeoutMinutes == nil || *c.ProfileTimeoutMinutes != 120:
							return fmt.Errorf("profileTimeoutMinutes = %v", c.ProfileTimeoutMinutes)
						}
						return nil
					}),
				),
			},
			{Config: full, PlanOnly: true},
			// Optional fields removed: Britive clears each of them.
			{
				Config: stripped,
				Check: resource.ComposeTestCheckFunc(
					testAccCheckAttrEquals(addr, "policy_id", &policyID),
					resource.TestCheckResourceAttr(addr, "description", ""),
					resource.TestCheckResourceAttr(addr, "condition.#", "1"),
					testAccCheckSecurityPolicyAPI(client, &appID, &policyID, func(p *britive.SecurityPolicy) error {
						c := p.Controls
						switch {
						case p.Description != "":
							return fmt.Errorf("description = %q", p.Description)
						case len(p.Condition) != 1 || len(p.Condition[0].Values) != 1:
							return fmt.Errorf("condition = %+v", p.Condition)
						case c.TimeOfAccess != nil && (c.TimeOfAccess.DaysSchedule != nil || c.TimeOfAccess.DateSchedule != nil):
							return fmt.Errorf("timeOfAccess still set: %+v", c.TimeOfAccess)
						case c.StepUpCondition != nil && c.StepUpCondition.Factor != "":
							return fmt.Errorf("stepUpCondition still set: %+v", c.StepUpCondition)
						case c.ProfileTimeoutMinutes != nil:
							return fmt.Errorf("profileTimeoutMinutes still set: %d", *c.ProfileTimeoutMinutes)
						}
						return nil
					}),
				),
			},
			{Config: stripped, PlanOnly: true},
			// The same controls with explicit nulls: the text changed, so Terraform updates in
			// place once (Britive is unchanged); after that nothing drifts.
			{
				Config: explicitNulls,
				Check: testAccCheckSecurityPolicyAPI(client, &appID, &policyID, func(p *britive.SecurityPolicy) error {
					if p.Controls.IPAddress == nil || *p.Controls.IPAddress != "10.0.0.1" || p.Controls.ProfileTimeoutMinutes != nil {
						return fmt.Errorf("controls = %+v", p.Controls)
					}
					return nil
				}),
			},
			{Config: explicitNulls, PlanOnly: true},
			// Enabled -> Draft keeps the controls; then the controls are removed.
			{
				Config: draftWithControls,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(addr, "status", "Draft"),
					testAccCheckSecurityPolicyAPI(client, &appID, &policyID, func(p *britive.SecurityPolicy) error {
						if p.Status != "Draft" || p.Controls.IPAddress == nil {
							return fmt.Errorf("status %s, ipAddress %v", p.Status, p.Controls.IPAddress)
						}
						return nil
					}),
				),
			},
			{
				Config: draftNoControls,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckNoResourceAttr(addr, "controls"),
					testAccCheckSecurityPolicyAPI(client, &appID, &policyID, func(p *britive.SecurityPolicy) error {
						if p.Controls.IPAddress != nil && *p.Controls.IPAddress != "" {
							return fmt.Errorf("ipAddress still set: %s", *p.Controls.IPAddress)
						}
						return nil
					}),
				),
			},
			{Config: draftNoControls, PlanOnly: true},
			{
				Config: disabledNoControls,
				Check:  resource.TestCheckResourceAttr(addr, "status", "Disabled"),
			},
			{Config: disabledNoControls, PlanOnly: true},
			// Back to Enabled with the smallest allowed timeout.
			{
				Config: enabledAgain,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(addr, "status", "Enabled"),
					testAccCheckAttrEquals(addr, "policy_id", &policyID),
				),
			},
			// Values only Britive can reject.
			{
				Config:      badPolicy("AT fields policy", `{ profileTimeoutMinutes = 30 }`),
				ExpectError: regexp.MustCompile(`already exists`),
			},
			{
				Config:      badPolicy("AT bad ip", `{ ipAddress = "not-an-ip" }`),
				ExpectError: regexp.MustCompile(`Invalid IP address`),
			},
			{
				Config:      badPolicy("AT bad timezone", `{ timeOfAccess = { daysSchedule = { fromTime = "05:00:00", toTime = "23:00:00", timezone = "Mars/Olympus", days = ["MONDAY"] } } }`),
				ExpectError: regexp.MustCompile(`Error Creating Security Policy`),
			},
			{
				Config:      badPolicy("AT bad factor", `{ stepUpCondition = { factor = "SMS" } }`),
				ExpectError: regexp.MustCompile(`step-up`),
			},
			{
				Config:      badPolicy("AT long timeout", `{ profileTimeoutMinutes = 20000 }`),
				ExpectError: regexp.MustCompile(`Error Creating Security Policy`),
			},
			// The failed creates left nothing behind.
			{
				Config: enabledAgain,
				Check: func(*terraform.State) error {
					policies, err := client.GetSecurityPolicies(appID)
					if err != nil {
						return err
					}
					if len(policies) != 1 {
						return fmt.Errorf("application has %d policies, want 1", len(policies))
					}
					return nil
				},
			},
			// Moving the policy to another application replaces it.
			{
				Config: moved,
				Check: resource.ComposeTestCheckFunc(
					testAccCheckAttrNotEquals(addr, "policy_id", &policyID),
					testAccCheckAttrEquals(addr, "application_id", &app2ID),
					func(*terraform.State) error {
						old, err := client.GetSecurityPolicies(appID)
						if err != nil {
							return err
						}
						if len(old) != 0 {
							return fmt.Errorf("first application still has %d policies", len(old))
						}
						return nil
					},
				),
			},
			{Config: moved, PlanOnly: true},
		},
	})
}

// ---------------------------------------------------------------------------------------------
// britive_application_security_policy_prioritization: policies come and go
// ---------------------------------------------------------------------------------------------

func securityPolicyPrioritizationPolicy(name string) string {
	return fmt.Sprintf(`
	resource "britive_application_security_policy" %[1]q {
		application_id = britive_application.app.id
		policy_name    = "AT prio %[1]s"
		status         = "Draft"
		condition {
			label  = britive_permission_label.sensitivity.name
			values = ["Tier 0"]
		}
	}
	`, name)
}

// securityPolicyPrioritization lists the given policies, highest priority first; with no
// policies the resource has no policy_priority blocks.
func securityPolicyPrioritization(policies ...string) string {
	var b strings.Builder
	b.WriteString(`
	resource "britive_application_security_policy_prioritization" "priority" {
		application_id = britive_application.app.id`)
	for i, p := range policies {
		fmt.Fprintf(&b, `
		policy_priority {
			id       = britive_application_security_policy.%s.policy_id
			priority = %d
		}`, p, i)
	}
	b.WriteString(`
	}
	`)
	return b.String()
}

func TestBritiveApplicationSecurityPolicyPrioritizationLifecycle(t *testing.T) {
	client := testAccBritiveClient(t)
	base := securityPolicyFieldsBase("AT-Britive_SP_Prio", "AT-Britive_SP_Prio")
	priorityAddr := "britive_application_security_policy_prioritization.priority"
	var appID, aID, bID, cID string
	policy := securityPolicyPrioritizationPolicy

	oneListed := base + policy("a") + securityPolicyPrioritization("a")
	addedTogether := base + policy("a") + policy("b") + securityPolicyPrioritization("b", "a")
	unlistedAdded := addedTogether + policy("c")
	removedTogether := base + policy("a") + policy("c") + securityPolicyPrioritization("a")
	noPrioritization := base + policy("a") + policy("c")
	noBlocks := noPrioritization + securityPolicyPrioritization()

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// Prioritization with a single policy.
			{
				Config: oneListed,
				Check: resource.ComposeTestCheckFunc(
					testAccCaptureAttr("britive_application.app", "id", &appID),
					testAccCaptureAttr("britive_application_security_policy.a", "policy_id", &aID),
					testAccCheckSecurityPolicySettings(client, &appID, true, true),
					testAccCheckSecurityPolicyOrder(client, &appID, map[*string]int{&aID: 0}),
				),
			},
			// A policy and its priority block added in the same apply.
			{
				Config: addedTogether,
				Check: resource.ComposeTestCheckFunc(
					testAccCaptureAttr("britive_application_security_policy.b", "policy_id", &bID),
					resource.TestCheckResourceAttr(priorityAddr, "policy_priority.#", "2"),
					testAccCheckSecurityPolicyOrder(client, &appID, map[*string]int{&bID: 0, &aID: 1}),
				),
			},
			// A new policy nobody lists: Britive puts it last, and nothing drifts.
			{
				Config: unlistedAdded,
				Check: resource.ComposeTestCheckFunc(
					testAccCaptureAttr("britive_application_security_policy.c", "policy_id", &cID),
					resource.TestCheckResourceAttr(priorityAddr, "policy_priority.#", "2"),
					testAccCheckSecurityPolicyOrder(client, &appID, map[*string]int{&bID: 0, &aID: 1}),
				),
			},
			{Config: unlistedAdded, PlanOnly: true},
			// A policy and its priority block removed in the same apply.
			{
				Config: removedTogether,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(priorityAddr, "policy_priority.#", "1"),
					testAccCheckSecurityPolicyOrder(client, &appID, map[*string]int{&aID: 0}),
				),
			},
			{Config: removedTogether, PlanOnly: true},
			// Deleting only the prioritization turns it off and keeps the policies.
			{
				Config: noPrioritization,
				Check: resource.ComposeTestCheckFunc(
					testAccCheckSecurityPolicySettings(client, &appID, true, false),
					func(*terraform.State) error {
						policies, err := client.GetSecurityPolicies(appID)
						if err != nil {
							return err
						}
						if len(policies) != 2 {
							return fmt.Errorf("application has %d policies, want 2", len(policies))
						}
						return nil
					},
				),
			},
			// Import is refused while prioritization is off.
			{
				Config:       noBlocks,
				ResourceName: priorityAddr,
				ImportState:  true,
				ImportStateIdFunc: func(*terraform.State) (string, error) {
					return appID, nil
				},
				ExpectError: regexp.MustCompile(`not enabled`),
			},
			// A prioritization without blocks turns it on and keeps Britive's order.
			{
				Config: noBlocks,
				Check: resource.ComposeTestCheckFunc(
					testAccCheckSecurityPolicySettings(client, &appID, true, true),
					resource.TestCheckResourceAttr(priorityAddr, "policy_priority.#", "0"),
					resource.TestCheckResourceAttr(priorityAddr, "policy_priority_enabled", "true"),
				),
			},
			{Config: noBlocks, PlanOnly: true},
		},
	})
}
