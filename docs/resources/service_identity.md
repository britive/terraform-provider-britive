---
subcategory: "Identity Management"
layout: "britive"
page_title: "britive_service_identity Resource - britive"
description: |-
  Manages a Federated Britive service identity.
---

# britive_service_identity Resource

This resource manages a Federated Britive service identity: its details, owners, On Behalf Of entries, custom attributes, status, and federated settings. A Federated service identity signs in with a token from a workload identity provider (OIDC or AWS), so there is no Britive token to create or store.

~> **Note:** Only Federated service identities are supported. Every `britive_service_identity` needs a `federated` block; a configuration without one is rejected during plan. Static service identities, which sign in with a Britive API token, cannot be created, converted to or imported with Terraform.

## Example Usage

### Federated service identity

```hcl
data "britive_workload_identity_provider" "aws" {
  name = "AWS"
}

resource "britive_service_identity" "workload" {
  name = "lambda-reporting"

  federated {
    identity_provider_id = data.britive_workload_identity_provider.aws.id
    token_duration       = 300

    mapping_attribute {
      name   = "AWSUserId"
      values = ["AROAEXAMPLEID:session"]
    }
  }
}
```

### With owners, On Behalf Of entries and custom attributes

```hcl
data "britive_workload_identity_provider" "github" {
  name = "GitHub-Actions"
}

resource "britive_service_identity" "ci" {
  name         = "ci-pipeline-deployer"
  description  = "Deploys from the CI pipeline"
  business_use = "Release automation"
  category     = "ci"

  owner_user {
    name = "alice"
  }

  owner_user {
    id = "<user-id>"
  }

  owner_tag {
    name = "Platform-Team"
  }

  delegate_user {
    name = "bob"
    id   = "<bob-user-id>"
  }

  attribute {
    name  = "Manager Id"
    value = "mgr-001"
  }

  federated {
    identity_provider_id = data.britive_workload_identity_provider.github.id
    token_duration       = 900

    mapping_attribute {
      name   = "repository"
      values = ["my-org/my-repo"]
    }
  }
}
```

### Add a service identity to a tag

```hcl
resource "britive_tag_member" "ci" {
  tag_name = "Platform-Team"
  user_id  = britive_service_identity.ci.id
}
```

## Argument Reference

The following arguments are supported:

* `name` - (Required) The service identity name. Cannot contain spaces. Names are unique in Britive ignoring case. Can be changed without recreating the identity.

* `description` - (Optional) The description.

* `business_use` - (Optional) What the service identity is used for.

* `category` - (Optional) The kind of service identity, for example `ci`.

* `disabled` - (Optional) Disables the service identity. A disabled identity is removed from all its profiles. Default: `false`.

* `owner_user` - (Optional) Users that own the service identity. One block per user. Each block supports:
  * `name` - (Optional) The username.
  * `id` - (Optional) The user ID.

* `owner_tag` - (Optional) Tags that own the service identity. One block per tag. Each block supports:
  * `name` - (Optional) The tag name.
  * `id` - (Optional) The tag ID.

* `delegate_user` - (Optional) On Behalf Of users. One block per user, with the same fields as `owner_user`.

* `delegate_tag` - (Optional) On Behalf Of tags. One block per tag, with the same fields as `owner_tag`.

* `attribute` - (Optional) Custom identity attributes. One block per value; for a multi-valued attribute, add one block per value. Only attributes that Britive allows for service identities can be used. Each block supports:
  * `name` - (Required) The attribute name, for example `Manager Id`. Case-sensitive.
  * `value` - (Required) The attribute value.

* `federated` - (Required) Federated settings. One block, referenced as a single object, for example `britive_service_identity.ci.federated.identity_provider_id`. It supports:
  * `identity_provider_id` - (Required) The ID of the workload identity provider. Use the `britive_workload_identity_provider` data source.
  * `token_duration` - (Required) Token validity in seconds. Note that the provider's `max_duration` is in hours.
  * `mapping_attribute` - (Optional) Attributes used to match the workload token. One block per attribute. Exactly one block is needed for each attribute the workload identity provider maps (its `attributes_map`), so it can be left out only when the provider maps no attributes. Each block supports:
    * `name` - (Required) The attribute name. Case-sensitive.
    * `values` - (Required) The values the workload token must match. A single-valued attribute takes one value.

### Owners and On Behalf Of entries by name or ID

Each `owner_user`, `owner_tag`, `delegate_user` and `delegate_tag` block must set `name`, `id`, or both:

* Only `id` – sent to Britive as the ID.
* Only `name` – sent to Britive as the name, and Britive finds the user or tag by name.
* Both – both are sent. After apply, the provider checks that the name Britive has for that ID matches `name`, and returns an error if it does not.

The same user or tag must not be listed twice in the same block type. Two blocks with the same `id`, or the same `name` (ignoring case), are rejected during plan. A user or tag listed once by `name` and once by `id` is rejected during apply. The same user or tag may be both an owner and an On Behalf Of entry.

Each entry is saved in the state in the same form as its block, so the plan shows no changes. If a block sets both and the user or tag is renamed in Britive, the next plan shows the new name.

### Federated settings

* The `federated` block cannot be removed: that would make the identity Static, which is not supported. To stop managing the identity, destroy it or remove it from the state.
* If the federated settings are removed outside Terraform (the identity becomes Static), the next plan shows the `federated` block being added again, and apply makes the identity Federated again with its configured attributes.
* Britive also stores the mapping values as identity attributes. They are shown only under `federated.mapping_attribute`, not as `attribute` blocks, so an attribute cannot be set both in an `attribute` block and in `mapping_attribute`.

### Checks during plan

The provider checks the configuration against Britive during plan, so these problems are reported before anything is created or changed:

* a missing `federated` block (a Static service identity);
* an attribute or mapping attribute name that does not exist (names are case-sensitive; a name in another case gets a suggestion);
* an attribute that Britive does not allow for service identities;
* several values for a single-valued attribute in `mapping_attribute`;
* a `federated.identity_provider_id` that does not exist;
* a `mapping_attribute` the provider does not map, or a mapped attribute with no `mapping_attribute`;
* the same attribute in an `attribute` block and in `mapping_attribute`.

If Britive still rejects a step after the identity is created, Terraform keeps the identity in the state and marks it for replacement, so it is not left behind in Britive.

### Limitations

* Britive does not check `token_duration` against the workload identity provider's `max_duration`.

## Attribute Reference

In addition to the above arguments, the following attributes are exported:

* `id` - The service identity ID.

## Import

You can import a service identity using any of these accepted formats:

```sh
terraform import britive_service_identity.ci service-identities/{{service_identity_id}}
terraform import britive_service_identity.ci service-identities/name/{{service_identity_name}}
terraform import britive_service_identity.ci {{service_identity_id}}
```

Only a Federated service identity can be imported; importing a Static one fails with an error. Owner and On Behalf Of entries are imported with `id`; if your configuration uses `name` for them, the first plan after import shows a change, which an apply resolves.
