# Run this example on Nexus Dashboard 4.1 through 4.3 (NDO 5.1 through 5.3).
# Route-map contexts and separate match-rule and set-rule policies require NDO 5.1 or later.
# The mso_tenant resource supports tenant creation through NDO 5.3.
terraform {
  required_providers {
    mso = {
      source = "CiscoDevNet/mso"
    }
  }
}

provider "mso" {
  platform = "nd"
}

data "mso_site" "example" {
  name = var.site_name
}

resource "mso_tenant" "example" {
  name = "example_l3out_tenant"

  site_associations {
    site_id = data.mso_site.example.id
  }
}

resource "mso_schema" "example" {
  name = "example_l3out_schema"

  template {
    name         = "example_l3out_schema_template"
    display_name = "example_l3out_schema_template"
    tenant_id    = mso_tenant.example.id
  }
}

resource "mso_schema_site" "example" {
  schema_id     = mso_schema.example.id
  template_name = one(mso_schema.example.template).name
  site_id       = data.mso_site.example.id
}

resource "mso_schema_template_vrf" "example" {
  schema_id        = mso_schema.example.id
  template         = mso_schema_site.example.template_name
  name             = "example_l3out_vrf"
  display_name     = "example_l3out_vrf"
  layer3_multicast = true
}

resource "mso_template" "fabric_policy" {
  template_name = "example_l3out_fabric_policy"
  template_type = "fabric_policy"
  sites         = [data.mso_site.example.id]
}

resource "mso_fabric_policies_l3_domain" "example" {
  template_id = mso_template.fabric_policy.id
  name        = "example_l3_domain"
}

resource "mso_template" "tenant_policies" {
  template_name = "example_l3out_tenant_policies"
  template_type = "tenant"
  tenant_id     = mso_tenant.example.id
  sites         = [data.mso_site.example.id]
}

resource "mso_tenant_policies_match_rule_policy" "outbound" {
  template_id = mso_template.tenant_policies.id
  name        = "example_l3out_outbound_match"

  match_prefix {
    prefix      = "203.0.113.0/24"
    description = "Example IPv4 prefix to advertise"
  }

  match_prefix {
    prefix      = "2001:db8:10::/48"
    description = "Example IPv6 prefix to advertise"
  }
}

resource "mso_tenant_policies_route_map_policy_route_control" "outbound" {
  template_id = mso_template.tenant_policies.id
  name        = "example_l3out_outbound"
  description = "Permit the explicitly listed IPv4 and IPv6 prefixes for export"
  match_type  = "prefix_and_routing_policy"
}

resource "mso_tenant_policies_route_map_policy_route_control_context" "outbound" {
  template_id           = mso_tenant_policies_route_map_policy_route_control.outbound.template_id
  route_map_policy_uuid = mso_tenant_policies_route_map_policy_route_control.outbound.uuid
  name                  = "advertise-example-prefixes"
  order                 = 0
  action                = "permit"
  match_rule_uuids      = [mso_tenant_policies_match_rule_policy.outbound.uuid]
}

resource "mso_tenant_policies_match_rule_policy" "inbound" {
  template_id = mso_template.tenant_policies.id
  name        = "example_l3out_inbound_match"

  match_prefix {
    prefix      = "198.51.100.0/24"
    description = "Example IPv4 prefix to accept"
  }

  match_prefix {
    prefix      = "2001:db8:20::/64"
    description = "Example IPv6 prefix to accept"
  }

  # Prevent concurrent match-rule deletes from using stale NDO array indices.
  depends_on = [mso_tenant_policies_match_rule_policy.outbound]
}

resource "mso_tenant_policies_route_map_policy_route_control" "inbound" {
  template_id = mso_template.tenant_policies.id
  name        = "example_l3out_inbound"
  description = "Permit the explicitly listed IPv4 and IPv6 prefixes for import"
  match_type  = "prefix_and_routing_policy"

  # Prevent concurrent route-map policy deletes from using stale NDO array indices.
  depends_on = [mso_tenant_policies_route_map_policy_route_control.outbound]
}

resource "mso_tenant_policies_route_map_policy_route_control_context" "inbound" {
  template_id           = mso_tenant_policies_route_map_policy_route_control.inbound.template_id
  route_map_policy_uuid = mso_tenant_policies_route_map_policy_route_control.inbound.uuid
  name                  = "accept-example-prefixes"
  order                 = 0
  action                = "permit"
  match_rule_uuids      = [mso_tenant_policies_match_rule_policy.inbound.uuid]
}

resource "mso_tenant_policies_match_rule_policy" "interleak" {
  template_id = mso_template.tenant_policies.id
  name        = "example_l3out_interleak_match"

  match_prefix {
    prefix      = "10.10.0.0/16"
    description = "Example IPv4 prefix allowed for interleak"
  }

  # Prevent concurrent match-rule deletes from using stale NDO array indices.
  depends_on = [mso_tenant_policies_match_rule_policy.inbound]
}

resource "mso_tenant_policies_route_map_policy_route_control" "interleak" {
  template_id = mso_template.tenant_policies.id
  name        = "example_l3out_interleak"
  description = "Permit the listed prefix for interleak"
  match_type  = "routing_policy_only"

  # Prevent concurrent route-map policy deletes from using stale NDO array indices.
  depends_on = [mso_tenant_policies_route_map_policy_route_control.inbound]
}

resource "mso_tenant_policies_route_map_policy_route_control_context" "interleak" {
  template_id           = mso_tenant_policies_route_map_policy_route_control.interleak.template_id
  route_map_policy_uuid = mso_tenant_policies_route_map_policy_route_control.interleak.uuid
  name                  = "interleak-example-prefix"
  order                 = 0
  action                = "permit"
  match_rule_uuids      = [mso_tenant_policies_match_rule_policy.interleak.uuid]
}

resource "mso_tenant_policies_match_rule_policy" "static_redistribution" {
  template_id = mso_template.tenant_policies.id
  name        = "example_l3out_static_redistribution_match"

  match_prefix {
    prefix      = "192.0.2.0/24"
    description = "Example IPv4 static route eligible for redistribution"
  }

  # Prevent concurrent match-rule deletes from using stale NDO array indices.
  depends_on = [mso_tenant_policies_match_rule_policy.interleak]
}

resource "mso_tenant_policies_route_map_policy_route_control" "static_redistribution" {
  template_id = mso_template.tenant_policies.id
  name        = "example_l3out_static_redistribution"
  description = "Permit the listed static route for redistribution"
  match_type  = "routing_policy_only"

  # Prevent concurrent route-map policy deletes from using stale NDO array indices.
  depends_on = [mso_tenant_policies_route_map_policy_route_control.interleak]
}

resource "mso_tenant_policies_route_map_policy_route_control_context" "static_redistribution" {
  template_id           = mso_tenant_policies_route_map_policy_route_control.static_redistribution.template_id
  route_map_policy_uuid = mso_tenant_policies_route_map_policy_route_control.static_redistribution.uuid
  name                  = "redistribute-example-static-route"
  order                 = 0
  action                = "permit"
  match_rule_uuids      = [mso_tenant_policies_match_rule_policy.static_redistribution.uuid]
}

resource "mso_tenant_policies_match_rule_policy" "connected_redistribution" {
  template_id = mso_template.tenant_policies.id
  name        = "example_l3out_connected_redistribution_match"

  match_prefix {
    prefix      = "198.51.100.0/24"
    description = "Example IPv4 connected prefix eligible for redistribution"
  }

  # Prevent concurrent match-rule deletes from using stale NDO array indices.
  depends_on = [mso_tenant_policies_match_rule_policy.static_redistribution]
}

resource "mso_tenant_policies_route_map_policy_route_control" "connected_redistribution" {
  template_id = mso_template.tenant_policies.id
  name        = "example_l3out_connected_redistribution"
  description = "Permit the listed connected prefix for redistribution"
  match_type  = "routing_policy_only"

  # Prevent concurrent route-map policy deletes from using stale NDO array indices.
  depends_on = [mso_tenant_policies_route_map_policy_route_control.static_redistribution]
}

resource "mso_tenant_policies_route_map_policy_route_control_context" "connected_redistribution" {
  template_id           = mso_tenant_policies_route_map_policy_route_control.connected_redistribution.template_id
  route_map_policy_uuid = mso_tenant_policies_route_map_policy_route_control.connected_redistribution.uuid
  name                  = "redistribute-example-connected-prefix"
  order                 = 0
  action                = "permit"
  match_rule_uuids      = [mso_tenant_policies_match_rule_policy.connected_redistribution.uuid]
}

resource "mso_tenant_policies_match_rule_policy" "attached_host_redistribution" {
  template_id = mso_template.tenant_policies.id
  name        = "example_l3out_attached_host_redistribution_match"

  match_prefix {
    prefix      = "198.51.100.10/32"
    description = "Example IPv4 attached host route eligible for redistribution"
  }

  # Prevent concurrent match-rule deletes from using stale NDO array indices.
  depends_on = [mso_tenant_policies_match_rule_policy.connected_redistribution]
}

resource "mso_tenant_policies_route_map_policy_route_control" "attached_host_redistribution" {
  template_id = mso_template.tenant_policies.id
  name        = "example_l3out_attached_host_redistribution"
  description = "Permit the listed attached host route for redistribution"
  match_type  = "routing_policy_only"

  # Prevent concurrent route-map policy deletes from using stale NDO array indices.
  depends_on = [mso_tenant_policies_route_map_policy_route_control.connected_redistribution]
}

resource "mso_tenant_policies_route_map_policy_route_control_context" "attached_host_redistribution" {
  template_id           = mso_tenant_policies_route_map_policy_route_control.attached_host_redistribution.template_id
  route_map_policy_uuid = mso_tenant_policies_route_map_policy_route_control.attached_host_redistribution.uuid
  name                  = "redistribute-example-attached-host"
  order                 = 0
  action                = "permit"
  match_rule_uuids      = [mso_tenant_policies_match_rule_policy.attached_host_redistribution.uuid]
}

resource "mso_tenant_policies_match_rule_policy" "dampening_ipv4" {
  template_id = mso_template.tenant_policies.id
  name        = "example_l3out_dampening_ipv4_match"

  match_prefix {
    prefix      = "203.0.113.0/24"
    description = "IPv4-only prefix matched by the IPv4 dampening policy"
  }

  # Prevent concurrent match-rule deletes from using stale NDO array indices.
  depends_on = [mso_tenant_policies_match_rule_policy.attached_host_redistribution]
}

resource "mso_tenant_policies_set_rule_policy" "dampening_ipv4" {
  template_id = mso_template.tenant_policies.id
  name        = "example_l3out_dampening_ipv4_set"

  # Explicit actions avoid NDO PATCH defaults replacing omitted numeric values.
  set_route_tag {
    value = 500
  }

  set_weight {
    value = 50
  }

  set_preference {
    value = 200
  }

  set_metric = 100

  set_dampening {
    half_life         = 15
    reuse_limit       = 750
    suppress_limit    = 2000
    max_suppress_time = 60
  }
}

resource "mso_tenant_policies_route_map_policy_route_control" "dampening_ipv4" {
  template_id = mso_template.tenant_policies.id
  name        = "example_l3out_dampening_ipv4"
  description = "Apply BGP route dampening to the matched IPv4 prefix"
  match_type  = "routing_policy_only"

  # Prevent concurrent route-map policy deletes from using stale NDO array indices.
  depends_on = [mso_tenant_policies_route_map_policy_route_control.attached_host_redistribution]
}

resource "mso_tenant_policies_route_map_policy_route_control_context" "dampening_ipv4" {
  template_id           = mso_tenant_policies_route_map_policy_route_control.dampening_ipv4.template_id
  route_map_policy_uuid = mso_tenant_policies_route_map_policy_route_control.dampening_ipv4.uuid
  name                  = "dampen-example-ipv4-prefix"
  order                 = 0
  action                = "permit"
  set_rule_uuid         = mso_tenant_policies_set_rule_policy.dampening_ipv4.uuid
  match_rule_uuids      = [mso_tenant_policies_match_rule_policy.dampening_ipv4.uuid]
}

resource "mso_tenant_policies_match_rule_policy" "dampening_ipv6" {
  template_id = mso_template.tenant_policies.id
  name        = "example_l3out_dampening_ipv6_match"

  match_prefix {
    prefix      = "2001:db8:100::/48"
    description = "IPv6-only prefix matched by the IPv6 dampening policy"
  }

  # Prevent concurrent match-rule deletes from using stale NDO array indices.
  depends_on = [mso_tenant_policies_match_rule_policy.dampening_ipv4]
}

resource "mso_tenant_policies_set_rule_policy" "dampening_ipv6" {
  template_id = mso_template.tenant_policies.id
  name        = "example_l3out_dampening_ipv6_set"

  # Explicit actions avoid NDO PATCH defaults replacing omitted numeric values.
  set_route_tag {
    value = 500
  }

  set_weight {
    value = 50
  }

  set_preference {
    value = 200
  }

  set_metric = 100

  set_dampening {
    half_life         = 15
    reuse_limit       = 750
    suppress_limit    = 2000
    max_suppress_time = 60
  }

  # Prevent concurrent set-rule deletes from using stale NDO array indices.
  depends_on = [mso_tenant_policies_set_rule_policy.dampening_ipv4]
}

resource "mso_tenant_policies_route_map_policy_route_control" "dampening_ipv6" {
  template_id = mso_template.tenant_policies.id
  name        = "example_l3out_dampening_ipv6"
  description = "Apply BGP route dampening to the matched IPv6 prefix"
  match_type  = "routing_policy_only"

  # Prevent concurrent route-map policy deletes from using stale NDO array indices.
  depends_on = [mso_tenant_policies_route_map_policy_route_control.dampening_ipv4]
}

resource "mso_tenant_policies_route_map_policy_route_control_context" "dampening_ipv6" {
  template_id           = mso_tenant_policies_route_map_policy_route_control.dampening_ipv6.template_id
  route_map_policy_uuid = mso_tenant_policies_route_map_policy_route_control.dampening_ipv6.uuid
  name                  = "dampen-example-ipv6-prefix"
  order                 = 0
  action                = "permit"
  set_rule_uuid         = mso_tenant_policies_set_rule_policy.dampening_ipv6.uuid
  match_rule_uuids      = [mso_tenant_policies_match_rule_policy.dampening_ipv6.uuid]
}

resource "mso_tenant_policies_l3out_node_routing_policy" "example" {
  template_id = mso_template.tenant_policies.id
  name        = "example_l3out_node_routing"
  description = "BGP node and multi-hop BFD settings for the edge node group"

  bgp_best_path_control {
    as_path_multipath_relax = true
  }

  bfd_multi_hop_settings {
    admin_state           = "enabled"
    detection_multiplier  = 3
    min_receive_interval  = 250
    min_transmit_interval = 250
  }

  bgp_node_settings {
    graceful_restart_helper = true
    keep_alive_interval     = 60
    hold_interval           = 180
    stale_interval          = 300
    max_as_limit            = 0
  }
}

# Keep this example's interface policies separate after a route-context parsing error with a shared template.
resource "mso_template" "interface_policies" {
  template_name = "example_l3out_interface_policies"
  template_type = "tenant"
  tenant_id     = mso_tenant.example.id
  sites         = [data.mso_site.example.id]
}

resource "mso_tenant_policies_custom_qos_policy" "example" {
  template_id = mso_template.interface_policies.id
  name        = "example_custom_qos"

  dscp_mappings {
    dscp_from    = "expedited_forwarding"
    dscp_to      = "expedited_forwarding"
    dscp_target  = "expedited_forwarding"
    target_cos   = "voice"
    qos_priority = "level6"
  }
}

resource "mso_tenant_policies_l3out_interface_routing_policy" "example" {
  template_id = mso_template.interface_policies.id
  name        = "example_interface_routing"

  bfd_settings {
    admin_state           = "enabled"
    detection_multiplier  = 3
    min_receive_interval  = 50
    min_transmit_interval = 50
    echo_receive_interval = 50
    echo_admin_state      = "enabled"
    interface_control     = false
  }

  bfd_multi_hop_settings {
    admin_state           = "enabled"
    detection_multiplier  = 3
    min_receive_interval  = 250
    min_transmit_interval = 250
  }

  ospf_interface_settings {
    network_type          = "point_to_point"
    priority              = 100
    cost_of_interface     = 10
    hello_interval        = 10
    dead_interval         = 40
    retransmit_interval   = 5
    transmit_delay        = 1
    advertise_subnet      = true
    bfd                   = true
    mtu_ignore            = false
    passive_participation = false
  }
}

resource "mso_tenant_policies_netflow_exporter" "example" {
  template_id = mso_template.interface_policies.id
  name        = "example_netflow_exporter"
}

resource "mso_tenant_policies_netflow_record" "ipv4" {
  template_id      = mso_template.interface_policies.id
  name             = "example_ipv4_record"
  match_parameters = ["source_ipv4", "destination_ipv4", "source_port", "destination_port", "ip_protocol"]
}

resource "mso_tenant_policies_netflow_record" "ipv6" {
  template_id      = mso_template.interface_policies.id
  name             = "example_ipv6_record"
  match_parameters = ["source_ipv6", "destination_ipv6", "source_port", "destination_port", "ip_protocol"]

  # Serialize changes to sibling records in the same NDO array.
  depends_on = [mso_tenant_policies_netflow_record.ipv4]
}

resource "mso_tenant_policies_netflow_record" "ethernet" {
  template_id      = mso_template.interface_policies.id
  name             = "example_ethernet_record"
  match_parameters = ["source_mac", "destination_mac", "ethertype"]

  # Serialize changes to sibling records in the same NDO array.
  depends_on = [mso_tenant_policies_netflow_record.ipv6]
}

resource "mso_tenant_policies_netflow_monitor" "ipv4" {
  template_id            = mso_template.interface_policies.id
  name                   = "example_ipv4_monitor"
  netflow_record_uuid    = mso_tenant_policies_netflow_record.ipv4.uuid
  netflow_exporter_uuids = [mso_tenant_policies_netflow_exporter.example.uuid]
}

resource "mso_tenant_policies_netflow_monitor" "ipv6" {
  template_id            = mso_template.interface_policies.id
  name                   = "example_ipv6_monitor"
  netflow_record_uuid    = mso_tenant_policies_netflow_record.ipv6.uuid
  netflow_exporter_uuids = [mso_tenant_policies_netflow_exporter.example.uuid]

  # Serialize changes to sibling monitors in the same NDO array.
  depends_on = [mso_tenant_policies_netflow_monitor.ipv4]
}

resource "mso_tenant_policies_netflow_monitor" "ce" {
  template_id            = mso_template.interface_policies.id
  name                   = "example_ce_monitor"
  netflow_record_uuid    = mso_tenant_policies_netflow_record.ethernet.uuid
  netflow_exporter_uuids = [mso_tenant_policies_netflow_exporter.example.uuid]

  # Serialize changes to sibling monitors in the same NDO array.
  depends_on = [mso_tenant_policies_netflow_monitor.ipv6]
}

resource "mso_tenant_policies_netflow_monitor" "unspecified" {
  template_id            = mso_template.interface_policies.id
  name                   = "example_unspecified_monitor"
  netflow_record_uuid    = mso_tenant_policies_netflow_record.ethernet.uuid
  netflow_exporter_uuids = [mso_tenant_policies_netflow_exporter.example.uuid]

  # Serialize changes to sibling monitors in the same NDO array.
  depends_on = [mso_tenant_policies_netflow_monitor.ce]
}

resource "mso_template" "l3out" {
  template_name = "example_l3out_template"
  template_type = "l3out"
  tenant_id     = mso_tenant.example.id
  sites         = [data.mso_site.example.id]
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

  nodes = var.routed_interface == null ? null : {
    (var.routed_interface.node_key) = {
      node_router_id      = var.routed_interface.router_id
      node_group_policies = ["edge"]
      static_routes       = var.routed_interface.static_routes
      routed_interfaces = {
        (var.routed_interface.path) = {
          ipv4_address    = var.routed_interface.ipv4_address
          ipv6_address    = var.routed_interface.ipv6_address
          mac             = var.routed_interface.mac
          mtu             = "inherit"
          interface_group = "ospf"
          secondary_ips   = var.routed_interface.secondary_ips
          bgp_peers = var.routed_interface.bgp_peers == null ? null : {
            for address, peer in var.routed_interface.bgp_peers : address => merge(peer, {
              password = lookup(var.bgp_peer_passwords, address, null)
            })
          }
        }
      }
    }
  }

  route_maps = {
    inbound_uuid                            = mso_tenant_policies_route_map_policy_route_control_context.inbound.route_map_policy_uuid
    outbound_uuid                           = mso_tenant_policies_route_map_policy_route_control_context.outbound.route_map_policy_uuid
    interleak_uuid                          = mso_tenant_policies_route_map_policy_route_control_context.interleak.route_map_policy_uuid
    static_route_redistribution_uuid        = mso_tenant_policies_route_map_policy_route_control_context.static_redistribution.route_map_policy_uuid
    connected_route_redistribution_uuid     = mso_tenant_policies_route_map_policy_route_control_context.connected_redistribution.route_map_policy_uuid
    attached_host_route_redistribution_uuid = mso_tenant_policies_route_map_policy_route_control_context.attached_host_redistribution.route_map_policy_uuid
  }

  annotations = {
    owner   = "network"
    purpose = "external-routing"
  }

  bgp = {
    enabled                   = true
    route_dampening_ipv4_uuid = mso_tenant_policies_route_map_policy_route_control_context.dampening_ipv4.route_map_policy_uuid
    route_dampening_ipv6_uuid = mso_tenant_policies_route_map_policy_route_control_context.dampening_ipv6.route_map_policy_uuid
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

data "mso_l3out" "example" {
  template_id = mso_l3out.example.template_id
  name        = mso_l3out.example.name
}
