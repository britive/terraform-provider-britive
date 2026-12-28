package tests

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"testing"

	britive "github.com/britive/terraform-provider-britive/britive-client-go"
	"github.com/britive/terraform-provider-britive/britive/helpers/errs"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

// Acceptance tests for Bridges: britive_resource_manager_bridge (with its tokens map)
// and britive_resource_manager_bridge_labels.
// The token ephemeral resource is tested in ephemeral_resource_manager_bridge_token_test.go.
//
// Every test needs BRITIVE_TENANT and BRITIVE_TOKEN: besides running Terraform, the tests call
// the API directly to change things "outside Terraform" (drift) and to check what Terraform
// left behind. After every apply step the test framework also runs a plan and fails if it is
// not empty, so each step checks that the plan settles.

const (
	brBridge     = "britive_resource_manager_bridge.bridge"
	brBridgeB    = "britive_resource_manager_bridge.bridge_b"
	brLabels     = "britive_resource_manager_bridge_labels.labels"
	brBridgeType = "britive_resource_manager_bridge"
	brNotFoundRe = `(?i)(non-existent remote object|not found|Error Reading Bridge)`
)

// ---------------------------------------------------------------------------
// A. Bridge resource
// ---------------------------------------------------------------------------

// TestBritiveBridge covers the Bridge lifecycle:
//  1. create with only a name: every optional field gets its default, the default token is
//     taken over
//  2. set every optional field: updated in place, bridge_id unchanged
//  3. rename and change every field again: updated in place, bridge_id unchanged
//  4. remove every optional field: each one resets to its default, in state and in Britive
//  5. import by the resource id, and by the bare Bridge ID
//  6. refresh-only: no changes
func TestBritiveBridge(t *testing.T) {
	client := testAccBritiveClient(t)
	name := "AT-Bridge Lifecycle"
	renamed := "AT-Bridge Lifecycle Renamed"
	var bridgeID string

	full := func(n, desc string, keepAlive, disconnect int) string {
		return fmt.Sprintf(`
		resource "britive_resource_manager_bridge" "bridge" {
			name               = %q
			description        = %q
			keep_alive_seconds = %d
			disconnect_seconds = %d
			tokens = { default = { status = "ACTIVE" } }
		}`, n, desc, keepAlive, disconnect)
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckBridgeDestroy(client),
		Steps: []resource.TestStep{
			{
				Config: testAccBridgeMinimal("bridge", name),
				Check: resource.ComposeTestCheckFunc(
					testAccCaptureAttr(brBridge, "bridge_id", &bridgeID),
					resource.TestCheckResourceAttrWith(brBridge, "id", func(v string) error {
						if want := "resource-manager/bridges/" + bridgeID; v != want {
							return fmt.Errorf("id = %q, want %q", v, want)
						}
						return nil
					}),
					resource.TestCheckResourceAttr(brBridge, "name", name),
					resource.TestCheckResourceAttr(brBridge, "description", ""),
					resource.TestCheckResourceAttr(brBridge, "keep_alive_seconds", "60"),
					resource.TestCheckResourceAttr(brBridge, "disconnect_seconds", "86400"),
					resource.TestCheckResourceAttr(brBridge, "broker_count", "0"),
					resource.TestCheckResourceAttr(brBridge, "tokens.default.status", "ACTIVE"),
					testAccCheckBridgeTokenIDAttr(brBridge, "default", &bridgeID),
					testAccCheckBridgeTokenNamesAPI(client, &bridgeID, "default"),
					testAccCheckBridgeAPI(client, &bridgeID, name, "", 60, 86400),
				),
			},
			{
				Config:           full(name, "AT Bridge", 120, 3600),
				ConfigPlanChecks: expectAction(brBridge, plancheck.ResourceActionUpdate),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckAttrEquals(brBridge, "bridge_id", &bridgeID),
					resource.TestCheckResourceAttr(brBridge, "description", "AT Bridge"),
					resource.TestCheckResourceAttr(brBridge, "keep_alive_seconds", "120"),
					resource.TestCheckResourceAttr(brBridge, "disconnect_seconds", "3600"),
					testAccCheckBridgeAPI(client, &bridgeID, name, "AT Bridge", 120, 3600),
				),
			},
			{
				Config:           full(renamed, "AT Bridge updated", 180, 7200),
				ConfigPlanChecks: expectAction(brBridge, plancheck.ResourceActionUpdate),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckAttrEquals(brBridge, "bridge_id", &bridgeID),
					resource.TestCheckResourceAttr(brBridge, "name", renamed),
					testAccCheckBridgeAPI(client, &bridgeID, renamed, "AT Bridge updated", 180, 7200),
				),
			},
			{
				Config:           testAccBridgeMinimal("bridge", renamed),
				ConfigPlanChecks: expectAction(brBridge, plancheck.ResourceActionUpdate),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckAttrEquals(brBridge, "bridge_id", &bridgeID),
					resource.TestCheckResourceAttr(brBridge, "description", ""),
					resource.TestCheckResourceAttr(brBridge, "keep_alive_seconds", "60"),
					resource.TestCheckResourceAttr(brBridge, "disconnect_seconds", "86400"),
					testAccCheckBridgeAPI(client, &bridgeID, renamed, "", 60, 86400),
				),
			},
			{
				ResourceName:      brBridge,
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				ResourceName:      brBridge,
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateIdFunc: func(*terraform.State) (string, error) { return bridgeID, nil },
			},
			{
				RefreshState: true,
			},
		},
	})
}

// TestBritiveBridgeValidation checks the plan-time checks of the Bridge resource. These run as
// plan-only steps, so no API call is made.
func TestBritiveBridgeValidation(t *testing.T) {
	bridge := func(attrs, tokens string) string {
		return fmt.Sprintf(`
		resource "britive_resource_manager_bridge" "bridge" {
			name   = "AT-Bridge-Validation"
			tokens = { %s }
			%s
		}`, tokens, attrs)
	}
	named := func(name string) string {
		return fmt.Sprintf(`
		resource "britive_resource_manager_bridge" "bridge" {
			name   = %q
			tokens = { default = { status = "ACTIVE" } }
		}`, name)
	}
	defaultToken := `default = { status = "ACTIVE" }`

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				// tokens is required.
				Config: `
				resource "britive_resource_manager_bridge" "bridge" {
					name = "AT-Bridge-Validation"
				}`,
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`(?i)Missing required argument`),
			},
			{
				Config:      bridge(`keep_alive_seconds = 59`, defaultToken),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`value must be between 60 and 1200`),
			},
			{
				Config:      bridge(`keep_alive_seconds = 1201`, defaultToken),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`value must be between 60 and 1200`),
			},
			{
				Config:      bridge(`disconnect_seconds = 0`, defaultToken),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`value must be between 1 and`),
			},
			{
				Config:      bridge(`disconnect_seconds = -5`, defaultToken),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`value must be between 1 and`),
			},
			{
				Config:      bridge(fmt.Sprintf(`description = %q`, strings.Repeat("d", 1025)), defaultToken),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`(?i)string length must be at most 1024`),
			},
			{
				Config:      named("AT.Bridge"),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`must contain only letters, numbers, underscore,\s+hyphen\s+and\s+space`),
			},
			{
				Config:      named(""),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`(?i)string length must be between 1 and 256`),
			},
			{
				Config:      named(strings.Repeat("a", 257)),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`(?i)string length must be between 1 and 256`),
			},
			{
				// The limits themselves are accepted.
				Config:             bridge(`keep_alive_seconds = 60`, defaultToken),
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
			{
				Config:             bridge(`keep_alive_seconds = 1200`, defaultToken),
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
			{
				// A new Bridge must include the default token.
				Config:      bridge(``, `"ci-token" = { status = "ACTIVE" }`),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`Missing Default Bridge Token`),
			},
			{
				Config:      bridge(``, ``),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`at least one token`),
			},
			{
				Config:      bridge(``, `default = { status = "active" }`),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`value must be one of`),
			},
			{
				Config:      bridge(``, `default = { status = "INACTIVE" }`),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`at\s+least\s+1\s+ACTIVE\s+token\s+per\s+Bridge`),
			},
			{
				Config:      bridge(``, `default = { status = "ACTIVE" }, a = { status = "ACTIVE" }, b = { status = "ACTIVE" }`),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`at\s+most\s+2\s+ACTIVE\s+tokens\s+per\s+Bridge`),
			},
			{
				Config:      bridge(``, `default = { status = "ACTIVE" }, a = { status = "INACTIVE" }, b = { status = "INACTIVE" }, c = { status = "INACTIVE" }`),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`at\s+most\s+3\s+tokens\s+per\s+Bridge`),
			},
			{
				Config:      bridge(``, `default = { status = "ACTIVE" }, "bad name" = { status = "INACTIVE" }`),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`Invalid Token Name`),
			},
		},
	})
}

// TestBritiveBridgeDuplicateName: creating a second Bridge with a name that is already used
// fails, and only one Bridge with that name is left.
func TestBritiveBridgeDuplicateName(t *testing.T) {
	client := testAccBritiveClient(t)
	name := "AT-Bridge-Duplicate-Name"
	bridge := testAccBridgeMinimal("bridge", name)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckBridgeDestroy(client),
		Steps: []resource.TestStep{
			{
				Config: bridge,
			},
			{
				Config:      bridge + testAccBridgeMinimal("bridge_b", name),
				ExpectError: regexp.MustCompile(`(?i)(already exists|Error Creating Bridge)`),
			},
			{
				Config: bridge,
				Check:  testAccCheckBridgeNameCountAPI(client, name, 1),
			},
		},
	})
}

// TestBritiveBridgeDrift:
//  1. create the Bridge
//  2. change it and the default token's description through the API: the plan updates both
//     back
//  3. delete it through the API: the plan creates it again
func TestBritiveBridgeDrift(t *testing.T) {
	client := testAccBritiveClient(t)
	name := "AT-Bridge-Drift"
	var bridgeID, firstBridgeID string

	config := fmt.Sprintf(`
	resource "britive_resource_manager_bridge" "bridge" {
		name               = %q
		description        = "AT drift"
		keep_alive_seconds = 120
		disconnect_seconds = 3600
		tokens = { default = { status = "ACTIVE" } }
	}`, name)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckBridgeDestroy(client),
		Steps: []resource.TestStep{
			{
				Config: config,
				Check:  testAccCaptureAttr(brBridge, "bridge_id", &bridgeID),
			},
			{
				PreConfig: func() {
					if _, err := client.UpdateBridge(bridgeID, britive.BridgeRequest{
						Name: name, Description: "changed outside Terraform", KeepAliveSeconds: 300, DisconnectSeconds: 1000,
					}); err != nil {
						t.Fatalf("changing Bridge outside Terraform: %v", err)
					}
					desc := "changed outside Terraform"
					if _, err := client.UpdateBridgeToken(bridgeID, "default", britive.RemoteBrokerPoolTokenUpdateRequest{
						Description: &desc,
					}); err != nil {
						t.Fatalf("changing default token outside Terraform: %v", err)
					}
				},
				Config:           config,
				ConfigPlanChecks: expectAction(brBridge, plancheck.ResourceActionUpdate),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckBridgeAPI(client, &bridgeID, name, "AT drift", 120, 3600),
					testAccCheckBridgeTokenAPI(client, &bridgeID, "default", "ACTIVE", ""),
				),
			},
			{
				PreConfig: func() {
					firstBridgeID = bridgeID
					if err := client.DeleteBridge(bridgeID); err != nil {
						t.Fatalf("deleting Bridge outside Terraform: %v", err)
					}
				},
				Config:           config,
				ConfigPlanChecks: expectAction(brBridge, plancheck.ResourceActionCreate),
				Check: resource.ComposeTestCheckFunc(
					testAccCaptureAttr(brBridge, "bridge_id", &bridgeID),
					testAccCheckAttrNotEquals(brBridge, "bridge_id", &firstBridgeID),
					testAccCheckBridgeAPI(client, &bridgeID, name, "AT drift", 120, 3600),
				),
			},
		},
	})
}

// TestBritiveBridgeImportErrors: importing a Bridge that does not exist, and Bridge labels
// with an invalid import ID, both fail.
func TestBritiveBridgeImportErrors(t *testing.T) {
	client := testAccBritiveClient(t)
	name := "AT-Bridge-Import-Errors"

	base := testAccBridgeMinimal("bridge", name)
	withChildren := base + `
	resource "britive_resource_manager_bridge" "missing" {
		name   = "AT-Bridge-Import-Errors-Missing"
		tokens = { default = { status = "ACTIVE" } }
	}

	resource "britive_resource_manager_bridge_labels" "labels" {
		bridge_id = britive_resource_manager_bridge.bridge.bridge_id
		resource_labels {
			label_key = "AT-Bridge-Region"
			values    = []
		}
	}`

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckBridgeDestroy(client),
		Steps: []resource.TestStep{
			{
				Config: base,
			},
			{
				Config:        withChildren,
				ResourceName:  "britive_resource_manager_bridge.missing",
				ImportState:   true,
				ImportStateId: "AT-does-not-exist",
				ExpectError:   regexp.MustCompile(brNotFoundRe),
			},
			{
				Config:        withChildren,
				ResourceName:  "britive_resource_manager_bridge.missing",
				ImportState:   true,
				ImportStateId: "a/b/c/d",
				ExpectError:   regexp.MustCompile(`Invalid Import ID`),
			},
			{
				Config:        withChildren,
				ResourceName:  brLabels,
				ImportState:   true,
				ImportStateId: "a/b/c",
				ExpectError:   regexp.MustCompile(`Invalid Import ID`),
			},
		},
	})
}

// ---------------------------------------------------------------------------
// B. Tokens in the Bridge resource
// ---------------------------------------------------------------------------

// testAccBridgeWithTokens builds the Bridge "bridge" with the given tokens map entries, each
// written as `name = { status = "...", ... }`.
func testAccBridgeWithTokens(name string, tokens ...string) string {
	return fmt.Sprintf(`
	resource "britive_resource_manager_bridge" "bridge" {
		name = %q
		tokens = {
			%s
		}
	}
	`, name, strings.Join(tokens, "\n\t\t\t"))
}

// TestBritiveBridgeTokens covers the tokens map:
//  1. tokens = { default }: the existing default token is taken over (not created again), and
//     its description is "" (no description configured)
//  2. add an INACTIVE token with a description: created, default unchanged
//  3. set it ACTIVE and change its description: updated in place, same value
//  4. remove default: the other token is ACTIVE, so default is deleted
//  5. rotate in one apply: replace the token with a new one; the new token is created and
//     activated before the old one is deleted
//  6. import by Bridge ID: the tokens are read into the state, without values
//  7. refresh-only: no changes
func TestBritiveBridgeTokens(t *testing.T) {
	client := testAccBritiveClient(t)
	name := "AT-Bridge-Tokens"
	var bridgeID, defaultValue, ciValue string

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckBridgeDestroy(client),
		Steps: []resource.TestStep{
			{
				Config: testAccBridgeWithTokens(name, `default = { status = "ACTIVE" }`),
				Check: resource.ComposeTestCheckFunc(
					testAccCaptureAttr(brBridge, "bridge_id", &bridgeID),
					resource.TestCheckResourceAttr(brBridge, "tokens.%", "1"),
					resource.TestCheckResourceAttr(brBridge, "tokens.default.status", "ACTIVE"),
					resource.TestCheckResourceAttr(brBridge, "tokens.default.description", ""),
					resource.TestCheckResourceAttrSet(brBridge, "tokens.default.created"),
					testAccCheckBridgeTokenIDAttr(brBridge, "default", &bridgeID),
					testAccCheckBridgeTokenNamesAPI(client, &bridgeID, "default"),
					testAccCheckBridgeTokenAPI(client, &bridgeID, "default", "ACTIVE", ""),
					testAccCaptureBridgeTokenValueAPI(client, &bridgeID, "default", &defaultValue),
				),
			},
			{
				Config: testAccBridgeWithTokens(name,
					`default = { status = "ACTIVE" }`,
					`"AT-ci" = { status = "INACTIVE", description = "AT CI token" }`),
				ConfigPlanChecks: expectAction(brBridge, plancheck.ResourceActionUpdate),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(brBridge, "tokens.%", "2"),
					resource.TestCheckResourceAttr(brBridge, "tokens.AT-ci.status", "INACTIVE"),
					testAccCheckBridgeTokenIDAttr(brBridge, "AT-ci", &bridgeID),
					testAccCheckBridgeTokenAPI(client, &bridgeID, "AT-ci", "INACTIVE", "AT CI token"),
					testAccCheckBridgeTokenValueAPI(client, &bridgeID, "default", &defaultValue),
					testAccCaptureBridgeTokenValueAPI(client, &bridgeID, "AT-ci", &ciValue),
				),
			},
			{
				Config: testAccBridgeWithTokens(name,
					`default = { status = "ACTIVE" }`,
					`"AT-ci" = { status = "ACTIVE", description = "AT CI token updated" }`),
				ConfigPlanChecks: expectAction(brBridge, plancheck.ResourceActionUpdate),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckBridgeTokenAPI(client, &bridgeID, "AT-ci", "ACTIVE", "AT CI token updated"),
					testAccCheckBridgeTokenValueAPI(client, &bridgeID, "AT-ci", &ciValue),
				),
			},
			{
				Config: testAccBridgeWithTokens(name,
					`"AT-ci" = { status = "ACTIVE", description = "AT CI token updated" }`),
				ConfigPlanChecks: expectAction(brBridge, plancheck.ResourceActionUpdate),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(brBridge, "tokens.%", "1"),
					testAccCheckBridgeTokenNamesAPI(client, &bridgeID, "AT-ci"),
				),
			},
			{
				Config: testAccBridgeWithTokens(name, `"AT-ops" = { status = "ACTIVE" }`),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckAttrEquals(brBridge, "bridge_id", &bridgeID),
					testAccCheckBridgeTokenNamesAPI(client, &bridgeID, "AT-ops"),
					testAccCheckBridgeTokenAPI(client, &bridgeID, "AT-ops", "ACTIVE", ""),
				),
			},
			{
				ResourceName:      brBridge,
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateIdFunc: func(*terraform.State) (string, error) { return bridgeID, nil },
			},
			{
				RefreshState: true,
			},
		},
	})
}

// TestBritiveBridgeTokensWithoutDefault: the default token is required only when the Bridge
// is created:
//  1. create without default: fails in the plan, nothing is created
//  2. create with default and two more tokens
//  3. remove default: the Bridge already exists, so default is deleted like any other token
func TestBritiveBridgeTokensWithoutDefault(t *testing.T) {
	client := testAccBritiveClient(t)
	name := "AT-Bridge-Tokens-No-Default"
	var bridgeID string
	ci := `"AT-ci" = { status = "ACTIVE", description = "AT CI token" }`
	spare := `"AT-spare" = { status = "INACTIVE" }`

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckBridgeDestroy(client),
		Steps: []resource.TestStep{
			{
				Config:      testAccBridgeWithTokens(name, ci, spare),
				ExpectError: regexp.MustCompile(`Missing Default Bridge Token`),
			},
			{
				Config: testAccBridgeWithTokens(name, `default = { status = "ACTIVE" }`, ci, spare),
				Check: resource.ComposeTestCheckFunc(
					testAccCaptureAttr(brBridge, "bridge_id", &bridgeID),
					testAccCheckBridgeNameCountAPI(client, name, 1),
					testAccCheckBridgeTokenNamesAPI(client, &bridgeID, "default", "AT-ci", "AT-spare"),
				),
			},
			{
				Config:           testAccBridgeWithTokens(name, ci, spare),
				ConfigPlanChecks: expectAction(brBridge, plancheck.ResourceActionUpdate),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(brBridge, "tokens.%", "2"),
					testAccCheckBridgeTokenNamesAPI(client, &bridgeID, "AT-ci", "AT-spare"),
					testAccCheckBridgeTokenAPI(client, &bridgeID, "AT-ci", "ACTIVE", "AT CI token"),
					testAccCheckBridgeTokenAPI(client, &bridgeID, "AT-spare", "INACTIVE", ""),
				),
			},
		},
	})
}

// TestBritiveBridgeTokensNoActive: tokens without an ACTIVE token fail in the plan, before any
// API call, and the Bridge's tokens are left unchanged:
//  1. create with default ACTIVE and AT-ci INACTIVE
//  2. set default INACTIVE: the plan fails
//  3. drop default and keep only AT-ci INACTIVE: the plan fails, so default is not deleted
//  4. back to the first configuration: nothing to change, and Britive still holds both tokens
func TestBritiveBridgeTokensNoActive(t *testing.T) {
	client := testAccBritiveClient(t)
	name := "AT-Bridge-Tokens-No-Active"
	var bridgeID string
	ci := `"AT-ci" = { status = "INACTIVE" }`
	noActive := regexp.MustCompile(`at\s+least\s+1\s+ACTIVE\s+token\s+per\s+Bridge`)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckBridgeDestroy(client),
		Steps: []resource.TestStep{
			{
				Config: testAccBridgeWithTokens(name, `default = { status = "ACTIVE" }`, ci),
				Check:  testAccCaptureAttr(brBridge, "bridge_id", &bridgeID),
			},
			{
				Config:      testAccBridgeWithTokens(name, `default = { status = "INACTIVE" }`, ci),
				PlanOnly:    true,
				ExpectError: noActive,
			},
			{
				Config:      testAccBridgeWithTokens(name, ci),
				PlanOnly:    true,
				ExpectError: noActive,
			},
			{
				Config:           testAccBridgeWithTokens(name, `default = { status = "ACTIVE" }`, ci),
				ConfigPlanChecks: expectAction(brBridge, plancheck.ResourceActionNoop),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckBridgeTokenNamesAPI(client, &bridgeID, "AT-ci", "default"),
					testAccCheckBridgeTokenAPI(client, &bridgeID, "default", "ACTIVE", ""),
					testAccCheckBridgeTokenAPI(client, &bridgeID, "AT-ci", "INACTIVE", ""),
				),
			},
		},
	})
}

// TestBritiveBridgeTokensNoActiveOnCreate: a new Bridge with default INACTIVE as its only token
// fails in the plan, so no Bridge is created (CheckDestroy also looks the Bridge up by name).
func TestBritiveBridgeTokensNoActiveOnCreate(t *testing.T) {
	client := testAccBritiveClient(t)
	name := "AT-Bridge-Tokens-No-Active-Create"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: resource.ComposeTestCheckFunc(
			testAccCheckBridgeDestroy(client),
			testAccCheckBridgeNameCountAPI(client, name, 0),
		),
		Steps: []resource.TestStep{
			{
				Config:      testAccBridgeWithTokens(name, `default = { status = "INACTIVE" }`),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`at\s+least\s+1\s+ACTIVE\s+token\s+per\s+Bridge`),
			},
		},
	})
}

// TestBritiveBridgeTokensOverLimit: more than 2 ACTIVE tokens or more than 3 tokens fail in the
// plan, before any API call, so default (the token the brokers use) is never deleted before
// Britive rejects the set:
//  1. create with default ACTIVE
//  2. default plus 2 more ACTIVE tokens (3 ACTIVE): the plan fails
//  3. 3 ACTIVE tokens that replace default: the plan fails, so default is not deleted
//  4. default plus 3 more tokens (4 tokens): the plan fails
//  5. 4 tokens that replace default: the plan fails, so default is not deleted
//  6. back to default only: nothing to change, and Britive still holds only default
func TestBritiveBridgeTokensOverLimit(t *testing.T) {
	client := testAccBritiveClient(t)
	name := "AT-Bridge-Tokens-Over-Limit"
	var bridgeID string
	def := `default = { status = "ACTIVE" }`
	tooManyActive := regexp.MustCompile(`at\s+most\s+2\s+ACTIVE\s+tokens\s+per\s+Bridge;\s+tokens\s+has\s+3`)
	tooMany := regexp.MustCompile(`at\s+most\s+3\s+tokens\s+per\s+Bridge;\s+tokens\s+has\s+4`)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckBridgeDestroy(client),
		Steps: []resource.TestStep{
			{
				Config: testAccBridgeWithTokens(name, def),
				Check:  testAccCaptureAttr(brBridge, "bridge_id", &bridgeID),
			},
			{
				Config: testAccBridgeWithTokens(name, def,
					`"AT-a" = { status = "ACTIVE" }`, `"AT-b" = { status = "ACTIVE" }`),
				PlanOnly:    true,
				ExpectError: tooManyActive,
			},
			{
				Config: testAccBridgeWithTokens(name,
					`"AT-a" = { status = "ACTIVE" }`, `"AT-b" = { status = "ACTIVE" }`, `"AT-c" = { status = "ACTIVE" }`),
				PlanOnly:    true,
				ExpectError: tooManyActive,
			},
			{
				Config: testAccBridgeWithTokens(name, def,
					`"AT-a" = { status = "INACTIVE" }`, `"AT-b" = { status = "INACTIVE" }`, `"AT-c" = { status = "INACTIVE" }`),
				PlanOnly:    true,
				ExpectError: tooMany,
			},
			{
				Config: testAccBridgeWithTokens(name,
					`"AT-a" = { status = "ACTIVE" }`, `"AT-b" = { status = "INACTIVE" }`, `"AT-c" = { status = "INACTIVE" }`, `"AT-d" = { status = "INACTIVE" }`),
				PlanOnly:    true,
				ExpectError: tooMany,
			},
			{
				Config:           testAccBridgeWithTokens(name, def),
				ConfigPlanChecks: expectAction(brBridge, plancheck.ResourceActionNoop),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(brBridge, "tokens.%", "1"),
					testAccCheckBridgeTokenNamesAPI(client, &bridgeID, "default"),
					testAccCheckBridgeTokenAPI(client, &bridgeID, "default", "ACTIVE", ""),
				),
			},
		},
	})
}

// TestBritiveBridgeTokensFull covers the one case that needs an extra step: the Bridge has 3
// tokens, its only ACTIVE token must be deleted, and the other two stay INACTIVE. The provider
// activates one of the two for a short time, and the apply succeeds.
func TestBritiveBridgeTokensFull(t *testing.T) {
	client := testAccBritiveClient(t)
	name := "AT-Bridge-Tokens-Full"
	var bridgeID string

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckBridgeDestroy(client),
		Steps: []resource.TestStep{
			{
				Config: testAccBridgeWithTokens(name,
					`default = { status = "ACTIVE" }`,
					`"AT-b" = { status = "INACTIVE" }`,
					`"AT-c" = { status = "INACTIVE" }`),
				Check: resource.ComposeTestCheckFunc(
					testAccCaptureAttr(brBridge, "bridge_id", &bridgeID),
					testAccCheckBridgeTokenNamesAPI(client, &bridgeID, "default", "AT-b", "AT-c"),
				),
			},
			{
				Config: testAccBridgeWithTokens(name,
					`"AT-b" = { status = "INACTIVE" }`,
					`"AT-c" = { status = "INACTIVE" }`,
					`"AT-d" = { status = "ACTIVE" }`),
				ConfigPlanChecks: expectAction(brBridge, plancheck.ResourceActionUpdate),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckBridgeTokenNamesAPI(client, &bridgeID, "AT-b", "AT-c", "AT-d"),
					testAccCheckBridgeTokenAPI(client, &bridgeID, "AT-b", "INACTIVE", ""),
					testAccCheckBridgeTokenAPI(client, &bridgeID, "AT-c", "INACTIVE", ""),
					testAccCheckBridgeTokenAPI(client, &bridgeID, "AT-d", "ACTIVE", ""),
				),
			},
		},
	})
}

// TestBritiveBridgeTokensDrift: tokens changed outside Terraform are changed back:
//  1. create default + AT-ci
//  2. add a token through the API: the plan deletes it
//  3. change AT-ci's status and description through the API: the plan changes them back
//  4. delete default through the API: the plan creates it again (with a new value)
//  5. delete the Bridge through the API: the plan creates the Bridge and its tokens again
func TestBritiveBridgeTokensDrift(t *testing.T) {
	client := testAccBritiveClient(t)
	name := "AT-Bridge-Tokens-Drift"
	var bridgeID string
	config := testAccBridgeWithTokens(name,
		`default = { status = "ACTIVE" }`,
		`"AT-ci" = { status = "INACTIVE", description = "AT CI token" }`)

	driftStep := func(what string, change func() error) resource.TestStep {
		return resource.TestStep{
			PreConfig: func() {
				if err := change(); err != nil {
					t.Fatalf("%s outside Terraform: %v", what, err)
				}
			},
			Config:           config,
			ConfigPlanChecks: expectAction(brBridge, plancheck.ResourceActionUpdate),
			Check: resource.ComposeTestCheckFunc(
				testAccCheckBridgeTokenNamesAPI(client, &bridgeID, "default", "AT-ci"),
				testAccCheckBridgeTokenAPI(client, &bridgeID, "default", "ACTIVE", ""),
				testAccCheckBridgeTokenAPI(client, &bridgeID, "AT-ci", "INACTIVE", "AT CI token"),
			),
		}
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckBridgeDestroy(client),
		Steps: []resource.TestStep{
			{
				Config: config,
				Check:  testAccCaptureAttr(brBridge, "bridge_id", &bridgeID),
			},
			driftStep("adding a token", func() error {
				_, err := client.CreateBridgeToken(bridgeID, britive.RemoteBrokerPoolTokenCreateRequest{TokenName: "AT-extra"})
				return err
			}),
			driftStep("changing a token", func() error {
				status, desc := "ACTIVE", "changed outside Terraform"
				_, err := client.UpdateBridgeToken(bridgeID, "AT-ci", britive.RemoteBrokerPoolTokenUpdateRequest{Status: &status, Description: &desc})
				return err
			}),
			driftStep("deleting the default token", func() error {
				status := "ACTIVE"
				if _, err := client.UpdateBridgeToken(bridgeID, "AT-ci", britive.RemoteBrokerPoolTokenUpdateRequest{Status: &status}); err != nil {
					return err
				}
				return client.DeleteBridgeToken(bridgeID, "default")
			}),
			{
				PreConfig: func() {
					if err := client.DeleteBridge(bridgeID); err != nil {
						t.Fatalf("deleting Bridge outside Terraform: %v", err)
					}
				},
				Config:           config,
				ConfigPlanChecks: expectAction(brBridge, plancheck.ResourceActionCreate),
				Check: resource.ComposeTestCheckFunc(
					testAccCaptureAttr(brBridge, "bridge_id", &bridgeID),
					testAccCheckBridgeTokenNamesAPI(client, &bridgeID, "default", "AT-ci"),
					testAccCheckBridgeTokenAPI(client, &bridgeID, "AT-ci", "INACTIVE", "AT CI token"),
				),
			},
		},
	})
}

// TestBritiveBridgeTokensImport: a Bridge with 2 tokens, created through the API, is imported.
// The state gets each token's name, status and description, and no token value. Britive gives
// the default token of a Bridge created through the API the description "default token for
// bridge", so the configuration sets it too.
func TestBritiveBridgeTokensImport(t *testing.T) {
	client := testAccBritiveClient(t)
	name := "AT-Bridge-Tokens-Import"
	var bridgeID string

	config := testAccBridgeWithTokens(name,
		`default = { status = "ACTIVE", description = "default token for bridge" }`,
		`"AT-ci" = { status = "INACTIVE", description = "AT CI token" }`)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckBridgeDestroy(client),
		Steps: []resource.TestStep{
			{
				PreConfig: func() {
					b, err := client.CreateBridge(britive.BridgeRequest{Name: name, KeepAliveSeconds: 60, DisconnectSeconds: 86400})
					if err != nil {
						t.Fatalf("creating Bridge outside Terraform: %v", err)
					}
					bridgeID = b.BridgeID
					if _, err := client.CreateBridgeToken(bridgeID, britive.RemoteBrokerPoolTokenCreateRequest{TokenName: "AT-ci", Description: "AT CI token"}); err != nil {
						t.Fatalf("creating token outside Terraform: %v", err)
					}
				},
				Config:             config,
				ResourceName:       brBridge,
				ImportState:        true,
				ImportStatePersist: true,
				ImportStateIdFunc:  func(*terraform.State) (string, error) { return bridgeID, nil },
				ImportStateCheck: func(states []*terraform.InstanceState) error {
					if len(states) != 1 {
						return fmt.Errorf("imported %d resources, want 1", len(states))
					}
					attrs := states[0].Attributes
					want := map[string]string{
						"tokens.%":                   "2",
						"tokens.default.status":      "ACTIVE",
						"tokens.default.description": "default token for bridge",
						"tokens.AT-ci.status":        "INACTIVE",
						"tokens.AT-ci.description":   "AT CI token",
						"tokens.AT-ci.id":            bridgeID + "/AT-ci",
					}
					for k, v := range want {
						if attrs[k] != v {
							return fmt.Errorf("%s = %q, want %q", k, attrs[k], v)
						}
					}
					for k := range attrs {
						if strings.Contains(strings.ToLower(k), "value") {
							return fmt.Errorf("imported state has %s", k)
						}
					}
					return nil
				},
			},
			{
				// The configuration matches what was imported, so there is nothing to change.
				Config:   config,
				PlanOnly: true,
			},
		},
	})
}

// TestBritiveBridgeTokensAddToExisting covers adding tokens to a Bridge that already exists.
// The plan must show id and created of a new token as unknown, and keep them for existing
// tokens:
//  1. create with default only
//  2. add ci-token and remove default in one apply
//  3. add ops: ops is new, ci-token keeps its id and created
//  4. change only ci-token's description: no token gets an unknown id
//  5. delete ops through the API: the plan creates it again with an unknown id
//  6. remove ops
//  7. add ops back: it is a new token with a new value
func TestBritiveBridgeTokensAddToExisting(t *testing.T) {
	client := testAccBritiveClient(t)
	name := "AT-Bridge-Tokens-Add"
	var bridgeID, opsValue string
	ci := `"ci-token" = { status = "ACTIVE" }`
	ciDesc := `"ci-token" = { status = "ACTIVE", description = "AT CI token" }`
	ops := `"ops_token-2" = { status = "INACTIVE" }`

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckBridgeDestroy(client),
		Steps: []resource.TestStep{
			{
				Config: testAccBridgeWithTokens(name, `default = { status = "ACTIVE", description = "AT default token" }`),
				Check:  testAccCaptureAttr(brBridge, "bridge_id", &bridgeID),
			},
			{
				Config:           testAccBridgeWithTokens(name, ci),
				ConfigPlanChecks: brPlanChecks(plancheck.ResourceActionUpdate, brExpectNewToken("ci-token")),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckAttrEquals(brBridge, "bridge_id", &bridgeID),
					testAccCheckBridgeTokenIDAttr(brBridge, "ci-token", &bridgeID),
					resource.TestCheckResourceAttrSet(brBridge, "tokens.ci-token.created"),
					testAccCheckBridgeTokenNamesAPI(client, &bridgeID, "ci-token"),
					testAccCheckBridgeTokenAPI(client, &bridgeID, "ci-token", "ACTIVE", ""),
				),
			},
			{
				Config:           testAccBridgeWithTokens(name, ci, ops),
				ConfigPlanChecks: brPlanChecks(plancheck.ResourceActionUpdate, brExpectNewToken("ops_token-2"), brExpectKeptToken("ci-token")),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckBridgeTokenIDAttr(brBridge, "ops_token-2", &bridgeID),
					testAccCheckBridgeTokenNamesAPI(client, &bridgeID, "ci-token", "ops_token-2"),
					testAccCheckBridgeTokenAPI(client, &bridgeID, "ops_token-2", "INACTIVE", ""),
					testAccCaptureBridgeTokenValueAPI(client, &bridgeID, "ops_token-2", &opsValue),
				),
			},
			{
				Config:           testAccBridgeWithTokens(name, ciDesc, ops),
				ConfigPlanChecks: brPlanChecks(plancheck.ResourceActionUpdate, brExpectKeptToken("ci-token"), brExpectKeptToken("ops_token-2")),
				Check:            testAccCheckBridgeTokenAPI(client, &bridgeID, "ci-token", "ACTIVE", "AT CI token"),
			},
			{
				PreConfig: func() {
					if err := client.DeleteBridgeToken(bridgeID, "ops_token-2"); err != nil {
						t.Fatalf("deleting token outside Terraform: %v", err)
					}
				},
				Config:           testAccBridgeWithTokens(name, ciDesc, ops),
				ConfigPlanChecks: brPlanChecks(plancheck.ResourceActionUpdate, brExpectNewToken("ops_token-2"), brExpectKeptToken("ci-token")),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckBridgeTokenNamesAPI(client, &bridgeID, "ci-token", "ops_token-2"),
					testAccCheckBridgeTokenValueChangedAPI(client, &bridgeID, "ops_token-2", &opsValue),
					testAccCaptureBridgeTokenValueAPI(client, &bridgeID, "ops_token-2", &opsValue),
				),
			},
			{
				Config:           testAccBridgeWithTokens(name, ciDesc),
				ConfigPlanChecks: brPlanChecks(plancheck.ResourceActionUpdate, brExpectKeptToken("ci-token")),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(brBridge, "tokens.%", "1"),
					testAccCheckBridgeTokenNamesAPI(client, &bridgeID, "ci-token"),
				),
			},
			{
				Config:           testAccBridgeWithTokens(name, ciDesc, ops),
				ConfigPlanChecks: brPlanChecks(plancheck.ResourceActionUpdate, brExpectNewToken("ops_token-2"), brExpectKeptToken("ci-token")),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckBridgeTokenNamesAPI(client, &bridgeID, "ci-token", "ops_token-2"),
					testAccCheckBridgeTokenValueChangedAPI(client, &bridgeID, "ops_token-2", &opsValue),
				),
			},
		},
	})
}

// TestBritiveBridgeTokensStatusSwap: the ACTIVE and INACTIVE tokens swap in one apply. The
// INACTIVE token must be activated before the ACTIVE one is set INACTIVE; the token values do
// not change.
func TestBritiveBridgeTokensStatusSwap(t *testing.T) {
	client := testAccBritiveClient(t)
	name := "AT-Bridge-Tokens-Swap"
	var bridgeID, defaultValue, ciValue string

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckBridgeDestroy(client),
		Steps: []resource.TestStep{
			{
				Config: testAccBridgeWithTokens(name, `default = { status = "ACTIVE" }`, `"AT-ci" = { status = "INACTIVE" }`),
				Check: resource.ComposeTestCheckFunc(
					testAccCaptureAttr(brBridge, "bridge_id", &bridgeID),
					testAccCaptureBridgeTokenValueAPI(client, &bridgeID, "default", &defaultValue),
					testAccCaptureBridgeTokenValueAPI(client, &bridgeID, "AT-ci", &ciValue),
				),
			},
			{
				Config:           testAccBridgeWithTokens(name, `default = { status = "INACTIVE" }`, `"AT-ci" = { status = "ACTIVE" }`),
				ConfigPlanChecks: brPlanChecks(plancheck.ResourceActionUpdate, brExpectKeptToken("default"), brExpectKeptToken("AT-ci")),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckBridgeTokenAPI(client, &bridgeID, "default", "INACTIVE", ""),
					testAccCheckBridgeTokenAPI(client, &bridgeID, "AT-ci", "ACTIVE", ""),
					testAccCheckBridgeTokenValueAPI(client, &bridgeID, "default", &defaultValue),
					testAccCheckBridgeTokenValueAPI(client, &bridgeID, "AT-ci", &ciValue),
				),
			},
			{
				Config: testAccBridgeWithTokens(name, `default = { status = "ACTIVE" }`, `"AT-ci" = { status = "INACTIVE" }`),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckBridgeTokenAPI(client, &bridgeID, "default", "ACTIVE", ""),
					testAccCheckBridgeTokenAPI(client, &bridgeID, "AT-ci", "INACTIVE", ""),
				),
			},
		},
	})
}

// TestBritiveBridgeTokensReplaceAll: a full Bridge (3 tokens) gets 3 tokens with other names in
// one apply. Every new token is unknown in the plan, and the Bridge never drops below one
// ACTIVE token, so Britive accepts every call.
func TestBritiveBridgeTokensReplaceAll(t *testing.T) {
	client := testAccBritiveClient(t)
	name := "AT-Bridge-Tokens-Replace-All"
	var bridgeID string

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckBridgeDestroy(client),
		Steps: []resource.TestStep{
			{
				Config: testAccBridgeWithTokens(name,
					`default = { status = "ACTIVE" }`,
					`"AT-b" = { status = "ACTIVE" }`,
					`"AT-c" = { status = "INACTIVE" }`),
				Check: testAccCaptureAttr(brBridge, "bridge_id", &bridgeID),
			},
			{
				Config: testAccBridgeWithTokens(name,
					`"AT-x" = { status = "ACTIVE" }`,
					`"AT-y" = { status = "INACTIVE" }`,
					`"AT-z" = { status = "INACTIVE" }`),
				ConfigPlanChecks: brPlanChecks(plancheck.ResourceActionUpdate,
					brExpectNewToken("AT-x"), brExpectNewToken("AT-y"), brExpectNewToken("AT-z")),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckAttrEquals(brBridge, "bridge_id", &bridgeID),
					testAccCheckBridgeTokenNamesAPI(client, &bridgeID, "AT-x", "AT-y", "AT-z"),
					testAccCheckBridgeTokenAPI(client, &bridgeID, "AT-x", "ACTIVE", ""),
					testAccCheckBridgeTokenAPI(client, &bridgeID, "AT-y", "INACTIVE", ""),
					testAccCheckBridgeTokenAPI(client, &bridgeID, "AT-z", "INACTIVE", ""),
				),
			},
		},
	})
}

// brTokenPath is the plan/state path of a field of one token in the Bridge's tokens map.
func brTokenPath(name, field string) tfjsonpath.Path {
	return tfjsonpath.New("tokens").AtMapKey(name).AtMapKey(field)
}

// brExpectNewToken checks the plan adds the token with id and created unknown ("known after
// apply"), not null. A null there makes Terraform fail the apply with "Provider produced
// inconsistent result".
func brExpectNewToken(name string) []plancheck.PlanCheck {
	return []plancheck.PlanCheck{
		plancheck.ExpectUnknownValue(brBridge, brTokenPath(name, "id")),
		plancheck.ExpectUnknownValue(brBridge, brTokenPath(name, "created")),
	}
}

// brExpectKeptToken checks the plan keeps the token's id and created from the state.
func brExpectKeptToken(name string) []plancheck.PlanCheck {
	return []plancheck.PlanCheck{
		plancheck.ExpectKnownValue(brBridge, brTokenPath(name, "id"), knownvalue.NotNull()),
		plancheck.ExpectKnownValue(brBridge, brTokenPath(name, "created"), knownvalue.NotNull()),
	}
}

func brPlanChecks(action plancheck.ResourceActionType, groups ...[]plancheck.PlanCheck) resource.ConfigPlanChecks {
	checks := []plancheck.PlanCheck{plancheck.ExpectResourceAction(brBridge, action)}
	for _, g := range groups {
		checks = append(checks, g...)
	}
	return resource.ConfigPlanChecks{PreApply: checks}
}

// ---------------------------------------------------------------------------
// C. Bridge labels resource
// ---------------------------------------------------------------------------

// TestBritiveBridgeLabels covers the labels resource:
//  1. create two keys, one with no values
//  2. reorder the blocks: no changes
//  3. add a value
//  4. reorder the values: no changes
//  5. remove a value
//  6. add a key
//  7. remove a key
//  8. import by Bridge ID, 9. import by full ID
//  10. remove the labels resource: every label is removed, the Bridge stays
func TestBritiveBridgeLabels(t *testing.T) {
	client := testAccBritiveClient(t)
	name := "AT-Bridge-Labels"
	var bridgeID string

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckBridgeDestroy(client),
		Steps: []resource.TestStep{
			{
				Config: testAccBridgeLabelsConfig(name, `AT-Bridge-Region = ["East"]`, `AT-Bridge-Team = []`),
				Check: resource.ComposeTestCheckFunc(
					testAccCaptureAttr(brBridge, "bridge_id", &bridgeID),
					resource.TestCheckResourceAttrPair(brLabels, "bridge_id", brBridge, "bridge_id"),
					resource.TestCheckResourceAttrWith(brLabels, "id", func(v string) error {
						if want := "resource-manager/bridges/" + bridgeID + "/labels"; v != want {
							return fmt.Errorf("id = %q, want %q", v, want)
						}
						return nil
					}),
					resource.TestCheckResourceAttr(brLabels, "resource_labels.#", "2"),
					resource.TestCheckTypeSetElemNestedAttrs(brLabels, "resource_labels.*", map[string]string{"label_key": "AT-Bridge-Team", "values.#": "0"}),
					testAccCheckBridgeLabelsAPI(client, &bridgeID, map[string][]string{"AT-Bridge-Region": {"East"}, "AT-Bridge-Team": {}}),
				),
			},
			{
				Config:   testAccBridgeLabelsConfig(name, `AT-Bridge-Team = []`, `AT-Bridge-Region = ["East"]`),
				PlanOnly: true,
			},
			{
				Config:           testAccBridgeLabelsConfig(name, `AT-Bridge-Region = ["East", "West"]`, `AT-Bridge-Team = []`),
				ConfigPlanChecks: expectAction(brLabels, plancheck.ResourceActionUpdate),
				Check:            testAccCheckBridgeLabelsAPI(client, &bridgeID, map[string][]string{"AT-Bridge-Region": {"East", "West"}, "AT-Bridge-Team": {}}),
			},
			{
				Config:   testAccBridgeLabelsConfig(name, `AT-Bridge-Region = ["West", "East"]`, `AT-Bridge-Team = []`),
				PlanOnly: true,
			},
			{
				Config:           testAccBridgeLabelsConfig(name, `AT-Bridge-Region = ["West"]`, `AT-Bridge-Team = []`),
				ConfigPlanChecks: expectAction(brLabels, plancheck.ResourceActionUpdate),
				Check:            testAccCheckBridgeLabelsAPI(client, &bridgeID, map[string][]string{"AT-Bridge-Region": {"West"}, "AT-Bridge-Team": {}}),
			},
			{
				Config:           testAccBridgeLabelsConfig(name, `AT-Bridge-Region = ["West"]`, `AT-Bridge-Team = []`, `AT-Bridge-Owner = []`),
				ConfigPlanChecks: expectAction(brLabels, plancheck.ResourceActionUpdate),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(brLabels, "resource_labels.#", "3"),
					testAccCheckBridgeLabelsAPI(client, &bridgeID, map[string][]string{"AT-Bridge-Region": {"West"}, "AT-Bridge-Team": {}, "AT-Bridge-Owner": {}}),
				),
			},
			{
				Config:           testAccBridgeLabelsConfig(name, `AT-Bridge-Region = ["West"]`, `AT-Bridge-Owner = []`),
				ConfigPlanChecks: expectAction(brLabels, plancheck.ResourceActionUpdate),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(brLabels, "resource_labels.#", "2"),
					testAccCheckBridgeLabelsAPI(client, &bridgeID, map[string][]string{"AT-Bridge-Region": {"West"}, "AT-Bridge-Owner": {}}),
				),
			},
			{
				ResourceName:      brLabels,
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					rs, ok := s.RootModule().Resources[brLabels]
					if !ok {
						return "", errs.NewNotFoundErrorf("%s in state", brLabels)
					}
					return rs.Primary.Attributes["bridge_id"], nil
				},
			},
			{
				ResourceName:      brLabels,
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					rs, ok := s.RootModule().Resources[brLabels]
					if !ok {
						return "", errs.NewNotFoundErrorf("%s in state", brLabels)
					}
					return fmt.Sprintf("resource-manager/bridges/%s/labels", rs.Primary.Attributes["bridge_id"]), nil
				},
			},
			{
				Config: testAccBridgeMinimal("bridge", name),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckAttrEquals(brBridge, "bridge_id", &bridgeID),
					testAccCheckBridgeLabelsAPI(client, &bridgeID, map[string][]string{}),
				),
			},
		},
	})
}

// TestBritiveBridgeLabelsBridgeIDForms: bridge_id accepts the Bridge's bare ID or its resource
// id (resource-manager/bridges/{bridge_id}); both name the same Bridge:
//  1. create with bridge_id = the Bridge's id: the plan after the apply is empty, so the
//     labels are not replaced on every apply
//  2. switch to bridge_id = the Bridge's bridge_id: updated in place, not replaced, and the
//     labels stay in Britive
//  3. switch back to the id: updated in place
//  4. refresh-only: no changes
func TestBritiveBridgeLabelsBridgeIDForms(t *testing.T) {
	client := testAccBritiveClient(t)
	name := "AT-Bridge-Labels-ID-Forms"
	var bridgeID string
	want := map[string][]string{"AT-Bridge-Region": {"East"}}

	config := func(attr string) string {
		return testAccBridgeLabelsConfigAttr("bridge", name, "bridge", attr, `AT-Bridge-Region = ["East"]`)
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckBridgeDestroy(client),
		Steps: []resource.TestStep{
			{
				Config: config("id"),
				Check: resource.ComposeTestCheckFunc(
					testAccCaptureAttr(brBridge, "bridge_id", &bridgeID),
					resource.TestCheckResourceAttrPair(brLabels, "bridge_id", brBridge, "id"),
					testAccCheckBridgeLabelsAPI(client, &bridgeID, want),
				),
			},
			{
				Config:           config("bridge_id"),
				ConfigPlanChecks: expectAction(brLabels, plancheck.ResourceActionUpdate),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrPair(brLabels, "bridge_id", brBridge, "bridge_id"),
					testAccCheckBridgeLabelsAPI(client, &bridgeID, want),
				),
			},
			{
				Config:           config("id"),
				ConfigPlanChecks: expectAction(brLabels, plancheck.ResourceActionUpdate),
				Check:            testAccCheckBridgeLabelsAPI(client, &bridgeID, want),
			},
			{
				RefreshState: true,
			},
		},
	})
}

// TestBritiveBridgeLabelsValidation: plan-time checks of the labels resource (no API call).
func TestBritiveBridgeLabelsValidation(t *testing.T) {
	labels := func(blocks string) string {
		return fmt.Sprintf(`
		resource "britive_resource_manager_bridge_labels" "labels" {
			bridge_id = "unused"
			%s
		}`, blocks)
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: labels(`
				resource_labels {
					label_key = "AT-Bridge-Region"
					values    = ["East"]
				}
				resource_labels {
					label_key = "AT-Bridge-Region"
					values    = ["West"]
				}`),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`Duplicate resource_labels Block`),
			},
			{
				Config:      labels(``),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`Missing resource_labels Block`),
			},
			{
				Config: labels(`
				resource_labels {
					label_key = "my key!"
					values    = []
				}`),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`must contain only letters, numbers, underscore\s+and\s+hyphen`),
			},
		},
	})
}

// TestBritiveBridgeLabelsDrift:
//  1. create the labels
//  2. add a label key through the API: the plan removes it
//  3. change a label's values through the API: the plan changes them back
//  4. delete a label through the API: the plan adds it again
func TestBritiveBridgeLabelsDrift(t *testing.T) {
	client := testAccBritiveClient(t)
	var bridgeID string
	config := testAccBridgeLabelsConfig("AT-Bridge-Labels-Drift", `AT-Bridge-Region = ["East"]`, `AT-Bridge-Team = []`)
	want := map[string][]string{"AT-Bridge-Region": {"East"}, "AT-Bridge-Team": {}}

	driftStep := func(change func() error) resource.TestStep {
		return resource.TestStep{
			PreConfig: func() {
				if err := change(); err != nil {
					t.Fatalf("changing labels outside Terraform: %v", err)
				}
			},
			Config:           config,
			ConfigPlanChecks: expectAction(brLabels, plancheck.ResourceActionUpdate),
			Check:            testAccCheckBridgeLabelsAPI(client, &bridgeID, want),
		}
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckBridgeDestroy(client),
		Steps: []resource.TestStep{
			{
				Config: config,
				Check:  testAccCaptureAttr(brBridge, "bridge_id", &bridgeID),
			},
			driftStep(func() error {
				return client.CreateBridgeLabel(bridgeID, britive.RemoteBrokerPoolLabel{Key: "AT-Bridge-Owner", LabelValues: []string{}})
			}),
			driftStep(func() error {
				return client.UpdateBridgeLabel(bridgeID, "AT-Bridge-Region", []string{"East", "West"})
			}),
			driftStep(func() error {
				return client.DeleteBridgeLabel(bridgeID, "AT-Bridge-Team")
			}),
		},
	})
}

// TestBritiveBridgeLabelsChangeBridge: moving the labels resource to another Bridge replaces
// it; the labels are removed from the old Bridge and added to the new one.
func TestBritiveBridgeLabelsChangeBridge(t *testing.T) {
	client := testAccBritiveClient(t)
	var bridgeA, bridgeB string

	config := func(target string) string {
		return testAccBridgeMinimal("bridge_b", "AT-Bridge-Labels-Move-B") +
			testAccBridgeLabelsConfigAttr("bridge", "AT-Bridge-Labels-Move-A", target, "bridge_id", `AT-Bridge-Region = ["East"]`)
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckBridgeDestroy(client),
		Steps: []resource.TestStep{
			{
				Config: config("bridge"),
				Check: resource.ComposeTestCheckFunc(
					testAccCaptureAttr(brBridge, "bridge_id", &bridgeA),
					testAccCaptureAttr(brBridgeB, "bridge_id", &bridgeB),
					testAccCheckBridgeLabelsAPI(client, &bridgeA, map[string][]string{"AT-Bridge-Region": {"East"}}),
				),
			},
			{
				Config:           config("bridge_b"),
				ConfigPlanChecks: expectAction(brLabels, plancheck.ResourceActionReplace),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrPair(brLabels, "bridge_id", brBridgeB, "bridge_id"),
					testAccCheckBridgeLabelsAPI(client, &bridgeA, map[string][]string{}),
					testAccCheckBridgeLabelsAPI(client, &bridgeB, map[string][]string{"AT-Bridge-Region": {"East"}}),
				),
			},
		},
	})
}

// TestBritiveBridgeLabelsBridgeDeletedOutside: the Bridge is deleted through the API; the plan
// creates the Bridge and its labels again without errors.
func TestBritiveBridgeLabelsBridgeDeletedOutside(t *testing.T) {
	client := testAccBritiveClient(t)
	var bridgeID string
	config := testAccBridgeLabelsConfig("AT-Bridge-Labels-Bridge-Deleted", `AT-Bridge-Region = ["East"]`)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckBridgeDestroy(client),
		Steps: []resource.TestStep{
			{
				Config: config,
				Check:  testAccCaptureAttr(brBridge, "bridge_id", &bridgeID),
			},
			{
				PreConfig: func() {
					if err := client.DeleteBridge(bridgeID); err != nil {
						t.Fatalf("deleting Bridge outside Terraform: %v", err)
					}
				},
				Config: config,
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(brBridge, plancheck.ResourceActionCreate),
					plancheck.ExpectResourceAction(brLabels, plancheck.ResourceActionCreate),
				}},
				Check: resource.ComposeTestCheckFunc(
					testAccCaptureAttr(brBridge, "bridge_id", &bridgeID),
					testAccCheckBridgeLabelsAPI(client, &bridgeID, map[string][]string{"AT-Bridge-Region": {"East"}}),
				),
			},
		},
	})
}

// TestBritiveBridgeLabelsExistingLabels: the labels resource is added to a Bridge that already
// has labels (for example added in the UI):
//  1. create the Bridge and the resource labels only
//  2. add AT-Bridge-Region = ["Old"] and AT-Bridge-Owner = [] through the API, then create the
//     labels resource with AT-Bridge-Region = ["East"]. Create must not fail on the existing
//     key, and Britive must end up with the configured values. The labels resource manages
//     every label on the Bridge, so the plan after the apply shows AT-Bridge-Owner to be
//     removed (not empty)
//  3. apply again: AT-Bridge-Owner is removed, and the plan is empty
func TestBritiveBridgeLabelsExistingLabels(t *testing.T) {
	client := testAccBritiveClient(t)
	var bridgeID string
	name := "AT-Bridge-Labels-Existing"
	config := testAccBridgeLabelsConfig(name, `AT-Bridge-Region = ["East"]`)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckBridgeDestroy(client),
		Steps: []resource.TestStep{
			{
				Config: testAccBridgeMinimal("bridge", name) + testAccBridgeResourceLabels,
				Check:  testAccCaptureAttr(brBridge, "bridge_id", &bridgeID),
			},
			{
				PreConfig: func() {
					for _, l := range []britive.RemoteBrokerPoolLabel{
						{Key: "AT-Bridge-Region", LabelValues: []string{"Old"}},
						{Key: "AT-Bridge-Owner", LabelValues: []string{}},
					} {
						if err := client.CreateBridgeLabel(bridgeID, l); err != nil {
							t.Fatalf("adding label %q outside Terraform: %v", l.Key, err)
						}
					}
				},
				Config:             config,
				ConfigPlanChecks:   expectAction(brLabels, plancheck.ResourceActionCreate),
				ExpectNonEmptyPlan: true,
				Check: testAccCheckBridgeLabelsAPI(client, &bridgeID, map[string][]string{
					"AT-Bridge-Region": {"East"}, "AT-Bridge-Owner": {},
				}),
			},
			{
				Config:           config,
				ConfigPlanChecks: expectAction(brLabels, plancheck.ResourceActionUpdate),
				Check:            testAccCheckBridgeLabelsAPI(client, &bridgeID, map[string][]string{"AT-Bridge-Region": {"East"}}),
			},
		},
	})
}

// ---------------------------------------------------------------------------
// D. End to end
// ---------------------------------------------------------------------------

// TestBritiveBridgeEndToEnd:
//  1. a Bridge with two tokens and labels (bridge_id = the Bridge's id)
//  2. destroy everything: no Bridge with the name is left
//  3. apply the same configuration again
//  4. refresh-only: no changes
func TestBritiveBridgeEndToEnd(t *testing.T) {
	client := testAccBritiveClient(t)
	name := "AT-Bridge-End-To-End"
	var bridgeID string

	config := fmt.Sprintf(`
	resource "britive_resource_manager_bridge" "bridge" {
		name        = %q
		description = "AT end to end"
		tokens = {
			default = { status = "ACTIVE" }
			"AT-ci" = { status = "INACTIVE", description = "AT CI token" }
		}
	}
	%s
	resource "britive_resource_manager_bridge_labels" "labels" {
		bridge_id = britive_resource_manager_bridge.bridge.id
		resource_labels {
			label_key = britive_resource_manager_resource_label.region.name
			values    = ["East", "West"]
		}
		resource_labels {
			label_key = britive_resource_manager_resource_label.team.name
			values    = []
		}
		%s
	}`, name, testAccBridgeResourceLabels, brResourceLabelsDependsOn)

	check := resource.ComposeTestCheckFunc(
		testAccCaptureAttr(brBridge, "bridge_id", &bridgeID),
		resource.TestCheckResourceAttr(brBridge, "description", "AT end to end"),
		resource.TestCheckResourceAttr(brBridge, "tokens.%", "2"),
		testAccCheckBridgeTokenNamesAPI(client, &bridgeID, "AT-ci", "default"),
		testAccCheckBridgeLabelsAPI(client, &bridgeID, map[string][]string{"AT-Bridge-Region": {"East", "West"}, "AT-Bridge-Team": {}}),
	)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckBridgeDestroy(client),
		Steps: []resource.TestStep{
			{
				Config: config,
				Check:  check,
			},
			{
				Config:  config,
				Destroy: true,
				Check:   testAccCheckBridgeNameCountAPI(client, name, 0),
			},
			{
				Config: config,
				Check:  check,
			},
			{
				RefreshState: true,
			},
		},
	})
}

// ---------------------------------------------------------------------------
// Config helpers
// ---------------------------------------------------------------------------

// testAccBridgeMinimal builds a Bridge with only a name and its default token, ACTIVE.
func testAccBridgeMinimal(resName, name string) string {
	return fmt.Sprintf(`
	resource "britive_resource_manager_bridge" %q {
		name   = %q
		tokens = { default = { status = "ACTIVE" } }
	}
	`, resName, name)
}

// testAccBridgeResourceLabels creates the resource labels the Bridge label tests use. Britive
// accepts a Bridge label only when its key is an existing resource label and each value is one
// of that label's values. The names start with AT-Bridge- so they do not clash with labels
// that already exist in the tenant.
const testAccBridgeResourceLabels = `
	resource "britive_resource_manager_resource_label" "region" {
		name        = "AT-Bridge-Region"
		description = "AT Bridge labels"
		label_color = "#abc123"
		values {
			name        = "East"
			description = "AT east"
		}
		values {
			name        = "West"
			description = "AT west"
		}
		values {
			name        = "Old"
			description = "AT old"
		}
	}

	resource "britive_resource_manager_resource_label" "team" {
		name        = "AT-Bridge-Team"
		description = "AT Bridge labels"
		label_color = "#abc123"
	}

	resource "britive_resource_manager_resource_label" "owner" {
		name        = "AT-Bridge-Owner"
		description = "AT Bridge labels"
		label_color = "#abc123"
	}
`

// brResourceLabelsDependsOn makes a Bridge labels resource wait for the resource labels above
// on create, and be removed before them on destroy.
const brResourceLabelsDependsOn = `depends_on = [
			britive_resource_manager_resource_label.region,
			britive_resource_manager_resource_label.team,
			britive_resource_manager_resource_label.owner,
		]`

// testAccBridgeLabelsConfig builds a Bridge named name, the resource labels the tests use, and
// a labels resource on the Bridge. Each label is written as `Key = [values]`.
func testAccBridgeLabelsConfig(name string, labels ...string) string {
	return testAccBridgeLabelsConfigAttr("bridge", name, "bridge", "bridge_id", labels...)
}

// testAccBridgeLabelsConfigAttr is testAccBridgeLabelsConfig with the Bridge resource name,
// the Bridge the labels point at, and the attribute of that Bridge used as bridge_id
// ("bridge_id" or "id").
func testAccBridgeLabelsConfigAttr(bridgeRes, name, target, attr string, labels ...string) string {
	var blocks strings.Builder
	for _, l := range labels {
		key, values, _ := strings.Cut(l, "=")
		fmt.Fprintf(&blocks, `
		resource_labels {
			label_key = %q
			values    = %s
		}`, strings.TrimSpace(key), strings.TrimSpace(values))
	}
	return testAccBridgeMinimal(bridgeRes, name) + testAccBridgeResourceLabels + fmt.Sprintf(`
	resource "britive_resource_manager_bridge_labels" "labels" {
		bridge_id = britive_resource_manager_bridge.%s.%s
		%s
		%s
	}
	`, target, attr, blocks.String(), brResourceLabelsDependsOn)
}

// ---------------------------------------------------------------------------
// Check helpers
// ---------------------------------------------------------------------------

// testAccCheckBridgeDestroy checks every Bridge in the state was deleted.
func testAccCheckBridgeDestroy(client *britive.Client) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		for _, rs := range s.RootModule().Resources {
			if rs.Type != brBridgeType {
				continue
			}
			bridgeID := rs.Primary.Attributes["bridge_id"]
			_, err := client.GetBridge(bridgeID)
			if errors.Is(err, britive.ErrNotFound) {
				continue
			}
			if err != nil {
				return fmt.Errorf("checking Bridge %s was deleted: %w", bridgeID, err)
			}
			return fmt.Errorf("Bridge %s still exists", bridgeID)
		}
		return nil
	}
}

// testAccCheckBridgeNameCountAPI checks how many Bridges in Britive have exactly this name.
func testAccCheckBridgeNameCountAPI(client *britive.Client, name string, want int) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		bridges, err := client.ListBridges(name)
		if err != nil {
			return fmt.Errorf("listing Bridges: %w", err)
		}
		got := 0
		for _, b := range bridges {
			if b.Name == name {
				got++
			}
		}
		if got != want {
			return fmt.Errorf("%d Bridges named %q in Britive, want %d", got, name, want)
		}
		return nil
	}
}

// testAccCheckBridgeAPI checks the Bridge's fields in Britive.
func testAccCheckBridgeAPI(client *britive.Client, bridgeID *string, name, description string, keepAlive, disconnect int) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		b, err := client.GetBridge(*bridgeID)
		if err != nil {
			return fmt.Errorf("reading Bridge %s: %w", *bridgeID, err)
		}
		if b.Name != name || b.Description != description || b.KeepAliveSeconds != keepAlive || b.DisconnectSeconds != disconnect {
			return fmt.Errorf("Bridge %s in Britive = %q/%q/%d/%d, want %q/%q/%d/%d", *bridgeID,
				b.Name, b.Description, b.KeepAliveSeconds, b.DisconnectSeconds, name, description, keepAlive, disconnect)
		}
		return nil
	}
}

// testAccCheckBridgeTokenNamesAPI checks the Bridge has exactly these tokens in Britive.
func testAccCheckBridgeTokenNamesAPI(client *britive.Client, bridgeID *string, want ...string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		tokens, err := client.GetBridgeTokens(*bridgeID)
		if err != nil {
			return fmt.Errorf("reading tokens of Bridge %s: %w", *bridgeID, err)
		}
		got := make([]string, 0, len(tokens))
		for _, tk := range tokens {
			got = append(got, tk.TokenName)
		}
		sort.Strings(got)
		sorted := append([]string(nil), want...)
		sort.Strings(sorted)
		if strings.Join(got, ",") != strings.Join(sorted, ",") {
			return fmt.Errorf("tokens of Bridge %s in Britive = %v, want %v", *bridgeID, got, sorted)
		}
		return nil
	}
}

// testAccCheckBridgeTokenAPI checks a token's status and description in Britive.
func testAccCheckBridgeTokenAPI(client *britive.Client, bridgeID *string, tokenName, status, description string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		tokens, err := client.GetBridgeTokens(*bridgeID)
		if err != nil {
			return fmt.Errorf("reading tokens of Bridge %s: %w", *bridgeID, err)
		}
		for _, tk := range tokens {
			if tk.TokenName != tokenName {
				continue
			}
			if tk.Status != status || tk.Description != description {
				return fmt.Errorf("token %s of Bridge %s in Britive = %s/%q, want %s/%q",
					tokenName, *bridgeID, tk.Status, tk.Description, status, description)
			}
			return nil
		}
		return fmt.Errorf("token %s of Bridge %s not found in Britive", tokenName, *bridgeID)
	}
}

// testAccCaptureBridgeTokenValueAPI stores a token's value from Britive, so later steps can
// check whether the token was created again.
func testAccCaptureBridgeTokenValueAPI(client *britive.Client, bridgeID *string, tokenName string, dst *string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		token, err := client.GetBridgeToken(*bridgeID, tokenName)
		if err != nil {
			return fmt.Errorf("reading token %s of Bridge %s: %w", tokenName, *bridgeID, err)
		}
		if token.TokenValue == "" {
			return fmt.Errorf("token %s of Bridge %s has no value in Britive", tokenName, *bridgeID)
		}
		*dst = token.TokenValue
		return nil
	}
}

// testAccCheckBridgeTokenValueAPI checks a token still has the value captured earlier, which
// shows it was not deleted and created again.
func testAccCheckBridgeTokenValueAPI(client *britive.Client, bridgeID *string, tokenName string, want *string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		token, err := client.GetBridgeToken(*bridgeID, tokenName)
		if err != nil {
			return fmt.Errorf("reading token %s of Bridge %s: %w", tokenName, *bridgeID, err)
		}
		if token.TokenValue != *want {
			return fmt.Errorf("token %s of Bridge %s has a new value: it was created again", tokenName, *bridgeID)
		}
		return nil
	}
}

// testAccCheckBridgeTokenValueChangedAPI checks a token's value is no longer old, which shows
// the token was created again.
func testAccCheckBridgeTokenValueChangedAPI(client *britive.Client, bridgeID *string, tokenName string, old *string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		token, err := client.GetBridgeToken(*bridgeID, tokenName)
		if err != nil {
			return fmt.Errorf("reading token %s of Bridge %s: %w", tokenName, *bridgeID, err)
		}
		if token.TokenValue == *old {
			return fmt.Errorf("token %s of Bridge %s still has its old value: it was not created again", tokenName, *bridgeID)
		}
		return nil
	}
}

// testAccCheckBridgeTokenIDAttr checks tokens.<name>.id is {bridge_id}/{name}.
func testAccCheckBridgeTokenIDAttr(res, name string, bridgeID *string) resource.TestCheckFunc {
	return resource.TestCheckResourceAttrWith(res, "tokens."+name+".id", func(v string) error {
		if want := *bridgeID + "/" + name; v != want {
			return fmt.Errorf("tokens.%s.id = %q, want %q", name, v, want)
		}
		return nil
	})
}

// testAccCheckBridgeLabelsAPI checks the Bridge has exactly these labels in Britive.
func testAccCheckBridgeLabelsAPI(client *britive.Client, bridgeID *string, want map[string][]string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		labels, err := client.GetBridgeLabels(*bridgeID)
		if err != nil {
			return fmt.Errorf("reading labels of Bridge %s: %w", *bridgeID, err)
		}
		got := make(map[string]string, len(labels))
		for _, l := range labels {
			values := append([]string(nil), l.LabelValues...)
			sort.Strings(values)
			got[l.Key] = strings.Join(values, ",")
		}
		if len(got) != len(want) {
			return fmt.Errorf("labels of Bridge %s in Britive = %v, want %v", *bridgeID, got, want)
		}
		for key, values := range want {
			sorted := append([]string(nil), values...)
			sort.Strings(sorted)
			if v, ok := got[key]; !ok || v != strings.Join(sorted, ",") {
				return fmt.Errorf("labels of Bridge %s in Britive = %v, want %v", *bridgeID, got, want)
			}
		}
		return nil
	}
}
