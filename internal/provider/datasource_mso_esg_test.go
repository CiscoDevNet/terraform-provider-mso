package provider

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccMSOESGDataSource(t *testing.T) {
	name := testAccResourceName("terraform_esg")
	siteName := testAccSiteName()

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccProviderPreCheck(t)
			testAccVersionCheck(t, "5.1")
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				PreConfig: func() { fmt.Println("Test: Read ESG attributes with the data source") },
				Config:    testAccMSOESGDataSourceConfig(name, siteName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair("data.mso_esg.test", "id", "mso_esg.test", "id"),
					resource.TestCheckResourceAttrPair("data.mso_esg.test", "schema_id", "mso_esg.test", "schema_id"),
					resource.TestCheckResourceAttrPair("data.mso_esg.test", "template_name", "mso_esg.test", "template_name"),
					resource.TestCheckResourceAttrPair("data.mso_esg.test", "anp_name", "mso_esg.test", "anp_name"),
					resource.TestCheckResourceAttrPair("data.mso_esg.test", "name", "mso_esg.test", "name"),
					resource.TestCheckResourceAttrPair("data.mso_esg.test", "display_name", "mso_esg.test", "display_name"),
					resource.TestCheckResourceAttrPair("data.mso_esg.test", "shutdown", "mso_esg.test", "shutdown"),
					resource.TestCheckResourceAttrPair("data.mso_esg.test", "preferred_group", "mso_esg.test", "preferred_group"),
					resource.TestCheckResourceAttrPair("data.mso_esg.test", "vrf.name", "mso_schema_template_vrf.esg_test", "name"),
					resource.TestCheckResourceAttrPair("data.mso_esg.test", "vrf.schema_id", "mso_schema.esg_test", "id"),
					resource.TestCheckResourceAttr("data.mso_esg.test", "vrf.template_name", name+"_template"),
					resource.TestCheckResourceAttr("data.mso_esg.test", "deployment_immediacy", "lazy"),
					resource.TestCheckResourceAttr("data.mso_esg.test", "annotations.managed_by", "platform-team"),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Refresh ESG data source after changing the ESG") },
				Config:    testAccMSOESGDataSourceUpdateConfig(name, siteName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair("data.mso_esg.test", "id", "mso_esg.test", "id"),
					resource.TestCheckResourceAttrPair("data.mso_esg.test", "schema_id", "mso_schema.esg_test", "id"),
					resource.TestCheckResourceAttr("data.mso_esg.test", "template_name", name+"_template"),
					resource.TestCheckResourceAttr("data.mso_esg.test", "anp_name", name+"_anp"),
					resource.TestCheckResourceAttr("data.mso_esg.test", "name", name+"_esg"),
					resource.TestCheckResourceAttr("data.mso_esg.test", "display_name", name+" ESG updated"),
					resource.TestCheckResourceAttr("data.mso_esg.test", "description", "ESG acceptance test"),
					resource.TestCheckResourceAttr("data.mso_esg.test", "intra_esg", "enforced"),
					resource.TestCheckResourceAttr("data.mso_esg.test", "shutdown", "true"),
					resource.TestCheckResourceAttr("data.mso_esg.test", "preferred_group", "true"),
					resource.TestCheckResourceAttr("data.mso_esg.test", "vrf.name", name+"_vrf"),
					resource.TestCheckResourceAttrPair("data.mso_esg.test", "vrf.schema_id", "mso_schema.esg_test", "id"),
					resource.TestCheckResourceAttr("data.mso_esg.test", "vrf.template_name", name+"_template"),
					resource.TestCheckResourceAttr("data.mso_esg.test", "deployment_immediacy", "immediate"),
					resource.TestCheckResourceAttr("data.mso_esg.test", "annotations.managed_by", "platform-team"),
				),
			},
		},
	})
}

func TestAccMSOESGDataSourceInvalid(t *testing.T) {
	name := testAccResourceName("terraform_esg_data_invalid")
	siteName := testAccSiteName()
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccProviderPreCheck(t)
			testAccVersionCheck(t, "5.1")
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				PreConfig:   func() { fmt.Println("Test: Reject ESG data source when the schema does not exist") },
				Config:      testAccMSOESGDataSourceMissingSchemaConfig(),
				ExpectError: regexp.MustCompile(`ESG Schema Not Found`),
			},
			{
				PreConfig:   func() { fmt.Println("Test: Reject ESG data source when the template does not exist") },
				Config:      testAccMSOESGDataSourceMissingTemplateConfig(name, siteName),
				ExpectError: regexp.MustCompile(`ESG Template Not Found`),
			},
			{
				PreConfig:   func() { fmt.Println("Test: Reject ESG data source when the ANP does not exist") },
				Config:      testAccMSOESGDataSourceMissingANPConfig(name, siteName),
				ExpectError: regexp.MustCompile(`ESG ANP Not Found`),
			},
			{
				PreConfig:   func() { fmt.Println("Test: Reject ESG data source when the ESG does not exist") },
				Config:      testAccMSOESGDataSourceMissingESGConfig(name, siteName),
				ExpectError: regexp.MustCompile(`ESG Not Found`),
			},
		},
	})
}

func testAccMSOESGDataSourceConfig(name, siteName string) string {
	return fmt.Sprintf(`%s
resource "mso_esg" "test" {
  schema_id     = mso_schema.esg_test.id
  template_name = %q
  anp_name      = mso_schema_template_anp.esg_test.name
  name          = %q
  vrf           = { name = mso_schema_template_vrf.esg_test.name }
  annotations   = { managed_by = "platform-team" }
}
data "mso_esg" "test" {
  schema_id     = mso_esg.test.schema_id
  template_name = mso_esg.test.template_name
  anp_name      = mso_esg.test.anp_name
  name          = mso_esg.test.name
  depends_on    = [mso_esg.test]
}
`, testAccMSOESGPrerequisitesConfig(name, siteName), name+"_template", name+"_esg")
}

func testAccMSOESGDataSourceUpdateConfig(name, siteName string) string {
	return fmt.Sprintf(`%s
data "mso_esg" "test" {
  schema_id     = mso_esg.test.schema_id
  template_name = mso_esg.test.template_name
  anp_name      = mso_esg.test.anp_name
  name          = mso_esg.test.name
  depends_on    = [mso_esg.test]
}
`, testAccMSOESGUpdateConfig(name, siteName))
}

func testAccMSOESGDataSourceMissingESGConfig(name, siteName string) string {
	return fmt.Sprintf(`%s
resource "mso_esg" "test" {
  schema_id     = mso_schema.esg_test.id
  template_name = %q
  anp_name      = mso_schema_template_anp.esg_test.name
  name          = %q
  vrf           = { name = mso_schema_template_vrf.esg_test.name }
}
data "mso_esg" "missing" {
  schema_id     = mso_schema.esg_test.id
  template_name = %q
  anp_name      = mso_schema_template_anp.esg_test.name
  name          = %q
  depends_on    = [mso_esg.test]
}
`, testAccMSOESGPrerequisitesConfig(name, siteName), name+"_template", name+"_esg", name+"_template", name+"_missing_esg")
}

func testAccMSOESGDataSourceMissingTemplateConfig(name, siteName string) string {
	return fmt.Sprintf(`%s
data "mso_esg" "test" {
  schema_id     = mso_schema.esg_test.id
  template_name = "missing_template"
  anp_name      = mso_schema_template_anp.esg_test.name
  name          = %q
}
`, testAccMSOESGPrerequisitesConfig(name, siteName), name+"_esg")
}

func testAccMSOESGDataSourceMissingANPConfig(name, siteName string) string {
	return fmt.Sprintf(`%s
data "mso_esg" "missing" {
  schema_id     = mso_esg.test.schema_id
  template_name = mso_esg.test.template_name
  anp_name      = "missing_anp"
  name          = mso_esg.test.name
}
`, testAccMSOESGCreateConfig(name, siteName))
}

func testAccMSOESGDataSourceMissingSchemaConfig() string {
	return `data "mso_esg" "missing" {
  schema_id     = "00000000-0000-0000-0000-000000000000"
  template_name = "missing_template"
  anp_name      = "missing_anp"
  name          = "missing_esg"
}`
}
