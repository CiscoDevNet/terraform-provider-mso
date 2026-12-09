package provider

import (
	"fmt"
	"maps"
	"regexp"
	"testing"

	"github.com/CiscoDevNet/terraform-provider-mso/internal/models"
	"github.com/CiscoDevNet/terraform-provider-mso/internal/ndoapi"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

func TestAccMSOESGAnnotationResource(t *testing.T) {
	name := testAccResourceName("terraform_esg_annotation")
	siteName := testAccSiteName()
	var schemaID, templateName, anpName, esgName string
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccProviderPreCheck(t)
			testAccVersionCheck(t, "5.1")
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				PreConfig: func() { fmt.Println("Test: Create a standalone ESG annotation") },
				Config:    testAccMSOESGAnnotationCreateConfig(name, siteName),
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccCaptureESGAnnotationIdentifiers("mso_esg.test", &schemaID, &templateName, &anpName, &esgName),
					resource.TestCheckResourceAttr("mso_esg_annotation.owner", "key", "owner"),
					resource.TestCheckResourceAttr("mso_esg_annotation.owner", "value", "network"),
					testAccCheckESGAnnotations(&schemaID, &templateName, &anpName, &esgName, map[string]string{"owner": "network"}),
				),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Recreate an annotation deleted out of band")
					testAccReplaceESGAnnotations(t, schemaID, templateName, anpName, esgName, models.AnnotationsModel{})
				},
				Config: testAccMSOESGAnnotationCreateConfig(name, siteName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_esg_annotation.owner", "value", "network"),
					testAccCheckESGAnnotations(&schemaID, &templateName, &anpName, &esgName, map[string]string{"owner": "network"}),
				),
			},
			{
				PreConfig:   func() { fmt.Println("Test: Reject a second resource for the same ESG annotation key") },
				Config:      testAccMSOESGAnnotationDuplicateConfig(name, siteName),
				ExpectError: regexp.MustCompile(`ESG Annotation Already Exists`),
			},
			{
				PreConfig: func() { fmt.Println("Test: Update the standalone ESG annotation value") },
				Config:    testAccMSOESGAnnotationUpdateConfig(name, siteName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_esg_annotation.owner", "value", "operations"),
					testAccCheckESGAnnotations(&schemaID, &templateName, &anpName, &esgName, map[string]string{"owner": "operations"}),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Add another annotation with the same value") },
				Config:    testAccMSOESGAnnotationTwoConfig(name, siteName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_esg_annotation.owner", "value", "operations"),
					resource.TestCheckResourceAttr("mso_esg_annotation.purpose", "value", "operations"),
					testAccCheckESGAnnotations(&schemaID, &templateName, &anpName, &esgName, map[string]string{"owner": "operations", "purpose": "operations"}),
				),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Recreate ESG and its annotations after the ESG is deleted out of band")
					testAccDeleteESG(t, schemaID, templateName, anpName, esgName)
				},
				Config: testAccMSOESGAnnotationTwoConfig(name, siteName),
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccCaptureESGAnnotationIdentifiers("mso_esg.test", &schemaID, &templateName, &anpName, &esgName),
					resource.TestCheckResourceAttr("mso_esg_annotation.owner", "value", "operations"),
					resource.TestCheckResourceAttr("mso_esg_annotation.purpose", "value", "operations"),
					testAccCheckESGAnnotations(&schemaID, &templateName, &anpName, &esgName, map[string]string{"owner": "operations", "purpose": "operations"}),
				),
			},
			{
				PreConfig:    func() { fmt.Println("Test: Import one ESG annotation by string ID") },
				Config:       testAccMSOESGAnnotationTwoConfig(name, siteName),
				ResourceName: "mso_esg_annotation.owner",
				ImportState:  true,
				ImportStateIdFunc: func(state *terraform.State) (string, error) {
					annotation, exists := state.RootModule().Resources["mso_esg_annotation.owner"]
					if !exists {
						return "", fmt.Errorf("mso_esg_annotation.owner not found in Terraform state")
					}
					return annotation.Primary.Attributes["id"], nil
				},
				ImportStateVerify: true,
			},
			{
				PreConfig:     func() { fmt.Println("Test: Reject invalid ESG annotation import ID") },
				Config:        testAccMSOESGAnnotationTwoConfig(name, siteName),
				ResourceName:  "mso_esg_annotation.owner",
				ImportState:   true,
				ImportStateId: "invalid-esg-annotation-import-id",
				ExpectError:   regexp.MustCompile(`The import ID must be in the form`),
			},
			{
				PreConfig:       func() { fmt.Println("Test: Import ESG annotation using resource identity") },
				Config:          testAccMSOESGAnnotationTwoConfig(name, siteName),
				ResourceName:    "mso_esg_annotation.owner",
				ImportState:     true,
				ImportStateKind: resource.ImportBlockWithResourceIdentity,
				ImportStateCheck: func(states []*terraform.InstanceState) error {
					if len(states) != 1 {
						return fmt.Errorf("expected one imported ESG annotation, got %d", len(states))
					}
					attributes := states[0].Attributes
					if attributes["schema_id"] != schemaID || attributes["template_name"] != templateName || attributes["anp_name"] != anpName || attributes["esg_name"] != esgName || attributes["key"] != "owner" {
						return fmt.Errorf("unexpected ESG annotation identity: %q/%q/%q/%q/%q", attributes["schema_id"], attributes["template_name"], attributes["anp_name"], attributes["esg_name"], attributes["key"])
					}
					return nil
				},
			},
			{
				PreConfig: func() { fmt.Println("Test: Delete one annotation and preserve the other") },
				Config:    testAccMSOESGAnnotationRemainingConfig(name, siteName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_esg_annotation.purpose", "value", "operations"),
					testAccCheckESGAnnotations(&schemaID, &templateName, &anpName, &esgName, map[string]string{"purpose": "operations"}),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Replace ESG annotation when its key changes") },
				Config:    testAccMSOESGAnnotationRenamedConfig(name, siteName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction("mso_esg_annotation.purpose", plancheck.ResourceActionDestroyBeforeCreate)},
				},
				Check: testAccCheckESGAnnotations(&schemaID, &templateName, &anpName, &esgName, map[string]string{"service": "operations"}),
			},
			{
				PreConfig: func() { fmt.Println("Test: Delete the last standalone ESG annotation") },
				Config:    testAccMSOESGAnnotationParentConfig(name, siteName),
				Check:     testAccCheckESGAnnotations(&schemaID, &templateName, &anpName, &esgName, map[string]string{}),
			},
			{
				PreConfig: func() { fmt.Println("Test: Create an ESG annotation with a computed value") },
				Config:    testAccMSOESGAnnotationComputedValueConfig(name, siteName, "computed-network"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply:             []plancheck.PlanCheck{plancheck.ExpectUnknownValue("mso_esg_annotation.owner", tfjsonpath.New("value"))},
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_esg_annotation.owner", "value", "computed-network"),
					testAccCheckESGAnnotations(&schemaID, &templateName, &anpName, &esgName, map[string]string{"owner": "computed-network"}),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Update an ESG annotation with a computed value") },
				Config:    testAccMSOESGAnnotationComputedValueConfig(name, siteName, "computed-operations"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply:             []plancheck.PlanCheck{plancheck.ExpectUnknownValue("mso_esg_annotation.owner", tfjsonpath.New("value"))},
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_esg_annotation.owner", "value", "computed-operations"),
					testAccCheckESGAnnotations(&schemaID, &templateName, &anpName, &esgName, map[string]string{"owner": "computed-operations"}),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Delete ESG annotation after its computed value changes") },
				Config:    testAccMSOESGAnnotationParentConfig(name, siteName),
				Check:     testAccCheckESGAnnotations(&schemaID, &templateName, &anpName, &esgName, map[string]string{}),
			},
		},
	})
}

func TestAccMSOESGAnnotationInvalidReferences(t *testing.T) {
	name := testAccResourceName("terraform_esg_annotation_invalid")
	siteName := testAccSiteName()
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccProviderPreCheck(t)
			testAccVersionCheck(t, "5.1")
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				PreConfig:   func() { fmt.Println("Test: Reject ESG annotation creation in a nonexistent schema") },
				Config:      testAccMSOESGAnnotationMissingSchemaConfig(),
				ExpectError: regexp.MustCompile(`ESG Schema Not Found`),
			},
			{
				PreConfig:   func() { fmt.Println("Test: Reject ESG annotation creation in a nonexistent template") },
				Config:      testAccMSOESGAnnotationMissingTemplateConfig(name, siteName),
				ExpectError: regexp.MustCompile(`ESG Template Not Found`),
			},
			{
				PreConfig:   func() { fmt.Println("Test: Reject ESG annotation creation in a nonexistent ANP") },
				Config:      testAccMSOESGAnnotationMissingANPConfig(name, siteName),
				ExpectError: regexp.MustCompile(`ESG ANP Not Found`),
			},
			{
				PreConfig:   func() { fmt.Println("Test: Reject ESG annotation creation on a nonexistent ESG") },
				Config:      testAccMSOESGAnnotationMissingParentConfig(name, siteName),
				ExpectError: regexp.MustCompile(`ESG Not Found`),
			},
		},
	})
}

func TestAccMSOESGAnnotationOwnership(t *testing.T) {
	name := testAccResourceName("terraform_esg_annotation_ownership")
	siteName := testAccSiteName()
	var schemaID, templateName, anpName, esgName string
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccProviderPreCheck(t)
			testAccVersionCheck(t, "5.1")
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				PreConfig: func() { fmt.Println("Test: Manage a standalone annotation while the parent map is omitted") },
				Config:    testAccMSOESGAnnotationCreateConfig(name, siteName),
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccCaptureESGAnnotationIdentifiers("mso_esg.test", &schemaID, &templateName, &anpName, &esgName),
					testAccCheckESGAnnotations(&schemaID, &templateName, &anpName, &esgName, map[string]string{"owner": "network"}),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Update the ESG without managing its annotations") },
				Config:    testAccMSOESGAnnotationOmittedParentUpdateConfig(name, siteName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_esg.test", "description", "parent updated"),
					resource.TestCheckResourceAttr("mso_esg_annotation.owner", "value", "network"),
					testAccCheckESGAnnotations(&schemaID, &templateName, &anpName, &esgName, map[string]string{"owner": "network"}),
				),
			},
		},
	})
}

func TestAccMSOESGAnnotationOwnershipConflict(t *testing.T) {
	name := testAccResourceName("terraform_esg_annotation_conflict")
	siteName := testAccSiteName()
	var schemaID, templateName, anpName, esgName string
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccProviderPreCheck(t)
			testAccVersionCheck(t, "5.1")
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				PreConfig: func() { fmt.Println("Test: Configure a parent-managed ESG annotation") },
				Config:    testAccMSOESGAnnotationOwnershipParentConfig(name, siteName),
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccCaptureESGAnnotationIdentifiers("mso_esg.test", &schemaID, &templateName, &anpName, &esgName),
					resource.TestCheckResourceAttr("mso_esg.test", "annotations.owner", "network"),
					testAccCheckESGAnnotations(&schemaID, &templateName, &anpName, &esgName, map[string]string{"owner": "network"}),
				),
			},
			{
				PreConfig:          func() { fmt.Println("Test: Observe parent-map drift when a child adds an annotation") },
				Config:             testAccMSOESGAnnotationOwnershipConflictConfig(name, siteName),
				ExpectNonEmptyPlan: true,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("mso_esg.test", plancheck.ResourceActionUpdate),
						plancheck.ExpectKnownValue("mso_esg.test", tfjsonpath.New("annotations"), knownvalue.MapExact(map[string]knownvalue.Check{"owner": knownvalue.StringExact("network")})),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_esg_annotation.purpose", "value", "routing"),
					testAccCheckESGAnnotations(&schemaID, &templateName, &anpName, &esgName, map[string]string{"owner": "network", "purpose": "routing"}),
				),
			},
		},
	})
}

func TestAccMSOESGAnnotationInvalid(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccProviderPreCheck(t)
			testAccVersionCheck(t, "5.1")
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				PreConfig:   func() { fmt.Println("Test: Reject an empty standalone ESG annotation key") },
				Config:      testAccMSOESGAnnotationEmptyKeyConfig(),
				ExpectError: regexp.MustCompile(`Invalid Attribute Value Length`),
			},
			{
				PreConfig:   func() { fmt.Println("Test: Reject an empty standalone ESG annotation value") },
				Config:      testAccMSOESGAnnotationEmptyValueConfig(),
				ExpectError: regexp.MustCompile(`Invalid Attribute Value Length`),
			},
			{
				PreConfig:   func() { fmt.Println("Test: Reject an empty key in the inline ESG annotation map") },
				Config:      testAccMSOESGInlineAnnotationEmptyKeyConfig(),
				ExpectError: regexp.MustCompile(`Invalid Attribute Value Length`),
			},
			{
				PreConfig:   func() { fmt.Println("Test: Reject an empty value in the inline ESG annotation map") },
				Config:      testAccMSOESGInlineAnnotationEmptyValueConfig(),
				ExpectError: regexp.MustCompile(`Invalid Attribute Value Length`),
			},
			{
				PreConfig:   func() { fmt.Println("Test: Reject a null value in the inline ESG annotation map") },
				Config:      testAccMSOESGInlineAnnotationNullValueConfig(),
				ExpectError: regexp.MustCompile(`Null Map Value`),
			},
		},
	})
}

func testAccMSOESGAnnotationParentConfig(name, siteName string) string {
	return fmt.Sprintf(`
data "mso_site" "esg_test" {
  name = %q
}
resource "mso_tenant" "esg_test" {
  name = %q
  site_associations {
    site_id = data.mso_site.esg_test.id
  }
}
resource "mso_schema" "esg_test" {
  name = %q
  template {
    name = %q
    display_name = %q
    tenant_id = mso_tenant.esg_test.id
  }
}
resource "mso_schema_site" "esg_test" {
  schema_id = mso_schema.esg_test.id
  site_id = data.mso_site.esg_test.id
  template_name = %q
}
resource "mso_schema_template_vrf" "esg_test" {
  name = %q
  display_name = %q
  schema_id = mso_schema.esg_test.id
  template = %q
  preferred_group = true
  depends_on = [mso_schema_site.esg_test]
}
resource "mso_schema_template_anp" "esg_test" {
  schema_id = mso_schema.esg_test.id
  template = %q
  name = %q
  display_name = %q
  depends_on = [mso_schema_template_vrf.esg_test]
}
resource "mso_esg" "test" {
  schema_id = mso_schema.esg_test.id
  template_name = %q
  anp_name = mso_schema_template_anp.esg_test.name
  name = %q
  vrf = { name = mso_schema_template_vrf.esg_test.name }
}
`, siteName, name+"_tenant", name+"_schema", name+"_template", name+"_template", name+"_template", name+"_vrf", name+"_vrf", name+"_template", name+"_template", name+"_anp", name+"_anp", name+"_template", name+"_esg")
}

func testAccMSOESGAnnotationCreateConfig(name, siteName string) string {
	return fmt.Sprintf(`%s
resource "mso_esg_annotation" "owner" {
  schema_id     = mso_esg.test.schema_id
  template_name = mso_esg.test.template_name
  anp_name      = mso_esg.test.anp_name
  esg_name      = mso_esg.test.name
  key           = "owner"
  value         = "network"
}
`, testAccMSOESGAnnotationParentConfig(name, siteName))
}

func testAccMSOESGAnnotationUpdateConfig(name, siteName string) string {
	return fmt.Sprintf(`%s
resource "mso_esg_annotation" "owner" {
  schema_id     = mso_esg.test.schema_id
  template_name = mso_esg.test.template_name
  anp_name      = mso_esg.test.anp_name
  esg_name      = mso_esg.test.name
  key           = "owner"
  value         = "operations"
}
`, testAccMSOESGAnnotationParentConfig(name, siteName))
}

func testAccMSOESGAnnotationDuplicateConfig(name, siteName string) string {
	return fmt.Sprintf(`%s
resource "mso_esg_annotation" "duplicate" {
  schema_id     = mso_esg.test.schema_id
  template_name = mso_esg.test.template_name
  anp_name      = mso_esg.test.anp_name
  esg_name      = mso_esg.test.name
  key           = "owner"
  value         = "duplicate"
  depends_on    = [mso_esg_annotation.owner]
}
`, testAccMSOESGAnnotationCreateConfig(name, siteName))
}

func testAccCaptureESGAnnotationIdentifiers(resourceName string, schemaID, templateName, anpName, esgName *string) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		resourceState, exists := state.RootModule().Resources[resourceName]
		if !exists {
			return fmt.Errorf("resource %q not found in Terraform state", resourceName)
		}
		*schemaID = resourceState.Primary.Attributes["schema_id"]
		*templateName = resourceState.Primary.Attributes["template_name"]
		*anpName = resourceState.Primary.Attributes["anp_name"]
		*esgName = resourceState.Primary.Attributes["name"]
		return nil
	}
}

func testAccCheckESGAnnotations(schemaID, templateName, anpName, esgName *string, expected map[string]string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		schemaDocument, err := ndoapi.GetSchema(testAccAPIClient(), *schemaID)
		if err != nil {
			return err
		}
		resolved, err := schemaDocument.FindRequired(models.ESGPath(*templateName, *anpName, *esgName))
		if err != nil {
			return err
		}
		var annotations models.AnnotationsModel
		if err := annotations.SetFromNDOObject(resolved.Object); err != nil {
			return err
		}
		if !maps.Equal(map[string]string(annotations), expected) {
			return fmt.Errorf("unexpected ESG annotations: got %#v, want %#v", annotations, expected)
		}
		return nil
	}
}

func testAccMSOESGAnnotationTwoConfig(name, siteName string) string {
	return fmt.Sprintf(`%s
resource "mso_esg_annotation" "purpose" {
  schema_id     = mso_esg.test.schema_id
  template_name = mso_esg.test.template_name
  anp_name      = mso_esg.test.anp_name
  esg_name      = mso_esg.test.name
  key           = "purpose"
  value         = "operations"
  depends_on    = [mso_esg_annotation.owner]
}
`, testAccMSOESGAnnotationUpdateConfig(name, siteName))
}

func testAccMSOESGAnnotationRemainingConfig(name, siteName string) string {
	return fmt.Sprintf(`%s
resource "mso_esg_annotation" "purpose" {
  schema_id     = mso_esg.test.schema_id
  template_name = mso_esg.test.template_name
  anp_name      = mso_esg.test.anp_name
  esg_name      = mso_esg.test.name
  key           = "purpose"
  value         = "operations"
}
`, testAccMSOESGAnnotationParentConfig(name, siteName))
}

func testAccMSOESGAnnotationRenamedConfig(name, siteName string) string {
	return fmt.Sprintf(`%s
resource "mso_esg_annotation" "purpose" {
  schema_id     = mso_esg.test.schema_id
  template_name = mso_esg.test.template_name
  anp_name      = mso_esg.test.anp_name
  esg_name      = mso_esg.test.name
  key           = "service"
  value         = "operations"
}
`, testAccMSOESGAnnotationParentConfig(name, siteName))
}

func testAccMSOESGAnnotationComputedValueConfig(name, siteName, value string) string {
	return fmt.Sprintf(`%s
resource "terraform_data" "annotation_value" {
  input = %q
}
resource "mso_esg_annotation" "owner" {
  schema_id     = mso_esg.test.schema_id
  template_name = mso_esg.test.template_name
  anp_name      = mso_esg.test.anp_name
  esg_name      = mso_esg.test.name
  key           = "owner"
  value         = terraform_data.annotation_value.output
}
`, testAccMSOESGAnnotationParentConfig(name, siteName), value)
}

func testAccMSOESGAnnotationMissingParentConfig(name, siteName string) string {
	return fmt.Sprintf(`%s
resource "mso_esg_annotation" "missing" {
  schema_id     = mso_schema.esg_test.id
  template_name = %q
  anp_name      = mso_schema_template_anp.esg_test.name
  esg_name      = "missing_esg"
  key           = "owner"
  value         = "network"
  depends_on    = [mso_esg.test]
}
`, testAccMSOESGAnnotationParentConfig(name, siteName), name+"_template")
}

func testAccMSOESGAnnotationOwnershipParentConfig(name, siteName string) string {
	return fmt.Sprintf(`%s
resource "mso_esg" "test" {
  schema_id     = mso_schema.esg_test.id
  template_name = %q
  anp_name      = mso_schema_template_anp.esg_test.name
  name          = %q
  vrf           = { name = mso_schema_template_vrf.esg_test.name }
  annotations   = { owner = "network" }
}
`, testAccMSOESGPrerequisitesConfig(name, siteName), name+"_template", name+"_esg")
}

func testAccMSOESGAnnotationOwnershipConflictConfig(name, siteName string) string {
	return fmt.Sprintf(`%s
resource "mso_esg_annotation" "purpose" {
  schema_id     = mso_esg.test.schema_id
  template_name = mso_esg.test.template_name
  anp_name      = mso_esg.test.anp_name
  esg_name      = mso_esg.test.name
  key           = "purpose"
  value         = "routing"
}
`, testAccMSOESGAnnotationOwnershipParentConfig(name, siteName))
}

func testAccMSOESGAnnotationOmittedParentUpdateConfig(name, siteName string) string {
	return fmt.Sprintf(`%s
resource "mso_esg" "test" {
  schema_id     = mso_schema.esg_test.id
  template_name = %q
  anp_name      = mso_schema_template_anp.esg_test.name
  name          = %q
  vrf           = { name = mso_schema_template_vrf.esg_test.name }
  description   = "parent updated"
}
resource "mso_esg_annotation" "owner" {
  schema_id     = mso_esg.test.schema_id
  template_name = mso_esg.test.template_name
  anp_name      = mso_esg.test.anp_name
  esg_name      = mso_esg.test.name
  key           = "owner"
  value         = "network"
}
`, testAccMSOESGPrerequisitesConfig(name, siteName), name+"_template", name+"_esg")
}

func testAccMSOESGAnnotationEmptyKeyConfig() string {
	return `resource "mso_esg_annotation" "invalid" {
  schema_id     = "00000000-0000-0000-0000-000000000000"
  template_name = "invalid"
  anp_name      = "invalid"
  esg_name      = "invalid"
  key           = ""
  value         = "network"
}`
}

func testAccMSOESGAnnotationEmptyValueConfig() string {
	return `resource "mso_esg_annotation" "invalid" {
  schema_id     = "00000000-0000-0000-0000-000000000000"
  template_name = "invalid"
  anp_name      = "invalid"
  esg_name      = "invalid"
  key           = "owner"
  value         = ""
}`
}

func testAccMSOESGInlineAnnotationEmptyKeyConfig() string {
	return `resource "mso_esg" "invalid" {
  schema_id     = "00000000-0000-0000-0000-000000000000"
  template_name = "invalid"
  anp_name      = "invalid"
  name          = "invalid"
  vrf           = { name = "invalid" }
  annotations   = { "" = "network" }
}`
}

func testAccMSOESGInlineAnnotationEmptyValueConfig() string {
	return `resource "mso_esg" "invalid" {
  schema_id     = "00000000-0000-0000-0000-000000000000"
  template_name = "invalid"
  anp_name      = "invalid"
  name          = "invalid"
  vrf           = { name = "invalid" }
  annotations   = { owner = "" }
}`
}

func testAccMSOESGInlineAnnotationNullValueConfig() string {
	return `resource "mso_esg" "invalid" {
  schema_id     = "00000000-0000-0000-0000-000000000000"
  template_name = "invalid"
  anp_name      = "invalid"
  name          = "invalid"
  vrf           = { name = "invalid" }
  annotations   = { owner = null }
}`
}

func testAccReplaceESGAnnotations(t *testing.T, schemaID, templateName, anpName, esgName string, annotations models.AnnotationsModel) {
	t.Helper()
	schemaDocument, err := ndoapi.GetSchema(testAccAPIClient(), schemaID)
	if err != nil {
		t.Fatalf("unable to read ESG schema for annotation replacement: %v", err)
	}
	resolved, err := schemaDocument.FindRequired(models.ESGPath(templateName, anpName, esgName))
	if err != nil {
		t.Fatalf("unable to resolve ESG for annotation replacement: %v", err)
	}
	_, err = testAccAPIClient().PatchbyID(
		ndoapi.SchemaEndpoint(schemaID),
		ndoapi.NewPatchPayload("replace", fmt.Sprintf("%s/tagAnnotations", resolved.PatchPath()), annotations.ToPayload()),
	)
	if err != nil {
		t.Fatalf("unable to replace ESG annotations out of band: %v", err)
	}
}

func testAccMSOESGAnnotationMissingTemplateConfig(name, siteName string) string {
	return fmt.Sprintf(`%s
resource "mso_esg_annotation" "missing" {
  schema_id     = mso_schema.esg_test.id
  template_name = "missing_template"
  anp_name      = mso_schema_template_anp.esg_test.name
  esg_name      = mso_esg.test.name
  key           = "owner"
  value         = "network"
}
`, testAccMSOESGAnnotationParentConfig(name, siteName))
}

func testAccMSOESGAnnotationMissingANPConfig(name, siteName string) string {
	return fmt.Sprintf(`%s
resource "mso_esg_annotation" "missing" {
  schema_id     = mso_esg.test.schema_id
  template_name = mso_esg.test.template_name
  anp_name      = "missing_anp"
  esg_name      = mso_esg.test.name
  key           = "owner"
  value         = "network"
}
`, testAccMSOESGAnnotationParentConfig(name, siteName))
}

func testAccMSOESGAnnotationMissingSchemaConfig() string {
	return `resource "mso_esg_annotation" "missing" {
  schema_id     = "00000000-0000-0000-0000-000000000000"
  template_name = "missing_template"
  anp_name      = "missing_anp"
  esg_name      = "missing_esg"
  key           = "owner"
  value         = "network"
}`
}
