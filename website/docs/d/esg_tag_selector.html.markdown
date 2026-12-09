---
layout: "mso"
page_title: "MSO: mso_esg_tag_selector Data Source"
subcategory: "Application Profiles"
sidebar_current: "docs-mso-data-source-esg_tag_selector"
description: |-
  Reads a tag selector from an ESG in an MSO schema template.
---

# mso_esg_tag_selector (Data Source)

Reads one tag selector by key, operator, and value from an Endpoint Security Group (ESG) in an MSO schema template.

- **Supported versions**: Nexus Dashboard 4.1.1+ (NDO 5.1+).

## API Information

- **Read**: `GET /mso/api/v1/schemas/{schema_id}` and select the parent ESG, then the selector by key, operator, and value.

## GUI Information

In Nexus Dashboard 4.1.1+ (NDO 5.1+), choose **Manage > Orchestration > Tenant Templates**. Open the schema and template, then select an ESG to view its tag selectors.

## Example Usage

```terraform
data "mso_esg_tag_selector" "example" {
  schema_id     = mso_esg_tag_selector.example.schema_id
  template_name = mso_esg_tag_selector.example.template_name
  anp_name      = mso_esg_tag_selector.example.anp_name
  esg_name      = mso_esg_tag_selector.example.esg_name
  key           = mso_esg_tag_selector.example.key
  operator      = mso_esg_tag_selector.example.operator
  value         = mso_esg_tag_selector.example.value
}
```

See the [full ESG tag selector example](https://github.com/CiscoDevNet/terraform-provider-mso/tree/develop/examples/esg_tag_selector) for the parent resource relationships.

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
- `key` (String) The tag key used to select the entry.
    - **API**: `templates[].anps[].esgs[].tagSelectors[].key`.
- `operator` (String) The operator used to select the entry.
    - **API**: `templates[].anps[].esgs[].tagSelectors[].operator`.
    - **Valid values**: `equals`, `contains`, `regex`.
- `value` (String) The tag value used to select the entry.
    - **API**: `templates[].anps[].esgs[].tagSelectors[].value`.

### Read-Only

- `description` (String) The description of the tag selector.
    - **API**: `templates[].anps[].esgs[].tagSelectors[].description`.
- `id` (String) The Terraform identifier composed of the schema ID, template name, ANP name, ESG name, tag key, operator, and value.

## References

### Related Terraform Objects

- [mso_esg data source](/docs/providers/mso/d/esg.html)
- [mso_esg_tag_selector resource](/docs/providers/mso/r/esg_tag_selector.html)

### External Documentation

- [Nexus Dashboard Endpoint Security Groups for ACI guide](https://www.cisco.com/c/en/us/td/docs/dcn/nd/4x/articles-411/esg-aci-multi-site.html)
- [NDO API reference](https://developer.cisco.com/docs/nexus-dashboard/latest/api-reference-orchestration-api-orchestration-api-overview/)
