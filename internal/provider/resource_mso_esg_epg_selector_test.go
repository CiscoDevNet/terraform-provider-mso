package provider

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/CiscoDevNet/terraform-provider-mso/internal/models"
	"github.com/CiscoDevNet/terraform-provider-mso/internal/ndoapi"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

type esgEPGSelectorAcceptanceFixture struct {
	resourceType string
	reference    string
	collection   string
	target       string
}

var esgEPGSelectorFixture = esgEPGSelectorAcceptanceFixture{
	resourceType: "mso_esg_epg_selector",
	reference:    "epg",
	collection:   "epg_selectors",
	target:       "mso_schema_template_anp_epg.target",
}

var esgExternalEPGSelectorFixture = esgEPGSelectorAcceptanceFixture{
	resourceType: "mso_esg_external_epg_selector",
	reference:    "external_epg",
	collection:   "external_epg_selectors",
	target:       "mso_schema_template_external_epg.target",
}

func TestAccMSOESGEPGSelectorResource(t *testing.T) {
	testAccMSOESGEPGSelectorResource(t, esgEPGSelectorFixture)
}

func testAccMSOESGEPGSelectorResource(t *testing.T, fixture esgEPGSelectorAcceptanceFixture) {
	t.Helper()
	name := testAccResourceName("terraform_esg_epg_selector")
	siteName := testAccSiteName()
	address := fixture.resourceType + ".first"
	firstTargetName := name + "_target_first"
	secondTargetName := name + "_target_second"
	updatedConfig := testAccMSOESGEPGSelectorResourceConfig(name, siteName, fixture, "first", "updated", true, true)
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccProviderPreCheck(t)
			testAccVersionCheck(t, "5.1")
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				PreConfig: func() { fmt.Println("Test: Create two standalone", fixture.resourceType, "entries") },
				Config:    testAccMSOESGEPGSelectorResourceConfig(name, siteName, fixture, "first", "initial", true, false),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(address, fixture.reference+".name", firstTargetName),
					resource.TestCheckResourceAttrPair(address, fixture.reference+".schema_id", "mso_esg.test", "schema_id"),
					resource.TestCheckResourceAttr(address, "description", "initial"),
					resource.TestCheckResourceAttr("data.mso_esg.test", fixture.collection+".#", "2"),
				),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Update the", fixture.resourceType, "description and reference scope")
				},
				Config: updatedConfig,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(address, plancheck.ResourceActionUpdate)},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(address, "description", "updated"),
					resource.TestCheckResourceAttr("data.mso_esg.test", fixture.collection+".#", "2"),
				),
			},
			{
				PreConfig:         func() { fmt.Println("Test: Import", fixture.resourceType, "by ID") },
				Config:            updatedConfig,
				ResourceName:      address,
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				PreConfig:       func() { fmt.Println("Test: Import", fixture.resourceType, "by resource identity") },
				Config:          updatedConfig,
				ResourceName:    address,
				ImportState:     true,
				ImportStateKind: resource.ImportBlockWithResourceIdentity,
				ImportStateCheck: func(states []*terraform.InstanceState) error {
					if len(states) != 1 {
						return fmt.Errorf("expected one imported EPG selector, got %d", len(states))
					}
					attributes := states[0].Attributes
					if states[0].ID == "" || attributes[fixture.reference+".name"] != firstTargetName ||
						attributes["description"] != "updated" {
						return fmt.Errorf("imported EPG selector has unexpected reference or description")
					}
					return nil
				},
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Clear the", fixture.resourceType, "description and delete its sibling")
				},
				Config: testAccMSOESGEPGSelectorResourceConfig(name, siteName, fixture, "first", "", false, false),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(address, fixture.reference+".name", firstTargetName),
					resource.TestCheckResourceAttr(address, "description", ""),
					testAccCheckSingleESGEPGSelector(fixture, firstTargetName),
				),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Replace", fixture.resourceType, "when the target name changes")
				},
				Config: testAccMSOESGEPGSelectorResourceConfig(name, siteName, fixture, "second", "replaced", false, false),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(address, plancheck.ResourceActionDestroyBeforeCreate)},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(address, fixture.reference+".name", secondTargetName),
					testAccCheckSingleESGEPGSelector(fixture, secondTargetName),
				),
			},
		},
	})
}

// Check the remote collection after Terraform completes all operations. A data
// source that depends on a count-zero sibling can read before its destruction.
func testAccCheckSingleESGEPGSelector(fixture esgEPGSelectorAcceptanceFixture, expected string) resource.TestCheckFunc {
	kind := models.ESGEPGSelector
	if fixture.reference == "external_epg" {
		kind = models.ESGExternalEPGSelector
	}
	return func(state *terraform.State) error {
		esg, exists := state.RootModule().Resources["mso_esg.test"]
		if !exists {
			return fmt.Errorf("parent ESG not found in Terraform state")
		}
		locators := esg.Primary.Attributes
		schema, err := ndoapi.GetSchema(testAccAPIClient(), locators["schema_id"])
		if err != nil {
			return err
		}
		parent, err := schema.FindRequired(models.ESGPath(locators["template_name"], locators["anp_name"], locators["name"]))
		if err != nil {
			return err
		}
		entries, _, err := ndoapi.ListField(parent.Object, kind.Collection(), ndoapi.OptionalField)
		if err != nil {
			return err
		}
		if len(entries) != 1 {
			return fmt.Errorf("unexpected number of %s entries: got %d, want one", kind.Collection(), len(entries))
		}
		object, ok := entries[0].(map[string]any)
		if !ok {
			return fmt.Errorf("unexpected %s entry type %T", kind.Collection(), entries[0])
		}
		entry, err := kind.EntryFromNDO(object)
		if err != nil {
			return err
		}
		name, ok := entry.Reference.Attributes()["name"].(types.String)
		if !ok || name.ValueString() != expected {
			return fmt.Errorf("unexpected %s target: got %s, want %q", kind.Title(), name, expected)
		}
		return nil
	}
}

func TestAccMSOESGEPGSelectorDuplicate(t *testing.T) {
	testAccMSOESGEPGSelectorDuplicate(t, esgEPGSelectorFixture)
}

func testAccMSOESGEPGSelectorDuplicate(t *testing.T, fixture esgEPGSelectorAcceptanceFixture) {
	t.Helper()
	name := testAccResourceName("terraform_esg_epg_selector_duplicate")
	siteName := testAccSiteName()
	create := testAccMSOESGEPGSelectorResourceConfig(name, siteName, fixture, "first", "initial", false, false)
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccProviderPreCheck(t)
			testAccVersionCheck(t, "5.1")
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				PreConfig: func() { fmt.Println("Test: Create a standalone", fixture.resourceType) },
				Config:    create,
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Reject a second", fixture.resourceType, "for the same target")
				},
				Config: create + fmt.Sprintf(`
resource "%[1]s" "duplicate" {
  schema_id     = %[1]s.first.schema_id
  template_name = %[1]s.first.template_name
  anp_name      = %[1]s.first.anp_name
  esg_name      = %[1]s.first.esg_name
  %[2]s         = %[1]s.first.%[2]s
}
`, fixture.resourceType, fixture.reference),
				ExpectError: regexp.MustCompile("Selector Already Exists"),
			},
		},
	})
}

func (fixture esgEPGSelectorAcceptanceFixture) targetName() string {
	if fixture.reference == "external_epg" {
		return "external_epg_name"
	}
	return "name"
}

func testAccMSOESGEPGSelectorTargetsConfig(name, siteName string, fixture esgEPGSelectorAcceptanceFixture) string {
	common := testAccMSOESGPrerequisitesConfig(name, siteName)
	if fixture.reference == "external_epg" {
		return fmt.Sprintf(`%s
resource "mso_schema_template_l3out" "target" {
  schema_id     = mso_schema.esg_test.id
  template_name = mso_schema_site.esg_test.template_name
  l3out_name    = %[2]q
  display_name  = %[2]q
  vrf_name      = mso_schema_template_vrf.esg_test.name
}

resource "mso_schema_template_external_epg" "target" {
  count = 2
  schema_id         = mso_schema.esg_test.id
  template_name     = mso_schema_site.esg_test.template_name
  external_epg_name = "%[3]s_${element(["first", "second"], count.index)}"
  display_name      = "%[3]s_${element(["first", "second"], count.index)}"
  vrf_name          = mso_schema_template_vrf.esg_test.name
  external_epg_type = "on-premise"
  l3out_name        = mso_schema_template_l3out.target.l3out_name
}
`, common, name+"_l3out", name+"_target")
	}
	return fmt.Sprintf(`%s
resource "mso_schema_template_bd" "target" {
  schema_id     = mso_schema.esg_test.id
  template_name = mso_schema_site.esg_test.template_name
  name          = %[2]q
  display_name  = %[2]q
  vrf_name      = mso_schema_template_vrf.esg_test.name
  layer2_unknown_unicast = "proxy"
}

resource "mso_schema_template_anp_epg" "target" {
  count = 2
  schema_id     = mso_schema.esg_test.id
  template_name = mso_schema_site.esg_test.template_name
  anp_name      = mso_schema_template_anp.esg_test.name
  name          = "%[3]s_${element(["first", "second"], count.index)}"
  display_name  = "%[3]s_${element(["first", "second"], count.index)}"
  bd_name       = mso_schema_template_bd.target.name
  vrf_name      = mso_schema_template_vrf.esg_test.name
}
`, common, name+"_bd", name+"_target")
}

func testAccMSOESGEPGSelectorParentConfig(name, siteName string, fixture esgEPGSelectorAcceptanceFixture, inline string) string {
	return fmt.Sprintf(`%s
resource "mso_esg" "test" {
  schema_id     = mso_schema.esg_test.id
  template_name = mso_schema_site.esg_test.template_name
  anp_name      = mso_schema_template_anp.esg_test.name
  name          = %q
  vrf = {
    name          = mso_schema_template_vrf.esg_test.name
    schema_id     = mso_schema.esg_test.id
    template_name = mso_schema_site.esg_test.template_name
  }
  depends_on = [%s]
  %s
}
`, testAccMSOESGEPGSelectorTargetsConfig(name, siteName, fixture), name+"_esg", fixture.target, inline)
}

func testAccMSOESGEPGSelectorResourceConfig(name, siteName string, fixture esgEPGSelectorAcceptanceFixture, target, description string, sibling, explicitScope bool) string {
	var scope string
	if explicitScope {
		scope = `
    schema_id = mso_esg.test.schema_id
    template_name = mso_esg.test.template_name`
		if fixture.reference == "epg" {
			scope += "\n    anp_name = mso_esg.test.anp_name"
		}
	}
	siblingCount := 0
	if sibling {
		siblingCount = 1
	}
	return fmt.Sprintf(`%[1]s
resource "%[2]s" "first" {
  schema_id     = mso_esg.test.schema_id
  template_name = mso_esg.test.template_name
  anp_name      = mso_esg.test.anp_name
  esg_name      = mso_esg.test.name
  %[3]s = {
    name = %[4]s[%[5]d].%[6]s%[7]s
  }
  description = %[8]q
}

resource "%[2]s" "sibling" {
  count         = %[9]d
  schema_id     = mso_esg.test.schema_id
  template_name = mso_esg.test.template_name
  anp_name      = mso_esg.test.anp_name
  esg_name      = mso_esg.test.name
  %[3]s         = { name = %[4]s[1].%[6]s }
  depends_on    = [%[2]s.first]
}

data "mso_esg" "test" {
  schema_id     = mso_esg.test.schema_id
  template_name = mso_esg.test.template_name
  anp_name      = mso_esg.test.anp_name
  name          = mso_esg.test.name
  depends_on    = [%[2]s.first, %[2]s.sibling]
}
`, testAccMSOESGEPGSelectorParentConfig(name, siteName, fixture, ""), fixture.resourceType,
		fixture.reference, fixture.target, esgEPGSelectorTestTargetIndex(target), fixture.targetName(), scope, description, siblingCount)
}

func esgEPGSelectorTestTargetIndex(target string) int {
	if target == "second" {
		return 1
	}
	return 0
}
