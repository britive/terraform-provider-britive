package tests

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"testing"
	"time"

	"github.com/britive/terraform-provider-britive/britive-client-go"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// The OIDC identity provider tests need two custom (not built-in) identity
// attributes on the test tenant for the mapping steps; they skip when there
// are fewer. Every identity provider they use is created and deleted by
// the tests themselves.

const (
	oidcIdPType         = "britive_oidc_identity_provider"
	oidcIdPResourceName = "britive_oidc_identity_provider.new"
)

// oidcIdPSuffix makes names and issuer URLs unique, so parallel or leftover
// runs never collide on the tenant (both must be unique).
func oidcIdPSuffix() string {
	return fmt.Sprintf("%d", time.Now().UnixNano()%1_000_000_000)
}

// TestBritiveOIDCIdentityProvider covers create with defaults only, setting
// every optional argument, in-place updates of every field, import, and
// removing every optional argument again.
func TestBritiveOIDCIdentityProvider(t *testing.T) {
	client := testAccBritiveClient(t)
	repoAttributeID, envAttributeID := testAccCustomAttributeIDs(t, client)
	suffix := oidcIdPSuffix()
	name := "AT - OIDC IdP " + suffix
	issuer := "https://oidc-" + suffix + ".example.com"
	updatedName := name + " Updated"
	updatedIssuer := "https://oidc-" + suffix + "-updated.example.com"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckOIDCIdPDestroy(client),
		Steps: []resource.TestStep{
			{
				Config: testAccOIDCIdPMinimalConfig(name, issuer),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet(oidcIdPResourceName, "id"),
					resource.TestCheckResourceAttr(oidcIdPResourceName, "name", name),
					resource.TestCheckResourceAttr(oidcIdPResourceName, "issuer_url", issuer),
					resource.TestCheckNoResourceAttr(oidcIdPResourceName, "description"),
					resource.TestCheckNoResourceAttr(oidcIdPResourceName, "allowed_audiences.#"),
					resource.TestCheckResourceAttr(oidcIdPResourceName, "validation_window", "30"),
					resource.TestCheckResourceAttr(oidcIdPResourceName, "attribute_mapping.#", "0"),
					testAccCheckOIDCIdPAPI(client, func(idp *britive.WorkloadIdentityProvider) error {
						if idp.IdpType != britive.WorkloadIdentityProviderTypeOIDC || idp.ValidationWindow != 30 {
							return fmt.Errorf("Britive has type=%s window=%d, want OIDC/30", idp.IdpType, idp.ValidationWindow)
						}
						return nil
					}),
				),
			},
			{
				Config: testAccOIDCIdPFullConfig(name, "AT - description", issuer, `["aud-1", "aud-2"]`, 60, repoAttributeID, envAttributeID),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(oidcIdPResourceName, "description", "AT - description"),
					resource.TestCheckResourceAttr(oidcIdPResourceName, "allowed_audiences.#", "2"),
					resource.TestCheckTypeSetElemAttr(oidcIdPResourceName, "allowed_audiences.*", "aud-1"),
					resource.TestCheckTypeSetElemAttr(oidcIdPResourceName, "allowed_audiences.*", "aud-2"),
					resource.TestCheckResourceAttr(oidcIdPResourceName, "validation_window", "60"),
					resource.TestCheckResourceAttr(oidcIdPResourceName, "attribute_mapping.#", "2"),
					resource.TestCheckTypeSetElemNestedAttrs(oidcIdPResourceName, "attribute_mapping.*", map[string]string{
						"idp_attribute":     "repository",
						"user_attribute_id": repoAttributeID,
						"match_type":        "REGEX",
					}),
					resource.TestCheckTypeSetElemNestedAttrs(oidcIdPResourceName, "attribute_mapping.*", map[string]string{
						"idp_attribute":     "environment",
						"user_attribute_id": envAttributeID,
						"match_type":        "EXACT",
					}),
					testAccCheckOIDCIdPAPI(client, func(idp *britive.WorkloadIdentityProvider) error {
						if len(idp.AttributesMap) != 2 || len(idp.AllowedAudiences) != 2 || idp.ValidationWindow != 60 {
							return fmt.Errorf("Britive has %d mappings, %d audiences, window %d; want 2/2/60",
								len(idp.AttributesMap), len(idp.AllowedAudiences), idp.ValidationWindow)
						}
						return nil
					}),
				),
			},
			{
				// Rename, change the issuer, audiences and window, drop one mapping.
				Config: testAccOIDCIdPFullConfig(updatedName, "AT - description updated", updatedIssuer, `["aud-3"]`, 45, repoAttributeID, envAttributeID, "environment"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(oidcIdPResourceName, "name", updatedName),
					resource.TestCheckResourceAttr(oidcIdPResourceName, "description", "AT - description updated"),
					resource.TestCheckResourceAttr(oidcIdPResourceName, "issuer_url", updatedIssuer),
					resource.TestCheckResourceAttr(oidcIdPResourceName, "allowed_audiences.#", "1"),
					resource.TestCheckTypeSetElemAttr(oidcIdPResourceName, "allowed_audiences.*", "aud-3"),
					resource.TestCheckResourceAttr(oidcIdPResourceName, "validation_window", "45"),
					resource.TestCheckResourceAttr(oidcIdPResourceName, "attribute_mapping.#", "1"),
					testAccCheckOIDCIdPAPI(client, func(idp *britive.WorkloadIdentityProvider) error {
						if idp.Name != updatedName || idp.IssuerURL != updatedIssuer || len(idp.AttributesMap) != 1 {
							return fmt.Errorf("Britive has name=%q issuer=%q mappings=%d", idp.Name, idp.IssuerURL, len(idp.AttributesMap))
						}
						return nil
					}),
				),
			},
			{
				ResourceName:      oidcIdPResourceName,
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				// Remove every optional argument: the API is cleared and the
				// window goes back to its default.
				Config: testAccOIDCIdPMinimalConfig(updatedName, updatedIssuer),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckNoResourceAttr(oidcIdPResourceName, "allowed_audiences.#"),
					resource.TestCheckResourceAttr(oidcIdPResourceName, "validation_window", "30"),
					resource.TestCheckResourceAttr(oidcIdPResourceName, "attribute_mapping.#", "0"),
					testAccCheckOIDCIdPAPI(client, func(idp *britive.WorkloadIdentityProvider) error {
						if len(idp.AttributesMap) != 0 || len(idp.AllowedAudiences) != 0 || idp.Description != "" {
							return fmt.Errorf("Britive still has %d mappings, %d audiences, description %q",
								len(idp.AttributesMap), len(idp.AllowedAudiences), idp.Description)
						}
						return nil
					}),
				),
			},
		},
	})
}

// TestBritiveOIDCIdentityProviderInvalidConfig checks the plan-time validation.
func TestBritiveOIDCIdentityProviderInvalidConfig(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: `
resource "britive_oidc_identity_provider" "new" {
  name              = "AT - invalid"
  issuer_url        = "https://invalid.example.com"
  validation_window = 0
}`,
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`must be at least 1`),
			},
			{
				Config: `
resource "britive_oidc_identity_provider" "new" {
  name       = "AT - invalid"
  issuer_url = "https://invalid.example.com"

  attribute_mapping {
    idp_attribute     = "sub"
    user_attribute_id = "any"
    match_type        = "FUZZY"
  }
}`,
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`value must be one of`),
			},
			{
				Config: `
resource "britive_oidc_identity_provider" "new" {
  name       = "AT - invalid"
  issuer_url = "https://invalid.example.com"

  attribute_mapping {
    idp_attribute     = "repository"
    user_attribute_id = "same-attribute"
  }

  attribute_mapping {
    idp_attribute     = "environment"
    user_attribute_id = "same-attribute"
  }
}`,
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`Each identity attribute can be mapped only once`),
			},
			{
				Config: `
resource "britive_oidc_identity_provider" "new" {
  name       = "AT - invalid"
  issuer_url = "https://invalid.example.com"
}

import {
  to = britive_oidc_identity_provider.new
  id = "not-a-number"
}`,
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`Import ID must be the numeric identity provider id`),
			},
		},
	})
}

func testAccOIDCIdPMinimalConfig(name, issuer string) string {
	return fmt.Sprintf(`
resource "britive_oidc_identity_provider" "new" {
  name       = %q
  issuer_url = %q
}`, name, issuer)
}

// testAccOIDCIdPFullConfig sets every argument. It maps the "repository"
// claim with REGEX and the "environment" claim with EXACT, each to its own
// identity attribute; pass claim names in only to keep just those mappings.
func testAccOIDCIdPFullConfig(name, description, issuer, audiences string, window int, repoAttributeID, envAttributeID string, only ...string) string {
	matchTypes := map[string]string{"repository": "REGEX", "environment": "EXACT"}
	attributeIDs := map[string]string{"repository": repoAttributeID, "environment": envAttributeID}
	keep := func(claim string) bool {
		if len(only) == 0 {
			return true
		}
		for _, o := range only {
			if o == claim {
				return true
			}
		}
		return false
	}

	blocks := ""
	for _, claim := range []string{"repository", "environment"} {
		if !keep(claim) {
			continue
		}
		blocks += fmt.Sprintf(`
  attribute_mapping {
    idp_attribute     = %q
    user_attribute_id = %q
    match_type        = %q
  }
`, claim, attributeIDs[claim], matchTypes[claim])
	}

	return fmt.Sprintf(`
resource "britive_oidc_identity_provider" "new" {
  name              = %q
  description       = %q
  issuer_url        = %q
  allowed_audiences = %s
  validation_window = %d
%s}`, name, description, issuer, audiences, window, blocks)
}

// testAccCustomAttributeIDs returns the ids of two custom identity
// attributes, or skips the test when the tenant has fewer.
func testAccCustomAttributeIDs(t *testing.T, client *britive.Client) (string, string) {
	t.Helper()
	req, err := http.NewRequest("GET", fmt.Sprintf("%s/users/attributes", client.APIBaseURL), nil)
	if err != nil {
		t.Fatalf("building attribute request: %v", err)
	}
	body, err := client.Do(req)
	if err != nil {
		t.Fatalf("listing identity attributes: %v", err)
	}
	var attributes []britive.UserAttribute
	if err := json.Unmarshal(body, &attributes); err != nil {
		t.Fatalf("decoding identity attributes: %v", err)
	}
	var ids []string
	for _, a := range attributes {
		if !a.BuiltIn {
			ids = append(ids, a.ID)
		}
	}
	if len(ids) < 2 {
		t.Skip("the tenant has fewer than two custom identity attributes; skipping OIDC identity provider mapping test")
	}
	return ids[0], ids[1]
}

func testAccCheckOIDCIdPAPI(client *britive.Client, check func(*britive.WorkloadIdentityProvider) error) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[oidcIdPResourceName]
		if !ok {
			return fmt.Errorf("%s not found in state", oidcIdPResourceName)
		}
		idp, err := client.GetWorkloadIdentityProvider(rs.Primary.ID)
		if err != nil {
			return fmt.Errorf("reading identity provider %s: %w", rs.Primary.ID, err)
		}
		return check(idp)
	}
}

func testAccCheckOIDCIdPDestroy(client *britive.Client) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		for _, rs := range s.RootModule().Resources {
			if rs.Type != oidcIdPType {
				continue
			}
			_, err := client.GetWorkloadIdentityProvider(rs.Primary.ID)
			if errors.Is(err, britive.ErrNotFound) {
				continue
			}
			if err != nil {
				return fmt.Errorf("checking identity provider %s after destroy: %w", rs.Primary.ID, err)
			}
			return fmt.Errorf("identity provider %s still exists in Britive after destroy", rs.Primary.ID)
		}
		return nil
	}
}
