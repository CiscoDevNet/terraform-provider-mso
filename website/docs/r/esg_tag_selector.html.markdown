---
layout: "mso"
page_title: "MSO: mso_esg_tag_selector"
subcategory: "Application Profiles"
sidebar_current: "docs-mso-resource-esg_tag_selector"
description: |-
  Manages a tag selector on an ESG in an MSO schema template.
---

# mso_esg_tag_selector (Resource)

Manages one tag selector identified by its key, operator, and value on an existing Endpoint Security Group (ESG) in an MSO schema template.

- **Supported versions**: Nexus Dashboard 4.1.1+ (NDO 5.1+).

-> Omit `tag_selectors` from the [parent ESG resource](/docs/providers/mso/r/esg.html) when managing selectors with this resource. A configured parent collection can overwrite or remove entries managed by standalone resources.

-> Follow the [provider guidance on parallelism](https://registry.terraform.io/providers/CiscoDevNet/mso/latest/docs#limitations) when applying changes to multiple standalone entries in the same NDO collection.

## API Information

- **Create**: `GET /mso/api/v1/schemas/{schema_id}`, then `PATCH /mso/api/v1/schemas/{schema_id}` to add a selector under `templates[].anps[].esgs[].tagSelectors`.
- **Read**: `GET /mso/api/v1/schemas/{schema_id}` and select the parent ESG, then the selector by key, operator, and value.
- **Update**: `GET` the current schema, then `PATCH` the selector's description.
- **Delete**: `GET` the current schema, then `PATCH` to remove the selected entry.

## GUI Information

In Nexus Dashboard 4.1.1+ (NDO 5.1+), choose **Manage > Orchestration > Tenant Templates**. Open the schema and template, then select an ESG to view its tag selectors.

## Example Usage

```terraform
resource "mso_esg_tag_selector" "example" {
  schema_id     = mso_esg.example.schema_id
  template_name = mso_esg.example.template_name
  anp_name      = mso_esg.example.anp_name
  esg_name      = mso_esg.example.name
  key           = "environment"
  operator      = "equals"
  value         = "production"
  description   = "Production endpoints"
}
```

See the [full ESG tag selector example](https://github.com/CiscoDevNet/terraform-provider-mso/tree/develop/examples/esg_tag_selector) for the parent resource relationships and data source.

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
- `key` (String) The tag key matched by the selector.
    - **API**: `templates[].anps[].esgs[].tagSelectors[].key`.
    - **Force New**: `true`.
- `operator` (String) The operator used to match the tag value.
    - **API**: `templates[].anps[].esgs[].tagSelectors[].operator`.
    - **Valid values**: `equals`, `contains`, `regex`.
    - **Force New**: `true`.
- `value` (String) The tag value matched by the selector.
    - **API**: `templates[].anps[].esgs[].tagSelectors[].value`.
    - **Force New**: `true`.

### Optional

- `description` (String) The description of the tag selector. Omit to preserve the current description. Set to `""` to clear it.
    - **API**: `templates[].anps[].esgs[].tagSelectors[].description`.

### Read-Only

- `id` (String, provider generated) The Terraform identifier composed of the schema ID, template name, ANP name, ESG name, tag key, operator, and value.

## Importing

```shell
terraform import mso_esg_tag_selector.example '<schema_id>/<template_name>/<anp_name>/<esg_name>/<key>/<operator>/<value>'
```

Percent-encode special characters in the key when using the CLI ID, such as a slash as `%2F`. The value is the final component and is used as written, including any slashes.

Terraform 1.12 and later can also import with the managed resource identity:

```terraform
import {
  to = mso_esg_tag_selector.example
  identity = {
    schema_id     = "<schema_id>"
    template_name = "<template_name>"
    anp_name      = "<anp_name>"
    esg_name      = "<esg_name>"
    key           = "environment"
    operator      = "equals"
    value         = "production"
  }
}
```

## References

### Related Terraform Objects

- [mso_esg resource](/docs/providers/mso/r/esg.html)
- [mso_esg_tag_selector data source](/docs/providers/mso/d/esg_tag_selector.html)

### External Documentation

- [Nexus Dashboard Endpoint Security Groups for ACI guide](https://www.cisco.com/c/en/us/td/docs/dcn/nd/4x/articles-411/esg-aci-multi-site.html)
- [NDO API reference](https://developer.cisco.com/docs/nexus-dashboard/latest/api-reference-orchestration-api-orchestration-api-overview/)
