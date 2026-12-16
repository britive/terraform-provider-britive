---
subcategory: "Identity Management"
layout: "britive"
page_title: "britive_service_identity Data Source - britive"
description: |-
  Retrieves information about a Britive service identity.
---

# britive_service_identity Data Source

Use this data source to retrieve an existing Britive service identity by its exact name or its ID. It returns every field of the service identity, including federated settings. The token value is never returned, because Britive never returns it after the token is created.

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

output "service_identity_type" {
  value = data.britive_service_identity.existing.service_identity_type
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

* `service_identity_type` - `Static` or `Federated`.

* `token_expiration_days` - Static only. Token validity in days. Empty if no token exists.

* `token_expires_on` - Static only. Token expiry date and time. Empty if no token exists.

* `token_status` - Static only. `Active` or `Inactive`. Empty if no token exists.

* `owner_user` - Users that own the service identity, each with `id` and `name`.

* `owner_tag` - Tags that own the service identity, each with `id` and `name`.

* `delegate_user` - On Behalf Of users, each with `id` and `name`.

* `delegate_tag` - On Behalf Of tags, each with `id` and `name`.

* `attribute` - Custom attributes, each with `name` and `value`.

* `federated` - Federated settings. Empty for a Static service identity. Each entry has:
  * `identity_provider_id` - The ID of the workload identity provider.
  * `identity_provider_name` - The name of the workload identity provider.
  * `token_duration` - Token validity in seconds.
  * `mapping_attribute` - Attributes used to match the workload token, each with `name` and `values`.
