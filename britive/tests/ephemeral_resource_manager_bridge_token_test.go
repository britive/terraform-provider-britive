package tests

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"testing"

	britive "github.com/britive/terraform-provider-britive/britive-client-go"
	tfjson "github.com/hashicorp/terraform-json"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfversion"
)

// Acceptance tests for the britive_resource_manager_bridge_token ephemeral resource. They need
// Terraform 1.10 or later and are skipped on older versions.
//
// An ephemeral value can't be put in a normal resource argument, so the tests pass it to the
// "echo" test provider (see ephemeral_resource_manager_broker_pool_token_test.go), whose echo
// resource copies its provider configuration into the state. Only that test resource holds the
// value; the checks then make sure no other resource in the state does.

// brEphemeralTokenByID is the token_id of the test token taken from the Bridge resource's
// tokens map. It is unknown until the token exists, so the ephemeral read waits for it.
const brEphemeralTokenByID = `britive_resource_manager_bridge.bridge.tokens["AT-token-ephemeral"].id`

// testAccBridgeEphemeralTokenConfig builds a Bridge with its default token and a second token
// with the given status, and two ephemeral reads: the second token (token_id = tokenID) and
// the Bridge's default token ({bridge_id}/default). Both results are passed to the echo
// provider.
func testAccBridgeEphemeralTokenConfig(name, status, tokenID string) string {
	return fmt.Sprintf(`
	resource "britive_resource_manager_bridge" "bridge" {
		name = %q
		tokens = {
			default              = { status = "ACTIVE" }
			"AT-token-ephemeral" = { status = %q }
		}
	}

	ephemeral "britive_resource_manager_bridge_token" "token" {
		token_id = %s
	}

	ephemeral "britive_resource_manager_bridge_token" "default" {
		token_id = "${britive_resource_manager_bridge.bridge.bridge_id}/default"
	}

	provider "echo" {
		data = {
			token   = ephemeral.britive_resource_manager_bridge_token.token
			default = ephemeral.britive_resource_manager_bridge_token.default
		}
	}

	# The echo resource keeps its first state and ignores later provider data, so it must be
	# replaced when the token is created again with a new value. replace_triggered_by does not
	# fire when the referenced resource is created (only updated or replaced), so the token id
	# goes through terraform_data: its input is unknown while the token is being created, which
	# plans an update of terraform_data, and that triggers the replace.
	resource "terraform_data" "token_trigger" {
		input = britive_resource_manager_bridge.bridge.tokens["AT-token-ephemeral"].id
	}

	resource "echo" "test" {
		lifecycle {
			replace_triggered_by = [terraform_data.token_trigger]
		}
	}
	`, name, status, tokenID)
}

// TestBritiveBridgeTokenEphemeral covers the ephemeral resource:
//  1. read a token created in the same apply, by its id in the Bridge's tokens map, and the
//     Bridge's default token by {bridge_id}/default: the values match Britive, and no resource
//     other than the echo test resource has them in the state
//  2. read the same token by {bridge_id}/{name}
//  3. read it by resource-manager/bridges/{bridge_id}/tokens/{name}
//  4. a token that does not exist: error
//  5. a Bridge that does not exist: error
//  6. an invalid token_id: error
//  7. the value in a normal resource argument: Terraform rejects it
//  8. back to a valid configuration (the Bridge only), so the post-test destroy can run
func TestBritiveBridgeTokenEphemeral(t *testing.T) {
	client := testAccBritiveClient(t)
	name := "AT-Bridge-Token-Ephemeral"
	bridge := testAccBridgeMinimal("bridge", name)

	ephemeralOnly := func(tokenID string) string {
		return bridge + fmt.Sprintf(`
		ephemeral "britive_resource_manager_bridge_token" "token" {
			token_id = %s
		}`, tokenID)
	}

	resource.Test(t, resource.TestCase{
		TerraformVersionChecks: []tfversion.TerraformVersionCheck{
			tfversion.SkipBelow(tfversion.Version1_10_0),
		},
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccEphemeralProviderFactories,
		CheckDestroy:             testAccCheckBridgeDestroy(client),
		Steps: []resource.TestStep{
			{
				Config: testAccBridgeEphemeralTokenConfig(name, "ACTIVE", brEphemeralTokenByID),
				ConfigStateChecks: []statecheck.StateCheck{
					testAccCheckBridgeEphemeralTokens(client, "AT-token-ephemeral"),
					testAccCheckEphemeralStatus("token", "ACTIVE"),
				},
			},
			{
				Config: testAccBridgeEphemeralTokenConfig(name, "ACTIVE",
					`"${britive_resource_manager_bridge.bridge.bridge_id}/AT-token-ephemeral"`),
				ConfigStateChecks: []statecheck.StateCheck{
					testAccCheckBridgeEphemeralTokens(client, "AT-token-ephemeral"),
				},
			},
			{
				Config: testAccBridgeEphemeralTokenConfig(name, "ACTIVE",
					`"resource-manager/bridges/${britive_resource_manager_bridge.bridge.bridge_id}/tokens/AT-token-ephemeral"`),
				ConfigStateChecks: []statecheck.StateCheck{
					testAccCheckBridgeEphemeralTokens(client, "AT-token-ephemeral"),
				},
			},
			{
				Config:      ephemeralOnly(`"${britive_resource_manager_bridge.bridge.bridge_id}/AT-no-such-token"`),
				ExpectError: regexp.MustCompile(`Bridge Token Not Found`),
			},
			{
				Config:      ephemeralOnly(`"AT-no-such-bridge/default"`),
				ExpectError: regexp.MustCompile(`(?i)(Bridge Token Not Found|Error Reading Bridge Token)`),
			},
			{
				Config:      ephemeralOnly(`"a/b/c"`),
				ExpectError: regexp.MustCompile(`Invalid Token ID`),
			},
			{
				// Terraform rejects an ephemeral value in an argument that would be stored.
				Config: bridge + `
				ephemeral "britive_resource_manager_bridge_token" "default" {
					token_id = "${britive_resource_manager_bridge.bridge.bridge_id}/default"
				}

				resource "terraform_data" "leak" {
					input = ephemeral.britive_resource_manager_bridge_token.default.token_value
				}`,
				ExpectError: regexp.MustCompile(`(?i)ephemeral`),
			},
			{
				// The post-test destroy uses the last step's configuration, and Terraform rejects
				// the configuration above even when destroying, so end with a valid one.
				Config: bridge,
			},
		},
	})
}

// TestBritiveBridgeTokenEphemeralInactiveAndDeleted covers an INACTIVE token and a token
// deleted outside Terraform:
//  1. read an INACTIVE token by its id in the tokens map: the value is returned and status is
//     INACTIVE
//  2. delete the token through the API, with token_id written as "{bridge_id}/{name}": the
//     token_id is known at plan time, so Terraform reads the token during the plan, before the
//     Bridge resource can create it again, and the plan fails with "not found"
//  3. same situation, with token_id = the id in the tokens map: the id is unknown until the
//     token is created again, so the read waits for it and the apply succeeds with the new
//     value
func TestBritiveBridgeTokenEphemeralInactiveAndDeleted(t *testing.T) {
	client := testAccBritiveClient(t)
	name := "AT-Bridge-Token-Ephemeral-Inactive"
	tokenName := "AT-token-ephemeral"
	byName := `"${britive_resource_manager_bridge.bridge.bridge_id}/AT-token-ephemeral"`
	var bridgeID string

	resource.Test(t, resource.TestCase{
		TerraformVersionChecks: []tfversion.TerraformVersionCheck{
			tfversion.SkipBelow(tfversion.Version1_10_0),
		},
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccEphemeralProviderFactories,
		CheckDestroy:             testAccCheckBridgeDestroy(client),
		Steps: []resource.TestStep{
			{
				Config: testAccBridgeEphemeralTokenConfig(name, "INACTIVE", brEphemeralTokenByID),
				Check:  testAccCaptureAttr(brBridge, "bridge_id", &bridgeID),
				ConfigStateChecks: []statecheck.StateCheck{
					testAccCheckBridgeEphemeralTokens(client, tokenName),
					testAccCheckEphemeralStatus("token", "INACTIVE"),
				},
			},
			{
				PreConfig: func() {
					if err := client.DeleteBridgeToken(bridgeID, tokenName); err != nil {
						t.Fatalf("deleting token outside Terraform: %v", err)
					}
				},
				Config:      testAccBridgeEphemeralTokenConfig(name, "INACTIVE", byName),
				ExpectError: regexp.MustCompile(`Bridge Token Not Found`),
			},
			{
				Config: testAccBridgeEphemeralTokenConfig(name, "INACTIVE", brEphemeralTokenByID),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(brBridge, plancheck.ResourceActionUpdate),
				}},
				ConfigStateChecks: []statecheck.StateCheck{
					testAccCheckBridgeEphemeralTokens(client, tokenName),
					testAccCheckEphemeralStatus("token", "INACTIVE"),
				},
			},
		},
	})
}

// testAccCheckBridgeEphemeralTokens checks what the echo resource received from the two
// ephemeral reads in testAccBridgeEphemeralTokenConfig against Britive (read with the
// single-token call), and that no other resource in the state holds either token value.
func testAccCheckBridgeEphemeralTokens(client *britive.Client, tokenName string) statecheck.StateCheck {
	return testAccStateCheckFunc(func(state *tfjson.State) error {
		if state == nil || state.Values == nil || state.Values.RootModule == nil {
			return fmt.Errorf("state is empty")
		}
		resources := map[string]*tfjson.StateResource{}
		for _, r := range state.Values.RootModule.Resources {
			resources[r.Address] = r
		}

		bridgeRes, ok := resources[brBridge]
		if !ok {
			return fmt.Errorf("%s not in state", brBridge)
		}
		bridgeID, _ := bridgeRes.AttributeValues["bridge_id"].(string)

		echo, ok := resources[bpEcho]
		if !ok {
			return fmt.Errorf("%s not in state", bpEcho)
		}
		data, _ := echo.AttributeValues["data"].(map[string]interface{})

		var values []string
		for key, name := range map[string]string{"token": tokenName, "default": "default"} {
			got, _ := data[key].(map[string]interface{})
			if got == nil {
				return fmt.Errorf("echo data has no %q", key)
			}
			want, err := client.GetBridgeToken(bridgeID, name)
			if err != nil {
				return fmt.Errorf("reading token %s of Bridge %s: %w", name, bridgeID, err)
			}
			if want.TokenValue == "" || got["token_value"] != want.TokenValue {
				return fmt.Errorf("ephemeral token_value of %q does not match the value in Britive", name)
			}
			if got["bridge_id"] != bridgeID || got["name"] != name {
				return fmt.Errorf("ephemeral %q = bridge_id %v, name %v; want %s, %s",
					key, got["bridge_id"], got["name"], bridgeID, name)
			}
			values = append(values, want.TokenValue)
		}

		// Only the echo test resource may hold the values.
		for address, r := range resources {
			if address == bpEcho {
				continue
			}
			raw, err := json.Marshal(r.AttributeValues)
			if err != nil {
				return err
			}
			for _, v := range values {
				if strings.Contains(string(raw), v) {
					return fmt.Errorf("%s holds a token value in the state", address)
				}
			}
			if _, has := r.AttributeValues["token_value"]; has {
				return fmt.Errorf("%s has a token_value attribute in the state", address)
			}
		}
		return nil
	})
}
