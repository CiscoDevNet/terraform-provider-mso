---
layout: "mso"
page_title: "MSO: mso_esg_annotation"
subcategory: "Application Profiles"
sidebar_current: "docs-mso-resource-esg_annotation"
description: |-
  Manages an annotation on an ESG in an MSO schema template.
---

# mso_esg_annotation (Resource)

Manages one annotation by key on an existing ESG nested in an ANP in an MSO schema template. Separate resources can manage different annotation keys on the same ESG.

- **Supported versions**: Nexus Dashboard 4.1.1+ (NDO 5.1+).

-> When managing annotations with `mso_esg_annotation`, omit the `annotations` argument from the [mso_esg](/docs/providers/mso/r/esg.html) resource for the same ESG. Configuring both can cause `mso_esg` to overwrite or remove annotations managed by `mso_esg_annotation`.

-> When creating, updating, or deleting multiple annotation resources in the same template, follow the [provider guidance on parallelism](https://registry.terraform.io/providers/CiscoDevNet/mso/latest/docs#limitations). The full example uses `depends_on` to order changes to annotations on the same ESG.

## API Information

- **Create**: `GET /mso/api/v1/schemas/{schema_id}`, then `PATCH /mso/api/v1/schemas/{schema_id}` to add the annotation.
- **Read**: `GET /mso/api/v1/schemas/{schema_id}` and select the ESG by template name, ANP name, and ESG name, then the annotation by key.
- **Update**: `GET` the current schema, then `PATCH /mso/api/v1/schemas/{schema_id}` to update the annotation value.
- **Delete**: `GET` the current schema, then `PATCH /mso/api/v1/schemas/{schema_id}` to remove the annotation.

## GUI Information

In Nexus Dashboard 4.1.1+ (NDO 5.1+), choose **Manage > Orchestration > Tenant Templates**. Open the schema and template, then select an ESG to view or edit its annotations.

## Example Usage

```terraform
resource "mso_esg_annotation" "owner" {
  schema_id     = mso_esg.example.schema_id
  template_name = mso_esg.example.template_name
  anp_name      = mso_esg.example.anp_name
  esg_name      = mso_esg.example.name
  key           = "owner"
  value         = "platform-team"
}
```

See the [full ESG annotation example](https://github.com/CiscoDevNet/terraform-provider-mso/tree/develop/examples/esg_annotation) for the parent resource relationships and data source.

## Schema

### Required

- `schema_id` (String) The ID of the schema containing the parent ESG.
    - **API**: schema `id`, request path `{schema_id}`.
    - **Force New**: `true`.
- `template_name` (String) The name of the schema template containing the parent ESG.
    - **API**: `templates[].name`.
    - **Force New**: `true`.
- `anp_name` (String) The name of the application network profile (ANP) containing the parent ESG.
    - **API**: `templates[].anps[].name`.
    - **Force New**: `true`.
- `esg_name` (String) The name of the parent ESG.
    - **API**: `templates[].anps[].esgs[].name`.
    - **Force New**: `true`.
- `key` (String) The annotation key, unique within the parent ESG.
    - **API**: `templates[].anps[].esgs[].tagAnnotations[].tagKey`.
    - **Validation**: Must contain at least one character.
    - **Force New**: `true`.
- `value` (String) The annotation value. Different keys can have the same value.
    - **API**: `templates[].anps[].esgs[].tagAnnotations[].tagValue`.
    - **Validation**: Must contain at least one character.

### Read-Only

- `id` (String) The Terraform identifier composed of the schema ID, template name, ANP name, ESG name, and annotation key.

## Importing

Import by schema ID, template name, ANP name, ESG name, and key:

```shell
terraform import mso_esg_annotation.owner '<schema_id>/<template_name>/<anp_name>/<esg_name>/<key>'
```

Terraform 1.12 and later can also import with the managed resource identity:

```terraform
import {
  to = mso_esg_annotation.owner
  identity = {
    schema_id     = "<schema_id>"
    template_name = "<template_name>"
    anp_name      = "<anp_name>"
    esg_name      = "<esg_name>"
    key           = "owner"
  }
}
```

## References

### Related Terraform Objects

- [mso_esg resource](/docs/providers/mso/r/esg.html)
- [mso_esg_annotation data source](/docs/providers/mso/d/esg_annotation.html)

### External Documentation

- [Nexus Dashboard Endpoint Security Groups for ACI guide](https://www.cisco.com/c/en/us/td/docs/dcn/nd/4x/articles-411/esg-aci-multi-site.html)
- [NDO API reference](https://developer.cisco.com/docs/nexus-dashboard/latest/api-reference-orchestration-api-orchestration-api-overview/)
