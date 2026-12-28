## 3.0.8

FEATURES:
* **New Resource:** `britive_resource_manager_bridge` : Create, update, and manage Bridges and their tokens (`ACTIVE`/`INACTIVE`). Token values are never stored in state.
* **New Resource:** `britive_resource_manager_bridge_labels` : Manage the resource labels of a Bridge, which decide which resources use it.
* **New Ephemeral Resource:** `britive_resource_manager_bridge_token` : Read a Bridge token's value without storing it in state. Requires Terraform 1.10 or later.
* **New Resource:** `britive_resource_manager_resource_pools` : Attach broker pools or Bridges to a Resource Manager resource. Set exactly one of `broker_pools` or `bridges`: Britive does not allow both on one resource. Bridges can be given by Bridge ID, Bridge resource `id` or name. Changing either list, or moving from broker pools to Bridges, updates in place.

ENHANCEMENTS:
* **Resource:** `britive_resource_manager_resource_broker_pools` : Changing `broker_pools` now updates the resource in place instead of replacing it.

BUG FIXES:
* `britive_resource_manager_resource_broker_pools`: A Bridge put in `broker_pools` now fails before anything is saved, with an error that says to use `britive_resource_manager_resource_pools`, instead of "Provider produced inconsistent result after apply". Unknown broker pool names fail the same way.
* `britive_resource_manager_resource`: A resource deleted outside Terraform is now created again by the next apply, instead of failing the plan with `E1004: Resource does not exist.` Importing a resource name that does not exist now fails with "Resource Not Found".
* `britive_resource_manager_resource_broker_pools`: Destroying it no longer fails when the resource was already deleted outside Terraform.

DEPRECATIONS:
* **Resource:** `britive_resource_manager_resource_broker_pools` is deprecated and will be removed in a future version. Use `britive_resource_manager_resource_pools` instead. To switch without detaching anything, use a `removed` block with `destroy = false` and an `import` block, as shown in the `britive_resource_manager_resource_pools` documentation.

## 3.0.7

FEATURES:
* **New Resource:** `britive_service_identity` : Create, update, and manage Federated service identities, which sign in with a token from a workload identity provider: federated settings, owners, On Behalf Of users and tags, custom attributes and status. Static service identities (Britive API token) are not supported: a `federated` block is required, and a Static identity cannot be imported.
* **New Data Source:** `data.britive_service_identity` : Look up a Federated service identity by name or ID. Static service identities are not supported.
* **New Data Source:** `data.britive_workload_identity_provider` : Look up a workload identity provider by name, for the `federated` block of `britive_service_identity`.

BUG FIXES:
* `britive_resource_manager_broker_pool_token`: Reads the token value with the single-token API call. After a Britive API change, the token list no longer returns token values, so 3.0.6 returned an empty `token_value`. An empty value now fails with a clear error.

NOTES:
* Upgrade from 3.0.6 if you use the `britive_resource_manager_broker_pool_token` ephemeral resource. Version 3.0.6 reads the token value from the broker pool token list. Britive has removed token values from that list, and since that change 3.0.6 returns an empty `token_value` without an error, so brokers that receive it fail to join the pool. Version 3.0.7 reads the token by name instead. To keep 3.0.6 out of your configuration, use a version constraint such as `version = ">= 3.0.7"` or `version = "~> 3.0, != 3.0.6"`. The other resources and data sources in 3.0.6 are not affected.

## 3.0.6

FEATURES:
* **New Resource:** `britive_resource_manager_broker_pool` : Create, update, and manage resource manager broker pools and their tokens (`ACTIVE`/`INACTIVE`). Token values are never stored in state.
* **New Resource:** `britive_resource_manager_broker_pool_labels` : Manage the resource labels of a broker pool.
* **New Ephemeral Resource:** `britive_resource_manager_broker_pool_token` : Read a broker pool token's value without storing it in state. Requires Terraform 1.10 or later. **Use 3.0.7 or later:** in 3.0.6 this resource returns an empty `token_value` after a Britive API change (see 3.0.7).
* **New Data Source:** `data.britive_resource_manager_broker_pool` : Look up a broker pool by name, with its settings, brokers, resources and tokens.
* **New Data Source:** `data.britive_saml_metadata` : Get the tenant's SAML metadata XML and certificates, for example to onboard AWS with `aws_iam_saml_provider`.

ENHANCEMENTS:
* **Resource:** `britive_resource_manager_resource_type_permission` : Added a `variable_defaults` block to set default values for permission variables. Defaults set in the Britive UI but not in the configuration are removed on the next apply.
* **Resource:** `britive_resource_manager_profile_permission` : Variables can now be left out of `variables` to use their default values. Added a read-only `effective_variables` attribute showing the value used for each variable.

BUG FIXES:
* `britive_resource_manager_profile_permission`: Removed the `missing required variables for permission` error, and removing the last `variables` block now clears the variables.
* `britive_resource_manager_resource_type_permission`: An imported permission is no longer replaced on the next apply.

## 3.0.5

ENHANCEMENTS:
* **New Resource:** `britive_external_tag` : Create and manage external tags, i.e. tags on a non-default identity provider that the identity provider connects through SCIM. Terraform creates the placeholder (full lifecycle, including members via `britive_tag_member`) and, once connected, keeps managing `requestable`, `attributes` and, where the identity provider allows it, `description`. Changes the API reserves for the identity provider (`name`, status, members, delete) are refused at plan time with the reason; destroying a connected tag removes it from state with a warning instead of failing. A name that already exists on the provider (the identity-provider-first case) is refused at plan time with import guidance. Import by id or by unique name, including with `import` blocks.
* **Resource:** `britive_tag_member` : Members can be added to an external tag while it is an unconnected placeholder. Adding a member to a connected external tag is refused at plan time with the reason (the API's `UT-0004`). A member added to a placeholder is replaced by the identity provider's group membership when the tag is connected; the next refresh reports it with a warning and the resource must be removed from the configuration.
* **Data Source:** `data.britive_tag` : Added `identity_provider_id` to scope a `name` lookup to one identity provider, and new computed attributes `identity_provider_id`, `description`, `disabled`, `requestable`, `external`, `external_id` and `attributes`.

BUG FIXES:
* `data.britive_tag`: A `name` that matches tags on several identity providers now fails with the list of candidates instead of silently returning the first match. Set `identity_provider_id` or use `tag_id` to disambiguate.
* `britive_tag`: The error for a non-default `identity_provider_id` now names the provider and points to `britive_external_tag`. Import of a tag on a non-default provider is refused with the same guidance.

## 3.0.4

ENHANCEMENTS:
* **New Resource:** `britive_application_scan_schedule` : Create, update, and manage scheduled scans (`Hourly`/`Daily`/`Weekly`/`Monthly`) for an application, with optional environment/environment-group scoping via an `associations` block.
* **Resource:** `britive_application` : Added a `scan_enabled` argument to enable or disable all scheduled scans for the application.

BUG FIXES:
* `britive_resource_manager_resource_type_schedule_scan`, `britive_resource_manager_resource_type_rotation_template`: Fixed a "Value Conversion Error" (`Received unknown value, however the target type cannot handle unknown values`) that could crash `terraform validate`/`terraform plan` when `resource_labels`/`variables` was driven by a `for_each`/`count` `dynamic` block referencing `each.value`/`count.index` on the resource itself - the same class of issue fixed for other resources in 3.0.1.
* `britive_resource_manager_resource_type_permission`: Fixed a non-atomic `Create` that could leave an orphaned permission on the backend if a later step (file/code upload, finalizing update) failed after the permission was already created - requiring manual backend cleanup and blocking both re-apply (duplicate name) and the parent resource type's destroy. The permission's ID is now persisted to state immediately after creation, and error messages now include the resource's name/ID.
* `britive_resource_manager_resource_type_permission`: Fixed the `checkin_time_limit`/`checkout_time_limit` descriptions, which documented the unit as minutes when the API has always used seconds; no value conversion was happening, so existing configs are unaffected - only the documented unit was wrong.

## 3.0.3

ENHANCEMENTS:
* **New Resource:** `britive_resource_manager_resource_type_rotation_template` : Create, update, and manage rotation templates for a resource manager resource type, with `Local`, `InlineFile`, and `FilePath` script modes.
* **New Resource:** `britive_resource_manager_resource_type_scan_settings` : Create, update, and manage a resource manager resource type's scan settings (singleton per resource type), with the same `Local`/`InlineFile`/`FilePath` script modes.
* **New Resource:** `britive_resource_manager_resource_type_schedule_scan` : Create, update, and manage scheduled scans (`Daily`/`Weekly`/`Monthly`) for a resource manager resource type, with optional resource-label filtering.
* **Resource:** `britive_resource_manager_resource_type` : Added `scan_enabled` and `rotation_enabled` arguments to enable or disable scheduled scanning and rotation for the resource type; added a `task_service_id` computed attribute used internally by `britive_resource_manager_resource_type_schedule_scan`. Both arguments are unmanaged when omitted from config, so upgrading does not affect existing resource types.

BUG FIXES:
* `britive_resource_manager_resource_label`: Fixed a "Provider produced invalid plan" error on `values[].description` for labels migrated from v2.x state, where a value's description could refresh as empty/null even though config had always specified one.
* `britive_resource_manager_resource_label`: Fixed a "Provider produced inconsistent result after apply" error on `values[].updated_by`/`updated_on` when a value's position in state didn't match its position in config (a pure reorder wasn't recognized as a modification, even though the API re-stamps these fields on every write).
* `britive_resource_manager_resource_label`: Removed an internal reorder step that tried to match `values` to state's stored order to avoid a cosmetic diff; it was incompatible with `values` being a positional list and could itself produce an invalid plan. A one-time reordering diff may now appear on the first apply after upgrading if the backend's stored order differs from config's authored order - this is expected, harmless, and self-resolves after that apply.

## 3.0.2

ENHANCEMENTS:
* **Resource:** `britive_application` : Added support for `Kubernetes` as a new `application_type`, including `entity_root_environment_group_id` support so `britive_entity_group` and `britive_entity_environment` can be used to manage Kubernetes environment groups and environments.

BUG FIXES:
* `britive_profile`: Fixed a "Provider produced inconsistent result after apply" error on `app_name` when updating a profile migrated from v2.x state.
* `britive_constraint`: Fixed a spurious destroy-and-recreate of constraints migrated from v2.x state, caused by `name`/`title`/`expression`/`description` being re-materialized as `""` instead of staying `null`.
* `britive_profile_policy_prioritization`, `britive_resource_manager_profile_policy_prioritization`: Fixed a "Provider produced inconsistent result after apply" error on `policy_priority` caused by multiple resources for the same profile reordering the profile's whole policy list in parallel; writes for a given profile now run one at a time.
* `britive_resource_manager_response_template`: Fixed a "Provider produced inconsistent result after apply" error on `template_id` when updating a template whose state predates 3.0.0's `template_id` population fix.

## 3.0.1

BUG FIXES:
* `britive_profile`, `britive_tag_owner`, `britive_resource_manager_resource_type_permission`, `britive_resource_manager_profile_permission`, `britive_resource_manager_resource_label`: Fixed a "Value Conversion Error" (`Received unknown value, however the target type cannot handle unknown values`) that could crash `terraform validate`/`terraform plan`/`terraform apply` when a Set/List-typed block or argument (`associations`, `tag_associations`, `user`, `tag`, `response_templates`, `variables`, `values`) was driven by a `for_each`/`count` `dynamic` block referencing `each.value`/`count.index`, or by an attribute of another resource that is only known after apply.
* `britive_resource_manager_resource`, `britive_profile`, `britive_resource_manager_resource_label`, `britive_tag_member`: Restored `terraform import` ID formats that were dropped in the 3.0.0 Plugin Framework migration and are still documented from v2.3.6:
  * `britive_resource_manager_resource`: accepts `resources/{name}` and a bare `{name}`/`{id}` (falls back from an ID lookup to a name lookup) in addition to `resource-manager/resources/{id}`.
  * `britive_profile`: accepts `apps/app-container-id/{app_container_id}/paps/{profile_name}` and `app-container-id/{app_container_id}/{profile_name}`, which skip the application-name lookup entirely, in addition to the `apps/{app_name}/paps/{profile_name}` and `{app_name}/{profile_name}` formats.
  * `britive_resource_manager_resource_label`: accepts `resource-manager/resource-labels/{id}` in addition to `resource-manager/labels/{id}`.
  * `britive_tag_member`: accepts `tag-name/{tag_name}/username/{username}` in addition to `tags/{tag_name}/users/{username}` and `{tag_name}/{username}`.
* `britive_resource_manager_resource`: Fixed a "Value Conversion Error" (`MISSING TYPE`) on `terraform import` when the imported resource had no `parameter_values`, or no `resource_labels` besides the internal `Resource-Type` label.

## 3.0.0

BREAKING CHANGES:
* Provider migrated from Terraform Plugin SDK v2 to Terraform Plugin Framework (Protocol v6). This is a major internal rewrite with no changes to the HCL resource/data source schemas. Existing Terraform state is compatible; however, the provider binary now requires Terraform >= 1.0 and uses protocol version 6.

ENHANCEMENTS:
* All 28 resources and 10 data sources fully rewritten using the Terraform Plugin Framework for improved type safety, plan modifiers, and validator support.
* `britive_resource_manager_profile_permission`: Added `prompt_at_checkout` argument to a permission's `variables`, so a variable's value can be supplied by the user at checkout time instead of being configured in Terraform.
* `britive_resource_manager_resource_type_permission`: Added support for declaring a password-type permission variable by suffixing its name with `:password` in `variables` (e.g. `variables = ["test1", "test2:password"]`); `britive_resource_manager_profile_permission` then references it by its base name and exposes the resolved type via the variable's `type` attribute.
* `britive_permission`: Added `permission_scopes` argument to restrict a permission to one or more application types (e.g. `AWS`, `Azure`, `GCP`). Only valid when `consumer` is `apps` and `resources` is `["*"]`.

BUG FIXES:
* `britive_resource_manager_response_template`: Fixed `template_id` never being populated in state (it was declared in the schema but not set on read since v2.3.x); this will appear as a one-time value population on the first plan/refresh after upgrading.

## 2.3.6

DEPRECATIONS:
* **Resource:** `britive_application` : The `scanOrganization` and `scanProjectsOnly` properties are no longer supported for `GCP WIF` applications and must be removed from the `properties` block in existing configurations. These properties remain supported for the standard `GCP` application type.

## 2.3.5

ENHANCEMENTS:
* **Resource:** `britive_application` : Added support for `Azure WIF` and `Oracle WIF`, enabling Workload Identity Federation app management for Azure and Oracle Cloud environments.
* **Resource:** `britive_resource_manager_profile` : Added `exclusive_checkout` argument to control exclusive checkout behavior for resource manager profiles.

## 2.3.4

ENHANCEMENTS:
* **Resource/Data Source:** `britive_application`, `britive_profile`, `britive_profile_policy`, `britive_profile_permission`, `britive_profile_session_attribute`, `britive_entity_group`, `britive_entity_environment` : Application API calls now use `?view=minimized` for smaller response payloads. Environment and root group data is now fetched from the main application response, eliminating separate calls to the `/root-environment-group` endpoint.
* **Provider:** Added client-side handling for API rate limiting (HTTP 429): retry with backoff, honoring `Retry-After`, configurable via `max_retries` / `retry_wait_min` / `retry_wait_max`. Dormant until rate limiting is enabled server-side by Britive; no behavioral change on upgrade.

## 2.3.3

ENHANCEMENTS:
* **Resource:** `britive_profile` : Added `tag_associations` argument to associate tag-based scope filters with a profile. At least one of `associations` or `tag_associations` must be specified (previously `associations` was required).
* **Resource:** `britive_profile_policy` : Added `tag_associations` argument to associate tag-based scope filters with a profile policy.
* **Resource:** `britive_application` : Added support for `Britive` as a new `application_type`.

## 2.3.2

FEATURES:
* **New Data Source:** `britive_user_attribute` : Look up a Britive user attribute by name or attribute schema ID

ENHANCEMENTS:
* `britive_application` data source now supports lookup by either `name` or `app_container_id`
* `britive_profile_policy` adds optional `app_container_id` to avoid profile->application lookup calls
* `britive_tag_member` adds optional `user_id` to avoid username->user_id lookup calls
* `britive_profile_session_attribute` adds optional `attribute_schema_id` to avoid attribute-name lookup calls for identity attributes
* Added ID-first import formats for `britive_profile`, `britive_profile_permission`, and `britive_tag_member`

DEPRECATIONS:
* Name-based fallback lookups remain supported for backward compatibility but now emit warnings encouraging ID-first configuration
  * `britive_profile_policy`: fallback from `profile_id` to resolve `app_container_id`
  * `britive_tag_member`: fallback from `username` to resolve `user_id`
  * `britive_profile_session_attribute`: fallback from `attribute_name` to resolve `attribute_schema_id`
  * Legacy name-based import formats are still accepted where documented

## 2.3.1

ENHANCEMENTS:
* **Resource:** `britive_tag` : Added `requestable` argument to control whether the tag is requestable
* **Resource:** `britive_tag` : Added `attributes` argument to associate one or more name/value attribute pairs with a tag, with support for multi-valued attributes

## 2.3.0

FEATURES:
* **New Resource:** `britive_tag_owner` : Create, update, and manage owners (users and tags) of a Britive tag
* **New Data Source:** `britive_tag` : Look up a Britive tag by name or id
* **New Data Source:** `britive_user` : Look up a Britive user by name or id

## 2.2.9

FEATURES:
* **New Resource:** `britive_resource_manager_profile_policy_prioritization`: Create, update, and manage resource manager profile policy prioritization.

ENHANCEMENTS:
* `britive_resource_manager_profile`: Support for configuring session extensions, including the fields `extendable`, `extension_duration`, `extension_limit` and `notification_prior_to_expiration`.

## 2.2.8

ENHANCEMENTS:
* `britive_resource_manager_resource_type`: Extended support for creating and managing dynamic resource types.

BUG FIXES:
* `britive_resource_manager_resource_type`: Fixed issues with resource type imports.

## 2.2.7

ENHANCEMENTS:
* `britive_application`: Support extended to create and manage applications of type GCP WIF.

## 2.2.3

FEATURES:
* **New Resource:** `britive_profile_policy_prioritization`: Create, update, and manage profile policy prioritization.

## 2.2.2

ENHANCEMENTS:
* Documentation restructure.

## 2.2.0

FEATURES:
* **New Resource:** `britive_resource_manager_response_template`: Create, update, and manage resource manager response templates.
* **New Resource:** `britive_resource_manager_resource_type`: Create, update, and manage resource manager resource types.
* **New Resource:** `britive_resource_manager_resource_type_permission`: Create, update, and manage resource manager resource type permissions.
* **New Resource:** `britive_resource_manager_resource_label`: Create, update, and manage resource manager resource labels.
* **New Resource:** `britive_resource_manager_resource`: Create, update, and manage resource manager resources.
* **New Resource:** `britive_resource_manager_resource_policy`: Create, update, and manage resource manager resource policies.
* **New Resource:** `britive_resource_manager_profile`: Create, update, and manage resource manager profiles.
* **New Resource:** `britive_resource_manager_profile_permission`: Create, update, and manage resource manager profile permissions.
* **New Resource:** `britive_resource_manager_profile_policy`: Create, update, and manage resource manager profile policies.
* **New Resource:** `britive_resource_manager_resource_broker_pools`: Create, update, and manage resource manager broker pools.
* **New Data Source:** `britive_escalation_policy`: Retrieve information about a specific escalation policy required for configuring IM settings.
* **New Data Source:** `britive_resource_manager_profile_permissions`: Retrieve the permissions available for a specific profile.

ENHANCEMENTS:
* `britive_advanced_settings`: Support for IM settings. Allowing configuration of advanced settings for `RESOURCE_MANAGER_PROFILE` and `RESOURCE_MANAGER_PROFILE_POLICY`.
* `britive_connection` (data source): Support to fetch IM settings.
* `britive_all_connections` (data source): Support to fetch IM settings.

## 2.1.8

ENHANCEMENTS:
* `britive_profile_policy`: Support for `managerApproval` in approval config.

BUG FIXES:
* `britive_advanced_settings`: Fix to enable clearing of `justification_regex`.
* `britive_advanced_settings`: Re-create the advanced settings when the `resource_type` changes.

## 2.1.3

FEATURES:
* **New Resource:** `britive_profile_additional_settings`: Configure the additional settings (console and programmatic access) associated with a profile.

## 2.1.2

ENHANCEMENTS:
* `britive_profile_policy`: Terraform support for profile optimization.

## 2.1.1

ENHANCEMENTS:
* `britive_profile_policy`: Support for `slackAppChannels` and `teamsAppChannels` in profile policy.

BUG FIXES:
* `britive_constraint`, `britive_supported_constraints` (data source): Documentation hyperlink fix for TF Plugin resource/data source name for constraints.

## 2.0.9

ENHANCEMENTS:
* `britive_profile`: Include `AccountID` as an association value for AWS Standalone applications.

BUG FIXES:
* `britive_profile_permission`: Terraform plan fails after creation of a profile permission with a `/` in its name.

## 2.0.8

BUG FIXES:
* `britive_policy`, `britive_profile_policy`, `britive_role`: Preserve the order as provided in the configuration.
* `britive_profile`: Consistency of root value of `EnvironmentGroup` in AWS Standalone and AWS Org apps.
* `britive_policy`, `britive_profile_policy`: Avoid diff seen in IP address list having space after comma.
* `britive_policy`, `britive_profile_policy`: Approval block removal not reflecting in the application.
* `britive_profile_permission`: Documentation update — profile permission type restriction.

## 2.0.6

BUG FIXES:
* `britive_profile`: Diff shown for all associations when one association is added or removed.
* `britive_profile`: Documentation update specifying not to use extendable properties for AWS profiles.

## 2.0.5

BUG FIXES:
* `britive_profile_policy`: Unable to change profile policy name from Terraform.

## 2.0.4

BUG FIXES:
* provider: Terraform Plan/Apply always shows changes.
* `britive_policy`, `britive_profile_policy`: Terraform provider gives whitespace-change diffs for conditions under policy/profile-policy.

## 2.0.3

ENHANCEMENTS:
* `britive_policy`: Update `timeOfAccess` to include `dateSchedule` and `daysSchedule`.
* `britive_profile_policy`: Update `timeOfAccess` to include `dateSchedule` and `daysSchedule`.

## 2.0.2

ENHANCEMENTS:
* `britive_policy`: Added variable `isValidForInDays` to support approval validity in days.
* `britive_profile_policy`: Added variable `isValidForInDays` to support approval validity in days.

## 2.0.1

BUG FIXES:
* provider: Terraform Plan/Apply gives intermittent time-outs.

## 2.0.0

FEATURES:
* **New Resource:** `britive_permission`
* **New Resource:** `britive_role`
* **New Resource:** `britive_policy`
* **New Resource:** `britive_profile_policy`
