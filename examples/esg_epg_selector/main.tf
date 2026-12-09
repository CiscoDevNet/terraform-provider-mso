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
  deployment_immediacy = "lazy"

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

resource "mso_esg_epg_selector" "example" {
  schema_id     = mso_esg.example.schema_id
  template_name = mso_esg.example.template_name
  anp_name      = mso_esg.example.anp_name
  esg_name      = mso_esg.example.name
  epg = {
    name = mso_schema_template_anp_epg.app.name
  }
  description = "Example EPG selector"
}

data "mso_esg_epg_selector" "example" {
  schema_id     = mso_esg_epg_selector.example.schema_id
  template_name = mso_esg_epg_selector.example.template_name
  anp_name      = mso_esg_epg_selector.example.anp_name
  esg_name      = mso_esg_epg_selector.example.esg_name
  epg = {
    name = mso_esg_epg_selector.example.epg.name
  }
}
