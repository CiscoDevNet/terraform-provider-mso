---
layout: "mso"
page_title: "MSO: mso_esg"
subcategory: "Application Profiles"
sidebar_current: "docs-mso-resource-esg"
description: |-
  Manages an ESG in an MSO schema template.
---

# mso_esg (Resource)

Manages one Endpoint Security Group (ESG) inside an Application Network Profile (ANP) in an MSO schema template. Create the schema template, ANP, and associated VRF first.

- **Supported versions**: Nexus Dashboard 4.1.1+ (NDO 5.1+).

## API Information

- **Create**: `GET /mso/api/v1/schemas/{schema_id}`, then `PATCH /mso/api/v1/schemas/{schema_id}` with an `add` operation under the selected template's ANP `esgs` collection.
- **Read**: `GET /mso/api/v1/schemas/{schema_id}` and select the ESG by template name, ANP name, and ESG name.
- **Update**: `GET` the current schema, then `PATCH /mso/api/v1/schemas/{schema_id}` with changes to the selected ESG.
- **Delete**: `GET` the current schema, then `PATCH /mso/api/v1/schemas/{schema_id}` with a `remove` operation.

## GUI Information

In Nexus Dashboard 4.1.1+ (NDO 5.1+), choose **Manage > Orchestration > Tenant Templates**. Open the schema and template, then choose **Create Object > ESG** or select an existing ESG to view or edit its settings.

## Example Usage

```terraform
resource "mso_esg" "example" {
  schema_id            = mso_schema.example.id
  template_name        = mso_schema_site.example.template_name
  anp_name             = mso_schema_template_anp.example.name
  name                 = "Web"
  display_name         = "Web"
  description          = "Web application security group"
  intra_esg            = "enforced"
  shutdown             = false
  preferred_group      = false
  deployment_immediacy = "immediate"

  tag_selectors = [
    { key = "environment", operator = "equals", value = "production" },
  ]

  annotations = {
    owner   = "platform-team"
    purpose = "application-security"
  }

  contracts = [{
    name = mso_schema_template_contract.esg_contract.contract_name
    type = "consumer"
  }]

  intra_esg_contracts = [{
    name = mso_schema_template_contract.esg_contract.contract_name
  }]


  epg_selectors = [{
    epg = {
      name = mso_schema_template_anp_epg.app.name
    }
    description = "Example EPG selector"
  }]


  external_epg_selectors = [{
    external_epg = {
      name = mso_schema_template_external_epg.external.external_epg_name
    }
    description = "Example external EPG selector"
  }]

  subnet_selectors = {
    "192.0.2.0/24" = { description = "Application network" }
  }

  external_subnet_selectors = {
    "198.51.100.0/24" = {
      description = "Partner network"
      shared      = true
    }
  }

  vrf = {
    name = mso_schema_template_vrf.example.name
  }
}
```

See the [full ESG example](https://github.com/CiscoDevNet/terraform-provider-mso/tree/develop/examples/esg) for the parent resource relationships and data source.

## Schema

### Required

- `schema_id` (String) The ID of the schema containing the ESG.
    - **API**: schema `id`, request path `{schema_id}`.
    - **Force New**: `true`.
- `template_name` (String) The name of the schema template containing the ESG.
    - **API**: `templates[].name`.
    - **Force New**: `true`.
- `anp_name` (String) The name of the application network profile (ANP) containing the ESG.
    - **API**: `templates[].anps[].name`.
    - **Force New**: `true`.
- `name` (String) The name of the ESG.
    - **API**: `templates[].anps[].esgs[].name`.
    - **Force New**: `true`.

### Optional

- `display_name` (String) The display name of the ESG. Defaults to the ESG name on create.
    - **API**: `templates[].anps[].esgs[].displayName`.
- `description` (String) The description of the ESG. Set to `""` to clear the description.
    - **API**: `templates[].anps[].esgs[].description`.
- `intra_esg` (String) The contract enforcement mode for traffic within the ESG.
    - **API**: `templates[].anps[].esgs[].intraEsg`.
    - **Valid values**: `enforced`, `unenforced`.
- `shutdown` (Boolean) Whether the ESG is administratively shut down.
    - **API**: `templates[].anps[].esgs[].shutdown`.
- `preferred_group` (Boolean) Whether the ESG is included in the preferred group.
    - **API**: `templates[].anps[].esgs[].preferredGroup`.
- `annotations` (Map of String) The ESG annotations, keyed by annotation key. When configured, this map defines all annotations on the ESG. During apply, Terraform removes existing annotations whose keys are absent from the map. Set to `{}` to remove all annotations. To manage annotations individually, omit this attribute and use [mso_esg_annotation](/docs/providers/mso/r/esg_annotation.html) resources.
    - **API**: `templates[].anps[].esgs[].tagAnnotations[]`, using `tagKey` and `tagValue`.
    - **Validation**: Keys and values must be nonempty, and values cannot be null. Different keys can have the same value.
- `contracts` (Set of Object) The contract relationships on the ESG. When configured, this set manages the full collection. Set to `[]` to remove every relationship. Omit this attribute to leave the collection unmanaged or use [mso_esg_contract resources](/docs/providers/mso/r/esg_contract.html).
    - **API**: `templates[].anps[].esgs[].contractRelationships[]`.
    - `name` (String) The name of the referenced contract. Required.
    - `schema_id` (String) The ID of the schema containing the contract. Defaults to the ESG's schema.
    - `template_name` (String) The name of the template containing the contract. Defaults to the ESG's template.
    - `type` (String) The relationship of the ESG to the contract. Required. Valid values are `consumer` and `provider`.
- `intra_esg_contracts` (Set of Object) The contracts associated with intra-ESG communication. When configured, this set manages the full collection. Set to `[]` to remove every association. Omit this attribute to leave the collection unmanaged or use [mso_esg_intra_esg_contract resources](/docs/providers/mso/r/esg_intra_esg_contract.html).
    - **API**: `templates[].anps[].esgs[].intraEsgContracts[]`.
    - `name` (String) The name of the referenced contract. Required.
    - `schema_id` (String) The ID of the schema containing the contract. Defaults to the ESG's schema.
    - `template_name` (String) The name of the template containing the contract. Defaults to the ESG's template.
- `epg_selectors` (Set of Object) The EPG selectors on the ESG. Omit to preserve the collection, configure to manage all its entries, or set to `[]` to remove them. Omit this attribute when using [mso_esg_epg_selector](/docs/providers/mso/r/esg_epg_selector.html) for entries in this collection.
    - **API**: `templates[].anps[].esgs[].epgSelectors[]`.
    - `epg` (Object) The target reference.
        - `name` (String) The name of the target EPG.
        - `schema_id` (String) The ID of the schema defining the target.
        - `template_name` (String) The name of the template defining the target.
        - `anp_name` (String) The name of the ANP defining the target.
    - `description` (String) The description of the selector.
    - Omitted reference scope defaults to the ESG scope. See the [standalone schema](/docs/providers/mso/r/esg_epg_selector.html) for the target fields.
- `external_epg_selectors` (Set of Object) The external EPG selectors on the ESG. Omit to preserve the collection, configure to manage all its entries, or set to `[]` to remove them. Omit this attribute when using [mso_esg_external_epg_selector](/docs/providers/mso/r/esg_external_epg_selector.html) for entries in this collection.
    - **API**: `templates[].anps[].esgs[].extEpgSelectors[]`.
    - `external_epg` (Object) The target reference.
        - `name` (String) The name of the target external EPG.
        - `schema_id` (String) The ID of the schema defining the target.
        - `template_name` (String) The name of the template defining the target.
    - `description` (String) The description of the selector.
    - Omitted reference scope defaults to the ESG scope. See the [standalone schema](/docs/providers/mso/r/esg_external_epg_selector.html) for the target fields.
- `subnet_selectors` (Map of Object) The subnet selectors keyed by IP address or CIDR. When configured, this map defines all selectors in the collection. During apply, Terraform removes existing selectors whose IP addresses or CIDRs are absent from the map. Omit to observe the collection without managing it. Set to `{}` to remove all entries. To manage entries individually, omit this attribute and use [mso_esg_subnet_selector](/docs/providers/mso/r/esg_subnet_selector.html) resources.
    - **API**: `templates[].anps[].esgs[].ipSubnetSelectors[]`. Map keys correspond to `ip`.
    - `description` (String) The selector description. Omit to preserve it or set to `""` to clear it.
- `external_subnet_selectors` (Map of Object) The external subnet selectors keyed by IP address or CIDR. When configured, this map defines all selectors in the collection. During apply, Terraform removes existing selectors whose IP addresses or CIDRs are absent from the map. Omit to observe the collection without managing it. Set to `{}` to remove all entries. To manage entries individually, omit this attribute and use [mso_esg_external_subnet_selector](/docs/providers/mso/r/esg_external_subnet_selector.html) resources.
    - **API**: `templates[].anps[].esgs[].extSubnetSelectors[]`. Map keys correspond to `ip`.
    - `description` (String) The selector description. Omit to preserve it or set to `""` to clear it.
    - `shared` (Boolean) Whether the selector is shared. NDO defaults to `false` on create. Omit to preserve it on update.
- `tag_selectors` (Set of Object) The tag selectors on the ESG, identified by key, operator, and value. Omit to observe existing selectors. Set to `[]` to clear the collection. When configured, Terraform removes every selector absent from the set. To manage entries individually, omit this attribute and use [mso_esg_tag_selector](/docs/providers/mso/r/esg_tag_selector.html) resources.
    - **API**: `templates[].anps[].esgs[].tagSelectors[]`.
    - `key` (String) The tag key matched by the selector.
    - `operator` (String) The operator used to match the tag value. Valid values are `equals`, `contains`, and `regex`.
    - `value` (String) The tag value matched by the selector.
    - `description` (String) The description of the tag selector. Omit to preserve the current description. Set to `""` to clear it.
- `vrf` (Object) The VRF associated with the ESG. Required when creating or replacing the ESG. Omit this object on in-place updates to retain the current association.
    - **API**: `templates[].anps[].esgs[].vrfRef`.
    - `name` (String) The name of the referenced VRF. Required and nonempty whenever the `vrf` object is configured.
    - `schema_id` (String) The ID of the schema containing the referenced VRF. Defaults to the ESG's `schema_id` on create. Omit to retain the current VRF schema on update. When set, the value must be nonempty.
    - `template_name` (String) The name of the schema template containing the referenced VRF. Defaults to the ESG's `template_name` on create. Omit to retain the current VRF template on update. When set, the value must be nonempty.
- `deployment_immediacy` (String) The deployment immediacy of the ESG.
    - **API**: `templates[].anps[].esgs[].deploymentImmediacy`.
    - **Valid values**: `immediate`, `lazy`.

### Read-Only

- `id` (String, provider generated) The stable Terraform ID composed of the schema ID, template name, ANP name, and ESG name.

## Importing

Import by schema ID, template name, ANP name, and ESG name:

```shell
terraform import mso_esg.example '<schema_id>/<template_name>/<anp_name>/<esg_name>'
```

Terraform 1.12 and later can also import with the managed resource identity:

```terraform
import {
  to = mso_esg.example
  identity = {
    schema_id     = "<schema_id>"
    template_name = "<template_name>"
    anp_name      = "<anp_name>"
    name          = "<esg_name>"
  }
}
```

## References

### Related Terraform Objects

- [mso_esg_tag_selector resource](/docs/providers/mso/r/esg_tag_selector.html)
- [mso_esg_annotation resource](/docs/providers/mso/r/esg_annotation.html)
- [mso_esg_contract resource](/docs/providers/mso/r/esg_contract.html)
- [mso_esg_intra_esg_contract resource](/docs/providers/mso/r/esg_intra_esg_contract.html)
- [mso_esg_subnet_selector resource](/docs/providers/mso/r/esg_subnet_selector.html)
- [mso_esg_external_subnet_selector resource](/docs/providers/mso/r/esg_external_subnet_selector.html)
- [mso_esg data source](/docs/providers/mso/d/esg.html)
- [mso_schema_template_anp resource](/docs/providers/mso/r/schema_template_anp.html)
- [mso_schema_template_vrf resource](/docs/providers/mso/r/schema_template_vrf.html)

- [mso_esg_epg_selector resource](/docs/providers/mso/r/esg_epg_selector.html)

- [mso_esg_external_epg_selector resource](/docs/providers/mso/r/esg_external_epg_selector.html)

### External Documentation

- [Nexus Dashboard Endpoint Security Groups for ACI guide](https://www.cisco.com/c/en/us/td/docs/dcn/nd/4x/articles-411/esg-aci-multi-site.html)
- [NDO API reference](https://developer.cisco.com/docs/nexus-dashboard/latest/api-reference-orchestration-api-orchestration-api-overview/)
