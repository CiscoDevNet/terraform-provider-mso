package provider

import (
	"fmt"
	"maps"
	"regexp"
	"testing"

	"github.com/CiscoDevNet/terraform-provider-mso/internal/models"
	"github.com/CiscoDevNet/terraform-provider-mso/internal/ndoapi"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func TestAccMSOESGSubnetSelectorResource(t *testing.T) {
	testAccESGSubnetSelectorResource(t, models.ESGSubnetSelectorInternal)
}

func testAccESGSubnetSelectorResource(t *testing.T, kind models.ESGSubnetSelectorKind) {
	t.Helper()
	name := testAccResourceName("terraform_esg_subnet")
	siteName := testAccSiteName()
	parent := testAccESGSubnetSelectorParentConfig(name, siteName, "parent", "")
	resourceName := "mso_" + subnetSelectorTypeName(kind) + ".test"
	firstIP := "192.0.2.0/26"
	secondIP := "198.51.100.10"
	replacementIP := "198.51.100.11"
	shared := kind == models.ESGSubnetSelectorExternal
	initial := testAccESGSubnetSelectorConfig(kind, "test", firstIP, "initial", nil)
	updated := testAccESGSubnetSelectorConfig(kind, "test", firstIP, "", &shared)
	sibling := testAccESGSubnetSelectorConfig(kind, "sibling", secondIP, "sibling", nil)
	replacement := testAccESGSubnetSelectorConfig(kind, "test", replacementIP, "replacement", nil)
	var schemaID, templateName, anpName, esgName string

	initialChecks := []resource.TestCheckFunc{
		testAccCaptureESGIdentifiers("mso_esg.test", &schemaID, &templateName, &anpName, &esgName),
		resource.TestCheckResourceAttr(resourceName, "ip", firstIP),
		resource.TestCheckResourceAttr(resourceName, "description", "initial"),
	}
	updatedChecks := []resource.TestCheckFunc{
		resource.TestCheckResourceAttr(resourceName, "description", ""),
		testAccCheckESGSubnetSelectors(kind, "mso_esg.test", map[string]string{firstIP: "", secondIP: "sibling"}),
	}
	if shared {
		initialChecks = append(initialChecks, resource.TestCheckResourceAttr(resourceName, "shared", "false"))
		updatedChecks = append(updatedChecks, resource.TestCheckResourceAttr(resourceName, "shared", "true"))
	}
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccProviderPreCheck(t)
			testAccVersionCheck(t, "5.1")
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				PreConfig: func() { fmt.Println("Test: Create standalone", resourceName) },
				Config:    parent + initial,
				Check:     resource.ComposeAggregateTestCheckFunc(initialChecks...),
			},
			{
				PreConfig: func() { fmt.Println("Test: Plan no changes for", resourceName) },
				Config:    parent + initial,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
			{
				PreConfig:   func() { fmt.Println("Test: Reject a second resource for the IP of", resourceName) },
				Config:      parent + initial + testAccESGSubnetSelectorConfig(kind, "duplicate", firstIP, "", nil),
				ExpectError: regexp.MustCompile(`ESG Subnet Selector Already Exists`),
			},
			{
				PreConfig: func() { fmt.Println("Test: Update", resourceName, "in place and create a sibling") },
				Config:    parent + updated + sibling,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionUpdate)},
				},
				Check: resource.ComposeAggregateTestCheckFunc(updatedChecks...),
			},
			{
				PreConfig:         func() { fmt.Println("Test: Import", resourceName, "by string ID") },
				Config:            parent + updated + sibling,
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				PreConfig:       func() { fmt.Println("Test: Import", resourceName, "by resource identity") },
				Config:          parent + updated + sibling,
				ResourceName:    resourceName,
				ImportState:     true,
				ImportStateKind: resource.ImportBlockWithResourceIdentity,
				ImportStateCheck: func(states []*terraform.InstanceState) error {
					if len(states) != 1 || states[0].Attributes["ip"] != firstIP {
						return fmt.Errorf("structured import did not recover ESG selector %q", firstIP)
					}
					return nil
				},
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Replace", resourceName, "when its IP changes and preserve its sibling")
				},
				Config: parent + replacement + sibling,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionDestroyBeforeCreate),
					},
				},
				Check: testAccCheckESGSubnetSelectors(kind, "mso_esg.test", map[string]string{
					secondIP: "sibling", replacementIP: "replacement",
				}),
			},
			{
				PreConfig: func() { fmt.Println("Test: Delete", resourceName, "and preserve its sibling") },
				Config:    parent + sibling,
				Check:     testAccCheckESGSubnetSelectors(kind, "mso_esg.test", map[string]string{secondIP: "sibling"}),
			},
		},
	})
}

func testAccESGSubnetSelectorParentConfig(name, siteName, description, attributes string) string {
	return fmt.Sprintf(`%s
resource "mso_esg" "test" {
  schema_id     = mso_schema.esg_test.id
  template_name = mso_schema_site.esg_test.template_name
  anp_name      = mso_schema_template_anp.esg_test.name
  name          = %q
  description   = %q
  vrf           = { name = mso_schema_template_vrf.esg_test.name }
%s
}
`, testAccMSOESGPrerequisitesConfig(name, siteName), name+"_esg", description, attributes)
}

func testAccESGSubnetSelectorConfig(kind models.ESGSubnetSelectorKind, name, ip, description string, shared *bool) string {
	var sharedLine string
	if kind == models.ESGSubnetSelectorExternal && shared != nil {
		sharedLine = fmt.Sprintf("  shared = %t\n", *shared)
	}
	return fmt.Sprintf(`
resource "mso_%s" %q {
  schema_id     = mso_esg.test.schema_id
  template_name = mso_esg.test.template_name
  anp_name      = mso_esg.test.anp_name
  esg_name      = mso_esg.test.name
  ip            = %q
  description   = %q
%s}
`, subnetSelectorTypeName(kind), name, ip, description, sharedLine)
}

func testAccCheckESGSubnetSelectors(
	kind models.ESGSubnetSelectorKind, resourceName string, expected map[string]string,
) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		parent, exists := state.RootModule().Resources[resourceName]
		if !exists {
			return fmt.Errorf("missing ESG in Terraform state: %s", resourceName)
		}
		attributes := parent.Primary.Attributes
		schemaDocument, err := ndoapi.GetSchema(testAccAPIClient(), attributes["schema_id"])
		if err != nil {
			return err
		}
		esg, err := schemaDocument.FindRequired(models.ESGPath(
			attributes["template_name"], attributes["anp_name"], attributes["name"],
		))
		if err != nil {
			return err
		}
		items, _, err := ndoapi.ListField(esg.Object, kind.Collection(), ndoapi.OptionalField)
		if err != nil {
			return err
		}
		actual := make(map[string]string, len(items))
		for _, raw := range items {
			item, ok := raw.(map[string]any)
			if !ok {
				return fmt.Errorf("unexpected ESG subnet selector type %T", raw)
			}
			ip, _, err := ndoapi.StringField(item, "ip", ndoapi.RequiredNonEmptyField)
			if err != nil {
				return err
			}
			description, _, err := ndoapi.StringField(item, "description", ndoapi.OptionalField)
			if err != nil {
				return err
			}
			actual[ip] = description
		}
		if len(items) != len(expected) || !maps.Equal(actual, expected) {
			return fmt.Errorf("NDO %s differs: got %v, want %v", kind.Collection(), actual, expected)
		}
		return nil
	}
}
