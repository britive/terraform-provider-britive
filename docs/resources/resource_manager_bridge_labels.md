---
subcategory: "Resource Manager"
layout: "britive"
page_title: "britive_resource_manager_bridge_labels Resource - britive"
description: |-
  Manages all labels of a Bridge for the Britive provider.
---

# britive_resource_manager_bridge_labels Resource

The `britive_resource_manager_bridge_labels` resource manages all labels of a Bridge
in one resource. Each label key is one `resource_labels` block.

~> **Important:** A Bridge must have only one `britive_resource_manager_bridge_labels`
resource. Put all of the Bridge's labels in that one resource as separate `resource_labels` blocks. If two of these resources point to the same Bridge, each one removes the other's labels on every apply, and the plan never settles. The provider does not detect this.

~> **Important:** Each `label_key` must be an existing resource label, and each value must be one of that label's values. Otherwise Britive rejects the label with error.

## Example Usage

```hcl
resource "britive_resource_manager_bridge" "east" {
  name   = "bridge-east"
  tokens = { default = { status = "ACTIVE" } }
}

# The resource label and its values must exist before they can be assigned to a Bridge.
resource "britive_resource_manager_resource_label" "team" {
  name = "Team"

  values {
    name = "Platform"
  }
  values {
    name = "Security"
  }
}

resource "britive_resource_manager_bridge_labels" "east" {
  bridge_id = britive_resource_manager_bridge.east.bridge_id

  # Referencing the resource label makes Terraform create it first.
  resource_labels {
    label_key = britive_resource_manager_resource_label.team.name
    values    = ["Platform"]
  }
}
```

## Argument Reference

* `bridge_id` - (Required) The ID of the Bridge. Accepts the `bridge_id` or the `id` (`resource-manager/bridges/{bridge_id}`)
* `resource_labels` - (Required) The labels assigned to the Bridge. At least one block is required. Each block supports:
  * `label_key` - (Required) The label key: the name of an existing resource label. Only letters, numbers, `_` and `-`. Each `label_key` can appear in only one block.
  * `values` - (Required) The label values: values of that resource label. Can be empty (`[]`).

To remove all labels from the Bridge, remove this resource.

## Attribute Reference

In addition to the arguments above, the following attributes are exported:

* `id` - The identifier of the Bridge's labels, in the form `resource-manager/bridges/{bridge_id}/labels`.

## Import

The labels of a Bridge can be imported using the Bridge ID or the full ID. Every label on the Bridge
is imported:

```sh
terraform import britive_resource_manager_bridge_labels.east {bridge_id}
terraform import britive_resource_manager_bridge_labels.east resource-manager/bridges/{bridge_id}/labels
```
