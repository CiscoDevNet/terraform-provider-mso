---
layout: "mso"
page_title: "MSO: mso_esg_external_subnet_selector Data Source"
subcategory: "Application Profiles"
sidebar_current: "docs-mso-data-source-esg_external_subnet_selector"
description: |-
  Reads an ESG external subnet selector from an MSO schema template.
---

# mso_esg_external_subnet_selector (Data Source)

Reads one external subnet selector by IP address or CIDR on an existing ESG in an MSO schema template.

- **Supported versions**: Nexus Dashboard 4.1.1+ (NDO 5.1+).

## API Information

- **Read**: `GET /mso/api/v1/schemas/{schema_id}` and select the ESG, then the entry in `templates[].anps[].esgs[].extSubnetSelectors` matching the IP address or CIDR.

## GUI Information

In Nexus Dashboard 4.1.1+ (NDO 5.1+), choose **Manage > Orchestration > Tenant Templates**. Open the schema and template, then select the ESG to view its selectors.

## Example Usage

```terraform
data "mso_esg_external_subnet_selector" "example" {
  schema_id     = mso_esg_external_subnet_selector.example.schema_id
  template_name = mso_esg_external_subnet_selector.example.template_name
  anp_name      = mso_esg_external_subnet_selector.example.anp_name
  esg_name      = mso_esg_external_subnet_selector.example.esg_name
  ip            = mso_esg_external_subnet_selector.example.ip
}
```

See the [full ESG external subnet selector example](https://github.com/CiscoDevNet/terraform-provider-mso/tree/develop/examples/esg_external_subnet_selector) for its prerequisites.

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
- `ip` (String) The IPv4 or IPv6 address or CIDR that identifies the selector within the ESG.
    - **API**: `templates[].anps[].esgs[].extSubnetSelectors[].ip`.

### Read-Only

- `id` (String) The Terraform identifier composed of the schema ID, template name, ANP name, ESG name, and IP address or CIDR.
- `description` (String) The description of the selector.
    - **API**: `templates[].anps[].esgs[].extSubnetSelectors[].description`.
- `shared` (Boolean) Whether the external subnet selector is shared.
    - **API**: `templates[].anps[].esgs[].extSubnetSelectors[].shared`.

## References

### Related Terraform Objects

- [mso_esg_external_subnet_selector resource](/docs/providers/mso/r/esg_external_subnet_selector.html)
- [mso_esg data source](/docs/providers/mso/d/esg.html)

### External Documentation

- [Nexus Dashboard Endpoint Security Groups for ACI guide](https://www.cisco.com/c/en/us/td/docs/dcn/nd/4x/articles-411/esg-aci-multi-site.html)
- [NDO API reference](https://developer.cisco.com/docs/nexus-dashboard/latest/api-reference-orchestration-api-orchestration-api-overview/)
