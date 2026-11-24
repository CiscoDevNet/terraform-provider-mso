# Requires Nexus Dashboard 3.1+ (NDO 4.3+).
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

  bgp = {
    enabled = true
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
  template_id = mso_l3out_node_group_policy.edge.template_id
  name        = mso_l3out.example.name
}

resource "mso_l3out_node_group_policy" "edge" {
  template_id              = mso_l3out.example.template_id
  l3out_uuid               = mso_l3out.example.uuid
  name                     = "edge"
  description              = "Independently managed edge node group"
  node_routing_policy_uuid = mso_tenant_policies_l3out_node_routing_policy.example.uuid
  target_dscp              = "cs5"

  bfd_multi_hop = {
    enabled                = true
    authentication_enabled = true
    key_id                 = 7
    key                    = var.node_group_bfd_key
  }
}

data "mso_l3out_node_group_policy" "edge" {
  template_id = mso_l3out_node_group_policy.edge.template_id
  l3out_uuid  = mso_l3out_node_group_policy.edge.l3out_uuid
  name        = mso_l3out_node_group_policy.edge.name
}
