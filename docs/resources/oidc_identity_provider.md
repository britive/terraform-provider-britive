---
subcategory: "Identity Management"
layout: "britive"
page_title: "britive_oidc_identity_provider Resource - britive"
description: |-
  Manages a Britive OIDC workload identity provider.
---

# britive_oidc_identity_provider Resource

This resource allows you to create and configure an OIDC workload identity provider. Service identities use it to authenticate to Britive with an OIDC token issued by an external system, such as a CI/CD platform, by sending it as `OIDC::<ID token>`.

A token is accepted when its issuer matches `issuer_url`, its audience is one of `allowed_audiences`, and it was issued within `validation_window` seconds. The `attribute_mapping` blocks map token claims to Britive identity attributes, which decides the service identity the token signs in as.

~> Deleting the identity provider switches the service identities that use it to static access and removes their federated authentication.

## Example Usage

```hcl
data "britive_user_attribute" "repository" {
    name = "Repository"
}

data "britive_user_attribute" "environment" {
    name = "Environment"
}

resource "britive_oidc_identity_provider" "ci" {
    name              = "CI pipelines"
    description       = "Workloads running in the CI system"
    issuer_url        = "https://token.actions.githubusercontent.com"
    allowed_audiences = ["britive"]
    validation_window = 60

    attribute_mapping {
        idp_attribute     = "repository"
        user_attribute_id = data.britive_user_attribute.repository.id
        match_type        = "REGEX"
    }

    attribute_mapping {
        idp_attribute     = "environment"
        user_attribute_id = data.britive_user_attribute.environment.id
    }
}
```

### Mappings from a variable

```hcl
variable "oidc_providers" {
    type = map(object({
        issuer   = string
        mappings = list(object({ claim = string, attribute_id = string, match_type = string }))
    }))
}

resource "britive_oidc_identity_provider" "this" {
    for_each   = var.oidc_providers
    name       = each.key
    issuer_url = each.value.issuer

    dynamic "attribute_mapping" {
        for_each = each.value.mappings
        content {
            idp_attribute     = attribute_mapping.value.claim
            user_attribute_id = attribute_mapping.value.attribute_id
            match_type        = attribute_mapping.value.match_type
        }
    }
}
```

## Argument Reference

The following arguments are supported:

* `name` - (Required) The name of the identity provider. Must be unique in the tenant.

* `issuer_url` - (Required) The issuer URL of the OIDC tokens, matched against the token's `iss` claim. Must be unique in the tenant.

* `description` - (Optional) The description of the identity provider.

* `allowed_audiences` - (Optional) A set of audiences accepted in the token's `aud` claim.

* `validation_window` - (Optional) How long, in seconds, a token is accepted after it is issued (its `iat` claim). Must be at least `1`. Defaults to `30`.

* `attribute_mapping` - (Optional) A block that maps a token claim to a Britive identity attribute. Can be repeated. Each identity attribute can be used in only one block, but one claim can be mapped to several attributes. The block supports:

  * `idp_attribute` - (Required) The name of the claim in the OIDC token, for example `repository`.

  * `user_attribute_id` - (Required) The ID of the Britive identity attribute. Use the [`britive_user_attribute`](../data-sources/user_attribute.md) data source to look it up by name.

  * `match_type` - (Optional) How the identity's attribute value is compared with the claim: `EXACT` or `REGEX`. Defaults to `EXACT`.

## Attribute Reference

In addition to the above arguments, the following attributes are exported:

* `id` - The ID of the identity provider.

## Import

You can import an OIDC identity provider using its ID:

```sh
terraform import britive_oidc_identity_provider.ci {{identity_provider_id}}
```

Only identity providers of type OIDC can be imported.
