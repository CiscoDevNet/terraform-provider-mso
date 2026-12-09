---
layout: "mso"
page_title: "MSO: mso_esg_external_epg_selector Data Source"
subcategory: "Application Profiles"
sidebar_current: "docs-mso-data-source-esg_external_epg_selector"
description: |-
  Reads one external EPG selector from an ESG in an MSO schema template. The complete reference identifies the selector.
---

# mso_esg_external_epg_selector (Data Source)

Reads one external EPG selector from an ESG in an MSO schema template. The complete reference identifies the selector.

- **Supported versions**: Nexus Dashboard 4.1.1+ (NDO 5.1+).

## API Information

- **Read**: `GET /mso/api/v1/schemas/{schema_id}` and select the parent ESG and the matching complete `extEpgRef`.

## GUI Information

In Nexus Dashboard 4.1.1+ (NDO 5.1+), choose **Manage > Orchestration > Tenant Templates**. Open the schema and template, then select the ESG to view its selectors.

## Example Usage

```terraform
data "mso_esg_external_epg_selector" "example" {
  schema_id     = mso_esg_external_epg_selector.example.schema_id
  template_name = mso_esg_external_epg_selector.example.template_name
  anp_name      = mso_esg_external_epg_selector.example.anp_name
  esg_name      = mso_esg_external_epg_selector.example.esg_name
  external_epg = {
    name = mso_esg_external_epg_selector.example.external_epg.name
  }
}
```

See the [full ESG external EPG selector example](https://github.com/CiscoDevNet/terraform-provider-mso/tree/develop/examples/esg_external_epg_selector) for the prerequisites.

## Schema

### Required

- `schema_id` (String) The ID of the schema containing the parent ESG.
    - **API**: schema `id`, request path `{schema_id}`.
- `template_name` (String) The name of the schema template containing the parent ESG.
    - **API**: `templates[].name`.
- `anp_name` (String) The name of the ANP containing the parent ESG.
    - **API**: `templates[].anps[].name`.
- `esg_name` (String) The name of the parent ESG.
    - **API**: `templates[].anps[].esgs[].name`.
- `external_epg` (Object) The complete reference to the selected external EPG.
    - `name` (String) The name of the external EPG. Required.
        - **API**: `templates[].anps[].esgs[].extEpgSelectors[].extEpgRef.externalEpgName`.
    - `schema_id` (String) The ID of the schema defining the external EPG. Defaults to the parent ESG schema.
        - **API**: `templates[].anps[].esgs[].extEpgSelectors[].extEpgRef.schemaId`.
    - `template_name` (String) The name of the template defining the external EPG. Defaults to the parent ESG template.
        - **API**: `templates[].anps[].esgs[].extEpgSelectors[].extEpgRef.templateName`.

### Read-Only

- `id` (String) The Terraform identifier composed of the parent ESG locators and the resolved target reference.
- `description` (String) The description of the selector.
    - **API**: `templates[].anps[].esgs[].extEpgSelectors[].description`.

## References

### Related Terraform Objects

- [mso_esg data source](/docs/providers/mso/d/esg.html)
- [mso_esg_external_epg_selector resource](/docs/providers/mso/r/esg_external_epg_selector.html)

### External Documentation

- [Nexus Dashboard Endpoint Security Groups for ACI guide](https://www.cisco.com/c/en/us/td/docs/dcn/nd/4x/articles-411/esg-aci-multi-site.html)
- [NDO API reference](https://developer.cisco.com/docs/nexus-dashboard/latest/api-reference-orchestration-api-orchestration-api-overview/)
