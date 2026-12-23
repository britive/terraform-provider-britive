---
subcategory: "Identity Management"
layout: "britive"
page_title: "britive_workload_identity_provider Data Source - britive"
description: |-
  Retrieves information about a Britive workload identity provider.
---

# britive_workload_identity_provider Data Source

Use this data source to retrieve an existing workload identity provider (OIDC or AWS) by its exact name. Its ID is used in the `federated` block of the `britive_service_identity` resource.

-> **Note:** Workload identity providers are different from the sign-in identity providers returned by the `britive_identity_provider` data source. Use this data source for `federated.identity_provider_id`.

## Example Usage

```hcl
data "britive_workload_identity_provider" "aws" {
  name = "AWS"
}

resource "britive_service_identity" "workload" {
  name = "lambda-reporting"

  federated {
    identity_provider_id = data.britive_workload_identity_provider.aws.id
    token_duration       = 300

    mapping_attribute {
      name   = "AWSUserId"
      values = ["AROAEXAMPLEID:session"]
    }
  }
}
```

## Argument Reference

The following argument is supported:

* `name` - (Required) The exact name of the workload identity provider.

## Attribute Reference

In addition to the above argument, the following attributes are exported:

* `id` - The workload identity provider ID.

* `idp_type` - The provider type, for example `AWS` or `OIDC`.

* `description` - The description.

* `validation_window` - Time in seconds during which Britive accepts a workload token after it is issued.

* `max_duration` - Maximum token duration in hours, as shown in the Britive UI. Note that `token_duration` of `britive_service_identity` is in seconds (5 hours = 18000 seconds).

* `attributes_map` - Attributes the provider can match on. Each entry has:
  * `idp_attr` - The attribute name in the workload token, for example `UserId`.
  * `user_attr` - The Britive identity attribute ID it maps to.
  * `match_type` - How values are matched, for example `EXACT`.
