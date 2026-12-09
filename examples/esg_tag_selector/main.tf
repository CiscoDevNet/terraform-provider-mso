# Requires Nexus Dashboard 4.1.1+ (NDO 5.1+).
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
  name = "example_esg_tag_selector_tenant"

  site_associations {
    site_id = data.mso_site.example.id
  }
}

resource "mso_schema" "example" {
  name = "example_esg_tag_selector_schema"

  template {
    name         = "example_esg_tag_selector_template"
    display_name = "example_esg_tag_selector_template"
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
  name         = "example_esg_tag_selector_vrf"
  display_name = "example_esg_tag_selector_vrf"
}

resource "mso_schema_template_anp" "example" {
  schema_id    = mso_schema.example.id
  template     = mso_schema_site.example.template_name
  name         = "example_esg_tag_selector_anp"
  display_name = "example_esg_tag_selector_anp"
  depends_on   = [mso_schema_template_vrf.example]
}

resource "mso_esg" "example" {
  schema_id     = mso_schema.example.id
  template_name = mso_schema_site.example.template_name
  anp_name      = mso_schema_template_anp.example.name
  name          = "Web"

  vrf = {
    name = mso_schema_template_vrf.example.name
  }

  # Omit tag_selectors so the standalone resource owns an entry.
}

resource "mso_esg_tag_selector" "example" {
  schema_id     = mso_esg.example.schema_id
  template_name = mso_esg.example.template_name
  anp_name      = mso_esg.example.anp_name
  esg_name      = mso_esg.example.name
  key           = "environment"
  operator      = "equals"
  value         = "production"
  description   = "Production endpoints"
}

data "mso_esg_tag_selector" "example" {
  schema_id     = mso_esg_tag_selector.example.schema_id
  template_name = mso_esg_tag_selector.example.template_name
  anp_name      = mso_esg_tag_selector.example.anp_name
  esg_name      = mso_esg_tag_selector.example.esg_name
  key           = mso_esg_tag_selector.example.key
  operator      = mso_esg_tag_selector.example.operator
  value         = mso_esg_tag_selector.example.value
}
