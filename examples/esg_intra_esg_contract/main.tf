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

data "mso_esg" "example" {
  schema_id     = var.schema_id
  template_name = var.template_name
  anp_name      = var.anp_name
  name          = var.esg_name
}

data "mso_schema_template_contract" "example" {
  schema_id     = data.mso_esg.example.schema_id
  template_name = data.mso_esg.example.template_name
  contract_name = var.contract_name
}

resource "mso_esg_intra_esg_contract" "example" {
  schema_id     = data.mso_esg.example.schema_id
  template_name = data.mso_esg.example.template_name
  anp_name      = data.mso_esg.example.anp_name
  esg_name      = data.mso_esg.example.name
  contract = {
    name = data.mso_schema_template_contract.example.contract_name
  }
}

data "mso_esg_intra_esg_contract" "example" {
  schema_id     = mso_esg_intra_esg_contract.example.schema_id
  template_name = mso_esg_intra_esg_contract.example.template_name
  anp_name      = mso_esg_intra_esg_contract.example.anp_name
  esg_name      = mso_esg_intra_esg_contract.example.esg_name
  contract      = mso_esg_intra_esg_contract.example.contract
}
