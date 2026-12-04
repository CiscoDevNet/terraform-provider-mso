---
layout: "mso"
page_title: "MSO: mso_l3out_node_group_policy"
subcategory: "L3Out"
sidebar_current: "docs-mso-datasource-l3out_node_group_policy"
description: |-
  Reads a node group policy in an NDO L3Out template.
---

# mso_l3out_node_group_policy (Data Source)

Reads one named node group policy on an L3Out in Nexus Dashboard Orchestration (NDO).

- **Supported versions**: Nexus Dashboard 3.1+ (NDO 4.3+).

## API Information

- **Read**: `GET /mso/api/v1/templates/{template_id}` and select the parent L3Out by UUID and node group by name.

## GUI Information

In Nexus Dashboard 4.1+ (NDO 5.1+), choose **Manage > Orchestration > Tenant Templates > L3Out**. On earlier supported versions, choose **Configure > Tenant Templates > L3Out**. Open the template and L3Out, then select the node group policy.

## Example Usage

```terraform
data "mso_l3out_node_group_policy" "edge" {
  template_id = mso_l3out_node_group_policy.edge.template_id
  l3out_uuid  = mso_l3out_node_group_policy.edge.l3out_uuid
  name        = mso_l3out_node_group_policy.edge.name
}
```

See the [full node group example](https://github.com/CiscoDevNet/terraform-provider-mso/tree/develop/examples/l3out_node_group_policy) for details on how the node group relates to other Terraform resources and data sources.

## Schema

### Required

- `template_id` (String) The UUID of the L3Out template.
    - **API**: `templateId`.
- `l3out_uuid` (String) The UUID of the parent L3Out.
    - **API**: `l3outTemplate.l3outs[].uuid`.
- `name` (String) The node group policy name.
    - **API**: `l3outTemplate.l3outs[].nodeGroups[].name`.
    - **Validation**: Must contain at least one character.

### Read-Only

- `id` (String) The resource identifier in the form `{template_id}/{l3out_uuid}/{name}`.
- `description` (String) The node group description.
    - **API**: `l3outTemplate.l3outs[].nodeGroups[].description`.
- `node_routing_policy_uuid` (String) The UUID of the referenced tenant node routing policy.
    - **API**: `l3outTemplate.l3outs[].nodeGroups[].nodeRoutingPolicyRef`.
- `target_dscp` (String) The node group DSCP level.
    - **API**: `l3outTemplate.l3outs[].nodeGroups[].targetDscp`.
- `bfd_multi_hop` (Object) The multi-hop BFD authentication settings. Authentication keys cannot be read from NDO and are not exposed by this data source.
    - **API**: `l3outTemplate.l3outs[].nodeGroups[].bfdMultiHop`.
    - `enabled` (Boolean) Whether the multi-hop BFD authentication settings object exists in NDO.
        - **API**: Presence of `l3outTemplate.l3outs[].nodeGroups[].bfdMultiHop`.
    - `authentication_enabled` (Boolean) Whether BFD authentication is enabled.
        - **API**: `l3outTemplate.l3outs[].nodeGroups[].bfdMultiHop.authEnabled`.
    - `key_id` (Number) The authentication key ID.
        - **API**: `l3outTemplate.l3outs[].nodeGroups[].bfdMultiHop.keyID`.

## References

### Related Terraform Objects

- [mso_l3out resource](/docs/providers/mso/r/l3out.html)
- [mso_l3out_node_group_policy resource](/docs/providers/mso/r/l3out_node_group_policy.html)
- [mso_tenant_policies_l3out_node_routing_policy resource](/docs/providers/mso/r/tenant_policies_l3out_node_routing_policy.html)

### External Documentation

- [Cisco Nexus Dashboard 4.3.1 L3Out guide](https://www.cisco.com/c/en/us/td/docs/dcn/nd/4x/articles-431/external-connectivity-l3out.html)
- [NDO API reference](https://developer.cisco.com/docs/nexus-dashboard/latest/api-reference-orchestration-api-orchestration-api-overview/)
