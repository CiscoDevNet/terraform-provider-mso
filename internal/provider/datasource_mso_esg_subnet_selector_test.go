package provider

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/CiscoDevNet/terraform-provider-mso/internal/models"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccMSOESGSubnetSelectorDataSource(t *testing.T) {
	testAccESGSubnetSelectorDataSource(t, models.ESGSubnetSelectorInternal)
}

func testAccESGSubnetSelectorDataSource(t *testing.T, kind models.ESGSubnetSelectorKind) {
	t.Helper()
	name := testAccResourceName("terraform_esg_subnet_read")
	parent := testAccESGSubnetSelectorParentConfig(name, testAccSiteName(), "parent", "")
	resourceName := "mso_" + subnetSelectorTypeName(kind) + ".test"
	dataSourceName := "data." + resourceName
	ip := "192.0.2.0/26"
	shared := kind == models.ESGSubnetSelectorExternal
	present := parent + testAccESGSubnetSelectorConfig(kind, "test", ip, "observed", &shared)
	checks := []resource.TestCheckFunc{
		resource.TestCheckResourceAttrPair(dataSourceName, "id", resourceName, "id"),
		resource.TestCheckResourceAttrPair(dataSourceName, "schema_id", resourceName, "schema_id"),
		resource.TestCheckResourceAttrPair(dataSourceName, "template_name", resourceName, "template_name"),
		resource.TestCheckResourceAttrPair(dataSourceName, "anp_name", resourceName, "anp_name"),
		resource.TestCheckResourceAttrPair(dataSourceName, "esg_name", resourceName, "esg_name"),
		resource.TestCheckResourceAttr(dataSourceName, "ip", ip),
		resource.TestCheckResourceAttr(dataSourceName, "description", "observed"),
	}
	if shared {
		checks = append(checks, resource.TestCheckResourceAttr(dataSourceName, "shared", "true"))
	}
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccProviderPreCheck(t)
			testAccVersionCheck(t, "5.1")
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				PreConfig: func() { fmt.Println("Test: Read the selector with", dataSourceName) },
				Config:    present + testAccESGSubnetSelectorDataSourceConfig(kind, ip),
				Check:     resource.ComposeAggregateTestCheckFunc(checks...),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Reject a lookup for a nonexistent IP with", dataSourceName)
				},
				Config:      present + testAccESGSubnetSelectorDataSourceConfig(kind, "192.0.2.250"),
				ExpectError: regexp.MustCompile(`ESG Subnet Selector Not Found`),
			},
		},
	})
}

func testAccESGSubnetSelectorDataSourceConfig(kind models.ESGSubnetSelectorKind, ip string) string {
	typeName := subnetSelectorTypeName(kind)
	return fmt.Sprintf(`
data "mso_%[1]s" "test" {
  schema_id     = mso_%[1]s.test.schema_id
  template_name = mso_%[1]s.test.template_name
  anp_name      = mso_%[1]s.test.anp_name
  esg_name      = mso_%[1]s.test.esg_name
  ip            = %[2]q
}
`, typeName, ip)
}
