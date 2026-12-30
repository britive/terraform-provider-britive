---
subcategory: "Resource Manager"
layout: "britive"
page_title: "britive_resource_manager_profile_policy_members Resource - britive"
description: |-
  Manages only the members of an existing resource manager profile policy.
---

# britive_resource_manager_profile_policy_members Resource

This resource manages only the members of an existing resource manager profile policy.

Use it as a delegated membership administrator: a user with the `ResourceProfileMembershipAdminRole` role. Such a user can change policy members but not conditions, approvals or other settings, so they cannot use `britive_resource_manager_profile_policy`.

~> Do not manage the same policy's members using both `britive_resource_manager_profile_policy` and `britive_resource_manager_profile_policy_members`.

~> **Admin and delegated admin conflict**: If both admins manage members of the same policy through separate Terraform configurations, each apply can overwrite the other's member list. Assign one owner for managing policy members and add `lifecycle { ignore_changes = [members, is_active] }` to the admin's resource to prevent members from being removed. Simply omitting members is not enough, as it defaults to {} and removes all members on the next apply. Include `is_active` because a policy with no members is disabled, which shows as a diff in the admin's plan.

~> Destroying this resource removes every member from the policy. A policy with no members is disabled.

## Example Usage

Members by name:

```hcl
resource "britive_resource_manager_profile_policy_members" "db_access" {
  profile_id = "mnop9876qrst5432uvwx"
  policy_id  = "1a2b3c4d-5e6f-7081-92a3-b4c5d6e7f809"
  members = jsonencode({
    users = [
      { name = "alice" },
      { name = "bob" },
    ]
    tags = [
      { name = "ops-team" },
    ]
  })
}
```

Profile and policy by name:

```hcl
resource "britive_resource_manager_profile_policy_members" "db_access" {
  profile_name = "Database access"
  policy_name  = "DBA team"
  members = jsonencode({
    users = [{ name = "alice" }]
  })
}
```

Members by ID:

```hcl
data "britive_service_identity" "ci" {
  name = "ci-runner"
}

resource "britive_resource_manager_profile_policy_members" "db_access" {
  profile_id = "mnop9876qrst5432uvwx"
  policy_id  = "1a2b3c4d-5e6f-7081-92a3-b4c5d6e7f809"
  members = jsonencode({
    users             = [{ id = "8ab7cd6ef5gh4ij3kl2m" }]
    serviceIdentities = [{ id = data.britive_service_identity.ci.id }]
  })
}
```

## Argument Reference

The following arguments are supported:

* `profile_id` - (Optional, ForceNew) The ID of the resource manager profile that holds the policy. Set either `profile_id` or `profile_name`.

* `profile_name` - (Optional) The name of the resource manager profile that holds the policy. Set either `profile_id` or `profile_name`.

* `policy_id` - (Optional, ForceNew) The ID of an existing policy on that profile. Set either `policy_id` or `policy_name`.

* `policy_name` - (Optional) The name of an existing policy on that profile. Set either `policy_id` or `policy_name`.

* `members` - (Required) The full member list of the policy, as a JSON string. It replaces every existing member. Set at least one member. Supported lists:
  * `users` - Users, by username (`name`) or user ID (`id`).
  * `tags` - Tags, by name or ID.
  * `serviceIdentities` - Service identities, by name or ID.
  * `aiIdentities` - AI identities, by name or ID.

  Each member is `{ name = "..." }` or `{ id = "..." }`, not both. Write every member by name, or every member by ID. Britive does not accept a mix of the ID and name, so the provider rejects a mix at plan time.

## Attribute Reference

In addition to the above arguments, the following attributes are exported.

* `id` - An identifier for the resource, in the format `{{profile_id}}/{{policy_id}}`.

* `profile_id` - The ID of the profile, also when the profile is set by name.

* `policy_id` - The ID of the policy, also when the policy is set by name.

## Import

You can import the members of a policy using this format:

```SH
terraform import britive_resource_manager_profile_policy_members.db_access {{profile_id}}/{{policy_id}}
```
