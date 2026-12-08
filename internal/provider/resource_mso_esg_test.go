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
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

func TestAccMSOESGAnnotations(t *testing.T) {
	name := testAccResourceName("terraform_esg_annotations")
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
				PreConfig: func() { fmt.Println("Test: Create an ESG with inline annotations sharing a value") },
				Config:    testAccMSOESGAnnotationsCreateConfig(name, siteName),
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccCaptureESGIdentifiers("mso_esg.test", &schemaID, &templateName, &anpName, &esgName),
					resource.TestCheckResourceAttr("mso_esg.test", "annotations.%", "2"),
					resource.TestCheckResourceAttr("mso_esg.test", "annotations.owner", "shared"),
					resource.TestCheckResourceAttr("mso_esg.test", "annotations.purpose", "shared"),
					testAccCheckESGAnnotations(&schemaID, &templateName, &anpName, &esgName, map[string]string{
						"owner": "shared", "purpose": "shared",
					}),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Reorder inline ESG annotation keys without changing the plan") },
				Config:    testAccMSOESGAnnotationsReorderedConfig(name, siteName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: testAccCheckESGAnnotations(&schemaID, &templateName, &anpName, &esgName, map[string]string{
					"owner": "shared", "purpose": "shared",
				}),
			},
			{
				PreConfig: func() { fmt.Println("Test: Update one inline ESG annotation and remove another") },
				Config:    testAccMSOESGAnnotationsRemoveOneConfig(name, siteName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_esg.test", "annotations.%", "1"),
					resource.TestCheckResourceAttr("mso_esg.test", "annotations.owner", "operations"),
					testAccCheckESGAnnotations(&schemaID, &templateName, &anpName, &esgName, map[string]string{"owner": "operations"}),
				),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Preserve remote ESG annotations when the map is omitted")
					testAccReplaceESGAnnotations(t, schemaID, templateName, anpName, esgName, models.AnnotationsModel{
						"owner": "operations", "external": "outside-terraform",
					})
				},
				Config: testAccMSOESGAnnotationsOmittedConfig(name, siteName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_esg.test", "description", "annotations omitted"),
					resource.TestCheckResourceAttr("mso_esg.test", "annotations.%", "2"),
					resource.TestCheckResourceAttr("mso_esg.test", "annotations.external", "outside-terraform"),
					testAccCheckESGAnnotations(&schemaID, &templateName, &anpName, &esgName, map[string]string{
						"owner": "operations", "external": "outside-terraform",
					}),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Clear every ESG annotation with an explicit empty map") },
				Config:    testAccMSOESGAnnotationsClearConfig(name, siteName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_esg.test", "annotations.%", "0"),
					testAccCheckESGAnnotations(&schemaID, &templateName, &anpName, &esgName, map[string]string{}),
				),
			},
		},
	})
}

func TestAccMSOESGAnnotationsComputed(t *testing.T) {
	name := testAccResourceName("terraform_esg_annotations_computed")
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
				PreConfig: func() { fmt.Println("Test: Create an ESG with a computed inline annotation map") },
				Config:    testAccMSOESGComputedAnnotationsCreateConfig(name, siteName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply:             []plancheck.PlanCheck{plancheck.ExpectUnknownValue("mso_esg.test", tfjsonpath.New("annotations"))},
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccCaptureESGIdentifiers("mso_esg.test", &schemaID, &templateName, &anpName, &esgName),
					resource.TestCheckResourceAttr("mso_esg.test", "annotations.%", "2"),
					resource.TestCheckResourceAttr("mso_esg.test", "annotations.owner", "computed-network"),
					testAccCheckESGAnnotations(&schemaID, &templateName, &anpName, &esgName, map[string]string{
						"owner": "computed-network", "purpose": "application-security",
					}),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Update an ESG with a computed inline annotation map") },
				Config:    testAccMSOESGComputedAnnotationsUpdateConfig(name, siteName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply:             []plancheck.PlanCheck{plancheck.ExpectUnknownValue("mso_esg.test", tfjsonpath.New("annotations"))},
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_esg.test", "annotations.%", "1"),
					resource.TestCheckResourceAttr("mso_esg.test", "annotations.owner", "computed-operations"),
					testAccCheckESGAnnotations(&schemaID, &templateName, &anpName, &esgName, map[string]string{"owner": "computed-operations"}),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Clear ESG annotations with a computed empty map") },
				Config:    testAccMSOESGComputedAnnotationsClearConfig(name, siteName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply:             []plancheck.PlanCheck{plancheck.ExpectUnknownValue("mso_esg.test", tfjsonpath.New("annotations"))},
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_esg.test", "annotations.%", "0"),
					testAccCheckESGAnnotations(&schemaID, &templateName, &anpName, &esgName, map[string]string{}),
				),
			},
		},
	})
}

func TestAccMSOESGResource(t *testing.T) {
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
				PreConfig: func() { fmt.Println("Test: Create ESG with default attributes") },
				Config:    testAccMSOESGCreateConfig(name, siteName),
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccCheckESGCompositeID("mso_esg.test"),
					resource.TestCheckResourceAttr("mso_esg.test", "name", name+"_esg"),
					resource.TestCheckResourceAttr("mso_esg.test", "display_name", name+"_esg"),
					resource.TestCheckResourceAttr("mso_esg.test", "shutdown", "false"),
					resource.TestCheckResourceAttr("mso_esg.test", "preferred_group", "false"),
					resource.TestCheckResourceAttr("mso_esg.test", "deployment_immediacy", "lazy"),
					resource.TestCheckResourceAttr("mso_esg.test", "annotations.%", "1"),
					resource.TestCheckResourceAttr("mso_esg.test", "annotations.managed_by", "platform-team"),
					resource.TestCheckResourceAttrPair("mso_esg.test", "vrf.name", "mso_schema_template_vrf.esg_test", "name"),
					resource.TestCheckResourceAttrPair("mso_esg.test", "vrf.schema_id", "mso_schema.esg_test", "id"),
					resource.TestCheckResourceAttr("mso_esg.test", "vrf.template_name", name+"_template"),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Update ESG attributes and preserve its VRF") },
				Config:    testAccMSOESGUpdateConfig(name, siteName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_esg.test", "display_name", name+" ESG updated"),
					resource.TestCheckResourceAttr("mso_esg.test", "description", "ESG acceptance test"),
					resource.TestCheckResourceAttr("mso_esg.test", "intra_esg", "enforced"),
					resource.TestCheckResourceAttr("mso_esg.test", "shutdown", "true"),
					resource.TestCheckResourceAttr("mso_esg.test", "preferred_group", "true"),
					resource.TestCheckResourceAttr("mso_esg.test", "deployment_immediacy", "immediate"),
					resource.TestCheckResourceAttr("mso_esg.test", "vrf.name", name+"_vrf"),
					resource.TestCheckResourceAttr("mso_esg.test", "annotations.managed_by", "platform-team"),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Preserve omitted optional attributes during an unrelated update") },
				Config:    testAccMSOESGOmittedOptionalUpdateConfig(name, siteName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_esg.test", "display_name", name+" ESG updated"),
					resource.TestCheckResourceAttr("mso_esg.test", "description", "ESG description-only update"),
					resource.TestCheckResourceAttr("mso_esg.test", "intra_esg", "enforced"),
					resource.TestCheckResourceAttr("mso_esg.test", "shutdown", "true"),
					resource.TestCheckResourceAttr("mso_esg.test", "preferred_group", "true"),
					resource.TestCheckResourceAttr("mso_esg.test", "deployment_immediacy", "immediate"),
					resource.TestCheckResourceAttr("mso_esg.test", "vrf.name", name+"_vrf"),
					resource.TestCheckResourceAttr("mso_esg.test", "annotations.managed_by", "platform-team"),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Clear optional ESG values and explicitly disable boolean attributes") },
				Config:    testAccMSOESGClearOptionalValuesConfig(name, siteName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_esg.test", "display_name", name+" ESG updated"),
					resource.TestCheckResourceAttr("mso_esg.test", "description", ""),
					resource.TestCheckResourceAttr("mso_esg.test", "intra_esg", "unenforced"),
					resource.TestCheckResourceAttr("mso_esg.test", "shutdown", "false"),
					resource.TestCheckResourceAttr("mso_esg.test", "preferred_group", "false"),
					resource.TestCheckResourceAttr("mso_esg.test", "deployment_immediacy", "lazy"),
					resource.TestCheckResourceAttr("mso_esg.test", "annotations.%", "0"),
					resource.TestCheckResourceAttr("mso_esg.test", "vrf.name", name+"_vrf"),
				),
			},
			{
				PreConfig:         func() { fmt.Println("Test: Import ESG using the string ID") },
				Config:            testAccMSOESGClearOptionalValuesConfig(name, siteName),
				ResourceName:      "mso_esg.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				PreConfig:       func() { fmt.Println("Test: Import ESG using resource identity") },
				Config:          testAccMSOESGClearOptionalValuesConfig(name, siteName),
				ResourceName:    "mso_esg.test",
				ImportState:     true,
				ImportStateKind: resource.ImportBlockWithResourceIdentity,
				ImportStateCheck: func(states []*terraform.InstanceState) error {
					if len(states) != 1 {
						return fmt.Errorf("expected one imported ESG, got %d", len(states))
					}
					attributes := states[0].Attributes
					if attributes["template_name"] != name+"_template" || attributes["anp_name"] != name+"_anp" || attributes["name"] != name+"_esg" {
						return fmt.Errorf("unexpected imported ESG identity: %q/%q/%q", attributes["template_name"], attributes["anp_name"], attributes["name"])
					}
					return nil
				},
			},
			{
				PreConfig:     func() { fmt.Println("Test: Reject an invalid ESG import ID") },
				Config:        testAccMSOESGClearOptionalValuesConfig(name, siteName),
				ResourceName:  "mso_esg.test",
				ImportState:   true,
				ImportStateId: "invalid-esg-import-id",
				ExpectError:   regexp.MustCompile(`The import ID must be in the form`),
			},
			{
				PreConfig: func() { fmt.Println("Test: Replace the ESG VRF association") },
				Config:    testAccMSOESGVRFUpdateConfig(name, siteName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_esg.test", "vrf.name", name+"_alternate_vrf"),
					resource.TestCheckResourceAttrPair("mso_esg.test", "vrf.schema_id", "mso_schema.esg_test", "id"),
					resource.TestCheckResourceAttr("mso_esg.test", "vrf.template_name", name+"_template"),
				),
			},
		},
	})
}

func TestAccMSOESGResourceCrossSchemaVRF(t *testing.T) {
	name := testAccResourceName("terraform_esg_cross_schema_vrf")
	siteName := testAccSiteName()
	const esg = "mso_esg.test"

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccProviderPreCheck(t)
			testAccVersionCheck(t, "5.1")
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				PreConfig: func() { fmt.Println("Test: Create an ESG with a VRF in another schema and template") },
				Config:    testAccMSOESGCrossSchemaVRFConfig(name, siteName),
				Check:     testAccCheckESGVRFAssociation(esg, "mso_schema_template_vrf.remote"),
			},
			{
				PreConfig: func() { fmt.Println("Test: Change the VRF name and preserve its remote schema and template") },
				Config:    testAccMSOESGRemoteVRFNameUpdateConfig(name, siteName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(esg, plancheck.ResourceActionUpdate)},
				},
				Check: testAccCheckESGVRFAssociation(esg, "mso_schema_template_vrf.remote_alternate"),
			},
			{
				PreConfig: func() { fmt.Println("Test: Update the ESG to a VRF in its own schema and template") },
				Config:    testAccMSOESGLocalVRFConfig(name, siteName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(esg, plancheck.ResourceActionUpdate)},
				},
				Check: testAccCheckESGVRFAssociation(esg, "mso_schema_template_vrf.esg_test"),
			},
			{
				PreConfig: func() { fmt.Println("Test: Update the ESG to a VRF in another schema and template") },
				Config:    testAccMSOESGCrossSchemaVRFConfig(name, siteName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(esg, plancheck.ResourceActionUpdate)},
				},
				Check: testAccCheckESGVRFAssociation(esg, "mso_schema_template_vrf.remote"),
			},
		},
	})
}

func TestAccMSOESGResourceLifecycle(t *testing.T) {
	name := testAccResourceName("terraform_esg_lifecycle")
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
				PreConfig: func() { fmt.Println("Test: Create ESG before out-of-band deletion") },
				Config:    testAccMSOESGCreateConfig(name, siteName),
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccCaptureESGIdentifiers("mso_esg.test", &schemaID, &templateName, &anpName, &esgName),
					resource.TestCheckResourceAttr("mso_esg.test", "name", name+"_esg"),
				),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Recreate ESG deleted out of band")
					testAccDeleteESG(t, schemaID, templateName, anpName, esgName)
				},
				Config: testAccMSOESGCreateConfig(name, siteName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_esg.test", "name", name+"_esg"),
					resource.TestCheckResourceAttr("mso_esg.test", "vrf.name", name+"_vrf"),
				),
			},
			{
				PreConfig:   func() { fmt.Println("Test: Reject an ESG replacement without its required VRF during planning") },
				Config:      testAccMSOESGMissingVRFConfig(name, siteName, name+"_replacement_esg"),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`Missing Required Attribute`),
			},
			{
				PreConfig: func() { fmt.Println("Test: Replace ESG when its name changes") },
				Config:    testAccMSOESGReplacementConfig(name, siteName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("mso_esg.test", plancheck.ResourceActionDestroyBeforeCreate),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_esg.test", "name", name+"_replacement_esg"),
					testAccCheckESGCompositeID("mso_esg.test"),
					testAccCheckESGAbsent(&schemaID, &templateName, &anpName, &esgName),
				),
			},
		},
	})
}

func TestAccMSOESGResourceInvalid(t *testing.T) {
	name := testAccResourceName("terraform_esg_invalid")
	siteName := testAccSiteName()
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccProviderPreCheck(t)
			testAccVersionCheck(t, "5.1")
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				PreConfig:   func() { fmt.Println("Test: Reject ESG creation without its required VRF during planning") },
				Config:      testAccMSOESGMissingVRFConfig(name, siteName, name+"_esg"),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`Missing Required Attribute`),
			},
			{
				PreConfig:   func() { fmt.Println("Test: Reject an empty VRF schema ID") },
				Config:      testAccMSOESGEmptyVRFScopeConfig(name, siteName, "schema_id"),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`Attribute vrf\.schema_id string length must be at least 1`),
			},
			{
				PreConfig:   func() { fmt.Println("Test: Reject an empty VRF template name") },
				Config:      testAccMSOESGEmptyVRFScopeConfig(name, siteName, "template_name"),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`Attribute vrf\.template_name string length must be at least 1`),
			},
			{
				PreConfig:   func() { fmt.Println("Test: Reject a second resource for the same ESG") },
				Config:      testAccMSOESGDuplicateConfig(name, siteName),
				ExpectError: regexp.MustCompile(`ESG Already Exists`),
			},
		},
	})
}

func TestAccMSOESGResourceInvalidReferences(t *testing.T) {
	name := testAccResourceName("terraform_esg_invalid_reference")
	siteName := testAccSiteName()
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccProviderPreCheck(t)
			testAccVersionCheck(t, "5.1")
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				PreConfig:   func() { fmt.Println("Test: Reject ESG creation in a nonexistent template") },
				Config:      testAccMSOESGMissingTemplateConfig(name, siteName),
				ExpectError: regexp.MustCompile(`ESG Template Not Found`),
			},
			{
				PreConfig:   func() { fmt.Println("Test: Reject ESG creation in a nonexistent ANP") },
				Config:      testAccMSOESGInvalidANPConfig(name, siteName),
				ExpectError: regexp.MustCompile(`ESG ANP Not Found`),
			},
			{
				PreConfig:   func() { fmt.Println("Test: Reject ESG creation in a nonexistent schema") },
				Config:      testAccMSOESGMissingSchemaConfig(),
				ExpectError: regexp.MustCompile(`ESG Schema Not Found`),
			},
		},
	})
}

func testAccMSOESGPrerequisitesConfig(name, siteName string) string {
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
`, siteName, name+"_tenant", name+"_schema", name+"_template", name+"_template", name+"_template", name+"_vrf", name+"_vrf", name+"_template", name+"_template", name+"_anp", name+"_anp")
}

func testAccMSOESGCreateConfig(name, siteName string) string {
	return fmt.Sprintf(`%s
resource "mso_esg" "test" {
  schema_id     = mso_schema.esg_test.id
  template_name = %q
  anp_name      = mso_schema_template_anp.esg_test.name
  name          = %q
  vrf           = { name = mso_schema_template_vrf.esg_test.name }
  annotations   = { managed_by = "platform-team" }
}
`, testAccMSOESGPrerequisitesConfig(name, siteName), name+"_template", name+"_esg")
}

func testAccMSOESGReplacementConfig(name, siteName string) string {
	return fmt.Sprintf(`%s
resource "mso_esg" "test" {
  schema_id     = mso_schema.esg_test.id
  template_name = mso_schema_site.esg_test.template_name
  anp_name      = mso_schema_template_anp.esg_test.name
  name          = %q
  vrf           = { name = mso_schema_template_vrf.esg_test.name }
  annotations   = { managed_by = "platform-team" }
}
`, testAccMSOESGPrerequisitesConfig(name, siteName), name+"_replacement_esg")
}

func testAccMSOESGUpdateConfig(name, siteName string) string {
	return fmt.Sprintf(`%s
resource "mso_esg" "test" {
  schema_id          = mso_schema.esg_test.id
  template_name      = %q
  anp_name           = mso_schema_template_anp.esg_test.name
  name               = %q
  display_name       = %q
  description        = "ESG acceptance test"
  intra_esg           = "enforced"
  shutdown           = true
  preferred_group    = true
  deployment_immediacy = "immediate"
}
`, testAccMSOESGPrerequisitesConfig(name, siteName), name+"_template", name+"_esg", name+" ESG updated")
}

func testAccMSOESGOmittedOptionalUpdateConfig(name, siteName string) string {
	return fmt.Sprintf(`%s
resource "mso_esg" "test" {
  schema_id     = mso_schema.esg_test.id
  template_name = %q
  anp_name      = mso_schema_template_anp.esg_test.name
  name          = %q
  description   = "ESG description-only update"
}
`, testAccMSOESGPrerequisitesConfig(name, siteName), name+"_template", name+"_esg")
}

func testAccMSOESGClearOptionalValuesConfig(name, siteName string) string {
	return fmt.Sprintf(`%s
resource "mso_esg" "test" {
  schema_id           = mso_schema.esg_test.id
  template_name       = %q
  anp_name            = mso_schema_template_anp.esg_test.name
  name                = %q
  description         = ""
  intra_esg           = "unenforced"
  shutdown            = false
  preferred_group     = false
  deployment_immediacy = "lazy"
  annotations         = {}
}
`, testAccMSOESGPrerequisitesConfig(name, siteName), name+"_template", name+"_esg")
}

func testAccMSOESGVRFUpdateConfig(name, siteName string) string {
	return fmt.Sprintf(`%s
resource "mso_schema_template_vrf" "esg_test_alternate" {
  name         = %q
  display_name = %q
  schema_id    = mso_schema.esg_test.id
  template     = %q
  depends_on   = [mso_schema_site.esg_test]
}
resource "mso_esg" "test" {
  schema_id     = mso_schema.esg_test.id
  template_name = %q
  anp_name      = mso_schema_template_anp.esg_test.name
  name          = %q
  vrf = {
    name          = mso_schema_template_vrf.esg_test_alternate.name
    schema_id     = mso_schema.esg_test.id
    template_name = %q
  }
}
`, testAccMSOESGPrerequisitesConfig(name, siteName), name+"_alternate_vrf", name+"_alternate_vrf", name+"_template", name+"_template", name+"_esg", name+"_template")
}

func testAccMSOESGRemoteTemplateConfig(name string) string {
	return fmt.Sprintf(`
resource "mso_schema" "remote" {
  name = %[1]q

  template {
    name         = %[2]q
    display_name = %[2]q
    tenant_id    = mso_tenant.esg_test.id
  }
}

resource "mso_schema_site" "remote" {
  schema_id     = mso_schema.remote.id
  template_name = one(mso_schema.remote.template).name
  site_id       = data.mso_site.esg_test.id
}
`, name+"_remote_schema", name+"_remote_template")
}

func testAccMSOESGCrossSchemaVRFPrerequisitesConfig(name, siteName string) string {
	return fmt.Sprintf(`%s%s
resource "mso_schema_template_vrf" "remote" {
  schema_id    = mso_schema_site.remote.schema_id
  template     = mso_schema_site.remote.template_name
  name         = %[3]q
  display_name = %[3]q
}

resource "mso_schema_template_vrf" "remote_alternate" {
  schema_id    = mso_schema_template_vrf.remote.schema_id
  template     = mso_schema_template_vrf.remote.template
  name         = %[4]q
  display_name = %[4]q
}
`,
		testAccMSOESGPrerequisitesConfig(name, siteName),
		testAccMSOESGRemoteTemplateConfig(name),
		name+"_remote_vrf",
		name+"_remote_alternate_vrf",
	)
}

func testAccMSOESGCrossSchemaVRFConfig(name, siteName string) string {
	return fmt.Sprintf(`%s
resource "mso_esg" "test" {
  schema_id     = mso_schema_site.esg_test.schema_id
  template_name = mso_schema_site.esg_test.template_name
  anp_name      = mso_schema_template_anp.esg_test.name
  name          = %q

  vrf = {
    name          = mso_schema_template_vrf.remote.name
    schema_id     = mso_schema_template_vrf.remote.schema_id
    template_name = mso_schema_template_vrf.remote.template
  }
}
`, testAccMSOESGCrossSchemaVRFPrerequisitesConfig(name, siteName), name+"_esg")
}

func testAccMSOESGLocalVRFConfig(name, siteName string) string {
	return fmt.Sprintf(`%s
resource "mso_esg" "test" {
  schema_id     = mso_schema_site.esg_test.schema_id
  template_name = mso_schema_site.esg_test.template_name
  anp_name      = mso_schema_template_anp.esg_test.name
  name          = %q

  vrf = {
    name          = mso_schema_template_vrf.esg_test.name
    schema_id     = mso_schema_template_vrf.esg_test.schema_id
    template_name = mso_schema_template_vrf.esg_test.template
  }
}
`, testAccMSOESGCrossSchemaVRFPrerequisitesConfig(name, siteName), name+"_esg")
}

func testAccMSOESGRemoteVRFNameUpdateConfig(name, siteName string) string {
	return fmt.Sprintf(`%s
resource "mso_esg" "test" {
  schema_id     = mso_schema_site.esg_test.schema_id
  template_name = mso_schema_site.esg_test.template_name
  anp_name      = mso_schema_template_anp.esg_test.name
  name          = %q

  vrf = {
    name = mso_schema_template_vrf.remote_alternate.name
  }
}
`, testAccMSOESGCrossSchemaVRFPrerequisitesConfig(name, siteName), name+"_esg")
}

func testAccCheckESGVRFAssociation(esgResource, vrfResource string) resource.TestCheckFunc {
	return resource.ComposeAggregateTestCheckFunc(
		resource.TestCheckResourceAttrPair(esgResource, "schema_id", "mso_schema.esg_test", "id"),
		resource.TestCheckResourceAttrPair(esgResource, "template_name", "mso_schema_site.esg_test", "template_name"),
		resource.TestCheckResourceAttrPair(esgResource, "vrf.name", vrfResource, "name"),
		resource.TestCheckResourceAttrPair(esgResource, "vrf.schema_id", vrfResource, "schema_id"),
		resource.TestCheckResourceAttrPair(esgResource, "vrf.template_name", vrfResource, "template"),
		func(state *terraform.State) error {
			resources := state.RootModule().Resources
			esgState, esgFound := resources[esgResource]
			vrfState, vrfFound := resources[vrfResource]
			if !esgFound || !vrfFound {
				return fmt.Errorf("ESG %q or VRF %q is missing from Terraform state", esgResource, vrfResource)
			}
			esg := esgState.Primary.Attributes
			vrf := vrfState.Primary.Attributes
			schemaDocument, err := ndoapi.GetSchema(testAccAPIClient(), esg["schema_id"])
			if err != nil {
				return err
			}
			resolved, err := schemaDocument.FindRequired(models.ESGPath(esg["template_name"], esg["anp_name"], esg["name"]))
			if err != nil {
				return err
			}
			reference, _, err := ndoapi.StringField(resolved.Object, "vrfRef", ndoapi.RequiredNonEmptyField)
			if err != nil {
				return err
			}
			expected := fmt.Sprintf("/schemas/%s/templates/%s/vrfs/%s", vrf["schema_id"], vrf["template"], vrf["name"])
			if reference != expected {
				return fmt.Errorf("unexpected NDO ESG VRF reference %q, want %q", reference, expected)
			}
			return nil
		},
	)
}

func testAccMSOESGMissingVRFConfig(name, siteName, esgName string) string {
	return fmt.Sprintf(`%s
resource "mso_esg" "test" {
  schema_id     = mso_schema.esg_test.id
  template_name = mso_schema_site.esg_test.template_name
  anp_name      = mso_schema_template_anp.esg_test.name
  name          = %q
  annotations   = { managed_by = "platform-team" }
}
`, testAccMSOESGPrerequisitesConfig(name, siteName), esgName)
}

func testAccMSOESGEmptyVRFScopeConfig(name, siteName, scopeAttribute string) string {
	return fmt.Sprintf(`%s
resource "mso_esg" "test" {
  schema_id     = mso_schema.esg_test.id
  template_name = mso_schema_site.esg_test.template_name
  anp_name      = mso_schema_template_anp.esg_test.name
  name          = %q

  vrf = {
    name = mso_schema_template_vrf.esg_test.name
    %s = ""
  }
}
`, testAccMSOESGPrerequisitesConfig(name, siteName), name+"_esg", scopeAttribute)
}

func testAccMSOESGDuplicateConfig(name, siteName string) string {
	return fmt.Sprintf(`%s
resource "mso_esg" "test" {
  schema_id     = mso_schema.esg_test.id
  template_name = %q
  anp_name      = mso_schema_template_anp.esg_test.name
  name          = %q
  vrf           = { name = mso_schema_template_vrf.esg_test.name }
}
resource "mso_esg" "duplicate" {
  schema_id     = mso_schema.esg_test.id
  template_name = mso_esg.test.template_name
  anp_name      = mso_esg.test.anp_name
  name          = mso_esg.test.name
  vrf           = { name = mso_schema_template_vrf.esg_test.name }
  depends_on    = [mso_esg.test]
}
`, testAccMSOESGPrerequisitesConfig(name, siteName), name+"_template", name+"_esg")
}

func testAccMSOESGMissingTemplateConfig(name, siteName string) string {
	return fmt.Sprintf(`%s
resource "mso_esg" "test" {
  schema_id     = mso_schema.esg_test.id
  template_name = "missing_template"
  anp_name      = mso_schema_template_anp.esg_test.name
  name          = %q
  vrf           = { name = mso_schema_template_vrf.esg_test.name }
}
`, testAccMSOESGPrerequisitesConfig(name, siteName), name+"_esg")
}

func testAccMSOESGInvalidANPConfig(name, siteName string) string {
	return fmt.Sprintf(`%s
resource "mso_esg" "test" {
  schema_id     = mso_schema.esg_test.id
  template_name = %q
  anp_name      = "missing_anp"
  name          = %q
  vrf           = { name = mso_schema_template_vrf.esg_test.name }
}
`, testAccMSOESGPrerequisitesConfig(name, siteName), name+"_template", name+"_esg")
}

func testAccMSOESGMissingSchemaConfig() string {
	return `resource "mso_esg" "test" {
  schema_id     = "00000000-0000-0000-0000-000000000000"
  template_name = "missing_template"
  anp_name      = "missing_anp"
  name          = "missing_esg"
  vrf           = { name = "missing_vrf" }
}`
}

func testAccCaptureESGIdentifiers(resourceName string, schemaID, templateName, anpName, esgName *string) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		resourceState, exists := state.RootModule().Resources[resourceName]
		if !exists {
			return fmt.Errorf("resource %q not found in Terraform state", resourceName)
		}
		attributes := resourceState.Primary.Attributes
		*schemaID = attributes["schema_id"]
		*templateName = attributes["template_name"]
		*anpName = attributes["anp_name"]
		*esgName = attributes["name"]
		return nil
	}
}

func testAccCheckESGCompositeID(resourceName string) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		resourceState, found := state.RootModule().Resources[resourceName]
		if !found {
			return fmt.Errorf("resource %q not found in Terraform state", resourceName)
		}
		attributes := resourceState.Primary.Attributes
		expectedID := fmt.Sprintf("%s/%s/%s/%s", attributes["schema_id"], attributes["template_name"], attributes["anp_name"], attributes["name"])
		if attributes["id"] != expectedID {
			return fmt.Errorf("unexpected ESG ID %q, want %q", attributes["id"], expectedID)
		}
		return nil
	}
}

func testAccCheckESGAbsent(schemaID, templateName, anpName, esgName *string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		schemaDocument, err := ndoapi.GetSchema(testAccAPIClient(), *schemaID)
		if err != nil {
			return err
		}
		_, found, err := schemaDocument.Find(models.ESGPath(*templateName, *anpName, *esgName))
		if err != nil {
			return err
		}
		if found {
			return fmt.Errorf("ESG %q still exists in ANP %q", *esgName, *anpName)
		}
		return nil
	}
}

func testAccDeleteESG(t *testing.T, schemaID, templateName, anpName, esgName string) {
	t.Helper()
	if schemaID == "" || templateName == "" || anpName == "" || esgName == "" {
		t.Fatal("cannot delete ESG out of band without its schema, template, ANP, and name")
	}
	schemaDocument, err := ndoapi.GetSchema(testAccAPIClient(), schemaID)
	if err != nil {
		t.Fatalf("unable to read ESG schema for out-of-band deletion: %v", err)
	}
	resolved, err := schemaDocument.FindRequired(models.ESGPath(templateName, anpName, esgName))
	if err != nil {
		t.Fatalf("unable to resolve ESG for out-of-band deletion: %v", err)
	}
	if _, err := testAccAPIClient().PatchbyID(
		ndoapi.SchemaEndpoint(schemaID),
		ndoapi.NewRemovePatchPayload(resolved.PatchPath()),
	); err != nil {
		t.Fatalf("unable to delete ESG out of band: %v", err)
	}
}

func testAccMSOESGAnnotationsCreateConfig(name, siteName string) string {
	return fmt.Sprintf(`%s
resource "mso_esg" "test" {
  schema_id     = mso_schema.esg_test.id
  template_name = mso_schema_site.esg_test.template_name
  anp_name      = mso_schema_template_anp.esg_test.name
  name          = %q
  vrf           = { name = mso_schema_template_vrf.esg_test.name }
  annotations = {
    owner   = "shared"
    purpose = "shared"
  }
}
`, testAccMSOESGPrerequisitesConfig(name, siteName), name+"_esg")
}

func testAccMSOESGAnnotationsReorderedConfig(name, siteName string) string {
	return fmt.Sprintf(`%s
resource "mso_esg" "test" {
  schema_id     = mso_schema.esg_test.id
  template_name = mso_schema_site.esg_test.template_name
  anp_name      = mso_schema_template_anp.esg_test.name
  name          = %q
  vrf           = { name = mso_schema_template_vrf.esg_test.name }
  annotations = {
    purpose = "shared"
    owner   = "shared"
  }
}
`, testAccMSOESGPrerequisitesConfig(name, siteName), name+"_esg")
}

func testAccMSOESGAnnotationsRemoveOneConfig(name, siteName string) string {
	return fmt.Sprintf(`%s
resource "mso_esg" "test" {
  schema_id     = mso_schema.esg_test.id
  template_name = mso_schema_site.esg_test.template_name
  anp_name      = mso_schema_template_anp.esg_test.name
  name          = %q
  vrf           = { name = mso_schema_template_vrf.esg_test.name }
  annotations   = { owner = "operations" }
}
`, testAccMSOESGPrerequisitesConfig(name, siteName), name+"_esg")
}

func testAccMSOESGAnnotationsOmittedConfig(name, siteName string) string {
	return fmt.Sprintf(`%s
resource "mso_esg" "test" {
  schema_id     = mso_schema.esg_test.id
  template_name = mso_schema_site.esg_test.template_name
  anp_name      = mso_schema_template_anp.esg_test.name
  name          = %q
  vrf           = { name = mso_schema_template_vrf.esg_test.name }
  description   = "annotations omitted"
}
`, testAccMSOESGPrerequisitesConfig(name, siteName), name+"_esg")
}

func testAccMSOESGAnnotationsClearConfig(name, siteName string) string {
	return fmt.Sprintf(`%s
resource "mso_esg" "test" {
  schema_id     = mso_schema.esg_test.id
  template_name = mso_schema_site.esg_test.template_name
  anp_name      = mso_schema_template_anp.esg_test.name
  name          = %q
  vrf           = { name = mso_schema_template_vrf.esg_test.name }
  description   = "annotations omitted"
  annotations   = {}
}
`, testAccMSOESGPrerequisitesConfig(name, siteName), name+"_esg")
}

func testAccMSOESGComputedAnnotationsCreateConfig(name, siteName string) string {
	return fmt.Sprintf(`%s
resource "terraform_data" "annotations" {
  input = {
    owner   = "computed-network"
    purpose = "application-security"
  }
}

resource "mso_esg" "test" {
  schema_id     = mso_schema.esg_test.id
  template_name = mso_schema_site.esg_test.template_name
  anp_name      = mso_schema_template_anp.esg_test.name
  name          = %q
  vrf           = { name = mso_schema_template_vrf.esg_test.name }
  annotations   = terraform_data.annotations.output
}
`, testAccMSOESGPrerequisitesConfig(name, siteName), name+"_esg")
}

func testAccMSOESGComputedAnnotationsUpdateConfig(name, siteName string) string {
	return fmt.Sprintf(`%s
resource "terraform_data" "annotations" {
  input = { owner = "computed-operations" }
}

resource "mso_esg" "test" {
  schema_id     = mso_schema.esg_test.id
  template_name = mso_schema_site.esg_test.template_name
  anp_name      = mso_schema_template_anp.esg_test.name
  name          = %q
  vrf           = { name = mso_schema_template_vrf.esg_test.name }
  annotations   = terraform_data.annotations.output
}
`, testAccMSOESGPrerequisitesConfig(name, siteName), name+"_esg")
}

func testAccMSOESGComputedAnnotationsClearConfig(name, siteName string) string {
	return fmt.Sprintf(`%s
resource "terraform_data" "annotations" {
  input = {}
}

resource "mso_esg" "test" {
  schema_id     = mso_schema.esg_test.id
  template_name = mso_schema_site.esg_test.template_name
  anp_name      = mso_schema_template_anp.esg_test.name
  name          = %q
  vrf           = { name = mso_schema_template_vrf.esg_test.name }
  annotations   = terraform_data.annotations.output
}
`, testAccMSOESGPrerequisitesConfig(name, siteName), name+"_esg")
}

func TestAccMSOESGContractInline(t *testing.T) {
	name := testAccResourceName("terraform_esg_inline_contract")
	siteName := testAccSiteName()
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccProviderPreCheck(t)
			testAccVersionCheck(t, "5.1")
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				PreConfig: func() { fmt.Println("Test: Create an ESG with inline consumer and provider contracts") },
				Config:    testAccMSOESGInlineContractCreateConfig(name, siteName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_esg.test", "contracts.#", "2"),
					resource.TestCheckTypeSetElemNestedAttrs("mso_esg.test", "contracts.*", map[string]string{
						"name": name + "_contract_first", "type": "consumer",
					}),
					resource.TestCheckTypeSetElemNestedAttrs("data.mso_esg.inline_contracts", "contracts.*", map[string]string{
						"name": name + "_contract_first", "type": "provider",
					}),
					testAccCheckESGContractCount("mso_esg.test", models.ESGContractRelationship, 2),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Update the inline collection on the existing ESG") },
				Config:    testAccMSOESGInlineContractUpdateConfig(name, siteName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction("mso_esg.test", plancheck.ResourceActionUpdate)},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckTypeSetElemNestedAttrs("data.mso_esg.inline_contracts", "contracts.*", map[string]string{
						"name": name + "_contract_second", "type": "provider",
					}),
					testAccCheckESGContractCount("mso_esg.test", models.ESGContractRelationship, 1),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Preserve the contract collection when omitted during a parent update") },
				Config:    testAccMSOESGInlineContractOmittedConfig(name, siteName),
				Check:     testAccCheckESGContractCount("mso_esg.test", models.ESGContractRelationship, 1),
			},
			{
				PreConfig: func() { fmt.Println("Test: Clear a configured empty contract collection") },
				Config:    testAccMSOESGInlineContractClearConfig(name, siteName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_esg.test", "contracts.#", "0"),
					resource.TestCheckResourceAttr("data.mso_esg.inline_contracts", "contracts.#", "0"),
					testAccCheckESGContractCount("mso_esg.test", models.ESGContractRelationship, 0),
				),
			},
		},
	})
}

func testAccMSOESGCheckContractParentConfig(name, siteName, description, relationships string) string {
	return fmt.Sprintf(`%s
resource "mso_esg" "test" {
  schema_id     = mso_schema.esg_test.id
  template_name = mso_schema_site.esg_test.template_name
  anp_name      = mso_schema_template_anp.esg_test.name
  name          = %q
  description   = %q
  intra_esg     = "enforced"
  vrf = {
    name = mso_schema_template_vrf.esg_test.name
  }
  %s
  # The observed contracts must outlive the ESG when configuration omits them.
  depends_on = [mso_schema_template_contract.first, mso_schema_template_contract.second]
}

data "mso_esg" "inline_contracts" {
  schema_id     = mso_esg.test.schema_id
  template_name = mso_esg.test.template_name
  anp_name      = mso_esg.test.anp_name
  name          = mso_esg.test.name
  depends_on    = [mso_esg.test]
}
`, testAccMSOESGContractPrerequisitesConfig(name, siteName), name+"_esg", description, relationships)
}

func testAccMSOESGInlineContractCreateConfig(name, siteName string) string {
	return testAccMSOESGCheckContractParentConfig(name, siteName, "Initial ESG contract configuration", `contracts = [
    { name = mso_schema_template_contract.first.contract_name, type = "consumer" },
    { name = mso_schema_template_contract.first.contract_name, type = "provider" },
  ]`)
}

func testAccMSOESGInlineContractUpdateConfig(name, siteName string) string {
	return testAccMSOESGCheckContractParentConfig(name, siteName, "Initial ESG contract configuration", `contracts = [
    { name = mso_schema_template_contract.second.contract_name, type = "provider" },
  ]`)
}

func testAccMSOESGInlineContractOmittedConfig(name, siteName string) string {
	return testAccMSOESGCheckContractParentConfig(name, siteName, "Preserve the remote contracts", "")
}

func testAccMSOESGInlineContractClearConfig(name, siteName string) string {
	return testAccMSOESGCheckContractParentConfig(name, siteName, "Preserve the remote contracts", "contracts = []")
}

func testAccCheckESGContractCount(address string, kind models.ESGContractKind, want int) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		resourceState, found := state.RootModule().Resources[address]
		if !found {
			return fmt.Errorf("resource %q not found in Terraform state", address)
		}
		attributes := resourceState.Primary.Attributes
		document, err := ndoapi.GetSchema(testAccAPIClient(), attributes["schema_id"])
		if err != nil {
			return err
		}
		parent, err := document.FindRequired(models.ESGPath(attributes["template_name"], attributes["anp_name"], attributes["name"]))
		if err != nil {
			return err
		}
		contracts, _, err := ndoapi.ListField(parent.Object, string(kind), ndoapi.OptionalField)
		if err != nil {
			return err
		}
		if len(contracts) != want {
			return fmt.Errorf("NDO %s count is %d, want %d", kind, len(contracts), want)
		}
		return nil
	}
}

func TestAccMSOESGIntraESGContractInline(t *testing.T) {
	name := testAccResourceName("terraform_esg_inline_intra_contract")
	siteName := testAccSiteName()
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccProviderPreCheck(t)
			testAccVersionCheck(t, "5.1")
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				PreConfig: func() { fmt.Println("Test: Create an ESG with inline intra-ESG contracts") },
				Config:    testAccMSOESGInlineIntraContractCreateConfig(name, siteName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_esg.test", "intra_esg_contracts.#", "2"),
					resource.TestCheckTypeSetElemNestedAttrs("data.mso_esg.inline_contracts", "intra_esg_contracts.*", map[string]string{
						"name": name + "_contract_first",
					}),
					testAccCheckESGContractCount("mso_esg.test", models.ESGIntraESGContract, 2),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Remove one inline intra-ESG contract from the existing ESG") },
				Config:    testAccMSOESGInlineIntraContractUpdateConfig(name, siteName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction("mso_esg.test", plancheck.ResourceActionUpdate)},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckTypeSetElemNestedAttrs("mso_esg.test", "intra_esg_contracts.*", map[string]string{
						"name": name + "_contract_second",
					}),
					testAccCheckESGContractCount("mso_esg.test", models.ESGIntraESGContract, 1),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Observe an omitted intra-ESG contract collection") },
				Config:    testAccMSOESGInlineIntraContractOmittedConfig(name, siteName),
				Check:     testAccCheckESGContractCount("mso_esg.test", models.ESGIntraESGContract, 1),
			},
			{
				PreConfig: func() { fmt.Println("Test: Clear a configured empty intra-ESG contract collection") },
				Config:    testAccMSOESGInlineIntraContractClearConfig(name, siteName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_esg.test", "intra_esg_contracts.#", "0"),
					resource.TestCheckResourceAttr("data.mso_esg.inline_contracts", "intra_esg_contracts.#", "0"),
					testAccCheckESGContractCount("mso_esg.test", models.ESGIntraESGContract, 0),
				),
			},
		},
	})
}

func testAccMSOESGInlineIntraContractCreateConfig(name, siteName string) string {
	return testAccMSOESGCheckContractParentConfig(name, siteName, "Initial intra-ESG contract configuration", `intra_esg_contracts = [
    { name = mso_schema_template_contract.first.contract_name },
    { name = mso_schema_template_contract.second.contract_name },
  ]`)
}

func testAccMSOESGInlineIntraContractUpdateConfig(name, siteName string) string {
	return testAccMSOESGCheckContractParentConfig(name, siteName, "Initial intra-ESG contract configuration", `intra_esg_contracts = [
    { name = mso_schema_template_contract.second.contract_name },
  ]`)
}

func testAccMSOESGInlineIntraContractOmittedConfig(name, siteName string) string {
	return testAccMSOESGCheckContractParentConfig(name, siteName, "Preserve the remote intra-ESG contracts", "")
}

func testAccMSOESGInlineIntraContractClearConfig(name, siteName string) string {
	return testAccMSOESGCheckContractParentConfig(name, siteName, "Preserve the remote intra-ESG contracts", "intra_esg_contracts = []")
}

// These cases exercise authoritative inline collections through the parent ESG.
func TestAccMSOESGEPGSelectorsInline(t *testing.T) {
	testAccMSOESGEPGSelectorsInline(t, esgEPGSelectorFixture)
}

func TestAccMSOESGExternalEPGSelectorsInline(t *testing.T) {
	testAccMSOESGEPGSelectorsInline(t, esgExternalEPGSelectorFixture)
}

func testAccMSOESGEPGSelectorsInline(t *testing.T, fixture esgEPGSelectorAcceptanceFixture) {
	t.Helper()
	name := testAccResourceName("terraform_esg_epg_selector_inline")
	siteName := testAccSiteName()
	collectionSize := fixture.collection + ".#"
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccProviderPreCheck(t)
			testAccVersionCheck(t, "5.1")
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				PreConfig: func() {
					fmt.Println("Test: Configure a selector in the inline", fixture.collection, "collection")
				},
				Config: testAccMSOESGEPGSelectorsInlineConfig(name, siteName, fixture, "first", "initial"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckTypeSetElemNestedAttrs("mso_esg.test", fixture.collection+".*", map[string]string{
						fixture.reference + ".name": name + "_target_first", "description": "initial",
					}),
					resource.TestCheckResourceAttr("data.mso_esg.parent", collectionSize, "1"),
				),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Replace the target in the inline", fixture.collection, "collection")
				},
				Config: testAccMSOESGEPGSelectorsInlineConfig(name, siteName, fixture, "second", "replacement entry"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction("mso_esg.test", plancheck.ResourceActionUpdate)},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckTypeSetElemNestedAttrs("data.mso_esg.parent", fixture.collection+".*", map[string]string{
						fixture.reference + ".name": name + "_target_second", "description": "replacement entry",
					}),
					resource.TestCheckResourceAttr("mso_esg.test", collectionSize, "1"),
				),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Preserve selectors when the inline", fixture.collection, "collection is omitted")
				},
				Config: testAccMSOESGEPGSelectorsInlineConfig(name, siteName, fixture, "omit", ""),
				Check:  resource.TestCheckResourceAttr("data.mso_esg.parent", collectionSize, "1"),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Clear selectors with an empty inline", fixture.collection, "collection")
				},
				Config: testAccMSOESGEPGSelectorsInlineConfig(name, siteName, fixture, "empty", ""),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_esg.test", collectionSize, "0"),
					resource.TestCheckResourceAttr("data.mso_esg.parent", collectionSize, "0"),
				),
			},
		},
	})
}

func testAccMSOESGEPGSelectorsInlineConfig(name, siteName string, fixture esgEPGSelectorAcceptanceFixture, target, description string) string {
	var inline string
	switch target {
	case "omit":
		inline = "description = \"parent update with selector collection omitted\""
	case "empty":
		inline = fixture.collection + " = []"
	default:
		inline = fmt.Sprintf(`%s = [{
    %s = { name = %s[%d].%s }
    description = %q
  }]`, fixture.collection, fixture.reference, fixture.target, esgEPGSelectorTestTargetIndex(target), fixture.targetName(), description)
	}
	return fmt.Sprintf(`%s
data "mso_esg" "parent" {
  schema_id     = mso_esg.test.schema_id
  template_name = mso_esg.test.template_name
  anp_name      = mso_esg.test.anp_name
  name          = mso_esg.test.name
  depends_on    = [mso_esg.test]
}
`, testAccMSOESGEPGSelectorParentConfig(name, siteName, fixture, inline))
}

func TestAccMSOESGSubnetSelectorsInline(t *testing.T) {
	testAccESGSubnetSelectorsInline(t, models.ESGSubnetSelectorInternal, "subnet_selectors")
}

func TestAccMSOESGExternalSubnetSelectorsInline(t *testing.T) {
	testAccESGSubnetSelectorsInline(t, models.ESGSubnetSelectorExternal, "external_subnet_selectors")
}

func testAccESGSubnetSelectorsInline(t *testing.T, kind models.ESGSubnetSelectorKind, attribute string) {
	t.Helper()
	name := testAccResourceName("terraform_esg_inline_subnet")
	siteName := testAccSiteName()
	sharedAttribute := ""
	if kind == models.ESGSubnetSelectorExternal {
		sharedAttribute = "shared = true"
	}
	initialEntries := fmt.Sprintf(`
  %s = {
    "192.0.2.0/26" = { description = "initial" }
    "198.51.100.10" = { description = "sibling" }
  }
`, attribute)
	updatedEntries := fmt.Sprintf(`
  %s = {
    "192.0.2.0/26" = {
      description = "updated"
      %s
    }
    "198.51.100.11" = {}
  }
`, attribute, sharedAttribute)
	parentRead := `
data "mso_esg" "observed" {
  schema_id     = mso_esg.test.schema_id
  template_name = mso_esg.test.template_name
  anp_name      = mso_esg.test.anp_name
  name          = mso_esg.test.name
  depends_on    = [mso_esg.test]
}
`
	initial := testAccESGSubnetSelectorParentConfig(name, siteName, "initial", initialEntries) + parentRead
	updated := testAccESGSubnetSelectorParentConfig(name, siteName, "updated", updatedEntries) + parentRead
	omitted := testAccESGSubnetSelectorParentConfig(name, siteName, "omitted", "") + parentRead
	cleared := testAccESGSubnetSelectorParentConfig(name, siteName, "cleared", fmt.Sprintf("  %s = {}", attribute)) + parentRead
	initialState := map[string]string{"192.0.2.0/26": "initial", "198.51.100.10": "sibling"}
	updatedState := map[string]string{"192.0.2.0/26": "updated", "198.51.100.11": ""}
	updateChecks := []resource.TestCheckFunc{
		resource.TestCheckResourceAttr("data.mso_esg.observed", attribute+".%", "2"),
		testAccCheckESGSubnetSelectors(kind, "mso_esg.test", updatedState),
	}
	if kind == models.ESGSubnetSelectorExternal {
		updateChecks = append(updateChecks,
			resource.TestCheckResourceAttr("data.mso_esg.observed", attribute+".192.0.2.0/26.shared", "true"))
	}
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccProviderPreCheck(t)
			testAccVersionCheck(t, "5.1")
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				PreConfig: func() { fmt.Println("Test: Create an ESG with two inline entries in", attribute) },
				Config:    initial,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_esg.test", attribute+".%", "2"),
					resource.TestCheckResourceAttr("data.mso_esg.observed", attribute+".%", "2"),
					testAccCheckESGSubnetSelectors(kind, "mso_esg.test", initialState),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Plan no changes for the inline entries in", attribute) },
				Config:    initial,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Update inline entries in", attribute, "and read them through the parent data source")
				},
				Config: updated,
				Check:  resource.ComposeAggregateTestCheckFunc(updateChecks...),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Omit", attribute, "and preserve the existing inline entries")
				},
				Config: omitted,
				Check:  testAccCheckESGSubnetSelectors(kind, "mso_esg.test", updatedState),
			},
			{
				PreConfig: func() { fmt.Println("Test: Clear", attribute, "with an explicit empty map") },
				Config:    cleared,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_esg.test", attribute+".%", "0"),
					resource.TestCheckResourceAttr("data.mso_esg.observed", attribute+".%", "0"),
					testAccCheckESGSubnetSelectors(kind, "mso_esg.test", map[string]string{}),
				),
			},
		},
	})
}

func TestAccMSOESGTagSelectorsInline(t *testing.T) {
	name := testAccResourceName("terraform_esg_tag_inline")
	site := testAccSiteName()
	const address = "mso_esg.test"
	const dataAddress = "data.mso_esg.tag_selectors"
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccProviderPreCheck(t)
			testAccVersionCheck(t, "5.1")
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				PreConfig: func() { fmt.Println("Test: Create inline ESG tag selectors with the same key") },
				Config:    testAccESGTagSelectorsInlineCreateConfig(name, site),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(address, "tag_selectors.#", "2"),
					resource.TestCheckResourceAttr(dataAddress, "tag_selectors.#", "2"),
					resource.TestCheckTypeSetElemNestedAttrs(dataAddress, "tag_selectors.*", map[string]string{
						"key": "environment", "operator": "equals", "value": "production",
					}),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Reconcile an inline selector and remove its sibling") },
				Config:    testAccESGTagSelectorsInlineUpdateConfig(name, site),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(dataAddress, "tag_selectors.#", "1"),
					resource.TestCheckTypeSetElemNestedAttrs(dataAddress, "tag_selectors.*", map[string]string{
						"key": "environment", "operator": "equals", "value": "production", "description": "Updated production description",
					}),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Omit inline tag selectors and preserve the existing collection") },
				Config:    testAccESGTagSelectorsInlineOmitConfig(name, site),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(address, "description", "Parent update while tag selectors are omitted"),
					resource.TestCheckResourceAttr(dataAddress, "tag_selectors.#", "1"),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Clear ESG tag selectors with an explicit empty collection") },
				Config:    testAccESGTagSelectorsInlineClearConfig(name, site),
				Check:     resource.TestCheckResourceAttr(dataAddress, "tag_selectors.#", "0"),
			},
		},
	})
}

func testAccESGTagSelectorsInlineCreateConfig(name, site string) string {
	return fmt.Sprintf(`%s
resource "mso_esg" "test" {
  schema_id     = mso_schema_site.esg_test.schema_id
  template_name = mso_schema_site.esg_test.template_name
  anp_name      = mso_schema_template_anp.esg_test.name
  name          = %q
  vrf           = { name = mso_schema_template_vrf.esg_test.name }
  tag_selectors = [
    { key = "environment", operator = "equals", value = "production" },
    { key = "environment", operator = "regex", value = "staging.*", description = "Staging endpoints" },
  ]
}
%s
`, testAccMSOESGPrerequisitesConfig(name, site), name+"_esg", testAccESGTagSelectorsInlineDataSource())
}

func testAccESGTagSelectorsInlineUpdateConfig(name, site string) string {
	return fmt.Sprintf(`%s
resource "mso_esg" "test" {
  schema_id     = mso_schema_site.esg_test.schema_id
  template_name = mso_schema_site.esg_test.template_name
  anp_name      = mso_schema_template_anp.esg_test.name
  name          = %q
  vrf           = { name = mso_schema_template_vrf.esg_test.name }
  tag_selectors = [
    { key = "environment", operator = "equals", value = "production", description = "Updated production description" },
  ]
}
%s
`, testAccMSOESGPrerequisitesConfig(name, site), name+"_esg", testAccESGTagSelectorsInlineDataSource())
}

func testAccESGTagSelectorsInlineOmitConfig(name, site string) string {
	return fmt.Sprintf(`%s
resource "mso_esg" "test" {
  schema_id     = mso_schema_site.esg_test.schema_id
  template_name = mso_schema_site.esg_test.template_name
  anp_name      = mso_schema_template_anp.esg_test.name
  name          = %q
  description   = "Parent update while tag selectors are omitted"
  vrf           = { name = mso_schema_template_vrf.esg_test.name }
}
%s
`, testAccMSOESGPrerequisitesConfig(name, site), name+"_esg", testAccESGTagSelectorsInlineDataSource())
}

func testAccESGTagSelectorsInlineClearConfig(name, site string) string {
	return fmt.Sprintf(`%s
resource "mso_esg" "test" {
  schema_id     = mso_schema_site.esg_test.schema_id
  template_name = mso_schema_site.esg_test.template_name
  anp_name      = mso_schema_template_anp.esg_test.name
  name          = %q
  vrf           = { name = mso_schema_template_vrf.esg_test.name }
  tag_selectors = []
}
%s
`, testAccMSOESGPrerequisitesConfig(name, site), name+"_esg", testAccESGTagSelectorsInlineDataSource())
}

func testAccESGTagSelectorsInlineDataSource() string {
	return `
data "mso_esg" "tag_selectors" {
  schema_id     = mso_esg.test.schema_id
  template_name = mso_esg.test.template_name
  anp_name      = mso_esg.test.anp_name
  name          = mso_esg.test.name
  depends_on    = [mso_esg.test]
}
`
}
