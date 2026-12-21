---
subcategory: "Identity Management"
layout: "britive"
page_title: "britive_service_identity Data Source - britive"
description: |-
  Retrieves information about a Federated Britive service identity.
---

# britive_service_identity Data Source

Use this data source to retrieve an existing Federated Britive service identity by its exact name or its ID. It returns every field of the service identity, including its federated settings.

~> **Note:** Only Federated service identities are supported. Reading a Static service identity, which signs in with a Britive API token, fails with an error.

## Example Usage

```hcl
# Look up by name
data "britive_service_identity" "existing" {
  name = "legacy-batch-job"
}

# Look up by ID
data "britive_service_identity" "by_id" {
  service_identity_id = "<service-identity-id>"
}

output "workload_identity_provider" {
  value = data.britive_service_identity.existing.federated.identity_provider_name
}
```

## Argument Reference

Exactly one of the following arguments must be set:

* `name` - (Optional) The exact name of the service identity (case-sensitive; a name that matches only in another case gets a suggestion). If several service identities have this name, use `service_identity_id` instead.

* `service_identity_id` - (Optional) The ID of the service identity.

## Attribute Reference

In addition to the above arguments, the following attributes are exported:

* `id` - The service identity ID.

* `description` - The description.

* `business_use` - What the service identity is used for.

* `category` - The category.

* `disabled` - `true` if the service identity is disabled.

* `owner_user` - Users that own the service identity, each with `id` and `name`.

* `owner_tag` - Tags that own the service identity, each with `id` and `name`.

* `delegate_user` - On Behalf Of users, each with `id` and `name`.

* `delegate_tag` - On Behalf Of tags, each with `id` and `name`.

* `attribute` - Custom attributes, each with `name` and `value`.

* `federated` - Federated settings, a single object (for example `federated.identity_provider_name`), with:
  * `identity_provider_id` - The ID of the workload identity provider.
  * `identity_provider_name` - The name of the workload identity provider.
  * `token_duration` - Token validity in seconds.
  * `mapping_attribute` - Attributes used to match the workload token, each with `name` and `values`.
