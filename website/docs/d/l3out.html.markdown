---
layout: "mso"
page_title: "MSO: mso_l3out Data Source"
subcategory: "L3Out"
sidebar_current: "docs-mso-data-source-l3out"
description: |-
  Reads an L3Out from an NDO L3Out template.
---

# mso_l3out (Data Source)

Reads an L3Out by name from a Nexus Dashboard Orchestration (NDO) L3Out template. The template and L3Out must already exist.

- **Supported versions**: Nexus Dashboard 3.1+ (NDO 4.3+).

## API Information

- **Read**: `GET /mso/api/v1/templates/{template_id}` and select the L3Out by name.
- **Channel topology**: Resolve the leaf nodes with `GET /mso/api/v1/pcsummary/site/{site_id}?uuid={uuid}` for a port channel or `GET /mso/api/v1/vpcsummary/site/{site_id}?uuid={uuid}` for a VPC.

## GUI Information

In Nexus Dashboard 4.1+ (NDO 5.1+), choose **Manage > Orchestration > Tenant Templates > L3Out**. On earlier supported versions, choose **Configure > Tenant Templates > L3Out**. Open the template and select the L3Out.

## Example Usage

```terraform
data "mso_l3out" "example" {
  template_id = mso_template.l3out.id
  name        = mso_l3out.example.name
}
```

See the [full L3Out example](https://github.com/CiscoDevNet/terraform-provider-mso/tree/develop/examples/l3out) for details on how the L3Out relates to other Terraform resources and data sources.

Run the full example on Nexus Dashboard 4.1 through 4.3 (NDO 5.1 through 5.3). Route-map contexts and separate match-rule and set-rule policies require NDO 5.1 or later. The example creates a tenant using `mso_tenant`, which supports tenant creation through NDO 5.3. [Tenant resource](/docs/providers/mso/r/tenant.html)

## Schema

### Required

- `template_id` (String) The UUID of the L3Out template to read.
    - **API**: `templateId`.
- `name` (String) The name of the L3Out to select within that template.
    - **API**: `l3outTemplate.l3outs[].name`.

### Optional

None.

### Read-Only

- `id` (String, provider generated) The stable identifier composed of the template UUID and L3Out UUID.
- `uuid` (String) The UUID assigned to the L3Out by NDO.
    - **API**: `l3outTemplate.l3outs[].uuid`.
- `description` (String) The description of the L3Out.
    - **API**: `l3outTemplate.l3outs[].description`.
- `vrf_uuid` (String) The UUID of the VRF associated with the L3Out.
    - **API**: `l3outTemplate.l3outs[].vrfRef`.
- `l3_domain` (String) The name of the L3 domain associated with the L3Out.
    - **API**: `l3outTemplate.l3outs[].l3domain`.
- `target_dscp` (String) The target DSCP for traffic leaving the L3Out.
    - **API**: `l3outTemplate.l3outs[].targetDscp`.
- `pim_enabled` (Boolean) Whether PIM is enabled on the L3Out.
    - **API**: `l3outTemplate.l3outs[].pim`.
- `import_route_control_enabled` (Boolean) Whether import route control is enabled on the L3Out.
    - **API**: `l3outTemplate.l3outs[].importRouteControl`.
- `route_maps` (Object) Route-map policy references configured on the L3Out.
    - `inbound_uuid` (String) Inbound route-map policy UUID, if configured.
        - **API**: `l3outTemplate.l3outs[].importRouteMapRef`.
    - `outbound_uuid` (String) Outbound route-map policy UUID, if configured.
        - **API**: `l3outTemplate.l3outs[].exportRouteMapRef`.
    - `interleak_uuid` (String) Interleak route-map policy UUID, if configured.
        - **API**: `l3outTemplate.l3outs[].advancedRouteMapRefs.interleakRef`.
    - `static_route_redistribution_uuid` (String) Static-route redistribution route-map policy UUID, if configured.
        - **API**: `l3outTemplate.l3outs[].advancedRouteMapRefs.staticRouteRedistRef`.
    - `connected_route_redistribution_uuid` (String) Connected-route redistribution route-map policy UUID, if configured.
        - **API**: `l3outTemplate.l3outs[].advancedRouteMapRefs.connectedRouteRedistRef`.
    - `attached_host_route_redistribution_uuid` (String) Attached-host-route redistribution route-map policy UUID, if configured.
        - **API**: `l3outTemplate.l3outs[].advancedRouteMapRefs.attachedHostRouteRedistRef`.
- `originate_default_route` (String) The default-route origination mode; `""` means no leak policy exists.
    - **API**: `l3outTemplate.l3outs[].defaultRouteLeak.originateDefaultRoute`.
- `bgp` (Object) The BGP protocol settings of the L3Out.
    - `enabled` (Boolean) Whether BGP is enabled.
        - **API**: `l3outTemplate.l3outs[].routingProtocol`.
    - `route_dampening_ipv4_uuid` (String) IPv4 route-dampening route-map policy UUID, if configured.
        - **API**: `l3outTemplate.l3outs[].advancedRouteMapRefs.routeDampeningV4Ref`.
    - `route_dampening_ipv6_uuid` (String) IPv6 route-dampening route-map policy UUID, if configured.
        - **API**: `l3outTemplate.l3outs[].advancedRouteMapRefs.routeDampeningV6Ref`.
- `ospf` (Object) The OSPF routing and area settings of the L3Out.
    - `enabled` (Boolean) Whether OSPF is enabled.
        - **API**: `l3outTemplate.l3outs[].routingProtocol`.
    - `area_id` (String) The OSPF area ID.
        - **API**: `l3outTemplate.l3outs[].ospfAreaConfig.id`.
    - `area_type` (String) The OSPF area type.
        - **API**: `l3outTemplate.l3outs[].ospfAreaConfig.areaType`.
    - `cost` (Number) The cost assigned to the OSPF area.
        - **API**: `l3outTemplate.l3outs[].ospfAreaConfig.cost`.
    - `originate_default_route_always` (Boolean) Whether OSPF advertises the default route even when it is absent from the routing table.
        - **API**: `l3outTemplate.l3outs[].defaultRouteLeak.always`.
    - `send_redistributed_lsa` (Boolean) Whether OSPF sends redistributed LSAs.
        - **API**: `l3outTemplate.l3outs[].ospfAreaConfig.control.redistribute`.
    - `originate_summary_lsa` (Boolean) Whether OSPF originates summary LSAs.
        - **API**: `l3outTemplate.l3outs[].ospfAreaConfig.control.originate`.
    - `suppress_forwarding_address_in_translated_lsa` (Boolean) Whether OSPF suppresses forwarding addresses in translated LSAs.
        - **API**: `l3outTemplate.l3outs[].ospfAreaConfig.control.suppressFA`.
- `annotations` (Map of String) The L3Out annotations keyed by annotation key.
    - **API**: `l3outTemplate.l3outs[].tagAnnotations[]`, using `tagKey` and `tagValue`.

- `node_groups` (Map of Object) Node group policies keyed by name. Authentication keys cannot be read from NDO and are not exposed by this data source.
    - **API**: `l3outTemplate.l3outs[].nodeGroups[]`.
    - `description` (String) The node group description.
        - **API**: `l3outTemplate.l3outs[].nodeGroups[].description`.
    - `node_routing_policy_uuid` (String) The referenced tenant node routing policy UUID.
        - **API**: `l3outTemplate.l3outs[].nodeGroups[].nodeRoutingPolicyRef`.
    - `bgp_peers` (Map of Object) BGP peers of the node group, keyed by IP address or by an IPv4 and IPv6 pair.
        - **API**: `l3outTemplate.l3outs[].nodeGroups[].bgpPeers[]`.
        - See [BGP peer attributes](#bgp-peer-attributes) for the peer fields.
    - `target_dscp` (String) The node group DSCP level.
        - **API**: `l3outTemplate.l3outs[].nodeGroups[].targetDscp`.
    - `bfd_multi_hop` (Object) The multi-hop BFD authentication settings.
        - **API**: `l3outTemplate.l3outs[].nodeGroups[].bfdMultiHop`.
        - `enabled` (Boolean) Whether the multi-hop BFD authentication settings object exists in NDO.
            - **API**: Presence of `l3outTemplate.l3outs[].nodeGroups[].bfdMultiHop`.
        - `authentication_enabled` (Boolean) Whether BFD authentication is enabled.
            - **API**: `l3outTemplate.l3outs[].nodeGroups[].bfdMultiHop.authEnabled`.
        - `key_id` (Number) The BFD authentication key ID.
            - **API**: `l3outTemplate.l3outs[].nodeGroups[].bfdMultiHop.keyID`.

- `interface_groups` (Map of Object) Interface group policies keyed by name. Authentication keys cannot be read from NDO and are not exposed by this data source.
    - **API**: `l3outTemplate.l3outs[].interfaceGroups[]`.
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

- `nodes` (Map of Object) The L3Out nodes, interfaces, and static routes.
    - **API**: `l3outTemplate.l3outs[].nodes[]` and the interface arrays documented below.
    - **Valid keys**: `<pod_id>/<node_id>` (for example, `1/101`). The pod and node IDs must be positive decimals without leading zeros.
    - The `<path>` for a physical interface uses `eth<slot>/<port>` with additional `/` segments for breakout ports, such as `eth1/2/1`. Each number must be a positive decimal without leading zeros. Channel references use lowercase, hyphenated UUIDs. VLAN IDs range from 1 through 4094, and VXLAN VNIs range from 5000 through 16777215. Use decimal encapsulation values without leading zeros.
    - `pod_id` (Number) The pod ID from the node key.
        - **API**: `l3outTemplate.l3outs[].nodes[].podID`.
    - `node_id` (Number) The leaf node ID from the node key.
        - **API**: `l3outTemplate.l3outs[].nodes[].nodeID`.
    - `node_router_id` (String) The router ID of the node.
        - **API**: `l3outTemplate.l3outs[].nodes[].routerID`.
    - `node_group_policies` (List of String) The names of the L3Out node group policies associated with the node. The policy definitions are under `node_groups`.
        - **API**: `l3outTemplate.l3outs[].nodes[].nodeGroups` or legacy `group`.
    - `node_loopback_ip` (String) The explicit loopback IP address of the node.
        - **API**: `l3outTemplate.l3outs[].nodes[].loopbackIPs[]`.
    - `use_router_id_as_loopback` (Boolean) Whether the router ID is used as the loopback address.
        - **API**: `l3outTemplate.l3outs[].nodes[].useRouteIDAsLoopback`.
    - `static_routes` (Map of Object) Static routes keyed by IPv4 or IPv6 destination prefix.
        - **API**: `l3outTemplate.l3outs[].nodes[].staticRoutes[]`.
        - `prefix` (String) The destination prefix represented by the map key.
            - **API**: `staticRoutes[].prefix`.
        - `description` (String) Description of the route.
            - **API**: `staticRoutes[].description`.
        - `administrative_distance` (Number) Fallback administrative distance of the route.
            - **API**: `staticRoutes[].fallbackPref`.
        - `bfd_tracking` (Boolean) Whether the route uses BFD tracking.
            - **API**: `staticRoutes[].enableBFDTracking`.
        - `track_policy_uuid` (String) UUID of the IPSLA track list.
            - **API**: `staticRoutes[].trackPolicyRef`.
        - `next_hop_null` (Boolean) Whether the route uses the Null0 next hop.
            - **API**: `staticRoutes[].nullNextHop`.
        - `next_hops` (Map of Object) Next hops keyed by IPv4 or IPv6 address.
            - **API**: `staticRoutes[].nextHops[]`.
            - `ip` (String) The next-hop address represented by the map key.
                - **API**: `nextHops[].nextHopIP`.
            - `description` (String) Description of the next hop.
                - **API**: `nextHops[].description`.
            - `administrative_distance` (Number) Administrative preference of the next hop.
                - **API**: `nextHops[].preference`.
            - `monitoring_policy_uuid` (String) UUID of the IPSLA monitoring policy.
                - **API**: `nextHops[].monitoringPolicyRef`.
    - `routed_interfaces` (Map of Object) The routed interfaces of the node.
        - **API**: `l3outTemplate.l3outs[].interfaces[]`.
        - **Valid keys**:
            - `<path>` for a physical interface, such as `eth1/2` or `eth1/2/1` for a breakout port.
            - `pc.<uuid>` for a port channel.
        - `bgp_peers` (Map of Object) BGP peers of the routed interface, keyed by IP address or by an IPv4 and IPv6 pair.
            - **API**: `l3outTemplate.l3outs[].interfaces[].bgpPeers[]`.
            - See [BGP peer attributes](#bgp-peer-attributes) for the peer fields.
        - `pod_id` (Number) The resolved pod ID of the interface.
        - `node_id` (Number) The resolved leaf node ID of the interface.
        - `path_type` (String) The NDO path type, `port` or `pc`.
            - **API**: `l3outTemplate.l3outs[].interfaces[].pathType`.
        - `path` (String) The path of the interface, if it is physical.
            - **API**: `l3outTemplate.l3outs[].interfaces[].path`.
        - `path_ref` (String) The UUID from a port-channel key.
            - **API**: `l3outTemplate.l3outs[].interfaces[].pathRef`.
        - `ipv4_address` (String) The primary IPv4 address and prefix.
            - **API**: `l3outTemplate.l3outs[].interfaces[].addresses.primaryV4`.
        - `ipv6_address` (String) The primary IPv6 address and prefix.
            - **API**: `l3outTemplate.l3outs[].interfaces[].addresses.primaryV6`.
        - `ipv6_link_local_address` (String) The IPv6 link-local address.
            - **API**: `l3outTemplate.l3outs[].interfaces[].addresses.linkLocalV6`.
        - `ipv6_dad` (Boolean) Whether IPv6 duplicate address detection is enabled.
            - **API**: `l3outTemplate.l3outs[].interfaces[].addresses.ipV6DAD`.
        - `secondary_ips` (Map of Object) The secondary IPv4 or IPv6 addresses keyed by address with an optional prefix.
            - **API**: `l3outTemplate.l3outs[].interfaces[].addresses.secondary[]`.
            - `address` (String) The secondary IP address represented by the map key.
                - **API**: `l3outTemplate.l3outs[].interfaces[].addresses.secondary[].address`.
            - `dhcp_relay` (Boolean) Whether DHCP relay is enabled.
                - **API**: `l3outTemplate.l3outs[].interfaces[].addresses.secondary[].dhcpRelay`.
            - `nd_ra_prefix` (Boolean) Whether IPv6 Neighbor Discovery advertises the prefix.
                - **API**: `l3outTemplate.l3outs[].interfaces[].addresses.secondary[].v6RAPrefix`.
            - `ipv6_dad` (Boolean) Whether IPv6 duplicate address detection is enabled.
                - **API**: `l3outTemplate.l3outs[].interfaces[].addresses.secondary[].ipV6DAD`.
        - `interface_group` (String) The name of the L3Out interface group associated with the interface. The policy definitions are under `interface_groups`.
            - **API**: `l3outTemplate.l3outs[].interfaces[].group`.
        - `mac` (String) The MAC address of the interface.
            - **API**: `l3outTemplate.l3outs[].interfaces[].mac`.
        - `mtu` (String) The MTU of the interface, or `inherit` to use the fabric MTU.
            - **API**: `l3outTemplate.l3outs[].interfaces[].mtu`.
        - `target_dscp` (String) The target DSCP for traffic leaving the interface.
            - **API**: `l3outTemplate.l3outs[].interfaces[].targetDscp`.
            - **Valid values**: `af11`, `af12`, `af13`, `af21`, `af22`, `af23`, `af31`, `af32`, `af33`, `af41`, `af42`, `af43`, `cs0` through `cs7`, `expedited_forwarding`, `voice_admit`, `unspecified`.
        - `ptp` (Object) The Precision Time Protocol (PTP) settings of the interface.
            - **API**: `l3outTemplate.l3outs[].interfaces[].ptpConfig`.
            - `mode` (String) The PTP mode.
                - **API**: `l3outTemplate.l3outs[].interfaces[].ptpConfig.mode`.
            - `source_address` (String) The PTP source IP address.
                - **API**: `l3outTemplate.l3outs[].interfaces[].ptpConfig.srcIP`.
            - `unicast_destinations` (List of String) The PTP unicast destination IP addresses.
                - **API**: `l3outTemplate.l3outs[].interfaces[].ptpConfig.destIPs`.
            - `user_profile_uuid` (String) The UUID of the PTP user profile.
                - **API**: `l3outTemplate.l3outs[].interfaces[].ptpConfig.ptpProfileRef`.
        - `micro_bfd` (Object) The micro-BFD settings for a routed port channel.
            - **API**: `l3outTemplate.l3outs[].interfaces[].microBfd`.
            - `enabled` (Boolean) Whether micro-BFD is enabled.
                - **API**: Presence of `l3outTemplate.l3outs[].interfaces[].microBfd`.
            - `address` (String) The micro-BFD IP address.
                - **API**: `l3outTemplate.l3outs[].interfaces[].microBfd.address`.
            - `start_timer` (Number) The micro-BFD start timer.
                - **API**: `l3outTemplate.l3outs[].interfaces[].microBfd.startTimer`.
    - `routed_subinterfaces` (Map of Object) The routed subinterfaces of the node.
        - **API**: `l3outTemplate.l3outs[].subInterfaces[]`.
        - **Valid keys**:
            - `<path>.vlan<id>` or `<path>.vxlan<vni>` for a physical interface, such as `eth1/2.vlan100` or `eth1/2.vxlan5000`.
            - `pc.<uuid>.vlan<id>` or `pc.<uuid>.vxlan<vni>` for a port channel.
        - `bgp_peers` (Map of Object) BGP peers of the routed subinterface, keyed by IP address or by an IPv4 and IPv6 pair.
            - **API**: `l3outTemplate.l3outs[].subInterfaces[].bgpPeers[]`.
            - See [BGP peer attributes](#bgp-peer-attributes) for the peer fields.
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
        - `ipv4_address` (String) The primary IPv4 address and prefix.
            - **API**: `l3outTemplate.l3outs[].subInterfaces[].addresses.primaryV4`.
        - `ipv6_address` (String) The primary IPv6 address and prefix.
            - **API**: `l3outTemplate.l3outs[].subInterfaces[].addresses.primaryV6`.
        - `ipv6_link_local_address` (String) The IPv6 link-local address.
            - **API**: `l3outTemplate.l3outs[].subInterfaces[].addresses.linkLocalV6`.
        - `ipv6_dad` (Boolean) Whether IPv6 duplicate address detection is enabled.
            - **API**: `l3outTemplate.l3outs[].subInterfaces[].addresses.ipV6DAD`.
        - `secondary_ips` (Map of Object) The secondary IPv4 or IPv6 addresses keyed by address with an optional prefix.
            - **API**: `l3outTemplate.l3outs[].subInterfaces[].addresses.secondary[]`.
            - `address` (String) The secondary IP address represented by the map key.
                - **API**: `l3outTemplate.l3outs[].subInterfaces[].addresses.secondary[].address`.
            - `dhcp_relay` (Boolean) Whether DHCP relay is enabled.
                - **API**: `l3outTemplate.l3outs[].subInterfaces[].addresses.secondary[].dhcpRelay`.
            - `nd_ra_prefix` (Boolean) Whether IPv6 Neighbor Discovery advertises the prefix.
                - **API**: `l3outTemplate.l3outs[].subInterfaces[].addresses.secondary[].v6RAPrefix`.
            - `ipv6_dad` (Boolean) Whether IPv6 duplicate address detection is enabled.
                - **API**: `l3outTemplate.l3outs[].subInterfaces[].addresses.secondary[].ipV6DAD`.
        - `interface_group` (String) The name of the L3Out interface group associated with the interface. The policy definitions are under `interface_groups`.
            - **API**: `l3outTemplate.l3outs[].subInterfaces[].group`.
        - `mac` (String) The MAC address of the interface.
            - **API**: `l3outTemplate.l3outs[].subInterfaces[].mac`.
        - `mtu` (String) The MTU of the interface, or `inherit` to use the fabric MTU.
            - **API**: `l3outTemplate.l3outs[].subInterfaces[].mtu`.
        - `target_dscp` (String) The target DSCP for traffic leaving the interface.
            - **API**: `l3outTemplate.l3outs[].subInterfaces[].targetDscp`.
            - **Valid values**: `af11`, `af12`, `af13`, `af21`, `af22`, `af23`, `af31`, `af32`, `af33`, `af41`, `af42`, `af43`, `cs0` through `cs7`, `expedited_forwarding`, `voice_admit`, `unspecified`.
        - `ptp` (Object) The Precision Time Protocol (PTP) settings of the interface.
            - **API**: `l3outTemplate.l3outs[].subInterfaces[].ptpConfig`.
            - `mode` (String) The PTP mode.
                - **API**: `l3outTemplate.l3outs[].subInterfaces[].ptpConfig.mode`.
            - `source_address` (String) The PTP source IP address.
                - **API**: `l3outTemplate.l3outs[].subInterfaces[].ptpConfig.srcIP`.
            - `unicast_destinations` (List of String) The PTP unicast destination IP addresses.
                - **API**: `l3outTemplate.l3outs[].subInterfaces[].ptpConfig.destIPs`.
            - `user_profile_uuid` (String) The UUID of the PTP user profile.
                - **API**: `l3outTemplate.l3outs[].subInterfaces[].ptpConfig.ptpProfileRef`.
    - `svi_interfaces` (Map of Object) The SVIs of the node. A VPC SVI appears under the node for side A.
        - **API**: `l3outTemplate.l3outs[].sviInterfaces[]`.
        - **Valid keys**:
            - `<path>.vlan<id>` or `<path>.vxlan<vni>` for a physical interface.
            - `pc.<uuid>.vlan<id>` or `pc.<uuid>.vxlan<vni>` for a port channel.
            - `vpc.<uuid>.vlan<id>` or `vpc.<uuid>.vxlan<vni>` for a VPC.
        - `bgp_peers` (Map of Object) BGP peers of the SVI, keyed by IP address or by an IPv4 and IPv6 pair.
            - **API**: `l3outTemplate.l3outs[].sviInterfaces[].bgpPeers[]`.
            - See [BGP peer attributes](#bgp-peer-attributes) for the peer fields.
        - `pod_id` (Number) The resolved pod ID of the interface. For a VPC SVI, this identifies side A.
        - `node_id` (Number) The resolved leaf node ID of the interface. For a VPC SVI, this identifies side A.
        - `path_type` (String) The NDO path type, `port`, `pc`, or `vpc`.
            - **API**: `l3outTemplate.l3outs[].sviInterfaces[].pathType`.
        - `path` (String) The path of the interface, if it is physical.
            - **API**: `l3outTemplate.l3outs[].sviInterfaces[].path`.
        - `path_ref` (String) The UUID from a port-channel or VPC key.
            - **API**: `l3outTemplate.l3outs[].sviInterfaces[].pathRef`.
        - `encapsulation` (Object) The encapsulation identity and settings of the interface.
            - `type` (String) The encapsulation type from the key, `vlan` or `vxlan`.
                - **API**: `l3outTemplate.l3outs[].sviInterfaces[].encap.encapType`.
            - `value` (Number) The VLAN ID or VNI from the key.
                - **API**: `l3outTemplate.l3outs[].sviInterfaces[].encap.value`.
            - `scope` (String) The encapsulation scope of the interface.
                - **API**: `l3outTemplate.l3outs[].sviInterfaces[].svi.encapScope`.
            - `mode` (String) The encapsulation mode of the interface.
                - **API**: `l3outTemplate.l3outs[].sviInterfaces[].svi.mode`.
        - `ipv4_address` (String) The primary IPv4 address and prefix.
            - **API**: `l3outTemplate.l3outs[].sviInterfaces[].addresses.primaryV4`.
        - `ipv6_address` (String) The primary IPv6 address and prefix.
            - **API**: `l3outTemplate.l3outs[].sviInterfaces[].addresses.primaryV6`.
        - `ipv6_link_local_address` (String) The IPv6 link-local address.
            - **API**: `l3outTemplate.l3outs[].sviInterfaces[].addresses.linkLocalV6`.
        - `ipv6_dad` (Boolean) Whether IPv6 duplicate address detection is enabled.
            - **API**: `l3outTemplate.l3outs[].sviInterfaces[].addresses.ipV6DAD`.
        - `secondary_ips` (Map of Object) The secondary IPv4 or IPv6 addresses keyed by address with an optional prefix.
            - **API**: `l3outTemplate.l3outs[].sviInterfaces[].addresses.secondary[]`.
            - `address` (String) The secondary IP address represented by the map key.
                - **API**: `l3outTemplate.l3outs[].sviInterfaces[].addresses.secondary[].address`.
            - `dhcp_relay` (Boolean) Whether DHCP relay is enabled.
                - **API**: `l3outTemplate.l3outs[].sviInterfaces[].addresses.secondary[].dhcpRelay`.
            - `nd_ra_prefix` (Boolean) Whether IPv6 Neighbor Discovery advertises the prefix.
                - **API**: `l3outTemplate.l3outs[].sviInterfaces[].addresses.secondary[].v6RAPrefix`.
            - `ipv6_dad` (Boolean) Whether IPv6 duplicate address detection is enabled.
                - **API**: `l3outTemplate.l3outs[].sviInterfaces[].addresses.secondary[].ipV6DAD`.
        - `interface_group` (String) The name of the L3Out interface group associated with the interface. The policy definitions are under `interface_groups`.
            - **API**: `l3outTemplate.l3outs[].sviInterfaces[].group`.
        - `mac` (String) The MAC address of the interface.
            - **API**: `l3outTemplate.l3outs[].sviInterfaces[].mac`.
        - `mtu` (String) The MTU of the interface, or `inherit` to use the fabric MTU.
            - **API**: `l3outTemplate.l3outs[].sviInterfaces[].mtu`.
        - `target_dscp` (String) The target DSCP for traffic leaving the interface.
            - **API**: `l3outTemplate.l3outs[].sviInterfaces[].targetDscp`.
            - **Valid values**: `af11`, `af12`, `af13`, `af21`, `af22`, `af23`, `af31`, `af32`, `af33`, `af41`, `af42`, `af43`, `cs0` through `cs7`, `expedited_forwarding`, `voice_admit`, `unspecified`.
        - `auto_state` (Boolean) Whether SVI autostate is enabled.
            - **API**: `l3outTemplate.l3outs[].sviInterfaces[].svi.autostate`.
        - `side_b` (Object) The addresses and identity of the leaf on side B of a VPC SVI.
            - **API**: `l3outTemplate.l3outs[].sviInterfaces[].sideBAddresses` for the addresses.
            - `pod_id` (Number) The resolved pod ID for side B.
            - `node_id` (Number) The resolved leaf node ID for side B.
            - `ipv4_address` (String) The primary IPv4 address and prefix.
                - **API**: `l3outTemplate.l3outs[].sviInterfaces[].sideBAddresses.primaryV4`.
            - `ipv6_address` (String) The primary IPv6 address and prefix.
                - **API**: `l3outTemplate.l3outs[].sviInterfaces[].sideBAddresses.primaryV6`.
            - `ipv6_link_local_address` (String) The IPv6 link-local address.
                - **API**: `l3outTemplate.l3outs[].sviInterfaces[].sideBAddresses.linkLocalV6`.
            - `ipv6_dad` (Boolean) Whether IPv6 duplicate address detection is enabled.
                - **API**: `l3outTemplate.l3outs[].sviInterfaces[].sideBAddresses.ipV6DAD`.
            - `secondary_ips` (Map of Object) The secondary IPv4 or IPv6 addresses keyed by address with an optional prefix.
                - **API**: `l3outTemplate.l3outs[].sviInterfaces[].sideBAddresses.secondary[]`.
                - `address` (String) The secondary IP address represented by the map key.
                    - **API**: `l3outTemplate.l3outs[].sviInterfaces[].sideBAddresses.secondary[].address`.
                - `dhcp_relay` (Boolean) Whether DHCP relay is enabled.
                    - **API**: `l3outTemplate.l3outs[].sviInterfaces[].sideBAddresses.secondary[].dhcpRelay`.
                - `nd_ra_prefix` (Boolean) Whether IPv6 Neighbor Discovery advertises the prefix.
                    - **API**: `l3outTemplate.l3outs[].sviInterfaces[].sideBAddresses.secondary[].v6RAPrefix`.
                - `ipv6_dad` (Boolean) Whether IPv6 duplicate address detection is enabled.
                    - **API**: `l3outTemplate.l3outs[].sviInterfaces[].sideBAddresses.secondary[].ipV6DAD`.
    - `floating_svi_interfaces` (Map of Object) The floating SVIs anchored to the node.
        - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[]`.
        - **Valid keys**: `vlan<id>` or `vxlan<vni>` (for example, `vlan200` or `vxlan5000`).
        - `bgp_peers` (Map of Object) BGP peers of the floating SVI, keyed by IP address or by an IPv4 and IPv6 pair.
            - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].bgpPeers[]`.
            - See [BGP peer attributes](#bgp-peer-attributes) for the peer fields.
        - `pod_id` (Number) The resolved pod ID of the interface.
        - `node_id` (Number) The resolved leaf node ID of the interface.
        - `path_type` (String) The NDO path type, `anchorNode`.
            - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].pathType`.
        - `encapsulation` (Object) The encapsulation identity and settings of the interface.
            - `type` (String) The encapsulation type from the key, `vlan` or `vxlan`.
                - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].encap.encapType`.
            - `value` (Number) The VLAN ID or VNI from the key.
                - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].encap.value`.
            - `scope` (String) The encapsulation scope of the interface.
                - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].svi.encapScope`.
            - `mode` (String) The encapsulation mode of the interface.
                - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].svi.mode`.
        - `ipv4_address` (String) The primary IPv4 address and prefix.
            - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].addresses.primaryV4`.
        - `ipv6_address` (String) The primary IPv6 address and prefix.
            - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].addresses.primaryV6`.
        - `ipv6_link_local_address` (String) The IPv6 link-local address.
            - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].addresses.linkLocalV6`.
        - `ipv6_dad` (Boolean) Whether IPv6 duplicate address detection is enabled.
            - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].addresses.ipV6DAD`.
        - `secondary_ips` (Map of Object) The secondary IPv4 or IPv6 addresses keyed by address with an optional prefix.
            - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].addresses.secondary[]`.
            - `address` (String) The secondary IP address represented by the map key.
                - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].addresses.secondary[].address`.
            - `dhcp_relay` (Boolean) Whether DHCP relay is enabled.
                - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].addresses.secondary[].dhcpRelay`.
            - `nd_ra_prefix` (Boolean) Whether IPv6 Neighbor Discovery advertises the prefix.
                - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].addresses.secondary[].v6RAPrefix`.
            - `ipv6_dad` (Boolean) Whether IPv6 duplicate address detection is enabled.
                - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].addresses.secondary[].ipV6DAD`.
        - `interface_group` (String) The name of the L3Out interface group associated with the interface. The policy definitions are under `interface_groups`.
            - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].group`.
        - `mac` (String) The MAC address of the interface.
            - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].mac`.
        - `mtu` (String) The MTU of the interface, or `inherit` to use the fabric MTU.
            - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].mtu`.
        - `target_dscp` (String) The target DSCP for traffic leaving the interface.
            - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].targetDscp`.
            - **Valid values**: `af11`, `af12`, `af13`, `af21`, `af22`, `af23`, `af31`, `af32`, `af33`, `af41`, `af42`, `af43`, `cs0` through `cs7`, `expedited_forwarding`, `voice_admit`, `unspecified`.
        - `auto_state` (Boolean) Whether SVI autostate is enabled.
            - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].svi.autostate`.
        - `path_attributes` (Object) The floating SVI path settings grouped by physical and VMM domains.
            - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].svi.floatingPathAttributes[]`.
            - `physical` (Map of Object) The path settings keyed by physical domain name.
                - `domain_type` (String) The domain type resolved from the map.
                    - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].svi.floatingPathAttributes[].domainType`.
                - `domain` (String) The domain name resolved from the map key.
                    - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].svi.floatingPathAttributes[].domain`.
                - `domain_provider` (String) The VMM provider. This field is `null` for physical domains.
                    - **API**: From the distinguished name in `l3outTemplate.l3outs[].floatingSviInterfaces[].svi.floatingPathAttributes[].domain`.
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
                - `secondary_ips` (Map of Object) The secondary IPv4 or IPv6 addresses keyed by address with an optional prefix.
                    - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].svi.floatingPathAttributes[].secondaryAddresses[]`.
                    - `address` (String) The secondary IP address represented by the map key.
                        - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].svi.floatingPathAttributes[].secondaryAddresses[].address`.
                    - `dhcp_relay` (Boolean) Whether DHCP relay is enabled.
                        - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].svi.floatingPathAttributes[].secondaryAddresses[].dhcpRelay`.
                    - `nd_ra_prefix` (Boolean) Whether IPv6 Neighbor Discovery advertises the prefix.
                        - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].svi.floatingPathAttributes[].secondaryAddresses[].v6RAPrefix`.
                    - `ipv6_dad` (Boolean) Whether IPv6 duplicate address detection is enabled.
                        - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].svi.floatingPathAttributes[].secondaryAddresses[].ipV6DAD`.
            - `vmm` (Object) The VMM path settings grouped by provider.
                - `cloudfoundry`, `kubernetes`, `microsoft`, `nutanix`, `openshift`, `openstack`, `redhat`, `vmware` (Map of Object) The path settings for each provider, keyed by VMM domain name.
                    - `domain_type` (String) The domain type resolved from the map.
                        - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].svi.floatingPathAttributes[].domainType`.
                    - `domain` (String) The domain name resolved from the map key.
                        - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].svi.floatingPathAttributes[].domain`.
                    - `domain_provider` (String) The VMM provider resolved from the provider map.
                        - **API**: From the distinguished name in `l3outTemplate.l3outs[].floatingSviInterfaces[].svi.floatingPathAttributes[].domain`.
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
                    - `secondary_ips` (Map of Object) The secondary IPv4 or IPv6 addresses keyed by address with an optional prefix.
                        - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].svi.floatingPathAttributes[].secondaryAddresses[]`.
                        - `address` (String) The secondary IP address represented by the map key.
                            - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].svi.floatingPathAttributes[].secondaryAddresses[].address`.
                        - `dhcp_relay` (Boolean) Whether DHCP relay is enabled.
                            - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].svi.floatingPathAttributes[].secondaryAddresses[].dhcpRelay`.
                        - `nd_ra_prefix` (Boolean) Whether IPv6 Neighbor Discovery advertises the prefix.
                            - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].svi.floatingPathAttributes[].secondaryAddresses[].v6RAPrefix`.
                        - `ipv6_dad` (Boolean) Whether IPv6 duplicate address detection is enabled.
                            - **API**: `l3outTemplate.l3outs[].floatingSviInterfaces[].svi.floatingPathAttributes[].secondaryAddresses[].ipV6DAD`.

#### BGP peer attributes

Each peer map uses one key per peer. A peer with both address families uses an IPv4 and IPv6 pair separated by a comma.

NDO returns the peer's authentication status and an opaque password reference. The data source exposes the status through `authentication_enabled`.

- `ipv4_address` (String) IPv4 peer address from the key, when present.
    - **API**: `bgpPeers[].peerAddressV4`.
- `ipv6_address` (String) IPv6 peer address from the key, when present.
    - **API**: `bgpPeers[].peerAddressV6`.
- `authentication_enabled` (Boolean) Whether authentication is enabled on the existing peer.
    - **API**: `bgpPeers[].authEnabled`.
- `description` (String) Description of the peer.
    - **API**: `bgpPeers[].description`.
- `remote_asn` (Number) Remote autonomous system number.
    - **API**: `bgpPeers[].peerAsn`.
- `admin_state` (String) Administrative state of the peer.
    - **API**: `bgpPeers[].adminState`.
- `allowed_self_as_count` (Number) Allowed occurrences of the local AS.
    - **API**: `bgpPeers[].allowedSelfASCount`.
- `ebgp_multi_hop_ttl` (Number) Time to live for eBGP multihop sessions.
    - **API**: `bgpPeers[].ebpgMultiHopTTL`.
- `weight` (Number) Weight assigned to routes from the peer.
    - **API**: `bgpPeers[].weight`.
- `site_of_origin` (String) Site-of-origin value.
    - **API**: `bgpPeers[].siteOfOrigin`.
- `local_asn` (Number) Local autonomous system number.
    - **API**: `bgpPeers[].localAsn`.
- `local_asn_config` (String) Local AS configuration.
    - **API**: `bgpPeers[].localAsnConfig`.
- `peer_prefix_policy_uuid` (String) UUID of the BGP peer-prefix policy.
    - **API**: `bgpPeers[].peerPrefixRef`.
- `route_maps` (Object) Route-map references for the peer.
    - `inbound_uuid` (String) UUID of the inbound route-map policy.
        - **API**: `bgpPeers[].importRouteMapRef`.
    - `outbound_uuid` (String) UUID of the outbound route-map policy.
        - **API**: `bgpPeers[].exportRouteMapRef`.
- `bgp_controls` (Object) BGP route and community controls.
    - **API**: `bgpPeers[].bgpControls`.
    - `enabled` (Boolean) Whether this settings object exists in NDO.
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
- `peer_controls` (Object) BGP session controls.
    - **API**: `bgpPeers[].peerControls`.
    - `enabled` (Boolean) Whether this settings object exists in NDO.
    - `bfd` (Boolean) Whether BFD is enabled for the peer.
        - **API**: `bgpPeers[].peerControls.bfd`.
    - `disable_peer_connected_check` (Boolean) Whether the directly connected peer check is disabled.
        - **API**: `bgpPeers[].peerControls.disableConnectedCheck`.
- `address_families` (Object) Address-family controls for the peer.
    - **API**: `bgpPeers[].addressTypeControls`.
    - `enabled` (Boolean) Whether this settings object exists in NDO.
    - `unicast` (Boolean) Whether unicast is enabled.
        - **API**: `bgpPeers[].addressTypeControls.afUcast`.
    - `multicast` (Boolean) Whether multicast is enabled.
        - **API**: `bgpPeers[].addressTypeControls.afMast`.
- `private_as_controls` (Object) Private AS handling for the peer.
    - **API**: `bgpPeers[].privateASControls`.
    - `enabled` (Boolean) Whether this settings object exists in NDO.
    - `remove_all` (Boolean) Whether all private AS numbers are removed.
        - **API**: `bgpPeers[].privateASControls.removeAll`.
    - `replace_with_local_as` (Boolean) Whether private AS numbers are replaced with the local AS.
        - **API**: `bgpPeers[].privateASControls.replaceWithLocalAS`.

## References

### Related Terraform Objects

- [mso_l3out_annotation data source](/docs/providers/mso/d/l3out_annotation.html)
- [mso_l3out_node_group_policy data source](/docs/providers/mso/d/l3out_node_group_policy.html)
- [mso_l3out resource](/docs/providers/mso/r/l3out.html)
- [mso_l3out_interface_group_policy data source](/docs/providers/mso/d/l3out_interface_group_policy.html)

### External Documentation

- [Cisco Nexus Dashboard 4.3.1 L3Out guide](https://www.cisco.com/c/en/us/td/docs/dcn/nd/4x/articles-431/external-connectivity-l3out.html)
- [NDO API reference](https://developer.cisco.com/docs/nexus-dashboard/latest/api-reference-orchestration-api-orchestration-api-overview/)
