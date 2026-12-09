package provider

import (
	"github.com/CiscoDevNet/terraform-provider-mso/internal/models"
	"github.com/hashicorp/terraform-plugin-framework/resource"
)

func NewESGExternalSubnetSelectorResource() resource.Resource {
	return &ESGSubnetSelectorResource{kind: models.ESGSubnetSelectorExternal}
}

func init() {
	registerResource("mso_esg_external_subnet_selector", NewESGExternalSubnetSelectorResource)
}
