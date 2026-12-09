package provider

import (
	"github.com/CiscoDevNet/terraform-provider-mso/internal/models"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
)

func NewESGExternalSubnetSelectorDataSource() datasource.DataSource {
	return &ESGSubnetSelectorDataSource{kind: models.ESGSubnetSelectorExternal}
}

func init() {
	registerDataSource("mso_esg_external_subnet_selector", NewESGExternalSubnetSelectorDataSource)
}
