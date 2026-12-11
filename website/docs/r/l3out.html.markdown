---
layout: "mso"
page_title: "MSO: mso_l3out"
subcategory: "L3Out"
sidebar_current: "docs-mso-resource-l3out"
description: |-
  Manages an L3Out in an NDO L3Out template.
---

# mso_l3out (Resource)

Manages one L3Out in a Nexus Dashboard Orchestration (NDO) L3Out template. Create an `mso_template` with `template_type = "l3out"` and an associated VRF first. The `mso_schema_template_l3out` resource manages the older schema-template representation.

- **Supported versions**: Nexus Dashboard 3.1+ (NDO 4.3+).

## API Information

- **Create**: `PATCH /mso/api/v1/templates/{template_id}` with an `add` operation under `l3outTemplate.l3outs`.
- **Read**: `GET /mso/api/v1/templates/{template_id}` and select the L3Out by UUID or name.
- **Update**: `GET` the current template, then `PATCH /mso/api/v1/templates/{template_id}` with changes to the selected L3Out.
- **Delete**: `GET` the current template, then `PATCH /mso/api/v1/templates/{template_id}` with a `remove` operation.
- **Channel topology**: Resolve the leaf nodes with `GET /mso/api/v1/pcsummary/site/{site_id}?uuid={uuid}` for a port channel or `GET /mso/api/v1/vpcsummary/site/{site_id}?uuid={uuid}` for a VPC.

## GUI Information

In Nexus Dashboard 4.1+ (NDO 5.1+), choose **Manage > Orchestration > Tenant Templates > L3Out**. On earlier supported versions, choose **Configure > Tenant Templates > L3Out**. Open the template, then choose **Create Object > L3Out** to create an L3Out, or select an existing L3Out to view or edit its settings.

## Example Usage

Replace the node keys, interface keys, and addresses with values for your site. Supply the `mso_fabric_resource_policies_virtual_port_channel_interface.example` resource for the VPC SVI. This example uses a VPC with `1/101` for side A and `1/102` for side B. Replace `external-physical` and `apps-vmware` with a physical domain and a VMware VMM domain that already exist on the fabric. [VPC interface resource](/docs/providers/mso/r/fabric_resource_policies_virtual_port_channel_interface.html)

The `node_groups` and `interface_groups` maps define the `edge` and `ospf` groups, respectively. The `node_group_policies` list on each node and the `interface_group` field on each interface reference groups by name.

```terraform
variable "bgp_peer_passwords" {
  description = "Optional BGP authentication passwords indexed by BGP peer map key."
  type        = map(string)
  default     = {}
  sensitive   = true
}

resource "mso_l3out" "example" {
  template_id                  = mso_template.l3out.id
  name                         = "example_l3out"
  description                  = "L3Out with BGP and OSPF"
  vrf_uuid                     = mso_schema_template_vrf.example.uuid
  l3_domain                    = mso_fabric_policies_l3_domain.example.name
  target_dscp                  = "unspecified"
  pim_enabled                  = true
  import_route_control_enabled = true
  originate_default_route      = "in_addition"

  node_groups = {
    edge = {
      description              = "Edge node group"
      node_routing_policy_uuid = mso_tenant_policies_l3out_node_routing_policy.example.uuid
      target_dscp              = "cs5"
      bgp_peers = {
        "192.0.2.2" = {
          remote_asn = 65005
          password   = lookup(var.bgp_peer_passwords, "192.0.2.2", null)
        }
      }
      bfd_multi_hop = {
        enabled                = true
        authentication_enabled = true
        key_id                 = 7
        key                    = var.node_group_bfd_key
      }
    }
  }

  interface_groups = {
    ospf = {
      interface_routing_policy_uuid = mso_tenant_policies_l3out_interface_routing_policy.example.uuid
      custom_qos_policy_uuid        = mso_tenant_policies_custom_qos_policy.example.uuid
      qos_priority                  = "level6"
      netflow_monitor_uuids = {
        ipv4        = mso_tenant_policies_netflow_monitor.ipv4.uuid
        ipv6        = mso_tenant_policies_netflow_monitor.ipv6.uuid
        ce          = mso_tenant_policies_netflow_monitor.ce.uuid
        unspecified = mso_tenant_policies_netflow_monitor.unspecified.uuid
      }
    }
  }

  nodes = {
    "1/101" = {
      node_router_id      = "192.0.2.101"
      node_group_policies = ["edge"]

      static_routes = {
        "192.0.2.128/25" = {
          description = "IPv4 service network"
          next_hops = {
            "198.51.100.2" = {
              administrative_distance = 1
            }
            "192.0.2.18" = {
              administrative_distance = 5
            }
          }
        }
        "2001:db8:20::/64" = {
          description = "IPv6 service network"
          next_hops = {
            "2001:db8:2::3" = {}
          }
        }
        "2001:db8:30::/64" = {
          next_hop_null = true
        }
      }

      routed_interfaces = {
        "eth1/2" = {
          ipv4_address    = "198.51.100.1/29"
          ipv6_address    = "2001:db8:2::1/64"
          mac             = "02:00:00:00:00:01"
          mtu             = "inherit"
          interface_group = "ospf"
          bgp_peers = {
            "198.51.100.2" = {
              remote_asn = 65001
              password   = lookup(var.bgp_peer_passwords, "198.51.100.2", null)
            }
            "2001:db8:2::3" = {
              remote_asn = 65002
            }
            "198.51.100.4,2001:db8:2::4" = {
              remote_asn = 65003
            }
          }
          secondary_ips = {
            "198.51.100.3/29"  = {}
            "2001:db8:2::2/64" = {}
          }
        }
        "eth1/5" = {
          ipv4_address    = "192.0.2.17/30"
          mac             = "02:00:00:00:00:05"
          mtu             = "inherit"
          interface_group = "ospf"
        }
      }

      routed_subinterfaces = {
        "eth1/3.vlan101" = {
          ipv4_address    = "198.51.100.9/30"
          mac             = "02:00:00:00:00:02"
          mtu             = "inherit"
          interface_group = "ospf"
          secondary_ips = {
            "198.51.100.10/30" = {}
          }
        }
      }

      svi_interfaces = {
        "eth1/4.vlan102" = {
          ipv4_address    = "198.51.100.13/30"
          mac             = "02:00:00:00:00:03"
          mtu             = "inherit"
          interface_group = "ospf"
          encapsulation = {
            scope = "local"
            mode  = "trunk"
          }
          secondary_ips = {
            "198.51.100.14/30" = {}
          }
        }
        "vpc.${mso_fabric_resource_policies_virtual_port_channel_interface.example.uuid}.vlan104" = {
          ipv4_address    = "192.0.2.9/29"
          ipv6_address    = "2001:db8:104::1/64"
          mac             = "02:00:00:00:00:06"
          mtu             = "inherit"
          interface_group = "ospf"
          encapsulation = {
            scope = "local"
            mode  = "trunk"
          }
          secondary_ips = {
            "192.0.2.11/29" = {}
          }
          side_b = {
            ipv4_address = "192.0.2.10/29"
            ipv6_address = "2001:db8:104::2/64"
            secondary_ips = {
              "192.0.2.12/29" = {}
            }
          }
        }
      }

      floating_svi_interfaces = {
        "vlan103" = {
          ipv4_address    = "203.0.113.1/25"
          mac             = "02:00:00:00:00:04"
          mtu             = "inherit"
          interface_group = "ospf"
          encapsulation = {
            scope = "local"
            mode  = "trunk"
          }
          secondary_ips = {
            "203.0.113.2/25" = {}
          }
          path_attributes = {
            physical = {
              "external-physical" = {
                ipv4_address = "203.0.113.3/25"
                secondary_ips = {
                  "203.0.113.4/25" = {}
                }
              }
            }
            vmm = {
              vmware = {
                "apps-vmware" = {
                  ipv4_address = "203.0.113.5/25"
                }
              }
            }
          }
        }
      }
    }

    "1/102" = {
      node_router_id      = "192.0.2.102"
      node_group_policies = ["edge"]

      floating_svi_interfaces = {
        "vxlan5000" = {
          ipv4_address    = "203.0.113.129/25"
          mac             = "02:00:00:00:00:07"
          mtu             = "inherit"
          interface_group = "ospf"
          encapsulation = {
            scope = "local"
            mode  = "trunk"
          }
        }
      }
    }
  }

  route_maps = {
    inbound_uuid                            = mso_tenant_policies_route_map_policy_route_control.inbound.uuid
    outbound_uuid                           = mso_tenant_policies_route_map_policy_route_control.outbound.uuid
    interleak_uuid                          = mso_tenant_policies_route_map_policy_route_control.interleak.uuid
    static_route_redistribution_uuid        = mso_tenant_policies_route_map_policy_route_control.static_redistribution.uuid
    connected_route_redistribution_uuid     = mso_tenant_policies_route_map_policy_route_control.connected_redistribution.uuid
    attached_host_route_redistribution_uuid = mso_tenant_policies_route_map_policy_route_control.attached_host_redistribution.uuid
  }

  annotations = {
    owner   = "network"
    purpose = "external-routing"
  }

  bgp = {
    enabled                   = true
    route_dampening_ipv4_uuid = mso_tenant_policies_route_map_policy_route_control.dampening_ipv4.uuid
    route_dampening_ipv6_uuid = mso_tenant_policies_route_map_policy_route_control.dampening_ipv6.uuid
  }

  ospf = {
    enabled                                       = true
    area_id                                       = "0.0.0.10"
    area_type                                     = "regular"
    cost                                          = 1
    originate_default_route_always                = false
    send_redistributed_lsa                        = true
    originate_summary_lsa                         = true
    suppress_forwarding_address_in_translated_lsa = false
  }
}
```

See the [full L3Out example](https://github.com/CiscoDevNet/terraform-provider-mso/tree/develop/examples/l3out) for details on how the L3Out relates to other Terraform resources and data sources.

Run the full example on Nexus Dashboard 4.1 through 4.3 (NDO 5.1 through 5.3). Route-map contexts and separate match-rule and set-rule policies require NDO 5.1 or later. The example creates a tenant using `mso_tenant`, which supports tenant creation through NDO 5.3. On NDO versions before 5.1, reference existing route-map policy UUIDs. [Tenant resource](/docs/providers/mso/r/tenant.html)

Set `MSO_URL`, `MSO_USERNAME`, and `MSO_PASSWORD` in the environment. Supply the site name and multi-hop BFD key through `site_name` and `node_group_bfd_key`. The full example enables a single physical routed interface when you set `routed_interface`. Supply the node key, path, router ID, MAC address, and primary IPv4 address with prefix. You can also supply an IPv6 address, secondary addresses, static routes, and BGP peers. Index passwords in the sensitive `bgp_peer_passwords` variable by the exact peer key, including both addresses for a dual-stack peer.

## Schema

### Required

- `template_id` (String) The UUID of the existing L3Out template.
    - **API**: `templateId`.
    - **Force New**: `true`.
- `name` (String) The name of the L3Out.
    - **API**: `l3outTemplate.l3outs[].name`.
- `vrf_uuid` (String) The UUID of the VRF associated with the L3Out.
    - **API**: `l3outTemplate.l3outs[].vrfRef`.

### Optional

- `description` (String) The description of the L3Out. Set to `""` to clear the description.
    - **API**: `l3outTemplate.l3outs[].description`.
- `l3_domain` (String) The name of the L3 domain associated with the L3Out. Set to `""` to remove the L3 domain association.
    - **API**: `l3outTemplate.l3outs[].l3domain`.
- `target_dscp` (String) The target DSCP for traffic leaving the L3Out.
    - **API**: `l3outTemplate.l3outs[].targetDscp`.
    - **Valid values**: `af11`, `af12`, `af13`, `af21`, `af22`, `af23`, `af31`, `af32`, `af33`, `af41`, `af42`, `af43`, `cs0` through `cs7`, `expedited_forwarding`, `voice_admit`, `unspecified`.
    - **NDO default**: `unspecified` when the field is absent on a new L3Out.
- `pim_enabled` (Boolean) Whether PIM is enabled on the L3Out.
    - **API**: `l3outTemplate.l3outs[].pim`.
    - **NDO default**: `false` when the field is absent on a new L3Out.
- `import_route_control_enabled` (Boolean) Whether import route control is enabled on the L3Out.
    - **API**: `l3outTemplate.l3outs[].importRouteControl`.
    - **NDO default**: `false` when the field is absent on a new L3Out.
- `originate_default_route` (String) The default-route origination mode for BGP or OSPF. Set to `""` to disable default-route origination.
    - **API**: `l3outTemplate.l3outs[].defaultRouteLeak.originateDefaultRoute`.
    - **Valid values**: `only`, `in_addition`.
    - **Validation**: Must be set to `only` or `in_addition` when `ospf.originate_default_route_always = true` is configured.
- `route_maps` (Object) References to route-map policies for L3Out route control. Each UUID is optional and computed; omit a field to preserve its current value.
    - `inbound_uuid` (String) Inbound route-map policy UUID for the L3Out. Set to `""` to remove the inbound route-map policy association.
        - **API**: `l3outTemplate.l3outs[].importRouteMapRef`.
        - **Validation**: A nonempty reference requires import route control to be enabled. Clear the reference before disabling import route control or clear it in the same apply.
    - `outbound_uuid` (String) Outbound route-map policy UUID. Set to `""` to remove the outbound route-map policy association.
        - **API**: `l3outTemplate.l3outs[].exportRouteMapRef`.
    - `interleak_uuid` (String) Interleak route-map policy UUID. Set to `""` to remove the interleak route-map policy association.
        - **API**: `l3outTemplate.l3outs[].advancedRouteMapRefs.interleakRef`.
    - `static_route_redistribution_uuid` (String) Static-route redistribution route-map policy UUID. Set to `""` to remove the static-route redistribution route-map policy association.
        - **API**: `l3outTemplate.l3outs[].advancedRouteMapRefs.staticRouteRedistRef`.
    - `connected_route_redistribution_uuid` (String) Connected-route redistribution route-map policy UUID. Set to `""` to remove the connected-route redistribution route-map policy association.
        - **API**: `l3outTemplate.l3outs[].advancedRouteMapRefs.connectedRouteRedistRef`.
    - `attached_host_route_redistribution_uuid` (String) Attached-host-route redistribution route-map policy UUID. Set to `""` to remove the attached-host-route redistribution route-map policy association.
        - **API**: `l3outTemplate.l3outs[].advancedRouteMapRefs.attachedHostRouteRedistRef`.
- `bgp` (Object) The BGP protocol settings for the L3Out. Omitting the block preserves BGP and its route-dampening policy associations.
    - **Validation**: Non-empty dampening UUIDs require `bgp.enabled = true`.
    - `enabled` (Boolean) Whether BGP is enabled. Set to `false`, or configure `bgp = {}`, to disable BGP and remove both route-dampening policy associations.
        - **API**: `l3outTemplate.l3outs[].routingProtocol`.
        - **Provider default**: `false` when the `bgp` object is configured without `enabled`.
    - `route_dampening_ipv4_uuid` (String) IPv4 route-dampening route-map policy UUID. Omit while BGP remains enabled to preserve the association. Set to `""` to remove the IPv4 route-dampening route-map policy association.
        - **API**: `l3outTemplate.l3outs[].advancedRouteMapRefs.routeDampeningV4Ref`.
    - `route_dampening_ipv6_uuid` (String) IPv6 route-dampening route-map policy UUID. Omit while BGP remains enabled to preserve the association. Set to `""` to remove the IPv6 route-dampening route-map policy association.
        - **API**: `l3outTemplate.l3outs[].advancedRouteMapRefs.routeDampeningV6Ref`.
- `ospf` (Object) The OSPF routing and area settings for the L3Out.
    - `enabled` (Boolean) Whether OSPF is enabled.
        - **API**: `l3outTemplate.l3outs[].routingProtocol`.
        - **Provider default**: `false` when the `ospf` object is configured without `enabled`.
        - **Validation**: `ospf.area_id` and `ospf.area_type` are required when `ospf.enabled` is true; other OSPF settings require `ospf.enabled` to be true.
    - `area_id` (String) The OSPF area ID.
        - **API**: `l3outTemplate.l3outs[].ospfAreaConfig.id`.
        - **Validation**: Required when `ospf.enabled` is true.
    - `area_type` (String) The OSPF area type.
        - **API**: `l3outTemplate.l3outs[].ospfAreaConfig.areaType`.
        - **Valid values**: `regular`, `stub`, `nssa`.
        - **Validation**: Required when `ospf.enabled` is true.
    - `cost` (Number) The cost assigned to the OSPF area.
        - **API**: `l3outTemplate.l3outs[].ospfAreaConfig.cost`.
        - **NDO default**: `1` when OSPF is enabled and no configured or prior value is available.
    - `originate_default_route_always` (Boolean) Whether OSPF advertises the default route even when it is absent from the routing table.
        - **API**: `l3outTemplate.l3outs[].defaultRouteLeak.always`.
        - **Provider default**: `false` when OSPF is enabled and no configured or prior value is available.
        - **Validation**: True requires `originate_default_route` explicitly set to `only` or `in_addition`.
    - `send_redistributed_lsa` (Boolean) Whether OSPF sends redistributed LSAs.
        - **API**: `l3outTemplate.l3outs[].ospfAreaConfig.control.redistribute`.
        - **NDO default**: `false` when no configured or prior value is available.
    - `originate_summary_lsa` (Boolean) Whether OSPF originates summary LSAs.
        - **API**: `l3outTemplate.l3outs[].ospfAreaConfig.control.originate`.
        - **NDO default**: `false` when no configured or prior value is available.
    - `suppress_forwarding_address_in_translated_lsa` (Boolean) Whether OSPF suppresses the forwarding address in translated LSAs.
        - **API**: `l3outTemplate.l3outs[].ospfAreaConfig.control.suppressFA`.
        - **NDO default**: `false` when no configured or prior value is available.
- `annotations` (Map of String) The L3Out annotations, keyed by annotation key. When configured, this map defines all annotations on the L3Out: annotation keys not included in the map are removed during apply. Set to `{}` to remove all annotations. To manage annotations individually, omit this attribute and use [mso_l3out_annotation](/docs/providers/mso/r/l3out_annotation.html) resources.
    - **API**: `l3outTemplate.l3outs[].tagAnnotations[]`, using `tagKey` and `tagValue`.
    - **Validation**: Keys and values must be nonempty, and values cannot be null. Different keys can have the same value.

- `node_groups` (Map of Object) Node group policies on the L3Out, keyed by policy name. When configured, this map defines all node group policies on the L3Out: policy names not included in the map are removed during apply. Set to `{}` to remove all node group policies. To manage node group policies individually, omit this attribute and use [mso_l3out_node_group_policy](/docs/providers/mso/r/l3out_node_group_policy.html) resources.
    - **API**: `l3outTemplate.l3outs[].nodeGroups[]`.
    - **Validation**: Policy names must contain at least one character and map values cannot be null.
    - `description` (String) The node group description. Set to `""` to clear the description.
        - **API**: `l3outTemplate.l3outs[].nodeGroups[].description`.
    - `node_routing_policy_uuid` (String) The tenant node routing policy UUID. Set to `""` to remove the node routing policy association.
        - **API**: `l3outTemplate.l3outs[].nodeGroups[].nodeRoutingPolicyRef`.
    - `bgp_peers` (Map of Object) BGP peers of the node group, keyed by IP address or by an IPv4 and IPv6 pair. Omit this map to preserve existing peers or set it to `{}` to remove them.
        - **API**: `l3outTemplate.l3outs[].nodeGroups[].bgpPeers[]`.
        - See [BGP peer attributes](#bgp-peer-attributes) for the peer fields.
    - `target_dscp` (String) The node group DSCP level.
        - **API**: `l3outTemplate.l3outs[].nodeGroups[].targetDscp`.
        - **Valid values**: `af11`, `af12`, `af13`, `af21`, `af22`, `af23`, `af31`, `af32`, `af33`, `af41`, `af42`, `af43`, `cs0` through `cs7`, `expedited_forwarding`, `voice_admit`, `unspecified`.
        - **NDO default**: `unspecified` when the field is absent on a new node group.
    - `bfd_multi_hop` (Object) Multi-hop BFD authentication settings. Omit to preserve the settings, or configure `{}` or `enabled = false` to remove them. BFD timers and administrative state are configured in the referenced tenant node routing policy.
        - **API**: `l3outTemplate.l3outs[].nodeGroups[].bfdMultiHop`.
        - **Validation**: Other settings require `node_groups["<name>"].bfd_multi_hop.enabled = true`.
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

-> NDO returns opaque authentication key references. Configured node-group keys are retained in Terraform state, but cannot be recovered during import or verified after an external key change. Key values configured while authentication is disabled are not evidence that NDO changed its stored key. Protect Terraform state because it contains configured keys.

- `interface_groups` (Map of Object) Interface group policies on the L3Out, keyed by policy name. When configured, this map defines all interface group policies on the L3Out: policy names not included in the map are removed during apply. Set to `{}` to remove all interface group policies. To manage interface group policies individually, omit this attribute and use [mso_l3out_interface_group_policy](/docs/providers/mso/r/l3out_interface_group_policy.html) resources.
    - **API**: `l3outTemplate.l3outs[].interfaceGroups[]`.
    - **Validation**: Policy names must contain at least one character and map values cannot be null.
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
        - **Validation**: Other settings require `interface_groups["<name>"].bfd.enabled = true`. Credentials require effective `interface_groups["<name>"].bfd.authentication_enabled = true`. Omit the flag to preserve an existing value; credentials cannot be supplied when that value is false or absent.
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
        - **Validation**: Other settings require `interface_groups["<name>"].bfd_multi_hop.enabled = true`. Credentials require effective `interface_groups["<name>"].bfd_multi_hop.authentication_enabled = true`. Omit the flag to preserve an existing value; credentials cannot be supplied when that value is false or absent.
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
        - **Validation**: Other settings require `interface_groups["<name>"].ospf.enabled = true`. Credentials require effective `interface_groups["<name>"].ospf.authentication_type` to be `simple` or `md5`. Omit the mode to preserve an existing value; credentials cannot be supplied when that value is `none` or absent.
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

-> NDO returns opaque authentication key references. Configured interface-group keys are retained in Terraform state, but cannot be recovered during import or verified after an external key change. Protect Terraform state because it contains configured keys.

- `nodes` (Map of Object) The L3Out nodes, interfaces, and static routes. When configured, this map defines all nodes on the L3Out. Omit this attribute or set it to `null` to preserve the hierarchy. Set it to `{}` to remove all nodes and their descendants.
    - **API**: `l3outTemplate.l3outs[].nodes[]` and the interface arrays documented below.
    - **Valid keys**: `<pod_id>/<node_id>` (for example, `1/101`). The pod and node IDs must be positive decimals without leading zeros.
    - The `<path>` for a physical interface uses `eth<slot>/<port>` with additional `/` segments for breakout ports, such as `eth1/2/1`. Each number must be a positive decimal without leading zeros. Channel references use lowercase, hyphenated UUIDs. VLAN IDs range from 1 through 4094, and VXLAN VNIs range from 5000 through 16777215. Use decimal encapsulation values without leading zeros.
    - **Validation**: The leaf and the interface identified by the physical path or channel UUID must exist in the selected site.
    - Include at least one interface for each new node. A VPC SVI counts for both leaves. During apply, the provider checks that interfaces reference nodes that remain in the configuration. NDO rejects removing the last interface from a retained node, including a node with static routes. Remove a node key to delete that node and its descendants.
    - Omit an interface map or set it to `null` to preserve the interfaces of that type on the node. Set the map to `{}` to remove all interfaces of that type from the node. Removing an interface also removes its nested addresses and peers.
    - Set an interface address to `""` to clear it, and keep the addresses required by NDO for that interface.
    - `node_router_id` (String) The router ID of the node.
        - **API**: `l3outTemplate.l3outs[].nodes[].routerID`.
    - `node_group_policies` (List of String) The names of the L3Out node group policies associated with the node. Use the group keys for policies defined in `node_groups`. Set to `[]` to remove all associations.
        - **API**: `l3outTemplate.l3outs[].nodes[].nodeGroups` or legacy `group`.
        - Multiple policies require Nexus Dashboard 4.2+ (NDO 5.2+). Both leaves of a VPC SVI must have the same set of node group policies.
    - `node_loopback_ip` (String) The explicit loopback IP address of the node. Set to `""` to clear the address.
        - **API**: `l3outTemplate.l3outs[].nodes[].loopbackIPs[]`.
    - `use_router_id_as_loopback` (Boolean) Whether the router ID is used as the loopback address. Set to `false` when switching from the router ID to an explicit loopback IP.
        - **API**: `l3outTemplate.l3outs[].nodes[].useRouteIDAsLoopback`.
    - `static_routes` (Map of Object) Static routes keyed by canonical IPv4 or IPv6 destination prefix, such as `203.0.113.0/24` or `2001:db8:20::/64`. Omit this map to preserve existing routes or set it to `{}` to remove them.
        - **API**: `l3outTemplate.l3outs[].nodes[].staticRoutes[]`.
        - `description` (String) Description of the route. Set to `""` to clear it.
            - **API**: `staticRoutes[].description`.
        - `administrative_distance` (Number) Fallback administrative distance of the route.
            - **API**: `staticRoutes[].fallbackPref`.
            - **Provider default**: `1` on new routes.
        - `bfd_tracking` (Boolean) Whether the route uses BFD tracking.
            - **API**: `staticRoutes[].enableBFDTracking`.
            - **Provider default**: `false` on new routes.
        - `track_policy_uuid` (String) UUID of the IPSLA track list. Set to `""` to remove the association.
            - **API**: `staticRoutes[].trackPolicyRef`.
        - `next_hop_null` (Boolean) Whether the route uses the Null0 next hop.
            - **API**: `staticRoutes[].nullNextHop`.
            - **Provider default**: `false` on new routes.
        - `next_hops` (Map of Object) Next hops keyed by canonical IPv4 or IPv6 address, without a prefix length. Omit this map to preserve existing next hops or set it to `{}` to remove them.
            - **API**: `staticRoutes[].nextHops[]`.
            - `description` (String) Description of the next hop. Set to `""` to clear it.
                - **API**: `nextHops[].description`.
            - `administrative_distance` (Number) Administrative preference of the next hop.
                - **API**: `nextHops[].preference`.
                - **Provider default**: `0` on new next hops.
            - `monitoring_policy_uuid` (String) UUID of the IPSLA monitoring policy. Set to `""` to remove the association.
                - **API**: `nextHops[].monitoringPolicyRef`.
    - `routed_interfaces` (Map of Object) The routed interfaces of the node.
        - **API**: `l3outTemplate.l3outs[].interfaces[]`.
        - **Valid keys**:
            - `<path>` for a physical interface, such as `eth1/2` or `eth1/2/1` for a breakout port.
            - `pc.<uuid>` for a port channel.
        - `bgp_peers` (Map of Object) BGP peers of the routed interface, keyed by IP address or by an IPv4 and IPv6 pair. Omit this map to preserve existing peers or set it to `{}` to remove them.
            - **API**: `l3outTemplate.l3outs[].interfaces[].bgpPeers[]`.
            - See [BGP peer attributes](#bgp-peer-attributes) for the peer fields.
        - `ipv4_address` (String) The primary IPv4 address and prefix.
            - **API**: `l3outTemplate.l3outs[].interfaces[].addresses.primaryV4`.
        - `ipv6_address` (String) The primary IPv6 address and prefix.
            - **API**: `l3outTemplate.l3outs[].interfaces[].addresses.primaryV6`.
        - `ipv6_link_local_address` (String) The IPv6 link-local address.
            - **API**: `l3outTemplate.l3outs[].interfaces[].addresses.linkLocalV6`.
        - `ipv6_dad` (Boolean) Whether IPv6 duplicate address detection is enabled.
            - **API**: `l3outTemplate.l3outs[].interfaces[].addresses.ipV6DAD`.
        - `secondary_ips` (Map of Object) The secondary IPv4 or IPv6 addresses keyed by address with an optional prefix. A configured map defines all secondary addresses for its parent. Omit it to preserve existing addresses or set it to `{}` to remove them.
            - **API**: `l3outTemplate.l3outs[].interfaces[].addresses.secondary[]`.
            - `dhcp_relay` (Boolean) Whether DHCP relay is enabled.
                - **API**: `l3outTemplate.l3outs[].interfaces[].addresses.secondary[].dhcpRelay`.
            - `nd_ra_prefix` (Boolean) Whether IPv6 Neighbor Discovery advertises the prefix.
                - **API**: `l3outTemplate.l3outs[].interfaces[].addresses.secondary[].v6RAPrefix`.
            - `ipv6_dad` (Boolean) Whether IPv6 duplicate address detection is enabled.
                - **API**: `l3outTemplate.l3outs[].interfaces[].addresses.secondary[].ipV6DAD`.
        - `interface_group` (String) The name of the L3Out interface group associated with the interface. Use the group key for a policy defined in `interface_groups`.
            - **API**: `l3outTemplate.l3outs[].interfaces[].group`.
        - `mac` (String) The MAC address of the interface. Supply the intended MAC address when creating a physical routed interface.
            - **API**: `l3outTemplate.l3outs[].interfaces[].mac`.
        - `mtu` (String) The MTU of the interface, or `inherit` to use the fabric MTU.
            - **API**: `l3outTemplate.l3outs[].interfaces[].mtu`.
        - `target_dscp` (String) The target DSCP for traffic leaving the interface.
            - **API**: `l3outTemplate.l3outs[].interfaces[].targetDscp`.
            - **Valid values**: `af11`, `af12`, `af13`, `af21`, `af22`, `af23`, `af31`, `af32`, `af33`, `af41`, `af42`, `af43`, `cs0` through `cs7`, `expedited_forwarding`, `voice_admit`, `unspecified`.
        - `ptp` (Object) The Precision Time Protocol (PTP) settings of the interface. Omit this object to preserve the settings. Set it to `{}` to clear them.
            - **API**: `l3outTemplate.l3outs[].interfaces[].ptpConfig`.
            - `mode` (String) The PTP mode.
                - **API**: `l3outTemplate.l3outs[].interfaces[].ptpConfig.mode`.
                - **Valid values**: `multicast_dynamic`, `multicast_master`, `unicast_master`.
            - `source_address` (String) The PTP source IP address.
                - **API**: `l3outTemplate.l3outs[].interfaces[].ptpConfig.srcIP`.
            - `unicast_destinations` (List of String) The PTP unicast destination IP addresses. Set to `[]` to clear them.
                - **API**: `l3outTemplate.l3outs[].interfaces[].ptpConfig.destIPs`.
            - `user_profile_uuid` (String) The UUID of the PTP user profile.
                - **API**: `l3outTemplate.l3outs[].interfaces[].ptpConfig.ptpProfileRef`.
        - `micro_bfd` (Object) The micro-BFD settings for a routed port channel. Omit this object to preserve the settings. Set it to `{}` to disable micro-BFD.
            - **API**: `l3outTemplate.l3outs[].interfaces[].microBfd`.
            - `enabled` (Boolean) Whether micro-BFD is enabled. Set to `true` to configure the address or timer, or to `false` to disable micro-BFD.
                - **API**: Presence of `l3outTemplate.l3outs[].interfaces[].microBfd`.
            - `address` (String) The micro-BFD IP address.
                - **API**: `l3outTemplate.l3outs[].interfaces[].microBfd.address`.
            - `start_timer` (Number) The micro-BFD start timer.
                - **API**: `l3outTemplate.l3outs[].interfaces[].microBfd.startTimer`.
    - `routed_subinterfaces` (Map of Object) The routed subinterfaces of the node. Use separate port channels for routed interfaces and routed subinterfaces on the same L3Out.
        - **API**: `l3outTemplate.l3outs[].subInterfaces[]`.
        - **Valid keys**:
            - `<path>.vlan<id>` or `<path>.vxlan<vni>` for a physical interface, such as `eth1/2.vlan100` or `eth1/2.vxlan5000`.
            - `pc.<uuid>.vlan<id>` or `pc.<uuid>.vxlan<vni>` for a port channel.
        - `bgp_peers` (Map of Object) BGP peers of the routed subinterface, keyed by IP address or by an IPv4 and IPv6 pair. Omit this map to preserve existing peers or set it to `{}` to remove them.
            - **API**: `l3outTemplate.l3outs[].subInterfaces[].bgpPeers[]`.
            - See [BGP peer attributes](#bgp-peer-attributes) for the peer fields.
        - `ipv4_address` (String) The primary IPv4 address and prefix.
            - **API**: `l3outTemplate.l3outs[].subInterfaces[].addresses.primaryV4`.
        - `ipv6_address` (String) The primary IPv6 address and prefix.
            - **API**: `l3outTemplate.l3outs[].subInterfaces[].addresses.primaryV6`.
        - `ipv6_link_local_address` (String) The IPv6 link-local address.
            - **API**: `l3outTemplate.l3outs[].subInterfaces[].addresses.linkLocalV6`.
        - `ipv6_dad` (Boolean) Whether IPv6 duplicate address detection is enabled.
            - **API**: `l3outTemplate.l3outs[].subInterfaces[].addresses.ipV6DAD`.
        - `secondary_ips` (Map of Object) The secondary IPv4 or IPv6 addresses keyed by address with an optional prefix. A configured map defines all secondary addresses for its parent. Omit it to preserve existing addresses or set it to `{}` to remove them.
            - **API**: `l3outTemplate.l3outs[].subInterfaces[].addresses.secondary[]`.
            - `dhcp_relay` (Boolean) Whether DHCP relay is enabled.
                - **API**: `l3outTemplate.l3outs[].subInterfaces[].addresses.secondary[].dhcpRelay`.
            - `nd_ra_prefix` (Boolean) Whether IPv6 Neighbor Discovery advertises the prefix.
                - **API**: `l3outTemplate.l3outs[].subInterfaces[].addresses.secondary[].v6RAPrefix`.
            - `ipv6_dad` (Boolean) Whether IPv6 duplicate address detection is enabled.
                - **API**: `l3outTemplate.l3outs[].subInterfaces[].addresses.secondary[].ipV6DAD`.
        - `interface_group` (String) The name of the L3Out interface group associated with the interface. Use the group key for a policy defined in `interface_groups`.
            - **API**: `l3outTemplate.l3outs[].subInterfaces[].group`.
        - `mac` (String) The MAC address of the interface.
            - **API**: `l3outTemplate.l3outs[].subInterfaces[].mac`.
        - `mtu` (String) The MTU of the interface, or `inherit` to use the fabric MTU.
            - **API**: `l3outTemplate.l3outs[].subInterfaces[].mtu`.
        - `target_dscp` (String) The target DSCP for traffic leaving the interface.
            - **API**: `l3outTemplate.l3outs[].subInterfaces[].targetDscp`.
            - **Valid values**: `af11`, `af12`, `af13`, `af21`, `af22`, `af23`, `af31`, `af32`, `af33`, `af41`, `af42`, `af43`, `cs0` through `cs7`, `expedited_forwarding`, `voice_admit`, `unspecified`.
        - `ptp` (Object) The Precision Time Protocol (PTP) settings of the interface. Omit this object to preserve the settings. Set it to `{}` to clear them.
            - **API**: `l3outTemplate.l3outs[].subInterfaces[].ptpConfig`.
            - `mode` (String) The PTP mode.
                - **API**: `l3outTemplate.l3outs[].subInterfaces[].ptpConfig.mode`.
                - **Valid values**: `multicast_dynamic`, `multicast_master`, `unicast_master`.
            - `source_address` (String) The PTP source IP address.
                - **API**: `l3outTemplate.l3outs[].subInterfaces[].ptpConfig.srcIP`.
            - `unicast_destinations` (List of String) The PTP unicast destination IP addresses. Set to `[]` to clear them.
                - **API**: `l3outTemplate.l3outs[].subInterfaces[].ptpConfig.destIPs`.
            - `user_profile_uuid` (String) The UUID of the PTP user profile.
                - **API**: `l3outTemplate.l3outs[].subInterfaces[].ptpConfig.ptpProfileRef`.
    - `svi_interfaces` (Map of Object) The SVIs of the node. For a VPC SVI, include both leaf nodes in `nodes` and configure the interface under side A.
        - **API**: `l3outTemplate.l3outs[].sviInterfaces[]`.
        - **Valid keys**:
            - `<path>.vlan<id>` or `<path>.vxlan<vni>` for a physical interface.
            - `pc.<uuid>.vlan<id>` or `pc.<uuid>.vxlan<vni>` for a port channel.
            - `vpc.<uuid>.vlan<id>` or `vpc.<uuid>.vxlan<vni>` for a VPC.
        - `bgp_peers` (Map of Object) BGP peers of the SVI, keyed by IP address or by an IPv4 and IPv6 pair. Omit this map to preserve existing peers or set it to `{}` to remove them.
            - **API**: `l3outTemplate.l3outs[].sviInterfaces[].bgpPeers[]`.
            - See [BGP peer attributes](#bgp-peer-attributes) for the peer fields.
        - `ipv4_address` (String) The primary IPv4 address and prefix.
            - **API**: `l3outTemplate.l3outs[].sviInterfaces[].addresses.primaryV4`.
        - `ipv6_address` (String) The primary IPv6 address and prefix.
            - **API**: `l3outTemplate.l3outs[].sviInterfaces[].addresses.primaryV6`.
        - `ipv6_link_local_address` (String) The IPv6 link-local address.
            - **API**: `l3outTemplate.l3outs[].sviInterfaces[].addresses.linkLocalV6`.
        - `ipv6_dad` (Boolean) Whether IPv6 duplicate address detection is enabled.
            - **API**: `l3outTemplate.l3outs[].sviInterfaces[].addresses.ipV6DAD`.
        - `secondary_ips` (Map of Object) The secondary IPv4 or IPv6 addresses keyed by address with an optional prefix. A configured map defines all secondary addresses for its parent. Omit it to preserve existing addresses or set it to `{}` to remove them.
            - **API**: `l3outTemplate.l3outs[].sviInterfaces[].addresses.secondary[]`.
            - `dhcp_relay` (Boolean) Whether DHCP relay is enabled.
                - **API**: `l3outTemplate.l3outs[].sviInterfaces[].addresses.secondary[].dhcpRelay`.
            - `nd_ra_prefix` (Boolean) Whether IPv6 Neighbor Discovery advertises the prefix.
                - **API**: `l3outTemplate.l3outs[].sviInterfaces[].addresses.secondary[].v6RAPrefix`.
            - `ipv6_dad` (Boolean) Whether IPv6 duplicate address detection is enabled.
                - **API**: `l3outTemplate.l3outs[].sviInterfaces[].addresses.secondary[].ipV6DAD`.
        - `interface_group` (String) The name of the L3Out interface group associated with the interface. Use the group key for a policy defined in `interface_groups`.
            - **API**: `l3outTemplate.l3outs[].sviInterfaces[].group`.
        - `mac` (String) The MAC address of the interface.
            - **API**: `l3outTemplate.l3outs[].sviInterfaces[].mac`.
        - `mtu` (String) The MTU of the interface, or `inherit` to use the fabric MTU.
            - **API**: `l3outTemplate.l3outs[].sviInterfaces[].mtu`.
        - `target_dscp` (String) The target DSCP for traffic leaving the interface.
            - **API**: `l3outTemplate.l3outs[].sviInterfaces[].targetDscp`.
            - **Valid values**: `af11`, `af12`, `af13`, `af21`, `af22`, `af23`, `af31`, `af32`, `af33`, `af41`, `af42`, `af43`, `cs0` through `cs7`, `expedited_forwarding`, `voice_admit`, `unspecified`.
        - `encapsulation` (Object) The encapsulation settings of the interface. Use the interface key to specify the encapsulation type and value.
            - `scope` (String) The encapsulation scope of the interface.
                - **API**: `l3outTemplate.l3outs[].sviInterfaces[].svi.encapScope`.
                - **Valid values**: `local`, `vrf`.
            - `mode` (String) The encapsulation mode of the interface.
                - **API**: `l3outTemplate.l3outs[].sviInterfaces[].svi.mode`.
                - **Valid values**: `access`, `trunk`, `trunk_native`.
        - `auto_state` (Boolean) Whether SVI autostate is enabled.
            - **API**: `l3outTemplate.l3outs[].sviInterfaces[].svi.autostate`.
        - `side_b` (Object) The addresses for side B of a VPC SVI. Configure side B's shared node settings in its own `nodes` entry.
            - **API**: `l3outTemplate.l3outs[].sviInterfaces[].sideBAddresses` for the addresses.
            - `ipv4_address` (String) The primary IPv4 address and prefix.
                - **API**: `l3outTemplate.l3outs[].sviInterfaces[].sideBAddresses.primaryV4`.
            - `ipv6_address` (String) The primary IPv6 address and prefix.
                - **API**: `l3outTemplate.l3outs[].sviInterfaces[].sideBAddresses.primaryV6`.
            - `ipv6_link_local_address` (String) The IPv6 link-local address.
                - **API**: `l3outTemplate.l3outs[].sviInterfaces[].sideBAddresses.linkLocalV6`.
            - `ipv6_dad` (Boolean) Whether IPv6 duplicate address detection is enabled.
                - **API**: `l3outTemplate.l3outs[].sviInterfaces[].sideBAddresses.ipV6DAD`.
            - `secondary_ips` (Map of Object) The secondary IPv4 or IPv6 addresses keyed by address with an optional prefix. A configured map defines all secondary addresses for its parent. Omit it to preserve existing addresses or set it to `{}` to remove them.
                - **API**: `l3outTemplate.l3outs[].sviInterfaces[].sideBAddresses.secondary[]`.
                - `dhcp_relay` (Boolean) Whether DHCP relay is enabled.
                    - **API**: `l3outTemplate.l3outs[].sviInterfaces[].sideBAddresses.secondary[].dhcpRelay`.
                - `nd_ra_prefix` (Boolean) Whether IPv6 Neighbor Discovery advertises the prefix.
                    - **API**: `l3outTemplate.l3outs[].sviInterfaces[].sideBAddresses.secondary[].v6RAPrefix`.
                - `ipv6_dad` (Boolean) Whether IPv6 duplicate address detection is enabled.
                    - **API**: `l3outTemplate.l3outs[].sviInterfaces[].sideBAddresses.secondary[].ipV6DAD`.
    - `floating_svi_interfaces` (Map of Object) The floating SVIs anchored to the node.
        - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[]`.
        - **Valid keys**: `vlan<id>` or `vxlan<vni>` (for example, `vlan200` or `vxlan5000`).
        - `bgp_peers` (Map of Object) BGP peers of the floating SVI, keyed by IP address or by an IPv4 and IPv6 pair. Omit this map to preserve existing peers or set it to `{}` to remove them.
            - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].bgpPeers[]`.
            - See [BGP peer attributes](#bgp-peer-attributes) for the peer fields.
        - `ipv4_address` (String) The primary IPv4 address and prefix.
            - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].addresses.primaryV4`.
        - `ipv6_address` (String) The primary IPv6 address and prefix.
            - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].addresses.primaryV6`.
        - `ipv6_link_local_address` (String) The IPv6 link-local address.
            - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].addresses.linkLocalV6`.
        - `ipv6_dad` (Boolean) Whether IPv6 duplicate address detection is enabled.
            - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].addresses.ipV6DAD`.
        - `secondary_ips` (Map of Object) The secondary IPv4 or IPv6 addresses keyed by address with an optional prefix. A configured map defines all secondary addresses for its parent. Omit it to preserve existing addresses or set it to `{}` to remove them.
            - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].addresses.secondary[]`.
            - `dhcp_relay` (Boolean) Whether DHCP relay is enabled.
                - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].addresses.secondary[].dhcpRelay`.
            - `nd_ra_prefix` (Boolean) Whether IPv6 Neighbor Discovery advertises the prefix.
                - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].addresses.secondary[].v6RAPrefix`.
            - `ipv6_dad` (Boolean) Whether IPv6 duplicate address detection is enabled.
                - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].addresses.secondary[].ipV6DAD`.
        - `interface_group` (String) The name of the L3Out interface group associated with the interface. Use the group key for a policy defined in `interface_groups`.
            - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].group`.
        - `mac` (String) The MAC address of the interface.
            - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].mac`.
        - `mtu` (String) The MTU of the interface, or `inherit` to use the fabric MTU.
            - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].mtu`.
        - `target_dscp` (String) The target DSCP for traffic leaving the interface.
            - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].targetDscp`.
            - **Valid values**: `af11`, `af12`, `af13`, `af21`, `af22`, `af23`, `af31`, `af32`, `af33`, `af41`, `af42`, `af43`, `cs0` through `cs7`, `expedited_forwarding`, `voice_admit`, `unspecified`.
        - `encapsulation` (Object) The encapsulation settings of the interface. Use the interface key to specify the encapsulation type and value.
            - `scope` (String) The encapsulation scope of the interface.
                - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].svi.encapScope`.
                - **Valid values**: `local`, `vrf`.
            - `mode` (String) The encapsulation mode of the interface.
                - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].svi.mode`.
                - **Valid values**: `access`, `trunk`, `trunk_native`.
        - `auto_state` (Boolean) Whether SVI autostate is enabled.
            - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].svi.autostate`.
        - `path_attributes` (Object) The floating SVI path settings grouped by physical and VMM domains. When configured, this object defines all path entries across both groups. Omit it to preserve all entries. Set it to `{}` to remove all entries.
            - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].svi.floatingPathAttributes[]`.
            - `physical` (Map of Object) The path settings keyed by physical domain name. Use a domain that exists on the site's APIC.
                - `ipv4_address` (String) The primary IPv4 address for the domain.
                    - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].svi.floatingPathAttributes[].primaryAddressV4`.
                - `ipv6_address` (String) The primary IPv6 address for the domain.
                    - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].svi.floatingPathAttributes[].primaryAddressV6`.
                - `forged_transmit` (Boolean) Whether forged transmit is allowed.
                    - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].svi.floatingPathAttributes[].forgedTransmit`.
                - `mac_address_change` (Boolean) Whether MAC address changes are allowed.
                    - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].svi.floatingPathAttributes[].macAddrChange`.
                - `promiscuous_mode` (Boolean) Whether promiscuous mode is allowed.
                    - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].svi.floatingPathAttributes[].promiscuousMode`.
                - `enhanced_lag_policy` (String) The enhanced LAG policy. This setting applies to VMM domains.
                    - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].svi.floatingPathAttributes[].enhancedLagPolicy`.
                - `secondary_ips` (Map of Object) The secondary IPv4 or IPv6 addresses keyed by address with an optional prefix. A configured map defines all secondary addresses for its parent. Omit it to preserve existing addresses or set it to `{}` to remove them.
                    - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].svi.floatingPathAttributes[].secondaryAddresses[]`.
                    - `dhcp_relay` (Boolean) Whether DHCP relay is enabled.
                        - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].svi.floatingPathAttributes[].secondaryAddresses[].dhcpRelay`.
                    - `nd_ra_prefix` (Boolean) Whether IPv6 Neighbor Discovery advertises the prefix.
                        - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].svi.floatingPathAttributes[].secondaryAddresses[].v6RAPrefix`.
                    - `ipv6_dad` (Boolean) Whether IPv6 duplicate address detection is enabled.
                        - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].svi.floatingPathAttributes[].secondaryAddresses[].ipV6DAD`.
            - `vmm` (Object) The VMM path settings grouped by provider.
                - `cloudfoundry`, `kubernetes`, `microsoft`, `nutanix`, `openshift`, `openstack`, `redhat`, `vmware` (Map of Object) The path settings for each provider, keyed by VMM domain name. Use a domain that exists on the site's APIC.
                    - `ipv4_address` (String) The primary IPv4 address for the domain.
                        - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].svi.floatingPathAttributes[].primaryAddressV4`.
                    - `ipv6_address` (String) The primary IPv6 address for the domain.
                        - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].svi.floatingPathAttributes[].primaryAddressV6`.
                    - `forged_transmit` (Boolean) Whether forged transmit is allowed.
                        - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].svi.floatingPathAttributes[].forgedTransmit`.
                    - `mac_address_change` (Boolean) Whether MAC address changes are allowed.
                        - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].svi.floatingPathAttributes[].macAddrChange`.
                    - `promiscuous_mode` (Boolean) Whether promiscuous mode is allowed.
                        - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].svi.floatingPathAttributes[].promiscuousMode`.
                    - `enhanced_lag_policy` (String) The name of the enhanced LAG policy in the VMM domain.
                        - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].svi.floatingPathAttributes[].enhancedLagPolicy`.
                    - `secondary_ips` (Map of Object) The secondary IPv4 or IPv6 addresses keyed by address with an optional prefix. A configured map defines all secondary addresses for its parent. Omit it to preserve existing addresses or set it to `{}` to remove them.
                        - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].svi.floatingPathAttributes[].secondaryAddresses[]`.
                        - `dhcp_relay` (Boolean) Whether DHCP relay is enabled.
                            - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].svi.floatingPathAttributes[].secondaryAddresses[].dhcpRelay`.
                        - `nd_ra_prefix` (Boolean) Whether IPv6 Neighbor Discovery advertises the prefix.
                            - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].svi.floatingPathAttributes[].secondaryAddresses[].v6RAPrefix`.
                        - `ipv6_dad` (Boolean) Whether IPv6 duplicate address detection is enabled.
                            - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].svi.floatingPathAttributes[].secondaryAddresses[].ipV6DAD`.

#### BGP peer attributes

Use one canonical IPv4 or IPv6 address or prefix as the peer key. To configure one peer with both families and shared settings, use `<IPv4>,<IPv6>` with no spaces. An address or prefix can appear only once per parent. Enable BGP on the L3Out when configuring peers.

Changing a peer key removes the original peer and creates a replacement. Supply a password for the new key to enable authentication on the replacement.

- `description` (String) Description of the peer. Set to `""` to clear it.
    - **API**: `bgpPeers[].description`.
- `password` (String, Sensitive) BGP peer authentication password. A nonempty password enables authentication. Omit it to preserve the peer's current authentication or set it to `""` to disable authentication and remove the password.
    - **API**: `bgpPeers[].password.value` and `bgpPeers[].authEnabled`.
    - Terraform retains the applied value in sensitive state for the same peer key while NDO reports the corresponding authentication status. A nonempty value corresponds to enabled authentication, and an empty value corresponds to disabled authentication. An import leaves the password unset. Data-source reads expose the authentication status. A password change made directly in NDO remains undetectable while authentication stays enabled.
    - The standard SDK logs template PATCH payloads and NDO response bodies at DEBUG, which can expose the password in logs. Keep debug and trace logging disabled when configuring passwords.
- `remote_asn` (Number) Remote autonomous system number.
    - **API**: `bgpPeers[].peerAsn`.
- `admin_state` (String) Administrative state of the peer.
    - **API**: `bgpPeers[].adminState`.
    - **Valid values**: `enabled`, `disabled`.
- `allowed_self_as_count` (Number) Allowed occurrences of the local AS.
    - **API**: `bgpPeers[].allowedSelfASCount`.
- `ebgp_multi_hop_ttl` (Number) Time to live for eBGP multihop sessions.
    - **API**: `bgpPeers[].ebpgMultiHopTTL`.
- `weight` (Number) Weight assigned to routes from the peer.
    - **API**: `bgpPeers[].weight`.
- `site_of_origin` (String) Site-of-origin value. Set to `""` to clear it.
    - **API**: `bgpPeers[].siteOfOrigin`.
- `local_asn` (Number) Local autonomous system number.
    - **API**: `bgpPeers[].localAsn`.
- `local_asn_config` (String) Local AS configuration.
    - **API**: `bgpPeers[].localAsnConfig`.
    - **Valid values**: `none`, `no_prepend`, `replace_as`, `dual_as`.
- `peer_prefix_policy_uuid` (String) UUID of the BGP peer-prefix policy. Set to `""` to remove the association.
    - **API**: `bgpPeers[].peerPrefixRef`.
- `route_maps` (Object) Route-map references for the peer.
    - `inbound_uuid` (String) UUID of the inbound route-map policy. Set to `""` to remove the association.
        - **API**: `bgpPeers[].importRouteMapRef`.
    - `outbound_uuid` (String) UUID of the outbound route-map policy. Set to `""` to remove the association.
        - **API**: `bgpPeers[].exportRouteMapRef`.
- `bgp_controls` (Object) BGP route and community controls. Omit to preserve the settings or set to `{}` or `enabled = false` to remove them.
    - **API**: `bgpPeers[].bgpControls`.
    - `enabled` (Boolean) Whether to configure this settings object. Set to `true` when configuring its attributes.
    - `allow_self_as` (Boolean) Whether the peer permits its own AS in a received AS path.
        - **API**: `bgpPeers[].bgpControls.allowSelfAS`.
    - `override_as` (Boolean) Whether the local AS overrides the peer's AS in outbound routes.
        - **API**: `bgpPeers[].bgpControls.asOverride`.
    - `disabled_peer_as_check` (Boolean) Whether peer-AS checking is disabled.
        - **API**: `bgpPeers[].bgpControls.disablePeerASCheck`.
    - `next_hop_self` (Boolean) Whether the local router advertises itself as the next hop.
        - **API**: `bgpPeers[].bgpControls.nextHopSelf`.
    - `send_community` (Boolean) Whether standard communities are sent.
        - **API**: `bgpPeers[].bgpControls.sendCommunity`.
    - `send_extended_community` (Boolean) Whether extended communities are sent.
        - **API**: `bgpPeers[].bgpControls.sendExtendedCommunity`.
    - `send_domain_path` (Boolean) Whether the domain path is sent.
        - **API**: `bgpPeers[].bgpControls.sendDomainPath`.
- `peer_controls` (Object) BGP session controls. Omit to preserve the settings or set to `{}` or `enabled = false` to remove them.
    - **API**: `bgpPeers[].peerControls`.
    - `enabled` (Boolean) Whether to configure this settings object. Set to `true` when configuring its attributes.
    - `bfd` (Boolean) Whether BFD is enabled for the peer.
        - **API**: `bgpPeers[].peerControls.bfd`.
    - `disable_peer_connected_check` (Boolean) Whether the directly connected peer check is disabled.
        - **API**: `bgpPeers[].peerControls.disableConnectedCheck`.
- `address_families` (Object) Address-family controls for the peer. Omit to preserve the settings or set to `{}` or `enabled = false` to remove them.
    - **API**: `bgpPeers[].addressTypeControls`.
    - `enabled` (Boolean) Whether to configure this settings object. Set to `true` when configuring its attributes.
    - `unicast` (Boolean) Whether unicast is enabled.
        - **API**: `bgpPeers[].addressTypeControls.afUcast`.
    - `multicast` (Boolean) Whether multicast is enabled.
        - **API**: `bgpPeers[].addressTypeControls.afMast`.
- `private_as_controls` (Object) Private AS handling for the peer. Omit to preserve the settings or set to `{}` or `enabled = false` to remove them.
    - **API**: `bgpPeers[].privateASControls`.
    - `enabled` (Boolean) Whether to configure this settings object. Set to `true` when configuring its attributes.
    - `remove_all` (Boolean) Whether all private AS numbers are removed.
        - **API**: `bgpPeers[].privateASControls.removeAll`.
    - `replace_with_local_as` (Boolean) Whether private AS numbers are replaced with the local AS.
        - **API**: `bgpPeers[].privateASControls.replaceWithLocalAS`.

### Read-Only

- `uuid` (String) The UUID assigned to the L3Out by NDO.
    - **API**: `l3outTemplate.l3outs[].uuid`.
- `id` (String, provider generated) The stable Terraform ID composed of the template UUID and L3Out UUID.

- Within each `bgp_peers["<peer_key>"]` entry
    - `ipv4_address` (String) IPv4 peer address from the key, when present.
        - **API**: `bgpPeers[].peerAddressV4`.
    - `ipv6_address` (String) IPv6 peer address from the key, when present.
        - **API**: `bgpPeers[].peerAddressV6`.
    - `authentication_enabled` (Boolean) Whether authentication is enabled on the existing peer.
        - **API**: `bgpPeers[].authEnabled`.

- Within `nodes["<pod_id>/<node_id>"]`
    - `pod_id` (Number) The pod ID from the node key.
        - **API**: `l3outTemplate.l3outs[].nodes[].podID`.
    - `node_id` (Number) The leaf node ID from the node key.
        - **API**: `l3outTemplate.l3outs[].nodes[].nodeID`.
    - Within `static_routes["<destination_prefix>"]`
        - `prefix` (String) The destination prefix represented by the map key.
            - **API**: `staticRoutes[].prefix`.
        - Within `next_hops["<ip_address>"]`
            - `ip` (String) The next-hop address represented by the map key.
                - **API**: `nextHops[].nextHopIP`.
    - Within `routed_interfaces["<interface_key>"]`
        - `pod_id` (Number) The resolved pod ID of the interface.
        - `node_id` (Number) The resolved leaf node ID of the interface.
        - `path_type` (String) The NDO path type, `port` or `pc`.
            - **API**: `l3outTemplate.l3outs[].interfaces[].pathType`.
        - `path` (String) The path of the interface, if it is physical.
            - **API**: `l3outTemplate.l3outs[].interfaces[].path`.
        - `path_ref` (String) The UUID from a port-channel key.
            - **API**: `l3outTemplate.l3outs[].interfaces[].pathRef`.
        - Within `secondary_ips["<address>"]`
            - `address` (String) The secondary IP address represented by the map key.
                - **API**: `l3outTemplate.l3outs[].interfaces[].addresses.secondary[].address`.
    - Within `routed_subinterfaces["<interface_key>"]`
        - `pod_id` (Number) The resolved pod ID of the interface.
        - `node_id` (Number) The resolved leaf node ID of the interface.
        - `path_type` (String) The NDO path type, `port` or `pc`.
            - **API**: `l3outTemplate.l3outs[].subInterfaces[].pathType`.
        - `path` (String) The path of the interface, if it is physical.
            - **API**: `l3outTemplate.l3outs[].subInterfaces[].path`.
        - `path_ref` (String) The UUID from a port-channel key.
            - **API**: `l3outTemplate.l3outs[].subInterfaces[].pathRef`.
        - `encapsulation` (Object) The encapsulation identified by the subinterface key.
            - `type` (String) The encapsulation type from the key, `vlan` or `vxlan`.
                - **API**: `l3outTemplate.l3outs[].subInterfaces[].encap.encapType`.
            - `value` (Number) The VLAN ID or VNI from the key.
                - **API**: `l3outTemplate.l3outs[].subInterfaces[].encap.value`.
        - Within `secondary_ips["<address>"]`
            - `address` (String) The secondary IP address represented by the map key.
                - **API**: `l3outTemplate.l3outs[].subInterfaces[].addresses.secondary[].address`.
    - Within `svi_interfaces["<interface_key>"]`
        - `pod_id` (Number) The resolved pod ID of the interface. For a VPC SVI, this identifies side A.
        - `node_id` (Number) The resolved leaf node ID of the interface. For a VPC SVI, this identifies side A.
        - `path_type` (String) The NDO path type, `port`, `pc`, or `vpc`.
            - **API**: `l3outTemplate.l3outs[].sviInterfaces[].pathType`.
        - `path` (String) The path of the interface, if it is physical.
            - **API**: `l3outTemplate.l3outs[].sviInterfaces[].path`.
        - `path_ref` (String) The UUID from a port-channel or VPC key.
            - **API**: `l3outTemplate.l3outs[].sviInterfaces[].pathRef`.
        - Within `encapsulation`
            - `type` (String) The encapsulation type from the key, `vlan` or `vxlan`.
                - **API**: `l3outTemplate.l3outs[].sviInterfaces[].encap.encapType`.
            - `value` (Number) The VLAN ID or VNI from the key.
                - **API**: `l3outTemplate.l3outs[].sviInterfaces[].encap.value`.
        - Within `secondary_ips["<address>"]`
            - `address` (String) The secondary IP address represented by the map key.
                - **API**: `l3outTemplate.l3outs[].sviInterfaces[].addresses.secondary[].address`.
        - Within `side_b`
            - `pod_id` (Number) The resolved pod ID for side B.
            - `node_id` (Number) The resolved leaf node ID for side B.
            - Within `secondary_ips["<address>"]`
                - `address` (String) The secondary IP address represented by the map key.
                    - **API**: `l3outTemplate.l3outs[].sviInterfaces[].sideBAddresses.secondary[].address`.
    - Within `floating_svi_interfaces["<interface_key>"]`
        - `pod_id` (Number) The resolved pod ID of the interface.
        - `node_id` (Number) The resolved leaf node ID of the interface.
        - `path_type` (String) The NDO path type, `anchorNode`.
            - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].pathType`.
        - Within `encapsulation`
            - `type` (String) The encapsulation type from the key, `vlan` or `vxlan`.
                - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].encap.encapType`.
            - `value` (Number) The VLAN ID or VNI from the key.
                - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].encap.value`.
        - Within `secondary_ips["<address>"]`
            - `address` (String) The secondary IP address represented by the map key.
                - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].addresses.secondary[].address`.
        - Within `path_attributes`
            - Within `physical["<domain_name>"]`
                - `domain_type` (String) The domain type resolved from the map.
                    - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].svi.floatingPathAttributes[].domainType`.
                - `domain` (String) The domain name resolved from the map key.
                    - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].svi.floatingPathAttributes[].domain`.
                - `domain_provider` (String) The VMM provider. This field is `null` for physical domains.
                    - **API**: From the distinguished name in `l3outTemplate.l3outs[].floatingSviInterfaces[].svi.floatingPathAttributes[].domain`.
                - Within `secondary_ips["<address>"]`
                    - `address` (String) The secondary IP address represented by the map key.
                        - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].svi.floatingPathAttributes[].secondaryAddresses[].address`.
            - Within `vmm`
                - Within `<provider>["<domain_name>"]`
                    - `domain_type` (String) The domain type resolved from the map.
                        - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].svi.floatingPathAttributes[].domainType`.
                    - `domain` (String) The domain name resolved from the map key.
                        - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].svi.floatingPathAttributes[].domain`.
                    - `domain_provider` (String) The VMM provider resolved from the provider map.
                        - **API**: From the distinguished name in `l3outTemplate.l3outs[].floatingSviInterfaces[].svi.floatingPathAttributes[].domain`.
                    - Within `secondary_ips["<address>"]`
                        - `address` (String) The secondary IP address represented by the map key.
                            - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].svi.floatingPathAttributes[].secondaryAddresses[].address`.

## Importing

Import by L3Out template UUID and L3Out UUID:

```shell
terraform import mso_l3out.example '<template_id>/<l3out_uuid>'
```

Terraform 1.12 and later can also import with the managed resource identity:

```terraform
import {
  to = mso_l3out.example
  identity = {
    template_id = "<template_id>"
    uuid        = "<l3out_uuid>"
  }
}
```

## References

### Related Terraform Objects

- [mso_l3out_annotation resource](/docs/providers/mso/r/l3out_annotation.html)
- [mso_l3out_node_group_policy resource](/docs/providers/mso/r/l3out_node_group_policy.html)
- [mso_l3out_interface_group_policy resource](/docs/providers/mso/r/l3out_interface_group_policy.html)
- [mso_tenant_policies_l3out_node_routing_policy resource](/docs/providers/mso/r/tenant_policies_l3out_node_routing_policy.html)
- [mso_tenant_policies_l3out_interface_routing_policy resource](/docs/providers/mso/r/tenant_policies_l3out_interface_routing_policy.html)
- [mso_tenant_policies_custom_qos_policy resource](/docs/providers/mso/r/tenant_policies_custom_qos_policy.html)
- [mso_tenant_policies_netflow_monitor resource](/docs/providers/mso/r/tenant_policies_netflow_monitor.html)
- [mso_l3out data source](/docs/providers/mso/d/l3out.html)
- [mso_template resource](/docs/providers/mso/r/template.html)
- [mso_schema_template_vrf resource](/docs/providers/mso/r/schema_template_vrf.html)
- [mso_fabric_policies_l3_domain resource](/docs/providers/mso/r/fabric_policies_l3_domain.html)
- [mso_fabric_resource_policies_virtual_port_channel_interface resource](/docs/providers/mso/r/fabric_resource_policies_virtual_port_channel_interface.html)
- [mso_fabric_resource_policies_virtual_port_channel_interface data source](/docs/providers/mso/d/fabric_resource_policies_virtual_port_channel_interface.html)
- [mso_tenant_policies_route_map_policy_route_control resource](/docs/providers/mso/r/tenant_policies_route_map_policy_route_control.html)
- [mso_tenant_policies_route_map_policy_route_control_context resource](/docs/providers/mso/r/tenant_policies_route_map_policy_route_control_context.html)
- [mso_tenant_policies_bgp_peer_prefix_policy resource](/docs/providers/mso/r/tenant_policies_bgp_peer_prefix_policy.html)
- [mso_tenant_policies_ipsla_track_list resource](/docs/providers/mso/r/tenant_policies_ipsla_track_list.html)
- [mso_tenant_policies_ipsla_monitoring_policy resource](/docs/providers/mso/r/tenant_policies_ipsla_monitoring_policy.html)

### External Documentation

- [Cisco Nexus Dashboard 4.3.1 L3Out guide](https://www.cisco.com/c/en/us/td/docs/dcn/nd/4x/articles-431/external-connectivity-l3out.html)
- [NDO API reference](https://developer.cisco.com/docs/nexus-dashboard/latest/api-reference-orchestration-api-orchestration-api-overview/)
