---
subcategory: "Resource Manager"
layout: "britive"
page_title: "britive_resource_manager_bridge_token Ephemeral Resource - britive"
description: |-
  Reads the value of a Bridge token without storing it in the state.
---

# britive_resource_manager_bridge_token Ephemeral Resource

The `britive_resource_manager_bridge_token` ephemeral resource reads the secret value of a Bridge token.

The [`britive_resource_manager_bridge`](../resources/resource_manager_bridge.md) resource manages the Bridge's tokens but does not store their values. Use this ephemeral resource to read a value. Terraform reads it again on every plan and apply and keeps the value in memory for that run only, so the value is never written to the state file.

~> **Note:** Ephemeral resources need Terraform 1.10

## Example Usage

### Store the token in AWS Secrets Manager

```hcl
resource "britive_resource_manager_bridge" "east" {
  name = "bridge-east"

  tokens = {
    default    = { status = "ACTIVE" } # required when the Bridge is created
    "ci-token" = { status = "ACTIVE" }
  }
}

# Read the token value. Nothing is stored in state.
ephemeral "britive_resource_manager_bridge_token" "ci" {
  token_id = britive_resource_manager_bridge.east.tokens["ci-token"].id
}

resource "aws_secretsmanager_secret" "bridge_token" {
  name = "britive/bridges/east/ci-token"
}

resource "aws_secretsmanager_secret_version" "bridge_token" {
  secret_id                = aws_secretsmanager_secret.bridge_token.id
  secret_string_wo         = ephemeral.britive_resource_manager_bridge_token.ci.token_value
  secret_string_wo_version = 1 # increase when the token value changes, see below
}
```

### Store the default token in HashiCorp Vault

```hcl
# Read the default token of the Bridge. This works when the Bridge keeps its default token.
ephemeral "britive_resource_manager_bridge_token" "default" {
  token_id = "${britive_resource_manager_bridge.east.bridge_id}/default"
}

resource "vault_kv_secret_v2" "bridge_token" {
  mount = "secret"
  name  = "britive/bridges/east"

  data_json_wo = jsonencode({
    token = ephemeral.britive_resource_manager_bridge_token.default.token_value
  })
  data_json_wo_version = 1 # increase when the token value changes, see below
}
```

## Argument Reference

* `token_id` - (Required) The token to read, as `{bridge_id}/{token_name}`. This is the `id` of a token in the `tokens` map of the `britive_resource_manager_bridge` resource. Use `{bridge_id}/default` for the Bridge's default token.

## Attribute Reference

* `bridge_id` - The ID of the Bridge.
* `name` - The token name.
* `status` - The token status: `ACTIVE` or `INACTIVE`.
* `token_value` - (Sensitive) The secret value the Bridge uses to connect to Britive. Never stored in the state.

If the token does not exist, the plan or apply fails with the error "Bridge Token Not Found".