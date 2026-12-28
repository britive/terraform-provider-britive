package tests

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"testing"

	britive "github.com/britive/terraform-provider-britive/britive-client-go"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// Acceptance tests for britive_resource_manager_resource_pools, which attaches broker pools or
// Bridges to a resource, and for the deprecated britive_resource_manager_resource_broker_pools
// (broker pools only) that runs on the same code. Britive saves a resource's broker pools and
// Bridges with one call that replaces everything attached, and rejects a resource with both,
// so exactly one of broker_pools and bridges is set and changes are made in place.
//
// Like the Bridge tests, these need BRITIVE_TENANT and BRITIVE_TOKEN: they call the API to
// check what is attached and to change it outside Terraform.

const (
	rbAttach = "britive_resource_manager_resource_pools.attach"
	rbLegacy = "britive_resource_manager_resource_broker_pools.legacy"
)

// testAccResourceBridgesBase creates a resource type, a resource, two Bridges and a broker pool.
// Names start with prefix so parallel test runs do not clash.
func testAccResourceBridgesBase(prefix string) string {
	return fmt.Sprintf(`
	resource "britive_resource_manager_resource_type" "type" {
		name        = "%[1]s-Type"
		description = "AT resource bridges"
		parameters {
			param_name   = "field1"
			param_type   = "string"
			is_mandatory = false
		}
	}

	resource "britive_resource_manager_resource" "res" {
		name          = "%[1]s-Resource"
		description   = "AT resource bridges"
		resource_type = britive_resource_manager_resource_type.type.name
	}

	resource "britive_resource_manager_bridge" "bridge" {
		name   = "%[1]s-Bridge-A"
		tokens = { default = { status = "ACTIVE" } }
	}

	resource "britive_resource_manager_bridge" "bridge_b" {
		name   = "%[1]s-Bridge-B"
		tokens = { default = { status = "ACTIVE" } }
	}

	resource "britive_resource_manager_broker_pool" "pool" {
		name   = "%[1]s-Pool-A"
		tokens = { default = { status = "ACTIVE" } }
	}

	resource "britive_resource_manager_broker_pool" "pool_b" {
		name   = "%[1]s-Pool-B"
		tokens = { default = { status = "ACTIVE" } }
	}
	`, prefix)
}

// testAccResourceBridgesConfig attaches what attrs says: e.g. `bridges = [...]`.
func testAccResourceBridgesConfig(prefix, attrs string) string {
	return testAccResourceBridgesBase(prefix) + fmt.Sprintf(`
	resource "britive_resource_manager_resource_pools" "attach" {
		resource_id = britive_resource_manager_resource.res.id
		%s
	}
	`, attrs)
}

// testAccResourceBrokerPoolsLegacyConfig uses the deprecated resource instead: e.g.
// `broker_pools = [...]`.
func testAccResourceBrokerPoolsLegacyConfig(prefix, attrs string) string {
	return testAccResourceBridgesBase(prefix) + fmt.Sprintf(`
	resource "britive_resource_manager_resource_broker_pools" "legacy" {
		resource_id = britive_resource_manager_resource.res.id
		%s
	}
	`, attrs)
}

// TestBritiveResourcePoolsBridges covers the lifecycle:
//  1. attach one Bridge by bridge_id
//  2. the same Bridge by the Bridge resource's id: updated in place, the state keeps that form
//  3. two Bridges, one by name: updated in place
//  4. switch to broker pools: one in-place update, the Bridges are gone in Britive
//  5. switch back to a Bridge: one in-place update, the broker pools are gone
//  6. import by resource name: fills bridges
//  7. remove the resource: the Bridge is detached in Britive
func TestBritiveResourcePoolsBridges(t *testing.T) {
	client := testAccBritiveClient(t)
	prefix := "AT-RB-Life"
	resName := prefix + "-Resource"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccResourceBridgesConfig(prefix, `bridges = [britive_resource_manager_bridge.bridge.bridge_id]`),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(rbAttach, "bridges.#", "1"),
					resource.TestCheckNoResourceAttr(rbAttach, "broker_pools.#"),
					resource.TestCheckResourceAttrPair(rbAttach, "bridges.0", "britive_resource_manager_bridge.bridge", "bridge_id"),
					testAccCheckResourceAttachedAPI(client, resName, nil, []string{prefix + "-Bridge-A"}),
				),
			},
			{
				Config:           testAccResourceBridgesConfig(prefix, `bridges = [britive_resource_manager_bridge.bridge.id]`),
				ConfigPlanChecks: expectAction(rbAttach, plancheck.ResourceActionUpdate),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrPair(rbAttach, "bridges.0", "britive_resource_manager_bridge.bridge", "id"),
					testAccCheckResourceAttachedAPI(client, resName, nil, []string{prefix + "-Bridge-A"}),
				),
			},
			{
				Config: testAccResourceBridgesConfig(prefix, `bridges = [
					britive_resource_manager_bridge.bridge.name,
					britive_resource_manager_bridge.bridge_b.bridge_id,
				]`),
				ConfigPlanChecks: expectAction(rbAttach, plancheck.ResourceActionUpdate),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(rbAttach, "bridges.#", "2"),
					resource.TestCheckTypeSetElemAttr(rbAttach, "bridges.*", prefix+"-Bridge-A"),
					testAccCheckResourceAttachedAPI(client, resName, nil, []string{prefix + "-Bridge-A", prefix + "-Bridge-B"}),
				),
			},
			{
				Config: testAccResourceBridgesConfig(prefix, `broker_pools = [
					britive_resource_manager_broker_pool.pool.name,
					britive_resource_manager_broker_pool.pool_b.name,
				]`),
				ConfigPlanChecks: expectAction(rbAttach, plancheck.ResourceActionUpdate),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(rbAttach, "broker_pools.#", "2"),
					resource.TestCheckNoResourceAttr(rbAttach, "bridges.#"),
					testAccCheckResourceAttachedAPI(client, resName, []string{prefix + "-Pool-A", prefix + "-Pool-B"}, nil),
				),
			},
			{
				Config:           testAccResourceBridgesConfig(prefix, `bridges = [britive_resource_manager_bridge.bridge.bridge_id]`),
				ConfigPlanChecks: expectAction(rbAttach, plancheck.ResourceActionUpdate),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(rbAttach, "bridges.#", "1"),
					resource.TestCheckNoResourceAttr(rbAttach, "broker_pools.#"),
					testAccCheckResourceAttachedAPI(client, resName, nil, []string{prefix + "-Bridge-A"}),
				),
			},
			{
				ResourceName:      rbAttach,
				ImportState:       true,
				ImportStateId:     fmt.Sprintf("resources/%s/pools", resName),
				ImportStateVerify: true,
			},
			{
				// Removing the resource detaches the Bridge; the Bridges themselves stay.
				Config: testAccResourceBridgesBase(prefix),
				Check:  testAccCheckResourceAttachedAPI(client, resName, nil, nil),
			},
		},
	})
}

// TestBritiveResourcePoolsBrokerPools covers broker pools on the new resource:
//  1. attach one pool by name
//  2. add a second pool: updated in place
//  3. keep only the second pool: updated in place
//  4. give the pool by its pool_id: updated in place, the state keeps the ID
//  5. import with the short ID form {resource_name}/pools: fills broker_pools with names
//  6. import errors: a bad ID format, the old broker-pools suffix, and an unknown resource
//  7. remove the resource: the pool is detached in Britive
func TestBritiveResourcePoolsBrokerPools(t *testing.T) {
	client := testAccBritiveClient(t)
	prefix := "AT-RB-Pools"
	resName := prefix + "-Resource"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccResourceBridgesConfig(prefix, `broker_pools = [britive_resource_manager_broker_pool.pool.name]`),
				Check:  testAccCheckResourceAttachedAPI(client, resName, []string{prefix + "-Pool-A"}, nil),
			},
			{
				Config: testAccResourceBridgesConfig(prefix, `broker_pools = [
					britive_resource_manager_broker_pool.pool.name,
					britive_resource_manager_broker_pool.pool_b.name,
				]`),
				ConfigPlanChecks: expectAction(rbAttach, plancheck.ResourceActionUpdate),
				Check:            testAccCheckResourceAttachedAPI(client, resName, []string{prefix + "-Pool-A", prefix + "-Pool-B"}, nil),
			},
			{
				Config:           testAccResourceBridgesConfig(prefix, `broker_pools = [britive_resource_manager_broker_pool.pool_b.name]`),
				ConfigPlanChecks: expectAction(rbAttach, plancheck.ResourceActionUpdate),
				Check:            testAccCheckResourceAttachedAPI(client, resName, []string{prefix + "-Pool-B"}, nil),
			},
			{
				Config:           testAccResourceBridgesConfig(prefix, `broker_pools = [britive_resource_manager_broker_pool.pool_b.pool_id]`),
				ConfigPlanChecks: expectAction(rbAttach, plancheck.ResourceActionUpdate),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrPair(rbAttach, "broker_pools.0", "britive_resource_manager_broker_pool.pool_b", "pool_id"),
					testAccCheckResourceAttachedAPI(client, resName, []string{prefix + "-Pool-B"}, nil),
				),
			},
			{
				Config: testAccResourceBridgesConfig(prefix, `broker_pools = [britive_resource_manager_broker_pool.pool_b.name]`),
				Check:  testAccCheckResourceAttachedAPI(client, resName, []string{prefix + "-Pool-B"}, nil),
			},
			{
				ResourceName:      rbAttach,
				ImportState:       true,
				ImportStateId:     resName + "/pools",
				ImportStateVerify: true,
			},
			{
				ResourceName:  rbAttach,
				ImportState:   true,
				ImportStateId: resName,
				ExpectError:   regexp.MustCompile(`Invalid Import ID`),
			},
			{
				ResourceName:  rbAttach,
				ImportState:   true,
				ImportStateId: fmt.Sprintf("resources/%s/broker-pools", resName),
				ExpectError:   regexp.MustCompile(`Invalid Import ID`),
			},
			{
				ResourceName:  rbAttach,
				ImportState:   true,
				ImportStateId: "resources/AT-RB-no-such-resource/pools",
				ExpectError:   regexp.MustCompile(`Resource Not Found`),
			},
			{
				Config: testAccResourceBridgesBase(prefix),
				Check:  testAccCheckResourceAttachedAPI(client, resName, nil, nil),
			},
		},
	})
}

// TestBritiveResourcePoolsChangeResource: changing resource_id replaces the attachment: the
// first resource loses its Bridge and the second one gets it.
func TestBritiveResourcePoolsChangeResource(t *testing.T) {
	client := testAccBritiveClient(t)
	prefix := "AT-RB-Move"
	resA := prefix + "-Resource"
	resB := prefix + "-Resource-B"

	config := func(target string) string {
		return testAccResourceBridgesBase(prefix) + fmt.Sprintf(`
		resource "britive_resource_manager_resource" "res_b" {
			name          = %q
			description   = "AT resource bridges"
			resource_type = britive_resource_manager_resource_type.type.name
		}

		resource "britive_resource_manager_resource_pools" "attach" {
			resource_id = britive_resource_manager_resource.%s.id
			bridges     = [britive_resource_manager_bridge.bridge.bridge_id]
		}
		`, resB, target)
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: config("res"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckResourceAttachedAPI(client, resA, nil, []string{prefix + "-Bridge-A"}),
					testAccCheckResourceAttachedAPI(client, resB, nil, nil),
				),
			},
			{
				Config:           config("res_b"),
				ConfigPlanChecks: expectAction(rbAttach, plancheck.ResourceActionReplace),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrPair(rbAttach, "resource_id", "britive_resource_manager_resource.res_b", "id"),
					testAccCheckResourceAttachedAPI(client, resA, nil, nil),
					testAccCheckResourceAttachedAPI(client, resB, nil, []string{prefix + "-Bridge-A"}),
				),
			},
		},
	})
}

// TestBritiveResourcePoolsResourceDeletedOutside: the Resource Manager resource is deleted
// through the API; the plan creates the resource and the attachment again without errors.
func TestBritiveResourcePoolsResourceDeletedOutside(t *testing.T) {
	client := testAccBritiveClient(t)
	prefix := "AT-RB-Gone"
	resName := prefix + "-Resource"
	config := testAccResourceBridgesConfig(prefix, `broker_pools = [britive_resource_manager_broker_pool.pool.name]`)
	var resourceID string

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: resource.ComposeTestCheckFunc(
					testAccCaptureAttr(rbAttach, "resource_id", &resourceID),
					testAccCheckResourceAttachedAPI(client, resName, []string{prefix + "-Pool-A"}, nil),
				),
			},
			{
				PreConfig: func() {
					if err := client.DeleteBrokerPoolsResource(resourceID); err != nil {
						t.Fatalf("detaching before deleting the resource: %v", err)
					}
					if err := client.DeleteServerAccessResource(resourceID); err != nil {
						t.Fatalf("deleting the resource outside Terraform: %v", err)
					}
				},
				Config:           config,
				ConfigPlanChecks: expectAction(rbAttach, plancheck.ResourceActionCreate),
				Check:            testAccCheckResourceAttachedAPI(client, resName, []string{prefix + "-Pool-A"}, nil),
			},
		},
	})
}

// TestBritiveResourcePoolsValidation: config errors found at plan time, before any API call.
func TestBritiveResourcePoolsValidation(t *testing.T) {
	config := func(attrs string) string {
		return fmt.Sprintf(`
		resource "britive_resource_manager_resource_pools" "attach" {
			resource_id = "not-used"
			%s
		}`, attrs)
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:      config(`broker_pools = ["a"]` + "\n" + `bridges = ["b"]`),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`(?s)Conflicting Attributes.*both Bridges and broker pools`),
			},
			{
				Config:      config(``),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`Set one of .broker_pools. or .bridges.`),
			},
			{
				Config:      config(`bridges = []`),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`(?s)Empty List.*bridges. must hold at least one value`),
			},
			{
				Config:      config(`broker_pools = []`),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`(?s)Empty List.*broker_pools. must hold at least one value`),
			},
		},
	})
}

// TestBritiveResourcePoolsWrongKind: a Bridge in broker_pools, a broker pool in bridges, or a
// name that does not exist fails before anything is attached. The first case used to attach
// the Bridge and then fail with "Provider produced inconsistent result after apply".
func TestBritiveResourcePoolsWrongKind(t *testing.T) {
	client := testAccBritiveClient(t)
	prefix := "AT-RB-Wrong"
	resName := prefix + "-Resource"
	nothingAttached := testAccCheckResourceAttachedAPI(client, resName, nil, nil)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:      testAccResourceBridgesConfig(prefix, `broker_pools = [britive_resource_manager_bridge.bridge.name]`),
				ExpectError: regexp.MustCompile(`is a Bridge, not a broker pool`),
			},
			{
				Config:      testAccResourceBridgesConfig(prefix, `bridges = [britive_resource_manager_broker_pool.pool.name]`),
				ExpectError: regexp.MustCompile(`is a broker pool, not a Bridge`),
			},
			{
				Config:      testAccResourceBridgesConfig(prefix, `bridges = ["AT-RB-no-such-bridge"]`),
				ExpectError: regexp.MustCompile(`Bridge "AT-RB-no-such-bridge" was not found`),
			},
			{
				Config:      testAccResourceBridgesConfig(prefix, `broker_pools = ["AT-RB-no-such-pool"]`),
				ExpectError: regexp.MustCompile(`Broker pool "AT-RB-no-such-pool" was not found`),
			},
			{
				// Nothing was attached by the failed steps.
				Config: testAccResourceBridgesBase(prefix),
				Check:  nothingAttached,
			},
		},
	})
}

// TestBritiveResourcePoolsDrift: changes made outside Terraform are found and undone.
//  1. attach a Bridge
//  2. swap it for a broker pool outside Terraform: an in-place update puts the Bridge back
//  3. remove everything outside Terraform: an in-place update puts the Bridge back
func TestBritiveResourcePoolsDrift(t *testing.T) {
	client := testAccBritiveClient(t)
	prefix := "AT-RB-Drift"
	resName := prefix + "-Resource"
	config := testAccResourceBridgesConfig(prefix, `bridges = [britive_resource_manager_bridge.bridge.bridge_id]`)
	var resourceID string

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: resource.ComposeTestCheckFunc(
					testAccCaptureAttr(rbAttach, "resource_id", &resourceID),
					testAccCheckResourceAttachedAPI(client, resName, nil, []string{prefix + "-Bridge-A"}),
				),
			},
			{
				PreConfig: func() {
					if err := client.AddBrokerPoolsResource([]string{prefix + "-Pool-A"}, resName); err != nil {
						t.Fatalf("attaching a broker pool outside Terraform: %v", err)
					}
				},
				Config:           config,
				ConfigPlanChecks: expectAction(rbAttach, plancheck.ResourceActionUpdate),
				Check:            testAccCheckResourceAttachedAPI(client, resName, nil, []string{prefix + "-Bridge-A"}),
			},
			{
				PreConfig: func() {
					if err := client.DeleteBrokerPoolsResource(resourceID); err != nil {
						t.Fatalf("removing Bridges outside Terraform: %v", err)
					}
				},
				Config:           config,
				ConfigPlanChecks: expectAction(rbAttach, plancheck.ResourceActionUpdate),
				Check:            testAccCheckResourceAttachedAPI(client, resName, nil, []string{prefix + "-Bridge-A"}),
			},
		},
	})
}

// TestBritiveResourceBrokerPoolsDeprecated: the deprecated resource still attaches broker
// pools, updates them in place, imports with the broker-pools ID, rejects a Bridge with an
// error that points to britive_resource_manager_resource_pools, puts its pools back when a
// Bridge is attached outside Terraform, accepts an empty list, and detaches on destroy.
func TestBritiveResourceBrokerPoolsDeprecated(t *testing.T) {
	client := testAccBritiveClient(t)
	prefix := "AT-RB-Legacy"
	resName := prefix + "-Resource"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccResourceBrokerPoolsLegacyConfig(prefix, `broker_pools = [britive_resource_manager_broker_pool.pool.name]`),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(rbLegacy, "broker_pools.#", "1"),
					resource.TestMatchResourceAttr(rbLegacy, "id", regexp.MustCompile(`^resources/[^/]+/broker-pools$`)),
					testAccCheckResourceAttachedAPI(client, resName, []string{prefix + "-Pool-A"}, nil),
				),
			},
			{
				Config: testAccResourceBrokerPoolsLegacyConfig(prefix, `broker_pools = [
					britive_resource_manager_broker_pool.pool.name,
					britive_resource_manager_broker_pool.pool_b.name,
				]`),
				ConfigPlanChecks: expectAction(rbLegacy, plancheck.ResourceActionUpdate),
				Check:            testAccCheckResourceAttachedAPI(client, resName, []string{prefix + "-Pool-A", prefix + "-Pool-B"}, nil),
			},
			{
				ResourceName:      rbLegacy,
				ImportState:       true,
				ImportStateId:     fmt.Sprintf("resources/%s/broker-pools", resName),
				ImportStateVerify: true,
			},
			{
				Config:      testAccResourceBrokerPoolsLegacyConfig(prefix, `broker_pools = [britive_resource_manager_bridge.bridge.name]`),
				ExpectError: regexp.MustCompile(`(?s)is a Bridge, not a broker pool.*britive_resource_manager_resource_pools`),
			},
			{
				// The failed step attached nothing: the broker pools are still there.
				Config: testAccResourceBrokerPoolsLegacyConfig(prefix, `broker_pools = [
					britive_resource_manager_broker_pool.pool.name,
					britive_resource_manager_broker_pool.pool_b.name,
				]`),
				Check: testAccCheckResourceAttachedAPI(client, resName, []string{prefix + "-Pool-A", prefix + "-Pool-B"}, nil),
			},
			{
				// A Bridge attached outside Terraform replaces the pools; this resource cannot
				// show Bridges, so broker_pools reads as empty and the apply puts the pools back.
				PreConfig: func() {
					if err := client.AddBrokerPoolsResource([]string{prefix + "-Bridge-A"}, resName); err != nil {
						t.Fatalf("attaching a Bridge outside Terraform: %v", err)
					}
				},
				Config: testAccResourceBrokerPoolsLegacyConfig(prefix, `broker_pools = [
					britive_resource_manager_broker_pool.pool.name,
					britive_resource_manager_broker_pool.pool_b.name,
				]`),
				ConfigPlanChecks: expectAction(rbLegacy, plancheck.ResourceActionUpdate),
				Check:            testAccCheckResourceAttachedAPI(client, resName, []string{prefix + "-Pool-A", prefix + "-Pool-B"}, nil),
			},
			{
				// An empty list is still accepted, as in earlier versions: it detaches everything.
				Config:           testAccResourceBrokerPoolsLegacyConfig(prefix, `broker_pools = []`),
				ConfigPlanChecks: expectAction(rbLegacy, plancheck.ResourceActionUpdate),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(rbLegacy, "broker_pools.#", "0"),
					testAccCheckResourceAttachedAPI(client, resName, nil, nil),
				),
			},
			{
				Config:   testAccResourceBrokerPoolsLegacyConfig(prefix, `broker_pools = []`),
				PlanOnly: true,
			},
			{
				Config: testAccResourceBrokerPoolsLegacyConfig(prefix, `broker_pools = [britive_resource_manager_broker_pool.pool.name]`),
				Check:  testAccCheckResourceAttachedAPI(client, resName, []string{prefix + "-Pool-A"}, nil),
			},
			{
				// Removing the resource detaches the pools.
				Config: testAccResourceBridgesBase(prefix),
				Check:  testAccCheckResourceAttachedAPI(client, resName, nil, nil),
			},
		},
	})
}

// TestBritiveResourcePoolsMigrate: moving from the deprecated resource to
// britive_resource_manager_resource_pools with a removed block and an import block. Nothing is
// detached on the way, and the new resource then plans no changes.
func TestBritiveResourcePoolsMigrate(t *testing.T) {
	client := testAccBritiveClient(t)
	prefix := "AT-RB-Migrate"
	resName := prefix + "-Resource"
	pools := `broker_pools = [britive_resource_manager_broker_pool.pool.name]`
	attached := testAccCheckResourceAttachedAPI(client, resName, []string{prefix + "-Pool-A"}, nil)

	migrate := testAccResourceBridgesConfig(prefix, pools) + fmt.Sprintf(`
	removed {
		from = britive_resource_manager_resource_broker_pools.legacy
		lifecycle {
			destroy = false
		}
	}

	import {
		to = britive_resource_manager_resource_pools.attach
		id = "resources/%s/pools"
	}
	`, resName)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckFramework(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccResourceBrokerPoolsLegacyConfig(prefix, pools),
				Check:  attached,
			},
			{
				Config:           migrate,
				ConfigPlanChecks: expectAction(rbAttach, plancheck.ResourceActionNoop),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(rbAttach, "broker_pools.#", "1"),
					resource.TestCheckTypeSetElemAttr(rbAttach, "broker_pools.*", prefix+"-Pool-A"),
					resource.TestMatchResourceAttr(rbAttach, "id", regexp.MustCompile(`^resources/[^/]+/pools$`)),
					attached,
				),
			},
			{
				Config: testAccResourceBridgesConfig(prefix, pools),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: attached,
			},
		},
	})
}

// testAccCheckResourceAttachedAPI checks, by name, the broker pools and Bridges Britive has
// attached to the resource. A nil list means none.
func testAccCheckResourceAttachedAPI(client *britive.Client, resourceName string, wantPools, wantBridges []string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		pools, err := client.GetBrokerPoolsResource(resourceName)
		if err != nil {
			return fmt.Errorf("reading broker pools of %s: %w", resourceName, err)
		}
		bridges, err := client.GetBridgesResource(resourceName)
		if err != nil {
			return fmt.Errorf("reading Bridges of %s: %w", resourceName, err)
		}

		gotPools := make([]string, 0, len(*pools))
		for _, p := range *pools {
			gotPools = append(gotPools, p.Name)
		}
		gotBridges := make([]string, 0, len(bridges))
		for _, b := range bridges {
			gotBridges = append(gotBridges, b.Name)
		}

		if err := compareNames("broker pools", gotPools, wantPools); err != nil {
			return err
		}
		return compareNames("Bridges", gotBridges, wantBridges)
	}
}

func compareNames(kind string, got, want []string) error {
	got = append([]string(nil), got...)
	want = append([]string(nil), want...)
	sort.Strings(got)
	sort.Strings(want)
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		return fmt.Errorf("attached %s = %q, want %q", kind, got, want)
	}
	return nil
}
