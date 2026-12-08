package provider

import (
	"testing"

	"github.com/CiscoDevNet/terraform-provider-mso/internal/models"
)

func TestAccMSOESGExternalSubnetSelectorDataSource(t *testing.T) {
	testAccESGSubnetSelectorDataSource(t, models.ESGSubnetSelectorExternal)
}
