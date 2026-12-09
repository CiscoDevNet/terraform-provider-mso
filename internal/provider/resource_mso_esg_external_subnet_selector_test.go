package provider

import (
	"testing"

	"github.com/CiscoDevNet/terraform-provider-mso/internal/models"
)

func TestAccMSOESGExternalSubnetSelectorResource(t *testing.T) {
	testAccESGSubnetSelectorResource(t, models.ESGSubnetSelectorExternal)
}
