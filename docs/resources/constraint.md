---
subcategory: "Application and Access Profile Management"
layout: "britive"
page_title: "britive_constraint Resource - britive"
description: |-
  Manages constraints for the Britive provider.
---

# britive_constraint Resource

This resource allows you to create and configure a constraint on the permission associated to a profile.

-> This resource is only supported for GCP, Okta and Azure Applications.

## Example Usage

```hcl
data "britive_application" "my_app" {
    name = "My Application"
}

resource "britive_profile" "new" {
    app_container_id                 = data.britive_application.my_app.id
    name                             = "My Profile"
    description                      = "My Profile Description"
    disabled            = false
    expiration_duration = "1h0m0s"
    extendable          = false
    associations {
        type  = "EnvironmentGroup"
        value = "Banking"
    }
}

resource "britive_profile_permission" "new" {
    profile_id = britive_profile.new.id
    permission_name = "BigQuery Data Owner"
    permission_type = "role"
}

resource "britive_constraint" "new" {
  profile_id = britive_profile.new.id
  permission_name = britive_profile_permission.new.permission_name
  permission_type = britive_profile_permission.new.permission_type
  constraint_type = "bigquery.datasets"
  name = "pivy-231191.dataset"
}

resource "britive_constraint" "new1" {
    profile_id      = "h59ih6p1537xxxxxxxxx"
    permission_name = "Storage Admin"
    permission_type = "role"
    constraint_type = "condition"
    title           = "Condition Constraint"
    description     = "Condition Constraint Description"
    expression      = "request.time < timestamp('2025-01-11 19:12:24')"
}
```

### Azure role assignment condition

An Azure role can have one role assignment condition. Set `condition` to the condition text; Britive checks it with Azure during `terraform plan`. `condition` is only for Azure roles: for a GCP condition use `title`, `expression` and `description`.

```hcl
resource "britive_profile_permission" "uaa" {
    profile_id      = britive_profile.new.id
    permission_name = "User Access Administrator"
    permission_type = "role"
}

resource "britive_constraint" "uaa_condition" {
    profile_id      = britive_profile.new.id
    permission_name = britive_profile_permission.uaa.permission_name
    permission_type = britive_profile_permission.uaa.permission_type
    constraint_type = "condition"
    condition       = file("${path.module}/conditions/uaa.txt")
}
```

### GCP condition

A GCP condition is set with `title`, `expression` and optional `description`. Britive checks the expression during `terraform plan`, so a syntax error is reported before anything changes. Changing any of these fields replaces the constraint: the old condition is removed and the new one added.

## Argument Reference

The following arguments are supported:

* `profile_id` - (Required, ForceNew) The identifier of the profile.

* `permission_name` - (Required, ForceNew) Name of the permission associated with the profile.

* `permission_type` - (Optional, ForceNew) The type of permission. The value is case-sensitive and must be updated by getting the same from the API response for an import (https://docs.britive.com/docs/manage-profile-permissions). Default: `"role"`.

* `constraint_type` - (Required, ForceNew) The constraint type for a given profile permission. The value is case-sensitive and must be updated by getting the same from the britive_supported_constraints data source. For `condition`, set either `condition` (Azure) or `title` and `expression` (GCP).

* `name` - (Optional, ForceNew) Name of the constraint. If `name` is set, then `title`, `expression`, and `description` cannot be set, and vice versa.

* `title` - (Optional, ForceNew) Title of the GCP condition constraint. Used only with the `condition` constraint type. Required with `expression` when `condition` is not set. A role has at most one condition.

* `expression` - (Optional, ForceNew) Expression of the GCP condition constraint, in Common Expression Language (CEL). Used only with the `condition` constraint type. Required with `title` when `condition` is not set. Britive checks the syntax during `terraform plan`; it does not check that the resources the expression names exist.

* `description` - (Optional, ForceNew) Description of the condition constraint. Used only with the `condition` constraint type.

* `condition` - (Optional) Azure role assignment condition of the permission. A role has at most one condition. Requires `constraint_type = "condition"` and cannot be set with `name`, `title`, `expression`, or `description`. Britive validates it with Azure during `terraform plan`. Changes are applied in place; adding or removing `condition` replaces the constraint. Removing the permission from the profile also removes its condition.

* `condition_version` - (Optional) Version of the Azure condition syntax. Used only with `condition`. When not set, Britive uses its default and the stored value is exported. Britive checks the value: Azure currently supports only `"2.0"`.

## Attribute Reference

In addition to the above arguments, the following attribute is exported.

* `id` - An identifier of the resource with the format `paps/{{profile_id}}/permissions/{{permission_name}}/{{permission_type}}/constraints/{{constraint_type}}/{{constraint_name or constraint_title}}`. For an Azure condition the format is `paps/{{profile_id}}/permissions/{{permission_name}}/{{permission_type}}/constraints/condition`.

## Import

You can import a Britive constraint using any of these accepted formats:

```sh
terraform import britive_constraint.new paps/{{profile_id}}/permissions/{{permission_name}}/{{permission_type}}/constraints/{{constraint_type}}/{{constraint_name or constraint_title}}
terraform import britive_constraint.new {{profile_id}}/{{permission_name}}/{{permission_type}}/{{constraint_type}}/{{constraint_name or constraint_title}}
```

An Azure condition has no name or title. Import it with either of these formats:

```sh
terraform import britive_constraint.uaa_condition "paps/{{profile_id}}/permissions/{{permission_name}}/{{permission_type}}/constraints/condition"
terraform import britive_constraint.uaa_condition "{{profile_id}}/{{permission_name}}/{{permission_type}}/condition"
```
