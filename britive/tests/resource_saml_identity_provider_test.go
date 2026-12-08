package tests

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/britive/terraform-provider-britive/britive-client-go"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// Fixtures the SAML identity provider tests need on the test tenant:
//   - a custom user attribute named "Manager Id" (used by the mapping tests).
// Every other identity provider the tests use is created and deleted by the
// tests themselves. Tests that need more (a second custom user attribute, a
// built-in user attribute, a non-SAML identity provider) look it up and skip
// when the tenant does not have one.

const (
	samlIdPType         = "britive_saml_identity_provider"
	samlIdPResourceName = "britive_saml_identity_provider.new"
	samlIdPManagerIDKey = "Manager Id"
)

// samlIdPTestCertificate is a throwaway self-signed certificate
// (CN=Example IdP Signing Certificate) used only to build test metadata.
// Its private key was discarded; it cannot sign anything.
const samlIdPTestCertificate = "MIIDNTCCAh2gAwIBAgIUamIcpj+pY9/1i9NSqdKbo5uVbFkwDQYJKoZIhvcNAQELBQAwKjEoMCYGA1UEAwwfRXhhbXBsZSBJZFAgU2lnbmluZyBDZXJ0aWZpY2F0ZTAeFw0yNjEyMDcwOTEwMzlaFw0zNjEyMDQwOTEwMzlaMCoxKDAmBgNVBAMMH0V4YW1wbGUgSWRQIFNpZ25pbmcgQ2VydGlmaWNhdGUwggEiMA0GCSqGSIb3DQEBAQUAA4IBDwAwggEKAoIBAQCpKoXke223nSeYAlceWt6hYGv+xOUxm4pw4j1psShMfs/AG7QxpX8NOi9Pw0gRYdaSeX+5I+3SsAmiVbuG2euJBqzgzCrhF+d7NqLlBd22o4STm0nkv5PrAFdqqW0nvVVxpdarTn+r6a0wvDhjaTBuMJSrNepvPV+O0fGcanZeP7Fkx2QGHBcUMhYxGCIXM4zU6q/AYhNvrcn5Cpm16tIvtPGRiVc5E5kHFvFeWcrBPIyYxDZ7NeED76Uo/zZdeTjFquL7tlA0aOoiSqx7B2QnsWdWltlHAycZ+8MsxcoZ0/msEHo2twmWPV0j3yBfbW8bhPx5roRdJRj5yLEDD9bFAgMBAAGjUzBRMB0GA1UdDgQWBBQcUSeKTbzEzbRw3DHqZa1uS5dBqjAfBgNVHSMEGDAWgBQcUSeKTbzEzbRw3DHqZa1uS5dBqjAPBgNVHRMBAf8EBTADAQH/MA0GCSqGSIb3DQEBCwUAA4IBAQA5fb1W4NYHpKZTqn69DMdiBDurOs8OzRsWVzQazH14IMqzN0tLrl348fgtPe/Oh+1TuZmd/qwXwGGMM1OsfMvDKE3WMDlHbVptD2yFkDRlcASuVpmTwizBud+B+C4I9LUYN6HcKVgNXgDMhBXzIc/ayv4PuMufBmojjtrFWxQU8jSJ8JPReyzj5CRwHZ5FaTrelr1Wsjog9ckkKpbVMe4xWFx6/LvNE7l0MgVIla0CM840gB1obKlaW2lJVfRDF+azc9L5AuufXkbTSrfmmDNSPaFUb95kRcotBcnhZP7muRPrsws6jDRp11r6/Jy+eG1aa1yaMCHY9zWoEZPN8lOC"

// samlIdPName returns a unique identity provider name, so parallel or
// leftover runs never collide on the tenant.
func samlIdPName(base string) string {
	return fmt.Sprintf("AT - %s %d", base, time.Now().UnixNano()%1_000_000_000)
}

// --- Lifecycle -------------------------------------------------------------

// TestBritiveSAMLIdentityProvider covers create with defaults only, every
// in-place update path, clearing the description, and import by id and by name.
func TestBritiveSAMLIdentityProvider(t *testing.T) {
	client := testAccBritiveClient(t)
	name := samlIdPName("SAML IdP")
	updatedName := name + " Updated"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckSAMLIdPDestroy(client),
		Steps: []resource.TestStep{
			{
				// Only the required argument: every default is applied.
				Config: testAccSAMLIdPMinimalConfig(name),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckSAMLIdPExistsAPI(client, samlIdPResourceName),
					resource.TestCheckResourceAttrSet(samlIdPResourceName, "id"),
					resource.TestCheckResourceAttr(samlIdPResourceName, "name", name),
					resource.TestCheckNoResourceAttr(samlIdPResourceName, "description"),
					resource.TestCheckResourceAttr(samlIdPResourceName, "type", "SAML"),
					resource.TestCheckResourceAttr(samlIdPResourceName, "sso_provider", "Generic"),
					resource.TestCheckResourceAttr(samlIdPResourceName, "scim_provider", "Generic"),
					resource.TestCheckResourceAttr(samlIdPResourceName, "allow_editing_external_tags", "false"),
					resource.TestCheckResourceAttrSet(samlIdPResourceName, "scim_enabled"),
					resource.TestCheckNoResourceAttr(samlIdPResourceName, "saml_metadata_hash"),
					resource.TestCheckResourceAttrSet(samlIdPResourceName, "sso_config.acs_url"),
					resource.TestCheckResourceAttrSet(samlIdPResourceName, "sso_config.login_url"),
					resource.TestCheckResourceAttrSet(samlIdPResourceName, "sso_config.entity_id"),
					resource.TestCheckResourceAttrSet(samlIdPResourceName, "sso_config.scim_url"),
					resource.TestCheckResourceAttrSet(samlIdPResourceName, "builtin_scim_attribute_mappings.%"),
					resource.TestCheckResourceAttr(samlIdPResourceName, "scim_attribute_mapping.#", "0"),
					testAccCheckNoSCIMTokenValue(samlIdPResourceName),
				),
			},
			{
				// Set every optional argument at once.
				Config: testAccSAMLIdentityProviderConfig(name, "AT - description", "Azure", "Azure", true),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(samlIdPResourceName, "description", "AT - description"),
					resource.TestCheckResourceAttr(samlIdPResourceName, "sso_provider", "Azure"),
					resource.TestCheckResourceAttr(samlIdPResourceName, "scim_provider", "Azure"),
					resource.TestCheckResourceAttr(samlIdPResourceName, "allow_editing_external_tags", "true"),
					testAccCheckSAMLIdPAPI(client, samlIdPResourceName, func(idp *britive.IdentityProvider) error {
						if idp.SsoProvider != "Azure" || idp.ScimProvider != "Azure" || !idp.AllowEditingExternalTags {
							return fmt.Errorf("Britive has sso=%s scim=%s allowEditing=%t, want Azure/Azure/true",
								idp.SsoProvider, idp.ScimProvider, idp.AllowEditingExternalTags)
						}
						return nil
					}),
				),
			},
			{
				// Rename and change one field at a time back to the defaults.
				Config: testAccSAMLIdentityProviderConfig(updatedName, "AT - description updated", "Generic", "Azure", true),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(samlIdPResourceName, "name", updatedName),
					resource.TestCheckResourceAttr(samlIdPResourceName, "description", "AT - description updated"),
					resource.TestCheckResourceAttr(samlIdPResourceName, "sso_provider", "Generic"),
					resource.TestCheckResourceAttr(samlIdPResourceName, "scim_provider", "Azure"),
				),
			},
			{
				// Import by id while every optional argument is set.
				ResourceName:      samlIdPResourceName,
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				// Import by name/<name>.
				ResourceName:      samlIdPResourceName,
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateId:     "name/" + updatedName,
			},
			{
				// Removing the optional arguments from the configuration clears
				// the description and puts the defaults back.
				Config: testAccSAMLIdPMinimalConfig(updatedName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckNoResourceAttr(samlIdPResourceName, "description"),
					resource.TestCheckResourceAttr(samlIdPResourceName, "sso_provider", "Generic"),
					resource.TestCheckResourceAttr(samlIdPResourceName, "scim_provider", "Generic"),
					resource.TestCheckResourceAttr(samlIdPResourceName, "allow_editing_external_tags", "false"),
					testAccCheckSAMLIdPAPI(client, samlIdPResourceName, func(idp *britive.IdentityProvider) error {
						if idp.Description != "" {
							return fmt.Errorf("Britive still has description %q", idp.Description)
						}
						return nil
					}),
				),
			},
		},
	})
}

// TestBritiveSAMLIdentityProviderDisappears checks that an identity provider
// deleted outside Terraform is removed from state and planned for creation.
func TestBritiveSAMLIdentityProviderDisappears(t *testing.T) {
	client := testAccBritiveClient(t)
	name := samlIdPName("SAML IdP Disappears")

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckSAMLIdPDestroy(client),
		Steps: []resource.TestStep{
			{
				Config: testAccSAMLIdPMinimalConfig(name),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckSAMLIdPExistsAPI(client, samlIdPResourceName),
					testAccDeleteSAMLIdPAPI(client, samlIdPResourceName),
				),
				ExpectNonEmptyPlan: true,
			},
			{
				// The next apply creates it again.
				Config: testAccSAMLIdPMinimalConfig(name),
				Check:  testAccCheckSAMLIdPExistsAPI(client, samlIdPResourceName),
			},
		},
	})
}

// --- SAML metadata ---------------------------------------------------------

// TestBritiveSAMLIdentityProviderMetadata covers inline metadata, changing it,
// switching to a file with the same content (no upload), changing the file,
// removing the metadata from the configuration, and import.
func TestBritiveSAMLIdentityProviderMetadata(t *testing.T) {
	client := testAccBritiveClient(t)
	name := samlIdPName("SAML IdP Metadata")
	metadataV1 := testAccSAMLMetadataXML("https://idp.example.com/saml/v1", "https://idp.example.com/saml/v1/sso")
	metadataV2 := testAccSAMLMetadataXML("https://idp.example.com/saml/v2", "https://idp.example.com/saml/v2/sso")
	metadataFile := filepath.Join(t.TempDir(), "idp-metadata.xml")
	writeMetadata := func(content string) func() {
		return func() {
			if err := os.WriteFile(metadataFile, []byte(content), 0o600); err != nil {
				t.Fatalf("writing %s: %v", metadataFile, err)
			}
		}
	}
	certDN := regexp.MustCompile(`Example IdP Signing Certificate`)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckSAMLIdPDestroy(client),
		Steps: []resource.TestStep{
			{
				// Upload on create.
				Config: testAccSAMLIdPInlineMetadataConfig(name, metadataV1),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(samlIdPResourceName, "saml_metadata_hash", sha256Hex(metadataV1)),
					resource.TestCheckResourceAttr(samlIdPResourceName, "saml_metadata_entity_id", "https://idp.example.com/saml/v1"),
					resource.TestCheckResourceAttr(samlIdPResourceName, "saml_metadata_sso_url", "https://idp.example.com/saml/v1/sso"),
					resource.TestMatchResourceAttr(samlIdPResourceName, "saml_metadata_certificate_dn", certDN),
				),
			},
			{
				// Changed inline metadata is uploaded again.
				Config: testAccSAMLIdPInlineMetadataConfig(name, metadataV2),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(samlIdPResourceName, "saml_metadata_hash", sha256Hex(metadataV2)),
					resource.TestCheckResourceAttr(samlIdPResourceName, "saml_metadata_entity_id", "https://idp.example.com/saml/v2"),
					resource.TestCheckResourceAttr(samlIdPResourceName, "saml_metadata_sso_url", "https://idp.example.com/saml/v2/sso"),
				),
			},
			{
				// Same content from a file: the hash does not change, so the
				// only planned change is the switch of arguments.
				PreConfig: writeMetadata(metadataV2),
				Config:    testAccSAMLIdPFileMetadataConfig(name, metadataFile),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckNoResourceAttr(samlIdPResourceName, "saml_metadata"),
					resource.TestCheckResourceAttr(samlIdPResourceName, "saml_metadata_file", metadataFile),
					resource.TestCheckResourceAttr(samlIdPResourceName, "saml_metadata_hash", sha256Hex(metadataV2)),
					resource.TestCheckResourceAttr(samlIdPResourceName, "saml_metadata_entity_id", "https://idp.example.com/saml/v2"),
				),
			},
			{
				// Editing the file (same path) is detected through the hash.
				PreConfig: writeMetadata(metadataV1),
				Config:    testAccSAMLIdPFileMetadataConfig(name, metadataFile),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(samlIdPResourceName, "saml_metadata_hash", sha256Hex(metadataV1)),
					resource.TestCheckResourceAttr(samlIdPResourceName, "saml_metadata_entity_id", "https://idp.example.com/saml/v1"),
					resource.TestCheckResourceAttr(samlIdPResourceName, "saml_metadata_sso_url", "https://idp.example.com/saml/v1/sso"),
				),
			},
			{
				// The metadata XML is not returned by the API, so import
				// cannot fill in the metadata arguments.
				ResourceName:            samlIdPResourceName,
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"saml_metadata", "saml_metadata_file", "saml_metadata_hash"},
			},
			{
				// Removing the metadata from the configuration does not clear
				// it in Britive: there is no call for that.
				Config: testAccSAMLIdPMinimalConfig(name),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckNoResourceAttr(samlIdPResourceName, "saml_metadata_file"),
					resource.TestCheckNoResourceAttr(samlIdPResourceName, "saml_metadata_hash"),
					resource.TestCheckResourceAttr(samlIdPResourceName, "saml_metadata_entity_id", "https://idp.example.com/saml/v1"),
				),
			},
		},
	})
}

// --- SCIM attribute mappings -----------------------------------------------

// TestBritiveSAMLIdentityProviderScimMappings covers adding, changing the SCIM
// attribute of, and removing a custom mapping, plus the computed attribute name.
func TestBritiveSAMLIdentityProviderScimMappings(t *testing.T) {
	client := testAccBritiveClient(t)
	name := samlIdPName("SAML IdP Mapping")

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckSAMLIdPDestroy(client),
		Steps: []resource.TestStep{
			{
				// Mappings set on create.
				Config: testAccSAMLIdentityProviderMappingConfig(name, []string{"department"}),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(samlIdPResourceName, "scim_attribute_mapping.#", "1"),
					resource.TestCheckTypeSetElemNestedAttrs(samlIdPResourceName, "scim_attribute_mapping.*", map[string]string{
						"scim_attribute":      "department",
						"user_attribute_name": samlIdPManagerIDKey,
					}),
					resource.TestCheckTypeSetElemAttrPair(samlIdPResourceName, "scim_attribute_mapping.*.user_attribute_id",
						"data.britive_user_attribute.manager_id", "id"),
					testAccCheckSAMLIdPCustomMappingsAPI(client, samlIdPResourceName, "department"),
				),
			},
			{
				// Change the SCIM attribute: sent as a remove and an add in one call.
				Config: testAccSAMLIdentityProviderMappingConfig(name, []string{"costCenter"}),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(samlIdPResourceName, "scim_attribute_mapping.#", "1"),
					resource.TestCheckTypeSetElemNestedAttrs(samlIdPResourceName, "scim_attribute_mapping.*", map[string]string{
						"scim_attribute":      "costCenter",
						"user_attribute_name": samlIdPManagerIDKey,
					}),
					testAccCheckSAMLIdPCustomMappingsAPI(client, samlIdPResourceName, "costCenter"),
				),
			},
			{
				// A SCIM attribute with a filter expression. It must not be one
				// a built-in mapping already uses (Mobile uses
				// phoneNumbers[type eq "mobile"]): Britive rejects that.
				Config: testAccSAMLIdentityProviderMappingConfig(name, []string{`addresses[type eq "work"].locality`}),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckTypeSetElemNestedAttrs(samlIdPResourceName, "scim_attribute_mapping.*", map[string]string{
						"scim_attribute": `addresses[type eq "work"].locality`,
					}),
					testAccCheckSAMLIdPCustomMappingsAPI(client, samlIdPResourceName, `addresses[type eq "work"].locality`),
				),
			},
			{
				ResourceName:      samlIdPResourceName,
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				// Remove all custom mappings.
				Config: testAccSAMLIdentityProviderMappingConfig(name, nil),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(samlIdPResourceName, "scim_attribute_mapping.#", "0"),
					testAccCheckSAMLIdPCustomMappingsAPI(client, samlIdPResourceName),
				),
			},
		},
	})
}

// TestBritiveSAMLIdentityProviderMultipleMappings covers several mappings on
// one identity provider, and removing only one of them.
func TestBritiveSAMLIdentityProviderMultipleMappings(t *testing.T) {
	client := testAccBritiveClient(t)
	second := testAccFindUserAttribute(t, client, func(a britive.UserAttribute) bool {
		return !a.BuiltIn && a.Name != samlIdPManagerIDKey
	})
	name := samlIdPName("SAML IdP Multi Mapping")

	config := func(includeSecond bool) string {
		blocks := `
		scim_attribute_mapping {
			user_attribute_id = data.britive_user_attribute.manager_id.id
			scim_attribute    = "department"
		}`
		if includeSecond {
			blocks += fmt.Sprintf(`
		scim_attribute_mapping {
			user_attribute_id = %q
			scim_attribute    = "title"
		}`, second.ID)
		}
		return fmt.Sprintf(`
	data "britive_user_attribute" "manager_id" {
		name = %q
	}

	resource "britive_saml_identity_provider" "new" {
		name = %q
%s
	}
`, samlIdPManagerIDKey, name, blocks)
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckSAMLIdPDestroy(client),
		Steps: []resource.TestStep{
			{
				Config: config(true),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(samlIdPResourceName, "scim_attribute_mapping.#", "2"),
					resource.TestCheckTypeSetElemNestedAttrs(samlIdPResourceName, "scim_attribute_mapping.*", map[string]string{
						"user_attribute_id":   second.ID,
						"user_attribute_name": second.Name,
						"scim_attribute":      "title",
					}),
					testAccCheckSAMLIdPCustomMappingsAPI(client, samlIdPResourceName, "department", "title"),
				),
			},
			{
				// Removing one mapping leaves the other alone.
				Config: config(false),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(samlIdPResourceName, "scim_attribute_mapping.#", "1"),
					testAccCheckSAMLIdPCustomMappingsAPI(client, samlIdPResourceName, "department"),
				),
			},
		},
	})
}

// TestBritiveSAMLIdentityProviderBuiltinOverride maps a built-in user attribute
// to another SCIM attribute. The custom mapping replaces the built-in one, and
// removing it does not bring the built-in one back. Every apply must succeed
// without an inconsistent-result error on builtin_scim_attribute_mappings.
func TestBritiveSAMLIdentityProviderBuiltinOverride(t *testing.T) {
	client := testAccBritiveClient(t)
	builtinName, builtinScim := testAccFindBuiltinMapping(t, client)
	builtin, err := client.GetAttributeByName(builtinName)
	if err != nil {
		t.Skipf("built-in user attribute %q cannot be looked up by name: %v", builtinName, err)
	}
	override := "nickName"
	if builtinScim == override {
		override = "title"
	}
	name := samlIdPName("SAML IdP Builtin Override")
	builtinKey := "builtin_scim_attribute_mappings." + builtinName

	withOverride := fmt.Sprintf(`
	resource "britive_saml_identity_provider" "new" {
		name = %q
		scim_attribute_mapping {
			user_attribute_id = %q
			scim_attribute    = %q
		}
	}
`, name, builtin.ID, override)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckSAMLIdPDestroy(client),
		Steps: []resource.TestStep{
			{
				Config: testAccSAMLIdPMinimalConfig(name),
				Check:  resource.TestCheckResourceAttr(samlIdPResourceName, builtinKey, builtinScim),
			},
			{
				Config: withOverride,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckTypeSetElemNestedAttrs(samlIdPResourceName, "scim_attribute_mapping.*", map[string]string{
						"user_attribute_name": builtinName,
						"scim_attribute":      override,
					}),
					resource.TestCheckNoResourceAttr(samlIdPResourceName, builtinKey),
				),
			},
			{
				Config: testAccSAMLIdPMinimalConfig(name),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(samlIdPResourceName, "scim_attribute_mapping.#", "0"),
					resource.TestCheckNoResourceAttr(samlIdPResourceName, builtinKey),
					testAccCheckSAMLIdPCustomMappingsAPI(client, samlIdPResourceName),
				),
			},
		},
	})
}

// TestBritiveSAMLIdentityProviderForEachDynamic covers repetition on the
// resource together with a dynamic mapping block, which leaves the block
// unknown during validation. It uses count: the test framework's state checks
// cannot address for_each instances.
func TestBritiveSAMLIdentityProviderForEachDynamic(t *testing.T) {
	client := testAccBritiveClient(t)
	base := samlIdPName("SAML IdP ForEach")

	config := fmt.Sprintf(`
	data "britive_user_attribute" "manager_id" {
		name = %q
	}

	locals {
		idps = [
			{ mappings = ["department"] },
			{ mappings = [] },
		]
	}

	resource "britive_saml_identity_provider" "each" {
		count = length(local.idps)
		name  = "%s ${count.index}"

		dynamic "scim_attribute_mapping" {
			for_each = local.idps[count.index].mappings
			content {
				user_attribute_id = data.britive_user_attribute.manager_id.id
				scim_attribute    = scim_attribute_mapping.value
			}
		}
	}
`, samlIdPManagerIDKey, base)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckSAMLIdPDestroy(client),
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("britive_saml_identity_provider.each.0", "scim_attribute_mapping.#", "1"),
					resource.TestCheckResourceAttr("britive_saml_identity_provider.each.1", "scim_attribute_mapping.#", "0"),
				),
			},
		},
	})
}

// --- Import errors ---------------------------------------------------------

func TestBritiveSAMLIdentityProviderImportErrors(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:        testAccSAMLIdPMinimalConfig("AT - import target"),
				ResourceName:  samlIdPResourceName,
				ImportState:   true,
				ImportStateId: "name/AT - this identity provider does not exist",
				ExpectError:   regexp.MustCompile(`Identity Provider Not Found`),
			},
			{
				Config:        testAccSAMLIdPMinimalConfig("AT - import target"),
				ResourceName:  samlIdPResourceName,
				ImportState:   true,
				ImportStateId: "   ",
				ExpectError:   regexp.MustCompile(`Invalid Import ID`),
			},
		},
	})
}

// TestBritiveSAMLIdentityProviderImportNonSAML checks that an identity
// provider of another type cannot be imported into this resource.
func TestBritiveSAMLIdentityProviderImportNonSAML(t *testing.T) {
	client := testAccBritiveClient(t)
	idps, err := client.GetIdentityProviders()
	if err != nil {
		t.Fatalf("listing identity providers: %v", err)
	}
	var other *britive.IdentityProvider
	for i := range *idps {
		if !strings.EqualFold((*idps)[i].Type, "SAML") {
			other = &(*idps)[i]
			break
		}
	}
	if other == nil {
		t.Skip("the tenant has no non-SAML identity provider")
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:        testAccSAMLIdPMinimalConfig(other.Name),
				ResourceName:  samlIdPResourceName,
				ImportState:   true,
				ImportStateId: other.ID,
				ExpectError:   regexp.MustCompile(`Not A SAML Identity Provider`),
			},
		},
	})
}

// --- Validation (plan only, nothing is created) ----------------------------

func TestBritiveSAMLIdentityProviderValidation(t *testing.T) {
	missingFile := filepath.Join(t.TempDir(), "missing.xml")

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:      testAccSAMLIdPMinimalConfig("AT--Invalid"),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`must not contain "--"`),
			},
			{
				Config:      testAccSAMLIdPMinimalConfig(""),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`string length must be at least 1`),
			},
			{
				Config:      testAccSAMLIdPRawConfig(`description = "no name"`),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`Missing required argument`),
			},
			{
				Config:      testAccSAMLIdPRawConfig(`name = "AT - x"`, `sso_provider = "Okta"`),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`value must be one of`),
			},
			{
				Config:      testAccSAMLIdPRawConfig(`name = "AT - x"`, `scim_provider = "generic"`),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`value must be one of`),
			},
			{
				Config: testAccSAMLIdPRawConfig(`name = "AT - x"`, `saml_metadata = "<xml/>"`,
					fmt.Sprintf(`saml_metadata_file = %q`, missingFile)),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`Invalid Attribute Combination`),
			},
			{
				Config:      testAccSAMLIdPRawConfig(`name = "AT - x"`, fmt.Sprintf(`saml_metadata_file = %q`, missingFile)),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`Cannot Read SAML Metadata File`),
			},
			{
				Config:      testAccSAMLIdPRawConfig(`name = "AT - x"`, `saml_metadata = ""`),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`string length must be at least 1`),
			},
			{
				Config: testAccSAMLIdPRawConfig(`name = "AT - x"`, `scim_attribute_mapping {
			user_attribute_id = "abc"
			scim_attribute    = "user@example.com"
		}`),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`is not a SCIM attribute`),
			},
			{
				Config: testAccSAMLIdPRawConfig(`name = "AT - x"`, `scim_attribute_mapping {
			user_attribute_id = ""
			scim_attribute    = "department"
		}`),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`string length must be at least 1`),
			},
			{
				// Computed-only attributes cannot be set.
				Config:      testAccSAMLIdPRawConfig(`name = "AT - x"`, `type = "OIDC"`),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`Invalid Configuration for Read-Only Attribute`),
			},
			{
				Config:      testAccSAMLIdPRawConfig(`name = "AT - x"`, `scim_token = { status = "Active" }`),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`Invalid Configuration for Read-Only Attribute`),
			},
		},
	})
}

// --- Configs ---------------------------------------------------------------

func testAccSAMLIdPMinimalConfig(name string) string {
	return testAccSAMLIdPRawConfig(fmt.Sprintf("name = %q", name))
}

// testAccSAMLIdPRawConfig builds the resource block from raw argument lines.
func testAccSAMLIdPRawConfig(lines ...string) string {
	return fmt.Sprintf(`
	resource "britive_saml_identity_provider" "new" {
		%s
	}
`, strings.Join(lines, "\n\t\t"))
}

func testAccSAMLIdentityProviderConfig(name, description, ssoProvider, scimProvider string, allowEditing bool) string {
	return fmt.Sprintf(`
	resource "britive_saml_identity_provider" "new" {
		name                        = %q
		description                 = %q
		sso_provider                = %q
		scim_provider               = %q
		allow_editing_external_tags = %t
	}
`, name, description, ssoProvider, scimProvider, allowEditing)
}

func testAccSAMLIdPInlineMetadataConfig(name, metadata string) string {
	return fmt.Sprintf(`
	resource "britive_saml_identity_provider" "new" {
		name          = %q
		saml_metadata = %q
	}
`, name, metadata)
}

func testAccSAMLIdPFileMetadataConfig(name, file string) string {
	return fmt.Sprintf(`
	resource "britive_saml_identity_provider" "new" {
		name               = %q
		saml_metadata_file = %q
	}
`, name, file)
}

func testAccSAMLIdentityProviderMappingConfig(name string, scimAttributes []string) string {
	blocks := ""
	for _, a := range scimAttributes {
		blocks += fmt.Sprintf(`
		scim_attribute_mapping {
			user_attribute_id = data.britive_user_attribute.manager_id.id
			scim_attribute    = %q
		}
`, a)
	}
	return fmt.Sprintf(`
	data "britive_user_attribute" "manager_id" {
		name = %q
	}

	resource "britive_saml_identity_provider" "new" {
		name = %q
%s
	}
`, samlIdPManagerIDKey, name, blocks)
}

// testAccSAMLMetadataXML returns SAML 2.0 IdP metadata with the given entity
// ID and SSO URL, signed by the throwaway test certificate.
func testAccSAMLMetadataXML(entityID, ssoURL string) string {
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<md:EntityDescriptor xmlns:md="urn:oasis:names:tc:SAML:2.0:metadata" xmlns:ds="http://www.w3.org/2000/09/xmldsig#" entityID="%[1]s">
  <md:IDPSSODescriptor WantAuthnRequestsSigned="false" protocolSupportEnumeration="urn:oasis:names:tc:SAML:2.0:protocol">
    <md:KeyDescriptor use="signing">
      <ds:KeyInfo>
        <ds:X509Data>
          <ds:X509Certificate>%[3]s</ds:X509Certificate>
        </ds:X509Data>
      </ds:KeyInfo>
    </md:KeyDescriptor>
    <md:NameIDFormat>urn:oasis:names:tc:SAML:1.1:nameid-format:emailAddress</md:NameIDFormat>
    <md:SingleSignOnService Binding="urn:oasis:names:tc:SAML:2.0:bindings:HTTP-Redirect" Location="%[2]s"/>
    <md:SingleSignOnService Binding="urn:oasis:names:tc:SAML:2.0:bindings:HTTP-POST" Location="%[2]s"/>
  </md:IDPSSODescriptor>
</md:EntityDescriptor>
`, entityID, ssoURL, samlIdPTestCertificate)
}

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// --- Checks ----------------------------------------------------------------

// testAccCheckNoSCIMTokenValue fails if any state attribute looks like it holds
// the SCIM token value.
func testAccCheckNoSCIMTokenValue(n string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[n]
		if !ok {
			return fmt.Errorf("%s not found in state", n)
		}
		for k := range rs.Primary.Attributes {
			if k == "scim_token.token" || k == "scim_token.value" || k == "token" {
				return fmt.Errorf("state must not contain a SCIM token value, found attribute %q", k)
			}
		}
		return nil
	}
}

func testAccCheckSAMLIdPExistsAPI(client *britive.Client, n string) resource.TestCheckFunc {
	return testAccCheckSAMLIdPAPI(client, n, func(idp *britive.IdentityProvider) error {
		if !strings.EqualFold(idp.Type, "SAML") {
			return fmt.Errorf("identity provider %s has type %s, want SAML", idp.ID, idp.Type)
		}
		return nil
	})
}

// testAccCheckSAMLIdPAPI reads the identity provider from Britive and runs check on it.
func testAccCheckSAMLIdPAPI(client *britive.Client, n string, check func(*britive.IdentityProvider) error) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[n]
		if !ok {
			return fmt.Errorf("%s not found in state", n)
		}
		idp, err := client.GetIdentityProvider(rs.Primary.ID)
		if err != nil {
			return fmt.Errorf("reading identity provider %s: %w", rs.Primary.ID, err)
		}
		return check(idp)
	}
}

// testAccCheckSAMLIdPCustomMappingsAPI checks that Britive holds exactly these
// custom (not built-in) SCIM attributes.
func testAccCheckSAMLIdPCustomMappingsAPI(client *britive.Client, n string, want ...string) resource.TestCheckFunc {
	return testAccCheckSAMLIdPAPI(client, n, func(idp *britive.IdentityProvider) error {
		got := map[string]bool{}
		for _, m := range idp.UserAttributeScimMappings {
			if !m.BuiltIn {
				got[m.ScimAttributeName] = true
			}
		}
		if len(got) != len(want) {
			return fmt.Errorf("Britive has custom mappings %v, want %v", got, want)
		}
		for _, w := range want {
			if !got[w] {
				return fmt.Errorf("Britive has custom mappings %v, want %v", got, want)
			}
		}
		return nil
	})
}

// testAccDeleteSAMLIdPAPI deletes the identity provider outside Terraform.
func testAccDeleteSAMLIdPAPI(client *britive.Client, n string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[n]
		if !ok {
			return fmt.Errorf("%s not found in state", n)
		}
		return client.DeleteIdentityProvider(rs.Primary.ID)
	}
}

func testAccCheckSAMLIdPDestroy(client *britive.Client) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		for _, rs := range s.RootModule().Resources {
			if rs.Type != samlIdPType {
				continue
			}
			_, err := client.GetIdentityProvider(rs.Primary.ID)
			if errors.Is(err, britive.ErrNotFound) {
				continue
			}
			if err != nil {
				return fmt.Errorf("checking identity provider %s was deleted: %w", rs.Primary.ID, err)
			}
			return fmt.Errorf("identity provider %s still exists", rs.Primary.ID)
		}
		return nil
	}
}

// --- Tenant lookups --------------------------------------------------------

// testAccFindUserAttribute returns the first user attribute that matches, or
// skips the test when the tenant has none.
func testAccFindUserAttribute(t *testing.T, client *britive.Client, match func(britive.UserAttribute) bool) britive.UserAttribute {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, client.APIBaseURL+"/users/attributes", nil)
	if err != nil {
		t.Fatalf("building user attribute request: %v", err)
	}
	body, err := client.Do(req)
	if err != nil {
		t.Fatalf("listing user attributes: %v", err)
	}
	var attrs []britive.UserAttribute
	if err := json.Unmarshal(body, &attrs); err != nil {
		t.Fatalf("reading user attributes: %v", err)
	}
	for _, a := range attrs {
		if match(a) {
			return a
		}
	}
	t.Skip("the tenant has no user attribute this test needs")
	return britive.UserAttribute{}
}

// testAccFindBuiltinMapping creates a temporary SAML identity provider to read
// one built-in SCIM mapping (user attribute name and SCIM attribute), then
// deletes it.
func testAccFindBuiltinMapping(t *testing.T, client *britive.Client) (string, string) {
	t.Helper()
	idp, err := client.CreateIdentityProvider(britive.IdentityProviderCreateRequest{
		Name: samlIdPName("SAML IdP Builtin Probe"),
		Type: "SAML",
	})
	if err != nil {
		t.Fatalf("creating probe identity provider: %v", err)
	}
	defer func() {
		if err := client.DeleteIdentityProvider(idp.ID); err != nil && !errors.Is(err, britive.ErrNotFound) {
			t.Errorf("deleting probe identity provider %s: %v", idp.ID, err)
		}
	}()
	full, err := client.GetIdentityProvider(idp.ID)
	if err != nil {
		t.Fatalf("reading probe identity provider: %v", err)
	}
	for _, m := range full.UserAttributeScimMappings {
		if m.BuiltIn && m.AttributeName != "" && m.ScimAttributeName != "" {
			return m.AttributeName, m.ScimAttributeName
		}
	}
	t.Skip("new identity providers have no built-in SCIM mappings")
	return "", ""
}
