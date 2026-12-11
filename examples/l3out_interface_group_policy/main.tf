# Requires Nexus Dashboard 4.1+ (NDO 5.1+) to create the referenced NetFlow policies.
terraform {
  required_providers {
    mso = {
      source = "CiscoDevNet/mso"
    }
  }
}

provider "mso" {
  username = "" # <MSO username>
  password = "" # <MSO pwd>
  url      = "" # <MSO URL>
  insecure = true
  platform = "nd"
}

data "mso_site" "example" {
  name = var.site_name
}

resource "mso_tenant" "example" {
  name = "example_group_l3out_tenant"

  site_associations {
    site_id = data.mso_site.example.id
  }
}

resource "mso_schema" "example" {
  name = "example_group_l3out_schema"

  template {
    name         = "example_group_l3out_schema_template"
    display_name = "example_group_l3out_schema_template"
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
  name             = "example_group_l3out_vrf"
  display_name     = "example_group_l3out_vrf"
  layer3_multicast = true
}

resource "mso_template" "fabric_policy" {
  template_name = "example_group_l3out_fabric_policy"
  template_type = "fabric_policy"
  sites         = [data.mso_site.example.id]
}

resource "mso_fabric_policies_l3_domain" "example" {
  template_id = mso_template.fabric_policy.id
  name        = "example_group_l3_domain"
}

resource "mso_template" "tenant_policies" {
  template_name = "example_group_l3out_tenant_policies"
  template_type = "tenant"
  tenant_id     = mso_tenant.example.id
  sites         = [data.mso_site.example.id]
}

resource "mso_template" "l3out" {
  template_name = "example_group_l3out_template"
  template_type = "l3out"
  tenant_id     = mso_tenant.example.id
  sites         = [data.mso_site.example.id]
}

resource "mso_tenant_policies_custom_qos_policy" "example" {
  template_id = mso_template.tenant_policies.id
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
  template_id = mso_template.tenant_policies.id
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
  template_id = mso_template.tenant_policies.id
  name        = "example_netflow_exporter"
}

resource "mso_tenant_policies_netflow_record" "ipv4" {
  template_id      = mso_template.tenant_policies.id
  name             = "example_ipv4_record"
  match_parameters = ["source_ipv4", "destination_ipv4", "source_port", "destination_port", "ip_protocol"]
}

resource "mso_tenant_policies_netflow_record" "ipv6" {
  template_id      = mso_template.tenant_policies.id
  name             = "example_ipv6_record"
  match_parameters = ["source_ipv6", "destination_ipv6", "source_port", "destination_port", "ip_protocol"]

  # Serialize changes to sibling records in the same NDO array.
  depends_on = [mso_tenant_policies_netflow_record.ipv4]
}

resource "mso_tenant_policies_netflow_record" "ethernet" {
  template_id      = mso_template.tenant_policies.id
  name             = "example_ethernet_record"
  match_parameters = ["source_mac", "destination_mac", "ethertype"]

  # Serialize changes to sibling records in the same NDO array.
  depends_on = [mso_tenant_policies_netflow_record.ipv6]
}

resource "mso_tenant_policies_netflow_monitor" "ipv4" {
  template_id            = mso_template.tenant_policies.id
  name                   = "example_ipv4_monitor"
  netflow_record_uuid    = mso_tenant_policies_netflow_record.ipv4.uuid
  netflow_exporter_uuids = [mso_tenant_policies_netflow_exporter.example.uuid]
}

resource "mso_tenant_policies_netflow_monitor" "ipv6" {
  template_id            = mso_template.tenant_policies.id
  name                   = "example_ipv6_monitor"
  netflow_record_uuid    = mso_tenant_policies_netflow_record.ipv6.uuid
  netflow_exporter_uuids = [mso_tenant_policies_netflow_exporter.example.uuid]

  # Serialize changes to sibling monitors in the same NDO array.
  depends_on = [mso_tenant_policies_netflow_monitor.ipv4]
}

resource "mso_tenant_policies_netflow_monitor" "ce" {
  template_id            = mso_template.tenant_policies.id
  name                   = "example_ce_monitor"
  netflow_record_uuid    = mso_tenant_policies_netflow_record.ethernet.uuid
  netflow_exporter_uuids = [mso_tenant_policies_netflow_exporter.example.uuid]

  # Serialize changes to sibling monitors in the same NDO array.
  depends_on = [mso_tenant_policies_netflow_monitor.ipv6]
}

resource "mso_tenant_policies_netflow_monitor" "unspecified" {
  template_id            = mso_template.tenant_policies.id
  name                   = "example_unspecified_monitor"
  netflow_record_uuid    = mso_tenant_policies_netflow_record.ethernet.uuid
  netflow_exporter_uuids = [mso_tenant_policies_netflow_exporter.example.uuid]

  # Serialize changes to sibling monitors in the same NDO array.
  depends_on = [mso_tenant_policies_netflow_monitor.ce]
}

resource "mso_l3out" "example" {
  template_id = mso_template.l3out.id
  name        = "example_group_l3out"
  vrf_uuid    = mso_schema_template_vrf.example.uuid
  l3_domain   = mso_fabric_policies_l3_domain.example.name

  bgp = {
    enabled = true
  }
  ospf = {
    enabled   = true
    area_id   = "0.0.0.10"
    area_type = "regular"
  }
}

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
