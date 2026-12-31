---
subcategory: "Application and Access Profile Management"
layout: "britive"
page_title: "britive_permission_label Resource - britive"
description: |-
  Manages a Britive permission label.
---

# britive_permission_label Resource

This resource manages a permission label: a tenant-wide name with a fixed set of allowed values, such as `Sensitivity` with `Tier 0`, `Tier 1` and `Tier 2`. Every application shares the same labels.

Labels are applied to application permissions in the Britive console or API, not through Terraform. [`britive_application_security_policy`](application_security_policy.md) conditions match permissions by these labels.

## Example Usage

```hcl
resource "britive_permission_label" "sensitivity" {
  name        = "Sensitivity"
  description = "Role tier"
  label_color = "#D7B23A"

  values {
    name        = "Tier 0"
    description = "Most sensitive"
  }
  values {
    name = "Tier 1"
  }
}
```

## Argument Reference

The following arguments are supported:

* `name` - (Required) The name of the permission label.
* `description` - (Optional) A description for the permission label.
* `label_color` - (Optional) The color associated with the label, specified as a hex code in the format `#RRGGBB`. For example, `#FF5733`.
* `values` - (Required) A set of permission label values. Each value block supports the following:
  * `name` - (Required) The name of the label value.
  * `description` - (Optional) A description for the label value.

## Attribute Reference

In addition to the arguments above, the following attributes are exported:

* `values.value_id` - The unique identifier for each label value.

-> A label or value that is in use by a permission or security policy cannot be removed.

## Import

You can import a permission label using any of these accepted formats:

```sh
terraform import britive_permission_label.sensitivity permission-labels/{{label_id}}
terraform import britive_permission_label.sensitivity {{label_id}}
terraform import britive_permission_label.sensitivity {{label_name}}
```
