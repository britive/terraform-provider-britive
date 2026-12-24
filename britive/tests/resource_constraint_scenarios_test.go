package tests

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/britive/terraform-provider-britive/britive-client-go"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// Fixtures on the test tenant used by the constraint scenarios.
const (
	constraintGCPApplication     = "DO NOT DELETE - GCP TF Plugin"
	constraintGCPAssociationType = "EnvironmentGroup"
	constraintGCPAssociation     = "britive-gdev-cis.net"
	constraintGCPNameRole        = "BigQuery Data Owner"
	constraintGCPNameType        = "bigquery.datasets"
	constraintGCPNameValue       = "my-first-project-310615.dataset2"
	constraintGCPConditionRole   = "Storage Admin"

	constraintAzureApplication     = "DO NOT DELETE - Azure TF Plugin"
	constraintAzureAssociationType = "Environment"
	constraintAzureAssociation     = "Subscription 1"
	constraintAzureConditionRole   = "User Access Administrator"

	// Public built-in role definition IDs (Reader, Storage Blob Data Reader).
	constraintRoleDefinitionA = "acdd72a7-3385-48ef-bd42-f606fba81ae7"
	constraintRoleDefinitionB = "2a2b9908-6ea1-4ae2-8e65-a410df84e7d1"
)

// testAccRoleAssignmentCondition builds a condition that lets profile users
// assign only the given roles, and only to service principals.
func testAccRoleAssignmentCondition(roleDefinitionIDs ...string) string {
	return fmt.Sprintf("((!(ActionMatches{'Microsoft.Authorization/roleAssignments/write'})) OR "+
		"(@Request[Microsoft.Authorization/roleAssignments:RoleDefinitionId] ForAnyOfAnyValues:GuidEquals {%s} AND "+
		"@Request[Microsoft.Authorization/roleAssignments:PrincipalType] ForAnyOfAnyValues:StringEqualsIgnoreCase {'ServicePrincipal'}))",
		strings.Join(roleDefinitionIDs, ", "))
}

func testAccConditionExpression(days int) string {
	return "request.time < timestamp('" + time.Now().AddDate(0, 0, days).UTC().Format("2006-01-02T15:04:05Z") + "')"
}

func testAccConstraintProfileConfig(application, profileName, associationType, association string) string {
	return fmt.Sprintf(`
data "britive_application" "app" {
  name = %q
}

resource "britive_profile" "new" {
  app_container_id    = data.britive_application.app.id
  name                = %q
  description         = "Constraint acceptance test profile"
  expiration_duration = "25m0s"
  associations {
    type  = %q
    value = %q
  }
}
`, application, profileName, associationType, association)
}

// testAccProfileIDFromState captures the profile ID so later steps can call
// the API directly.
func testAccProfileIDFromState(target *string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources["britive_profile.new"]
		if !ok || rs.Primary.ID == "" {
			return errors.New("britive_profile.new not found in state")
		}
		*target = rs.Primary.ID
		return nil
	}
}

// testAccConstraintImportID returns an import ID function. With short=false
// it uses the resource ID (paps/... format); otherwise the short format.
func testAccConstraintImportID(resourceName string, short bool) resource.ImportStateIdFunc {
	return func(s *terraform.State) (string, error) {
		rs, ok := s.RootModule().Resources[resourceName]
		if !ok {
			return "", fmt.Errorf("%s not found in state", resourceName)
		}
		if !short {
			return rs.Primary.ID, nil
		}
		a := rs.Primary.Attributes
		last := a["name"]
		if a["title"] != "" {
			last = a["title"]
		}
		parts := []string{a["profile_id"], a["permission_name"], a["permission_type"], a["constraint_type"]}
		if last != "" {
			parts = append(parts, last)
		}
		return strings.Join(parts, "/"), nil
	}
}

// ─────────────────────────────────────────────────────────────────────────────
// GCP: name constraint and title/expression condition
// ─────────────────────────────────────────────────────────────────────────────

func testAccGCPConstraintConfig(profileName, expression, description string) string {
	descriptionLine := ""
	if description != "" {
		descriptionLine = fmt.Sprintf("  description     = %q\n", description)
	}
	return testAccConstraintProfileConfig(constraintGCPApplication, profileName, constraintGCPAssociationType, constraintGCPAssociation) + fmt.Sprintf(`
resource "britive_profile_permission" "dataset" {
  profile_id      = britive_profile.new.id
  permission_name = %q
  permission_type = "role"
}

resource "britive_constraint" "dataset" {
  profile_id      = britive_profile.new.id
  permission_name = britive_profile_permission.dataset.permission_name
  permission_type = britive_profile_permission.dataset.permission_type
  constraint_type = %q
  name            = %q
}

resource "britive_profile_permission" "storage" {
  profile_id      = britive_profile.new.id
  permission_name = %q
  permission_type = "role"
}

resource "britive_constraint" "storage_condition" {
  profile_id      = britive_profile.new.id
  permission_name = britive_profile_permission.storage.permission_name
  permission_type = britive_profile_permission.storage.permission_type
  constraint_type = "condition"
  title           = "AT Storage Condition"
  expression      = %q
%s}
`, constraintGCPNameRole, constraintGCPNameType, constraintGCPNameValue, constraintGCPConditionRole, expression, descriptionLine)
}

// TestBritiveConstraintGCP covers a GCP name constraint and a GCP
// title/expression condition: create, no-diff plan, import in both formats,
// replacement on change, plan-time rejection of an invalid expression, and
// re-creation after removal outside Terraform.
func TestBritiveConstraintGCP(t *testing.T) {
	profileName := "AT - Constraint GCP Scenarios"
	expression := testAccConditionExpression(2)
	newExpression := testAccConditionExpression(3)
	var profileID string

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// 1. Create both constraints.
			{
				Config: testAccGCPConstraintConfig(profileName, expression, "AT condition description"),
				Check: resource.ComposeTestCheckFunc(
					testAccProfileIDFromState(&profileID),
					resource.TestCheckResourceAttr("britive_constraint.dataset", "constraint_type", constraintGCPNameType),
					resource.TestCheckResourceAttr("britive_constraint.dataset", "name", constraintGCPNameValue),
					resource.TestMatchResourceAttr("britive_constraint.dataset", "id",
						regexp.MustCompile(`^paps/[^/]+/permissions/BigQuery Data Owner/role/constraints/bigquery\.datasets/`+regexp.QuoteMeta(constraintGCPNameValue)+`$`)),
					resource.TestCheckResourceAttr("britive_constraint.storage_condition", "title", "AT Storage Condition"),
					resource.TestCheckResourceAttr("britive_constraint.storage_condition", "expression", expression),
					resource.TestCheckResourceAttr("britive_constraint.storage_condition", "description", "AT condition description"),
					resource.TestCheckNoResourceAttr("britive_constraint.storage_condition", "condition"),
					resource.TestCheckNoResourceAttr("britive_constraint.storage_condition", "condition_version"),
					resource.TestMatchResourceAttr("britive_constraint.storage_condition", "id",
						regexp.MustCompile(`^paps/[^/]+/permissions/Storage Admin/role/constraints/condition/AT Storage Condition$`)),
				),
			},
			// 2. A second plan shows no changes.
			{
				Config:   testAccGCPConstraintConfig(profileName, expression, "AT condition description"),
				PlanOnly: true,
			},
			// 3. Import in both formats.
			{
				ResourceName:      "britive_constraint.dataset",
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateIdFunc: testAccConstraintImportID("britive_constraint.dataset", false),
			},
			{
				ResourceName:      "britive_constraint.dataset",
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateIdFunc: testAccConstraintImportID("britive_constraint.dataset", true),
			},
			{
				ResourceName:      "britive_constraint.storage_condition",
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateIdFunc: testAccConstraintImportID("britive_constraint.storage_condition", false),
			},
			{
				ResourceName:      "britive_constraint.storage_condition",
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateIdFunc: testAccConstraintImportID("britive_constraint.storage_condition", true),
			},
			// 4. Changing the expression and dropping the description replaces
			// the condition; the name constraint is untouched.
			{
				Config: testAccGCPConstraintConfig(profileName, newExpression, ""),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("britive_constraint.storage_condition", plancheck.ResourceActionReplace),
						plancheck.ExpectResourceAction("britive_constraint.dataset", plancheck.ResourceActionNoop),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("britive_constraint.storage_condition", "expression", newExpression),
					resource.TestCheckNoResourceAttr("britive_constraint.storage_condition", "description"),
				),
			},
			// 5. An invalid expression fails at plan; the stored condition is
			// not removed.
			{
				Config:      testAccGCPConstraintConfig(profileName, "request.time <", ""),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`Invalid Condition Expression`),
			},
			// 6. Constraints removed outside Terraform are created again.
			{
				PreConfig: func() {
					client := testAccBritiveClient(t)
					if err := client.DeleteConstraint(profileID, constraintGCPConditionRole, "role", "condition", "AT Storage Condition"); err != nil {
						t.Fatalf("removing condition outside Terraform: %v", err)
					}
					if err := client.DeleteConstraint(profileID, constraintGCPNameRole, "role", constraintGCPNameType, constraintGCPNameValue); err != nil {
						t.Fatalf("removing name constraint outside Terraform: %v", err)
					}
				},
				Config: testAccGCPConstraintConfig(profileName, newExpression, ""),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("britive_constraint.storage_condition", plancheck.ResourceActionCreate),
						plancheck.ExpectResourceAction("britive_constraint.dataset", plancheck.ResourceActionCreate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("britive_constraint.storage_condition", "expression", newExpression),
					resource.TestCheckResourceAttr("britive_constraint.dataset", "name", constraintGCPNameValue),
				),
			},
			// 7. A plan after re-creation shows no changes.
			{
				Config:   testAccGCPConstraintConfig(profileName, newExpression, ""),
				PlanOnly: true,
			},
		},
	})
}

// ─────────────────────────────────────────────────────────────────────────────
// Azure: role assignment condition
// ─────────────────────────────────────────────────────────────────────────────

func testAccAzureConditionConfig(profileName, condition, conditionVersion string) string {
	versionLine := ""
	if conditionVersion != "" {
		versionLine = fmt.Sprintf("  condition_version = %q\n", conditionVersion)
	}
	// The heredoc keeps a trailing newline, as file() usually does; Britive
	// stores the text as sent, so it must not cause a diff.
	return testAccConstraintProfileConfig(constraintAzureApplication, profileName, constraintAzureAssociationType, constraintAzureAssociation) + fmt.Sprintf(`
resource "britive_profile_permission" "uaa" {
  profile_id      = britive_profile.new.id
  permission_name = %q
  permission_type = "role"
}

resource "britive_constraint" "uaa_condition" {
  profile_id      = britive_profile.new.id
  permission_name = britive_profile_permission.uaa.permission_name
  permission_type = britive_profile_permission.uaa.permission_type
  constraint_type = "condition"
  condition       = <<-EOT
    %s
  EOT
%s}
`, constraintAzureConditionRole, condition, versionLine)
}

// TestBritiveConstraintAzureCondition covers an Azure role assignment
// condition: create, default version, no-diff plan, import in both formats,
// in-place update, rejected condition and version, removal outside
// Terraform, import of a missing condition, and destroy.
func TestBritiveConstraintAzureCondition(t *testing.T) {
	profileName := "AT - Constraint Azure Condition Scenarios"
	resourceName := "britive_constraint.uaa_condition"
	condition := testAccRoleAssignmentCondition(constraintRoleDefinitionA)
	newCondition := testAccRoleAssignmentCondition(constraintRoleDefinitionA, constraintRoleDefinitionB)
	var profileID string

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckAzureConditionDestroy(t, &profileID),
		Steps: []resource.TestStep{
			// 1. Create without condition_version: Britive's default is stored.
			{
				Config: testAccAzureConditionConfig(profileName, condition, ""),
				Check: resource.ComposeTestCheckFunc(
					testAccProfileIDFromState(&profileID),
					resource.TestCheckResourceAttr(resourceName, "condition", condition+"\n"),
					resource.TestCheckResourceAttr(resourceName, "condition_version", "2.0"),
					resource.TestCheckResourceAttr(resourceName, "constraint_type", "condition"),
					resource.TestCheckNoResourceAttr(resourceName, "name"),
					resource.TestCheckNoResourceAttr(resourceName, "title"),
					resource.TestCheckNoResourceAttr(resourceName, "expression"),
					resource.TestMatchResourceAttr(resourceName, "id",
						regexp.MustCompile(`^paps/[^/]+/permissions/User Access Administrator/role/constraints/condition$`)),
					testAccCheckAzureConditionAPI(t, &profileID, condition+"\n"),
				),
			},
			// 2. A second plan shows no changes.
			{
				Config:   testAccAzureConditionConfig(profileName, condition, ""),
				PlanOnly: true,
			},
			// 3. Import in both formats.
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateIdFunc: testAccConstraintImportID(resourceName, false),
			},
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateIdFunc: testAccConstraintImportID(resourceName, true),
			},
			// 4. A new condition and an explicit version update in place.
			{
				Config: testAccAzureConditionConfig(profileName, newCondition, "2.0"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "condition", newCondition+"\n"),
					resource.TestCheckResourceAttr(resourceName, "condition_version", "2.0"),
					testAccCheckAzureConditionAPI(t, &profileID, newCondition+"\n"),
				),
			},
			// 5. Removing condition_version from config keeps the stored value.
			{
				Config:   testAccAzureConditionConfig(profileName, newCondition, ""),
				PlanOnly: true,
			},
			// 6. An invalid condition fails at plan, before anything changes.
			{
				Config:      testAccAzureConditionConfig(profileName, "this is not a condition", ""),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`Invalid Condition`),
			},
			// 7. A version Britive does not support fails at apply; the
			// stored condition is left as it was.
			{
				Config:      testAccAzureConditionConfig(profileName, newCondition, "1.0"),
				ExpectError: regexp.MustCompile(`(?i)conditionVersion`),
			},
			{
				Config: testAccAzureConditionConfig(profileName, newCondition, ""),
				Check:  testAccCheckAzureConditionAPI(t, &profileID, newCondition+"\n"),
			},
			// 8. Importing a condition that does not exist gives a clear error.
			{
				PreConfig: func() {
					if err := testAccBritiveClient(t).DeletePermissionCondition(profileID, constraintAzureConditionRole, "role"); err != nil {
						t.Fatalf("removing condition outside Terraform: %v", err)
					}
				},
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateIdFunc: testAccConstraintImportID(resourceName, true),
				ExpectError:       regexp.MustCompile(`No\s+condition\s+found`),
			},
			// 9. The condition removed outside Terraform is created again.
			{
				Config: testAccAzureConditionConfig(profileName, newCondition, ""),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionCreate),
					},
				},
				Check: testAccCheckAzureConditionAPI(t, &profileID, newCondition+"\n"),
			},
		},
	})
}

// testAccCheckAzureConditionAPI checks the condition Britive has stored.
func testAccCheckAzureConditionAPI(t *testing.T, profileID *string, want string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		got, err := testAccBritiveClient(t).GetPermissionCondition(*profileID, constraintAzureConditionRole, "role")
		if err != nil {
			return fmt.Errorf("reading condition from Britive: %w", err)
		}
		if got.Condition != want {
			return fmt.Errorf("stored condition = %q, want %q", got.Condition, want)
		}
		if got.ConditionVersion != "2.0" {
			return fmt.Errorf("stored condition version = %q, want %q", got.ConditionVersion, "2.0")
		}
		return nil
	}
}

// testAccCheckAzureConditionDestroy checks that no condition is left after
// destroy (the profile itself is deleted too, which also counts as gone).
func testAccCheckAzureConditionDestroy(t *testing.T, profileID *string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		if *profileID == "" {
			return nil
		}
		_, err := testAccBritiveClient(t).GetPermissionCondition(*profileID, constraintAzureConditionRole, "role")
		if errors.Is(err, britive.ErrNotFound) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("checking condition after destroy: %w", err)
		}
		return errors.New("condition still exists after destroy")
	}
}

// ─────────────────────────────────────────────────────────────────────────────
// A condition body on a role that uses title/expression conditions
// ─────────────────────────────────────────────────────────────────────────────

// TestBritiveConstraintConditionOnTitleExpressionRole checks that a
// condition body on a role that uses title/expression conditions fails at
// plan with a hint to use title, expression and description.
func TestBritiveConstraintConditionOnTitleExpressionRole(t *testing.T) {
	profileName := "AT - Constraint Wrong Condition Kind"
	config := testAccConstraintProfileConfig(constraintGCPApplication, profileName, constraintGCPAssociationType, constraintGCPAssociation) + fmt.Sprintf(`
resource "britive_profile_permission" "storage" {
  profile_id      = britive_profile.new.id
  permission_name = %q
  permission_type = "role"
}
`, constraintGCPConditionRole)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{Config: config},
			{
				Config: config + fmt.Sprintf(`
resource "britive_constraint" "wrong" {
  profile_id      = britive_profile.new.id
  permission_name = britive_profile_permission.storage.permission_name
  permission_type = britive_profile_permission.storage.permission_type
  constraint_type = "condition"
  condition       = %q
}
`, testAccConditionExpression(2)),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`(?s)Invalid Condition.*set\s+title,\s+expression\s+and\s+description`),
			},
		},
	})
}

// ─────────────────────────────────────────────────────────────────────────────
// Configuration rules checked before any API call
// ─────────────────────────────────────────────────────────────────────────────

func testAccConstraintRuleConfig(body string) string {
	return fmt.Sprintf(`
resource "britive_constraint" "rule" {
  profile_id      = "placeholder-profile"
  permission_name = "placeholder-permission"
  permission_type = "role"
%s
}
`, body)
}

// TestBritiveConstraintConfigRules covers the configuration combinations the
// provider rejects during validate.
func TestBritiveConstraintConfigRules(t *testing.T) {
	cases := []struct {
		name string
		body string
		want string
	}{
		{
			name: "condition with a non-condition constraint type",
			body: `  constraint_type = "bigquery.datasets"
  condition       = "some condition"`,
			want: `(?s)'condition' requires\s+constraint_type\s+=\s+"condition"`,
		},
		{
			name: "condition_version without condition",
			body: `  constraint_type   = "condition"
  title             = "t"
  expression        = "e"
  condition_version = "2.0"`,
			want: `(?s)'condition_version' can only be set together\s+with\s+'condition'`,
		},
		{
			name: "condition with title and expression",
			body: `  constraint_type = "condition"
  condition       = "some condition"
  title           = "t"
  expression      = "e"`,
			want: `Invalid Attribute Combination`,
		},
		{
			name: "condition with name",
			body: `  constraint_type = "condition"
  condition       = "some condition"
  name            = "n"`,
			want: `Invalid Attribute Combination`,
		},
		{
			name: "condition constraint with nothing set",
			body: `  constraint_type = "condition"`,
			want: `needs either 'condition'`,
		},
		{
			name: "title without expression",
			body: `  constraint_type = "condition"
  title           = "t"`,
			want: `needs either 'condition'`,
		},
		{
			name: "expression without title",
			body: `  constraint_type = "condition"
  expression      = "e"
  description     = "d"`,
			want: `needs either 'condition'`,
		},
		{
			name: "name with title",
			body: `  constraint_type = "bigquery.datasets"
  name            = "n"
  title           = "t"`,
			want: `(?s)If 'name' is set, then 'title', 'expression', and 'description'\s+cannot be\s+set`,
		},
		{
			name: "empty condition",
			body: `  constraint_type = "condition"
  condition       = ""`,
			want: `(?s)condition.*at least 1`,
		},
		{
			name: "empty condition_version",
			body: `  constraint_type   = "condition"
  condition         = "some condition"
  condition_version = ""`,
			want: `(?s)condition_version.*at least 1`,
		},
	}

	steps := make([]resource.TestStep, 0, len(cases))
	for _, c := range cases {
		steps = append(steps, resource.TestStep{
			Config:      testAccConstraintRuleConfig(c.body),
			PlanOnly:    true,
			ExpectError: regexp.MustCompile(c.want),
		})
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps:                    steps,
	})
}
