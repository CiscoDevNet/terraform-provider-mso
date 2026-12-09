package provider

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccMSOESGAnnotationDataSource(t *testing.T) {
	name := testAccResourceName("terraform_esg_annotation_data")
	siteName := testAccSiteName()
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccProviderPreCheck(t)
			testAccVersionCheck(t, "5.1")
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				PreConfig: func() { fmt.Println("Test: Read a standalone ESG annotation") },
				Config:    testAccMSOESGAnnotationDataSourceConfig(name, siteName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair("data.mso_esg_annotation.test", "id", "mso_esg_annotation.owner", "id"),
					resource.TestCheckResourceAttrPair("data.mso_esg_annotation.test", "schema_id", "mso_esg_annotation.owner", "schema_id"),
					resource.TestCheckResourceAttrPair("data.mso_esg_annotation.test", "template_name", "mso_esg_annotation.owner", "template_name"),
					resource.TestCheckResourceAttrPair("data.mso_esg_annotation.test", "anp_name", "mso_esg_annotation.owner", "anp_name"),
					resource.TestCheckResourceAttrPair("data.mso_esg_annotation.test", "esg_name", "mso_esg_annotation.owner", "esg_name"),
					resource.TestCheckResourceAttr("data.mso_esg_annotation.test", "key", "owner"),
					resource.TestCheckResourceAttr("data.mso_esg_annotation.test", "value", "network"),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Refresh the annotation data source after an update") },
				Config:    testAccMSOESGAnnotationDataSourceUpdateConfig(name, siteName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair("data.mso_esg_annotation.test", "id", "mso_esg_annotation.owner", "id"),
					resource.TestCheckResourceAttr("data.mso_esg_annotation.test", "key", "owner"),
					resource.TestCheckResourceAttr("data.mso_esg_annotation.test", "value", "operations"),
				),
			},
			{
				PreConfig:   func() { fmt.Println("Test: Reject a data source for a missing ESG annotation") },
				Config:      testAccMSOESGAnnotationMissingDataSourceConfig(name, siteName),
				ExpectError: regexp.MustCompile(`ESG Annotation Not Found`),
			},
			{
				PreConfig:   func() { fmt.Println("Test: Reject annotation data source when its ESG does not exist") },
				Config:      testAccMSOESGAnnotationDataSourceMissingParentConfig(name, siteName),
				ExpectError: regexp.MustCompile(`ESG Not Found`),
			},
			{
				PreConfig:   func() { fmt.Println("Test: Reject annotation data source when its schema does not exist") },
				Config:      testAccMSOESGAnnotationDataSourceMissingSchemaConfig(),
				ExpectError: regexp.MustCompile(`ESG Schema Not Found`),
			},
			{
				PreConfig:   func() { fmt.Println("Test: Reject annotation data source when its template does not exist") },
				Config:      testAccMSOESGAnnotationDataSourceMissingTemplateConfig(name, siteName),
				ExpectError: regexp.MustCompile(`ESG Template Not Found`),
			},
			{
				PreConfig:   func() { fmt.Println("Test: Reject annotation data source when its ANP does not exist") },
				Config:      testAccMSOESGAnnotationDataSourceMissingANPConfig(name, siteName),
				ExpectError: regexp.MustCompile(`ESG ANP Not Found`),
			},
		},
	})
}

func testAccMSOESGAnnotationDataSourceConfig(name, siteName string) string {
	return fmt.Sprintf(`%s
data "mso_esg_annotation" "test" {
  schema_id     = mso_esg_annotation.owner.schema_id
  template_name = mso_esg_annotation.owner.template_name
  anp_name      = mso_esg_annotation.owner.anp_name
  esg_name      = mso_esg_annotation.owner.esg_name
  key           = mso_esg_annotation.owner.key
}
`, testAccMSOESGAnnotationCreateConfig(name, siteName))
}

func testAccMSOESGAnnotationMissingDataSourceConfig(name, siteName string) string {
	return fmt.Sprintf(`%s
data "mso_esg_annotation" "test" {
  schema_id     = mso_esg_annotation.owner.schema_id
  template_name = mso_esg_annotation.owner.template_name
  anp_name      = mso_esg_annotation.owner.anp_name
  esg_name      = mso_esg_annotation.owner.esg_name
  key           = "missing"
}
`, testAccMSOESGAnnotationCreateConfig(name, siteName))
}

func testAccMSOESGAnnotationDataSourceUpdateConfig(name, siteName string) string {
	return fmt.Sprintf(`%s
data "mso_esg_annotation" "test" {
  schema_id     = mso_esg_annotation.owner.schema_id
  template_name = mso_esg_annotation.owner.template_name
  anp_name      = mso_esg_annotation.owner.anp_name
  esg_name      = mso_esg_annotation.owner.esg_name
  key           = mso_esg_annotation.owner.key
  depends_on    = [mso_esg_annotation.owner]
}
`, testAccMSOESGAnnotationUpdateConfig(name, siteName))
}

func testAccMSOESGAnnotationDataSourceMissingParentConfig(name, siteName string) string {
	return fmt.Sprintf(`%s
data "mso_esg_annotation" "test" {
  schema_id     = mso_esg.test.schema_id
  template_name = mso_esg.test.template_name
  anp_name      = mso_esg.test.anp_name
  esg_name      = "missing_esg"
  key           = "owner"
  depends_on    = [mso_esg.test]
}
`, testAccMSOESGAnnotationCreateConfig(name, siteName))
}

func testAccMSOESGAnnotationDataSourceMissingTemplateConfig(name, siteName string) string {
	return fmt.Sprintf(`%s
data "mso_esg_annotation" "test" {
  schema_id     = mso_schema.esg_test.id
  template_name = "missing_template"
  anp_name      = mso_schema_template_anp.esg_test.name
  esg_name      = mso_esg.test.name
  key           = "owner"
}
`, testAccMSOESGAnnotationParentConfig(name, siteName))
}

func testAccMSOESGAnnotationDataSourceMissingANPConfig(name, siteName string) string {
	return fmt.Sprintf(`%s
data "mso_esg_annotation" "missing" {
  schema_id     = mso_esg.test.schema_id
  template_name = mso_esg.test.template_name
  anp_name      = "missing_anp"
  esg_name      = mso_esg.test.name
  key           = "owner"
}
`, testAccMSOESGAnnotationParentConfig(name, siteName))
}

func testAccMSOESGAnnotationDataSourceMissingSchemaConfig() string {
	return `data "mso_esg_annotation" "missing" {
  schema_id     = "00000000-0000-0000-0000-000000000000"
  template_name = "missing_template"
  anp_name      = "missing_anp"
  esg_name      = "missing_esg"
  key           = "owner"
}`
}
