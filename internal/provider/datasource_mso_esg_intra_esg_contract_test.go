package provider

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccMSOESGIntraESGContractDataSource(t *testing.T) {
	name := testAccResourceName("terraform_esg_intra_contract_ds")
	siteName := testAccSiteName()
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccProviderPreCheck(t)
			testAccVersionCheck(t, "5.1")
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				PreConfig: func() { fmt.Println("Test: Read an intra-ESG contract with omitted locator scope") },
				Config:    testAccMSOESGIntraContractDataSourceConfig(name, siteName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair("data.mso_esg_intra_esg_contract.test", "id", "mso_esg_intra_esg_contract.second", "id"),
					resource.TestCheckResourceAttrPair("data.mso_esg_intra_esg_contract.test", "contract.name", "mso_schema_template_contract.second", "contract_name"),
					resource.TestCheckResourceAttrPair("data.mso_esg_intra_esg_contract.test", "contract.schema_id", "mso_esg.test", "schema_id"),
				),
			},
			{
				PreConfig:   func() { fmt.Println("Test: Reject a missing intra-ESG contract") },
				Config:      testAccMSOESGIntraContractDataSourceMissingConfig(name, siteName),
				ExpectError: regexp.MustCompile(`Intra-ESG Contract Not Found`),
			},
		},
	})
}

func testAccMSOESGIntraContractDataSourceConfig(name, siteName string) string {
	return fmt.Sprintf(`%s
data "mso_esg_intra_esg_contract" "test" {
  schema_id     = mso_esg_intra_esg_contract.second.schema_id
  template_name = mso_esg_intra_esg_contract.second.template_name
  anp_name      = mso_esg_intra_esg_contract.second.anp_name
  esg_name      = mso_esg_intra_esg_contract.second.esg_name
  contract = {
    name = mso_esg_intra_esg_contract.second.contract.name
  }
}
`, testAccMSOESGIntraContractResourceConfig(name, siteName))
}

func testAccMSOESGIntraContractDataSourceMissingConfig(name, siteName string) string {
	return fmt.Sprintf(`%s
data "mso_esg_intra_esg_contract" "missing" {
  schema_id     = mso_esg_intra_esg_contract.second.schema_id
  template_name = mso_esg_intra_esg_contract.second.template_name
  anp_name      = mso_esg_intra_esg_contract.second.anp_name
  esg_name      = mso_esg_intra_esg_contract.second.esg_name
  contract = {
    name = mso_schema_template_contract.first.contract_name
  }
}
`, testAccMSOESGIntraContractDataSourceConfig(name, siteName))
}
