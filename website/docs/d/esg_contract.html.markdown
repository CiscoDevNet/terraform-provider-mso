---
layout: "mso"
page_title: "MSO: mso_esg_contract Data Source"
subcategory: "Application Profiles"
sidebar_current: "docs-mso-data-source-esg_contract"
description: |-
  Reads an ESG contract relationship in a schema template.
---

# mso_esg_contract (Data Source)

Reads an ESG contract relationship in a schema template. The same contract can be associated with an ESG once as a provider and once as a consumer. The ESG and the referenced contract must already exist.

- **Supported versions**: Nexus Dashboard 4.1.1+ (NDO 5.1+).

## API Information

- **Read**: `GET /mso/api/v1/schemas/{schema_id}` and select the entry in `templates[].anps[].esgs[].contractRelationships[]`.

## GUI Information

An ESG is located in **Manage > Orchestration > Tenant Templates**. Open the schema and template, then select the ESG to view its contract settings.

## Example Usage

```terraform
data "mso_esg_contract" "example" {
  schema_id     = mso_esg.example.schema_id
  template_name = mso_esg.example.template_name
  anp_name      = mso_esg.example.anp_name
  esg_name      = mso_esg.example.name
  contract = {
    name = mso_schema_template_contract.example.contract_name
    type = "consumer"
  }
}
```

See the [full example](https://github.com/CiscoDevNet/terraform-provider-mso/tree/develop/examples/esg_contract) for the parent and reference lookups.

## Schema

### Required

- `schema_id` (String) The ID of the schema containing the ESG.
- `template_name` (String) The name of the schema template containing the ESG.
- `anp_name` (String) The name of the application network profile containing the ESG.
- `esg_name` (String) The name of the ESG.
- `contract` (Object) The referenced contract.
    - **API**: `templates[].anps[].esgs[].contractRelationships[].contractRef`.
    - `name` (String) The name of the referenced contract. Required.
    - `schema_id` (String) The ID of the schema containing the referenced contract. Defaults to the ESG's schema.
    - `template_name` (String) The name of the template containing the referenced contract. Defaults to the ESG's template.
    - `type` (String) The relationship of the ESG to the contract.
        - **API**: `templates[].anps[].esgs[].contractRelationships[].relationshipType`.
        - **Valid values**: `consumer`, `provider`.

### Read-Only

- `id` (String) The stable identifier composed of the ESG locator and effective contract identity.

## References

### Related Terraform Objects

- [mso_esg data source](/docs/providers/mso/d/esg.html)
- [mso_esg_contract resource](/docs/providers/mso/r/esg_contract.html)
- [mso_schema_template_contract resource](/docs/providers/mso/r/schema_template_contract.html)
