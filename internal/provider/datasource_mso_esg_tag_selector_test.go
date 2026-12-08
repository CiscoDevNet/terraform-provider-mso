package provider

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccMSOESGTagSelectorDataSource(t *testing.T) {
	name := testAccResourceName("terraform_esg_tag_selector_data")
	site := testAccSiteName()
	const address = "data.mso_esg_tag_selector.test"
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccProviderPreCheck(t)
			testAccVersionCheck(t, "5.1")
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				PreConfig: func() { fmt.Println("Test: Look up a selector by its complete tag identity") },
				Config:    testAccESGTagSelectorDataSourceConfig(name, site),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair(address, "id", "mso_esg_tag_selector.test", "id"),
					resource.TestCheckResourceAttr(address, "key", "environment"),
					resource.TestCheckResourceAttr(address, "operator", "equals"),
					resource.TestCheckResourceAttr(address, "value", "production"),
					resource.TestCheckResourceAttr(address, "description", "Production endpoints"),
				),
			},
			{
				PreConfig:   func() { fmt.Println("Test: Report a missing ESG tag selector with the same key") },
				Config:      testAccESGTagSelectorMissingDataSourceConfig(name, site),
				ExpectError: regexp.MustCompile(`ESG Tag Selector Not Found`),
			},
		},
	})
}

func testAccESGTagSelectorDataSourceConfig(name, site string) string {
	return testAccESGTagSelectorCreateConfig(name, site) + `
data "mso_esg_tag_selector" "test" {
  schema_id     = mso_esg_tag_selector.test.schema_id
  template_name = mso_esg_tag_selector.test.template_name
  anp_name      = mso_esg_tag_selector.test.anp_name
  esg_name      = mso_esg_tag_selector.test.esg_name
  key           = mso_esg_tag_selector.test.key
  operator      = mso_esg_tag_selector.test.operator
  value         = mso_esg_tag_selector.test.value
}
`
}

func testAccESGTagSelectorMissingDataSourceConfig(name, site string) string {
	return testAccESGTagSelectorCreateConfig(name, site) + `
data "mso_esg_tag_selector" "missing" {
  schema_id     = mso_esg_tag_selector.test.schema_id
  template_name = mso_esg_tag_selector.test.template_name
  anp_name      = mso_esg_tag_selector.test.anp_name
  esg_name      = mso_esg_tag_selector.test.esg_name
  key           = mso_esg_tag_selector.test.key
  operator      = mso_esg_tag_selector.test.operator
  value         = "nonexistent"
}
`
}
