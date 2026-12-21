package tests

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/britive/terraform-provider-britive/britive-client-go"
	"github.com/britive/terraform-provider-britive/britive/helpers/errs"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// Fixtures that must exist on the test tenant and must never be deleted:
//   - serviceIdentityTestUsername: an existing user, used as owner and On Behalf Of user
//     (BRITIVE_TEST_SERVICE_IDENTITY_USERNAME, default britiveprovideracceptancetest).
//   - serviceIdentityTestAttribute: a single-valued identity attribute service identities can use.
//   - BRITIVE_TEST_SERVICE_IDENTITY_MULTI_VALUED_ATTRIBUTE: a multi-valued one, other than the
//     mapping attribute below; tests that need it are skipped when it is not set.
//   - A workload identity provider that maps exactly one attribute, named by
//     BRITIVE_TEST_WORKLOAD_IDP_NAME, and that attribute, named by
//     BRITIVE_TEST_WORKLOAD_MAPPING_ATTRIBUTE. Every britive_service_identity needs a federated
//     block, so every test that creates one is skipped when these are not set.
const (
	serviceIdentityTestAttribute = "Manager Id"
	serviceIdentityResourceType  = "britive_service_identity"
)

// serviceIdentityTestUsername is the fixture user; BRITIVE_TEST_SERVICE_IDENTITY_USERNAME overrides
// it on tenants without the default one.
var serviceIdentityTestUsername = testAccEnvOrDefault("BRITIVE_TEST_SERVICE_IDENTITY_USERNAME", "britiveprovideracceptancetest")

func testAccEnvOrDefault(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

// testAccMultiValuedAttribute returns a multi-valued identity attribute that service identities
// can use, named by BRITIVE_TEST_SERVICE_IDENTITY_MULTI_VALUED_ATTRIBUTE, or skips the test.
func testAccMultiValuedAttribute(t *testing.T) string {
	name := os.Getenv("BRITIVE_TEST_SERVICE_IDENTITY_MULTI_VALUED_ATTRIBUTE")
	if name == "" {
		t.Skip("BRITIVE_TEST_SERVICE_IDENTITY_MULTI_VALUED_ATTRIBUTE not set; skipping test that needs a multi-valued attribute")
	}
	if name == os.Getenv("BRITIVE_TEST_WORKLOAD_MAPPING_ATTRIBUTE") {
		t.Skip("BRITIVE_TEST_SERVICE_IDENTITY_MULTI_VALUED_ATTRIBUTE is the workload mapping attribute, which cannot also be a custom attribute; skipping")
	}
	return name
}

// testAccFederatedPlaceholder in a test configuration is replaced by testAccServiceIdentityTest
// with a federated block for the fixture workload identity provider.
const testAccFederatedPlaceholder = "__FEDERATED__"

// testAccServiceIdentityTest runs resource.Test after replacing testAccFederatedPlaceholder in each
// step's configuration with a federated block for the fixture workload identity provider, and
// adding that provider's data source. A test that uses the placeholder is skipped when the fixture
// is not configured.
func testAccServiceIdentityTest(t *testing.T, tc resource.TestCase) {
	t.Helper()
	for i := range tc.Steps {
		if strings.Contains(tc.Steps[i].Config, testAccFederatedPlaceholder) {
			tc.Steps[i].Config = testAccWithFederatedFixture(t, tc.Steps[i].Config)
		}
	}
	resource.Test(t, tc)
}

func testAccWithFederatedFixture(t *testing.T, config string) string {
	idpName, mappingAttribute := testAccWorkloadIdentityProviderEnv(t)
	block := fmt.Sprintf(`
		federated {
			identity_provider_id = data.britive_workload_identity_provider.fixture.id
			token_duration       = 300

			mapping_attribute {
				name   = %q
				values = ["at-workload-fixture"]
			}
		}`, mappingAttribute)
	return fmt.Sprintf(`
	data "britive_workload_identity_provider" "fixture" {
		name = %q
	}
	`, idpName) + strings.ReplaceAll(config, testAccFederatedPlaceholder, block)
}

// testAccServiceIdentityError matches an error message whose words Terraform may have wrapped
// onto several lines.
func testAccServiceIdentityError(message string) *regexp.Regexp {
	words := strings.Fields(message)
	for i, w := range words {
		words[i] = regexp.QuoteMeta(w)
	}
	return regexp.MustCompile(`(?s)` + strings.Join(words, `\s+`))
}

// testAccServiceIdentityClient returns an API client when BRITIVE_TENANT and BRITIVE_TOKEN are
// set, or nil when the provider is configured from ~/.britive/tf.config instead. Checks against
// Britive itself are skipped without a client.
func testAccServiceIdentityClient() *britive.Client {
	tenant := os.Getenv("BRITIVE_TENANT")
	token := os.Getenv("BRITIVE_TOKEN")
	if tenant == "" || token == "" {
		return nil
	}
	if !strings.Contains(tenant, "://") {
		tenant = "https://" + tenant
	}
	client, err := britive.NewClient(fmt.Sprintf("%s/api", strings.TrimSuffix(tenant, "/")), token, testVersion, 0)
	if err != nil {
		return nil
	}
	return client
}

// testAccServiceIdentityNotFound matches the error for an ID that is not a service identity.
var testAccServiceIdentityNotFound = regexp.MustCompile(`(?s)(Service identity not found|Failed to read service identity)`)

// ---------------------------------------------------------------------------------------------
// Resource: create, update and destroy
// ---------------------------------------------------------------------------------------------

// TestBritiveServiceIdentityMinimal creates an identity with only a name and the federated block,
// then checks the defaults, that a plan shows no change, and the three import formats.
func TestBritiveServiceIdentityMinimal(t *testing.T) {
	name := "AT_Britive_Service_Identity_Minimal"
	resourceName := "britive_service_identity.minimal"
	client := testAccServiceIdentityClient()

	testAccServiceIdentityTest(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckBritiveServiceIdentityDestroy(client),
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
				resource "britive_service_identity" "minimal" {
					name = %q
					__FEDERATED__
				}`, name),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckBritiveServiceIdentityExists(resourceName),
					testAccCheckBritiveServiceIdentityInBritive(client, resourceName, name, false),
					resource.TestCheckResourceAttr(resourceName, "name", name),
					resource.TestCheckResourceAttr(resourceName, "disabled", "false"),
					resource.TestCheckNoResourceAttr(resourceName, "description"),
					resource.TestCheckNoResourceAttr(resourceName, "business_use"),
					resource.TestCheckNoResourceAttr(resourceName, "category"),
					resource.TestCheckResourceAttr(resourceName, "owner_user.#", "0"),
					resource.TestCheckResourceAttr(resourceName, "owner_tag.#", "0"),
					resource.TestCheckResourceAttr(resourceName, "delegate_user.#", "0"),
					resource.TestCheckResourceAttr(resourceName, "delegate_tag.#", "0"),
					resource.TestCheckResourceAttr(resourceName, "attribute.#", "0"),
					resource.TestCheckResourceAttrSet(resourceName, "federated.identity_provider_id"),
					// The removed Static-only attributes are gone.
					resource.TestCheckNoResourceAttr(resourceName, "service_identity_type"),
					resource.TestCheckNoResourceAttr(resourceName, "token_status"),
				),
			},
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateIdFunc: testAccServiceIdentityImportID(resourceName, "service-identities/"),
				ImportStateVerify: true,
			},
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateId:     "service-identities/name/" + name,
				ImportStateVerify: true,
			},
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateIdFunc: testAccServiceIdentityImportID(resourceName, ""),
				ImportStateVerify: true,
			},
		},
	})
}

// TestBritiveServiceIdentity creates an identity with every field and every block type, updates
// every field, disables it, re-enables it and removes everything optional.
func TestBritiveServiceIdentity(t *testing.T) {
	name := "AT_Britive_Service_Identity_Test"
	updatedName := "AT_Britive_Service_Identity_Test_Updated"
	tagName := "AT - Britive Service Identity Owner Tag"
	resourceName := "britive_service_identity.new"
	client := testAccServiceIdentityClient()

	testAccServiceIdentityTest(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckBritiveServiceIdentityDestroy(client),
		Steps: []resource.TestStep{
			// Create with every field. Each owner/On Behalf Of form is used: name only, id only, both.
			{
				Config: testAccServiceIdentityConfig(name, tagName, `
					description  = "Created by acceptance test"
					business_use = "Acceptance testing"
					category     = "test"

					owner_user {
						name = data.britive_user.fixture.name
					}

					owner_tag {
						id = britive_tag.si.id
					}

					delegate_user {
						name = data.britive_user.fixture.name
						id   = data.britive_user.fixture.user_id
					}

					delegate_tag {
						name = britive_tag.si.name
					}

					attribute {
						name  = __ATTRIBUTE__
						value = "mgr-001"
					}`),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckBritiveServiceIdentityExists(resourceName),
					testAccCheckBritiveServiceIdentityInBritive(client, resourceName, name, false),
					resource.TestCheckResourceAttr(resourceName, "name", name),
					resource.TestCheckResourceAttr(resourceName, "description", "Created by acceptance test"),
					resource.TestCheckResourceAttr(resourceName, "business_use", "Acceptance testing"),
					resource.TestCheckResourceAttr(resourceName, "category", "test"),
					resource.TestCheckResourceAttr(resourceName, "disabled", "false"),
					resource.TestCheckResourceAttrSet(resourceName, "federated.identity_provider_id"),
					resource.TestCheckResourceAttr(resourceName, "owner_user.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "owner_user.0.name", serviceIdentityTestUsername),
					resource.TestCheckNoResourceAttr(resourceName, "owner_user.0.id"),
					resource.TestCheckResourceAttr(resourceName, "owner_tag.#", "1"),
					resource.TestCheckResourceAttrPair(resourceName, "owner_tag.0.id", "britive_tag.si", "id"),
					resource.TestCheckNoResourceAttr(resourceName, "owner_tag.0.name"),
					resource.TestCheckResourceAttr(resourceName, "delegate_user.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "delegate_user.0.name", serviceIdentityTestUsername),
					resource.TestCheckResourceAttrPair(resourceName, "delegate_user.0.id", "data.britive_user.fixture", "user_id"),
					resource.TestCheckResourceAttr(resourceName, "delegate_tag.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "delegate_tag.0.name", tagName),
					resource.TestCheckResourceAttr(resourceName, "attribute.#", "1"),
					resource.TestCheckTypeSetElemNestedAttrs(resourceName, "attribute.*", map[string]string{"name": serviceIdentityTestAttribute, "value": "mgr-001"}),
				),
			},
			// Update every field, rename, disable, switch owner_user to id, drop owner_tag and
			// change the attribute value. The identity must keep its ID.
			{
				Config: testAccServiceIdentityConfig(updatedName, tagName, `
					description  = "Updated by acceptance test"
					business_use = "Acceptance testing updated"
					category     = "test-updated"
					disabled     = true

					owner_user {
						id = data.britive_user.fixture.user_id
					}

					delegate_user {
						name = data.britive_user.fixture.name
					}

					delegate_tag {
						id = britive_tag.si.id
					}

					attribute {
						name  = __ATTRIBUTE__
						value = "mgr-002"
					}`),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckBritiveServiceIdentityInBritive(client, resourceName, updatedName, true),
					resource.TestCheckResourceAttr(resourceName, "name", updatedName),
					resource.TestCheckResourceAttr(resourceName, "description", "Updated by acceptance test"),
					resource.TestCheckResourceAttr(resourceName, "business_use", "Acceptance testing updated"),
					resource.TestCheckResourceAttr(resourceName, "category", "test-updated"),
					resource.TestCheckResourceAttr(resourceName, "disabled", "true"),
					resource.TestCheckResourceAttr(resourceName, "owner_user.#", "1"),
					resource.TestCheckResourceAttrPair(resourceName, "owner_user.0.id", "data.britive_user.fixture", "user_id"),
					resource.TestCheckNoResourceAttr(resourceName, "owner_user.0.name"),
					resource.TestCheckResourceAttr(resourceName, "owner_tag.#", "0"),
					resource.TestCheckResourceAttr(resourceName, "delegate_user.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "delegate_tag.#", "1"),
					resource.TestCheckResourceAttrPair(resourceName, "delegate_tag.0.id", "britive_tag.si", "id"),
					resource.TestCheckResourceAttr(resourceName, "attribute.#", "1"),
					resource.TestCheckTypeSetElemNestedAttrs(resourceName, "attribute.*", map[string]string{"name": serviceIdentityTestAttribute, "value": "mgr-002"}),
				),
			},
			// Import while disabled.
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateIdFunc: testAccServiceIdentityImportID(resourceName, "service-identities/"),
				ImportStateVerify: true,
				// Import saves owner and On Behalf Of entries by id; the configuration uses names.
				ImportStateVerifyIgnore: []string{"owner_user", "owner_tag", "delegate_user", "delegate_tag"},
			},
			// Re-enable and remove every optional field and block (federated is required).
			{
				Config: testAccServiceIdentityConfig(updatedName, tagName, ""),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckBritiveServiceIdentityInBritive(client, resourceName, updatedName, false),
					resource.TestCheckResourceAttr(resourceName, "disabled", "false"),
					resource.TestCheckNoResourceAttr(resourceName, "description"),
					resource.TestCheckNoResourceAttr(resourceName, "business_use"),
					resource.TestCheckNoResourceAttr(resourceName, "category"),
					resource.TestCheckResourceAttr(resourceName, "owner_user.#", "0"),
					resource.TestCheckResourceAttr(resourceName, "owner_tag.#", "0"),
					resource.TestCheckResourceAttr(resourceName, "delegate_user.#", "0"),
					resource.TestCheckResourceAttr(resourceName, "delegate_tag.#", "0"),
					resource.TestCheckResourceAttr(resourceName, "attribute.#", "0"),
				),
			},
		},
	})
}

// TestBritiveServiceIdentityCreateDisabled creates a disabled identity, then enables it.
func TestBritiveServiceIdentityCreateDisabled(t *testing.T) {
	name := "AT_Britive_Service_Identity_Disabled"
	resourceName := "britive_service_identity.disabled"
	client := testAccServiceIdentityClient()

	config := func(disabled bool) string {
		return fmt.Sprintf(`
		resource "britive_service_identity" "disabled" {
			name     = %q
			__FEDERATED__
			disabled = %t
		}`, name, disabled)
	}

	testAccServiceIdentityTest(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckBritiveServiceIdentityDestroy(client),
		Steps: []resource.TestStep{
			{
				Config: config(true),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckBritiveServiceIdentityInBritive(client, resourceName, name, true),
					resource.TestCheckResourceAttr(resourceName, "disabled", "true"),
				),
			},
			{
				Config: config(false),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckBritiveServiceIdentityInBritive(client, resourceName, name, false),
					resource.TestCheckResourceAttr(resourceName, "disabled", "false"),
				),
			},
		},
	})
}

// TestBritiveServiceIdentityMultiValuedAttributeAndSameUserTwice uses two values of the same
// attribute, and the same user as both owner and On Behalf Of user, which is allowed.
func TestBritiveServiceIdentityMultiValuedAttributeAndSameUserTwice(t *testing.T) {
	name := "AT_Britive_Service_Identity_Multi"
	resourceName := "britive_service_identity.multi"
	client := testAccServiceIdentityClient()
	multiValued := testAccMultiValuedAttribute(t)

	testAccServiceIdentityTest(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckBritiveServiceIdentityDestroy(client),
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
				resource "britive_service_identity" "multi" {
					name = %[1]q
					__FEDERATED__

					owner_user {
						name = %[2]q
					}

					delegate_user {
						name = %[2]q
					}

					attribute {
						name  = %[3]q
						value = "value-a"
					}

					attribute {
						name  = %[3]q
						value = "value-b"
					}
				}`, name, serviceIdentityTestUsername, multiValued),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckBritiveServiceIdentityExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "owner_user.0.name", serviceIdentityTestUsername),
					resource.TestCheckResourceAttr(resourceName, "delegate_user.0.name", serviceIdentityTestUsername),
					resource.TestCheckResourceAttr(resourceName, "attribute.#", "2"),
					resource.TestCheckTypeSetElemNestedAttrs(resourceName, "attribute.*", map[string]string{"name": multiValued, "value": "value-a"}),
					resource.TestCheckTypeSetElemNestedAttrs(resourceName, "attribute.*", map[string]string{"name": multiValued, "value": "value-b"}),
				),
			},
		},
	})
}

// TestBritiveServiceIdentityForEachDynamic creates identities with count and dynamic owner
// blocks whose number Terraform cannot know during validate. (The test framework cannot check
// for_each instances by key, so count is used; the provider sees the same unknown block list.)
func TestBritiveServiceIdentityForEachDynamic(t *testing.T) {
	client := testAccServiceIdentityClient()

	testAccServiceIdentityTest(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckBritiveServiceIdentityDestroy(client),
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
				data "britive_user" "fixture" {
					name = %[1]q
				}

				locals {
					identities = [
						{ name = "AT_Britive_Service_Identity_Dyn_A", owners = [data.britive_user.fixture.name] },
						{ name = "AT_Britive_Service_Identity_Dyn_B", owners = [] },
					]
				}

				resource "britive_service_identity" "dyn" {
					count = length(local.identities)
					name  = local.identities[count.index].name
					__FEDERATED__

					dynamic "owner_user" {
						for_each = local.identities[count.index].owners
						content {
							name = owner_user.value
						}
					}
				}`, serviceIdentityTestUsername),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("britive_service_identity.dyn.0", "name", "AT_Britive_Service_Identity_Dyn_A"),
					resource.TestCheckResourceAttr("britive_service_identity.dyn.0", "owner_user.#", "1"),
					resource.TestCheckResourceAttr("britive_service_identity.dyn.0", "owner_user.0.name", serviceIdentityTestUsername),
					resource.TestCheckResourceAttr("britive_service_identity.dyn.1", "name", "AT_Britive_Service_Identity_Dyn_B"),
					resource.TestCheckResourceAttr("britive_service_identity.dyn.1", "owner_user.#", "0"),
				),
			},
		},
	})
}

// TestBritiveServiceIdentityDisappears deletes the identity outside Terraform; the next plan must
// create it again instead of failing.
func TestBritiveServiceIdentityDisappears(t *testing.T) {
	client := testAccServiceIdentityClient()
	if client == nil {
		t.Skip("BRITIVE_TENANT and BRITIVE_TOKEN not set; skipping test that deletes through the API")
	}
	name := "AT_Britive_Service_Identity_Disappears"
	resourceName := "britive_service_identity.gone"

	testAccServiceIdentityTest(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckBritiveServiceIdentityDestroy(client),
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
				resource "britive_service_identity" "gone" {
					name = %q
					__FEDERATED__
				}`, name),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckBritiveServiceIdentityExists(resourceName),
					testAccDeleteServiceIdentityOutsideTerraform(client, resourceName),
				),
				ExpectNonEmptyPlan: true,
			},
		},
	})
}

// TestBritiveServiceIdentityFieldUpdates changes one field at a time, from not set, to set, to
// changed, to an explicit empty value, to removed. Every other field must stay as it was, and
// every step must plan no further change after apply.
func TestBritiveServiceIdentityFieldUpdates(t *testing.T) {
	name := "AT_Britive_Service_Identity_Fields"
	renamed := "AT_Britive_Service_Identity_Fields_Renamed"
	resourceName := "britive_service_identity.fields"
	client := testAccServiceIdentityClient()
	var id string

	config := func(name, body string) string {
		return fmt.Sprintf(`
		resource "britive_service_identity" "fields" {
			name = %q
			__FEDERATED__
			%s
		}`, name, body)
	}
	unchanged := func() resource.TestCheckFunc { return testAccCheckServiceIdentityIDUnchanged(resourceName, &id) }

	testAccServiceIdentityTest(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckBritiveServiceIdentityDestroy(client),
		Steps: []resource.TestStep{
			// Nothing optional set.
			{
				Config: config(name, ""),
				Check: resource.ComposeTestCheckFunc(
					testAccSaveServiceIdentityID(resourceName, &id),
					resource.TestCheckNoResourceAttr(resourceName, "description"),
					resource.TestCheckNoResourceAttr(resourceName, "business_use"),
					resource.TestCheckNoResourceAttr(resourceName, "category"),
					resource.TestCheckResourceAttr(resourceName, "disabled", "false"),
				),
			},
			// Add description only.
			{
				Config: config(name, `description = "first description"`),
				Check: resource.ComposeTestCheckFunc(
					unchanged(),
					resource.TestCheckResourceAttr(resourceName, "description", "first description"),
					resource.TestCheckNoResourceAttr(resourceName, "business_use"),
					resource.TestCheckNoResourceAttr(resourceName, "category"),
				),
			},
			// Add business_use and category; description unchanged.
			{
				Config: config(name, `
					description  = "first description"
					business_use = "first business use"
					category     = "first-category"`),
				Check: resource.ComposeTestCheckFunc(
					unchanged(),
					resource.TestCheckResourceAttr(resourceName, "description", "first description"),
					resource.TestCheckResourceAttr(resourceName, "business_use", "first business use"),
					resource.TestCheckResourceAttr(resourceName, "category", "first-category"),
				),
			},
			// Change description only.
			{
				Config: config(name, `
					description  = "second description"
					business_use = "first business use"
					category     = "first-category"`),
				Check: resource.ComposeTestCheckFunc(
					unchanged(),
					resource.TestCheckResourceAttr(resourceName, "description", "second description"),
					resource.TestCheckResourceAttr(resourceName, "business_use", "first business use"),
					resource.TestCheckResourceAttr(resourceName, "category", "first-category"),
				),
			},
			// Change business_use only.
			{
				Config: config(name, `
					description  = "second description"
					business_use = "second business use"
					category     = "first-category"`),
				Check: resource.ComposeTestCheckFunc(
					unchanged(),
					resource.TestCheckResourceAttr(resourceName, "description", "second description"),
					resource.TestCheckResourceAttr(resourceName, "business_use", "second business use"),
					resource.TestCheckResourceAttr(resourceName, "category", "first-category"),
				),
			},
			// Change category only.
			{
				Config: config(name, `
					description  = "second description"
					business_use = "second business use"
					category     = "second-category"`),
				Check: resource.ComposeTestCheckFunc(
					unchanged(),
					resource.TestCheckResourceAttr(resourceName, "business_use", "second business use"),
					resource.TestCheckResourceAttr(resourceName, "category", "second-category"),
				),
			},
			// Rename only; the identity keeps its ID.
			{
				Config: config(renamed, `
					description  = "second description"
					business_use = "second business use"
					category     = "second-category"`),
				Check: resource.ComposeTestCheckFunc(
					unchanged(),
					testAccCheckBritiveServiceIdentityInBritive(client, resourceName, renamed, false),
					resource.TestCheckResourceAttr(resourceName, "name", renamed),
					resource.TestCheckResourceAttr(resourceName, "description", "second description"),
				),
			},
			// Explicit empty strings.
			{
				Config: config(renamed, `
					description  = ""
					business_use = ""
					category     = ""`),
				Check: resource.ComposeTestCheckFunc(
					unchanged(),
					resource.TestCheckResourceAttr(resourceName, "description", ""),
					resource.TestCheckResourceAttr(resourceName, "business_use", ""),
					resource.TestCheckResourceAttr(resourceName, "category", ""),
				),
			},
			// disabled = false set explicitly: same as the default.
			{
				Config: config(renamed, `disabled = false`),
				Check: resource.ComposeTestCheckFunc(
					unchanged(),
					testAccCheckBritiveServiceIdentityInBritive(client, resourceName, renamed, false),
					resource.TestCheckResourceAttr(resourceName, "disabled", "false"),
					resource.TestCheckNoResourceAttr(resourceName, "description"),
				),
			},
			// Disable.
			{
				Config: config(renamed, `disabled = true`),
				Check: resource.ComposeTestCheckFunc(
					unchanged(),
					testAccCheckBritiveServiceIdentityInBritive(client, resourceName, renamed, true),
					resource.TestCheckResourceAttr(resourceName, "disabled", "true"),
				),
			},
			// Change a field while disabled; it stays disabled.
			{
				Config: config(renamed, `
					disabled    = true
					description = "changed while disabled"`),
				Check: resource.ComposeTestCheckFunc(
					unchanged(),
					testAccCheckBritiveServiceIdentityInBritive(client, resourceName, renamed, true),
					resource.TestCheckResourceAttr(resourceName, "description", "changed while disabled"),
				),
			},
			// Remove disabled from the configuration: the default (false) enables it again.
			{
				Config: config(renamed, `description = "changed while disabled"`),
				Check: resource.ComposeTestCheckFunc(
					unchanged(),
					testAccCheckBritiveServiceIdentityInBritive(client, resourceName, renamed, false),
					resource.TestCheckResourceAttr(resourceName, "disabled", "false"),
				),
			},
			// Rename and change every field and disable in one apply.
			{
				Config: config(name, `
					description  = "all at once"
					business_use = "all at once"
					category     = "all-at-once"
					disabled     = true`),
				Check: resource.ComposeTestCheckFunc(
					unchanged(),
					testAccCheckBritiveServiceIdentityInBritive(client, resourceName, name, true),
					resource.TestCheckResourceAttr(resourceName, "description", "all at once"),
					resource.TestCheckResourceAttr(resourceName, "business_use", "all at once"),
					resource.TestCheckResourceAttr(resourceName, "category", "all-at-once"),
				),
			},
			// Remove everything optional again.
			{
				Config: config(name, ""),
				Check: resource.ComposeTestCheckFunc(
					unchanged(),
					testAccCheckBritiveServiceIdentityInBritive(client, resourceName, name, false),
					resource.TestCheckNoResourceAttr(resourceName, "description"),
					resource.TestCheckNoResourceAttr(resourceName, "business_use"),
					resource.TestCheckNoResourceAttr(resourceName, "category"),
					resource.TestCheckResourceAttr(resourceName, "disabled", "false"),
				),
			},
		},
	})
}

// TestBritiveServiceIdentityOwnerUpdates adds, changes, reorders and removes owner and On Behalf
// Of blocks, and switches entries between name only, id only and both.
func TestBritiveServiceIdentityOwnerUpdates(t *testing.T) {
	name := "AT_Britive_Service_Identity_Owners"
	tag1 := "AT - Britive Service Identity Owners Tag 1"
	tag2 := "AT - Britive Service Identity Owners Tag 2"
	resourceName := "britive_service_identity.owners"
	client := testAccServiceIdentityClient()
	var id string

	config := func(body string) string {
		return fmt.Sprintf(`
		data "britive_identity_provider" "britive" {
			name = "Britive"
		}

		data "britive_user" "fixture" {
			name = %[2]q
		}

		resource "britive_tag" "one" {
			name                 = %[3]q
			description          = "Tag for the service identity owner tests"
			identity_provider_id = data.britive_identity_provider.britive.id
		}

		resource "britive_tag" "two" {
			name                 = %[4]q
			description          = "Tag for the service identity owner tests"
			identity_provider_id = data.britive_identity_provider.britive.id
		}

		resource "britive_service_identity" "owners" {
			name = %[1]q
			__FEDERATED__
			%[5]s
		}`, name, serviceIdentityTestUsername, tag1, tag2, body)
	}
	unchanged := func() resource.TestCheckFunc { return testAccCheckServiceIdentityIDUnchanged(resourceName, &id) }
	counts := func(ownerUsers, ownerTags, delegateUsers, delegateTags int) resource.TestCheckFunc {
		return resource.ComposeTestCheckFunc(
			resource.TestCheckResourceAttr(resourceName, "owner_user.#", fmt.Sprint(ownerUsers)),
			resource.TestCheckResourceAttr(resourceName, "owner_tag.#", fmt.Sprint(ownerTags)),
			resource.TestCheckResourceAttr(resourceName, "delegate_user.#", fmt.Sprint(delegateUsers)),
			resource.TestCheckResourceAttr(resourceName, "delegate_tag.#", fmt.Sprint(delegateTags)),
		)
	}

	testAccServiceIdentityTest(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckBritiveServiceIdentityDestroy(client),
		Steps: []resource.TestStep{
			// No owners or On Behalf Of entries.
			{
				Config: config(""),
				Check: resource.ComposeTestCheckFunc(
					testAccSaveServiceIdentityID(resourceName, &id),
					counts(0, 0, 0, 0),
				),
			},
			// Add an owner user by name.
			{
				Config: config(`
					owner_user {
						name = data.britive_user.fixture.name
					}`),
				Check: resource.ComposeTestCheckFunc(
					unchanged(),
					counts(1, 0, 0, 0),
					resource.TestCheckResourceAttr(resourceName, "owner_user.0.name", serviceIdentityTestUsername),
					resource.TestCheckNoResourceAttr(resourceName, "owner_user.0.id"),
				),
			},
			// Same user, now by id only.
			{
				Config: config(`
					owner_user {
						id = data.britive_user.fixture.user_id
					}`),
				Check: resource.ComposeTestCheckFunc(
					unchanged(),
					counts(1, 0, 0, 0),
					resource.TestCheckResourceAttrPair(resourceName, "owner_user.0.id", "data.britive_user.fixture", "user_id"),
					resource.TestCheckNoResourceAttr(resourceName, "owner_user.0.name"),
				),
			},
			// Same user, now by name and id.
			{
				Config: config(`
					owner_user {
						name = data.britive_user.fixture.name
						id   = data.britive_user.fixture.user_id
					}`),
				Check: resource.ComposeTestCheckFunc(
					unchanged(),
					counts(1, 0, 0, 0),
					resource.TestCheckResourceAttr(resourceName, "owner_user.0.name", serviceIdentityTestUsername),
					resource.TestCheckResourceAttrPair(resourceName, "owner_user.0.id", "data.britive_user.fixture", "user_id"),
				),
			},
			// Add two owner tags (one by name, one by id) and On Behalf Of entries of both kinds.
			{
				Config: config(`
					owner_user {
						name = data.britive_user.fixture.name
						id   = data.britive_user.fixture.user_id
					}

					owner_tag {
						name = britive_tag.one.name
					}

					owner_tag {
						id = britive_tag.two.id
					}

					delegate_user {
						name = data.britive_user.fixture.name
					}

					delegate_tag {
						name = britive_tag.one.name
						id   = britive_tag.one.id
					}`),
				Check: resource.ComposeTestCheckFunc(
					unchanged(),
					counts(1, 2, 1, 1),
					resource.TestCheckResourceAttr(resourceName, "owner_tag.0.name", tag1),
					resource.TestCheckResourceAttrPair(resourceName, "owner_tag.1.id", "britive_tag.two", "id"),
					resource.TestCheckResourceAttr(resourceName, "delegate_tag.0.name", tag1),
					resource.TestCheckResourceAttrPair(resourceName, "delegate_tag.0.id", "britive_tag.one", "id"),
				),
			},
			// Reorder the owner tags: same entries, new order in the state.
			{
				Config: config(`
					owner_user {
						name = data.britive_user.fixture.name
						id   = data.britive_user.fixture.user_id
					}

					owner_tag {
						id = britive_tag.two.id
					}

					owner_tag {
						name = britive_tag.one.name
					}

					delegate_user {
						name = data.britive_user.fixture.name
					}

					delegate_tag {
						name = britive_tag.one.name
						id   = britive_tag.one.id
					}`),
				Check: resource.ComposeTestCheckFunc(
					unchanged(),
					counts(1, 2, 1, 1),
					resource.TestCheckResourceAttrPair(resourceName, "owner_tag.0.id", "britive_tag.two", "id"),
					resource.TestCheckResourceAttr(resourceName, "owner_tag.1.name", tag1),
				),
			},
			// Remove one owner tag and the owner user; swap the On Behalf Of tag to tag two.
			{
				Config: config(`
					owner_tag {
						name = britive_tag.one.name
					}

					delegate_user {
						name = data.britive_user.fixture.name
					}

					delegate_tag {
						id = britive_tag.two.id
					}`),
				Check: resource.ComposeTestCheckFunc(
					unchanged(),
					counts(0, 1, 1, 1),
					resource.TestCheckResourceAttr(resourceName, "owner_tag.0.name", tag1),
					resource.TestCheckResourceAttrPair(resourceName, "delegate_tag.0.id", "britive_tag.two", "id"),
				),
			},
			// Only On Behalf Of entries, no owners.
			{
				Config: config(`
					delegate_user {
						id = data.britive_user.fixture.user_id
					}

					delegate_tag {
						id = britive_tag.two.id
					}`),
				Check: resource.ComposeTestCheckFunc(
					unchanged(),
					counts(0, 0, 1, 1),
				),
			},
			// Remove every block.
			{
				Config: config(""),
				Check: resource.ComposeTestCheckFunc(
					unchanged(),
					counts(0, 0, 0, 0),
				),
			},
		},
	})
}

// TestBritiveServiceIdentityAttributeUpdates adds, changes and removes attribute values.
func TestBritiveServiceIdentityAttributeUpdates(t *testing.T) {
	name := "AT_Britive_Service_Identity_Attributes"
	resourceName := "britive_service_identity.attributes"
	client := testAccServiceIdentityClient()
	multiValued := testAccMultiValuedAttribute(t)
	var id string

	config := func(values ...string) string {
		var blocks strings.Builder
		for _, v := range values {
			fmt.Fprintf(&blocks, `
			attribute {
				name  = %q
				value = %q
			}`, multiValued, v)
		}
		return fmt.Sprintf(`
		resource "britive_service_identity" "attributes" {
			name = %q
			__FEDERATED__
			%s
		}`, name, blocks.String())
	}
	has := func(values ...string) resource.TestCheckFunc {
		checks := []resource.TestCheckFunc{
			testAccCheckServiceIdentityIDUnchanged(resourceName, &id),
			resource.TestCheckResourceAttr(resourceName, "attribute.#", fmt.Sprint(len(values))),
		}
		for _, v := range values {
			checks = append(checks, resource.TestCheckTypeSetElemNestedAttrs(resourceName, "attribute.*",
				map[string]string{"name": multiValued, "value": v}))
		}
		return resource.ComposeTestCheckFunc(checks...)
	}

	testAccServiceIdentityTest(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckBritiveServiceIdentityDestroy(client),
		Steps: []resource.TestStep{
			{Config: config(), Check: resource.ComposeTestCheckFunc(testAccSaveServiceIdentityID(resourceName, &id), has())},
			{Config: config("value-1"), Check: has("value-1")},
			{Config: config("value-2"), Check: has("value-2")},
			{Config: config("value-2", "value-3"), Check: has("value-2", "value-3")},
			// Same values, other order: a set, so no change.
			{Config: config("value-3", "value-2"), PlanOnly: true},
			{Config: config("value-3"), Check: has("value-3")},
			{Config: config(), Check: has()},
		},
	})
}

// TestBritiveServiceIdentityChangedOutsideTerraform changes the identity in Britive directly,
// including making it Static. The next plan must show the change, and apply must put the
// configured values back.
func TestBritiveServiceIdentityChangedOutsideTerraform(t *testing.T) {
	client := testAccServiceIdentityClient()
	if client == nil {
		t.Skip("BRITIVE_TENANT and BRITIVE_TOKEN not set; skipping test that changes the identity through the API")
	}
	name := "AT_Britive_Service_Identity_Drift"
	resourceName := "britive_service_identity.drift"
	config := fmt.Sprintf(`
	resource "britive_service_identity" "drift" {
		name        = %[1]q
		__FEDERATED__
		description = "configured description"

		owner_user {
			name = %[2]q
		}

		attribute {
			name  = %[3]q
			value = "configured-value"
		}
	}`, name, serviceIdentityTestUsername, serviceIdentityTestAttribute)

	expectConfigured := resource.ComposeTestCheckFunc(
		testAccCheckBritiveServiceIdentityInBritive(client, resourceName, name, false),
		resource.TestCheckResourceAttr(resourceName, "description", "configured description"),
		resource.TestCheckResourceAttr(resourceName, "owner_user.#", "1"),
		resource.TestCheckResourceAttr(resourceName, "owner_user.0.name", serviceIdentityTestUsername),
		resource.TestCheckResourceAttr(resourceName, "attribute.#", "1"),
		resource.TestCheckTypeSetElemNestedAttrs(resourceName, "attribute.*", map[string]string{"name": serviceIdentityTestAttribute, "value": "configured-value"}),
	)

	testAccServiceIdentityTest(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckBritiveServiceIdentityDestroy(client),
		Steps: []resource.TestStep{
			{Config: config, Check: expectConfigured},
			// Description, owners and custom attributes cleared in Britive. The mapping values are
			// kept, with their row IDs: Britive refuses to clear one that its workload identity
			// provider matches as a regular expression.
			{
				Config: config,
				Check: testAccChangeServiceIdentityOutsideTerraform(client, resourceName, func(c *britive.Client, id string) error {
					si, err := c.GetServiceIdentity(id)
					if err != nil {
						return err
					}
					mappingAttribute := os.Getenv("BRITIVE_TEST_WORKLOAD_MAPPING_ATTRIBUTE")
					attributes := []britive.ServiceIdentityAttribute{}
					for _, a := range si.Attributes {
						if a.AttributeName == mappingAttribute {
							attributes = append(attributes, a)
						}
					}
					return c.UpdateServiceIdentity(id, britive.ServiceIdentityUpdateRequest{
						Name:        name,
						Description: "changed outside Terraform",
						Type:        britive.ServiceIdentityUserType,
						Attributes:  attributes,
					})
				}),
				ExpectNonEmptyPlan: true,
			},
			{Config: config, Check: expectConfigured},
			// Disabled in Britive.
			{
				Config: config,
				Check: testAccChangeServiceIdentityOutsideTerraform(client, resourceName, func(c *britive.Client, id string) error {
					return c.SetServiceIdentityDisabled(id, true)
				}),
				ExpectNonEmptyPlan: true,
			},
			{Config: config, Check: expectConfigured},
			// Made Static in Britive (federated settings removed, which also removes the custom
			// attributes): apply makes it Federated again and puts the attribute back.
			{
				Config: config,
				Check: testAccChangeServiceIdentityOutsideTerraform(client, resourceName, func(c *britive.Client, id string) error {
					return c.DeleteServiceIdentityFederated(id)
				}),
				ExpectNonEmptyPlan: true,
			},
			{
				Config: config,
				Check: resource.ComposeTestCheckFunc(
					expectConfigured,
					resource.TestCheckResourceAttrSet(resourceName, "federated.identity_provider_id"),
					testAccCheckServiceIdentityFederatedInBritive(client, resourceName),
				),
			},
		},
	})
}

// TestBritiveServiceIdentityFederatedUpdates covers the federated changes not covered above:
// removing a mapping value, custom attributes next to mapping values, renaming and disabling, and
// removing the federated block, which plan rejects.
func TestBritiveServiceIdentityFederatedUpdates(t *testing.T) {
	idpName, mappingAttribute := testAccWorkloadIdentityProviderEnv(t)
	testAccRequireMultiValuedMappingAttribute(t, mappingAttribute)

	name := "AT_Britive_Federated_Service_Identity_Updates"
	renamed := "AT_Britive_Federated_Service_Identity_Updates_Renamed"
	resourceName := "britive_service_identity.federated"
	client := testAccServiceIdentityClient()
	var id string

	config := func(name, values, extra string) string {
		return testAccServiceIdentityFederatedConfig(name, idpName, fmt.Sprintf(`
			%s

			federated {
				identity_provider_id = data.britive_workload_identity_provider.idp.id
				token_duration       = 300

				mapping_attribute {
					name   = %q
					values = %s
				}
			}`, extra, mappingAttribute, values))
	}
	customAttribute := fmt.Sprintf(`
			attribute {
				name  = %q
				value = "custom-value"
			}`, serviceIdentityTestAttribute)

	testAccServiceIdentityTest(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckBritiveServiceIdentityDestroy(client),
		Steps: []resource.TestStep{
			{
				Config: config(name, `["fed-value-1", "fed-value-2"]`, ""),
				Check: resource.ComposeTestCheckFunc(
					testAccSaveServiceIdentityID(resourceName, &id),
					resource.TestCheckResourceAttr(resourceName, "federated.mapping_attribute.0.values.#", "2"),
				),
			},
			// Removing the federated block would make the identity Static: rejected by plan. (Not the
			// last step: the test's final destroy runs with the last configuration, which must be valid.)
			{
				Config:      testAccServiceIdentityFederatedConfig(name, idpName, ""),
				PlanOnly:    true,
				ExpectError: testAccServiceIdentityError("manages Federated service identities only"),
			},
			// Remove one mapping value.
			{
				Config: config(name, `["fed-value-2"]`, ""),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckServiceIdentityIDUnchanged(resourceName, &id),
					resource.TestCheckResourceAttr(resourceName, "federated.mapping_attribute.0.values.#", "1"),
					resource.TestCheckTypeSetElemAttr(resourceName, "federated.mapping_attribute.*.values.*", "fed-value-2"),
				),
			},
			// Replace the mapping value.
			{
				Config: config(name, `["fed-value-3"]`, ""),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckServiceIdentityIDUnchanged(resourceName, &id),
					resource.TestCheckResourceAttr(resourceName, "federated.mapping_attribute.0.values.#", "1"),
					resource.TestCheckTypeSetElemAttr(resourceName, "federated.mapping_attribute.*.values.*", "fed-value-3"),
				),
			},
			// Add a custom attribute next to the mapping values: only the custom one is an
			// attribute block.
			{
				Config: config(name, `["fed-value-3"]`, customAttribute),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckServiceIdentityIDUnchanged(resourceName, &id),
					resource.TestCheckResourceAttr(resourceName, "attribute.#", "1"),
					resource.TestCheckTypeSetElemNestedAttrs(resourceName, "attribute.*", map[string]string{"name": serviceIdentityTestAttribute, "value": "custom-value"}),
					resource.TestCheckTypeSetElemAttr(resourceName, "federated.mapping_attribute.*.values.*", "fed-value-3"),
				),
			},
			// Rename and disable while Federated.
			{
				Config: config(renamed, `["fed-value-3"]`, customAttribute+`
			disabled = true`),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckServiceIdentityIDUnchanged(resourceName, &id),
					testAccCheckBritiveServiceIdentityInBritive(client, resourceName, renamed, true),
					testAccCheckServiceIdentityFederatedInBritive(client, resourceName),
					resource.TestCheckResourceAttr(resourceName, "attribute.#", "1"),
				),
			},
			// Remove the custom attribute; the mapping values stay.
			{
				Config: config(renamed, `["fed-value-3"]`, `disabled = true`),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckServiceIdentityIDUnchanged(resourceName, &id),
					resource.TestCheckResourceAttr(resourceName, "attribute.#", "0"),
					resource.TestCheckTypeSetElemAttr(resourceName, "federated.mapping_attribute.*.values.*", "fed-value-3"),
				),
			},
		},
	})
}

// ---------------------------------------------------------------------------------------------
// Resource: errors
// ---------------------------------------------------------------------------------------------

// TestBritiveServiceIdentityValidation checks every configuration error caught during plan.
// Nothing is created.
func TestBritiveServiceIdentityValidation(t *testing.T) {
	// A valid federated block, so each case shows only its own error. It is never sent to Britive:
	// these errors stop the plan first.
	const validFederated = `
			federated {
				identity_provider_id = "1"
				token_duration       = 300
				mapping_attribute {
					name   = "AWSUserId"
					values = ["a"]
				}
			}`
	withName := func(name, body string) string {
		if !strings.Contains(body, "federated {") {
			body += validFederated
		}
		return fmt.Sprintf(`
		resource "britive_service_identity" "invalid" {
			name = %q
			%s
		}`, name, body)
	}
	invalid := func(body string) string { return withName("AT_Britive_Service_Identity_Invalid", body) }
	federated := func(body string) string {
		return invalid(fmt.Sprintf(`
			federated {
				%s
			}`, body))
	}

	cases := []struct {
		name   string
		config string
		err    string
	}{
		{"no federated block (Static)", `
		resource "britive_service_identity" "invalid" {
			name = "AT_Britive_Service_Identity_Invalid"
		}`, "manages Federated service identities only"},
		{"no federated block, with other blocks", `
		resource "britive_service_identity" "invalid" {
			name        = "AT_Britive_Service_Identity_Invalid"
			description = "static"
			owner_user { name = "alice" }
		}`, "Static service identities, which use a Britive API token, are not supported"},
		{"dynamic federated block with no elements", `
		resource "britive_service_identity" "invalid" {
			name = "AT_Britive_Service_Identity_Invalid"
			dynamic "federated" {
				for_each = []
				content {
					identity_provider_id = "1"
					token_duration       = 300
					mapping_attribute {
						name   = "AWSUserId"
						values = ["a"]
					}
				}
			}
		}`, "manages Federated service identities only"},
		{"name with spaces", withName("has spaces", ""), "must not contain spaces"},
		{"empty name", withName("", ""), "string length must be at least 1"},
		{"owner_user without name or id", invalid(`owner_user {}`), "Invalid Service Identity Configuration"},
		{"owner_tag without name or id", invalid(`owner_tag {}`), "Invalid Service Identity Configuration"},
		{"delegate_user without name or id", invalid(`delegate_user {}`), "Invalid Service Identity Configuration"},
		{"delegate_tag without name or id", invalid(`delegate_tag {}`), "Invalid Service Identity Configuration"},
		{"owner_user empty name", invalid(`owner_user { name = "" }`), "string length must be at least 1"},
		{"owner_user empty id", invalid(`owner_user { id = "" }`), "string length must be at least 1"},
		{"duplicate owner_user name", invalid(`
			owner_user { name = "alice" }
			owner_user { name = "alice" }`), "Duplicate Service Identity Entry"},
		{"duplicate owner_user name with different case", invalid(`
			owner_user { name = "alice" }
			owner_user { name = "ALICE" }`), "Duplicate Service Identity Entry"},
		{"duplicate owner_tag id", invalid(`
			owner_tag { id = "tag-1" }
			owner_tag { id = "tag-1" }`), "Duplicate Service Identity Entry"},
		{"duplicate delegate_user", invalid(`
			delegate_user {
				name = "alice"
				id   = "user-1"
			}
			delegate_user {
				name = "alice"
				id   = "user-1"
			}`), "Duplicate Service Identity Entry"},
		{"duplicate delegate_tag name", invalid(`
			delegate_tag { name = "Platform-Team" }
			delegate_tag { name = "platform-team" }`), "Duplicate Service Identity Entry"},
		{"attribute without value", invalid(`attribute { name = "Manager Id" }`), `The argument "value" is required`},
		{"attribute with empty name", invalid(`
			attribute {
				name  = ""
				value = "x"
			}`), "string length must be at least 1"},
		{"two federated blocks", invalid(`
			federated {
				identity_provider_id = "1"
				token_duration       = 300
				mapping_attribute {
					name   = "AWSUserId"
					values = ["a"]
				}
			}
			federated {
				identity_provider_id = "2"
				token_duration       = 300
				mapping_attribute {
					name   = "AWSUserId"
					values = ["b"]
				}
			}`), "Duplicate federated block"},
		{"identity_provider_id not a number", federated(`
				identity_provider_id = "abc"
				token_duration       = 300
				mapping_attribute {
					name   = "AWSUserId"
					values = ["a"]
				}`), "must be a workload identity provider ID"},
		{"token_duration below 1", federated(`
				identity_provider_id = "1"
				token_duration       = 0
				mapping_attribute {
					name   = "AWSUserId"
					values = ["a"]
				}`), "must be at least 1"},
		{"federated without mapping_attribute", federated(`
				identity_provider_id = "1"
				token_duration       = 300`), `Attribute "federated.mapping_attribute" must be specified when "federated" is specified`},
		{"federated without identity_provider_id", federated(`
				token_duration = 300
				mapping_attribute {
					name   = "AWSUserId"
					values = ["a"]
				}`), `Attribute "federated.identity_provider_id" must be specified when "federated" is specified`},
		{"federated without token_duration", federated(`
				identity_provider_id = "1"
				mapping_attribute {
					name   = "AWSUserId"
					values = ["a"]
				}`), `Attribute "federated.token_duration" must be specified when "federated" is specified`},
		{"empty federated block", invalid(`federated {}`), `Attribute "federated.identity_provider_id" must be specified when "federated" is specified`},
		{"mapping_attribute without values", federated(`
				identity_provider_id = "1"
				token_duration       = 300
				mapping_attribute {
					name   = "AWSUserId"
					values = []
				}`), "at least 1"},
		{"mapping_attribute with an empty value", federated(`
				identity_provider_id = "1"
				token_duration       = 300
				mapping_attribute {
					name   = "AWSUserId"
					values = [""]
				}`), "string length must be at least 1"},
		{"unknown argument", invalid(`token = "secret"`), `An argument named "token" is not expected here`},
		{"removed Static-only argument", invalid(`token_expiration_days = 30`), `An argument named "token_expiration_days" is not expected here`},
		{"removed service_identity_type", invalid(`service_identity_type = "Static"`), `An argument named "service_identity_type" is not expected here`},
		{"computed argument set", invalid(`id = "x"`), "Read-Only Attribute"},
	}

	steps := make([]resource.TestStep, 0, len(cases))
	for _, c := range cases {
		steps = append(steps, resource.TestStep{
			Config:      c.config,
			PlanOnly:    true,
			ExpectError: testAccServiceIdentityError(c.err),
		})
	}

	testAccServiceIdentityTest(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps:                    steps,
	})
}

// TestBritiveServiceIdentityUnknownAttribute uses an attribute name that does not exist. The
// error comes before the identity is created, so nothing is left behind.
func TestBritiveServiceIdentityUnknownAttribute(t *testing.T) {
	name := "AT_Britive_Service_Identity_Bad_Attr"
	client := testAccServiceIdentityClient()

	testAccServiceIdentityTest(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckServiceIdentityNameAbsent(client, name),
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
				resource "britive_service_identity" "bad_attr" {
					name = %q
					__FEDERATED__

					attribute {
						name  = "AT_Attribute_That_Does_Not_Exist"
						value = "x"
					}
				}`, name),
				ExpectError: testAccServiceIdentityError("Identity attribute not found"),
			},
		},
	})
}

// TestBritiveServiceIdentityInvalidEntry lists the same user once by name and once by id.
// Britive saves the user once, so one block cannot be matched and apply fails with a short
// error. The identity is still tracked (tainted) and destroyed at the end.
func TestBritiveServiceIdentityInvalidEntry(t *testing.T) {
	name := "AT_Britive_Service_Identity_Invalid_Entry"
	client := testAccServiceIdentityClient()

	testAccServiceIdentityTest(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckBritiveServiceIdentityDestroy(client),
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
				data "britive_user" "fixture" {
					name = %[2]q
				}

				resource "britive_service_identity" "invalid_entry" {
					name = %[1]q
					__FEDERATED__

					owner_user {
						name = data.britive_user.fixture.name
					}

					owner_user {
						id = data.britive_user.fixture.user_id
					}
				}`, name, serviceIdentityTestUsername),
				ExpectError: testAccServiceIdentityError("Invalid owner or On Behalf Of entry"),
			},
		},
	})
}

// TestBritiveServiceIdentityImportErrors checks every import ID that must be rejected.
func TestBritiveServiceIdentityImportErrors(t *testing.T) {
	name := "AT_Britive_Service_Identity_Import_Errors"
	staticName := "AT_Britive_Service_Identity_Import_Static"
	resourceName := "britive_service_identity.import"
	config := fmt.Sprintf(`
	resource "britive_service_identity" "import" {
		name = %q
		__FEDERATED__
	}`, name)

	importStep := func(id, err string) resource.TestStep {
		return resource.TestStep{
			Config:        config,
			ResourceName:  resourceName,
			ImportState:   true,
			ImportStateId: id,
			ExpectError:   testAccServiceIdentityError(err),
		}
	}

	testAccServiceIdentityTest(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckBritiveServiceIdentityDestroy(testAccServiceIdentityClient()),
		Steps: []resource.TestStep{
			{Config: config},
			importStep("service-identities/name/", "Invalid import ID"),
			importStep("service-identities/", "Invalid import ID"),
			importStep("some/other/format", "Invalid import ID"),
			importStep("service-identities/name/AT_Service_Identity_That_Does_Not_Exist", "Service identity not found"),
			// A Static identity (created through the API) cannot be imported.
			{
				PreConfig:     func() { testAccCreateStaticServiceIdentity(t, staticName) },
				Config:        config,
				ResourceName:  resourceName,
				ImportState:   true,
				ImportStateId: "service-identities/name/" + staticName,
				ExpectError:   testAccServiceIdentityError("is Static. britive_service_identity manages Federated service identities only"),
			},
			{
				Config:        config,
				ResourceName:  resourceName,
				ImportState:   true,
				ImportStateId: "service-identities/at0doesnotexist0000",
				ExpectError:   testAccServiceIdentityNotFound,
			},
		},
	})
}

// ---------------------------------------------------------------------------------------------
// Resource: federated
// ---------------------------------------------------------------------------------------------

// TestBritiveServiceIdentityFederated creates a Federated identity, changes the federated
// settings, reads it through the data source and imports it. The identity keeps its ID throughout.
func TestBritiveServiceIdentityFederated(t *testing.T) {
	idpName, mappingAttribute := testAccWorkloadIdentityProviderEnv(t)
	testAccRequireMultiValuedMappingAttribute(t, mappingAttribute)

	name := "AT_Britive_Federated_Service_Identity_Test"
	resourceName := "britive_service_identity.federated"
	client := testAccServiceIdentityClient()
	var id string

	federatedBlock := func(duration int, values string) string {
		return fmt.Sprintf(`
			federated {
				identity_provider_id = data.britive_workload_identity_provider.idp.id
				token_duration       = %d

				mapping_attribute {
					name   = %q
					values = %s
				}
			}`, duration, mappingAttribute, values)
	}

	testAccServiceIdentityTest(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckBritiveServiceIdentityDestroy(client),
		Steps: []resource.TestStep{
			{
				Config: testAccServiceIdentityFederatedConfig(name, idpName, federatedBlock(300, `["at-workload-value-1"]`)),
				Check: resource.ComposeTestCheckFunc(
					testAccSaveServiceIdentityID(resourceName, &id),
					testAccCheckServiceIdentityFederatedInBritive(client, resourceName),
					resource.TestCheckResourceAttrSet(resourceName, "federated.identity_provider_id"),
					resource.TestCheckResourceAttrPair(resourceName, "federated.identity_provider_id", "data.britive_workload_identity_provider.idp", "id"),
					resource.TestCheckResourceAttr(resourceName, "federated.token_duration", "300"),
					resource.TestCheckResourceAttr(resourceName, "federated.mapping_attribute.#", "1"),
					resource.TestCheckTypeSetElemNestedAttrs(resourceName, "federated.mapping_attribute.*", map[string]string{"name": mappingAttribute}),
					resource.TestCheckTypeSetElemAttr(resourceName, "federated.mapping_attribute.*.values.*", "at-workload-value-1"),
					// Mapping values are not shown as attribute blocks.
					resource.TestCheckResourceAttr(resourceName, "attribute.#", "0"),
				),
			},
			// Change the token duration and add a mapping value.
			{
				Config: testAccServiceIdentityFederatedConfig(name, idpName, federatedBlock(600, `["at-workload-value-1", "at-workload-value-2"]`)),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckServiceIdentityIDUnchanged(resourceName, &id),
					resource.TestCheckResourceAttr(resourceName, "federated.token_duration", "600"),
					resource.TestCheckTypeSetElemAttr(resourceName, "federated.mapping_attribute.*.values.*", "at-workload-value-1"),
					resource.TestCheckTypeSetElemAttr(resourceName, "federated.mapping_attribute.*.values.*", "at-workload-value-2"),
					resource.TestCheckResourceAttr(resourceName, "attribute.#", "0"),
				),
			},
			// Change a non-federated field on a Federated identity: the mapping values must survive
			// the PATCH and must still not show as attribute blocks.
			{
				Config: testAccServiceIdentityFederatedConfig(name, idpName, `description = "Federated description"`+
					federatedBlock(600, `["at-workload-value-1", "at-workload-value-2"]`)),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckServiceIdentityIDUnchanged(resourceName, &id),
					resource.TestCheckResourceAttr(resourceName, "description", "Federated description"),
					testAccCheckServiceIdentityFederatedInBritive(client, resourceName),
					resource.TestCheckTypeSetElemAttr(resourceName, "federated.mapping_attribute.*.values.*", "at-workload-value-2"),
					resource.TestCheckResourceAttr(resourceName, "attribute.#", "0"),
				),
			},
			// The data source reads the federated settings.
			{
				Config: testAccServiceIdentityFederatedConfig(name, idpName, `description = "Federated description"`+
					federatedBlock(600, `["at-workload-value-1", "at-workload-value-2"]`)) + `
				data "britive_service_identity" "federated" {
					service_identity_id = britive_service_identity.federated.id
				}`,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet("data.britive_service_identity.federated", "federated.identity_provider_id"),
					resource.TestCheckResourceAttrPair("data.britive_service_identity.federated", "federated.identity_provider_id", "data.britive_workload_identity_provider.idp", "id"),
					resource.TestCheckResourceAttr("data.britive_service_identity.federated", "federated.identity_provider_name", idpName),
					resource.TestCheckResourceAttr("data.britive_service_identity.federated", "federated.token_duration", "600"),
					resource.TestCheckTypeSetElemNestedAttrs("data.britive_service_identity.federated", "federated.mapping_attribute.*", map[string]string{"name": mappingAttribute}),
					resource.TestCheckResourceAttr("data.britive_service_identity.federated", "attribute.#", "0"),
				),
			},
			// Import a Federated identity.
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateIdFunc: testAccServiceIdentityImportID(resourceName, "service-identities/"),
				ImportStateVerify: true,
			},
		},
	})
}

// TestBritiveServiceIdentityCreateFederated creates an identity that is Federated from the start
// and destroys it while Federated.
func TestBritiveServiceIdentityCreateFederated(t *testing.T) {
	idpName, mappingAttribute := testAccWorkloadIdentityProviderEnv(t)

	name := "AT_Britive_Federated_Service_Identity_Create"
	resourceName := "britive_service_identity.federated"
	client := testAccServiceIdentityClient()

	testAccServiceIdentityTest(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckBritiveServiceIdentityDestroy(client),
		Steps: []resource.TestStep{
			{
				Config: testAccServiceIdentityFederatedConfig(name, idpName, fmt.Sprintf(`
					disabled = true

					owner_user {
						name = %q
					}

					federated {
						identity_provider_id = data.britive_workload_identity_provider.idp.id
						token_duration       = 300

						mapping_attribute {
							name   = %q
							values = ["at-workload-create"]
						}
					}`, serviceIdentityTestUsername, mappingAttribute)),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckBritiveServiceIdentityInBritive(client, resourceName, name, true),
					testAccCheckServiceIdentityFederatedInBritive(client, resourceName),
					resource.TestCheckResourceAttr(resourceName, "disabled", "true"),
					resource.TestCheckResourceAttr(resourceName, "owner_user.0.name", serviceIdentityTestUsername),
					resource.TestCheckResourceAttr(resourceName, "federated.token_duration", "300"),
					resource.TestCheckResourceAttr(resourceName, "attribute.#", "0"),
				),
			},
		},
	})
}

// TestBritiveServiceIdentityFederatedUnknownMappingAttribute uses a mapping attribute name that
// does not exist; nothing is created.
func TestBritiveServiceIdentityFederatedUnknownMappingAttribute(t *testing.T) {
	idpName, _ := testAccWorkloadIdentityProviderEnv(t)
	name := "AT_Britive_Federated_Service_Identity_Bad_Attr"

	testAccServiceIdentityTest(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckServiceIdentityNameAbsent(testAccServiceIdentityClient(), name),
		Steps: []resource.TestStep{
			{
				Config: testAccServiceIdentityFederatedConfig(name, idpName, `
					federated {
						identity_provider_id = data.britive_workload_identity_provider.idp.id
						token_duration       = 300

						mapping_attribute {
							name   = "AT_Attribute_That_Does_Not_Exist"
							values = ["x"]
						}
					}`),
				ExpectError: testAccServiceIdentityError("Identity attribute not found"),
			},
		},
	})
}

// ---------------------------------------------------------------------------------------------
// Data sources
// ---------------------------------------------------------------------------------------------

// TestBritiveDataSourceServiceIdentity reads a Federated identity by name and by ID.
func TestBritiveDataSourceServiceIdentity(t *testing.T) {
	name := "AT_Britive_Service_Identity_Data_Source_Test"
	tagName := "AT - Britive Service Identity Data Source Tag"
	byName := "data.britive_service_identity.by_name"
	byID := "data.britive_service_identity.by_id"

	testAccServiceIdentityTest(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckBritiveServiceIdentityDestroy(testAccServiceIdentityClient()),
		Steps: []resource.TestStep{
			{
				Config: testAccServiceIdentityConfig(name, tagName, `
					description  = "Data source test"
					business_use = "Data source business use"
					category     = "ds"
					disabled     = true

					owner_user {
						name = data.britive_user.fixture.name
					}

					owner_tag {
						id = britive_tag.si.id
					}

					delegate_user {
						id = data.britive_user.fixture.user_id
					}

					delegate_tag {
						name = britive_tag.si.name
					}

					attribute {
						name  = __ATTRIBUTE__
						value = "ds-value"
					}`) + `
				data "britive_service_identity" "by_name" {
					name = britive_service_identity.new.name
				}

				data "britive_service_identity" "by_id" {
					service_identity_id = britive_service_identity.new.id
				}`,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrPair(byName, "id", "britive_service_identity.new", "id"),
					resource.TestCheckResourceAttrPair(byName, "service_identity_id", "britive_service_identity.new", "id"),
					resource.TestCheckResourceAttr(byName, "name", name),
					resource.TestCheckResourceAttr(byName, "description", "Data source test"),
					resource.TestCheckResourceAttr(byName, "business_use", "Data source business use"),
					resource.TestCheckResourceAttr(byName, "category", "ds"),
					resource.TestCheckResourceAttr(byName, "disabled", "true"),
					resource.TestCheckResourceAttr(byName, "owner_user.#", "1"),
					resource.TestCheckResourceAttr(byName, "owner_user.0.name", serviceIdentityTestUsername),
					resource.TestCheckResourceAttrPair(byName, "owner_user.0.id", "data.britive_user.fixture", "user_id"),
					resource.TestCheckResourceAttr(byName, "owner_tag.#", "1"),
					resource.TestCheckResourceAttr(byName, "owner_tag.0.name", tagName),
					resource.TestCheckResourceAttrPair(byName, "owner_tag.0.id", "britive_tag.si", "id"),
					resource.TestCheckResourceAttr(byName, "delegate_user.#", "1"),
					resource.TestCheckResourceAttr(byName, "delegate_user.0.name", serviceIdentityTestUsername),
					resource.TestCheckResourceAttr(byName, "delegate_tag.#", "1"),
					resource.TestCheckResourceAttrPair(byName, "delegate_tag.0.id", "britive_tag.si", "id"),
					resource.TestCheckResourceAttr(byName, "attribute.#", "1"),
					resource.TestCheckTypeSetElemNestedAttrs(byName, "attribute.*", map[string]string{"name": serviceIdentityTestAttribute, "value": "ds-value"}),
					resource.TestCheckResourceAttrSet(byName, "federated.identity_provider_id"),

					resource.TestCheckResourceAttrPair(byID, "id", "britive_service_identity.new", "id"),
					resource.TestCheckResourceAttr(byID, "name", name),
					resource.TestCheckResourceAttr(byID, "disabled", "true"),
					resource.TestCheckResourceAttr(byID, "owner_user.#", "1"),
					resource.TestCheckResourceAttrSet(byID, "federated.identity_provider_id"),
				),
			},
		},
	})
}

// TestBritiveDataSourceServiceIdentityMinimal reads an identity with nothing optional set.
func TestBritiveDataSourceServiceIdentityMinimal(t *testing.T) {
	name := "AT_Britive_Service_Identity_Data_Source_Minimal"
	dataSource := "data.britive_service_identity.minimal"

	testAccServiceIdentityTest(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckBritiveServiceIdentityDestroy(testAccServiceIdentityClient()),
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
				resource "britive_service_identity" "minimal" {
					name = %q
					__FEDERATED__
				}

				data "britive_service_identity" "minimal" {
					name = britive_service_identity.minimal.name
				}`, name),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrPair(dataSource, "id", "britive_service_identity.minimal", "id"),
					resource.TestCheckResourceAttr(dataSource, "name", name),
					resource.TestCheckResourceAttr(dataSource, "description", ""),
					resource.TestCheckResourceAttr(dataSource, "business_use", ""),
					resource.TestCheckResourceAttr(dataSource, "category", ""),
					resource.TestCheckResourceAttr(dataSource, "disabled", "false"),
					resource.TestCheckResourceAttr(dataSource, "owner_user.#", "0"),
					resource.TestCheckResourceAttr(dataSource, "owner_tag.#", "0"),
					resource.TestCheckResourceAttr(dataSource, "delegate_user.#", "0"),
					resource.TestCheckResourceAttr(dataSource, "delegate_tag.#", "0"),
					resource.TestCheckResourceAttr(dataSource, "attribute.#", "0"),
					resource.TestCheckResourceAttrSet(dataSource, "federated.identity_provider_id"),
				),
			},
		},
	})
}

// TestBritiveDataSourceServiceIdentityStatic reads a Static identity created outside Terraform,
// by name and by ID: the data source supports Federated identities only, so both fail.
func TestBritiveDataSourceServiceIdentityStatic(t *testing.T) {
	name := "AT_Britive_Service_Identity_Data_Source_Static"
	client := testAccServiceIdentityClient()
	if client == nil {
		t.Skip("BRITIVE_TENANT and BRITIVE_TOKEN not set; skipping test that creates a Static service identity through the API")
	}
	var staticID string

	testAccServiceIdentityTest(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				PreConfig: func() {
					testAccCreateStaticServiceIdentity(t, name)
					matches, err := client.GetServiceIdentitiesByName(name)
					if err != nil || len(matches) != 1 {
						t.Fatalf("looking up Static service identity %q: %v (%d matches)", name, err, len(matches))
					}
					staticID = matches[0].UserID
				},
				Config: fmt.Sprintf(`
				data "britive_service_identity" "static" {
					name = %q
				}`, name),
				ExpectError: testAccServiceIdentityError("is Static. The britive_service_identity data source reads Federated service identities only"),
			},
			{
				Config: `
				variable "id" {
					type = string
				}
				data "britive_service_identity" "static" {
					service_identity_id = var.id
				}`,
				PreConfig:   func() { t.Setenv("TF_VAR_id", staticID) },
				ExpectError: testAccServiceIdentityError("Static service identity not supported"),
			},
		},
	})
}

// TestBritiveDataSourceServiceIdentityErrors checks every data source configuration that must
// fail.
func TestBritiveDataSourceServiceIdentityErrors(t *testing.T) {
	cases := []struct {
		config string
		err    string
	}{
		{`
		data "britive_service_identity" "invalid" {
		}`, "Invalid Attribute Combination"},
		{`
		data "britive_service_identity" "invalid" {
			name                = "AT_Britive_Service_Identity_Any"
			service_identity_id = "at0doesnotexist0000"
		}`, "Invalid Attribute Combination"},
		{`
		data "britive_service_identity" "invalid" {
			name = ""
		}`, "string length must be at least 1"},
		{`
		data "britive_service_identity" "invalid" {
			name = "AT_Service_Identity_That_Does_Not_Exist"
		}`, "Service identity not found"},
		{`
		data "britive_service_identity" "invalid" {
			service_identity_id = "at0doesnotexist0000"
		}`, "NOT_FOUND"},
		// A regular user is not a service identity.
		{fmt.Sprintf(`
		data "britive_user" "fixture" {
			name = %q
		}

		data "britive_service_identity" "invalid" {
			service_identity_id = data.britive_user.fixture.user_id
		}`, serviceIdentityTestUsername), "NOT_FOUND"},
	}

	steps := make([]resource.TestStep, 0, len(cases))
	for _, c := range cases {
		expect := testAccServiceIdentityNotFound
		if c.err != "NOT_FOUND" {
			expect = testAccServiceIdentityError(c.err)
		}
		steps = append(steps, resource.TestStep{
			Config:      c.config,
			ExpectError: expect,
		})
	}

	testAccServiceIdentityTest(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps:                    steps,
	})
}

// TestBritiveDataSourceWorkloadIdentityProvider reads a workload identity provider by name.
func TestBritiveDataSourceWorkloadIdentityProvider(t *testing.T) {
	idpName, _ := testAccWorkloadIdentityProviderEnv(t)
	dataSource := "data.britive_workload_identity_provider.idp"

	testAccServiceIdentityTest(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
				data "britive_workload_identity_provider" "idp" {
					name = %q
				}`, idpName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(dataSource, "name", idpName),
					resource.TestMatchResourceAttr(dataSource, "id", regexp.MustCompile(`^[0-9]+$`)),
					resource.TestCheckResourceAttrSet(dataSource, "idp_type"),
					resource.TestCheckResourceAttrSet(dataSource, "validation_window"),
					resource.TestCheckResourceAttrSet(dataSource, "max_duration"),
					resource.TestCheckResourceAttrSet(dataSource, "attributes_map.#"),
				),
			},
		},
	})
}

// TestBritiveDataSourceWorkloadIdentityProviderErrors checks the data source errors. A sign-in
// identity provider name must not be found, because the two kinds of provider are separate.
func TestBritiveDataSourceWorkloadIdentityProviderErrors(t *testing.T) {
	testAccServiceIdentityTest(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: `
				data "britive_workload_identity_provider" "missing" {
					name = "AT_Workload_IdP_That_Does_Not_Exist"
				}`,
				ExpectError: testAccServiceIdentityError("Workload identity provider not found"),
			},
			{
				Config: `
				data "britive_workload_identity_provider" "sign_in_idp" {
					name = "Britive"
				}`,
				ExpectError: testAccServiceIdentityError("Workload identity provider not found"),
			},
			{
				Config: `
				data "britive_workload_identity_provider" "no_name" {
				}`,
				ExpectError: testAccServiceIdentityError(`The argument "name" is required`),
			},
		},
	})
}

// ---------------------------------------------------------------------------------------------
// Configs and checks
// ---------------------------------------------------------------------------------------------

// testAccServiceIdentityConfig returns a fixture user data source, an owner tag, and a
// britive_service_identity.new with body. __ATTRIBUTE__ in body is replaced with the quoted
// test attribute name.
func testAccServiceIdentityConfig(name, tagName, body string) string {
	body = strings.ReplaceAll(body, "__ATTRIBUTE__", fmt.Sprintf("%q", serviceIdentityTestAttribute))

	return fmt.Sprintf(`
	data "britive_identity_provider" "britive" {
		name = "Britive"
	}

	data "britive_user" "fixture" {
		name = %[3]q
	}

	resource "britive_tag" "si" {
		name                 = %[2]q
		description          = "Tag for the service identity acceptance tests"
		identity_provider_id = data.britive_identity_provider.britive.id
	}

	resource "britive_service_identity" "new" {
		name = %[1]q
		__FEDERATED__
		%[4]s
	}
	`, name, tagName, serviceIdentityTestUsername, body)
}

func testAccServiceIdentityFederatedConfig(name, idpName, body string) string {
	return fmt.Sprintf(`
	data "britive_workload_identity_provider" "idp" {
		name = %q
	}

	resource "britive_service_identity" "federated" {
		name = %q
		%s
	}
	`, idpName, name, body)
}

// testAccRequireMultiValuedMappingAttribute skips a test that gives the mapping attribute several
// values when Britive says that attribute is single-valued. It does not skip without an API client.
func testAccRequireMultiValuedMappingAttribute(t *testing.T, mappingAttribute string) {
	t.Helper()
	client := testAccServiceIdentityClient()
	if client == nil {
		return
	}
	attributes, err := client.GetUserAttributes()
	if err != nil {
		t.Fatalf("reading identity attributes: %v", err)
	}
	for _, a := range attributes {
		if a.Name == mappingAttribute && !a.MultiValued {
			t.Skipf("BRITIVE_TEST_WORKLOAD_MAPPING_ATTRIBUTE %q is single-valued; skipping test that gives it several values", mappingAttribute)
		}
	}
}

func testAccWorkloadIdentityProviderEnv(t *testing.T) (string, string) {
	idpName := os.Getenv("BRITIVE_TEST_WORKLOAD_IDP_NAME")
	mappingAttribute := os.Getenv("BRITIVE_TEST_WORKLOAD_MAPPING_ATTRIBUTE")
	if idpName == "" || mappingAttribute == "" {
		t.Skip("BRITIVE_TEST_WORKLOAD_IDP_NAME and BRITIVE_TEST_WORKLOAD_MAPPING_ATTRIBUTE not set; skipping workload identity test")
	}
	return idpName, mappingAttribute
}

func testAccCheckBritiveServiceIdentityExists(n string) resource.TestCheckFunc {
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

// testAccCheckBritiveServiceIdentityInBritive checks the identity in Britive itself: it exists, is
// a service identity, and has the expected name and status. It is skipped without an API client.
func testAccCheckBritiveServiceIdentityInBritive(client *britive.Client, n, name string, disabled bool) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		if client == nil {
			return nil
		}
		rs, ok := s.RootModule().Resources[n]
		if !ok {
			return errs.NewNotFoundErrorf("%s in state", n)
		}
		si, err := client.GetServiceIdentity(rs.Primary.ID)
		if err != nil {
			return fmt.Errorf("reading service identity %s from Britive: %w", rs.Primary.ID, err)
		}
		if si.Name != name {
			return fmt.Errorf("service identity %s has name %q in Britive, want %q", rs.Primary.ID, si.Name, name)
		}
		if got := strings.EqualFold(si.Status, "inactive"); got != disabled {
			return fmt.Errorf("service identity %s has status %q in Britive, want disabled=%t", rs.Primary.ID, si.Status, disabled)
		}
		return nil
	}
}

func testAccCheckBritiveServiceIdentityDestroy(client *britive.Client) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		if client == nil {
			return nil
		}
		for _, rs := range s.RootModule().Resources {
			if rs.Type != serviceIdentityResourceType {
				continue
			}
			_, err := client.GetServiceIdentity(rs.Primary.ID)
			if errors.Is(err, britive.ErrNotFound) {
				continue
			}
			if err != nil {
				return fmt.Errorf("checking service identity %s after destroy: %w", rs.Primary.ID, err)
			}
			return fmt.Errorf("service identity %s still exists in Britive after destroy", rs.Primary.ID)
		}
		return nil
	}
}

// testAccCheckServiceIdentityNameAbsent checks no service identity with this name was left in
// Britive by a failed create.
func testAccCheckServiceIdentityNameAbsent(client *britive.Client, name string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		if client == nil {
			return nil
		}
		matches, err := client.GetServiceIdentitiesByName(name)
		if err != nil {
			return fmt.Errorf("searching service identities named %q: %w", name, err)
		}
		if len(matches) > 0 {
			return fmt.Errorf("service identity %q (%s) was created although apply failed", name, matches[0].UserID)
		}
		return nil
	}
}

// testAccChangeServiceIdentityOutsideTerraform changes the identity in Britive directly with change.
func testAccChangeServiceIdentityOutsideTerraform(client *britive.Client, n string, change func(*britive.Client, string) error) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[n]
		if !ok {
			return errs.NewNotFoundErrorf("%s in state", n)
		}
		return change(client, rs.Primary.ID)
	}
}

func testAccDeleteServiceIdentityOutsideTerraform(client *britive.Client, n string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[n]
		if !ok {
			return errs.NewNotFoundErrorf("%s in state", n)
		}
		return client.DeleteServiceIdentity(rs.Primary.ID)
	}
}

func testAccServiceIdentityImportID(n, prefix string) resource.ImportStateIdFunc {
	return func(s *terraform.State) (string, error) {
		rs, ok := s.RootModule().Resources[n]
		if !ok {
			return "", errs.NewNotFoundErrorf("%s in state", n)
		}
		return prefix + rs.Primary.ID, nil
	}
}

func testAccSaveServiceIdentityID(n string, id *string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[n]
		if !ok {
			return errs.NewNotFoundErrorf("%s in state", n)
		}
		*id = rs.Primary.ID
		return nil
	}
}

func testAccCheckServiceIdentityIDUnchanged(n string, id *string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[n]
		if !ok {
			return errs.NewNotFoundErrorf("%s in state", n)
		}
		if rs.Primary.ID != *id {
			return fmt.Errorf("service identity was recreated: ID changed from %s to %s", *id, rs.Primary.ID)
		}
		return nil
	}
}

// testAccCheckServiceIdentityFederatedInBritive checks the identity is Federated in Britive itself.
// It is skipped without an API client.
func testAccCheckServiceIdentityFederatedInBritive(client *britive.Client, n string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		if client == nil {
			return nil
		}
		rs, ok := s.RootModule().Resources[n]
		if !ok {
			return errs.NewNotFoundErrorf("%s in state", n)
		}
		si, err := client.GetServiceIdentity(rs.Primary.ID)
		if err != nil {
			return fmt.Errorf("reading service identity %s from Britive: %w", rs.Primary.ID, err)
		}
		if si.ServiceIdentityType != britive.ServiceIdentityTypeFederated {
			return fmt.Errorf("service identity %s is %q in Britive, want %q", rs.Primary.ID, si.ServiceIdentityType, britive.ServiceIdentityTypeFederated)
		}
		return nil
	}
}

// testAccCreateStaticServiceIdentity creates a Static service identity through the API, which
// Terraform cannot, and deletes it when the test ends. It skips the test without an API client.
func testAccCreateStaticServiceIdentity(t *testing.T, name string) {
	t.Helper()
	client := testAccServiceIdentityClient()
	if client == nil {
		t.Skip("BRITIVE_TENANT and BRITIVE_TOKEN not set; skipping test that creates a Static service identity through the API")
	}
	created, err := client.CreateServiceIdentity(britive.ServiceIdentityCreateRequest{
		Name:   name,
		Type:   britive.ServiceIdentityUserType,
		Status: "active",
	})
	if err != nil {
		t.Fatalf("creating Static service identity %q: %v", name, err)
	}
	t.Cleanup(func() {
		if err := client.DeleteServiceIdentity(created.UserID); err != nil && !errors.Is(err, britive.ErrNotFound) {
			t.Errorf("deleting Static service identity %q (%s): %v", name, created.UserID, err)
		}
	})
}
