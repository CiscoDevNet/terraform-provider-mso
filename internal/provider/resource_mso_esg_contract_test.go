package provider

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/CiscoDevNet/terraform-provider-mso/internal/models"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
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

func TestAccMSOESGContractsCrossSchema(t *testing.T) {
	name := testAccResourceName("terraform_esg_contract_remote")
	siteName := testAccSiteName()
	const (
		relationship       = "mso_esg_contract.remote"
		intraContract      = "mso_esg_intra_esg_contract.remote"
		relationshipTarget = "mso_schema_template_contract.remote_relationship"
		intraTarget        = "mso_schema_template_contract.remote_intra"
		replacementTarget  = "mso_schema_template_contract.replacement_intra"
	)

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccProviderPreCheck(t)
			testAccVersionCheck(t, "5.1")
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				PreConfig: func() {
					fmt.Println("Test: Manage and read ESG contracts from another schema in the same tenant")
				},
				Config: testAccMSOESGContractsCrossSchemaConfig(name, siteName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccCheckESGContractScope(relationship, relationshipTarget),
					testAccCheckESGContractScope(intraContract, intraTarget),
					testAccCheckESGContractScope("data."+relationship, relationshipTarget),
					testAccCheckESGContractScope("data."+intraContract, intraTarget),
					resource.TestCheckResourceAttr(relationship, "contract.type", "consumer"),
					resource.TestCheckResourceAttr("data."+relationship, "contract.type", "consumer"),
					resource.TestCheckResourceAttrPair("data."+relationship, "id", relationship, "id"),
					resource.TestCheckResourceAttrPair("data."+intraContract, "id", intraContract, "id"),
				),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Replace ESG contract associations when the new references are computed during apply")
				},
				Config: testAccMSOESGContractsComputedReferencesConfig(name, siteName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectUnknownValue(relationship, tfjsonpath.New("contract")),
						plancheck.ExpectUnknownValue(intraContract, tfjsonpath.New("contract")),
						plancheck.ExpectResourceAction(relationship, plancheck.ResourceActionDestroyBeforeCreate),
						plancheck.ExpectResourceAction(intraContract, plancheck.ResourceActionDestroyBeforeCreate),
					},
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccCheckESGContractScope(relationship, relationshipTarget),
					testAccCheckESGContractScope(intraContract, replacementTarget),
					testAccCheckESGContractScope("data."+relationship, relationshipTarget),
					testAccCheckESGContractScope("data."+intraContract, replacementTarget),
					resource.TestCheckResourceAttr(relationship, "contract.type", "provider"),
					resource.TestCheckResourceAttr("data."+relationship, "contract.type", "provider"),
					resource.TestCheckResourceAttrPair("data."+relationship, "id", relationship, "id"),
					resource.TestCheckResourceAttrPair("data."+intraContract, "id", intraContract, "id"),
				),
			},
		},
	})
}

func testAccCheckESGContractScope(address, target string) resource.TestCheckFunc {
	return resource.ComposeAggregateTestCheckFunc(
		resource.TestCheckResourceAttrPair(address, "schema_id", "mso_esg.test", "schema_id"),
		resource.TestCheckResourceAttrPair(address, "template_name", "mso_esg.test", "template_name"),
		resource.TestCheckResourceAttrPair(address, "contract.name", target, "contract_name"),
		resource.TestCheckResourceAttrPair(address, "contract.schema_id", target, "schema_id"),
		resource.TestCheckResourceAttrPair(address, "contract.template_name", target, "template_name"),
	)
}

func testAccMSOESGContractsCrossSchemaConfig(name, siteName string) string {
	return testAccMSOESGContractsWithReferencesConfig(name, siteName,
		`{
    name          = mso_schema_template_contract.remote_relationship.contract_name
    schema_id     = mso_schema_template_contract.remote_relationship.schema_id
    template_name = mso_schema_template_contract.remote_relationship.template_name
    type          = "consumer"
  }`,
		`{
    name          = mso_schema_template_contract.remote_intra.contract_name
    schema_id     = mso_schema_template_contract.remote_intra.schema_id
    template_name = mso_schema_template_contract.remote_intra.template_name
  }`,
	)
}

func testAccMSOESGContractsComputedReferencesConfig(name, siteName string) string {
	return testAccMSOESGContractsWithReferencesConfig(name, siteName,
		"terraform_data.relationship_contract.output",
		"terraform_data.intra_contract.output",
	) + `
resource "terraform_data" "relationship_contract" {
  input = {
    name          = mso_schema_template_contract.remote_relationship.contract_name
    schema_id     = mso_schema_template_contract.remote_relationship.schema_id
    template_name = mso_schema_template_contract.remote_relationship.template_name
    type          = "provider"
  }
}

resource "terraform_data" "intra_contract" {
  input = {
    name          = mso_schema_template_contract.replacement_intra.contract_name
    schema_id     = mso_schema_template_contract.replacement_intra.schema_id
    template_name = mso_schema_template_contract.replacement_intra.template_name
  }
}
`
}

func testAccMSOESGContractsWithReferencesConfig(name, siteName, relationshipReference, intraReference string) string {
	return fmt.Sprintf(`%s%s
resource "mso_esg" "test" {
  schema_id     = mso_schema.esg_test.id
  template_name = mso_schema_site.esg_test.template_name
  anp_name      = mso_schema_template_anp.esg_test.name
  name          = %[3]q
  intra_esg     = "enforced"

  vrf = {
    name = mso_schema_template_vrf.esg_test.name
  }
}

resource "mso_schema_template_filter_entry" "remote" {
  schema_id          = mso_schema_site.remote.schema_id
  template_name      = mso_schema_site.remote.template_name
  name               = %[4]q
  display_name       = %[4]q
  entry_name         = "allow"
  entry_display_name = "allow"
}

resource "mso_schema_template_contract" "remote_relationship" {
  schema_id     = mso_schema_template_filter_entry.remote.schema_id
  template_name = mso_schema_template_filter_entry.remote.template_name
  contract_name = "${mso_schema_template_filter_entry.remote.name}_relationship"
  display_name  = "${mso_schema_template_filter_entry.remote.name}_relationship"
  filter_type   = "bothWay"
  scope         = "context"

  filter_relationship {
    filter_name = mso_schema_template_filter_entry.remote.name
    filter_type = "bothWay"
    action      = "permit"
  }
}

resource "mso_schema_template_contract" "remote_intra" {
  schema_id     = mso_schema_template_filter_entry.remote.schema_id
  template_name = mso_schema_template_filter_entry.remote.template_name
  contract_name = "${mso_schema_template_filter_entry.remote.name}_intra"
  display_name  = "${mso_schema_template_filter_entry.remote.name}_intra"
  filter_type   = "bothWay"
  scope         = "context"

  filter_relationship {
    filter_name = mso_schema_template_filter_entry.remote.name
    filter_type = "bothWay"
    action      = "permit"
  }
}

resource "mso_schema_template_contract" "replacement_intra" {
  schema_id     = mso_schema_template_filter_entry.remote.schema_id
  template_name = mso_schema_template_filter_entry.remote.template_name
  contract_name = "${mso_schema_template_filter_entry.remote.name}_intra_alt"
  display_name  = "${mso_schema_template_filter_entry.remote.name}_intra_alt"
  filter_type   = "bothWay"
  scope         = "context"

  filter_relationship {
    filter_name = mso_schema_template_filter_entry.remote.name
    filter_type = "bothWay"
    action      = "permit"
  }
}

resource "mso_esg_contract" "remote" {
  schema_id     = mso_esg.test.schema_id
  template_name = mso_esg.test.template_name
  anp_name      = mso_esg.test.anp_name
  esg_name      = mso_esg.test.name

  contract = %[5]s
}

resource "mso_esg_intra_esg_contract" "remote" {
  schema_id     = mso_esg.test.schema_id
  template_name = mso_esg.test.template_name
  anp_name      = mso_esg.test.anp_name
  esg_name      = mso_esg.test.name

  contract = %[6]s
}

data "mso_esg_contract" "remote" {
  schema_id     = mso_esg_contract.remote.schema_id
  template_name = mso_esg_contract.remote.template_name
  anp_name      = mso_esg_contract.remote.anp_name
  esg_name      = mso_esg_contract.remote.esg_name
  contract      = mso_esg_contract.remote.contract
}

data "mso_esg_intra_esg_contract" "remote" {
  schema_id     = mso_esg_intra_esg_contract.remote.schema_id
  template_name = mso_esg_intra_esg_contract.remote.template_name
  anp_name      = mso_esg_intra_esg_contract.remote.anp_name
  esg_name      = mso_esg_intra_esg_contract.remote.esg_name
  contract      = mso_esg_intra_esg_contract.remote.contract
}
`,
		testAccMSOESGPrerequisitesConfig(name, siteName),
		testAccMSOESGRemoteTemplateConfig(name),
		name+"_esg",
		name+"_filter",
		relationshipReference,
		intraReference,
	)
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
