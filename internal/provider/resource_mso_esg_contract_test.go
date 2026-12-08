package provider

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/CiscoDevNet/terraform-provider-mso/internal/models"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func TestAccMSOESGContractResource(t *testing.T) {
	name := testAccResourceName("terraform_esg_contract")
	siteName := testAccSiteName()
	const address = "mso_esg_contract.consumer"
	both := testAccMSOESGContractRolesConfig(name, siteName)
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccProviderPreCheck(t)
			testAccVersionCheck(t, "5.1")
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				PreConfig: func() { fmt.Println("Test: Manage the same ESG contract as consumer and provider") },
				Config:    both,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(address, "contract.type", "consumer"),
					resource.TestCheckResourceAttr("mso_esg_contract.provider", "contract.type", "provider"),
					resource.TestCheckResourceAttrPair(address, "contract.name", "mso_schema_template_contract.first", "contract_name"),
					resource.TestCheckResourceAttrPair(address, "contract.schema_id", "mso_esg.test", "schema_id"),
					resource.TestCheckResourceAttrPair(address, "contract.template_name", "mso_esg.test", "template_name"),
					resource.TestCheckResourceAttr("data.mso_esg.contract_parent", "contracts.#", "2"),
				),
			},
			{
				PreConfig:         func() { fmt.Println("Test: Import a standalone ESG contract by identifier") },
				ResourceName:      address,
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				PreConfig:        func() { fmt.Println("Test: Import a standalone ESG contract by structured identity") },
				Config:           both,
				ResourceName:     address,
				ImportState:      true,
				ImportStateKind:  resource.ImportBlockWithResourceIdentity,
				ImportStateCheck: testAccCheckESGContractImport(name+"_contract_first", "consumer"),
			},
			{
				PreConfig:   func() { fmt.Println("Test: Reject a second resource for the same ESG contract role") },
				Config:      testAccMSOESGDuplicateContractConfig(name, siteName),
				ExpectError: regexp.MustCompile(`ESG Contract Already Exists`),
			},
			{
				PreConfig: func() { fmt.Println("Test: Replace the consumer association and keep the provider association") },
				Config:    testAccMSOESGContractReplacementConfig(name, siteName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(address, plancheck.ResourceActionDestroyBeforeCreate)},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair(address, "contract.name", "mso_schema_template_contract.second", "contract_name"),
					resource.TestCheckResourceAttrPair("mso_esg_contract.provider", "contract.name", "mso_schema_template_contract.first", "contract_name"),
					resource.TestCheckResourceAttr("data.mso_esg.contract_parent", "contracts.#", "2"),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Delete one ESG contract association and keep its sibling") },
				Config:    testAccMSOESGProviderContractConfig(name, siteName),
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccCheckESGContractCount("mso_esg.test", models.ESGContractRelationship, 1),
					resource.TestCheckResourceAttr("mso_esg_contract.provider", "contract.type", "provider"),
				),
			},
		},
	})
}

func testAccMSOESGContractPrerequisitesConfig(name, siteName string) string {
	return fmt.Sprintf(`%s
resource "mso_schema_template_filter_entry" "contract" {
  schema_id          = mso_schema.esg_test.id
  template_name      = mso_schema_site.esg_test.template_name
  name               = %[2]q
  display_name       = %[2]q
  entry_name         = "allow"
  entry_display_name = "allow"
}

resource "mso_schema_template_contract" "first" {
  schema_id     = mso_schema_template_filter_entry.contract.schema_id
  template_name = mso_schema_template_filter_entry.contract.template_name
  contract_name = %[3]q
  display_name  = %[3]q
  filter_type   = "bothWay"
  scope         = "context"
  filter_relationship {
    filter_name = mso_schema_template_filter_entry.contract.name
    filter_type = "bothWay"
    action      = "permit"
  }
}

resource "mso_schema_template_contract" "second" {
  schema_id     = mso_schema_template_filter_entry.contract.schema_id
  template_name = mso_schema_template_filter_entry.contract.template_name
  contract_name = %[4]q
  display_name  = %[4]q
  filter_type   = "bothWay"
  scope         = "context"
  filter_relationship {
    filter_name = mso_schema_template_filter_entry.contract.name
    filter_type = "bothWay"
    action      = "permit"
  }
}
`, testAccMSOESGPrerequisitesConfig(name, siteName), name+"_filter", name+"_contract_first", name+"_contract_second")
}

func testAccMSOESGContractParentConfig(name, siteName string) string {
	return fmt.Sprintf(`%s
resource "mso_esg" "test" {
  schema_id     = mso_schema.esg_test.id
  template_name = mso_schema_site.esg_test.template_name
  anp_name      = mso_schema_template_anp.esg_test.name
  name          = %q
  intra_esg     = "enforced"
  vrf = {
    name = mso_schema_template_vrf.esg_test.name
  }
}
`, testAccMSOESGContractPrerequisitesConfig(name, siteName), name+"_esg")
}

func testAccMSOESGContractRolesConfig(name, siteName string) string {
	return fmt.Sprintf(`%s
resource "mso_esg_contract" "consumer" {
  schema_id     = mso_esg.test.schema_id
  template_name = mso_esg.test.template_name
  anp_name      = mso_esg.test.anp_name
  esg_name      = mso_esg.test.name
  contract = {
    name = mso_schema_template_contract.first.contract_name
    type = "consumer"
  }
}

data "mso_esg" "contract_parent" {
  schema_id     = mso_esg.test.schema_id
  template_name = mso_esg.test.template_name
  anp_name      = mso_esg.test.anp_name
  name          = mso_esg.test.name
  depends_on    = [mso_esg_contract.consumer, mso_esg_contract.provider]
}
`, testAccMSOESGProviderContractResourceConfig(name, siteName))
}

func testAccMSOESGProviderContractResourceConfig(name, siteName string) string {
	return fmt.Sprintf(`%s
resource "mso_esg_contract" "provider" {
  schema_id     = mso_esg.test.schema_id
  template_name = mso_esg.test.template_name
  anp_name      = mso_esg.test.anp_name
  esg_name      = mso_esg.test.name
  contract = {
    name          = mso_schema_template_contract.first.contract_name
    schema_id     = mso_schema_template_contract.first.schema_id
    template_name = mso_schema_template_contract.first.template_name
    type          = "provider"
  }
}
`, testAccMSOESGContractParentConfig(name, siteName))
}

func testAccMSOESGProviderContractConfig(name, siteName string) string {
	return fmt.Sprintf(`%s
data "mso_esg" "contract_parent" {
  schema_id     = mso_esg.test.schema_id
  template_name = mso_esg.test.template_name
  anp_name      = mso_esg.test.anp_name
  name          = mso_esg.test.name
  depends_on    = [mso_esg_contract.provider]
}
`, testAccMSOESGProviderContractResourceConfig(name, siteName))
}

func testAccMSOESGContractReplacementConfig(name, siteName string) string {
	return fmt.Sprintf(`%s
resource "mso_esg_contract" "consumer" {
  schema_id     = mso_esg.test.schema_id
  template_name = mso_esg.test.template_name
  anp_name      = mso_esg.test.anp_name
  esg_name      = mso_esg.test.name
  contract = {
    name = mso_schema_template_contract.second.contract_name
    type = "consumer"
  }
}

data "mso_esg" "contract_parent" {
  schema_id     = mso_esg.test.schema_id
  template_name = mso_esg.test.template_name
  anp_name      = mso_esg.test.anp_name
  name          = mso_esg.test.name
  depends_on    = [mso_esg_contract.consumer, mso_esg_contract.provider]
}
`, testAccMSOESGProviderContractResourceConfig(name, siteName))
}

func testAccMSOESGDuplicateContractConfig(name, siteName string) string {
	return fmt.Sprintf(`%s
resource "mso_esg_contract" "duplicate" {
  schema_id     = mso_esg_contract.consumer.schema_id
  template_name = mso_esg_contract.consumer.template_name
  anp_name      = mso_esg_contract.consumer.anp_name
  esg_name      = mso_esg_contract.consumer.esg_name
  contract      = mso_esg_contract.consumer.contract
}
`, testAccMSOESGContractRolesConfig(name, siteName))
}

func testAccCheckESGContractImport(contractName, role string) resource.ImportStateCheckFunc {
	return func(states []*terraform.InstanceState) error {
		if len(states) != 1 {
			return fmt.Errorf("expected one imported ESG contract entry, got %d", len(states))
		}
		attributes := states[0].Attributes
		if attributes["contract.name"] != contractName || attributes["contract.type"] != role {
			return fmt.Errorf("unexpected imported contract %q in role %q", attributes["contract.name"], attributes["contract.type"])
		}
		if attributes["contract.schema_id"] == "" || attributes["contract.schema_id"] != attributes["schema_id"] ||
			attributes["contract.template_name"] == "" || attributes["contract.template_name"] != attributes["template_name"] {
			return fmt.Errorf("the imported contract reference does not match the parent ESG scope")
		}
		expected := fmt.Sprintf(
			"%s/%s/%s/%s/%s/%s",
			attributes["schema_id"], attributes["template_name"], attributes["anp_name"], attributes["esg_name"],
			attributes["contract.schema_id"], attributes["contract.template_name"],
		)
		if role != "" {
			expected += "/" + role
		}
		expected += "/" + contractName
		if attributes["id"] != expected {
			return fmt.Errorf("imported contract ID %q, want %q", attributes["id"], expected)
		}
		return nil
	}
}
