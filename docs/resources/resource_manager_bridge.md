---
subcategory: "Resource Manager"
layout: "britive"
page_title: "britive_resource_manager_bridge Resource - britive"
description: |-
  Manages a Bridge and its tokens for the Britive provider.
---

# britive_resource_manager_bridge Resource

The `britive_resource_manager_bridge` resource manages a Bridge and its tokens. A Bridge is a self-hosted proxy that runs inside a private network and connects users to servers, databases and other targets there. The Bridge uses one of its tokens to connect to Britive.

Tokens are set in the required `tokens` argument, a map with the token name as the key. See [Tokens](#tokens). To add labels, use [`britive_resource_manager_bridge_labels`](resource_manager_bridge_labels.md). To attach the Bridge to a resource, use [`britive_resource_manager_resource_pools`](resource_manager_resource_pools.md).

## Example Usage

```hcl
# A Bridge that keeps only its default token.
resource "britive_resource_manager_bridge" "west" {
  name   = "bridge-west"
  tokens = { default = { status = "ACTIVE" } }
}

resource "britive_resource_manager_bridge" "east" {
  name               = "bridge-east"
  description        = "Bridge in the east data center"
  keep_alive_seconds = 120
  disconnect_seconds = 90000

  # The exact set of tokens on the Bridge.
  tokens = {
    default    = { status = "ACTIVE", description = "Default token for the east Bridge" }
    "ci-token" = { status = "ACTIVE" }
  }
}

# Read a token value without storing it in the state.
ephemeral "britive_resource_manager_bridge_token" "ci" {
  token_id = britive_resource_manager_bridge.east.tokens["ci-token"].id
}
```

## Argument Reference

* `name` - (Required) The name of the Bridge.
* `description` - (Optional) The description of the Bridge.
* `keep_alive_seconds` - (Optional) How often, in seconds, the Bridge checks in with Britive. From `60` to `1200`. Defaults to `60`.
* `disconnect_seconds` - (Optional) After how many seconds without a check-in the Bridge is marked disconnected. Defaults to `86400`.
* `tokens` - (Required) The tokens of the Bridge, as a map with the token name as the key. See [Tokens](#tokens). Each token supports:
  * `status` - (Required) `ACTIVE` or `INACTIVE`.
  * `description` - (Optional) The token description. Defaults to an empty string.

Removing `description`, `keep_alive_seconds` or `disconnect_seconds` from the configuration resets it to its default.

~> **Important:** `tokens` is the exact set of tokens on the Bridge. A token in Britive that is not in the map is deleted. `tokens` must have at least one token, and when the Bridge is created it must include `default` token, for example `tokens = { default = { status = "ACTIVE" } }`.

## Attribute Reference

In addition to the arguments above, the following attributes are exported:

* `id` - The identifier of the Bridge, in the form `resource-manager/bridges/{bridge_id}`.
* `bridge_id` - The unique identifier of the Bridge.
* `broker_count` - The number of brokers registered to the Bridge.
* `tokens.<name>.id` - The token ID, in the form `{bridge_id}/{token_name}`. Pass it to the
  `token_id` of the
  [`britive_resource_manager_bridge_token`](../ephemeral-resources/resource_manager_bridge_token.md)
  ephemeral resource. It is unknown until the token exists.
* `tokens.<name>.created` - When the token was created.

~> **Note:** Token values are not attributes of this resource and are never stored in the Terraform state. Read a value with the [`britive_resource_manager_bridge_token`](../ephemeral-resources/resource_manager_bridge_token.md) ephemeral resource (Terraform 1.10 or later) and pass it to a write-only argument, for example of a secret store.

### Rules

The provider checks these rules in the plan, before any API call:

* `tokens` must have at least 1 token.
* When the Bridge is created, `tokens` must include `default`.
* A token name allows letters, numbers, `_` and `-`.
* Britive's limits: at most 3 tokens, at most 2 of them `ACTIVE`, and at least 1 `ACTIVE`.

If `tokens` breaks a rule, the plan fails and the Bridge's tokens are not changed.

A token name cannot be changed: a new key is a new token with a new value.

## Import

Bridges can be imported using the Bridge ID or the full ID:

```sh
terraform import britive_resource_manager_bridge.east {bridge_id}
terraform import britive_resource_manager_bridge.east resource-manager/bridges/{bridge_id}
```
