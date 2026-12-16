package tests

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/britive/terraform-provider-britive/britive-client-go"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// These tests cover configurations Britive would reject only after the identity exists, or would
// accept while breaking its own rules. The provider must reject them at plan, so nothing is created;
// each test checks afterwards that no identity with its name was left in Britive.

func testAccServiceIdentityPlanError(t *testing.T, name, config string, expected *regexp.Regexp) {
	client := testAccServiceIdentityClient()
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckServiceIdentityNameAbsent(client, name),
		Steps: []resource.TestStep{
			{Config: config, PlanOnly: true, ExpectNonEmptyPlan: true, ExpectError: expected},
		},
	})
}

// TestBritiveServiceIdentityAttributeNameCase: names are case-sensitive, with a suggestion.
func TestBritiveServiceIdentityAttributeNameCase(t *testing.T) {
	name := "AT_Britive_SI_Attribute_Case"
	testAccServiceIdentityPlanError(t, name, fmt.Sprintf(`
	resource "britive_service_identity" "case" {
		name = %q
		attribute {
			name  = %q
			value = "v1"
		}
	}`, name, strings.ToLower(serviceIdentityTestAttribute)),
		testAccServiceIdentityError(fmt.Sprintf("Did you mean %q", serviceIdentityTestAttribute)))
}

// TestBritiveServiceIdentityAttributeNotForServiceIdentities: an attribute service identities
// cannot use is rejected by plan (Britive rejects it only after the identity is created).
func TestBritiveServiceIdentityAttributeNotForServiceIdentities(t *testing.T) {
	client := testAccServiceIdentityClient()
	if client == nil {
		t.Skip("BRITIVE_TENANT and BRITIVE_TOKEN not set; skipping test that looks up attributes")
	}
	attributes, err := client.GetUserAttributes()
	if err != nil {
		t.Fatal(err)
	}
	var userOnly string
	for _, a := range attributes {
		if len(a.IdentityTypes) > 0 && !testAccContains(a.IdentityTypes, britive.ServiceIdentityUserType) && strings.TrimSpace(a.Name) == a.Name && a.Name != "" {
			userOnly = a.Name
			break
		}
	}
	if userOnly == "" {
		t.Skip("no identity attribute on this tenant is unavailable to service identities")
	}
	name := "AT_Britive_SI_Attribute_Type"
	testAccServiceIdentityPlanError(t, name, fmt.Sprintf(`
	resource "britive_service_identity" "type" {
		name = %q
		attribute {
			name  = %q
			value = "v1"
		}
	}`, name, userOnly), testAccServiceIdentityError("not by service identities"))
}

// TestBritiveServiceIdentityNameWithPercent: lookups by name (data source and import) find a name
// containing "%". Fails until Britive treats "%" in searchText as a literal (PAB-27383).
func TestBritiveServiceIdentityNameWithPercent(t *testing.T) {
	name := "AT_Britive_SI_100%_Percent"
	resourceName := "britive_service_identity.percent"
	client := testAccServiceIdentityClient()

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckBritiveServiceIdentityDestroy(client),
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
				resource "britive_service_identity" "percent" {
					name = %q
				}
				data "britive_service_identity" "percent" {
					name = britive_service_identity.percent.name
				}`, name),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrPair("data.britive_service_identity.percent", "id", resourceName, "id"),
				),
			},
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateId:     "service-identities/name/" + name,
				ImportStateVerify: true,
			},
		},
	})
}

// TestBritiveServiceIdentityNameLookupCase: Britive keeps names unique ignoring case, but lookups by
// name are exact; a lookup in another case suggests the right spelling.
func TestBritiveServiceIdentityNameLookupCase(t *testing.T) {
	name := "AT_Britive_SI_Lookup_Case"
	client := testAccServiceIdentityClient()

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckBritiveServiceIdentityDestroy(client),
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
				resource "britive_service_identity" "lookup" {
					name = %q
				}`, name),
			},
			{
				Config: fmt.Sprintf(`
				resource "britive_service_identity" "lookup" {
					name = %q
				}
				data "britive_service_identity" "lower" {
					name = %q
				}`, name, strings.ToLower(name)),
				ExpectError: testAccServiceIdentityError(fmt.Sprintf("Did you mean %q", name)),
			},
		},
	})
}

// TestBritiveServiceIdentityFederatedChecks: federated settings Britive would reject only after the
// identity exists are rejected by plan.
func TestBritiveServiceIdentityFederatedChecks(t *testing.T) {
	idpName, mappingAttribute := testAccWorkloadIdentityProviderEnv(t)
	name := "AT_Britive_SI_Federated_Checks"

	config := func(idpID, body string) string {
		return testAccServiceIdentityFederatedConfig(name, idpName, fmt.Sprintf(`
		federated {
			identity_provider_id = %s
			token_duration       = 300
			%s
		}`, idpID, body))
	}
	mapping := func(attribute string, values ...string) string {
		return fmt.Sprintf(`
			mapping_attribute {
				name   = %q
				values = %s
			}`, attribute, testAccHCLList(values))
	}
	idp := "data.britive_workload_identity_provider.idp.id"

	t.Run("unknown provider", func(t *testing.T) {
		testAccServiceIdentityPlanError(t, name, config(`"999999"`, mapping(mappingAttribute, "u1")),
			testAccServiceIdentityError("No workload identity provider has the ID 999999"))
	})
	t.Run("mapping attribute name case", func(t *testing.T) {
		testAccServiceIdentityPlanError(t, name, config(idp, mapping(strings.ToLower(mappingAttribute), "u1")),
			testAccServiceIdentityError(fmt.Sprintf("Did you mean %q", mappingAttribute)))
	})
	t.Run("attribute the provider does not map", func(t *testing.T) {
		testAccServiceIdentityPlanError(t, name, config(idp, mapping(mappingAttribute, "u1")+mapping(serviceIdentityTestAttribute, "x")),
			testAccServiceIdentityError(fmt.Sprintf("does not map attribute %q", serviceIdentityTestAttribute)))
	})
	t.Run("mapped attribute missing", func(t *testing.T) {
		testAccServiceIdentityPlanError(t, name, config(idp, mapping(serviceIdentityTestAttribute, "x")),
			testAccServiceIdentityError(fmt.Sprintf("maps attribute %q, so federated needs a mapping_attribute block", mappingAttribute)))
	})
	t.Run("attribute set twice", func(t *testing.T) {
		testAccServiceIdentityPlanError(t, name, testAccServiceIdentityFederatedConfig(name, idpName, fmt.Sprintf(`
		attribute {
			name  = %[1]q
			value = "u1"
		}
		federated {
			identity_provider_id = %[2]s
			token_duration       = 300
			%[3]s
		}`, mappingAttribute, idp, mapping(mappingAttribute, "u1"))),
			testAccServiceIdentityError("is set in an attribute block and in federated.mapping_attribute"))
	})
}

// TestBritiveServiceIdentityFailedCreateIsTracked: when Britive rejects a step after the identity
// is created (here an owner that does not exist), Terraform keeps track of the identity and destroys
// it, instead of leaving it behind in Britive.
func TestBritiveServiceIdentityFailedCreateIsTracked(t *testing.T) {
	name := "AT_Britive_SI_Failed_Create"
	client := testAccServiceIdentityClient()

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: resource.ComposeTestCheckFunc(
			testAccCheckBritiveServiceIdentityDestroy(client),
			testAccCheckServiceIdentityNameAbsent(client, name),
		),
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
				resource "britive_service_identity" "failed" {
					name = %q
					owner_user {
						name = "at-britive-no-such-user-0000"
					}
				}`, name),
				ExpectError: regexp.MustCompile(`(?s)(Failed to save owners|Invalid owner or On Behalf Of entry)`),
			},
		},
	})
}

func testAccContains(list []string, value string) bool {
	for _, v := range list {
		if v == value {
			return true
		}
	}
	return false
}

func testAccHCLList(values []string) string {
	quoted := make([]string, len(values))
	for i, v := range values {
		quoted[i] = fmt.Sprintf("%q", v)
	}
	return "[" + strings.Join(quoted, ", ") + "]"
}
