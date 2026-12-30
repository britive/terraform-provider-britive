---
subcategory: "Application and Access Profile Management"
layout: "britive"
page_title: "britive_application_security_policy_prioritization Resource - britive"
description: |-
  Manages the priority order of the security policies of a Britive application.
---

# britive_application_security_policy_prioritization Resource

This resource turns security policy prioritization on for an application and sets the priority of its [security policies](application_security_policy.md). With prioritization on, only the highest-priority matching security policy applies at checkout.

## Example Usage

```hcl
resource "britive_application_security_policy_prioritization" "azure" {
  application_id = britive_application.azure.id

  policy_priority {
    id       = britive_application_security_policy.tier0.policy_id
    priority = 0
  }
  policy_priority {
    id       = britive_application_security_policy.prod.policy_id
    priority = 1
  }
}
```

## Argument Reference

The following arguments are supported:

* `application_id` - (Required, ForceNew) The identifier of the application.
* `policy_priority_enabled` - (Optional) Enable policy ordering. Must be `true`. Default: `true`.
* `policy_priority` - (Optional) The policy priority
    * `id` - (Required) The identity of the security policy (`policy_id` of `britive_application_security_policy`).
    * `priority` - (Required) The priority order (integer), where 0 is the highest priority.

## Attribute Reference

In addition to the above arguments, the following attribute is exported.

* `id` - The identity of the Britive security policy priority.

-> When this resource is created, Terraform will automatically **enable policy prioritization** for the application and prioritize policies accordingly. Conversely, when the resource is deleted, Terraform will **disable policy prioritization** for that application. Policies not listed keep their relative order after the listed ones.

## Import

You can import the prioritization using any of these accepted formats:

```sh
terraform import britive_application_security_policy_prioritization.azure apps/{{application_id}}/security-policies/priority
terraform import britive_application_security_policy_prioritization.azure {{application_id}}
```

-> During import, every security policy of the application and its current priority is read into the Terraform state.
