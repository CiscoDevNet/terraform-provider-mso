---
layout: "mso"
page_title: "MSO: mso_esg_contract"
subcategory: "Application Profiles"
sidebar_current: "docs-mso-resource-esg_contract"
description: |-
  Manages an ESG contract relationship in a schema template.
---

# mso_esg_contract (Resource)

Manages an ESG contract relationship in a schema template. The same contract can be associated with an ESG once as a provider and once as a consumer. The ESG and the referenced contract must already exist.

- **Supported versions**: Nexus Dashboard 4.1.1+ (NDO 5.1+).

-> Follow the [provider guidance on parallelism](https://registry.terraform.io/providers/CiscoDevNet/mso/latest/docs#limitations) when applying changes to multiple contract relationships on the same ESG.

## API Information

- **Read**: `GET /mso/api/v1/schemas/{schema_id}` and select the entry in `templates[].anps[].esgs[].contractRelationships[]`.
- **Create**: `PATCH /mso/api/v1/schemas/{schema_id}` with an `add` operation on the ESG's `contractRelationships` collection.
- **Delete**: `PATCH /mso/api/v1/schemas/{schema_id}` with a `remove` operation at the matching entry's current index.

## GUI Information

An ESG is located in **Manage > Orchestration > Tenant Templates**. Open the schema and template, then select the ESG to view its contract settings.

## Example Usage

```terraform
resource "mso_esg_contract" "example" {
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

Changing the ESG locator or the effective contract identity replaces the association. Omit the parent's `contracts` attribute when managing individual entries with this resource.

## Importing

```shell
terraform import mso_esg_contract.example '<schema_id>/<template_name>/<anp_name>/<esg_name>/<contract_schema_id>/<contract_template_name>/<relationship_type>/<contract_name>'
```

Terraform 1.12 and later also supports importing by resource identity.

```terraform
import {
  to = mso_esg_contract.example
  identity = {
    schema_id              = "<schema_id>"
    template_name          = "<template_name>"
    anp_name               = "<anp_name>"
    esg_name               = "<esg_name>"
    contract_schema_id     = "<contract_schema_id>"
    contract_template_name = "<contract_template_name>"
    contract_name          = "<contract_name>"
    relationship_type      = "consumer"
  }
}
```

## References

### Related Terraform Objects

- [mso_esg resource](/docs/providers/mso/r/esg.html)
- [mso_esg_contract data source](/docs/providers/mso/d/esg_contract.html)
- [mso_schema_template_contract resource](/docs/providers/mso/r/schema_template_contract.html)
