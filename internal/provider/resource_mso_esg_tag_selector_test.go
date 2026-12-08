package provider

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/CiscoDevNet/terraform-provider-mso/internal/models"
	"github.com/CiscoDevNet/terraform-provider-mso/internal/ndoapi"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func TestAccMSOESGTagSelectorResource(t *testing.T) {
	name := testAccResourceName("terraform_esg_tag_selector")
	site := testAccSiteName()
	const address = "mso_esg_tag_selector.test"
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccProviderPreCheck(t)
			testAccVersionCheck(t, "5.1")
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				PreConfig: func() { fmt.Println("Test: Create two ESG tag selectors with the same key") },
				Config:    testAccESGTagSelectorCreateConfig(name, site),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair(address, "esg_name", "mso_esg.test", "name"),
					resource.TestCheckResourceAttr(address, "key", "environment"),
					resource.TestCheckResourceAttr(address, "operator", "equals"),
					resource.TestCheckResourceAttr(address, "value", "production"),
					resource.TestCheckResourceAttr(address, "description", "Production endpoints"),
					resource.TestCheckResourceAttr("mso_esg_tag_selector.sibling", "value", "test"),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Reject creation of a duplicate ESG tag selector") },
				Config: testAccESGTagSelectorCreateConfig(name, site) + `
resource "mso_esg_tag_selector" "duplicate" {
  schema_id     = mso_esg_tag_selector.test.schema_id
  template_name = mso_esg_tag_selector.test.template_name
  anp_name      = mso_esg_tag_selector.test.anp_name
  esg_name      = mso_esg_tag_selector.test.esg_name
  key           = mso_esg_tag_selector.test.key
  operator      = mso_esg_tag_selector.test.operator
  value         = mso_esg_tag_selector.test.value
}
`,
				ExpectError: regexp.MustCompile(`ESG Tag Selector Already Exists`),
			},
			{
				PreConfig: func() { fmt.Println("Test: Clear a standalone ESG tag selector description in place") },
				Config:    testAccESGTagSelectorClearDescriptionConfig(name, site),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(address, plancheck.ResourceActionUpdate)},
				},
				Check: resource.TestCheckResourceAttr(address, "description", ""),
			},
			{
				PreConfig:         func() { fmt.Println("Test: Import an ESG tag selector by CLI ID") },
				ResourceName:      address,
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				PreConfig:       func() { fmt.Println("Test: Import an ESG tag selector by resource identity") },
				Config:          testAccESGTagSelectorClearDescriptionConfig(name, site),
				ResourceName:    address,
				ImportState:     true,
				ImportStateKind: resource.ImportBlockWithResourceIdentity,
				ImportStateCheck: func(states []*terraform.InstanceState) error {
					if len(states) != 1 {
						return fmt.Errorf("expected one imported ESG tag selector, got %d", len(states))
					}
					attributes := states[0].Attributes
					if attributes["key"] != "environment" || attributes["operator"] != "equals" ||
						attributes["value"] != "production" || attributes["esg_name"] != name+"_esg" {
						return fmt.Errorf("imported ESG tag selector does not match the configured identity")
					}
					return nil
				},
			},
			{
				PreConfig: func() { fmt.Println("Test: Replace the ESG tag selector when its operator changes") },
				Config:    testAccESGTagSelectorReplaceConfig(name, site),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(address, plancheck.ResourceActionDestroyBeforeCreate)},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(address, "operator", "contains"),
					resource.TestCheckResourceAttr("mso_esg_tag_selector.sibling", "value", "test"),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Delete one standalone selector and verify the survivor in NDO") },
				Config:    testAccESGTagSelectorSiblingConfig(name, site),
				Check:     testAccCheckSingleESGTagSelector(),
			},
			{
				PreConfig: func() { fmt.Println("Test: Read the surviving standalone tag selector through the parent data source") },
				Config:    testAccESGTagSelectorSiblingConfig(name, site) + testAccESGTagSelectorParentDataSourceConfig(),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.mso_esg.tag_selectors", "tag_selectors.#", "1"),
					resource.TestCheckTypeSetElemNestedAttrs("data.mso_esg.tag_selectors", "tag_selectors.*", map[string]string{
						"key": "environment", "operator": "equals", "value": "test",
					}),
				),
			},
		},
	})
}

func testAccCheckSingleESGTagSelector() resource.TestCheckFunc {
	return func(state *terraform.State) error {
		sibling, found := state.RootModule().Resources["mso_esg_tag_selector.sibling"]
		if !found {
			return fmt.Errorf("surviving ESG tag selector is missing from state")
		}
		attributes := sibling.Primary.Attributes
		schema, err := ndoapi.GetSchema(testAccAPIClient(), attributes["schema_id"])
		if err != nil {
			return err
		}
		parent, err := schema.FindRequired(models.ESGPath(attributes["template_name"], attributes["anp_name"], attributes["esg_name"]))
		if err != nil {
			return err
		}
		items, _, err := ndoapi.ListField(parent.Object, models.ESGTagSelectorsField, ndoapi.OptionalField)
		if err != nil {
			return err
		}
		if len(items) != 1 {
			return fmt.Errorf("expected one tag selector in NDO after deletion, got %d", len(items))
		}
		entry, ok := items[0].(map[string]any)
		if !ok {
			return fmt.Errorf("unexpected tag selector type %T", items[0])
		}
		if entry["key"] != attributes["key"] || entry["operator"] != attributes["operator"] || entry["value"] != attributes["value"] {
			return fmt.Errorf("NDO tag selector does not match the surviving resource")
		}
		return nil
	}
}

func testAccESGTagSelectorParentConfig(name, site string) string {
	return fmt.Sprintf(`%s
resource "mso_esg" "test" {
  schema_id     = mso_schema_site.esg_test.schema_id
  template_name = mso_schema_site.esg_test.template_name
  anp_name      = mso_schema_template_anp.esg_test.name
  name          = %q
  vrf = {
    name = mso_schema_template_vrf.esg_test.name
  }
}
`, testAccMSOESGPrerequisitesConfig(name, site), name+"_esg")
}

func testAccESGTagSelectorSiblingConfig(name, site string) string {
	return testAccESGTagSelectorParentConfig(name, site) + `
resource "mso_esg_tag_selector" "sibling" {
  schema_id     = mso_esg.test.schema_id
  template_name = mso_esg.test.template_name
  anp_name      = mso_esg.test.anp_name
  esg_name      = mso_esg.test.name
  key           = "environment"
  operator      = "equals"
  value         = "test"
}
`
}

func testAccESGTagSelectorCreateConfig(name, site string) string {
	return testAccESGTagSelectorSiblingConfig(name, site) + `
resource "mso_esg_tag_selector" "test" {
  schema_id     = mso_esg.test.schema_id
  template_name = mso_esg.test.template_name
  anp_name      = mso_esg.test.anp_name
  esg_name      = mso_esg.test.name
  key           = "environment"
  operator      = "equals"
  value         = "production"
  description   = "Production endpoints"
}
`
}

func testAccESGTagSelectorClearDescriptionConfig(name, site string) string {
	return testAccESGTagSelectorSiblingConfig(name, site) + `
resource "mso_esg_tag_selector" "test" {
  schema_id     = mso_esg.test.schema_id
  template_name = mso_esg.test.template_name
  anp_name      = mso_esg.test.anp_name
  esg_name      = mso_esg.test.name
  key           = "environment"
  operator      = "equals"
  value         = "production"
  description   = ""
}
`
}

func testAccESGTagSelectorReplaceConfig(name, site string) string {
	return testAccESGTagSelectorSiblingConfig(name, site) + `
resource "mso_esg_tag_selector" "test" {
  schema_id     = mso_esg.test.schema_id
  template_name = mso_esg.test.template_name
  anp_name      = mso_esg.test.anp_name
  esg_name      = mso_esg.test.name
  key           = "environment"
  operator      = "contains"
  value         = "production"
}
`
}

func testAccESGTagSelectorParentDataSourceConfig() string {
	return `
data "mso_esg" "tag_selectors" {
  schema_id     = mso_esg.test.schema_id
  template_name = mso_esg.test.template_name
  anp_name      = mso_esg.test.anp_name
  name          = mso_esg.test.name
  depends_on    = [mso_esg_tag_selector.sibling]
}
`
}
