# Set MSO_URL, MSO_USERNAME, and MSO_PASSWORD in the environment.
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

resource "mso_esg" "example" {
  schema_id            = mso_schema.example.id
  template_name        = mso_schema_site.example.template_name
  anp_name             = mso_schema_template_anp.example.name
  name                 = "Web"
  deployment_immediacy = "immediate"

  vrf = {
    name = mso_schema_template_vrf.example.name
  }
}

resource "mso_esg_external_subnet_selector" "example" {
  schema_id     = mso_esg.example.schema_id
  template_name = mso_esg.example.template_name
  anp_name      = mso_esg.example.anp_name
  esg_name      = mso_esg.example.name
  ip            = "198.51.100.0/24"
  description   = "Partner network"
  shared        = true
}

data "mso_esg_external_subnet_selector" "example" {
  schema_id     = mso_esg_external_subnet_selector.example.schema_id
  template_name = mso_esg_external_subnet_selector.example.template_name
  anp_name      = mso_esg_external_subnet_selector.example.anp_name
  esg_name      = mso_esg_external_subnet_selector.example.esg_name
  ip            = mso_esg_external_subnet_selector.example.ip
}
