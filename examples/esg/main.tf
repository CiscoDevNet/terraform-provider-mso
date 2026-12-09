# Requires Nexus Dashboard 4.1.1+ (NDO 5.1+).
terraform {
  required_providers {
    mso = {
      source = "CiscoDevNet/mso"
    }
  }
}

provider "mso" {
  username = "" # <MSO username>
  password = "" # <MSO password>
  url      = "" # <MSO URL>
  insecure = true
  platform = "nd"
}

data "mso_site" "example" {
  name = var.site_name
}

resource "mso_tenant" "example" {
  name = "example_esg_tenant"

  site_associations {
    site_id = data.mso_site.example.id
  }
}

resource "mso_schema" "example" {
  name = "example_esg_schema"

  template {
    name         = "example_esg_template"
    display_name = "example_esg_template"
    tenant_id    = mso_tenant.example.id
  }
}

resource "mso_schema_site" "example" {
  schema_id     = mso_schema.example.id
  template_name = one(mso_schema.example.template).name
  site_id       = data.mso_site.example.id
}

resource "mso_schema_template_vrf" "example" {
  schema_id    = mso_schema.example.id
  template     = mso_schema_site.example.template_name
  name         = "example_esg_vrf"
  display_name = "example_esg_vrf"
}

resource "mso_schema_template_anp" "example" {
  schema_id    = mso_schema.example.id
  template     = mso_schema_site.example.template_name
  name         = "example_esg_anp"
  display_name = "example_esg_anp"
  depends_on   = [mso_schema_template_vrf.example]
}

resource "mso_schema_template_filter_entry" "esg_contract" {
  schema_id          = mso_schema.example.id
  template_name      = mso_schema_site.example.template_name
  name               = "example_esg_filter"
  display_name       = "example_esg_filter"
  entry_name         = "allow"
  entry_display_name = "allow"
}

resource "mso_schema_template_contract" "esg_contract" {
  schema_id     = mso_schema_template_filter_entry.esg_contract.schema_id
  template_name = mso_schema_template_filter_entry.esg_contract.template_name
  contract_name = "example_esg_contract"
  display_name  = "example_esg_contract"
  filter_type   = "bothWay"
  scope         = "context"
  filter_relationship {
    filter_name = mso_schema_template_filter_entry.esg_contract.name
    filter_type = "bothWay"
    action      = "permit"
  }
}

resource "mso_schema_template_bd" "app" {
  schema_id              = mso_schema.example.id
  template_name          = mso_schema_site.example.template_name
  name                   = "example_esg_bd"
  display_name           = "Example ESG bridge domain"
  vrf_name               = mso_schema_template_vrf.example.name
  layer2_unknown_unicast = "proxy"
}

resource "mso_schema_template_anp_epg" "app" {
  schema_id     = mso_schema.example.id
  template_name = mso_schema_site.example.template_name
  anp_name      = mso_schema_template_anp.example.name
  name          = "example_esg_app"
  display_name  = "Example ESG application EPG"
  bd_name       = mso_schema_template_bd.app.name
  vrf_name      = mso_schema_template_vrf.example.name
}

resource "mso_schema_template_l3out" "external" {
  schema_id     = mso_schema.example.id
  template_name = mso_schema_site.example.template_name
  l3out_name    = "example_esg_l3out"
  display_name  = "Example ESG L3Out"
  vrf_name      = mso_schema_template_vrf.example.name
}

resource "mso_schema_template_external_epg" "external" {
  schema_id         = mso_schema.example.id
  template_name     = mso_schema_site.example.template_name
  external_epg_name = "example_esg_external"
  display_name      = "Example ESG external EPG"
  external_epg_type = "on-premise"
  vrf_name          = mso_schema_template_vrf.example.name
  l3out_name        = mso_schema_template_l3out.external.l3out_name
}

resource "mso_esg" "example" {
  schema_id            = mso_schema.example.id
  template_name        = mso_schema_site.example.template_name
  anp_name             = mso_schema_template_anp.example.name
  name                 = "Web"
  display_name         = "Web"
  description          = "Web application security group"
  intra_esg            = "enforced"
  shutdown             = false
  preferred_group      = false
  deployment_immediacy = "immediate"

  tag_selectors = [
    { key = "environment", operator = "equals", value = "production" },
  ]

  annotations = {
    owner   = "platform-team"
    purpose = "application-security"
  }

  contracts = [{
    name = mso_schema_template_contract.esg_contract.contract_name
    type = "consumer"
  }]

  intra_esg_contracts = [{
    name = mso_schema_template_contract.esg_contract.contract_name
  }]


  epg_selectors = [{
    epg = {
      name = mso_schema_template_anp_epg.app.name
    }
    description = "Example EPG selector"
  }]


  external_epg_selectors = [{
    external_epg = {
      name = mso_schema_template_external_epg.external.external_epg_name
    }
    description = "Example external EPG selector"
  }]

  subnet_selectors = {
    "192.0.2.0/24" = { description = "Application network" }
  }

  external_subnet_selectors = {
    "198.51.100.0/24" = {
      description = "Partner network"
      shared      = true
    }
  }

  vrf = {
    name = mso_schema_template_vrf.example.name
  }
}

data "mso_esg" "example" {
  schema_id     = mso_esg.example.schema_id
  template_name = mso_esg.example.template_name
  anp_name      = mso_esg.example.anp_name
  name          = mso_esg.example.name
}
