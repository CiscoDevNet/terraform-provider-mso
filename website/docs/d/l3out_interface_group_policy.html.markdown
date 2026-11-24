---
layout: "mso"
page_title: "MSO: mso_l3out_interface_group_policy"
subcategory: "L3Out"
sidebar_current: "docs-mso-datasource-l3out_interface_group_policy"
description: |-
  Reads an interface group policy on an L3Out in NDO.
---

# mso_l3out_interface_group_policy (Data Source)

Reads one named interface group policy on an L3Out in Nexus Dashboard Orchestration (NDO). Authentication keys cannot be read from NDO and are not exposed by this data source.

- **Supported versions**: Nexus Dashboard 3.1+ (NDO 4.3+).

## API Information

- **Read**: `GET /mso/api/v1/templates/{template_id}` and select the parent L3Out by UUID and interface group by name.

## GUI Information

In Nexus Dashboard 4.1+ (NDO 5.1+), choose **Manage > Orchestration > Tenant Templates > L3Out**. On earlier supported versions, choose **Configure > Tenant Templates > L3Out**. Open the template and L3Out, then select the interface group policy.

## Example Usage

```terraform
data "mso_l3out_interface_group_policy" "edge" {
  template_id = mso_l3out_interface_group_policy.edge.template_id
  l3out_uuid  = mso_l3out_interface_group_policy.edge.l3out_uuid
  name        = mso_l3out_interface_group_policy.edge.name
}
```

See the [full interface group example](https://github.com/CiscoDevNet/terraform-provider-mso/tree/develop/examples/l3out_interface_group_policy) for details on how the interface group relates to other Terraform resources and data sources.

The full example requires Nexus Dashboard 4.1+ (NDO 5.1+) for the referenced NetFlow policies.

## Schema

### Required

- `template_id` (String) UUID of the L3Out template.
    - **API**: `templateId`.
- `l3out_uuid` (String) UUID of the parent L3Out.
    - **API**: `l3outTemplate.l3outs[].uuid`.
- `name` (String) The interface group policy name.
    - **API**: `l3outTemplate.l3outs[].interfaceGroups[].name`.
    - **Validation**: Must contain at least one character.

### Read-Only

- `id` (String) Identifier in the format `{template_id}/{l3out_uuid}/{name}`.
- `description` (String) Description of the interface group policy.
    - **API**: `l3outTemplate.l3outs[].interfaceGroups[].description`.
- `interface_routing_policy_uuid` (String) UUID of the tenant interface routing policy.
    - **API**: `l3outTemplate.l3outs[].interfaceGroups[].interfaceRoutingPolicyRef`.
- `custom_qos_policy_uuid` (String) UUID of the tenant custom QoS policy.
    - **API**: `l3outTemplate.l3outs[].interfaceGroups[].qosRef`.
- `qos_priority` (String) QoS priority of the interface group.
    - **API**: `l3outTemplate.l3outs[].interfaceGroups[].qosPriority`.
- `netflow_monitor_uuids` (Map of String) NetFlow monitor UUIDs keyed by traffic type.
    - **API**: `l3outTemplate.l3outs[].interfaceGroups[].netFlowMonitorRefs`.
- `bfd` (Object) Single-hop BFD authentication settings of the interface group.
    - **API**: `l3outTemplate.l3outs[].interfaceGroups[].bfd`.
    - `enabled` (Boolean) Whether the single-hop BFD authentication settings object is configured in NDO.
        - **API**: Presence of `l3outTemplate.l3outs[].interfaceGroups[].bfd`.
    - `authentication_enabled` (Boolean) Whether BFD authentication is enabled.
        - **API**: `l3outTemplate.l3outs[].interfaceGroups[].bfd.authEnabled`.
    - `key_id` (Number) Authentication key ID.
        - **API**: `l3outTemplate.l3outs[].interfaceGroups[].bfd.keyID`.
- `bfd_multi_hop` (Object) Multi-hop BFD authentication settings of the interface group.
    - **API**: `l3outTemplate.l3outs[].interfaceGroups[].bfdMultiHop`.
    - `enabled` (Boolean) Whether the multi-hop BFD authentication settings object is configured in NDO.
        - **API**: Presence of `l3outTemplate.l3outs[].interfaceGroups[].bfdMultiHop`.
    - `authentication_enabled` (Boolean) Whether BFD authentication is enabled.
        - **API**: `l3outTemplate.l3outs[].interfaceGroups[].bfdMultiHop.authEnabled`.
    - `key_id` (Number) Authentication key ID.
        - **API**: `l3outTemplate.l3outs[].interfaceGroups[].bfdMultiHop.keyID`.
- `ospf` (Object) OSPF authentication settings of the interface group.
    - **API**: `l3outTemplate.l3outs[].interfaceGroups[].ospf`.
    - `enabled` (Boolean) Whether the OSPF authentication settings object is configured in NDO.
        - **API**: Presence of `l3outTemplate.l3outs[].interfaceGroups[].ospf`.
    - `authentication_type` (String) OSPF authentication mode.
        - **API**: `l3outTemplate.l3outs[].interfaceGroups[].ospf.authType`.
    - `key_id` (Number) Authentication key ID.
        - **API**: `l3outTemplate.l3outs[].interfaceGroups[].ospf.keyID`.

## References

### Related Terraform Objects

- [mso_l3out resource](/docs/providers/mso/r/l3out.html)
- [mso_l3out_interface_group_policy resource](/docs/providers/mso/r/l3out_interface_group_policy.html)
- [mso_tenant_policies_l3out_interface_routing_policy resource](/docs/providers/mso/r/tenant_policies_l3out_interface_routing_policy.html)
- [mso_tenant_policies_custom_qos_policy resource](/docs/providers/mso/r/tenant_policies_custom_qos_policy.html)
- [mso_tenant_policies_netflow_monitor resource](/docs/providers/mso/r/tenant_policies_netflow_monitor.html)

### External Documentation

- [Cisco Nexus Dashboard 4.3.1 L3Out guide](https://www.cisco.com/c/en/us/td/docs/dcn/nd/4x/articles-431/external-connectivity-l3out.html)
- [NDO API reference](https://developer.cisco.com/docs/nexus-dashboard/latest/api-reference-orchestration-api-orchestration-api-overview/)
