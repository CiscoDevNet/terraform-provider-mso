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
  intra_esg            = "unenforced"
  shutdown             = false
  preferred_group      = false
  deployment_immediacy = "immediate"

  annotations = {
    owner   = "platform-team"
    purpose = "application-security"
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

resource "mso_esg_external_epg_selector" "example" {
  schema_id     = mso_esg.example.schema_id
  template_name = mso_esg.example.template_name
  anp_name      = mso_esg.example.anp_name
  esg_name      = mso_esg.example.name
  external_epg = {
    name = mso_schema_template_external_epg.external.external_epg_name
  }
  description = "Example external EPG selector"
}

data "mso_esg_external_epg_selector" "example" {
  schema_id     = mso_esg_external_epg_selector.example.schema_id
  template_name = mso_esg_external_epg_selector.example.template_name
  anp_name      = mso_esg_external_epg_selector.example.anp_name
  esg_name      = mso_esg_external_epg_selector.example.esg_name
  external_epg = {
    name = mso_esg_external_epg_selector.example.external_epg.name
  }
}
