---
subcategory: "Application and Access Profile Management"
layout: "britive"
page_title: "britive_profile_policy_members Resource - britive"
description: |-
  Manages only the members of an existing application profile policy.
---

# britive_profile_policy_members Resource

This resource manages only the members of an existing application profile policy. It does not create, change or delete the policy itself.

Use it as a delegated membership administrator: a user with the `ApplicationProfileMembershipAdminRole` role, or a custom role with the `authz.policy.members` and `apps.profile.members` actions. Such a user can change policy members but not conditions, approvals or other settings, so they cannot use `britive_profile_policy`.

~> Do not manage the same policy's members with both `britive_profile_policy` and `britive_profile_policy_members`.

~> **Admin and delegated admin conflict**: If both admins manage members of the same policy through separate Terraform configurations, each apply can overwrite the other's member list. Assign one owner for managing policy members and add `lifecycle { ignore_changes = [members, is_active] }` to the admin's resource to prevent members from being removed. Simply omitting members is not enough, as it defaults to {} and removes all members on the next apply. Include `is_active` because a policy with no members is disabled, which shows as a diff in the admin's plan.

~> Destroying this resource removes every member from the policy. A policy with no members is disabled.

## Example Usage

Members by name:

```hcl
resource "britive_profile_policy_members" "prod_admins" {
  profile_id = "abcd1234efgh5678ijkl"
  policy_id  = "0f1e2d3c-4b5a-6978-8796-a5b4c3d2e1f0"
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
resource "britive_profile_policy_members" "prod_admins" {
  application_name = "AWS Production"
  profile_name     = "Admin"
  policy_name      = "On-call engineers"
  members = jsonencode({
    users = [{ name = "alice" }]
  })
}
```

Members by ID:

```hcl
data "britive_user" "carol" {
  name = "carol"
}

resource "britive_profile_policy_members" "prod_admins" {
  profile_id = "abcd1234efgh5678ijkl"
  policy_id  = "0f1e2d3c-4b5a-6978-8796-a5b4c3d2e1f0"
  members = jsonencode({
    users             = [{ id = data.britive_user.carol.id }]
    serviceIdentities = [{ id = "5yu6hj7kl8mn9op0qr1s" }]
  })
}
```

## Argument Reference

The following arguments are supported:

* `profile_id` - (Optional, ForceNew) The ID of the application profile that holds the policy. Set either `profile_id` or `profile_name`.

* `profile_name` - (Optional) The name of the application profile that holds the policy. Set either `profile_id` or `profile_name`. Profile names are unique only within an application, so `profile_name` needs `application_id` or `application_name`.

* `application_id` - (Optional) The ID of the application that holds the profile. Use only with `profile_name`. Conflicts with `application_name`.

* `application_name` - (Optional) The name of the application that holds the profile. Use only with `profile_name`. Conflicts with `application_id`.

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
terraform import britive_profile_policy_members.prod_admins {{profile_id}}/{{policy_id}}
```
