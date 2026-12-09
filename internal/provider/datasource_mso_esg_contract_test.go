package provider

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccMSOESGContractDataSource(t *testing.T) {
	name := testAccResourceName("terraform_esg_contract_ds")
	siteName := testAccSiteName()
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccProviderPreCheck(t)
			testAccVersionCheck(t, "5.1")
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				PreConfig: func() { fmt.Println("Test: Read an ESG contract with omitted locator scope") },
				Config:    testAccMSOESGContractDataSourceConfig(name, siteName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair("data.mso_esg_contract.test", "id", "mso_esg_contract.provider", "id"),
					resource.TestCheckResourceAttr("data.mso_esg_contract.test", "contract.type", "provider"),
					resource.TestCheckResourceAttrPair("data.mso_esg_contract.test", "contract.schema_id", "mso_esg.test", "schema_id"),
					resource.TestCheckResourceAttrPair("data.mso_esg_contract.test", "contract.template_name", "mso_esg.test", "template_name"),
				),
			},
			{
				PreConfig:   func() { fmt.Println("Test: Reject a missing contract relationship for the other role") },
				Config:      testAccMSOESGContractDataSourceMissingConfig(name, siteName),
				ExpectError: regexp.MustCompile(`ESG Contract Not Found`),
			},
		},
	})
}

func testAccMSOESGContractDataSourceConfig(name, siteName string) string {
	return fmt.Sprintf(`%s
data "mso_esg_contract" "test" {
  schema_id     = mso_esg_contract.provider.schema_id
  template_name = mso_esg_contract.provider.template_name
  anp_name      = mso_esg_contract.provider.anp_name
  esg_name      = mso_esg_contract.provider.esg_name
  contract = {
    name = mso_esg_contract.provider.contract.name
    type = "provider"
  }
}
`, testAccMSOESGProviderContractResourceConfig(name, siteName))
}

func testAccMSOESGContractDataSourceMissingConfig(name, siteName string) string {
	return fmt.Sprintf(`%s
data "mso_esg_contract" "missing" {
  schema_id     = mso_esg_contract.provider.schema_id
  template_name = mso_esg_contract.provider.template_name
  anp_name      = mso_esg_contract.provider.anp_name
  esg_name      = mso_esg_contract.provider.esg_name
  contract = {
    name = mso_esg_contract.provider.contract.name
    type = "consumer"
  }
}
`, testAccMSOESGContractDataSourceConfig(name, siteName))
}
