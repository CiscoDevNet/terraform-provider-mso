package provider

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccMSOESGEPGSelectorDataSource(t *testing.T) {
	testAccMSOESGEPGSelectorDataSource(t, esgEPGSelectorFixture)
}

func TestAccMSOESGExternalEPGSelectorDataSource(t *testing.T) {
	testAccMSOESGEPGSelectorDataSource(t, esgExternalEPGSelectorFixture)
}

func testAccMSOESGEPGSelectorDataSource(t *testing.T, fixture esgEPGSelectorAcceptanceFixture) {
	t.Helper()
	name := testAccResourceName("terraform_esg_epg_selector_lookup")
	siteName := testAccSiteName()
	address := fixture.resourceType + ".first"
	lookupAddress := "data." + fixture.resourceType + ".test"
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccProviderPreCheck(t)
			testAccVersionCheck(t, "5.1")
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				PreConfig: func() { fmt.Println("Test: Read the", fixture.resourceType, "data source") },
				Config:    testAccMSOESGEPGSelectorDataSourceConfig(name, siteName, fixture, "first", "initial"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair(lookupAddress, "id", address, "id"),
					resource.TestCheckResourceAttrPair(lookupAddress, fixture.reference+".name", address, fixture.reference+".name"),
					resource.TestCheckResourceAttr(lookupAddress, "description", "initial"),
				),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Refresh the", fixture.resourceType, "data source after an update")
				},
				Config: testAccMSOESGEPGSelectorDataSourceConfig(name, siteName, fixture, "first", "updated"),
				Check:  resource.TestCheckResourceAttr(lookupAddress, "description", "updated"),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Reject the", fixture.resourceType, "data source when the selector is missing")
				},
				Config:      testAccMSOESGEPGSelectorDataSourceConfig(name, siteName, fixture, "second", "updated"),
				ExpectError: regexp.MustCompile("Selector Not Found"),
			},
		},
	})
}

func testAccMSOESGEPGSelectorDataSourceConfig(name, siteName string, fixture esgEPGSelectorAcceptanceFixture, target, description string) string {
	return fmt.Sprintf(`%[1]s
data "%[2]s" "test" {
  schema_id     = %[2]s.first.schema_id
  template_name = %[2]s.first.template_name
  anp_name      = %[2]s.first.anp_name
  esg_name      = %[2]s.first.esg_name
  %[3]s         = { name = %[4]s[%[5]d].%[6]s }
  depends_on    = [%[2]s.first]
}
`, testAccMSOESGEPGSelectorResourceConfig(name, siteName, fixture, "first", description, false, false),
		fixture.resourceType, fixture.reference, fixture.target, esgEPGSelectorTestTargetIndex(target), fixture.targetName())
}
