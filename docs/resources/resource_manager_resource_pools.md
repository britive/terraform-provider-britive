---
subcategory: "Resource Manager"
layout: "britive"
page_title: "britive_resource_manager_resource_pools Resource - britive"
description: |-
  Attaches broker pools or Bridges to a Resource Manager resource.
---

# britive_resource_manager_resource_pools Resource

The `britive_resource_manager_resource_pools` resource attaches broker pools or Bridges to a Resource Manager resource. In the Britive UI these are on the resource's **Pools** tab.

A resource uses either broker pools or Bridges, never both: set exactly one of `broker_pools` or `bridges`. Use only one of these resources per Resource Manager resource, and don't use it together with the deprecated [`britive_resource_manager_resource_broker_pools`](resource_manager_broker_pools.md) on the same resource.

## Example Usage

### Broker pools

```hcl
resource "britive_resource_manager_resource_pools" "example" {
  resource_id  = britive_resource_manager_resource.example.id
  broker_pools = [
    britive_resource_manager_broker_pool.east.name,
    "pool-west-2",
  ]
}
```

### Bridges

```hcl
resource "britive_resource_manager_resource_pools" "example" {
  resource_id = britive_resource_manager_resource.example.id
  bridges     = [
    britive_resource_manager_bridge.east.bridge_id,
    britive_resource_manager_bridge.west.bridge_id,
  ]
}
```

To move a resource from broker pools to Bridges, replace `broker_pools` with `bridges` in the same block. Terraform updates it in place: Britive swaps them in one step.

## Argument Reference

The following arguments are supported:

* `resource_id` - (Required, ForceNew) The ID of the Resource Manager resource.
* `broker_pools` - (Optional) Set of broker pools to attach to the resource, by name or ID. Conflicts with `bridges`.
* `bridges` - (Optional) Set of Bridges to attach to the resource. Each value can be the Bridge ID, the Bridge resource's `id` (`resource-manager/bridges/{bridge_id}`) or the Bridge name; the state keeps the form you wrote. Conflicts with `broker_pools`.

Exactly one of `broker_pools` or `bridges` must be set, with at least one value. To attach nothing, remove the resource. Every value is checked before anything is saved: a Bridge in `broker_pools`, a broker pool in `bridges`, or a name that does not exist fails the apply with an error.

Changes made outside Terraform, such as another broker pool or Bridge added in the UI, show up in the next plan and are undone by the next apply.

## Attribute Reference

In addition to the above arguments, the following attribute is exported:

* `id` - An identifier of the resource with format `resources/{resource_id}/pools`.

## Import

Import uses the resource name, and fills whichever of `broker_pools` or `bridges` is attached:

```sh
terraform import britive_resource_manager_resource_pools.example resources/{resource_name}/pools
terraform import britive_resource_manager_resource_pools.example resources/example-resource/pools
```
