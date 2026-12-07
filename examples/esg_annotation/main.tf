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
  name = "example_esg_annotation_tenant"

  site_associations {
    site_id = data.mso_site.example.id
  }
}

resource "mso_schema" "example" {
  name = "example_esg_annotation_schema"

  template {
    name         = "example_esg_annotation_template"
    display_name = "example_esg_annotation_template"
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
  name         = "example_esg_annotation_vrf"
  display_name = "example_esg_annotation_vrf"
}

resource "mso_schema_template_anp" "example" {
  schema_id    = mso_schema.example.id
  template     = mso_schema_site.example.template_name
  name         = "example_esg_annotation_anp"
  display_name = "example_esg_annotation_anp"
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

  # Leave annotations omitted: each child resource owns one key.
}

resource "mso_esg_annotation" "owner" {
  schema_id     = mso_esg.example.schema_id
  template_name = mso_esg.example.template_name
  anp_name      = mso_esg.example.anp_name
  esg_name      = mso_esg.example.name
  key           = "owner"
  value         = "platform-team"
}

resource "mso_esg_annotation" "purpose" {
  schema_id     = mso_esg.example.schema_id
  template_name = mso_esg.example.template_name
  anp_name      = mso_esg.example.anp_name
  esg_name      = mso_esg.example.name
  key           = "purpose"
  value         = "application-security"

  # Serialize mutations of the same NDO annotation array.
  depends_on = [mso_esg_annotation.owner]
}

data "mso_esg_annotation" "owner" {
  schema_id     = mso_esg_annotation.owner.schema_id
  template_name = mso_esg_annotation.owner.template_name
  anp_name      = mso_esg_annotation.owner.anp_name
  esg_name      = mso_esg_annotation.owner.esg_name
  key           = mso_esg_annotation.owner.key
}
