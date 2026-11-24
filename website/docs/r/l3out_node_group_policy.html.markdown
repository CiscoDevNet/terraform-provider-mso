---
layout: "mso"
page_title: "MSO: mso_l3out_node_group_policy"
subcategory: "L3Out"
sidebar_current: "docs-mso-resource-l3out_node_group_policy"
description: |-
  Manages a node group policy in an NDO L3Out template.
---

# mso_l3out_node_group_policy (Resource)

Manages one named node group policy on an L3Out in Nexus Dashboard Orchestration (NDO). Create the parent L3Out and any referenced tenant node routing policy first.

- **Supported versions**: Nexus Dashboard 3.1+ (NDO 4.3+).

-> When managing node group policies with `mso_l3out_node_group_policy`, omit the `node_groups` argument from the [mso_l3out](/docs/providers/mso/r/l3out.html) resource for the same L3Out. Configuring both can cause `mso_l3out` to overwrite or remove node group policies managed by `mso_l3out_node_group_policy`.

## API Information

- **Create**: `GET /mso/api/v1/templates/{template_id}`, then `PATCH /mso/api/v1/templates/{template_id}` to add an entry under `l3outTemplate.l3outs[].nodeGroups`.
- **Read**: `GET /mso/api/v1/templates/{template_id}` and select the parent L3Out by UUID and node group by name.
- **Update**: `GET` the template, then `PATCH` the selected node group fields.
- **Delete**: `GET` the template, then `PATCH` to remove the selected node group.

## GUI Information

In Nexus Dashboard 4.1+ (NDO 5.1+), choose **Manage > Orchestration > Tenant Templates > L3Out**. On earlier supported versions, choose **Configure > Tenant Templates > L3Out**. Open the template and L3Out, then choose **+Create Node/Interface Group Policy > Node**, or select an existing node group to edit it.

## Example Usage

```terraform
resource "mso_l3out_node_group_policy" "edge" {
  template_id              = mso_l3out.example.template_id
  l3out_uuid               = mso_l3out.example.uuid
  name                     = "edge"
  description              = "Edge node group"
  node_routing_policy_uuid = mso_tenant_policies_l3out_node_routing_policy.example.uuid
  target_dscp              = "cs5"

  bfd_multi_hop = {
    enabled                = true
    authentication_enabled = true
    key_id                 = 7
    key                    = var.node_group_bfd_key
  }
}
```

See the [full node group example](https://github.com/CiscoDevNet/terraform-provider-mso/tree/develop/examples/l3out_node_group_policy) for details on how the node group relates to other Terraform resources and data sources.

## Schema

### Required

- `template_id` (String) The UUID of the existing L3Out template.
    - **API**: `templateId`.
    - **Force New**: `true`.
- `l3out_uuid` (String) The UUID of the parent L3Out.
    - **API**: `l3outTemplate.l3outs[].uuid`.
    - **Force New**: `true`.
- `name` (String) The unique node group policy name within its L3Out.
    - **API**: `l3outTemplate.l3outs[].nodeGroups[].name`.
    - **Validation**: Must contain at least one character.
    - **Force New**: `true`.

### Optional

- `description` (String) The node group description. Set to `""` to clear the description.
    - **API**: `l3outTemplate.l3outs[].nodeGroups[].description`.
- `node_routing_policy_uuid` (String) The UUID of the tenant node routing policy. Set to `""` to remove the node routing policy association.
    - **API**: `l3outTemplate.l3outs[].nodeGroups[].nodeRoutingPolicyRef`.
- `target_dscp` (String) The node group DSCP level.
    - **API**: `l3outTemplate.l3outs[].nodeGroups[].targetDscp`.
    - **Valid values**: `af11`, `af12`, `af13`, `af21`, `af22`, `af23`, `af31`, `af32`, `af33`, `af41`, `af42`, `af43`, `cs0` through `cs7`, `expedited_forwarding`, `voice_admit`, `unspecified`.
    - **NDO default**: `unspecified` when the field is absent on a new node group.
- `bfd_multi_hop` (Object) Multi-hop BFD authentication settings. Omit to preserve the settings, or configure `{}` or `enabled = false` to remove them. Configure BFD timers and administrative state in the referenced tenant node routing policy.
    - **API**: `l3outTemplate.l3outs[].nodeGroups[].bfdMultiHop`.
    - **Validation**: Other settings require `bfd_multi_hop.enabled = true`.
    - `enabled` (Boolean) Whether the multi-hop BFD authentication settings object is configured. This does not enable the BFD protocol or authentication.
        - **API**: Presence of `l3outTemplate.l3outs[].nodeGroups[].bfdMultiHop`.
        - **Provider default**: `false` when the `bfd_multi_hop` object is configured without `enabled`.
    - `authentication_enabled` (Boolean) Whether BFD authentication is enabled. Set to `false` to disable authentication.
        - **API**: `l3outTemplate.l3outs[].nodeGroups[].bfdMultiHop.authEnabled`.
        - **Provider default**: `false` when creating the `bfd_multi_hop` object without a configured or prior value.
    - `key_id` (Number) The BFD authentication key ID.
        - **API**: `l3outTemplate.l3outs[].nodeGroups[].bfdMultiHop.keyID`.
    - `key` (String, Sensitive) The BFD authentication key. Omit to preserve an existing key.
        - **API**: `l3outTemplate.l3outs[].nodeGroups[].bfdMultiHop.key.value`.

-> NDO returns an opaque key reference instead of the authentication key. The resource retains a configured key in Terraform state, but cannot recover it during import or verify external key changes. Key values configured while authentication is disabled are not evidence that NDO changed its stored key. Terraform state contains configured keys and must be protected accordingly.

### Read-Only

- `id` (String) The resource identifier in the form `{template_id}/{l3out_uuid}/{name}`.

## Importing

Import by L3Out template UUID, L3Out UUID, and node group name:

```shell
terraform import mso_l3out_node_group_policy.edge '<template_id>/<l3out_uuid>/edge'
```

Terraform 1.12 and later can also import with the managed resource identity:

```terraform
import {
  to = mso_l3out_node_group_policy.edge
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
- [mso_l3out_node_group_policy data source](/docs/providers/mso/d/l3out_node_group_policy.html)
- [mso_tenant_policies_l3out_node_routing_policy resource](/docs/providers/mso/r/tenant_policies_l3out_node_routing_policy.html)

### External Documentation

- [Cisco Nexus Dashboard 4.3.1 L3Out guide](https://www.cisco.com/c/en/us/td/docs/dcn/nd/4x/articles-431/external-connectivity-l3out.html)
- [NDO API reference](https://developer.cisco.com/docs/nexus-dashboard/latest/api-reference-orchestration-api-orchestration-api-overview/)
