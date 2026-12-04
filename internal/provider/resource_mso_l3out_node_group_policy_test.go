package provider

import (
	"fmt"
	"reflect"
	"regexp"
	"strings"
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

func TestAccMSOL3OutNodeGroupPolicyResource(t *testing.T) {
	siteName := testAccSiteName()
	l3outName := testAccResourceName("terraform_l3out_node")
	var templateID, l3outUUID, keyReference string
	var deletedL3OutUUID string
	var unmanagedPeers []any
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccProviderPreCheck(t)
			testAccVersionCheck(t, "4.3")
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				PreConfig: func() {
					fmt.Println("Test: Create minimal node group and an independently managed sibling")
				},
				Config: testAccMSOL3OutNodeGroupConfig(siteName, l3outName, "edge", "", ""),
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccCaptureResourceIdentifiers("mso_l3out.test", &templateID, &l3outUUID),
					resource.TestCheckResourceAttr("mso_l3out_node_group_policy.test", "name", "edge"),
					resource.TestCheckResourceAttr("mso_l3out_node_group_policy.test", "node_routing_policy_uuid", ""),
					resource.TestCheckResourceAttr("mso_l3out_node_group_policy.test", "target_dscp", "unspecified"),
					resource.TestCheckResourceAttr("mso_l3out_node_group_policy.sibling", "name", "sibling"),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Configure a new BFD object using only enabled true") },
				Config:    testAccMSOL3OutNodeGroupBFDEnabledConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out_node_group_policy.test", "bfd_multi_hop.enabled", "true"),
					resource.TestCheckResourceAttr(
						"mso_l3out_node_group_policy.test", "bfd_multi_hop.authentication_enabled", "false",
					),
				),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Configure node-group settings while preserving an unmanaged BGP peer")
					testAccInjectNodeGroupPeer(t, templateID, l3outUUID, "edge", &unmanagedPeers)
				},
				Config: testAccMSOL3OutNodeGroupConfiguredConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(
						"mso_l3out_node_group_policy.test",
						"description",
						"fully configured node group",
					),
					resource.TestCheckResourceAttr("mso_l3out_node_group_policy.test", "target_dscp", "cs5"),
					resource.TestCheckResourceAttr(
						"mso_l3out_node_group_policy.test",
						"bfd_multi_hop.authentication_enabled",
						"true",
					),
					resource.TestCheckResourceAttr(
						"mso_l3out_node_group_policy.test",
						"bfd_multi_hop.key",
						"node-key-one",
					),
					testAccCheckL3OutNodeGroupKeyReference("mso_l3out_node_group_policy.test", &keyReference, false),
					testAccCheckL3OutNodeGroupPeersUnchanged(&templateID, &l3outUUID, "edge", &unmanagedPeers),
				),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Change BFD key ID while omitting the existing authentication key")
				},
				Config: testAccMSOL3OutNodeGroupKeyIDUpdateConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out_node_group_policy.test", "bfd_multi_hop.key_id", "8"),
					resource.TestCheckResourceAttr(
						"mso_l3out_node_group_policy.test", "bfd_multi_hop.authentication_enabled", "true",
					),
					resource.TestCheckResourceAttr(
						"mso_l3out_node_group_policy.test",
						"bfd_multi_hop.key",
						"node-key-one",
					),
					testAccCheckL3OutNodeGroupKeyReference("mso_l3out_node_group_policy.test", &keyReference, true),
					testAccCheckL3OutNodeGroupPeersUnchanged(&templateID, &l3outUUID, "edge", &unmanagedPeers),
				),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Preserve omitted node-group settings during a description update")
				},
				Config: testAccMSOL3OutNodeGroupDescriptionUpdateConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out_node_group_policy.test", "description", "description only"),
					resource.TestCheckResourceAttrPair(
						"mso_l3out_node_group_policy.test", "node_routing_policy_uuid",
						"mso_tenant_policies_l3out_node_routing_policy.first", "uuid",
					),
					resource.TestCheckResourceAttr("mso_l3out_node_group_policy.test", "target_dscp", "cs5"),
					resource.TestCheckResourceAttr("mso_l3out_node_group_policy.test", "bfd_multi_hop.enabled", "true"),
					resource.TestCheckResourceAttr(
						"mso_l3out_node_group_policy.test", "bfd_multi_hop.authentication_enabled", "true",
					),
					resource.TestCheckResourceAttr("mso_l3out_node_group_policy.test", "bfd_multi_hop.key_id", "8"),
					resource.TestCheckResourceAttr("mso_l3out_node_group_policy.test", "bfd_multi_hop.key", "node-key-one"),
					resource.TestCheckResourceAttr(
						"mso_l3out_node_group_policy.sibling",
						"description",
						"independent sibling",
					),
					testAccCheckL3OutNodeGroupKeyReference("mso_l3out_node_group_policy.test", &keyReference, true),
					testAccCheckL3OutNodeGroupPeersUnchanged(&templateID, &l3outUUID, "edge", &unmanagedPeers),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Rotate the node-group authentication key") },
				Config:    testAccMSOL3OutNodeGroupKeyRotationConfig(siteName, l3outName),
				Check: resource.TestCheckResourceAttr(
					"mso_l3out_node_group_policy.test",
					"bfd_multi_hop.key",
					"node-key-two",
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Rotate a node-group key resolved from a computed expression") },
				Config:    testAccMSOL3OutNodeGroupComputedKeyConfig(siteName, l3outName),
				Check: resource.TestCheckResourceAttr(
					"mso_l3out_node_group_policy.test",
					"bfd_multi_hop.key",
					"computed-node-key",
				),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Resolve a complete node-group BFD object from a computed expression")
				},
				Config: testAccMSOL3OutNodeGroupComputedBFDConfig(siteName, l3outName),
				Check: resource.TestCheckResourceAttr(
					"mso_l3out_node_group_policy.test",
					"bfd_multi_hop.key",
					"computed-obj-key",
				),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Disable node-group authentication while preserving key settings")
				},
				Config: testAccMSOL3OutNodeGroupAuthenticationDisabledConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out_node_group_policy.test", "bfd_multi_hop.enabled", "true"),
					resource.TestCheckResourceAttr(
						"mso_l3out_node_group_policy.test", "bfd_multi_hop.authentication_enabled", "false",
					),
					resource.TestCheckResourceAttr("mso_l3out_node_group_policy.test", "bfd_multi_hop.key_id", "9"),
					resource.TestCheckResourceAttr(
						"mso_l3out_node_group_policy.test", "bfd_multi_hop.key", "computed-obj-key",
					),
				),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Keep key settings configurable while authentication is disabled")
				},
				Config: testAccMSOL3OutNodeGroupDisabledAuthenticationKeyConfig(siteName, l3outName),
				Check:  resource.TestCheckResourceAttr("mso_l3out_node_group_policy.test", "bfd_multi_hop.key_id", "10"),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Enable authentication with the same key configured while disabled")
				},
				Config: testAccMSOL3OutNodeGroupAuthenticationReenabledConfig(siteName, l3outName),
				Check: resource.TestCheckResourceAttr(
					"mso_l3out_node_group_policy.test",
					"bfd_multi_hop.authentication_enabled",
					"true",
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Remove the BFD object with enabled false") },
				Config:    testAccMSOL3OutNodeGroupBFDDisabledConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out_node_group_policy.test", "bfd_multi_hop.enabled", "false"),
					resource.TestCheckNoResourceAttr("mso_l3out_node_group_policy.test", "bfd_multi_hop.key"),
					testAccCheckL3OutNodeGroupFieldAbsent("mso_l3out_node_group_policy.test", "bfdMultiHop"),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Restore the BFD object and replace the routing policy reference") },
				Config:    testAccMSOL3OutNodeGroupRestoredConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair(
						"mso_l3out_node_group_policy.test", "node_routing_policy_uuid",
						"mso_tenant_policies_l3out_node_routing_policy.second", "uuid",
					),
					resource.TestCheckResourceAttr("mso_l3out_node_group_policy.test", "bfd_multi_hop.enabled", "true"),
				),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Clear BFD authentication and the node routing policy association")
				},
				Config: testAccMSOL3OutNodeGroupClearedConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out_node_group_policy.test", "description", ""),
					resource.TestCheckResourceAttr("mso_l3out_node_group_policy.test", "bfd_multi_hop.enabled", "false"),
					resource.TestCheckResourceAttr("mso_l3out_node_group_policy.test", "node_routing_policy_uuid", ""),
					resource.TestCheckNoResourceAttr("mso_l3out_node_group_policy.test", "bfd_multi_hop.key"),
					testAccCheckL3OutNodeGroupFieldAbsent("mso_l3out_node_group_policy.test", "bfdMultiHop"),
				),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Reattach the tenant routing policy and restore authentication")
				},
				Config: testAccMSOL3OutNodeGroupReattachedConfig(siteName, l3outName),
				Check: resource.TestCheckResourceAttrPair(
					"mso_l3out_node_group_policy.test", "node_routing_policy_uuid",
					"mso_tenant_policies_l3out_node_routing_policy.second", "uuid",
				),
			},
			{
				PreConfig:               func() { fmt.Println("Test: Import node group policy by its composite ID") },
				ResourceName:            "mso_l3out_node_group_policy.test",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"bfd_multi_hop.key"},
			},
			{
				PreConfig:       func() { fmt.Println("Test: Import node group policy by managed identity") },
				ResourceName:    "mso_l3out_node_group_policy.test",
				ImportState:     true,
				ImportStateKind: resource.ImportBlockWithResourceIdentity,
				Config:          testAccMSOL3OutNodeGroupIdentityImportConfig(siteName, l3outName),
				ImportStateCheck: func(states []*terraform.InstanceState) error {
					if len(states) != 1 {
						return fmt.Errorf("expected one imported node group policy, got %d", len(states))
					}
					attributes := states[0].Attributes
					if attributes["template_id"] != templateID ||
						attributes["l3out_uuid"] != l3outUUID || attributes["name"] != "edge" {
						return fmt.Errorf(
							"unexpected imported node-group identity: %q/%q/%q",
							attributes["template_id"],
							attributes["l3out_uuid"],
							attributes["name"],
						)
					}
					if attributes["bfd_multi_hop.key"] != "" {
						return fmt.Errorf("import recovered an authentication secret")
					}
					return nil
				},
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Recreate a node group deleted outside Terraform")
					testAccDeleteNodeGroup(t, templateID, l3outUUID, "edge")
				},
				Config: testAccMSOL3OutNodeGroupConfig(siteName, l3outName, "edge", "", ""),
				Check:  resource.TestCheckResourceAttr("mso_l3out_node_group_policy.test", "name", "edge"),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Recreate node groups after their L3Out is deleted out of band")
					deletedL3OutUUID = l3outUUID
					testAccDeleteL3Out(t, templateID, l3outUUID)
				},
				Config: testAccMSOL3OutNodeGroupConfig(siteName, l3outName, "edge", "", ""),
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccCaptureResourceIdentifiers("mso_l3out.test", &templateID, &l3outUUID),
					func(_ *terraform.State) error {
						if l3outUUID == deletedL3OutUUID {
							return fmt.Errorf("recreated L3Out retained deleted UUID %q", deletedL3OutUUID)
						}
						return nil
					},
					resource.TestCheckResourceAttrPair(
						"mso_l3out_node_group_policy.test", "l3out_uuid", "mso_l3out.test", "uuid",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out_node_group_policy.sibling", "l3out_uuid", "mso_l3out.test", "uuid",
					),
					testAccCheckL3OutNodeGroups(
						&templateID, &l3outUUID, map[string]string{"edge": "", "sibling": "independent sibling"},
					),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Replace a node group when its name changes") },
				Config:    testAccMSOL3OutNodeGroupConfig(siteName, l3outName, "renamed", "", ""),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out_node_group_policy.test", "name", "renamed"),
					testAccCheckL3OutNodeGroupMissing(&templateID, &l3outUUID, "edge"),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Delete one standalone node group and preserve its sibling") },
				Config:    testAccMSOL3OutNodeGroupRemainingConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out_node_group_policy.sibling", "description", "independent sibling"),
					testAccCheckL3OutNodeGroups(
						&templateID, &l3outUUID, map[string]string{"sibling": "independent sibling"},
					),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Delete the last standalone node group and retain its L3Out") },
				Config:    testAccMSOL3OutNodeGroupParentConfig(siteName, l3outName),
				Check:     testAccCheckL3OutNodeGroups(&templateID, &l3outUUID, map[string]string{}),
			},
		},
	})
}

func TestAccMSOL3OutNodeGroupPolicyOwnership(t *testing.T) {
	siteName := testAccSiteName()
	l3outName := testAccResourceName("terraform_l3out_node_ownership")
	var templateID, l3outUUID string
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccProviderPreCheck(t)
			testAccVersionCheck(t, "4.3")
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				PreConfig: func() { fmt.Println("Test: Manage a standalone node group with the parent map omitted") },
				Config:    testAccMSOL3OutNodeGroupOwnershipCreateConfig(siteName, l3outName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccCaptureResourceIdentifiers("mso_l3out.test", &templateID, &l3outUUID),
					resource.TestCheckResourceAttr("mso_l3out_node_group_policy.test", "description", "standalone group"),
					testAccCheckL3OutNodeGroups(&templateID, &l3outUUID, map[string]string{"edge": "standalone group"}),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Update the L3Out without managing its node groups") },
				Config:    testAccMSOL3OutNodeGroupOwnershipParentUpdateConfig(siteName, l3outName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out.test", "description", "parent updated"),
					resource.TestCheckResourceAttr("mso_l3out.test", "node_groups.edge.description", "standalone group"),
					resource.TestCheckResourceAttr("mso_l3out_node_group_policy.test", "description", "standalone group"),
					testAccCheckL3OutNodeGroups(&templateID, &l3outUUID, map[string]string{"edge": "standalone group"}),
				),
			},
		},
	})
}

func TestAccMSOL3OutNodeGroupPolicyOwnershipConflict(t *testing.T) {
	siteName := testAccSiteName()
	l3outName := testAccResourceName("terraform_l3out_node_conflict")
	var templateID, l3outUUID string
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccProviderPreCheck(t)
			testAccVersionCheck(t, "4.3")
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				PreConfig: func() { fmt.Println("Test: Configure one node group on the L3Out") },
				Config:    testAccMSOL3OutNodeGroupOwnershipParentConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccCaptureResourceIdentifiers("mso_l3out.test", &templateID, &l3outUUID),
					resource.TestCheckResourceAttr("mso_l3out.test", "node_groups.%", "1"),
					resource.TestCheckResourceAttr("mso_l3out.test", "node_groups.edge.description", "inline group"),
					testAccCheckL3OutNodeGroups(&templateID, &l3outUUID, map[string]string{"edge": "inline group"}),
				),
			},
			{
				PreConfig:          func() { fmt.Println("Test: Expect parent drift from a standalone node group") },
				Config:             testAccMSOL3OutNodeGroupOwnershipConflictConfig(siteName, l3outName),
				ExpectNonEmptyPlan: true,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("mso_l3out.test", plancheck.ResourceActionUpdate),
						plancheck.ExpectKnownValue(
							"mso_l3out.test",
							tfjsonpath.New("node_groups"),
							knownvalue.MapExact(map[string]knownvalue.Check{
								"edge": knownvalue.ObjectPartial(map[string]knownvalue.Check{
									"description": knownvalue.StringExact("inline group"),
								}),
							}),
						),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out_node_group_policy.test", "description", "standalone group"),
					testAccCheckL3OutNodeGroups(
						&templateID, &l3outUUID,
						map[string]string{"edge": "inline group", "sibling": "standalone group"},
					),
				),
			},
		},
	})
}

func TestAccMSOL3OutNodeGroupPolicyFullyConfigured(t *testing.T) {
	siteName := testAccSiteName()
	l3outName := testAccResourceName("terraform_l3out_node_full")
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccProviderPreCheck(t)
			testAccVersionCheck(t, "4.3")
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(t),
		Steps: []resource.TestStep{{
			PreConfig: func() { fmt.Println("Test: Create a fully configured node group in one apply") },
			Config:    testAccMSOL3OutNodeGroupFullyConfiguredConfig(siteName, l3outName),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("mso_l3out_node_group_policy.test", "target_dscp", "cs5"),
				resource.TestCheckResourceAttr("mso_l3out_node_group_policy.test", "bfd_multi_hop.key_id", "7"),
				resource.TestCheckResourceAttr(
					"mso_l3out_node_group_policy.test",
					"bfd_multi_hop.key",
					"full-node-key",
				),
			),
		}},
	})
}

func TestAccMSOL3OutNodeGroupPolicyImportWithoutKey(t *testing.T) {
	siteName := testAccSiteName()
	l3outName := testAccResourceName("terraform_l3out_node_import")
	var keyReference string
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccProviderPreCheck(t)
			testAccVersionCheck(t, "4.3")
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				PreConfig: func() { fmt.Println("Test: Create authentication before importing without its key") },
				Config:    testAccMSOL3OutNodeGroupImportCreateConfig(siteName, l3outName),
				Check:     testAccCheckL3OutNodeGroupKeyReference("mso_l3out_node_group_policy.test", &keyReference, false),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Import an authenticated node group without configuring its key")
				},
				Config: testAccMSOL3OutNodeGroupImportWithoutKeyConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(
						"mso_l3out_node_group_policy.imported",
						"bfd_multi_hop.authentication_enabled",
						"true",
					),
					resource.TestCheckNoResourceAttr("mso_l3out_node_group_policy.imported", "bfd_multi_hop.key"),
					testAccCheckL3OutNodeGroupKeyReference("mso_l3out_node_group_policy.imported", &keyReference, true),
				),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Update an imported authenticated node group without reentering its key")
				},
				Config: testAccMSOL3OutNodeGroupImportedUpdateConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(
						"mso_l3out_node_group_policy.imported",
						"description",
						"description after import",
					),
					resource.TestCheckResourceAttr("mso_l3out_node_group_policy.imported", "bfd_multi_hop.key_id", "7"),
					resource.TestCheckNoResourceAttr("mso_l3out_node_group_policy.imported", "bfd_multi_hop.key"),
					testAccCheckL3OutNodeGroupKeyReference("mso_l3out_node_group_policy.imported", &keyReference, true),
				),
			},
		},
	})
}

func TestAccMSOL3OutNodeGroupPolicyInvalid(t *testing.T) {
	siteName := testAccSiteName()
	l3outName := testAccResourceName("terraform_l3out_node_invalid")
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccProviderPreCheck(t)
			testAccVersionCheck(t, "4.3")
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				PreConfig:   func() { fmt.Println("Test: Reject an empty name in the inline node-group map") },
				Config:      testAccMSOL3OutNodeGroupsEmptyNameConfig(),
				ExpectError: regexp.MustCompile("Invalid Attribute Value Length"),
			},
			{
				PreConfig:   func() { fmt.Println("Test: Reject a null value in the inline node-group map") },
				Config:      testAccMSOL3OutNodeGroupsNullValueConfig(),
				ExpectError: regexp.MustCompile("Null Map Value"),
			},
			{
				PreConfig:   func() { fmt.Println("Test: Reject node group without a name") },
				Config:      testAccMSOL3OutNodeGroupMissingNameConfig(),
				ExpectError: regexp.MustCompile("Missing required argument"),
			},
			{
				PreConfig:   func() { fmt.Println("Test: Reject an invalid node-group DSCP value") },
				Config:      testAccMSOL3OutNodeGroupInvalidDSCPConfig(),
				ExpectError: regexp.MustCompile("Invalid Attribute Value"),
			},
			{
				PreConfig: func() { fmt.Println("Test: Reject BFD settings when enabled is omitted") },
				Config:    testAccMSOL3OutNodeGroupBFDDefaultDisabledWithSettingsConfig(),
				ExpectError: regexp.MustCompile(
					`bfd_multi_hop\.authentication_enabled\s+requires\s+bfd_multi_hop\.enabled\s+=\s+true\.`,
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Reject BFD credentials when enabled is false") },
				Config:    testAccMSOL3OutNodeGroupBFDDisabledWithKeyIDConfig(),
				ExpectError: regexp.MustCompile(
					`bfd_multi_hop\.key_id\s+requires\s+bfd_multi_hop\.enabled\s+=\s+true\.`,
				),
			},
			{
				PreConfig:   func() { fmt.Println("Test: Reject node-group creation in a nonexistent template") },
				Config:      testAccMSOL3OutNodeGroupMissingTemplateConfig(),
				ExpectError: regexp.MustCompile("L3Out Template Not Found"),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Reject node-group creation when the parent L3Out does not exist")
				},
				Config:      testAccMSOL3OutNodeGroupMissingParentConfig(siteName, l3outName),
				ExpectError: regexp.MustCompile("L3Out Not Found"),
			},
			{
				PreConfig: func() { fmt.Println("Test: Create a node group for duplicate-name validation") },
				Config:    testAccMSOL3OutNodeGroupConfig(siteName, l3outName, "edge", "", ""),
			},
			{
				PreConfig:   func() { fmt.Println("Test: Reject duplicate node-group names") },
				Config:      testAccMSOL3OutNodeGroupDuplicateConfig(siteName, l3outName),
				ExpectError: regexp.MustCompile("L3Out Node Group Policy Already Exists"),
			},
			{
				PreConfig:     func() { fmt.Println("Test: Reject malformed node-group import ID") },
				ResourceName:  "mso_l3out_node_group_policy.test",
				ImportState:   true,
				ImportStateId: "invalid",
				ExpectError:   regexp.MustCompile("Invalid L3Out Node Group Policy Import ID"),
			},
		},
	})
}

func testAccMSOL3OutNodeGroupBFDEnabledConfig(siteName, l3outName string) string {
	return testAccMSOL3OutNodeGroupConfig(
		siteName, l3outName, "edge", `bfd_multi_hop = { enabled = true }`, "",
	)
}

func testAccMSOL3OutNodeGroupConfiguredConfig(siteName, l3outName string) string {
	return testAccMSOL3OutNodeGroupConfig(
		siteName, l3outName, "edge", testAccNodeGroupFullSettings("first", "node-key-one"), "",
	)
}

func testAccMSOL3OutNodeGroupKeyIDUpdateConfig(siteName, l3outName string) string {
	return testAccMSOL3OutNodeGroupConfig(siteName, l3outName, "edge", `
  bfd_multi_hop = {
    enabled = true
    key_id = 8
  }
`, "")
}

func testAccMSOL3OutNodeGroupDescriptionUpdateConfig(siteName, l3outName string) string {
	return testAccMSOL3OutNodeGroupConfig(
		siteName,
		l3outName,
		"edge",
		`description = "description only"`,
		"",
	)
}

func testAccMSOL3OutNodeGroupKeyRotationConfig(siteName, l3outName string) string {
	return testAccMSOL3OutNodeGroupConfig(siteName, l3outName, "edge", `
  bfd_multi_hop = {
    enabled                = true
    authentication_enabled = true
    key_id = 9
    key = "node-key-two"
  }
`, "")
}

func testAccMSOL3OutNodeGroupComputedKeyConfig(siteName, l3outName string) string {
	return testAccMSOL3OutNodeGroupConfig(siteName, l3outName, "edge", `
  bfd_multi_hop = {
    enabled                = true
    authentication_enabled = true
    key_id = 9
    key = terraform_data.node_key.output
  }
`, `resource "terraform_data" "node_key" { input = "computed-node-key" }`)
}

func testAccMSOL3OutNodeGroupComputedBFDConfig(siteName, l3outName string) string {
	return testAccMSOL3OutNodeGroupConfig(siteName, l3outName, "edge", `
  bfd_multi_hop = terraform_data.node_auth.output
`, `resource "terraform_data" "node_auth" {
  input = {
    enabled                = true
    authentication_enabled = true
    key_id = 9
    key = "computed-obj-key"
  }
}`)
}

func testAccMSOL3OutNodeGroupAuthenticationDisabledConfig(siteName, l3outName string) string {
	return testAccMSOL3OutNodeGroupConfig(siteName, l3outName, "edge", `
  bfd_multi_hop = { enabled = true, authentication_enabled = false }
`, "")
}

func testAccMSOL3OutNodeGroupDisabledAuthenticationKeyConfig(siteName, l3outName string) string {
	return testAccMSOL3OutNodeGroupConfig(siteName, l3outName, "edge", `
  bfd_multi_hop = {
    enabled                = true
    authentication_enabled = false
    key_id = 10
    key = "node-disabled-key"
  }
`, "")
}

func testAccMSOL3OutNodeGroupAuthenticationReenabledConfig(siteName, l3outName string) string {
	return testAccMSOL3OutNodeGroupConfig(siteName, l3outName, "edge", `
  bfd_multi_hop = {
    enabled                = true
    authentication_enabled = true
    key_id = 10
    key = "node-disabled-key"
  }
`, "")
}

func testAccMSOL3OutNodeGroupBFDDisabledConfig(siteName, l3outName string) string {
	return testAccMSOL3OutNodeGroupConfig(siteName, l3outName, "edge", `
  bfd_multi_hop = { enabled = false }
`, "")
}

func testAccMSOL3OutNodeGroupRestoredConfig(siteName, l3outName string) string {
	return testAccMSOL3OutNodeGroupConfig(
		siteName, l3outName, "edge", testAccNodeGroupFullSettings("second", "node-key-restored"), "",
	)
}

func testAccMSOL3OutNodeGroupClearedConfig(siteName, l3outName string) string {
	return testAccMSOL3OutNodeGroupConfig(siteName, l3outName, "edge", `
  description = ""
  node_routing_policy_uuid = ""
  target_dscp = "unspecified"
  bfd_multi_hop = {}
`, "")
}

func testAccMSOL3OutNodeGroupReattachedConfig(siteName, l3outName string) string {
	return testAccMSOL3OutNodeGroupConfig(
		siteName, l3outName, "edge", testAccNodeGroupFullSettings("second", "node-key-three"), "",
	)
}

func testAccMSOL3OutNodeGroupIdentityImportConfig(siteName, l3outName string) string {
	return strings.ReplaceAll(
		testAccMSOL3OutNodeGroupConfig(
			siteName, l3outName, "edge", testAccNodeGroupFullSettings("second", "node-key-three"), "",
		),
		`key = "node-key-three"`, "",
	)
}

func testAccMSOL3OutNodeGroupFullyConfiguredConfig(siteName, l3outName string) string {
	return testAccMSOL3OutNodeGroupConfig(
		siteName, l3outName, "edge", testAccNodeGroupFullSettings("first", "full-node-key"), "",
	)
}

func testAccMSOL3OutNodeGroupImportCreateConfig(siteName, l3outName string) string {
	return testAccMSOL3OutNodeGroupConfig(
		siteName, l3outName, "edge", testAccNodeGroupFullSettings("first", "unrecoverable-key"), "",
	)
}

func testAccMSOL3OutNodeGroupImportWithoutKeyConfig(siteName, l3outName string) string {
	return fmt.Sprintf(`%s
resource "mso_l3out" "test" {
  template_id = mso_template.l3out_test.id
  name = local.l3out_name
  vrf_uuid = mso_schema_template_vrf.l3out_test_vrf_1.uuid
  l3_domain = mso_fabric_policies_l3_domain.l3out_test_domain_1.name
  bgp = { enabled = true }
  # Keep policy teardown ordered when later steps omit preserved UUID references.
  depends_on = [
    mso_tenant_policies_l3out_node_routing_policy.first,
    mso_tenant_policies_l3out_node_routing_policy.second,
  ]
}
resource "mso_l3out_node_group_policy" "imported" {
  template_id = mso_l3out.test.template_id
  l3out_uuid = mso_l3out.test.uuid
  name = "edge"
  description = "description during import"
  bfd_multi_hop = { enabled = true }

}
resource "mso_l3out_node_group_policy" "sibling" {
  template_id = mso_l3out.test.template_id
  l3out_uuid = mso_l3out.test.uuid
  name = "sibling"
  description = "independent sibling"
  depends_on = [mso_l3out_node_group_policy.imported]
}


removed {
  from = mso_l3out_node_group_policy.test
  lifecycle { destroy = false }
}

import {
  to = mso_l3out_node_group_policy.imported
  id = "${mso_l3out.test.template_id}/${mso_l3out.test.uuid}/edge"
}
`, testAccMSOL3OutNodeGroupPrerequisites(siteName, l3outName))
}

func testAccMSOL3OutNodeGroupImportedUpdateConfig(siteName, l3outName string) string {
	return fmt.Sprintf(`%s
resource "mso_l3out" "test" {
  template_id = mso_template.l3out_test.id
  name = local.l3out_name
  vrf_uuid = mso_schema_template_vrf.l3out_test_vrf_1.uuid
  l3_domain = mso_fabric_policies_l3_domain.l3out_test_domain_1.name
  bgp = { enabled = true }
  # Keep policy teardown ordered when later steps omit preserved UUID references.
  depends_on = [
    mso_tenant_policies_l3out_node_routing_policy.first,
    mso_tenant_policies_l3out_node_routing_policy.second,
  ]
}
resource "mso_l3out_node_group_policy" "imported" {
  template_id = mso_l3out.test.template_id
  l3out_uuid = mso_l3out.test.uuid
  name = "edge"
  description = "description after import"
  bfd_multi_hop = { enabled = true }

}
resource "mso_l3out_node_group_policy" "sibling" {
  template_id = mso_l3out.test.template_id
  l3out_uuid = mso_l3out.test.uuid
  name = "sibling"
  description = "independent sibling"
  depends_on = [mso_l3out_node_group_policy.imported]
}


removed {
  from = mso_l3out_node_group_policy.test
  lifecycle { destroy = false }
}
`, testAccMSOL3OutNodeGroupPrerequisites(siteName, l3outName))
}

func testAccMSOL3OutNodeGroupMissingNameConfig() string {
	return `resource "mso_l3out_node_group_policy" "test" {
  template_id = "missing"
  l3out_uuid = "missing"
}`
}

func testAccMSOL3OutNodeGroupInvalidDSCPConfig() string {
	return `resource "mso_l3out_node_group_policy" "test" {
  template_id = "missing"
  l3out_uuid = "missing"
  name = "edge"
  target_dscp = "invalid"
}`
}

func testAccMSOL3OutNodeGroupBFDDefaultDisabledWithSettingsConfig() string {
	return `resource "mso_l3out_node_group_policy" "test" {
  template_id = "missing"
  l3out_uuid = "missing"
  name = "edge"
  bfd_multi_hop = { authentication_enabled = false }
}`
}

func testAccMSOL3OutNodeGroupBFDDisabledWithKeyIDConfig() string {
	return `resource "mso_l3out_node_group_policy" "test" {
  template_id = "missing"
  l3out_uuid = "missing"
  name = "edge"
  bfd_multi_hop = { enabled = false, key_id = 7 }
}`
}

func testAccMSOL3OutNodeGroupMissingTemplateConfig() string {
	return `resource "mso_l3out_node_group_policy" "test" {
  template_id = "00000000-0000-0000-0000-000000000000"
  l3out_uuid = "00000000-0000-0000-0000-000000000000"
  name = "edge"
}`
}

func testAccMSOL3OutNodeGroupMissingParentConfig(siteName, l3outName string) string {
	return fmt.Sprintf(`%s
resource "mso_l3out_node_group_policy" "test" {
  template_id = mso_template.l3out_test.id
  l3out_uuid = "00000000-0000-0000-0000-000000000000"
  name = "edge"
}
`, testAccMSOL3OutNodeGroupPrerequisites(siteName, l3outName))
}

func testAccMSOL3OutNodeGroupDuplicateConfig(siteName, l3outName string) string {
	return testAccMSOL3OutNodeGroupConfig(siteName, l3outName, "edge", "", `
resource "mso_l3out_node_group_policy" "duplicate" {
  template_id = mso_l3out_node_group_policy.test.template_id
  l3out_uuid = mso_l3out_node_group_policy.test.l3out_uuid
  name = mso_l3out_node_group_policy.test.name
}`)
}

func testAccMSOL3OutNodeGroupsEmptyNameConfig() string {
	return `resource "mso_l3out" "invalid" {
  template_id = "00000000-0000-0000-0000-000000000000"
  name = "invalid_node_groups"
  vrf_uuid = "00000000-0000-0000-0000-000000000000"
  node_groups = { "" = {} }
}`
}

func testAccMSOL3OutNodeGroupsNullValueConfig() string {
	return `resource "mso_l3out" "invalid" {
  template_id = "00000000-0000-0000-0000-000000000000"
  name = "invalid_node_groups"
  vrf_uuid = "00000000-0000-0000-0000-000000000000"
  node_groups = { edge = null }
}`
}

func testAccMSOL3OutNodeGroupPrerequisites(siteName, l3outName string) string {
	return fmt.Sprintf(`%s
resource "mso_template" "node_policies" {
  template_name = "${local.l3out_name}_node_policies"
  template_type = "tenant"
  tenant_id = mso_tenant.l3out_test.id
  sites = [data.mso_site.l3out_test.id]
}
resource "mso_tenant_policies_l3out_node_routing_policy" "first" {
  template_id = mso_template.node_policies.id
  name = "${local.l3out_name}_node_first"
  bgp_node_settings { keep_alive_interval = 60 }
}
resource "mso_tenant_policies_l3out_node_routing_policy" "second" {
  template_id = mso_template.node_policies.id
  name = "${local.l3out_name}_node_second"
  bgp_node_settings { keep_alive_interval = 30 }
  depends_on = [mso_tenant_policies_l3out_node_routing_policy.first]
}
`, testAccMSOL3OutPrerequisites(siteName, l3outName))
}

func testAccNodeGroupFullSettings(policy, key string) string {
	return fmt.Sprintf(`
  description = "fully configured node group"
  node_routing_policy_uuid = mso_tenant_policies_l3out_node_routing_policy.%s.uuid
  target_dscp = "cs5"
  bfd_multi_hop = {
    enabled                = true
    authentication_enabled = true
    key_id = 7
    key = %q
  }
`, policy, key)
}

func testAccMSOL3OutNodeGroupConfig(siteName, l3outName, groupName, settings, extra string) string {
	return fmt.Sprintf(`%s
resource "mso_l3out" "test" {
  template_id = mso_template.l3out_test.id
  name = local.l3out_name
  vrf_uuid = mso_schema_template_vrf.l3out_test_vrf_1.uuid
  l3_domain = mso_fabric_policies_l3_domain.l3out_test_domain_1.name
  bgp = { enabled = true }
  # Keep policy teardown ordered when later steps omit preserved UUID references.
  depends_on = [
    mso_tenant_policies_l3out_node_routing_policy.first,
    mso_tenant_policies_l3out_node_routing_policy.second,
  ]
}
resource "mso_l3out_node_group_policy" "test" {
  template_id = mso_l3out.test.template_id
  l3out_uuid = mso_l3out.test.uuid
  name = %q
  %s
}
resource "mso_l3out_node_group_policy" "sibling" {
  template_id = mso_l3out.test.template_id
  l3out_uuid = mso_l3out.test.uuid
  name = "sibling"
  description = "independent sibling"
  depends_on = [mso_l3out_node_group_policy.test]
}
%s
`, testAccMSOL3OutNodeGroupPrerequisites(siteName, l3outName), groupName, settings, extra)
}

func testAccMSOL3OutNodeGroupParentConfig(siteName, l3outName string) string {
	return fmt.Sprintf(`%s
resource "mso_l3out" "test" {
  template_id = mso_template.l3out_test.id
  name = local.l3out_name
  vrf_uuid = mso_schema_template_vrf.l3out_test_vrf_1.uuid
  l3_domain = mso_fabric_policies_l3_domain.l3out_test_domain_1.name
  bgp = { enabled = true }
  # Keep policy teardown ordered when later steps omit preserved UUID references.
  depends_on = [
    mso_tenant_policies_l3out_node_routing_policy.first,
    mso_tenant_policies_l3out_node_routing_policy.second,
  ]
}
`, testAccMSOL3OutNodeGroupPrerequisites(siteName, l3outName))
}

func testAccMSOL3OutNodeGroupRemainingConfig(siteName, l3outName string) string {
	return fmt.Sprintf(`%s
resource "mso_l3out_node_group_policy" "sibling" {
  template_id = mso_l3out.test.template_id
  l3out_uuid = mso_l3out.test.uuid
  name = "sibling"
  description = "independent sibling"
}
`, testAccMSOL3OutNodeGroupParentConfig(siteName, l3outName))
}

func testAccMSOL3OutNodeGroupOwnershipCreateConfig(siteName, l3outName string) string {
	return fmt.Sprintf(`%s
resource "mso_l3out" "test" {
  template_id = mso_template.l3out_test.id
  name = local.l3out_name
  vrf_uuid = mso_schema_template_vrf.l3out_test_vrf_1.uuid
  bgp = { enabled = true }
}

resource "mso_l3out_node_group_policy" "test" {
  template_id = mso_l3out.test.template_id
  l3out_uuid = mso_l3out.test.uuid
  name = "edge"
  description = "standalone group"
}
`, testAccMSOL3OutPrerequisites(siteName, l3outName))
}

func testAccMSOL3OutNodeGroupOwnershipParentUpdateConfig(siteName, l3outName string) string {
	return fmt.Sprintf(`%s
resource "mso_l3out" "test" {
  template_id = mso_template.l3out_test.id
  name = local.l3out_name
  vrf_uuid = mso_schema_template_vrf.l3out_test_vrf_1.uuid
  bgp = { enabled = true }
  description = "parent updated"
}

resource "mso_l3out_node_group_policy" "test" {
  template_id = mso_l3out.test.template_id
  l3out_uuid = mso_l3out.test.uuid
  name = "edge"
  description = "standalone group"
}
`, testAccMSOL3OutPrerequisites(siteName, l3outName))
}

func testAccMSOL3OutNodeGroupOwnershipParentConfig(siteName, l3outName string) string {
	return fmt.Sprintf(`%s
resource "mso_l3out" "test" {
  template_id = mso_template.l3out_test.id
  name = local.l3out_name
  vrf_uuid = mso_schema_template_vrf.l3out_test_vrf_1.uuid
  bgp = { enabled = true }
  node_groups = {
    edge = { description = "inline group" }
  }
}
`, testAccMSOL3OutPrerequisites(siteName, l3outName))
}

func testAccMSOL3OutNodeGroupOwnershipConflictConfig(siteName, l3outName string) string {
	return fmt.Sprintf(`%s
resource "mso_l3out_node_group_policy" "test" {
  template_id = mso_l3out.test.template_id
  l3out_uuid = mso_l3out.test.uuid
  name = "sibling"
  description = "standalone group"
}
`, testAccMSOL3OutNodeGroupOwnershipParentConfig(siteName, l3outName))
}

func testAccCheckL3OutNodeGroups(templateID, l3outUUID *string, expected map[string]string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		template, err := ndoapi.GetTemplate(testAccAPIClient(), *templateID)
		if err != nil {
			return err
		}
		parent, err := template.FindRequired(models.NewL3OutPath(*l3outUUID, ""))
		if err != nil {
			return err
		}
		groups, _, err := ndoapi.ListField(parent.Object, "nodeGroups", ndoapi.OptionalField)
		if err != nil {
			return err
		}
		actual := make(map[string]string, len(groups))
		for index, group := range groups {
			object, ok := group.(map[string]any)
			if !ok {
				return fmt.Errorf("nodeGroups[%d] has unexpected type %T", index, group)
			}
			name, _, err := ndoapi.StringField(object, "name", ndoapi.RequiredNonEmptyField)
			if err != nil {
				return err
			}
			description, _, err := ndoapi.StringField(object, "description", ndoapi.OptionalField)
			if err != nil {
				return err
			}
			actual[name] = description
		}
		if !reflect.DeepEqual(actual, expected) {
			return fmt.Errorf("unexpected L3Out node groups: got %v, want %v", actual, expected)
		}
		return nil
	}
}

func testAccCheckL3OutNodeGroupKeyReference(resourceName string, reference *string, unchanged bool) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		object := state.RootModule().Resources[resourceName]
		if object == nil {
			return fmt.Errorf("%s not found in state", resourceName)
		}
		attributes := object.Primary.Attributes
		model := models.L3OutNodeGroupPolicyModel{}
		model.TemplateID = types.StringValue(attributes["template_id"])
		model.L3OutUUID = types.StringValue(attributes["l3out_uuid"])
		model.Name = types.StringValue(attributes["name"])
		template, err := ndoapi.GetTemplate(testAccAPIClient(), attributes["template_id"])
		if err != nil {
			return err
		}
		resolved, err := template.FindRequired(model.Path())
		if err != nil {
			return err
		}
		bfd, _, err := ndoapi.MapField(resolved.Object, "bfdMultiHop", ndoapi.RequiredField)
		if err != nil {
			return err
		}
		key, _, err := ndoapi.MapField(bfd, "key", ndoapi.RequiredField)
		if err != nil {
			return err
		}
		value, _, err := ndoapi.StringField(key, "ref", ndoapi.RequiredNonEmptyField)
		if err != nil {
			return err
		}
		if unchanged && *reference != value {
			return fmt.Errorf("node-group authentication key reference changed during a partial update")
		}
		*reference = value
		return nil
	}
}

func testAccCheckL3OutNodeGroupFieldAbsent(resourceName, field string) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		attributes := state.RootModule().Resources[resourceName].Primary.Attributes
		template, err := ndoapi.GetTemplate(testAccAPIClient(), attributes["template_id"])
		if err != nil {
			return err
		}
		model := models.L3OutNodeGroupPolicyModel{}
		model.L3OutUUID = types.StringValue(attributes["l3out_uuid"])
		model.Name = types.StringValue(attributes["name"])
		resolved, err := template.FindRequired(model.Path())
		if err != nil {
			return err
		}
		if value, exists := resolved.Object[field]; exists && value != nil {
			return fmt.Errorf("node group retains cleared field %q", field)
		}
		return nil
	}
}

func testAccDeleteNodeGroup(t *testing.T, templateID, l3outUUID, name string) {
	t.Helper()
	msoClient := testAccAPIClient()
	template, err := ndoapi.GetTemplate(msoClient, templateID)
	if err != nil {
		t.Fatal(err)
	}
	model := models.L3OutNodeGroupPolicyModel{}
	model.L3OutUUID = types.StringValue(l3outUUID)
	model.Name = types.StringValue(name)
	resolved, err := template.FindRequired(model.Path())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := msoClient.PatchbyID(
		ndoapi.TemplateEndpoint(templateID),
		ndoapi.NewRemovePatchPayload(resolved.PatchPath()),
	); err != nil {
		t.Fatal(err)
	}
}

func testAccCheckL3OutNodeGroupMissing(templateID, l3outUUID *string, name string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		template, err := ndoapi.GetTemplate(testAccAPIClient(), *templateID)
		if err != nil {
			return err
		}
		model := models.L3OutNodeGroupPolicyModel{}
		model.L3OutUUID = types.StringValue(*l3outUUID)
		model.Name = types.StringValue(name)
		_, found, err := template.Find(model.Path())
		if err == nil && found {
			return fmt.Errorf("node group %q still exists", name)
		}
		return err
	}
}

func testAccInjectNodeGroupPeer(t *testing.T, templateID, l3outUUID, name string, peers *[]any) {
	t.Helper()
	msoClient := testAccAPIClient()
	template, err := ndoapi.GetTemplate(msoClient, templateID)
	if err != nil {
		t.Fatal(err)
	}
	model := models.L3OutNodeGroupPolicyModel{}
	model.L3OutUUID = types.StringValue(l3outUUID)
	model.Name = types.StringValue(name)
	resolved, err := template.FindRequired(model.Path())
	if err != nil {
		t.Fatal(err)
	}
	payload := []map[string]any{{"peerAddressV4": "192.0.2.1", "peerAsn": 65001, "authEnabled": false}}
	operations := ndoapi.NewPatchOperations(resolved.Object, resolved.PatchPath())
	operations.Set("bgpPeers", payload)
	if _, err := operations.Apply(msoClient, ndoapi.TemplateEndpoint(templateID)); err != nil {
		t.Fatal(err)
	}
	template, err = ndoapi.GetTemplate(msoClient, templateID)
	if err != nil {
		t.Fatal(err)
	}
	resolved, err = template.FindRequired(model.Path())
	if err != nil {
		t.Fatal(err)
	}
	*peers, _, err = ndoapi.ListField(resolved.Object, "bgpPeers", ndoapi.RequiredField)
	if err != nil {
		t.Fatal(err)
	}
}

func testAccCheckL3OutNodeGroupPeersUnchanged(templateID, l3outUUID *string, name string, peers *[]any) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		template, err := ndoapi.GetTemplate(testAccAPIClient(), *templateID)
		if err != nil {
			return err
		}
		model := models.L3OutNodeGroupPolicyModel{}
		model.L3OutUUID = types.StringValue(*l3outUUID)
		model.Name = types.StringValue(name)
		resolved, err := template.FindRequired(model.Path())
		if err != nil {
			return err
		}
		current, _, err := ndoapi.ListField(resolved.Object, "bgpPeers", ndoapi.RequiredField)
		if err != nil {
			return err
		}
		if !reflect.DeepEqual(current, *peers) {
			return fmt.Errorf("node-group update changed its unmanaged BGP peers")
		}
		return nil
	}
}
