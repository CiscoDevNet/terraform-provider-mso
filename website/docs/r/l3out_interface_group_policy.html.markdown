---
layout: "mso"
page_title: "MSO: mso_l3out_interface_group_policy"
subcategory: "L3Out"
sidebar_current: "docs-mso-resource-l3out_interface_group_policy"
description: |-
  Manages an interface group policy on an L3Out in NDO.
---

# mso_l3out_interface_group_policy (Resource)

Manages one named interface group policy on an L3Out in Nexus Dashboard Orchestration (NDO). Create the parent L3Out and any referenced tenant policies first.

- **Supported versions**: Nexus Dashboard 3.1+ (NDO 4.3+).

-> When managing interface group policies with `mso_l3out_interface_group_policy`, omit the `interface_groups` argument from the [mso_l3out](/docs/providers/mso/r/l3out.html) resource for the same L3Out. Configuring both can cause `mso_l3out` to overwrite or remove interface group policies managed by `mso_l3out_interface_group_policy`.

## API Information

- **Create**: `GET /mso/api/v1/templates/{template_id}`, then `PATCH /mso/api/v1/templates/{template_id}` to add an entry under `l3outTemplate.l3outs[].interfaceGroups`.
- **Read**: `GET /mso/api/v1/templates/{template_id}` and select the parent L3Out by UUID and interface group by name.
- **Update**: `GET` the template, then `PATCH` the selected interface group fields.
- **Delete**: `GET` the template, then `PATCH` to remove the selected interface group.

## GUI Information

In Nexus Dashboard 4.1+ (NDO 5.1+), choose **Manage > Orchestration > Tenant Templates > L3Out**. On earlier supported versions, choose **Configure > Tenant Templates > L3Out**. Open the template and L3Out. Choose **+Create Node/Interface Group Policy > Interface** to create a policy, or select an existing interface group policy to edit it.

## Example Usage

```terraform
resource "mso_l3out_interface_group_policy" "edge" {
  template_id                   = mso_l3out.example.template_id
  l3out_uuid                    = mso_l3out.example.uuid
  name                          = "edge"
  description                   = "Edge interfaces"
  interface_routing_policy_uuid = mso_tenant_policies_l3out_interface_routing_policy.example.uuid
  custom_qos_policy_uuid        = mso_tenant_policies_custom_qos_policy.example.uuid
  qos_priority                  = "level6"

  netflow_monitor_uuids = {
    ipv4        = mso_tenant_policies_netflow_monitor.ipv4.uuid
    ipv6        = mso_tenant_policies_netflow_monitor.ipv6.uuid
    ce          = mso_tenant_policies_netflow_monitor.ce.uuid
    unspecified = mso_tenant_policies_netflow_monitor.unspecified.uuid
  }

  bfd = {
    enabled                = true
    authentication_enabled = true
    key_id                 = 20
    key                    = var.bfd_key
  }

  bfd_multi_hop = {
    enabled                = true
    authentication_enabled = true
    key_id                 = 30
    key                    = var.bfd_multi_hop_key
  }

  ospf = {
    enabled             = true
    authentication_type = "md5"
    key_id              = 10
    key                 = var.ospf_key
  }
}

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
    - **Force New**: `true`.
- `l3out_uuid` (String) UUID of the parent L3Out.
    - **API**: `l3outTemplate.l3outs[].uuid`.
    - **Force New**: `true`.
- `name` (String) The unique interface group policy name within its L3Out.
    - **API**: `l3outTemplate.l3outs[].interfaceGroups[].name`.
    - **Validation**: Must contain at least one character.
    - **Force New**: `true`.

### Optional

- `description` (String) Description of the interface group policy. Set to `""` to clear the description.
    - **API**: `l3outTemplate.l3outs[].interfaceGroups[].description`.
- `interface_routing_policy_uuid` (String) UUID of the tenant interface routing policy. Set to `""` to remove the interface routing policy association.
    - **API**: `l3outTemplate.l3outs[].interfaceGroups[].interfaceRoutingPolicyRef`.
- `custom_qos_policy_uuid` (String) UUID of the tenant custom QoS policy. Set to `""` to remove the custom QoS policy association.
    - **API**: `l3outTemplate.l3outs[].interfaceGroups[].qosRef`.
- `qos_priority` (String) QoS priority of the interface group.
    - **API**: `l3outTemplate.l3outs[].interfaceGroups[].qosPriority`.
    - **Valid values**: `level1` through `level6`, `unspecified`.
- `netflow_monitor_uuids` (Map of String) NetFlow monitor UUIDs keyed by traffic type. A configured map manages all monitor associations; remove a key to remove one association, or use `{}` to remove all associations.
    - **API**: `l3outTemplate.l3outs[].interfaceGroups[].netFlowMonitorRefs`.
    - **Valid keys**: `ipv4`, `ipv6`, `ce`, `unspecified`.
    - **Validation**: Monitor UUIDs must be nonempty; remove the map key to remove a monitor association.
- `bfd` (Object) Single-hop BFD authentication settings of the interface group. BFD administrative state and timers are configured in the referenced tenant interface routing policy. Omit the object to preserve its settings; `{}` or `enabled = false` removes the settings object.
    - **API**: `l3outTemplate.l3outs[].interfaceGroups[].bfd`.
    - **Validation**: Other settings require `bfd.enabled = true`. Credentials require effective `bfd.authentication_enabled = true`. Omit the flag to preserve an existing value; credentials cannot be supplied when that value is false or absent.
    - `enabled` (Boolean) Whether the single-hop BFD authentication settings object is configured. This does not enable the BFD protocol or authentication.
        - **API**: Presence of `l3outTemplate.l3outs[].interfaceGroups[].bfd`.
        - **Provider default**: `false` when the `bfd` object is configured without `enabled`.
    - `authentication_enabled` (Boolean) Whether BFD authentication is enabled.
        - **API**: `l3outTemplate.l3outs[].interfaceGroups[].bfd.authEnabled`.
    - `key_id` (Number) Authentication key ID.
        - **API**: `l3outTemplate.l3outs[].interfaceGroups[].bfd.keyID`.
    - `key` (String, Sensitive) Authentication key. Omit to retain a previously configured key.
        - **API**: `l3outTemplate.l3outs[].interfaceGroups[].bfd.key.value`.
- `bfd_multi_hop` (Object) Multi-hop BFD authentication settings of the interface group. BFD administrative state and timers are configured in the referenced tenant interface routing policy. Omit the object to preserve its settings; `{}` or `enabled = false` removes the settings object.
    - **API**: `l3outTemplate.l3outs[].interfaceGroups[].bfdMultiHop`.
    - **Validation**: Other settings require `bfd_multi_hop.enabled = true`. Credentials require effective `bfd_multi_hop.authentication_enabled = true`. Omit the flag to preserve an existing value; credentials cannot be supplied when that value is false or absent.
    - `enabled` (Boolean) Whether the multi-hop BFD authentication settings object is configured. This does not enable the BFD protocol or authentication.
        - **API**: Presence of `l3outTemplate.l3outs[].interfaceGroups[].bfdMultiHop`.
        - **Provider default**: `false` when the `bfd_multi_hop` object is configured without `enabled`.
    - `authentication_enabled` (Boolean) Whether BFD authentication is enabled.
        - **API**: `l3outTemplate.l3outs[].interfaceGroups[].bfdMultiHop.authEnabled`.
    - `key_id` (Number) Authentication key ID.
        - **API**: `l3outTemplate.l3outs[].interfaceGroups[].bfdMultiHop.keyID`.
    - `key` (String, Sensitive) Authentication key. Omit to retain a previously configured key.
        - **API**: `l3outTemplate.l3outs[].interfaceGroups[].bfdMultiHop.key.value`.
- `ospf` (Object) OSPF authentication settings of the interface group. Omit the object to preserve its settings; `{}` or `enabled = false` removes the settings object.
    - **API**: `l3outTemplate.l3outs[].interfaceGroups[].ospf`.
    - **Validation**: Other settings require `ospf.enabled = true`. Credentials require effective `ospf.authentication_type` to be `simple` or `md5`. Omit the mode to preserve an existing value; credentials cannot be supplied when that value is `none` or absent.
    - `enabled` (Boolean) Whether the OSPF authentication settings object is configured. This does not enable OSPF or authentication.
        - **API**: Presence of `l3outTemplate.l3outs[].interfaceGroups[].ospf`.
        - **Provider default**: `false` when the `ospf` object is configured without `enabled`.
    - `authentication_type` (String) OSPF authentication mode.
        - **API**: `l3outTemplate.l3outs[].interfaceGroups[].ospf.authType`.
        - **Valid values**: `none`, `simple`, `md5`.
    - `key_id` (Number) Authentication key ID.
        - **API**: `l3outTemplate.l3outs[].interfaceGroups[].ospf.keyID`.
    - `key` (String, Sensitive) Authentication key. Omit to retain a previously configured key.
        - **API**: `l3outTemplate.l3outs[].interfaceGroups[].ospf.key.value`.

-> NDO returns opaque authentication key references. Configured keys are retained in Terraform state, but cannot be recovered during import or verified after an external key change. Protect Terraform state because it contains configured keys.

### Read-Only

- `id` (String) Identifier in the format `{template_id}/{l3out_uuid}/{name}`.

## Importing

Import by L3Out template UUID, L3Out UUID, and interface group name:

```shell
terraform import mso_l3out_interface_group_policy.edge '<template_id>/<l3out_uuid>/edge'
```

Terraform 1.12 and later can also import with the managed resource identity:

```terraform
import {
  to = mso_l3out_interface_group_policy.edge
  identity = {
    template_id = "<template_id>"
    l3out_uuid  = "<l3out_uuid>"
    name        = "edge"
  }
}
```

## References

### Related Terraform Objects

- [mso_l3out resource](/docs/providers/mso/r/l3out.html)
- [mso_l3out_interface_group_policy data source](/docs/providers/mso/d/l3out_interface_group_policy.html)
- [mso_tenant_policies_l3out_interface_routing_policy resource](/docs/providers/mso/r/tenant_policies_l3out_interface_routing_policy.html)
- [mso_tenant_policies_custom_qos_policy resource](/docs/providers/mso/r/tenant_policies_custom_qos_policy.html)
- [mso_tenant_policies_netflow_monitor resource](/docs/providers/mso/r/tenant_policies_netflow_monitor.html)

### External Documentation

- [Cisco Nexus Dashboard 4.3.1 L3Out guide](https://www.cisco.com/c/en/us/td/docs/dcn/nd/4x/articles-431/external-connectivity-l3out.html)
- [NDO API reference](https://developer.cisco.com/docs/nexus-dashboard/latest/api-reference-orchestration-api-orchestration-api-overview/)
