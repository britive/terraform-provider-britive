---
subcategory: "Identity Management"
layout: "britive"
page_title: "britive_saml_identity_provider Resource - britive"
description: |-
  Manages a SAML identity provider.
---

# britive_saml_identity_provider Resource

This resource manages an identity provider of type SAML: its name and description, SSO and SCIM provider, external tag editing, SAML metadata and custom SCIM attribute mappings.

The SCIM token is read-only. Create it, regenerate it and set its expiry in the Britive UI. Terraform only shows its status and dates, and never reads or stores the token value.

## Example Usage

### Minimal

```hcl
resource "britive_saml_identity_provider" "okta" {
  name        = "Okta"
  description = "Workforce SSO"
}
```

### Settings

```hcl
resource "britive_saml_identity_provider" "okta" {
  name                        = "Okta Production"
  description                 = "Workforce SSO and SCIM"
  sso_provider                = "Generic"
  scim_provider               = "Generic"
  allow_editing_external_tags = true
}
```

### Azure with a metadata file

```hcl
resource "britive_saml_identity_provider" "azure" {
  name               = "Azure AD"
  sso_provider       = "Azure"
  scim_provider      = "Azure"
  saml_metadata_file = "${path.module}/azure-federation-metadata.xml"
}

# Values to paste into the Azure enterprise application
output "acs_url" {
  value = britive_saml_identity_provider.azure.sso_config.acs_url
}

output "entity_id" {
  value = britive_saml_identity_provider.azure.sso_config.entity_id
}
```

### Custom SCIM attribute mapping

```hcl
data "britive_user_attribute" "department" {
  name = "Department"
}

resource "britive_saml_identity_provider" "okta" {
  name = "Okta"

  scim_attribute_mapping {
    user_attribute_id = data.britive_user_attribute.department.id
    scim_attribute    = "department"
  }
}
```

### SCIM token details

```hcl
output "scim_token_expires_on" {
  value = britive_saml_identity_provider.okta.scim_token.expires_on
}
```

## Argument Reference

The following arguments are supported:

* `name` - (Required) The name of the identity provider. Cannot contain `--`.

* `description` - (Optional) The description of the identity provider.

* `sso_provider` - (Optional) The SSO provider. One of `Generic` or `Azure`. Defaults to `Generic`.

* `scim_provider` - (Optional) The SCIM provider. One of `Generic` or `Azure`. Defaults to `Generic`.

* `allow_editing_external_tags` - (Optional) Allow the name and description of external tags connected through SCIM to be edited. Defaults to `false`.

* `saml_metadata` - (Optional) The identity provider's SAML metadata XML. Conflicts with `saml_metadata_file`.

* `saml_metadata_file` - (Optional) Path to a file with the identity provider's SAML metadata XML. Conflicts with `saml_metadata`. A change to the file's content is detected and uploaded again.

* `scim_attribute_mapping` - (Optional) A custom SCIM attribute mapping. Repeat the block for each mapping. The list is authoritative: custom mappings added outside Terraform are removed on the next apply. Built-in mappings are not managed here. Each block supports:
  * `user_attribute_id` - (Required) The ID of the Britive user attribute.
  * `scim_attribute` - (Required) The SCIM attribute to map to, for example `department` or `name.givenName`. See [Supported SCIM attributes](#supported-scim-attributes).

### Supported SCIM attributes

`active`, `displayName`, `locale`, `nickName`, `preferredLanguage`, `profileUrl`, `timezone`, `title`, `userName`, `userType`, `name.givenName`, `name.familyName`, `costCenter`, `department`, `division`, `employeeNumber`, `organization`, `manager.displayName`, `manager.value`

`emails[type eq "work"]`, `emails[type eq "home"]`, `emails[type eq "other"]`

`phoneNumbers[type eq "work"]`, `phoneNumbers[type eq "mobile"]`, `phoneNumbers[type eq "home"]`, `phoneNumbers[type eq "fax"]`, `phoneNumbers[type eq "pager"]`, `phoneNumbers[type eq "other"]`

`addresses[type eq "<type>"].<field>`, where `<type>` is `work`, `home` or `other` and `<field>` is `country`, `formatted`, `locality`, `postalCode`, `region` or `streetAddress`

## Attribute Reference

In addition to the above arguments, the following attributes are exported.

* `id` - The identity of the identity provider.
* `type` - The identity provider type. Always `SAML`.
* `scim_enabled` - Whether SCIM is enabled for the identity provider.
* `saml_metadata_hash` - SHA-256 of the configured SAML metadata.
* `saml_metadata_entity_id` - The entity ID from the uploaded SAML metadata.
* `saml_metadata_sso_url` - The SSO URL from the uploaded SAML metadata.
* `saml_metadata_certificate_dn` - The certificate DN from the uploaded SAML metadata.
* `sso_config` - The Britive URLs to configure in the identity provider:
  * `acs_url` - The assertion consumer service (ACS) URL.
  * `login_url` - The Britive login URL for this identity provider.
  * `entity_id` - The Britive entity ID.
  * `slo_url` - The single logout URL.
  * `scim_url` - The SCIM endpoint URL.
* `scim_attribute_mapping` - Each block also exports:
  * `user_attribute_name` - The name of the Britive user attribute.
* `builtin_scim_attribute_mappings` - The built-in SCIM attribute mappings, as a map of user attribute name to SCIM attribute.
* `scim_token` - Details of the SCIM token, or null when there is none. Read-only:
  * `status` - The token status, for example `Active`.
  * `expires_on` - When the token expires.
  * `created_on` - When the token was created.
  * `created_by` - Who created the token.

## Notes

* **SAML metadata** is uploaded on create and again whenever its content changes. The API does not return the XML, so removing `saml_metadata` or `saml_metadata_file` from the configuration leaves the uploaded metadata in place.
* **Built-in mappings.** A custom mapping on a user attribute that has a built-in mapping (for example Phone) replaces the built-in one. That attribute then leaves `builtin_scim_attribute_mappings` and shows in `scim_attribute_mapping`. Removing the custom mapping later does not restore the built-in one. A SCIM attribute that a built-in mapping already uses (for example `phoneNumbers[type eq "mobile"]`) cannot be the target of a custom mapping; Britive rejects the change.
* **SCIM token.** Get the token value from the Britive UI with **Regenerate**. Creating or regenerating the token in the UI does not cause a change in Terraform.
* **Destroy** deletes the identity provider and its SCIM token. Users and service identities on it lose access.

## Import

You can import a SAML identity provider by id or by name:

```sh
terraform import britive_saml_identity_provider.okta {{identity_provider_id}}
terraform import britive_saml_identity_provider.okta name/{{identity_provider_name}}
```

Importing an identity provider of another type is refused. The SAML metadata is not imported because the API does not return it.
