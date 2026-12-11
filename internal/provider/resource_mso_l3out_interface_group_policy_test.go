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

func TestAccMSOL3OutInterfaceGroupPolicyResource(t *testing.T) {
	siteName := testAccSiteName()
	l3outName := testAccResourceName("terraform_l3out_intf")
	var templateID, l3outUUID string
	var deletedL3OutUUID string
	var keyRefs map[string]string
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccProviderPreCheck(t)
			testAccVersionCheck(t, "4.3")
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				PreConfig: func() { fmt.Println("Test: Create L3Out interface group policy") },
				Config:    testAccMSOL3OutInterfaceGroupPolicyCreateConfig(siteName, l3outName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccCaptureResourceIdentifiers("mso_l3out.test", &templateID, &l3outUUID),
					resource.TestCheckResourceAttr(
						"mso_l3out_interface_group_policy.test",
						"name",
						"test_interface_group",
					),
					resource.TestCheckResourceAttr("mso_l3out_interface_group_policy.test", "description", "initial"),
					resource.TestCheckResourceAttr("mso_l3out_interface_group_policy.test", "bfd.enabled", "false"),
					resource.TestCheckResourceAttr(
						"mso_l3out_interface_group_policy.test",
						"bfd_multi_hop.enabled",
						"false",
					),
					resource.TestCheckResourceAttr("mso_l3out_interface_group_policy.test", "ospf.enabled", "false"),
				),
			},
			{
				PreConfig:   func() { fmt.Println("Test: Reject a second interface group policy with the same name") },
				Config:      testAccMSOL3OutInterfaceGroupPolicyDuplicateConfig(siteName, l3outName),
				ExpectError: regexp.MustCompile(`L3Out Interface Group Policy Already Exists`),
			},
			{
				PreConfig: func() { fmt.Println("Test: Create a second independently managed interface group policy") },
				Config:    testAccMSOL3OutInterfaceGroupPolicyTwoGroupsConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(
						"mso_l3out_interface_group_policy.test",
						"name",
						"test_interface_group",
					),
					resource.TestCheckResourceAttr(
						"mso_l3out_interface_group_policy.second",
						"name",
						"test_interface_group_second",
					),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Remove the second interface group without removing the first") },
				Config:    testAccMSOL3OutInterfaceGroupPolicyCreateConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(
						"mso_l3out_interface_group_policy.test", "name", "test_interface_group",
					),
					testAccCheckL3OutInterfaceGroups(
						&templateID, &l3outUUID, map[string]string{"test_interface_group": "initial"},
					),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Enable group BFD and OSPF without authentication") },
				Config:    testAccMSOL3OutInterfaceGroupPolicyEnabledConfig(siteName, l3outName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out_interface_group_policy.test", "bfd.enabled", "true"),
					resource.TestCheckResourceAttr(
						"mso_l3out_interface_group_policy.test",
						"bfd_multi_hop.enabled",
						"true",
					),
					resource.TestCheckResourceAttr("mso_l3out_interface_group_policy.test", "ospf.enabled", "true"),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Enable BFD and OSPF authentication with separate keys") },
				Config:    testAccMSOL3OutInterfaceGroupPolicyAuthenticatedConfig(siteName, l3outName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(
						"mso_l3out_interface_group_policy.test",
						"bfd.authentication_enabled",
						"true",
					),
					resource.TestCheckResourceAttr("mso_l3out_interface_group_policy.test", "bfd.key_id", "20"),
					resource.TestCheckResourceAttr(
						"mso_l3out_interface_group_policy.test",
						"bfd_multi_hop.authentication_enabled",
						"true",
					),
					resource.TestCheckResourceAttr(
						"mso_l3out_interface_group_policy.test",
						"bfd_multi_hop.key_id",
						"30",
					),
					resource.TestCheckResourceAttr(
						"mso_l3out_interface_group_policy.test",
						"ospf.authentication_type",
						"md5",
					),
					resource.TestCheckResourceAttr("mso_l3out_interface_group_policy.test", "ospf.key_id", "10"),
					testAccCheckL3OutInterfaceGroupKeyRefs(&templateID, &l3outUUID),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Change BFD key ID without changing its key") },
				Config:    testAccMSOL3OutInterfaceGroupPolicyBFDKeyIDUpdateConfig(siteName, l3outName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out_interface_group_policy.test", "bfd.key_id", "21"),
					testAccCheckL3OutInterfaceGroupKeyRefs(&templateID, &l3outUUID),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Change multi-hop BFD key ID without changing its key") },
				Config:    testAccMSOL3OutInterfaceGroupPolicyMultiHopKeyIDUpdateConfig(siteName, l3outName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(
						"mso_l3out_interface_group_policy.test",
						"bfd_multi_hop.key_id",
						"31",
					),
					testAccCheckL3OutInterfaceGroupKeyRefs(&templateID, &l3outUUID),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Change OSPF key ID without changing its key") },
				Config:    testAccMSOL3OutInterfaceGroupPolicyOSPFKeyIDUpdateConfig(siteName, l3outName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out_interface_group_policy.test", "ospf.key_id", "11"),
					testAccCheckL3OutInterfaceGroupKeyRefs(&templateID, &l3outUUID),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Change OSPF authentication mode without changing its key") },
				Config:    testAccMSOL3OutInterfaceGroupPolicyOSPFModeUpdateConfig(siteName, l3outName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(
						"mso_l3out_interface_group_policy.test",
						"ospf.authentication_type",
						"simple",
					),
					testAccCheckL3OutInterfaceGroupKeyRefs(&templateID, &l3outUUID),
					testAccCaptureL3OutInterfaceGroupKeyRefs(&templateID, &l3outUUID, &keyRefs),
				),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Import authenticated interface group without recovering its keys")
				},
				ResourceName: "mso_l3out_interface_group_policy.test",
				ImportState:  true,
				ImportStateIdFunc: func(_ *terraform.State) (string, error) {
					return fmt.Sprintf("%s%s%s%s", templateID, "/", l3outUUID, "/test_interface_group"), nil
				},
				ImportStateCheck: func(states []*terraform.InstanceState) error {
					if len(states) != 1 {
						return fmt.Errorf("expected one imported interface group policy, got %d", len(states))
					}
					attributes := states[0].Attributes
					for name, expected := range map[string]string{
						"template_id":                          templateID,
						"l3out_uuid":                           l3outUUID,
						"name":                                 "test_interface_group",
						"bfd.authentication_enabled":           "true",
						"bfd.key_id":                           "21",
						"bfd_multi_hop.authentication_enabled": "true",
						"bfd_multi_hop.key_id":                 "31",
						"ospf.authentication_type":             "simple",
						"ospf.key_id":                          "11",
					} {
						if attributes[name] != expected {
							return fmt.Errorf("imported %s = %q, want %q", name, attributes[name], expected)
						}
					}
					for _, name := range []string{"bfd.key", "bfd_multi_hop.key", "ospf.key"} {
						if value, present := attributes[name]; present {
							return fmt.Errorf("imported %s unexpectedly contains %q", name, value)
						}
					}
					return nil
				},
			},
			{
				PreConfig: func() { fmt.Println("Test: Update description while keeping configured authentication") },
				Config:    testAccMSOL3OutInterfaceGroupPolicyAuthenticatedDescriptionUpdateConfig(siteName, l3outName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(
						"mso_l3out_interface_group_policy.test",
						"description",
						"authentication unchanged",
					),
					testAccCheckL3OutInterfaceGroupKeyRefsUnchanged(&templateID, &l3outUUID, &keyRefs),
				),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Preserve credentials omitted from configured authentication objects")
				},
				Config: testAccMSOL3OutInterfaceGroupPolicyPartialAuthenticationConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out_interface_group_policy.test", "bfd.key", "bfd-secret"),
					resource.TestCheckResourceAttr("mso_l3out_interface_group_policy.test", "bfd.key_id", "21"),
					resource.TestCheckResourceAttr(
						"mso_l3out_interface_group_policy.test",
						"bfd_multi_hop.key",
						"multihop-secret",
					),
					resource.TestCheckResourceAttr("mso_l3out_interface_group_policy.test", "ospf.key", "ospf-secret"),
					testAccCheckL3OutInterfaceGroupKeyRefsUnchanged(&templateID, &l3outUUID, &keyRefs),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Change authentication key IDs while omitting active modes and keys") },
				Config:    testAccMSOL3OutInterfaceGroupPolicyKeyIDsWithoutModesConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out_interface_group_policy.test", "bfd.key_id", "22"),
					resource.TestCheckResourceAttr("mso_l3out_interface_group_policy.test", "bfd_multi_hop.key_id", "32"),
					resource.TestCheckResourceAttr("mso_l3out_interface_group_policy.test", "ospf.key_id", "12"),
					testAccCheckL3OutInterfaceGroupKeyRefsUnchanged(&templateID, &l3outUUID, &keyRefs),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Rotate authentication keys while omitting active modes and key IDs") },
				Config:    testAccMSOL3OutInterfaceGroupPolicyRotateKeysWithoutModesConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out_interface_group_policy.test", "bfd.key", "bfd-mode-omitted"),
					resource.TestCheckResourceAttr("mso_l3out_interface_group_policy.test", "bfd.key_id", "22"),
					resource.TestCheckResourceAttr("mso_l3out_interface_group_policy.test", "ospf.key", "ospf-mode-key"),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Restore explicit authentication before checking whole-object omission") },
				Config:    testAccMSOL3OutInterfaceGroupPolicyAuthenticatedDescriptionUpdateConfig(siteName, l3outName),
				Check:     testAccCaptureL3OutInterfaceGroupKeyRefs(&templateID, &l3outUUID, &keyRefs),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Omit configured protocol objects during an unrelated update")
				},
				Config: testAccMSOL3OutInterfaceGroupPolicyAuthenticatedOmittedConfig(siteName, l3outName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(
						"mso_l3out_interface_group_policy.test",
						"bfd.authentication_enabled",
						"true",
					),
					resource.TestCheckResourceAttr(
						"mso_l3out_interface_group_policy.test",
						"bfd_multi_hop.authentication_enabled",
						"true",
					),
					resource.TestCheckResourceAttr(
						"mso_l3out_interface_group_policy.test",
						"ospf.authentication_type",
						"simple",
					),
					testAccCheckL3OutInterfaceGroupKeyRefsUnchanged(&templateID, &l3outUUID, &keyRefs),
				),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Disable authentication while leaving the group protocols enabled")
				},
				Config: testAccMSOL3OutInterfaceGroupPolicyAuthenticationDisabledConfig(siteName, l3outName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out_interface_group_policy.test", "bfd.enabled", "true"),
					resource.TestCheckResourceAttr(
						"mso_l3out_interface_group_policy.test",
						"bfd.authentication_enabled",
						"false",
					),
					resource.TestCheckNoResourceAttr("mso_l3out_interface_group_policy.test", "bfd.key"),
					resource.TestCheckResourceAttr(
						"mso_l3out_interface_group_policy.test",
						"bfd_multi_hop.authentication_enabled",
						"false",
					),
					resource.TestCheckResourceAttr(
						"mso_l3out_interface_group_policy.test",
						"ospf.authentication_type",
						"none",
					),
					resource.TestCheckNoResourceAttr("mso_l3out_interface_group_policy.test", "ospf.key"),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Disable group protocols with empty objects") },
				Config:    testAccMSOL3OutInterfaceGroupPolicyEmptyConfig(siteName, l3outName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out_interface_group_policy.test", "bfd.enabled", "false"),
					resource.TestCheckResourceAttr(
						"mso_l3out_interface_group_policy.test",
						"bfd_multi_hop.enabled",
						"false",
					),
					resource.TestCheckResourceAttr("mso_l3out_interface_group_policy.test", "ospf.enabled", "false"),
				),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Explicit false is equivalent to empty group protocol objects")
				},
				Config: testAccMSOL3OutInterfaceGroupPolicyDisabledConfig(siteName, l3outName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
			{
				PreConfig: func() { fmt.Println("Test: Omit group protocol objects and update description") },
				Config:    testAccMSOL3OutInterfaceGroupPolicyOmittedConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(
						"mso_l3out_interface_group_policy.test",
						"description",
						"protocols omitted",
					),
					resource.TestCheckResourceAttr("mso_l3out_interface_group_policy.test", "bfd.enabled", "false"),
					resource.TestCheckResourceAttr("mso_l3out_interface_group_policy.test", "ospf.enabled", "false"),
				),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Recreate interface group policy deleted out of band")
					testAccDeleteL3OutInterfaceGroupPolicy(t, templateID, l3outUUID, "test_interface_group")
				},
				Config: testAccMSOL3OutInterfaceGroupPolicyOmittedConfig(siteName, l3outName),
				Check: resource.TestCheckResourceAttr(
					"mso_l3out_interface_group_policy.test",
					"name",
					"test_interface_group",
				),
			},
			{
				PreConfig:    func() { fmt.Println("Test: Import L3Out interface group policy") },
				ResourceName: "mso_l3out_interface_group_policy.test",
				ImportState:  true,
				ImportStateIdFunc: func(state *terraform.State) (string, error) {
					policy, ok := state.RootModule().Resources["mso_l3out_interface_group_policy.test"]
					if !ok {
						return "", fmt.Errorf("interface group policy not found in Terraform state")
					}
					return policy.Primary.Attributes["id"], nil
				},
				ImportStateVerify: true,
			},
			{
				PreConfig:       func() { fmt.Println("Test: Import interface group policy by resource identity") },
				ResourceName:    "mso_l3out_interface_group_policy.test",
				ImportState:     true,
				ImportStateKind: resource.ImportBlockWithResourceIdentity,
				ImportStateCheck: func(states []*terraform.InstanceState) error {
					if len(states) != 1 {
						return fmt.Errorf("expected one imported interface group policy, got %d", len(states))
					}
					attributes := states[0].Attributes
					if attributes["template_id"] != templateID ||
						attributes["l3out_uuid"] != l3outUUID ||
						attributes["name"] != "test_interface_group" {
						return fmt.Errorf(
							"unexpected imported interface group policy identity: %q/%q/%q",
							attributes["template_id"],
							attributes["l3out_uuid"],
							attributes["name"],
						)
					}
					return nil
				},
			},
			{
				PreConfig:     func() { fmt.Println("Test: Reject invalid interface group policy import ID") },
				ResourceName:  "mso_l3out_interface_group_policy.test",
				ImportState:   true,
				ImportStateId: "invalid-import-id",
				ExpectError:   regexp.MustCompile(`The import ID must be in the form <template_id>/<l3out_uuid>/<name>`),
			},
			{
				PreConfig: func() { fmt.Println("Test: Replace interface group policy when its name changes") },
				Config:    testAccMSOL3OutInterfaceGroupPolicyRenamedConfig(siteName, l3outName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(
							"mso_l3out_interface_group_policy.test",
							plancheck.ResourceActionReplace,
						),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(
						"mso_l3out_interface_group_policy.test",
						"name",
						"test_interface_group_renamed",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out_interface_group_policy.test",
						"l3out_uuid",
						"mso_l3out.test",
						"uuid",
					),
				),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Recreate interface group policy after its parent L3Out is deleted out of band")
					deletedL3OutUUID = l3outUUID
					testAccDeleteL3Out(t, templateID, l3outUUID)
				},
				Config: testAccMSOL3OutInterfaceGroupPolicyRenamedConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccCaptureResourceIdentifiers("mso_l3out.test", &templateID, &l3outUUID),
					func(_ *terraform.State) error {
						if l3outUUID == deletedL3OutUUID {
							return fmt.Errorf("recreated L3Out retained deleted UUID %q", deletedL3OutUUID)
						}
						return nil
					},
					resource.TestCheckResourceAttr(
						"mso_l3out_interface_group_policy.test",
						"name",
						"test_interface_group_renamed",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out_interface_group_policy.test",
						"l3out_uuid",
						"mso_l3out.test",
						"uuid",
					),
					testAccCheckL3OutInterfaceGroups(
						&templateID, &l3outUUID,
						map[string]string{"test_interface_group_renamed": "protocols omitted"},
					),
				),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Delete the last standalone interface group and retain its L3Out")
				},
				Config: testAccMSOL3OutInterfaceGroupPolicyBaseConfig(siteName, l3outName),
				Check:  testAccCheckL3OutInterfaceGroups(&templateID, &l3outUUID, map[string]string{}),
			},
		},
	})
}

func TestAccMSOL3OutInterfaceGroupPolicyImportWithoutKeys(t *testing.T) {
	siteName := testAccSiteName()
	l3outName := testAccResourceName("terraform_l3out_intf_import")
	const imported = "mso_l3out_interface_group_policy.imported"
	var templateID, l3outUUID string
	var keyRefs map[string]string
	checkImportedAuthentication := resource.ComposeAggregateTestCheckFunc(
		resource.TestCheckResourceAttr(imported, "bfd.authentication_enabled", "true"),
		resource.TestCheckResourceAttr(imported, "bfd.key_id", "20"),
		resource.TestCheckResourceAttr(imported, "bfd_multi_hop.authentication_enabled", "true"),
		resource.TestCheckResourceAttr(imported, "bfd_multi_hop.key_id", "30"),
		resource.TestCheckResourceAttr(imported, "ospf.authentication_type", "md5"),
		resource.TestCheckResourceAttr(imported, "ospf.key_id", "10"),
		resource.TestCheckNoResourceAttr(imported, "bfd.key"),
		resource.TestCheckNoResourceAttr(imported, "bfd_multi_hop.key"),
		resource.TestCheckNoResourceAttr(imported, "ospf.key"),
		testAccCheckL3OutInterfaceGroupKeyRefsUnchanged(&templateID, &l3outUUID, &keyRefs),
	)
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccProviderPreCheck(t)
			testAccVersionCheck(t, "4.3")
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				PreConfig: func() { fmt.Println("Test: Create an authenticated interface group before import") },
				Config:    testAccMSOL3OutInterfaceGroupPolicyAuthenticatedConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccCaptureResourceIdentifiers("mso_l3out.test", &templateID, &l3outUUID),
					testAccCaptureL3OutInterfaceGroupKeyRefs(&templateID, &l3outUUID, &keyRefs),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Import an authenticated interface group without its keys") },
				Config:    testAccMSOL3OutInterfaceGroupPolicyImportWithoutKeysConfig(siteName, l3outName),
				Check:     checkImportedAuthentication,
			},
			{
				PreConfig: func() { fmt.Println("Test: Update an imported interface group without reentering its keys") },
				Config: testAccMSOL3OutInterfaceGroupPolicyImportedConfig(
					siteName, l3outName, "description after import",
				),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(imported, plancheck.ResourceActionUpdate),
					},
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(imported, "description", "description after import"),
					testAccCheckL3OutInterfaceGroups(
						&templateID, &l3outUUID,
						map[string]string{"test_interface_group": "description after import"},
					),
					checkImportedAuthentication,
				),
			},
		},
	})
}

func testAccMSOL3OutInterfaceGroupPolicyImportWithoutKeysConfig(siteName, l3outName string) string {
	return fmt.Sprintf("%s%s", testAccMSOL3OutInterfaceGroupPolicyImportedConfig(siteName, l3outName, "initial"), `
import {
  to = mso_l3out_interface_group_policy.imported
  id = "${mso_l3out.test.template_id}/${mso_l3out.test.uuid}/test_interface_group"
}
`)
}

func testAccMSOL3OutInterfaceGroupPolicyImportedConfig(siteName, l3outName, description string) string {
	return fmt.Sprintf(`%s
removed {
  from = mso_l3out_interface_group_policy.test
  lifecycle {
    destroy = false
  }
}

resource "mso_l3out_interface_group_policy" "imported" {
  template_id   = mso_l3out.test.template_id
  l3out_uuid    = mso_l3out.test.uuid
  name          = "test_interface_group"
  description   = %q
  bfd           = { enabled = true }
  bfd_multi_hop = { enabled = true }
  ospf          = { enabled = true }
}
`, testAccMSOL3OutInterfaceGroupPolicyBaseConfig(siteName, l3outName), description)
}

func TestAccMSOL3OutInterfaceGroupPolicyFullyConfigured(t *testing.T) {
	siteName := testAccSiteName()
	l3outName := testAccResourceName("terraform_l3out_intf_full")
	var templateID, l3outUUID string
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccProviderPreCheck(t)
			testAccVersionCheck(t, "5.1")
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(t),
		Steps: []resource.TestStep{{
			PreConfig: func() { fmt.Println("Test: Create a fully configured interface group in one apply") },
			Config:    testAccMSOL3OutInterfaceGroupPolicyFullyConfiguredConfig(siteName, l3outName),
			Check: resource.ComposeAggregateTestCheckFunc(
				testAccCaptureResourceIdentifiers("mso_l3out.test", &templateID, &l3outUUID),
				resource.TestCheckResourceAttr(
					"mso_l3out_interface_group_policy.test", "description", "fully configured interface group",
				),
				resource.TestCheckResourceAttrPair(
					"mso_l3out_interface_group_policy.test", "interface_routing_policy_uuid",
					"mso_tenant_policies_l3out_interface_routing_policy.routing", "uuid",
				),
				resource.TestCheckResourceAttrPair(
					"mso_l3out_interface_group_policy.test", "custom_qos_policy_uuid",
					"mso_tenant_policies_custom_qos_policy.qos", "uuid",
				),
				resource.TestCheckResourceAttr("mso_l3out_interface_group_policy.test", "qos_priority", "level6"),
				resource.TestCheckResourceAttr("mso_l3out_interface_group_policy.test", "netflow_monitor_uuids.%", "4"),
				resource.TestCheckResourceAttrPair(
					"mso_l3out_interface_group_policy.test", "netflow_monitor_uuids.ipv4",
					"mso_tenant_policies_netflow_monitor.ipv4", "uuid",
				),
				resource.TestCheckResourceAttrPair(
					"mso_l3out_interface_group_policy.test", "netflow_monitor_uuids.ipv6",
					"mso_tenant_policies_netflow_monitor.ipv6", "uuid",
				),
				resource.TestCheckResourceAttrPair(
					"mso_l3out_interface_group_policy.test", "netflow_monitor_uuids.ce",
					"mso_tenant_policies_netflow_monitor.ce", "uuid",
				),
				resource.TestCheckResourceAttrPair(
					"mso_l3out_interface_group_policy.test", "netflow_monitor_uuids.unspecified",
					"mso_tenant_policies_netflow_monitor.unspecified", "uuid",
				),
				resource.TestCheckResourceAttr("mso_l3out_interface_group_policy.test", "bfd.enabled", "true"),
				resource.TestCheckResourceAttr(
					"mso_l3out_interface_group_policy.test", "bfd.authentication_enabled", "true",
				),
				resource.TestCheckResourceAttr("mso_l3out_interface_group_policy.test", "bfd.key_id", "20"),
				resource.TestCheckResourceAttr("mso_l3out_interface_group_policy.test", "bfd.key", "bfd-secret"),
				resource.TestCheckResourceAttr("mso_l3out_interface_group_policy.test", "bfd_multi_hop.enabled", "true"),
				resource.TestCheckResourceAttr(
					"mso_l3out_interface_group_policy.test", "bfd_multi_hop.authentication_enabled", "true",
				),
				resource.TestCheckResourceAttr("mso_l3out_interface_group_policy.test", "bfd_multi_hop.key_id", "30"),
				resource.TestCheckResourceAttr(
					"mso_l3out_interface_group_policy.test", "bfd_multi_hop.key", "multihop-secret",
				),
				resource.TestCheckResourceAttr("mso_l3out_interface_group_policy.test", "ospf.enabled", "true"),
				resource.TestCheckResourceAttr("mso_l3out_interface_group_policy.test", "ospf.authentication_type", "md5"),
				resource.TestCheckResourceAttr("mso_l3out_interface_group_policy.test", "ospf.key_id", "10"),
				resource.TestCheckResourceAttr("mso_l3out_interface_group_policy.test", "ospf.key", "ospf-secret"),
				testAccCheckL3OutInterfaceGroupKeyRefs(&templateID, &l3outUUID),
			),
		}},
	})
}

func testAccMSOL3OutInterfaceGroupPolicyBaseConfig(siteName, l3outName string) string {
	return fmt.Sprintf("%s%s", testAccMSOL3OutPrerequisites(siteName, l3outName), `
resource "mso_l3out" "test" {
  template_id = mso_template.l3out_test.id
  name        = local.l3out_name
  vrf_uuid    = mso_schema_template_vrf.l3out_test_vrf_1.uuid
  bgp = {
    enabled = true
  }
  ospf = {
    enabled   = true
    area_id   = "0.0.0.7"
    area_type = "regular"
  }
}
`)
}

func testAccMSOL3OutInterfaceGroupPolicyCreateConfig(siteName, l3outName string) string {
	return fmt.Sprintf("%s%s", testAccMSOL3OutInterfaceGroupPolicyBaseConfig(siteName, l3outName), `
resource "mso_l3out_interface_group_policy" "test" {
  template_id = mso_template.l3out_test.id
  l3out_uuid  = mso_l3out.test.uuid
  name        = "test_interface_group"
  description = "initial"
}
`)
}

func testAccMSOL3OutInterfaceGroupPolicyRenamedConfig(siteName, l3outName string) string {
	return fmt.Sprintf("%s%s", testAccMSOL3OutInterfaceGroupPolicyBaseConfig(siteName, l3outName), `
resource "mso_l3out_interface_group_policy" "test" {
  template_id = mso_template.l3out_test.id
  l3out_uuid  = mso_l3out.test.uuid
  name        = "test_interface_group_renamed"
  description = "protocols omitted"
}
`)
}

func testAccMSOL3OutInterfaceGroupPolicyDuplicateConfig(siteName, l3outName string) string {
	return fmt.Sprintf("%s%s", testAccMSOL3OutInterfaceGroupPolicyCreateConfig(siteName, l3outName), `
resource "mso_l3out_interface_group_policy" "duplicate" {
  template_id = mso_template.l3out_test.id
  l3out_uuid  = mso_l3out.test.uuid
  name        = "test_interface_group"
  depends_on  = [mso_l3out_interface_group_policy.test]
}
`)
}

func testAccMSOL3OutInterfaceGroupPolicyTwoGroupsConfig(siteName, l3outName string) string {
	return fmt.Sprintf("%s%s", testAccMSOL3OutInterfaceGroupPolicyCreateConfig(siteName, l3outName), `
resource "mso_l3out_interface_group_policy" "second" {
  template_id = mso_template.l3out_test.id
  l3out_uuid  = mso_l3out.test.uuid
  name        = "test_interface_group_second"
  description = "second"
  depends_on  = [mso_l3out_interface_group_policy.test]
}
`)
}

func testAccDeleteL3OutInterfaceGroupPolicy(t *testing.T, templateID, l3outUUID, name string) {
	t.Helper()
	template, err := ndoapi.GetTemplate(testAccAPIClient(), templateID)
	if err != nil {
		t.Fatal(err)
	}
	policyPath := models.NewL3OutPath(l3outUUID, "").WithSteps(ndoapi.PathStep{
		Field:    "interfaceGroups",
		Selector: &ndoapi.ObjectSelector{Keys: []ndoapi.ObjectIdentifier{{Field: "name", Value: name}}},
	})
	resolved, err := template.FindRequired(policyPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := testAccAPIClient().PatchbyID(
		ndoapi.TemplateEndpoint(templateID),
		ndoapi.NewRemovePatchPayload(resolved.PatchPath()),
	); err != nil {
		t.Fatal(err)
	}
}

func testAccCheckL3OutInterfaceGroupKeyRefs(templateID, l3outUUID *string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		_, err := testAccReadL3OutInterfaceGroupKeyRefs(*templateID, *l3outUUID)
		return err
	}
}

func testAccCaptureL3OutInterfaceGroupKeyRefs(templateID, l3outUUID *string, captured *map[string]string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		refs, err := testAccReadL3OutInterfaceGroupKeyRefs(*templateID, *l3outUUID)
		if err != nil {
			return err
		}
		*captured = refs
		return nil
	}
}

func testAccCheckL3OutInterfaceGroupKeyRefsUnchanged(templateID, l3outUUID *string, expected *map[string]string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		if *expected == nil {
			return fmt.Errorf("authentication key references were not captured")
		}
		actual, err := testAccReadL3OutInterfaceGroupKeyRefs(*templateID, *l3outUUID)
		if err != nil {
			return err
		}
		if !maps.Equal(actual, *expected) {
			return fmt.Errorf(
				"authentication key references changed during unrelated update: got %v, want %v",
				actual,
				*expected,
			)
		}
		return nil
	}
}

func testAccReadL3OutInterfaceGroupKeyRefs(templateID, l3outUUID string) (map[string]string, error) {
	template, err := ndoapi.GetTemplate(testAccAPIClient(), templateID)
	if err != nil {
		return nil, err
	}
	policyPath := models.NewL3OutPath(l3outUUID, "").WithSteps(ndoapi.PathStep{
		Field: "interfaceGroups",
		Selector: &ndoapi.ObjectSelector{
			Keys: []ndoapi.ObjectIdentifier{{Field: "name", Value: "test_interface_group"}},
		},
	})
	policy, err := template.FindRequired(policyPath)
	if err != nil {
		return nil, err
	}
	refs := make(map[string]string, 3)
	for _, field := range []string{"bfd", "bfdMultiHop", "ospf"} {
		protocol, _, err := ndoapi.MapField(policy.Object, field, ndoapi.RequiredField)
		if err != nil {
			return nil, fmt.Errorf("NDO %s: %w", field, err)
		}
		key, _, err := ndoapi.MapField(protocol, "key", ndoapi.RequiredField)
		if err != nil {
			return nil, fmt.Errorf("NDO %s.key: %w", field, err)
		}
		ref, _, err := ndoapi.StringField(key, "ref", ndoapi.RequiredNonEmptyField)
		if err != nil {
			return nil, fmt.Errorf("NDO %s.key: %w", field, err)
		}
		refs[field] = ref
	}
	return refs, nil
}

func testAccMSOL3OutInterfaceGroupPolicyEnabledConfig(siteName, l3outName string) string {
	return fmt.Sprintf("%s%s", testAccMSOL3OutInterfaceGroupPolicyBaseConfig(siteName, l3outName), `
resource "mso_l3out_interface_group_policy" "test" {
  template_id = mso_template.l3out_test.id
  l3out_uuid  = mso_l3out.test.uuid
  name        = "test_interface_group"
  description = "initial"
  bfd = {
    enabled = true
  }
  bfd_multi_hop = {
    enabled = true
  }
  ospf = {
    enabled = true
  }
}
`)
}

func testAccMSOL3OutInterfaceGroupPolicyAuthenticatedConfig(siteName, l3outName string) string {
	return testAccMSOL3OutInterfaceGroupPolicyAuthenticationConfig(siteName, l3outName, 20, 30, 10, "md5")
}

func testAccMSOL3OutInterfaceGroupPolicyBFDKeyIDUpdateConfig(siteName, l3outName string) string {
	return testAccMSOL3OutInterfaceGroupPolicyAuthenticationConfig(siteName, l3outName, 21, 30, 10, "md5")
}

func testAccMSOL3OutInterfaceGroupPolicyMultiHopKeyIDUpdateConfig(siteName, l3outName string) string {
	return testAccMSOL3OutInterfaceGroupPolicyAuthenticationConfig(siteName, l3outName, 21, 31, 10, "md5")
}

func testAccMSOL3OutInterfaceGroupPolicyOSPFKeyIDUpdateConfig(siteName, l3outName string) string {
	return testAccMSOL3OutInterfaceGroupPolicyAuthenticationConfig(siteName, l3outName, 21, 31, 11, "md5")
}

func testAccMSOL3OutInterfaceGroupPolicyOSPFModeUpdateConfig(siteName, l3outName string) string {
	return testAccMSOL3OutInterfaceGroupPolicyAuthenticationConfig(siteName, l3outName, 21, 31, 11, "simple")
}

func testAccMSOL3OutInterfaceGroupPolicyAuthenticationConfig(siteName, l3outName string, bfdKeyID, multiHopKeyID, ospfKeyID int, ospfAuthenticationType string) string {
	return fmt.Sprintf(`%s
resource "mso_l3out_interface_group_policy" "test" {
  template_id = mso_template.l3out_test.id
  l3out_uuid  = mso_l3out.test.uuid
  name        = "test_interface_group"
  description = "initial"
  bfd = {
    enabled                = true
    authentication_enabled = true
    key_id                 = %d
    key                    = "bfd-secret"
  }
  bfd_multi_hop = {
    enabled                = true
    authentication_enabled = true
    key_id                 = %d
    key                    = "multihop-secret"
  }
  ospf = {
    enabled             = true
    authentication_type = %q
    key_id              = %d
    key                 = "ospf-secret"
  }
}
`, testAccMSOL3OutInterfaceGroupPolicyBaseConfig(siteName, l3outName),
		bfdKeyID, multiHopKeyID, ospfAuthenticationType, ospfKeyID,
	)
}

func testAccMSOL3OutInterfaceGroupPolicyAuthenticatedOmittedConfig(siteName, l3outName string) string {
	return fmt.Sprintf("%s%s", testAccMSOL3OutInterfaceGroupPolicyBaseConfig(siteName, l3outName), `
resource "mso_l3out_interface_group_policy" "test" {
  template_id = mso_template.l3out_test.id
  l3out_uuid  = mso_l3out.test.uuid
  name        = "test_interface_group"
  description = "authentication objects omitted"
}
`)
}

func testAccMSOL3OutInterfaceGroupPolicyAuthenticatedDescriptionUpdateConfig(siteName, l3outName string) string {
	return fmt.Sprintf("%s%s", testAccMSOL3OutInterfaceGroupPolicyBaseConfig(siteName, l3outName), `
resource "mso_l3out_interface_group_policy" "test" {
  template_id = mso_template.l3out_test.id
  l3out_uuid  = mso_l3out.test.uuid
  name        = "test_interface_group"
  description = "authentication unchanged"
  bfd = {
    enabled                = true
    authentication_enabled = true
    key_id                 = 21
    key                    = "bfd-secret"
  }
  bfd_multi_hop = {
    enabled                = true
    authentication_enabled = true
    key_id                 = 31
    key                    = "multihop-secret"
  }
  ospf = {
    enabled             = true
    authentication_type = "simple"
    key_id              = 11
    key                 = "ospf-secret"
  }
}
`)
}

func testAccMSOL3OutInterfaceGroupPolicyAuthenticationDisabledConfig(siteName, l3outName string) string {
	return fmt.Sprintf("%s%s", testAccMSOL3OutInterfaceGroupPolicyBaseConfig(siteName, l3outName), `
resource "mso_l3out_interface_group_policy" "test" {
  template_id = mso_template.l3out_test.id
  l3out_uuid  = mso_l3out.test.uuid
  name        = "test_interface_group"
  description = "authentication objects omitted"
  bfd = {
    enabled                = true
    authentication_enabled = false
  }
  bfd_multi_hop = {
    enabled                = true
    authentication_enabled = false
  }
  ospf = {
    enabled             = true
    authentication_type = "none"
  }
}
`)
}

func testAccMSOL3OutInterfaceGroupPolicyEmptyConfig(siteName, l3outName string) string {
	return fmt.Sprintf("%s%s", testAccMSOL3OutInterfaceGroupPolicyBaseConfig(siteName, l3outName), `
resource "mso_l3out_interface_group_policy" "test" {
  template_id   = mso_template.l3out_test.id
  l3out_uuid    = mso_l3out.test.uuid
  name          = "test_interface_group"
  description   = "initial"
  bfd           = {}
  bfd_multi_hop = {}
  ospf          = {}
}
`)
}

func testAccMSOL3OutInterfaceGroupPolicyDisabledConfig(siteName, l3outName string) string {
	return fmt.Sprintf("%s%s", testAccMSOL3OutInterfaceGroupPolicyBaseConfig(siteName, l3outName), `
resource "mso_l3out_interface_group_policy" "test" {
  template_id = mso_template.l3out_test.id
  l3out_uuid  = mso_l3out.test.uuid
  name        = "test_interface_group"
  description = "initial"
  bfd = {
    enabled = false
  }
  bfd_multi_hop = {
    enabled = false
  }
  ospf = {
    enabled = false
  }
}
`)
}

func testAccMSOL3OutInterfaceGroupPolicyOmittedConfig(siteName, l3outName string) string {
	return fmt.Sprintf("%s%s", testAccMSOL3OutInterfaceGroupPolicyBaseConfig(siteName, l3outName), `
resource "mso_l3out_interface_group_policy" "test" {
  template_id = mso_template.l3out_test.id
  l3out_uuid  = mso_l3out.test.uuid
  name        = "test_interface_group"
  description = "protocols omitted"
}
`)
}

func TestAccMSOL3OutInterfaceGroupPolicyInvalid(t *testing.T) {
	siteName := testAccSiteName()
	l3outName := testAccResourceName("terraform_l3out_intf_invalid")
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccProviderPreCheck(t)
			testAccVersionCheck(t, "4.3")
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				PreConfig:   func() { fmt.Println("Test: Reject an empty standalone interface group name") },
				Config:      testAccMSOL3OutInterfaceGroupPolicyEmptyNameConfig(),
				ExpectError: regexp.MustCompile("Invalid Attribute Value Length"),
				PlanOnly:    true,
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Reject BFD credentials when authentication is explicitly disabled")
				},
				Config:   testAccMSOL3OutInterfaceGroupPolicyBFDAuthenticationDisabledWithKeyConfig(),
				PlanOnly: true,
				ExpectError: regexp.MustCompile(
					`bfd\.key,\s+bfd\.key_id\s+may\s+be\s+set\s+only\s+when\s+bfd\.authentication_enabled\s+is\s+one\s+of\s+true`,
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Reject OSPF credentials with authentication mode none") },
				Config:    testAccMSOL3OutInterfaceGroupPolicyOSPFInactiveAuthenticationWithKeyIDConfig(),
				PlanOnly:  true,
				ExpectError: regexp.MustCompile(
					`ospf\.key,\s+ospf\.key_id\s+may\s+be\s+set\s+only\s+when\s+ospf\.authentication_type\s+is\s+one\s+of\s+"simple",\s+"md5"`,
				),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Reject interface authentication settings when BFD is disabled")
				},
				Config:   testAccMSOL3OutInterfaceGroupPolicyBFDDisabledWithAuthenticationConfig(),
				PlanOnly: true,
				ExpectError: regexp.MustCompile(
					`bfd\.authentication_enabled\s+requires\s+bfd\.enabled\s+=\s+true\.`,
				),
			},
			{
				PreConfig:   func() { fmt.Println("Test: Reject an unsupported NetFlow monitor traffic type") },
				Config:      testAccMSOL3OutInterfaceGroupPolicyInvalidNetFlowTypeConfig(),
				ExpectError: regexp.MustCompile(`(?s)Invalid Attribute Value Match.*netflow_monitor_uuids.*"invalid"`),
				PlanOnly:    true,
			},
			{
				PreConfig:   func() { fmt.Println("Test: Reject an empty standalone NetFlow monitor UUID") },
				Config:      testAccMSOL3OutInterfaceGroupPolicyEmptyNetFlowUUIDConfig(),
				ExpectError: regexp.MustCompile(`Invalid Attribute Value Length`),
				PlanOnly:    true,
			},
			{
				PreConfig:   func() { fmt.Println("Test: Reject a null standalone NetFlow monitor UUID") },
				Config:      testAccMSOL3OutInterfaceGroupPolicyNullNetFlowUUIDConfig(),
				ExpectError: regexp.MustCompile(`Null Map Value`),
				PlanOnly:    true,
			},
			{
				PreConfig:   func() { fmt.Println("Test: Reject interface group policy with missing template") },
				Config:      testAccMSOL3OutInterfaceGroupPolicyInvalidTemplateConfig(),
				ExpectError: regexp.MustCompile(`L3Out Template Not Found`),
			},
			{
				PreConfig:   func() { fmt.Println("Test: Reject interface group policy with missing L3Out") },
				Config:      testAccMSOL3OutInterfaceGroupPolicyMissingParentConfig(siteName, l3outName),
				ExpectError: regexp.MustCompile(`L3Out Not Found`),
			},
			{
				PreConfig:   func() { fmt.Println("Test: Reject new bfd credentials without an active authentication mode") },
				Config:      testAccMSOL3OutInterfaceGroupPolicyEffectiveAuthenticationConfig(siteName, l3outName, "bfd"),
				ExpectError: regexp.MustCompile(`bfd.key and bfd.key_id require effective`),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Reject new bfd_multi_hop credentials without an active authentication mode")
				},
				Config:      testAccMSOL3OutInterfaceGroupPolicyEffectiveAuthenticationConfig(siteName, l3outName, "bfd_multi_hop"),
				ExpectError: regexp.MustCompile(`bfd_multi_hop.key and bfd_multi_hop.key_id require effective`),
			},
			{
				PreConfig:   func() { fmt.Println("Test: Reject new ospf credentials without an active authentication mode") },
				Config:      testAccMSOL3OutInterfaceGroupPolicyEffectiveAuthenticationConfig(siteName, l3outName, "ospf"),
				ExpectError: regexp.MustCompile(`ospf.key and ospf.key_id require effective`),
			},
			{
				PreConfig: func() { fmt.Println("Test: Create unauthenticated settings before partial credential validation") },
				Config:    testAccMSOL3OutInterfaceGroupPolicyEnabledConfig(siteName, l3outName),
			},
			{
				PreConfig:   func() { fmt.Println("Test: Reject bfd credentials when the preserved authentication mode is inactive") },
				Config:      testAccMSOL3OutInterfaceGroupPolicyEffectiveAuthenticationConfig(siteName, l3outName, "bfd"),
				ExpectError: regexp.MustCompile(`bfd.key and bfd.key_id require effective`),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Reject bfd_multi_hop credentials when the preserved authentication mode is inactive")
				},
				Config:      testAccMSOL3OutInterfaceGroupPolicyEffectiveAuthenticationConfig(siteName, l3outName, "bfd_multi_hop"),
				ExpectError: regexp.MustCompile(`bfd_multi_hop.key and bfd_multi_hop.key_id require effective`),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Reject ospf credentials when the preserved authentication mode is inactive")
				},
				Config:      testAccMSOL3OutInterfaceGroupPolicyEffectiveAuthenticationConfig(siteName, l3outName, "ospf"),
				ExpectError: regexp.MustCompile(`ospf.key and ospf.key_id require effective`),
			},
		},
	})
}

func testAccMSOL3OutInterfaceGroupPolicyBFDAuthenticationDisabledWithKeyConfig() string {
	return `resource "mso_l3out_interface_group_policy" "test" {
  template_id = "template"
  l3out_uuid  = "l3out"
  name        = "test"
  bfd = {
    enabled                = true
    authentication_enabled = false
    key                    = "secret"
  }
}`
}

func testAccMSOL3OutInterfaceGroupPolicyOSPFInactiveAuthenticationWithKeyIDConfig() string {
	return `resource "mso_l3out_interface_group_policy" "test" {
  template_id = "template"
  l3out_uuid  = "l3out"
  name        = "test"
  ospf = {
    enabled             = true
    authentication_type = "none"
    key_id              = 10
  }
}`
}

func testAccMSOL3OutInterfaceGroupPolicyBFDDisabledWithAuthenticationConfig() string {
	return `resource "mso_l3out_interface_group_policy" "test" {
  template_id = "template"
  l3out_uuid  = "l3out"
  name        = "test"
  bfd = {
    enabled                = false
    authentication_enabled = true
  }
}`
}

func testAccMSOL3OutInterfaceGroupPolicyInvalidNetFlowTypeConfig() string {
	return `resource "mso_l3out_interface_group_policy" "test" {
  template_id = "template"
  l3out_uuid  = "l3out"
  name        = "test"
  netflow_monitor_uuids = {
    invalid = "monitor"
  }
}`
}

func testAccMSOL3OutInterfaceGroupPolicyEmptyNetFlowUUIDConfig() string {
	return `resource "mso_l3out_interface_group_policy" "test" {
  template_id = "template"
  l3out_uuid  = "l3out"
  name        = "test"
  netflow_monitor_uuids = {
    ipv4 = ""
  }
}`
}

func testAccMSOL3OutInterfaceGroupPolicyNullNetFlowUUIDConfig() string {
	return `resource "mso_l3out_interface_group_policy" "test" {
  template_id = "template"
  l3out_uuid  = "l3out"
  name        = "test"
  netflow_monitor_uuids = {
    ipv4 = null
  }
}`
}

func testAccMSOL3OutInterfaceGroupPolicyEmptyNameConfig() string {
	return `resource "mso_l3out_interface_group_policy" "test" {
  template_id = "template"
  l3out_uuid  = "l3out"
  name        = ""
}`
}

func testAccMSOL3OutInterfaceGroupPolicyInvalidTemplateConfig() string {
	return `
resource "mso_l3out_interface_group_policy" "test" {
  template_id = "00000000-0000-0000-0000-000000000000"
  l3out_uuid  = "00000000-0000-0000-0000-000000000000"
  name        = "test"
}
`
}

func testAccMSOL3OutInterfaceGroupPolicyMissingParentConfig(siteName, l3outName string) string {
	return fmt.Sprintf("%s%s", testAccMSOL3OutInterfaceGroupPolicyBaseConfig(siteName, l3outName), `
resource "mso_l3out_interface_group_policy" "test" {
  template_id = mso_template.l3out_test.id
  l3out_uuid  = "00000000-0000-0000-0000-000000000000"
  name        = "test"
  depends_on  = [mso_l3out.test]
}
`)
}

func TestAccMSOL3OutInterfaceGroupPolicyReferences(t *testing.T) {
	siteName := testAccSiteName()
	l3outName := testAccResourceName("terraform_l3out_intf_refs")
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccProviderPreCheck(t)
			testAccVersionCheck(t, "5.1")
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				PreConfig: func() {
					fmt.Println("Test: Configure all four NetFlow monitor types and tenant policy references")
				},
				Config: testAccMSOL3OutInterfaceGroupPolicyAllReferencesConfig(siteName, l3outName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair(
						"mso_l3out_interface_group_policy.test",
						"interface_routing_policy_uuid",
						"mso_tenant_policies_l3out_interface_routing_policy.routing",
						"uuid",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out_interface_group_policy.test",
						"custom_qos_policy_uuid",
						"mso_tenant_policies_custom_qos_policy.qos",
						"uuid",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out_interface_group_policy.test",
						"netflow_monitor_uuids.ipv4",
						"mso_tenant_policies_netflow_monitor.ipv4",
						"uuid",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out_interface_group_policy.test",
						"netflow_monitor_uuids.ipv6",
						"mso_tenant_policies_netflow_monitor.ipv6",
						"uuid",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out_interface_group_policy.test",
						"netflow_monitor_uuids.ce",
						"mso_tenant_policies_netflow_monitor.ce",
						"uuid",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out_interface_group_policy.test",
						"netflow_monitor_uuids.unspecified",
						"mso_tenant_policies_netflow_monitor.unspecified",
						"uuid",
					),
					resource.TestCheckResourceAttr("mso_l3out_interface_group_policy.test", "qos_priority", "level6"),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Replace interface routing and custom QoS policy UUIDs") },
				Config:    testAccMSOL3OutInterfaceGroupPolicyReplacementReferencesConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair(
						"mso_l3out_interface_group_policy.test",
						"interface_routing_policy_uuid",
						"mso_tenant_policies_l3out_interface_routing_policy.routing_alt",
						"uuid",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out_interface_group_policy.test",
						"custom_qos_policy_uuid",
						"mso_tenant_policies_custom_qos_policy.qos_alt",
						"uuid",
					),
					resource.TestCheckResourceAttr(
						"mso_l3out_interface_group_policy.test",
						"netflow_monitor_uuids.%",
						"4",
					),
				),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Clear one policy reference while retaining omitted QoS and NetFlow settings")
				},
				Config: testAccMSOL3OutInterfaceGroupPolicyPartialClearReferenceConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(
						"mso_l3out_interface_group_policy.test",
						"interface_routing_policy_uuid",
						"",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out_interface_group_policy.test",
						"custom_qos_policy_uuid",
						"mso_tenant_policies_custom_qos_policy.qos_alt",
						"uuid",
					),
					resource.TestCheckResourceAttr(
						"mso_l3out_interface_group_policy.test",
						"netflow_monitor_uuids.%",
						"4",
					),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Replace the NetFlow map with two references") },
				Config:    testAccMSOL3OutInterfaceGroupPolicyTwoReferencesConfig(siteName, l3outName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(
						"mso_l3out_interface_group_policy.test",
						"netflow_monitor_uuids.%",
						"2",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out_interface_group_policy.test",
						"netflow_monitor_uuids.ipv4",
						"mso_tenant_policies_netflow_monitor.ipv4",
						"uuid",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out_interface_group_policy.test",
						"netflow_monitor_uuids.ce",
						"mso_tenant_policies_netflow_monitor.ce",
						"uuid",
					),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Clear NetFlow and tenant policy references") },
				Config:    testAccMSOL3OutInterfaceGroupPolicyClearReferencesConfig(siteName, l3outName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(
						"mso_l3out_interface_group_policy.test",
						"netflow_monitor_uuids.%",
						"0",
					),
					resource.TestCheckResourceAttr(
						"mso_l3out_interface_group_policy.test",
						"interface_routing_policy_uuid",
						"",
					),
					resource.TestCheckResourceAttr(
						"mso_l3out_interface_group_policy.test",
						"custom_qos_policy_uuid",
						"",
					),
					resource.TestCheckResourceAttr(
						"mso_l3out_interface_group_policy.test",
						"qos_priority",
						"unspecified",
					),
				),
			},
		},
	})
}

func testAccMSOL3OutInterfaceGroupPolicyReferencePrerequisites(siteName, l3outName string) string {
	return fmt.Sprintf(`%s%s
resource "mso_l3out" "test" {
  template_id = mso_template.l3out_test.id
  name        = local.l3out_name
  vrf_uuid    = mso_schema_template_vrf.l3out_test_vrf_1.uuid
  bgp = {
    enabled = true
  }
  ospf = {
    enabled   = true
    area_id   = "0.0.0.7"
    area_type = "regular"
  }
  # Keep policy teardown ordered when later steps omit preserved UUID references.
  depends_on = [
    mso_tenant_policies_l3out_interface_routing_policy.routing,
    mso_tenant_policies_l3out_interface_routing_policy.routing_alt,
    mso_tenant_policies_custom_qos_policy.qos,
    mso_tenant_policies_custom_qos_policy.qos_alt,
    mso_tenant_policies_netflow_monitor.ipv4,
    mso_tenant_policies_netflow_monitor.ipv6,
    mso_tenant_policies_netflow_monitor.ce,
    mso_tenant_policies_netflow_monitor.unspecified,
  ]
}
`, testAccMSOL3OutPrerequisites(siteName, l3outName), testAccMSOL3OutInterfaceGroupPolicyTenantReferencesConfig())
}

func testAccMSOL3OutInterfaceGroupPolicyTenantReferencesConfig() string {
	return `
resource "mso_template" "tenant_policy" {
  template_name = "${local.l3out_name}_tenant_policy"
  template_type = "tenant"
  tenant_id     = mso_tenant.l3out_test.id
  sites         = [data.mso_site.l3out_test.id]
}

resource "mso_tenant_policies_custom_qos_policy" "qos" {
  template_id = mso_template.tenant_policy.id
  name        = "${local.l3out_name}_qos"
}

resource "mso_tenant_policies_l3out_interface_routing_policy" "routing" {
  template_id = mso_template.tenant_policy.id
  name        = "${local.l3out_name}_routing"
  depends_on  = [mso_tenant_policies_custom_qos_policy.qos]

  bfd_settings {
    admin_state = "enabled"
  }
}

resource "mso_tenant_policies_l3out_interface_routing_policy" "routing_alt" {
  template_id = mso_template.tenant_policy.id
  name = "interface_routing_alt"
  # Prevent concurrent routing-policy deletes from using stale NDO array indexes.
  depends_on = [mso_tenant_policies_l3out_interface_routing_policy.routing]
  bfd_settings {
    admin_state = "enabled"
  }
}

resource "mso_tenant_policies_custom_qos_policy" "qos_alt" {
  template_id = mso_template.tenant_policy.id
  name = "custom_qos_alt"
  # Prevent concurrent QoS-policy deletes from using stale NDO array indexes.
  depends_on = [mso_tenant_policies_custom_qos_policy.qos]
}

resource "mso_tenant_policies_netflow_exporter" "exporter" {
  template_id = mso_template.tenant_policy.id
  name        = "${local.l3out_name}_exporter"
  depends_on  = [mso_tenant_policies_l3out_interface_routing_policy.routing]
}

resource "mso_tenant_policies_netflow_record" "record" {
  template_id = mso_template.tenant_policy.id
  name        = "${local.l3out_name}_record"
  depends_on  = [mso_tenant_policies_netflow_exporter.exporter]
}

resource "mso_tenant_policies_netflow_monitor" "ipv4" {
  template_id            = mso_template.tenant_policy.id
  name                   = "${local.l3out_name}_ipv4"
  netflow_record_uuid    = mso_tenant_policies_netflow_record.record.uuid
  netflow_exporter_uuids = [mso_tenant_policies_netflow_exporter.exporter.uuid]
}

resource "mso_tenant_policies_netflow_monitor" "ipv6" {
  template_id            = mso_template.tenant_policy.id
  name                   = "${local.l3out_name}_ipv6"
  netflow_record_uuid    = mso_tenant_policies_netflow_record.record.uuid
  netflow_exporter_uuids = [mso_tenant_policies_netflow_exporter.exporter.uuid]
  depends_on             = [mso_tenant_policies_netflow_monitor.ipv4]
}

resource "mso_tenant_policies_netflow_monitor" "ce" {
  template_id            = mso_template.tenant_policy.id
  name                   = "${local.l3out_name}_ce"
  netflow_record_uuid    = mso_tenant_policies_netflow_record.record.uuid
  netflow_exporter_uuids = [mso_tenant_policies_netflow_exporter.exporter.uuid]
  depends_on             = [mso_tenant_policies_netflow_monitor.ipv6]
}

resource "mso_tenant_policies_netflow_monitor" "unspecified" {
  template_id            = mso_template.tenant_policy.id
  name                   = "${local.l3out_name}_unspecified"
  netflow_record_uuid    = mso_tenant_policies_netflow_record.record.uuid
  netflow_exporter_uuids = [mso_tenant_policies_netflow_exporter.exporter.uuid]
  depends_on             = [mso_tenant_policies_netflow_monitor.ce]
}
`
}

func testAccMSOL3OutInterfaceGroupPolicyAllReferencesConfig(siteName, l3outName string) string {
	return testAccMSOL3OutInterfaceGroupPolicyReferencesConfig(
		siteName, l3outName,
		"mso_tenant_policies_l3out_interface_routing_policy.routing.uuid",
		"mso_tenant_policies_custom_qos_policy.qos.uuid",
	)
}

func testAccMSOL3OutInterfaceGroupPolicyReplacementReferencesConfig(siteName, l3outName string) string {
	return testAccMSOL3OutInterfaceGroupPolicyReferencesConfig(
		siteName, l3outName,
		"mso_tenant_policies_l3out_interface_routing_policy.routing_alt.uuid",
		"mso_tenant_policies_custom_qos_policy.qos_alt.uuid",
	)
}

func testAccMSOL3OutInterfaceGroupPolicyReferencesConfig(siteName, l3outName, routingPolicy, qosPolicy string) string {
	return fmt.Sprintf(`%s
resource "mso_l3out_interface_group_policy" "test" {
  template_id                   = mso_template.l3out_test.id
  l3out_uuid                    = mso_l3out.test.uuid
  name                          = "test_interface_group"
  interface_routing_policy_uuid = %s
  custom_qos_policy_uuid        = %s
  qos_priority                  = "level6"
  netflow_monitor_uuids = {
    ipv4        = mso_tenant_policies_netflow_monitor.ipv4.uuid
    ipv6        = mso_tenant_policies_netflow_monitor.ipv6.uuid
    ce          = mso_tenant_policies_netflow_monitor.ce.uuid
    unspecified = mso_tenant_policies_netflow_monitor.unspecified.uuid
  }
}

`, testAccMSOL3OutInterfaceGroupPolicyReferencePrerequisites(siteName, l3outName), routingPolicy, qosPolicy)
}

func testAccMSOL3OutInterfaceGroupPolicyFullyConfiguredConfig(siteName, l3outName string) string {
	return fmt.Sprintf(`%s
resource "mso_l3out_interface_group_policy" "test" {
  template_id                   = mso_template.l3out_test.id
  l3out_uuid                    = mso_l3out.test.uuid
  name                          = "test_interface_group"
  description                   = "fully configured interface group"
  interface_routing_policy_uuid = mso_tenant_policies_l3out_interface_routing_policy.routing.uuid
  custom_qos_policy_uuid        = mso_tenant_policies_custom_qos_policy.qos.uuid
  qos_priority                  = "level6"
  netflow_monitor_uuids = {
    ipv4        = mso_tenant_policies_netflow_monitor.ipv4.uuid
    ipv6        = mso_tenant_policies_netflow_monitor.ipv6.uuid
    ce          = mso_tenant_policies_netflow_monitor.ce.uuid
    unspecified = mso_tenant_policies_netflow_monitor.unspecified.uuid
  }
  bfd = {
    enabled                = true
    authentication_enabled = true
    key_id                 = 20
    key                    = "bfd-secret"
  }
  bfd_multi_hop = {
    enabled                = true
    authentication_enabled = true
    key_id                 = 30
    key                    = "multihop-secret"
  }
  ospf = {
    enabled             = true
    authentication_type = "md5"
    key_id              = 10
    key                 = "ospf-secret"
  }
}
`, testAccMSOL3OutInterfaceGroupPolicyReferencePrerequisites(siteName, l3outName))
}

func testAccMSOL3OutInterfaceGroupPolicyTwoReferencesConfig(siteName, l3outName string) string {
	return fmt.Sprintf("%s%s", testAccMSOL3OutInterfaceGroupPolicyReferencePrerequisites(siteName, l3outName), `
resource "mso_l3out_interface_group_policy" "test" {
  template_id                   = mso_template.l3out_test.id
  l3out_uuid                    = mso_l3out.test.uuid
  name                          = "test_interface_group"
  interface_routing_policy_uuid = mso_tenant_policies_l3out_interface_routing_policy.routing.uuid
  custom_qos_policy_uuid        = mso_tenant_policies_custom_qos_policy.qos.uuid
  qos_priority                  = "level6"
  netflow_monitor_uuids = {
    ipv4 = mso_tenant_policies_netflow_monitor.ipv4.uuid
    ce   = mso_tenant_policies_netflow_monitor.ce.uuid
  }
}
`)
}

func testAccMSOL3OutInterfaceGroupPolicyClearReferencesConfig(siteName, l3outName string) string {
	return fmt.Sprintf("%s%s", testAccMSOL3OutInterfaceGroupPolicyReferencePrerequisites(siteName, l3outName), `
resource "mso_l3out_interface_group_policy" "test" {
  template_id                   = mso_template.l3out_test.id
  l3out_uuid                    = mso_l3out.test.uuid
  name                          = "test_interface_group"
  interface_routing_policy_uuid = ""
  custom_qos_policy_uuid        = ""
  qos_priority                  = "unspecified"
  netflow_monitor_uuids         = {}
}
`)
}

func TestAccMSOL3OutInterfaceGroupPolicyOwnership(t *testing.T) {
	siteName := testAccSiteName()
	l3outName := testAccResourceName("terraform_l3out_intf_ownership")
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccProviderPreCheck(t)
			testAccVersionCheck(t, "4.3")
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				PreConfig: func() {
					fmt.Println("Test: Manage a standalone group while the L3Out map is omitted")
				},
				Config: testAccMSOL3OutInterfaceGroupPolicyCreateConfig(siteName, l3outName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.TestCheckResourceAttr(
					"mso_l3out_interface_group_policy.test",
					"name",
					"test_interface_group",
				),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Update the L3Out without managing its interface groups")
				},
				Config: testAccMSOL3OutInterfaceGroupPolicyOmittedParentUpdateConfig(siteName, l3outName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out.test", "description", "parent updated"),
					resource.TestCheckResourceAttr("mso_l3out.test", "interface_groups.%", "1"),
					resource.TestCheckResourceAttr(
						"mso_l3out.test",
						"interface_groups.test_interface_group.description",
						"initial",
					),
				),
			},
		},
	})
}

func testAccMSOL3OutInterfaceGroupPolicyOmittedParentUpdateConfig(siteName, l3outName string) string {
	return fmt.Sprintf("%s%s", testAccMSOL3OutPrerequisites(siteName, l3outName), `
resource "mso_l3out" "test" {
  template_id = mso_template.l3out_test.id
  name        = local.l3out_name
  description = "parent updated"
  vrf_uuid    = mso_schema_template_vrf.l3out_test_vrf_1.uuid
  bgp = {
    enabled = true
  }
  ospf = {
    enabled   = true
    area_id   = "0.0.0.7"
    area_type = "regular"
  }
}

resource "mso_l3out_interface_group_policy" "test" {
  template_id = mso_template.l3out_test.id
  l3out_uuid  = mso_l3out.test.uuid
  name        = "test_interface_group"
  description = "initial"
}
`)
}

func TestAccMSOL3OutInterfaceGroupPolicyOwnershipConflict(t *testing.T) {
	siteName := testAccSiteName()
	l3outName := testAccResourceName("terraform_l3out_intf_conflict")
	var templateID, l3outUUID string
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccProviderPreCheck(t)
			testAccVersionCheck(t, "4.3")
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				PreConfig: func() { fmt.Println("Test: Configure one interface group on the L3Out") },
				Config:    testAccMSOL3OutInterfaceGroupPolicyOwnershipParentConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccCaptureResourceIdentifiers("mso_l3out.test", &templateID, &l3outUUID),
					resource.TestCheckResourceAttr("mso_l3out.test", "interface_groups.%", "1"),
					testAccCheckL3OutInterfaceGroups(
						&templateID,
						&l3outUUID,
						map[string]string{"parent": "parent group"},
					),
				),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Expect a parent plan diff when a child adds a group to a managed map")
				},
				Config:             testAccMSOL3OutInterfaceGroupPolicyOwnershipConflictConfig(siteName, l3outName),
				ExpectNonEmptyPlan: true,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("mso_l3out.test", plancheck.ResourceActionUpdate),
						plancheck.ExpectKnownValue(
							"mso_l3out.test",
							tfjsonpath.New("interface_groups"),
							knownvalue.MapExact(map[string]knownvalue.Check{
								"parent": knownvalue.ObjectPartial(map[string]knownvalue.Check{
									"description": knownvalue.StringExact("parent group"),
								}),
							}),
						),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out_interface_group_policy.child", "name", "child"),
					resource.TestCheckResourceAttr(
						"mso_l3out.test",
						"interface_groups.parent.description",
						"parent group",
					),
					testAccCheckL3OutInterfaceGroups(&templateID, &l3outUUID, map[string]string{
						"parent": "parent group",
						"child":  "standalone group",
					}),
				),
			},
		},
	})
}

func testAccMSOL3OutInterfaceGroupPolicyOwnershipConflictConfig(siteName, l3outName string) string {
	return fmt.Sprintf("%s%s", testAccMSOL3OutInterfaceGroupPolicyOwnershipParentConfig(siteName, l3outName), `
resource "mso_l3out_interface_group_policy" "child" {
  template_id = mso_template.l3out_test.id
  l3out_uuid  = mso_l3out.test.uuid
  name        = "child"
  description = "standalone group"
}
`)
}

func testAccMSOL3OutInterfaceGroupPolicyOwnershipParentConfig(siteName, l3outName string) string {
	return fmt.Sprintf("%s%s", testAccMSOL3OutPrerequisites(siteName, l3outName), `
resource "mso_l3out" "test" {
  template_id = mso_template.l3out_test.id
  name        = local.l3out_name
  vrf_uuid    = mso_schema_template_vrf.l3out_test_vrf_1.uuid
  interface_groups = {
    parent = {
      description = "parent group"
    }
  }
}
`)
}

func testAccCheckL3OutInterfaceGroups(templateID, l3outUUID *string, expected map[string]string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		template, err := ndoapi.GetTemplate(testAccAPIClient(), *templateID)
		if err != nil {
			return err
		}
		l3out, err := template.FindRequired(models.NewL3OutPath(*l3outUUID, ""))
		if err != nil {
			return err
		}
		groups, _, err := ndoapi.ListField(l3out.Object, "interfaceGroups", ndoapi.OptionalField)
		if err != nil {
			return err
		}
		if len(groups) != len(expected) {
			return fmt.Errorf(
				"unexpected number of remote interface groups: got %d, want %d",
				len(groups),
				len(expected),
			)
		}
		actual := make(map[string]string, len(groups))
		for index, item := range groups {
			group, ok := item.(map[string]any)
			if !ok {
				return fmt.Errorf("NDO interfaceGroups[%d] has unexpected type %T", index, item)
			}
			name, _, err := ndoapi.StringField(group, "name", ndoapi.RequiredNonEmptyField)
			if err != nil {
				return fmt.Errorf("NDO interfaceGroups[%d]: %w", index, err)
			}
			description, _, err := ndoapi.StringField(group, "description", ndoapi.OptionalField)
			if err != nil {
				return fmt.Errorf("NDO interfaceGroups[%d]: %w", index, err)
			}
			actual[name] = description
		}
		if !maps.Equal(actual, expected) {
			return fmt.Errorf("unexpected remote interface groups: got %v, want %v", actual, expected)
		}
		return nil
	}
}

func testAccMSOL3OutInterfaceGroupPolicyPartialAuthenticationConfig(siteName, l3outName string) string {
	return fmt.Sprintf(`%s
resource "mso_l3out_interface_group_policy" "test" {
  template_id = mso_template.l3out_test.id
  l3out_uuid  = mso_l3out.test.uuid
  name        = "test_interface_group"
  description = "authentication unchanged"
  bfd = {
    enabled                = true
    authentication_enabled = true
  }
  bfd_multi_hop = {
    enabled                = true
    authentication_enabled = true
  }
  ospf = {
    enabled             = true
    authentication_type = "simple"
  }
}
`, testAccMSOL3OutInterfaceGroupPolicyBaseConfig(siteName, l3outName))
}

func testAccMSOL3OutInterfaceGroupPolicyPartialClearReferenceConfig(siteName, l3outName string) string {
	return fmt.Sprintf(`%s
 resource "mso_l3out_interface_group_policy" "test" {
  template_id = mso_template.l3out_test.id
  l3out_uuid = mso_l3out.test.uuid
  name = "test_interface_group"
  interface_routing_policy_uuid = ""
 }
 `, testAccMSOL3OutInterfaceGroupPolicyReferencePrerequisites(siteName, l3outName))
}

func TestAccMSOL3OutInterfaceGroupPolicyAuthenticationRotation(t *testing.T) {
	siteName := testAccSiteName()
	l3outName := testAccResourceName("terraform_l3out_intf_rotate")
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccProviderPreCheck(t)
			testAccVersionCheck(t, "4.3")
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				PreConfig: func() {
					fmt.Println("Test: Create a standalone interface group with all authentication configured")
				},
				Config: testAccMSOL3OutInterfaceGroupPolicyAuthenticatedConfig(siteName, l3outName),
				Check: resource.TestCheckResourceAttr(
					"mso_l3out_interface_group_policy.test",
					"bfd.key",
					"bfd-secret",
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Rotate BFD and OSPF authentication keys") },
				Config:    testAccMSOL3OutInterfaceGroupPolicyRotatedAuthenticationConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out_interface_group_policy.test", "bfd.key", "bfd-rotated"),
					resource.TestCheckResourceAttr(
						"mso_l3out_interface_group_policy.test",
						"bfd_multi_hop.key",
						"multihop-rotated",
					),
					resource.TestCheckResourceAttr("mso_l3out_interface_group_policy.test", "ospf.key", "ospf-rotated"),
				),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Preserve rotated keys when authentication objects omit credentials")
				},
				Config: testAccMSOL3OutInterfaceGroupPolicyOmittedRotatedCredentialsConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out_interface_group_policy.test", "bfd.key", "bfd-rotated"),
					resource.TestCheckResourceAttr(
						"mso_l3out_interface_group_policy.test",
						"bfd_multi_hop.key",
						"multihop-rotated",
					),
					resource.TestCheckResourceAttr("mso_l3out_interface_group_policy.test", "ospf.key", "ospf-rotated"),
				),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Resolve a complete multi-hop BFD authentication object from a computed expression")
				},
				Config: testAccMSOL3OutInterfaceGroupPolicyComputedBFDConfig(siteName, l3outName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(
						"mso_l3out_interface_group_policy.test", "bfd_multi_hop.enabled", "true",
					),
					resource.TestCheckResourceAttr(
						"mso_l3out_interface_group_policy.test", "bfd_multi_hop.authentication_enabled", "true",
					),
					resource.TestCheckResourceAttr(
						"mso_l3out_interface_group_policy.test", "bfd_multi_hop.key_id", "32",
					),
					resource.TestCheckResourceAttrWith(
						"mso_l3out_interface_group_policy.test",
						"bfd_multi_hop.key",
						func(value string) error {
							if value != "computed-bfd" {
								return fmt.Errorf("does not match the computed multi-hop BFD key")
							}
							return nil
						},
					),
				),
			},
		},
	})
}

func testAccMSOL3OutInterfaceGroupPolicyComputedBFDConfig(siteName, l3outName string) string {
	return fmt.Sprintf("%s%s", testAccMSOL3OutInterfaceGroupPolicyBaseConfig(siteName, l3outName), `
resource "terraform_data" "multi_hop_bfd" {
  input = {
    enabled                = true
    authentication_enabled = true
    key_id                 = 32
    key                    = "computed-bfd"
  }
}

resource "mso_l3out_interface_group_policy" "test" {
  template_id   = mso_template.l3out_test.id
  l3out_uuid    = mso_l3out.test.uuid
  name          = "test_interface_group"
  description   = "initial"
  bfd_multi_hop = terraform_data.multi_hop_bfd.output
}
`)
}

const testAccL3OutInterfaceGroupRotatedAuthenticationData = `
resource "terraform_data" "authentication" {
  input = {
    bfd       = "bfd-rotated"
    multi_hop = "multihop-rotated"
    ospf      = "ospf-rotated"
  }
}
`

func testAccMSOL3OutInterfaceGroupPolicyRotatedAuthenticationConfig(siteName, l3outName string) string {
	return fmt.Sprintf(`%s
resource "mso_l3out_interface_group_policy" "test" {
  template_id = mso_template.l3out_test.id
  l3out_uuid  = mso_l3out.test.uuid
  name        = "test_interface_group"
  description = "initial"
  bfd = {
    enabled                = true
    authentication_enabled = true
    key_id                 = 20
    key                    = terraform_data.authentication.output.bfd
  }
  bfd_multi_hop = {
    enabled                = true
    authentication_enabled = true
    key_id                 = 30
    key                    = terraform_data.authentication.output.multi_hop
  }
  ospf = {
    enabled             = true
    authentication_type = "md5"
    key_id              = 10
    key                 = terraform_data.authentication.output.ospf
  }
}
%s`, testAccMSOL3OutInterfaceGroupPolicyBaseConfig(siteName, l3outName), testAccL3OutInterfaceGroupRotatedAuthenticationData)
}

func testAccMSOL3OutInterfaceGroupPolicyOmittedRotatedCredentialsConfig(siteName, l3outName string) string {
	return fmt.Sprintf(`%s
resource "mso_l3out_interface_group_policy" "test" {
  template_id = mso_template.l3out_test.id
  l3out_uuid  = mso_l3out.test.uuid
  name        = "test_interface_group"
  description = "initial"
  bfd = {
    enabled                = true
    authentication_enabled = true
  }
  bfd_multi_hop = {
    enabled                = true
    authentication_enabled = true
  }
  ospf = {
    enabled             = true
    authentication_type = "md5"
  }
}
%s`, testAccMSOL3OutInterfaceGroupPolicyBaseConfig(siteName, l3outName), testAccL3OutInterfaceGroupRotatedAuthenticationData)
}

func testAccMSOL3OutInterfaceGroupPolicyKeyIDsWithoutModesConfig(siteName, l3outName string) string {
	return fmt.Sprintf(`%s
resource "mso_l3out_interface_group_policy" "test" {
  template_id = mso_template.l3out_test.id
  l3out_uuid  = mso_l3out.test.uuid
  name        = "test_interface_group"
  description = "authentication unchanged"
  bfd = {
    enabled = true
    key_id  = 22
  }
  bfd_multi_hop = {
    enabled = true
    key_id  = 32
  }
  ospf = {
    enabled = true
    key_id  = 12
  }
}
`, testAccMSOL3OutInterfaceGroupPolicyBaseConfig(siteName, l3outName))
}

func testAccMSOL3OutInterfaceGroupPolicyRotateKeysWithoutModesConfig(siteName, l3outName string) string {
	return fmt.Sprintf(`%s
resource "mso_l3out_interface_group_policy" "test" {
  template_id = mso_template.l3out_test.id
  l3out_uuid  = mso_l3out.test.uuid
  name        = "test_interface_group"
  description = "authentication unchanged"
  bfd = {
    enabled = true
    key     = "bfd-mode-omitted"
  }
  bfd_multi_hop = {
    enabled = true
    key     = "mh-mode-omitted"
  }
  ospf = {
    enabled = true
    key     = "ospf-mode-key"
  }
}
`, testAccMSOL3OutInterfaceGroupPolicyBaseConfig(siteName, l3outName))
}

func testAccMSOL3OutInterfaceGroupPolicyEffectiveAuthenticationConfig(siteName, l3outName, protocol string) string {
	return fmt.Sprintf(`%s
resource "mso_l3out_interface_group_policy" "test" {
  template_id = mso_template.l3out_test.id
  l3out_uuid = mso_l3out.test.uuid
  name = "test_interface_group"
  %s = {
    enabled = true
    key_id = 21
  }
}
`, testAccMSOL3OutInterfaceGroupPolicyBaseConfig(siteName, l3outName), protocol)
}
