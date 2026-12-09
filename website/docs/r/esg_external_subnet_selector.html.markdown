---
layout: "mso"
page_title: "MSO: mso_esg_external_subnet_selector"
subcategory: "Application Profiles"
sidebar_current: "docs-mso-resource-esg_external_subnet_selector"
description: |-
  Manages an ESG external subnet selector in an MSO schema template.
---

# mso_esg_external_subnet_selector (Resource)

Manages one external subnet selector by IP address or CIDR on an existing ESG in an MSO schema template.

- **Supported versions**: Nexus Dashboard 4.1.1+ (NDO 5.1+).

-> Omit `external_subnet_selectors` on the [mso_esg](/docs/providers/mso/r/esg.html) resource for the same ESG when managing selectors of this type individually. Configuring both can cause the parent to remove or overwrite standalone entries.

-> Follow the [provider guidance on parallelism](https://registry.terraform.io/providers/CiscoDevNet/mso/latest/docs#limitations) when applying changes to multiple selectors in the same template.

## API Information

- **Create**: `GET /mso/api/v1/schemas/{schema_id}`, then `PATCH /mso/api/v1/schemas/{schema_id}` to add an entry to `templates[].anps[].esgs[].extSubnetSelectors`.
- **Read**: `GET /mso/api/v1/schemas/{schema_id}` and select the ESG, then find the selector by IP address or CIDR.
- **Update**: `GET` the current schema, then `PATCH /mso/api/v1/schemas/{schema_id}` to update the selector.
- **Delete**: `GET` the current schema, then `PATCH /mso/api/v1/schemas/{schema_id}` to remove the selector.

## GUI Information

In Nexus Dashboard 4.1.1+ (NDO 5.1+), choose **Manage > Orchestration > Tenant Templates**. Open the schema and template, then select the ESG to view its selectors.

## Example Usage

For fabric deployment, use APIC 6.1(4) or later and set `deployment_immediacy = "immediate"` on the parent ESG.

```terraform
resource "mso_esg_external_subnet_selector" "example" {
  schema_id     = mso_esg.example.schema_id
  template_name = mso_esg.example.template_name
  anp_name      = mso_esg.example.anp_name
  esg_name      = mso_esg.example.name
  ip            = "198.51.100.0/24"
  description   = "Partner network"
  shared        = true
}
```

See the [full ESG external subnet selector example](https://github.com/CiscoDevNet/terraform-provider-mso/tree/develop/examples/esg_external_subnet_selector) for its prerequisites and data source.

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
- `ip` (String) The IPv4 or IPv6 address or CIDR that identifies the selector within the ESG.
    - **API**: `templates[].anps[].esgs[].extSubnetSelectors[].ip`.
    - **Force New**: `true`.

### Optional

- `description` (String) The description of the selector. Set to `""` to clear it.
    - **API**: `templates[].anps[].esgs[].extSubnetSelectors[].description`.
- `shared` (Boolean) Whether the external subnet selector is shared. Omit on update to preserve the existing value.
    - **API**: `templates[].anps[].esgs[].extSubnetSelectors[].shared`.
    - **NDO default**: `false` on create.

### Read-Only

- `id` (String) The Terraform identifier composed of the schema ID, template name, ANP name, ESG name, and IP address or CIDR.

## Importing

Import by schema ID, template name, ANP name, ESG name, and IP address or CIDR. Keep the CIDR slash in the last component.

```shell
terraform import mso_esg_external_subnet_selector.example '<schema_id>/<template_name>/<anp_name>/<esg_name>/198.51.100.0/24'
```

Terraform 1.12 and later can also import using the resource identity:

```terraform
import {
  to = mso_esg_external_subnet_selector.example
  identity = {
    schema_id     = "<schema_id>"
    template_name = "<template_name>"
    anp_name      = "<anp_name>"
    esg_name      = "<esg_name>"
    ip            = "198.51.100.0/24"
  }
}
```

## References

### Related Terraform Objects

- [mso_esg resource](/docs/providers/mso/r/esg.html)
- [mso_esg_external_subnet_selector data source](/docs/providers/mso/d/esg_external_subnet_selector.html)

### External Documentation

- [Nexus Dashboard Endpoint Security Groups for ACI guide](https://www.cisco.com/c/en/us/td/docs/dcn/nd/4x/articles-411/esg-aci-multi-site.html)
- [NDO API reference](https://developer.cisco.com/docs/nexus-dashboard/latest/api-reference-orchestration-api-orchestration-api-overview/)
