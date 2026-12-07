---
layout: "mso"
page_title: "MSO: mso_esg_annotation Data Source"
subcategory: "Application Profiles"
sidebar_current: "docs-mso-data-source-esg_annotation"
description: |-
  Reads an annotation from an ESG in an MSO schema template.
---

# mso_esg_annotation (Data Source)

Reads one annotation by key from an ESG in an MSO schema template. The schema, template, ANP, ESG, and annotation must already exist.

- **Supported versions**: Nexus Dashboard 4.1.1+ (NDO 5.1+).

## API Information

- **Read**: `GET /mso/api/v1/schemas/{schema_id}` and select the ESG by template name, ANP name, and ESG name, then the annotation by key.

## GUI Information

In Nexus Dashboard 4.1.1+ (NDO 5.1+), choose **Manage > Orchestration > Tenant Templates**. Open the schema and template, then select an ESG to view its annotations.

## Example Usage

```terraform
data "mso_esg_annotation" "owner" {
  schema_id     = mso_esg_annotation.owner.schema_id
  template_name = mso_esg_annotation.owner.template_name
  anp_name      = mso_esg_annotation.owner.anp_name
  esg_name      = mso_esg_annotation.owner.esg_name
  key           = mso_esg_annotation.owner.key
}
```

See the [full ESG annotation example](https://github.com/CiscoDevNet/terraform-provider-mso/tree/develop/examples/esg_annotation) for the parent resource relationships.

## Schema

### Required

- `schema_id` (String) The ID of the schema containing the parent ESG.
    - **API**: schema `id`, request path `{schema_id}`.
- `template_name` (String) The name of the schema template containing the parent ESG.
    - **API**: `templates[].name`.
- `anp_name` (String) The name of the application network profile (ANP) containing the parent ESG.
    - **API**: `templates[].anps[].name`.
- `esg_name` (String) The name of the parent ESG.
    - **API**: `templates[].anps[].esgs[].name`.
- `key` (String) The annotation key used to select an entry on the parent ESG.
    - **API**: `templates[].anps[].esgs[].tagAnnotations[].tagKey`.

### Read-Only

- `id` (String) The Terraform identifier composed of the schema ID, template name, ANP name, ESG name, and annotation key.
- `value` (String) The annotation value.
    - **API**: `templates[].anps[].esgs[].tagAnnotations[].tagValue`.

## References

### Related Terraform Objects

- [mso_esg_annotation resource](/docs/providers/mso/r/esg_annotation.html)
- [mso_esg data source](/docs/providers/mso/d/esg.html)

### External Documentation

- [Nexus Dashboard Endpoint Security Groups for ACI guide](https://www.cisco.com/c/en/us/td/docs/dcn/nd/4x/articles-411/esg-aci-multi-site.html)
- [NDO API reference](https://developer.cisco.com/docs/nexus-dashboard/latest/api-reference-orchestration-api-orchestration-api-overview/)
