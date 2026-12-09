package provider

import (
	"fmt"
	"testing"

	"github.com/CiscoDevNet/terraform-provider-mso/internal/models"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccMSOESGIntraESGContractResource(t *testing.T) {
	name := testAccResourceName("terraform_esg_intra_contract")
	siteName := testAccSiteName()
	const first = "mso_esg_intra_esg_contract.first"
	both := testAccMSOESGTwoIntraContractsConfig(name, siteName)
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccProviderPreCheck(t)
			testAccVersionCheck(t, "5.1")
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				PreConfig: func() { fmt.Println("Test: Create two standalone intra-ESG contracts") },
				Config:    both,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair(first, "contract.name", "mso_schema_template_contract.first", "contract_name"),
					resource.TestCheckResourceAttrPair(first, "contract.schema_id", "mso_esg.test", "schema_id"),
					resource.TestCheckResourceAttrPair(first, "contract.template_name", "mso_esg.test", "template_name"),
					resource.TestCheckResourceAttr("data.mso_esg.intra_parent", "intra_esg_contracts.#", "2"),
				),
			},
			{
				PreConfig:         func() { fmt.Println("Test: Import an intra-ESG contract by identifier") },
				ResourceName:      first,
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				PreConfig:        func() { fmt.Println("Test: Import an intra-ESG contract by structured identity") },
				Config:           both,
				ResourceName:     first,
				ImportState:      true,
				ImportStateKind:  resource.ImportBlockWithResourceIdentity,
				ImportStateCheck: testAccCheckESGContractImport(name+"_contract_first", ""),
			},
			{
				PreConfig: func() { fmt.Println("Test: Delete one intra-ESG contract and keep the other") },
				Config:    testAccMSOESGSingleIntraContractConfig(name, siteName),
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccCheckESGContractCount("mso_esg.test", models.ESGIntraESGContract, 1),
					resource.TestCheckResourceAttr("mso_esg_intra_esg_contract.second", "contract.name", name+"_contract_second"),
				),
			},
		},
	})
}

func testAccMSOESGIntraContractResourceConfig(name, siteName string) string {
	return fmt.Sprintf(`%s
resource "mso_esg_intra_esg_contract" "second" {
  schema_id     = mso_esg.test.schema_id
  template_name = mso_esg.test.template_name
  anp_name      = mso_esg.test.anp_name
  esg_name      = mso_esg.test.name
  contract = {
    name = mso_schema_template_contract.second.contract_name
  }
}
`, testAccMSOESGContractParentConfig(name, siteName))
}

func testAccMSOESGTwoIntraContractsConfig(name, siteName string) string {
	return fmt.Sprintf(`%s
resource "mso_esg_intra_esg_contract" "first" {
  schema_id     = mso_esg.test.schema_id
  template_name = mso_esg.test.template_name
  anp_name      = mso_esg.test.anp_name
  esg_name      = mso_esg.test.name
  contract = {
    name          = mso_schema_template_contract.first.contract_name
    schema_id     = mso_schema_template_contract.first.schema_id
    template_name = mso_schema_template_contract.first.template_name
  }
}

data "mso_esg" "intra_parent" {
  schema_id     = mso_esg.test.schema_id
  template_name = mso_esg.test.template_name
  anp_name      = mso_esg.test.anp_name
  name          = mso_esg.test.name
  depends_on    = [mso_esg_intra_esg_contract.first, mso_esg_intra_esg_contract.second]
}
`, testAccMSOESGIntraContractResourceConfig(name, siteName))
}

func testAccMSOESGSingleIntraContractConfig(name, siteName string) string {
	return fmt.Sprintf(`%s
data "mso_esg" "intra_parent" {
  schema_id     = mso_esg.test.schema_id
  template_name = mso_esg.test.template_name
  anp_name      = mso_esg.test.anp_name
  name          = mso_esg.test.name
  depends_on    = [mso_esg_intra_esg_contract.second]
}
`, testAccMSOESGIntraContractResourceConfig(name, siteName))
}
