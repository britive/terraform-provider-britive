---
subcategory: "Resource Manager"
layout: "britive"
page_title: "britive_resource_manager_resource_broker_pools Resource - britive"
description: |-
  Manages resource broker pools for the Britive provider. Deprecated: use britive_resource_manager_resource_pools.
---

# britive_resource_manager_resource_broker_pools Resource

~> **Deprecated:** This resource will be removed in a future version. Use [`britive_resource_manager_resource_pools`](resource_manager_resource_pools.md) instead: it attaches broker pools or Bridges. See [Moving from britive_resource_manager_resource_broker_pools](resource_manager_resource_pools.md#moving-from-britive_resource_manager_resource_broker_pools) to switch without detaching anything.

The `britive_resource_manager_resource_broker_pools` resource allows you to associate broker pools with a server access resource in Britive. It does not attach Bridges: a Bridge in `broker_pools` fails the apply with an error.

## Example Usage

```hcl
resource "britive_resource_manager_resource_broker_pools" "example" {
    resource_id  = "aius3dsadv8c02xi8j4"
    broker_pools = [
        "pool-east-1",
        "pool-west-2"
    ]
}
```

## Argument Reference

The following arguments are supported:

* `resource_id` - (Required, ForceNew) The ID of the server access resource to associate broker pools with.
* `broker_pools` - (Required) Set of broker pool names to be associated with the resource. Changing it updates the resource in place.

## Attribute Reference

In addition to the above arguments, the following attribute is exported:

* `id` - An identifier of the resource with format `resources/{resource_id}/broker-pools`.

## Import

Broker pool associations can be imported using the resource name:

```sh
terraform import britive_resource_manager_resource_broker_pools.example resources/{resource_name}/broker-pools
terraform import britive_resource_manager_resource_broker_pools.example resources/example-resource/broker-pools
```
