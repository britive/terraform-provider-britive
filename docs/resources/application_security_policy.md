---
subcategory: "Application and Access Profile Management"
layout: "britive"
page_title: "britive_application_security_policy Resource - britive"
description: |-
  Manages a label-based security policy on a Britive application.
---

# britive_application_security_policy Resource

This resource manages a security policy on an application. A security policy has a condition on [permission labels](permission_label.md) and a set of controls. At checkout, every profile of the application that contains a permission matching the condition gets the policy's controls. This applies to existing profiles and to profiles created later.

The application must have `permission_label_policies_enabled = true` on [`britive_application`](application.md).

## Example Usage

```hcl
resource "britive_application" "azure" {
  application_type                  = "Azure"
  permission_label_policies_enabled = true
  # properties ...
}

resource "britive_permission_label" "sensitivity" {
  name = "Sensitivity"
  values {
    name = "Tier 0"
  }
}

resource "britive_application_security_policy" "tier0" {
  application_id = britive_application.azure.id
  policy_name    = "Tier 0 controls"
  description    = "Step-up and 1 hour max for Tier 0 roles"

  condition {
    label  = britive_permission_label.sensitivity.name
    values = ["Tier 0"]
  }

  controls = jsonencode({
    ipAddress = "164.128.1.3, 10.0.0.0/24"
    timeOfAccess = {
      daysSchedule = {
        fromTime = "05:00:00"
        toTime   = "23:00:00"
        timezone = "Etc/GMT+12"
        days     = ["MONDAY", "TUESDAY", "WEDNESDAY", "THURSDAY", "FRIDAY"]
      }
    }
    stepUpCondition = {
      factor       = "TOTP"
      alwaysPrompt = false
    }
    profileTimeoutMinutes = 60
  })
}
```

A one-off window uses `dateSchedule`. `timeOfAccess` may hold `daysSchedule`, `dateSchedule` or both:

```hcl
  controls = jsonencode({
    timeOfAccess = {
      dateSchedule = {
        fromDate = "2027-01-02 03:30:00"
        toDate   = "2027-01-05 23:30:00"
        timezone = "Etc/GMT+12"
      }
    }
  })
```

A draft policy needs no controls:

```hcl
resource "britive_application_security_policy" "draft" {
  application_id = britive_application.azure.id
  policy_name    = "Tier 1 draft"
  status         = "Draft"

  condition {
    label  = britive_permission_label.sensitivity.name
    values = ["Tier 1"]
  }
}
```

## Argument Reference

The following arguments are supported:

* `application_id` - (Required, ForceNew) The identifier of the application.

* `policy_name` - (Required) The name of the security policy.

* `description` - (Optional) A description of the security policy.

* `status` - (Optional) The status of the security policy. Supported values are `Enabled`, `Disabled` and `Draft`. Default: `"Enabled"`. An `Enabled` policy needs at least one control.

* `condition` - (Required) One or more blocks of permission label conditions. Each block supports:
  * `label` - (Required) The permission label name.
  * `values` - (Required) The list of label values to match.

* `controls` - (Optional) Set of controls applied to this policy. This is a JSON formatted string.
  * The `controls` block can include:
    * `ipAddress` - Comma separated IP addresses in CIDR or dotted decimal format.
    * `timeOfAccess` - Can be scheduled based on date, days or both.
      * `dateSchedule` - Should contain `fromDate`, `toDate` in format "YYYY-MM-DD HH:MM:SS" and `timezone` as a string from https://en.wikipedia.org/wiki/List_of_tz_database_time_zones.
      * `daysSchedule` - Should contain `fromTime`, `toTime` in format "HH:MM:SS", `timezone` as a string from https://en.wikipedia.org/wiki/List_of_tz_database_time_zones and `days` as a list of strings.
    * `stepUpCondition` - Should contain `factor` (only `TOTP` is supported) and `alwaysPrompt` boolean.
    * `profileTimeoutMinutes` - Maximum checkout duration in minutes. Minimum `15`.

## Attribute Reference

In addition to the above arguments, the following attributes are exported.

* `id` - The resource ID, in the format `apps/{application_id}/security-policies/{policy_id}`.
* `policy_id` - The Britive ID of the security policy.

## Import

You can import a security policy by ID or by name:

```sh
terraform import britive_application_security_policy.tier0 apps/{{application_id}}/security-policies/{{policy_id}}
terraform import britive_application_security_policy.tier0 apps/{{application_id}}/security-policies/{{policy_name}}
```
