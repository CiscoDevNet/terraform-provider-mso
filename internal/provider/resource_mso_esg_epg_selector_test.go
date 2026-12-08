package provider

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/CiscoDevNet/terraform-provider-mso/internal/models"
	"github.com/CiscoDevNet/terraform-provider-mso/internal/ndoapi"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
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

func TestAccMSOESGExternalEPGSelectorResource(t *testing.T) {
	testAccMSOESGEPGSelectorResource(t, esgExternalEPGSelectorFixture)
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

func TestAccMSOESGEPGSelectorCrossScope(t *testing.T) {
	testAccMSOESGEPGSelectorCrossScope(t, esgEPGSelectorFixture)
}

func TestAccMSOESGExternalEPGSelectorCrossScope(t *testing.T) {
	testAccMSOESGEPGSelectorCrossScope(t, esgExternalEPGSelectorFixture)
}

func testAccMSOESGEPGSelectorCrossScope(t *testing.T, fixture esgEPGSelectorAcceptanceFixture) {
	t.Helper()
	name := testAccResourceName("terraform_esg_epg_scope")
	siteName := testAccSiteName()
	address := fixture.resourceType + ".scoped"
	const local, alternate = "", "_alternate"
	referencePath := tfjsonpath.New(fixture.reference)
	computedScopeChecks := []plancheck.PlanCheck{
		plancheck.ExpectKnownValue(address, referencePath.AtMapKey("name"), knownvalue.StringExact(name+"_target")),
		plancheck.ExpectResourceAction(address, plancheck.ResourceActionDestroyBeforeCreate),
	}
	if fixture.reference == "epg" {
		computedScopeChecks = append(computedScopeChecks,
			plancheck.ExpectUnknownValue(address, referencePath.AtMapKey("anp_name")),
		)
	} else {
		computedScopeChecks = append(computedScopeChecks,
			plancheck.ExpectUnknownValue(address, referencePath.AtMapKey("schema_id")),
			plancheck.ExpectUnknownValue(address, referencePath.AtMapKey("template_name")),
		)
	}

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccProviderPreCheck(t)
			testAccVersionCheck(t, "5.1")
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				PreConfig: func() { fmt.Println("Test: Select the local target with", fixture.resourceType) },
				Config:    testAccMSOESGEPGSelectorCrossScopeConfig(name, siteName, fixture, local),
				Check:     testAccCheckESGEPGSelectorScope(fixture, address, local, name+"_target"),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Replace", fixture.resourceType, "with the same target name in another scope")
				},
				Config: testAccMSOESGEPGSelectorCrossScopeConfig(name, siteName, fixture, alternate),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(address, plancheck.ResourceActionDestroyBeforeCreate),
					},
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: testAccCheckESGEPGSelectorScope(fixture, address, alternate, name+"_target"),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Replace", fixture.resourceType, "when the scope of the same target name is computed during apply")
				},
				Config: testAccMSOESGEPGSelectorComputedScopeConfig(name, siteName, fixture),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply:             computedScopeChecks,
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: testAccCheckESGEPGSelectorScope(fixture, address, local, name+"_target"),
			},
		},
	})
}

func testAccCheckESGEPGSelectorScope(
	fixture esgEPGSelectorAcceptanceFixture, address, scope, targetName string,
) resource.TestCheckFunc {
	target := fixture.target + scope
	lookup := "data." + address
	checks := []resource.TestCheckFunc{
		resource.TestCheckResourceAttrPair(lookup, "id", address, "id"),
		resource.TestCheckResourceAttr("data.mso_esg.scoped", fixture.collection+".#", "1"),
	}
	for _, observed := range []string{address, lookup} {
		checks = append(checks,
			resource.TestCheckResourceAttr(observed, fixture.reference+".name", targetName),
			resource.TestCheckResourceAttrPair(observed, fixture.reference+".schema_id", target, "schema_id"),
			resource.TestCheckResourceAttrPair(observed, fixture.reference+".template_name", target, "template_name"),
		)
		if fixture.reference == "epg" {
			checks = append(checks, resource.TestCheckResourceAttrPair(observed, "epg.anp_name", target, "anp_name"))
		}
	}
	return resource.ComposeAggregateTestCheckFunc(checks...)
}

func testAccMSOESGEPGSelectorCrossScopeConfig(
	name, siteName string, fixture esgEPGSelectorAcceptanceFixture, scope string,
) string {
	target := fixture.target + scope
	return testAccMSOESGEPGSelectorWithScopeConfig(name, siteName, fixture, target, target)
}

func testAccMSOESGEPGSelectorComputedScopeConfig(name, siteName string, fixture esgEPGSelectorAcceptanceFixture) string {
	config := testAccMSOESGEPGSelectorWithScopeConfig(name, siteName, fixture, fixture.target, "terraform_data.selector_scope.output")
	if fixture.reference == "epg" {
		return config + `
resource "terraform_data" "selector_scope" {
  input = {
    anp_name = mso_schema_template_anp_epg.target.anp_name
  }
}
`
	}
	return config + `
resource "terraform_data" "selector_scope" {
  input = {
    schema_id     = mso_schema_template_external_epg.target.schema_id
    template_name = mso_schema_template_external_epg.target.template_name
  }
}
`
}

func testAccMSOESGEPGSelectorWithScopeConfig(
	name, siteName string, fixture esgEPGSelectorAcceptanceFixture, target, scopeSource string,
) string {
	schemaScope := scopeSource
	var anpField string
	if fixture.reference == "epg" {
		schemaScope = target
		anpField = "\n    anp_name      = " + scopeSource + ".anp_name"
	}
	return fmt.Sprintf(`%s%s
resource "%[3]s" "scoped" {
  schema_id     = mso_esg.test.schema_id
  template_name = mso_esg.test.template_name
  anp_name      = mso_esg.test.anp_name
  esg_name      = mso_esg.test.name

  %[4]s = {
    name          = %[5]s.%[6]s
    schema_id     = %[7]s.schema_id
    template_name = %[7]s.template_name%[8]s
  }
}

data "%[3]s" "scoped" {
  schema_id     = %[3]s.scoped.schema_id
  template_name = %[3]s.scoped.template_name
  anp_name      = %[3]s.scoped.anp_name
  esg_name      = %[3]s.scoped.esg_name
  %[4]s         = %[3]s.scoped.%[4]s
}

data "mso_esg" "scoped" {
  schema_id     = mso_esg.test.schema_id
  template_name = mso_esg.test.template_name
  anp_name      = mso_esg.test.anp_name
  name          = mso_esg.test.name
  depends_on    = [%[3]s.scoped]
}
`, testAccMSOESGCreateConfig(name, siteName), testAccMSOESGEPGSameNameTargetsConfig(name, fixture),
		fixture.resourceType, fixture.reference, target, fixture.targetName(), schemaScope, anpField)
}

func testAccMSOESGEPGSameNameTargetsConfig(name string, fixture esgEPGSelectorAcceptanceFixture) string {
	if fixture.reference == "external_epg" {
		return testAccMSOESGExternalEPGSameNameTargetsConfig(name)
	}
	return fmt.Sprintf(`
resource "mso_schema_template_anp" "alternate" {
  schema_id    = mso_schema.esg_test.id
  template     = mso_schema_site.esg_test.template_name
  name         = %[1]q
  display_name = %[1]q
}

resource "mso_schema_template_bd" "target" {
  schema_id              = mso_schema.esg_test.id
  template_name          = mso_schema_site.esg_test.template_name
  name                   = %[2]q
  display_name           = %[2]q
  vrf_name               = mso_schema_template_vrf.esg_test.name
  layer2_unknown_unicast = "proxy"
}

resource "mso_schema_template_anp_epg" "target" {
  schema_id     = mso_schema.esg_test.id
  template_name = mso_schema_site.esg_test.template_name
  anp_name      = mso_schema_template_anp.esg_test.name
  name          = %[3]q
  display_name  = %[3]q
  bd_name       = mso_schema_template_bd.target.name
  vrf_name      = mso_schema_template_vrf.esg_test.name
}

resource "mso_schema_template_anp_epg" "target_alternate" {
  schema_id     = mso_schema.esg_test.id
  template_name = mso_schema_site.esg_test.template_name
  anp_name      = mso_schema_template_anp.alternate.name
  name          = %[3]q
  display_name  = %[3]q
  bd_name       = mso_schema_template_bd.target.name
  vrf_name      = mso_schema_template_vrf.esg_test.name
}
`, name+"_alternate_anp", name+"_bd", name+"_target")
}

func testAccMSOESGExternalEPGSameNameTargetsConfig(name string) string {
	return fmt.Sprintf(`%s
resource "mso_schema_template_l3out" "target" {
  schema_id         = mso_schema_site.esg_test.schema_id
  template_name     = mso_schema_site.esg_test.template_name
  l3out_name        = %[2]q
  display_name      = %[2]q
  vrf_name          = mso_schema_template_vrf.esg_test.name
  vrf_schema_id     = mso_schema_template_vrf.esg_test.schema_id
  vrf_template_name = mso_schema_template_vrf.esg_test.template
}

resource "mso_schema_template_l3out" "target_alternate" {
  schema_id         = mso_schema_site.remote.schema_id
  template_name     = mso_schema_site.remote.template_name
  l3out_name        = %[3]q
  display_name      = %[3]q
  vrf_name          = mso_schema_template_vrf.esg_test.name
  vrf_schema_id     = mso_schema_template_vrf.esg_test.schema_id
  vrf_template_name = mso_schema_template_vrf.esg_test.template
}

resource "mso_schema_template_external_epg" "target" {
  schema_id         = mso_schema_template_l3out.target.schema_id
  template_name     = mso_schema_template_l3out.target.template_name
  external_epg_name = %[4]q
  display_name      = %[4]q
  external_epg_type = "on-premise"
  l3out_name        = mso_schema_template_l3out.target.l3out_name
  vrf_name          = mso_schema_template_vrf.esg_test.name
  vrf_schema_id     = mso_schema_template_vrf.esg_test.schema_id
  vrf_template_name = mso_schema_template_vrf.esg_test.template
}

resource "mso_schema_template_external_epg" "target_alternate" {
  schema_id         = mso_schema_template_l3out.target_alternate.schema_id
  template_name     = mso_schema_template_l3out.target_alternate.template_name
  external_epg_name = %[4]q
  display_name      = %[4]q
  external_epg_type = "on-premise"
  l3out_name        = mso_schema_template_l3out.target_alternate.l3out_name
  vrf_name          = mso_schema_template_vrf.esg_test.name
  vrf_schema_id     = mso_schema_template_vrf.esg_test.schema_id
  vrf_template_name = mso_schema_template_vrf.esg_test.template
}
`, testAccMSOESGRemoteTemplateConfig(name), name+"_local_l3out", name+"_alternate_l3out", name+"_target")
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

func TestAccMSOESGExternalEPGSelectorDuplicate(t *testing.T) {
	testAccMSOESGEPGSelectorDuplicate(t, esgExternalEPGSelectorFixture)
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
