---
layout: "mso"
page_title: "MSO: mso_esg_external_epg_selector"
subcategory: "Application Profiles"
sidebar_current: "docs-mso-resource-esg_external_epg_selector"
description: |-
  Manages one external EPG selector on an ESG in an MSO schema template.
---

# mso_esg_external_epg_selector (Resource)

Manages one external EPG selector on an ESG in an MSO schema template.

- **Supported versions**: Nexus Dashboard 4.1.1+ (NDO 5.1+).

-> To manage selectors individually with this resource, omit `external_epg_selectors` on the [parent ESG](/docs/providers/mso/r/esg.html). Configuring that collection on the parent gives it ownership of every entry.

-> Serialize concurrent writes to selectors in the same schema using `-parallelism=1` or explicit Terraform dependencies.

## API Information

- **Create**: `GET /mso/api/v1/schemas/{schema_id}`, then `PATCH /mso/api/v1/schemas/{schema_id}` to add the selector.

- **Read**: `GET /mso/api/v1/schemas/{schema_id}` and select the parent ESG and the matching complete `extEpgRef`.

- **Update**: Read the current schema, then PATCH the selector description.
- **Delete**: Read the current schema, then PATCH the selector's array index.

## GUI Information

In Nexus Dashboard 4.1.1+ (NDO 5.1+), choose **Manage > Orchestration > Tenant Templates**. Open the schema and template, then select the ESG to view its selectors.

## Example Usage

For fabric deployment, use APIC 6.1(4) or later and set `deployment_immediacy = "immediate"` on the parent ESG.

```terraform
resource "mso_esg_external_epg_selector" "example" {
  schema_id     = mso_esg.example.schema_id
  template_name = mso_esg.example.template_name
  anp_name      = mso_esg.example.anp_name
  esg_name      = mso_esg.example.name
  external_epg = {
    name = mso_schema_template_external_epg.external.external_epg_name
  }
  description = "Example external EPG selector"
}
```

See the [full ESG external EPG selector example](https://github.com/CiscoDevNet/terraform-provider-mso/tree/develop/examples/esg_external_epg_selector) for the prerequisites.

## Schema

### Required

- `schema_id` (String) The ID of the schema containing the parent ESG.
    - **API**: schema `id`, request path `{schema_id}`.
    - **Force New**: `true`.
- `template_name` (String) The name of the schema template containing the parent ESG.
    - **API**: `templates[].name`.
    - **Force New**: `true`.
- `anp_name` (String) The name of the ANP containing the parent ESG.
    - **API**: `templates[].anps[].name`.
    - **Force New**: `true`.
- `esg_name` (String) The name of the parent ESG.
    - **API**: `templates[].anps[].esgs[].name`.
    - **Force New**: `true`.
- `external_epg` (Object) The complete reference to the selected external EPG.
    - `name` (String) The name of the external EPG. Required.
        - **API**: `templates[].anps[].esgs[].extEpgSelectors[].extEpgRef.externalEpgName`.
    - `schema_id` (String) The ID of the schema defining the external EPG. Defaults to the parent ESG schema.
        - **API**: `templates[].anps[].esgs[].extEpgSelectors[].extEpgRef.schemaId`.
    - `template_name` (String) The name of the template defining the external EPG. Defaults to the parent ESG template.
        - **API**: `templates[].anps[].esgs[].extEpgSelectors[].extEpgRef.templateName`.
    - Changing the effective EPG reference replaces the selector.

### Optional

- `description` (String) The description of the selector. Omit to preserve the description, or set to an empty string to clear it.
    - **API**: `templates[].anps[].esgs[].extEpgSelectors[].description`.

### Read-Only

- `id` (String) The Terraform identifier composed of the parent ESG locators and the resolved target reference.

## Importing

Import by the parent ESG schema ID, template name, ANP name, and ESG name, followed by the resolved target reference:

```shell
terraform import mso_esg_external_epg_selector.example '<schema_id>/<template_name>/<anp_name>/<esg_name>/<external_epg_schema_id>/<external_epg_template_name>/<external_epg_name>'
```

Percent-encode a slash or literal percent sign within an individual ID component.

Terraform 1.12 and later can also import with the managed resource identity:

```terraform
import {
  to = mso_esg_external_epg_selector.example
  identity = {
    schema_id                  = "<schema_id>"
    template_name              = "<template_name>"
    anp_name                   = "<anp_name>"
    esg_name                   = "<esg_name>"
    external_epg_schema_id     = "<external_epg_schema_id>"
    external_epg_template_name = "<external_epg_template_name>"
    external_epg_name          = "<external_epg_name>"
  }
}
```

## References

### Related Terraform Objects

- [mso_esg resource](/docs/providers/mso/r/esg.html)
- [mso_esg_external_epg_selector data source](/docs/providers/mso/d/esg_external_epg_selector.html)

### External Documentation

- [Nexus Dashboard Endpoint Security Groups for ACI guide](https://www.cisco.com/c/en/us/td/docs/dcn/nd/4x/articles-411/esg-aci-multi-site.html)
- [NDO API reference](https://developer.cisco.com/docs/nexus-dashboard/latest/api-reference-orchestration-api-orchestration-api-overview/)
