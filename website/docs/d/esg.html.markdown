---
layout: "mso"
page_title: "MSO: mso_esg Data Source"
subcategory: "Application Profiles"
sidebar_current: "docs-mso-data-source-esg"
description: |-
  Reads an ESG from an MSO schema template.
---

# mso_esg (Data Source)

Reads one ESG by schema ID, template name, ANP name, and ESG name. The schema template, ANP, and ESG must already exist.

- **Supported versions**: Nexus Dashboard 4.1.1+ (NDO 5.1+).

## API Information

- **Read**: `GET /mso/api/v1/schemas/{schema_id}` and select the ESG by template name, ANP name, and ESG name.

## GUI Information

In Nexus Dashboard 4.1.1+ (NDO 5.1+), choose **Manage > Orchestration > Tenant Templates**. Open the schema and template, then select the ESG.

## Example Usage

```terraform
data "mso_esg" "example" {
  schema_id     = mso_esg.example.schema_id
  template_name = mso_esg.example.template_name
  anp_name      = mso_esg.example.anp_name
  name          = mso_esg.example.name
}
```

See the [full ESG example](https://github.com/CiscoDevNet/terraform-provider-mso/tree/develop/examples/esg) for the parent resource relationships.

## Schema

### Required

- `schema_id` (String) The ID of the schema containing the ESG.
    - **API**: schema `id`, request path `{schema_id}`.
- `template_name` (String) The name of the schema template containing the ESG.
    - **API**: `templates[].name`.
- `anp_name` (String) The name of the application network profile (ANP) containing the ESG.
    - **API**: `templates[].anps[].name`.
- `name` (String) The name of the ESG to select within that ANP.
    - **API**: `templates[].anps[].esgs[].name`.

### Optional

None.

### Read-Only

- `id` (String) The stable identifier composed of the schema ID, template name, ANP name, and ESG name.
- `display_name` (String) The display name of the ESG.
    - **API**: `templates[].anps[].esgs[].displayName`.
- `description` (String) The description of the ESG.
    - **API**: `templates[].anps[].esgs[].description`.
- `intra_esg` (String) The contract enforcement mode for traffic within the ESG.
    - **API**: `templates[].anps[].esgs[].intraEsg`.
- `shutdown` (Boolean) Whether the ESG is administratively shut down.
    - **API**: `templates[].anps[].esgs[].shutdown`.
- `preferred_group` (Boolean) Whether the ESG is included in the preferred group.
    - **API**: `templates[].anps[].esgs[].preferredGroup`.
- `annotations` (Map of String) The ESG annotations keyed by annotation key.
    - **API**: `templates[].anps[].esgs[].tagAnnotations[]`, using `tagKey` and `tagValue`.
- `contracts` (Set of Object) The contract relationships on the ESG.
    - **API**: `templates[].anps[].esgs[].contractRelationships[]`.
    - `name` (String) The name of the contract.
    - `schema_id` (String) The ID of the schema containing the contract.
    - `template_name` (String) The name of the template containing the contract.
    - `type` (String) The role of the ESG in the relationship.
- `intra_esg_contracts` (Set of Object) The contracts associated with communication within the ESG.
    - **API**: `templates[].anps[].esgs[].intraEsgContracts[]`.
    - `name` (String) The name of the contract.
    - `schema_id` (String) The ID of the schema containing the contract.
    - `template_name` (String) The name of the template containing the contract.
- `epg_selectors` (Set of Object) The EPG selectors on the ESG.
    - **API**: `templates[].anps[].esgs[].epgSelectors[]`.
    - `epg` (Object) The target reference.
        - `name` (String) The name of the target EPG.
        - `schema_id` (String) The ID of the schema defining the target.
        - `template_name` (String) The name of the template defining the target.
        - `anp_name` (String) The name of the ANP defining the target.
    - `description` (String) The description of the selector.
- `external_epg_selectors` (Set of Object) The external EPG selectors on the ESG.
    - **API**: `templates[].anps[].esgs[].extEpgSelectors[]`.
    - `external_epg` (Object) The target reference.
        - `name` (String) The name of the target external EPG.
        - `schema_id` (String) The ID of the schema defining the target.
        - `template_name` (String) The name of the template defining the target.
    - `description` (String) The description of the selector.
- `subnet_selectors` (Map of Object) The subnet selectors keyed by IP address or CIDR.
    - **API**: `templates[].anps[].esgs[].ipSubnetSelectors[]`. Map keys correspond to `ip`.
    - `description` (String) The description of the subnet selector.
- `external_subnet_selectors` (Map of Object) The external subnet selectors keyed by IP address or CIDR.
    - **API**: `templates[].anps[].esgs[].extSubnetSelectors[]`. Map keys correspond to `ip`.
    - `description` (String) The description of the external subnet selector.
    - `shared` (Boolean) Whether the external subnet selector is shared.
- `tag_selectors` (Set of Object) The tag selectors on the ESG.
    - **API**: `templates[].anps[].esgs[].tagSelectors[]`.
    - `key` (String) The tag key matched by the selector.
    - `operator` (String) The operator used to match the tag value.
    - `value` (String) The tag value matched by the selector.
    - `description` (String) The description of the tag selector.
- `vrf` (Object) The VRF associated with the ESG.
    - **API**: `templates[].anps[].esgs[].vrfRef`.
    - `name` (String) The name of the referenced VRF.
    - `schema_id` (String) The ID of the schema containing the referenced VRF.
    - `template_name` (String) The name of the schema template containing the referenced VRF.
- `deployment_immediacy` (String) The deployment immediacy of the ESG.
    - **API**: `templates[].anps[].esgs[].deploymentImmediacy`.

## References

### Related Terraform Objects

- [mso_esg_tag_selector data source](/docs/providers/mso/d/esg_tag_selector.html)
- [mso_esg resource](/docs/providers/mso/r/esg.html)
- [mso_esg_annotation data source](/docs/providers/mso/d/esg_annotation.html)
- [mso_esg_contract data source](/docs/providers/mso/d/esg_contract.html)
- [mso_esg_intra_esg_contract data source](/docs/providers/mso/d/esg_intra_esg_contract.html)

- [mso_esg_epg_selector data source](/docs/providers/mso/d/esg_epg_selector.html)

- [mso_esg_external_epg_selector data source](/docs/providers/mso/d/esg_external_epg_selector.html)
- [mso_esg_subnet_selector data source](/docs/providers/mso/d/esg_subnet_selector.html)
- [mso_esg_external_subnet_selector data source](/docs/providers/mso/d/esg_external_subnet_selector.html)

### External Documentation

- [Nexus Dashboard Endpoint Security Groups for ACI guide](https://www.cisco.com/c/en/us/td/docs/dcn/nd/4x/articles-411/esg-aci-multi-site.html)
- [NDO API reference](https://developer.cisco.com/docs/nexus-dashboard/latest/api-reference-orchestration-api-orchestration-api-overview/)
