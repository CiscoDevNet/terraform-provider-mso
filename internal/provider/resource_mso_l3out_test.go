package provider

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/CiscoDevNet/terraform-provider-mso/internal/models"
	ndoapi "github.com/CiscoDevNet/terraform-provider-mso/internal/ndoapi"
	"github.com/ciscoecosystem/mso-go-client/client"
	"github.com/ciscoecosystem/mso-go-client/container"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

func TestL3OutResourceReadError(t *testing.T) {
	const templateID = "template-a"
	ctx := t.Context()
	object := map[string]any{
		"uuid": "l3out-a", "name": "edge", "vrfRef": "vrf-a", "description": "previous description",
	}
	var previous models.L3OutModel
	if err := previous.SetFromNDOObject(ctx, templateID, object, models.L3OutModel{}, nil); err != nil {
		t.Fatal(err)
	}
	previousIdentity := models.L3OutResourceIdentityModel{TemplateID: previous.TemplateID, UUID: previous.UUID}
	notFound := fmt.Errorf("HTTP 404: %w", ndoapi.ErrNotFound)
	lookupError := func(policyType ndoapi.SitePolicyType) error {
		return fmt.Errorf("failed to read L3Out nodes: %w", &l3OutPortChannelResolutionError{
			policyType: policyType,
			uuid:       "e1f446f6-58d6-4d9d-98a8-88c08d0ad121",
			cause:      notFound,
		})
	}

	for _, test := range []struct {
		name        string
		templateErr error
		err         error
		found       bool
	}{
		{name: "template missing", templateErr: notFound, err: notFound},
		{name: "L3Out missing", err: &ndoapi.TemplatePathNotFoundError{TemplateID: templateID, Field: "l3outs"}},
		{name: "PC lookup fails", err: lookupError(ndoapi.SitePortChannelInterface), found: true},
		{name: "VPC lookup fails", err: lookupError(ndoapi.SiteVirtualPortChannelInterface), found: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			state := tfsdk.State{Schema: models.L3OutResourceSchema()}
			identity := tfsdk.ResourceIdentity{Schema: models.L3OutResourceIdentitySchema()}
			if diagnostics := state.Set(ctx, &previous); diagnostics.HasError() {
				t.Fatalf("seed resource state: %v", diagnostics)
			}
			if diagnostics := identity.Set(ctx, previousIdentity); diagnostics.HasError() {
				t.Fatalf("seed resource identity: %v", diagnostics)
			}
			originalState, originalIdentity := state.Raw, identity.Raw
			var diagnostics diag.Diagnostics
			if test.found {
				partial := previous
				partial.Description = types.StringValue("partially decoded description")
				setL3OutResourceState(ctx, partial, test.err, &state, &identity, &diagnostics)
			}
			handleL3OutReadError(ctx, test.templateErr, test.err, test.found, &state, &diagnostics)
			if !test.found {
				if !state.Raw.IsNull() || diagnostics.HasError() {
					t.Fatalf("expected resource removal without an error, got state %v, %v", state.Raw, diagnostics)
				}
				return
			}
			if !state.Raw.Equal(originalState) || !identity.Raw.Equal(originalIdentity) {
				t.Fatal("resource state or managed identity changed after a failed site lookup")
			}
			errors := diagnostics.Errors()
			if len(errors) != 1 || errors[0].Summary() != "Failed to Resolve L3Out PC/VPC Interface" ||
				errors[0].Detail() != test.err.Error() {
				t.Fatalf("expected a site lookup diagnostic, got %v", diagnostics)
			}
		})
	}
}

func TestAccMSOL3OutNodeInterfaces(t *testing.T) {
	site, name := testAccSiteName(), testAccResourceName("terraform_l3out_nodes")
	const resourceAddress = "mso_l3out.test"
	const dataSourceAddress = "data.mso_l3out.nodes"
	const routed = "nodes.1/101.routed_interfaces.eth1/11"
	const subinterface = "nodes.1/101.routed_subinterfaces.eth1/12.vlan101"
	const svi = "nodes.1/101.svi_interfaces.eth1/13.vlan102"
	const floating = "nodes.1/101.floating_svi_interfaces.vlan103"
	node := tfjsonpath.New("nodes").AtMapKey("1/101")
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccProviderPreCheck(t)
			testAccVersionCheck(t, "4.4")
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				PreConfig: func() { fmt.Println("Test: Create all four L3Out interface types with secondary IPs") },
				Config:    testAccMSOL3OutNodeInterfacesCreateConfig(site, name),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceAddress, "nodes.1/101.node_id", "101"),
					resource.TestCheckResourceAttr(resourceAddress, routed+".path", "eth1/11"),
					resource.TestCheckResourceAttr(resourceAddress, routed+".path_type", "port"),
					resource.TestCheckResourceAttr(resourceAddress, routed+".interface_group", "edge"),
					resource.TestCheckResourceAttr(dataSourceAddress, routed+".interface_group", "edge"),
					resource.TestCheckResourceAttr(resourceAddress, subinterface+".encapsulation.type", "vlan"),
					resource.TestCheckResourceAttr(resourceAddress, subinterface+".encapsulation.value", "101"),
					resource.TestCheckResourceAttr(resourceAddress, svi+".encapsulation.value", "102"),
					resource.TestCheckResourceAttr(resourceAddress, svi+".encapsulation.scope", "local"),
					resource.TestCheckResourceAttr(resourceAddress, svi+".encapsulation.mode", "trunk"),
					resource.TestCheckResourceAttr(dataSourceAddress, floating+".path_type", "anchorNode"),
					resource.TestCheckResourceAttr(dataSourceAddress, floating+".encapsulation.value", "103"),
					resource.TestCheckResourceAttr(resourceAddress, routed+".secondary_ips.198.51.100.2/30.address", "198.51.100.2/30"),
					resource.TestCheckResourceAttr(
						resourceAddress, subinterface+".secondary_ips.198.51.100.6/30.address", "198.51.100.6/30",
					),
					resource.TestCheckResourceAttr(resourceAddress, svi+".secondary_ips.198.51.100.10/30.address", "198.51.100.10/30"),
					resource.TestCheckResourceAttr(resourceAddress, floating+".secondary_ips.203.0.113.2/24.address", "203.0.113.2/24"),
					resource.TestCheckResourceAttr(dataSourceAddress, routed+".secondary_ips.198.51.100.2/30.address", "198.51.100.2/30"),
					resource.TestCheckResourceAttr(
						dataSourceAddress, subinterface+".secondary_ips.198.51.100.6/30.address", "198.51.100.6/30",
					),
					resource.TestCheckResourceAttr(dataSourceAddress, svi+".secondary_ips.198.51.100.10/30.address", "198.51.100.10/30"),
					resource.TestCheckResourceAttr(dataSourceAddress, floating+".secondary_ips.203.0.113.2/24.address", "203.0.113.2/24"),
				),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Update a routed interface while omitting its secondary IPs and sibling maps")
				},
				Config: testAccMSOL3OutNodeInterfacesUpdateConfig(site, name),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceAddress, routed+".target_dscp", "af11"),
					resource.TestCheckResourceAttr(dataSourceAddress, routed+".interface_group", "edge"),
					resource.TestCheckResourceAttr(resourceAddress, subinterface+".encapsulation.value", "101"),
					resource.TestCheckResourceAttr(resourceAddress, svi+".encapsulation.value", "102"),
					resource.TestCheckResourceAttr(dataSourceAddress, routed+".secondary_ips.198.51.100.2/30.address", "198.51.100.2/30"),
					resource.TestCheckResourceAttr(
						dataSourceAddress, subinterface+".secondary_ips.198.51.100.6/30.address", "198.51.100.6/30",
					),
					resource.TestCheckResourceAttr(dataSourceAddress, svi+".secondary_ips.198.51.100.10/30.address", "198.51.100.10/30"),
					resource.TestCheckResourceAttr(dataSourceAddress, floating+".secondary_ips.203.0.113.2/24.address", "203.0.113.2/24"),
				),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Clear all secondary IP maps and update one encapsulation mode")
				},
				Config: testAccMSOL3OutNodeInterfacesClearSecondaryIPsConfig(site, name),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(dataSourceAddress, routed+".ipv4_address", "198.51.100.1/30"),
					resource.TestCheckResourceAttr(dataSourceAddress, subinterface+".ipv4_address", "198.51.100.5/30"),
					resource.TestCheckResourceAttr(dataSourceAddress, svi+".ipv4_address", "198.51.100.9/30"),
					resource.TestCheckResourceAttr(dataSourceAddress, floating+".ipv4_address", "203.0.113.1/24"),
					resource.TestCheckResourceAttr(dataSourceAddress, floating+".encapsulation.mode", "trunk_native"),
					resource.TestCheckResourceAttr(dataSourceAddress, floating+".encapsulation.scope", "vrf"),
					resource.TestCheckResourceAttr(dataSourceAddress, floating+".auto_state", "true"),
				),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						resourceAddress,
						node.AtMapKey("routed_interfaces").AtMapKey("eth1/11").AtMapKey("secondary_ips"),
						knownvalue.MapSizeExact(0),
					),
					statecheck.ExpectKnownValue(
						resourceAddress,
						node.AtMapKey("routed_subinterfaces").AtMapKey("eth1/12.vlan101").AtMapKey("secondary_ips"),
						knownvalue.MapSizeExact(0),
					),
					statecheck.ExpectKnownValue(
						resourceAddress,
						node.AtMapKey("svi_interfaces").AtMapKey("eth1/13.vlan102").AtMapKey("secondary_ips"),
						knownvalue.MapSizeExact(0),
					),
					statecheck.ExpectKnownValue(
						resourceAddress,
						node.AtMapKey("floating_svi_interfaces").AtMapKey("vlan103").AtMapKey("secondary_ips"),
						knownvalue.MapSizeExact(0),
					),
				},
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
			{
				PreConfig: func() { fmt.Println("Test: Clear a single L3Out interface map while retaining the node") },
				Config:    testAccMSOL3OutNodeInterfacesClearRoutedConfig(site, name),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceAddress, "nodes.1/101.routed_interfaces.%", "0"),
					resource.TestCheckResourceAttr(dataSourceAddress, floating+".encapsulation.value", "103"),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Omit nodes and preserve the remaining interfaces") },
				Config:    testAccMSOL3OutNodeInterfacesOmitNodesConfig(site, name),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceAddress, "description", "nodes omitted"),
					resource.TestCheckResourceAttr(resourceAddress, svi+".encapsulation.value", "102"),
					resource.TestCheckResourceAttr(dataSourceAddress, floating+".encapsulation.value", "103"),
				),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
			{
				PreConfig: func() { fmt.Println("Test: Clear all L3Out nodes and their interfaces") },
				Config:    testAccMSOL3OutNodeInterfacesClearNodesConfig(site, name),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceAddress, "nodes.%", "0"),
					resource.TestCheckResourceAttr(dataSourceAddress, "nodes.%", "0"),
				),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
		},
	})
}

func TestAccMSOL3OutNodeInterfaceClears(t *testing.T) {
	site, name := testAccSiteName(), testAccResourceName("terraform_l3out_interface_clears")
	const resourceAddress = "mso_l3out.test"
	const dataSourceAddress = "data.mso_l3out.nodes"
	const routed = "nodes.1/101.routed_interfaces.eth1/11"
	ptpDestinations := tfjsonpath.New("nodes").AtMapKey("1/101").
		AtMapKey("routed_interfaces").AtMapKey("eth1/11").AtMapKey("ptp").AtMapKey("unicast_destinations")
	noOp := resource.ConfigPlanChecks{PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}}
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccProviderPreCheck(t)
			testAccVersionCheck(t, "4.4")
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				PreConfig: func() { fmt.Println("Test: Create a dual-stack routed interface with the router ID as loopback") },
				Config:    testAccMSOL3OutNodeInterfaceRouterIDLoopbackConfig(site, name),
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccCheckL3OutInterfaceWithoutPTP("198.51.100.1/30"),
					resource.TestCheckResourceAttr(resourceAddress, "nodes.1/101.use_router_id_as_loopback", "true"),
					resource.TestCheckResourceAttr(resourceAddress, routed+".ipv4_address", "198.51.100.1/30"),
					resource.TestCheckResourceAttr(resourceAddress, routed+".ipv6_address", "2001:db8:11::1/64"),
				),
				ConfigPlanChecks: noOp,
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Reject an explicit loopback on apply while the router ID remains the loopback")
				},
				Config: testAccMSOL3OutNodeInterfaceInvalidLoopbackConfig(site, name),
				ExpectError: regexp.MustCompile(
					`node_loopback_ip requires\s+use_router_id_as_loopback\s+to be disabled`,
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Disable router-ID loopback and configure an explicit loopback") },
				Config:    testAccMSOL3OutNodeInterfaceExplicitLoopbackConfig(site, name),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceAddress, "nodes.1/101.use_router_id_as_loopback", "false"),
					resource.TestCheckResourceAttr(dataSourceAddress, "nodes.1/101.node_loopback_ip", "192.0.2.253"),
				),
				ConfigPlanChecks: noOp,
			},
			{
				PreConfig: func() { fmt.Println("Test: Clear a routed interface IPv4 address and retain IPv6") },
				Config:    testAccMSOL3OutNodeInterfaceClearIPv4Config(site, name),
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccCheckL3OutInterfaceWithoutPTP(""),
					resource.TestCheckResourceAttr(resourceAddress, routed+".ipv4_address", ""),
					resource.TestCheckResourceAttr(dataSourceAddress, routed+".ipv6_address", "2001:db8:11::1/64"),
				),
				ConfigPlanChecks: noOp,
			},
			{
				PreConfig: func() { fmt.Println("Test: Clear PTP destinations on an interface without PTP") },
				Config:    testAccMSOL3OutNodeInterfaceClearPTPDestinationsConfig(site, name),
				Check:     testAccCheckL3OutInterfaceWithoutPTP(""),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						resourceAddress, ptpDestinations, knownvalue.ListSizeExact(0),
					),
				},
				ConfigPlanChecks: noOp,
			},
		},
	})
}

func TestAccMSOL3OutNodeInterfaceValidation(t *testing.T) {
	site, name := testAccSiteName(), testAccResourceName("terraform_l3out_node_validation")
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccProviderPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				PreConfig: func() { fmt.Println("Test: Reject a VLAN outside the supported range") },
				Config:    testAccMSOL3OutNodeInterfacesInvalidVLANConfig(site, name),
				ExpectError: regexp.MustCompile(
					`(?s)Invalid L3Out interface key.*VLAN encapsulation must be a decimal from 1 through\s+4094`,
				),
				PlanOnly: true,
			},
			{
				PreConfig: func() { fmt.Println("Test: Reject a VNI below the supported range") },
				Config:    testAccMSOL3OutNodeInterfacesInvalidVNIConfig(site, name),
				ExpectError: regexp.MustCompile(
					`(?s)Invalid L3Out interface key.*VXLAN encapsulation must be a decimal from 5000 through\s+16777215`,
				),
				PlanOnly: true,
			},
			{
				PreConfig:   func() { fmt.Println("Test: Reject an explicitly configured computed node ID") },
				Config:      testAccMSOL3OutNodeInterfacesConfiguredNodeIDConfig(site, name),
				ExpectError: regexp.MustCompile(`Read-Only Attribute|Cannot configure|Unconfigurable attribute`),
				PlanOnly:    true,
			},
			{
				PreConfig:   func() { fmt.Println("Test: Reject an explicitly configured computed encapsulation value") },
				Config:      testAccMSOL3OutNodeInterfacesConfiguredEncapsulationConfig(site, name),
				ExpectError: regexp.MustCompile(`Read-Only Attribute|Cannot configure|Unconfigurable attribute`),
				PlanOnly:    true,
			},
			{
				PreConfig: func() { fmt.Println("Test: Reject a malformed L3Out secondary IP key") },
				Config:    testAccMSOL3OutNodeInterfacesInvalidSecondaryIPConfig(site, name),
				ExpectError: regexp.MustCompile(
					`(?s)Invalid L3Out secondary IP key.*Each secondary IP key must be an IPv4 or IPv6 address`,
				),
				PlanOnly: true,
			},
		},
	})
}

func testAccCheckL3OutInterfaceWithoutPTP(expectedIPv4 string) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		l3out := state.RootModule().Resources["mso_l3out.test"]
		if l3out == nil || l3out.Primary == nil {
			return fmt.Errorf("missing L3Out state")
		}
		template, err := ndoapi.GetTemplate(testAccAPIClient(), l3out.Primary.Attributes["template_id"])
		if err != nil {
			return err
		}
		resolved, err := template.FindRequired(models.NewL3OutPath(l3out.Primary.Attributes["uuid"], ""))
		if err != nil {
			return err
		}
		interfaces, _, err := ndoapi.ListField(resolved.Object, "interfaces", ndoapi.RequiredField)
		if err != nil {
			return err
		}
		if len(interfaces) != 1 {
			return fmt.Errorf("expected one routed interface, got %d", len(interfaces))
		}
		iface, ok := interfaces[0].(map[string]any)
		if !ok {
			return fmt.Errorf("unexpected routed interface type %T", interfaces[0])
		}
		if _, found, err := ndoapi.MapField(iface, "ptpConfig", ndoapi.OptionalField); err != nil || found {
			return fmt.Errorf("expected no PTP configuration on the routed interface, found = %t, error = %v", found, err)
		}
		addresses, _, err := ndoapi.MapField(iface, "addresses", ndoapi.RequiredField)
		if err != nil {
			return err
		}
		ipv4, _, err := ndoapi.StringField(addresses, "primaryV4", ndoapi.OptionalField)
		if err != nil {
			return err
		}
		if ipv4 != expectedIPv4 {
			return fmt.Errorf("routed interface IPv4 address = %q, want %q", ipv4, expectedIPv4)
		}
		return nil
	}
}

func testAccMSOL3OutNodeInterfacesCreateConfig(siteName, l3outName string) string {
	return testAccL3OutNodeInterfacesConfig(siteName, l3outName, `interface_groups = {
    edge = { description = "Routed interfaces" }
  }
  nodes = {
    "1/101" = {
      node_router_id = "192.0.2.254"
      routed_interfaces = {
        "eth1/11" = {
          ipv4_address    = "198.51.100.1/30"
          mac             = "02:00:00:00:00:11"
          mtu             = "inherit"
          interface_group = "edge"
          secondary_ips   = { "198.51.100.2/30" = {} }
        }
      }
      routed_subinterfaces = {
        "eth1/12.vlan101" = {
          ipv4_address  = "198.51.100.5/30"
          mac           = "02:00:00:00:00:12"
          mtu           = "inherit"
          secondary_ips = { "198.51.100.6/30" = {} }
        }
      }
      svi_interfaces = {
        "eth1/13.vlan102" = {
          ipv4_address  = "198.51.100.9/30"
          mac           = "02:00:00:00:00:13"
          mtu           = "inherit"
          encapsulation = { scope = "local", mode = "trunk" }
          auto_state    = true
          secondary_ips = { "198.51.100.10/30" = {} }
        }
      }
      floating_svi_interfaces = {
        "vlan103" = {
          ipv4_address  = "203.0.113.1/24"
          mac           = "02:00:00:00:00:14"
          mtu           = "inherit"
          encapsulation = { scope = "vrf", mode = "trunk" }
          auto_state    = true
          secondary_ips = { "203.0.113.2/24" = {} }
        }
      }
    }
  }`, "initial")
}

func testAccMSOL3OutNodeInterfacesUpdateConfig(siteName, l3outName string) string {
	return testAccL3OutNodeInterfacesConfig(siteName, l3outName, `nodes = {
    "1/101" = {
      routed_interfaces = { "eth1/11" = { target_dscp = "af11" } }
    }
  }`, "one interface updated")
}

func testAccMSOL3OutNodeInterfacesClearSecondaryIPsConfig(siteName, l3outName string) string {
	return testAccL3OutNodeInterfacesConfig(siteName, l3outName, `nodes = {
    "1/101" = {
      routed_interfaces       = { "eth1/11" = { secondary_ips = {} } }
      routed_subinterfaces    = { "eth1/12.vlan101" = { secondary_ips = {} } }
      svi_interfaces          = { "eth1/13.vlan102" = { secondary_ips = {} } }
      floating_svi_interfaces = {
        "vlan103" = {
          encapsulation = { mode = "trunk_native" }
          secondary_ips = {}
        }
      }
    }
  }`, "secondary IPs cleared")
}

func testAccMSOL3OutNodeInterfacesClearRoutedConfig(siteName, l3outName string) string {
	return testAccL3OutNodeInterfacesConfig(siteName, l3outName, `nodes = {
    "1/101" = { routed_interfaces = {} }
  }`, "one map cleared")
}

func testAccMSOL3OutNodeInterfacesOmitNodesConfig(siteName, l3outName string) string {
	return testAccL3OutNodeInterfacesConfig(siteName, l3outName, "", "nodes omitted")
}

func testAccMSOL3OutNodeInterfacesClearNodesConfig(siteName, l3outName string) string {
	return testAccL3OutNodeInterfacesConfig(siteName, l3outName, "nodes = {}", "nodes cleared")
}

func testAccMSOL3OutNodeInterfaceRouterIDLoopbackConfig(siteName, l3outName string) string {
	return testAccL3OutNodeInterfacesConfig(siteName, l3outName, `nodes = {
    "1/101" = {
      node_router_id = "192.0.2.254"
      use_router_id_as_loopback = true
      routed_interfaces = {
        "eth1/11" = {
          ipv4_address = "198.51.100.1/30"
          ipv6_address = "2001:db8:11::1/64"
          mac          = "02:00:00:00:00:11"
          mtu          = "inherit"
        }
      }
    }
  }`, "interface clears")
}

func testAccMSOL3OutNodeInterfaceInvalidLoopbackConfig(siteName, l3outName string) string {
	return testAccL3OutNodeInterfacesConfig(siteName, l3outName, `nodes = {
    "1/101" = {
      node_router_id = "192.0.2.254"
      node_loopback_ip = "192.0.2.253"
      routed_interfaces = {
        "eth1/11" = {
          ipv4_address = "198.51.100.1/30"
          ipv6_address = "2001:db8:11::1/64"
          mac          = "02:00:00:00:00:11"
          mtu          = "inherit"
        }
      }
    }
  }`, "interface clears")
}

func testAccMSOL3OutNodeInterfaceExplicitLoopbackConfig(siteName, l3outName string) string {
	return testAccL3OutNodeInterfacesConfig(siteName, l3outName, `nodes = {
    "1/101" = {
      node_router_id = "192.0.2.254"
      use_router_id_as_loopback = false
      node_loopback_ip = "192.0.2.253"
      routed_interfaces = {
        "eth1/11" = {
          ipv4_address = "198.51.100.1/30"
          ipv6_address = "2001:db8:11::1/64"
          mac          = "02:00:00:00:00:11"
          mtu          = "inherit"
        }
      }
    }
  }`, "interface clears")
}

func testAccMSOL3OutNodeInterfaceClearIPv4Config(siteName, l3outName string) string {
	return testAccL3OutNodeInterfacesConfig(siteName, l3outName, `nodes = {
    "1/101" = {
      node_router_id = "192.0.2.254"
      use_router_id_as_loopback = false
      node_loopback_ip = "192.0.2.253"
      routed_interfaces = {
        "eth1/11" = {
          ipv4_address = ""
          ipv6_address = "2001:db8:11::1/64"
          mac          = "02:00:00:00:00:11"
          mtu          = "inherit"
        }
      }
    }
  }`, "interface clears")
}

func testAccMSOL3OutNodeInterfaceClearPTPDestinationsConfig(siteName, l3outName string) string {
	return testAccL3OutNodeInterfacesConfig(siteName, l3outName, `nodes = {
    "1/101" = {
      node_router_id = "192.0.2.254"
      use_router_id_as_loopback = false
      node_loopback_ip = "192.0.2.253"
      routed_interfaces = {
        "eth1/11" = {
          ipv4_address = ""
          ipv6_address = "2001:db8:11::1/64"
          mac          = "02:00:00:00:00:11"
          mtu          = "inherit"
          ptp = { unicast_destinations = [] }
        }
      }
    }
  }`, "interface clears")
}

func testAccMSOL3OutNodeInterfacesInvalidVLANConfig(siteName, l3outName string) string {
	return testAccL3OutNodeInterfacesConfig(siteName, l3outName, `nodes = {
    "1/101" = { routed_subinterfaces = { "eth1/2.vlan4095" = {} } }
  }`, "invalid VLAN")
}

func testAccMSOL3OutNodeInterfacesInvalidVNIConfig(siteName, l3outName string) string {
	return testAccL3OutNodeInterfacesConfig(siteName, l3outName, `nodes = {
    "1/101" = { floating_svi_interfaces = { "vxlan4999" = {} } }
  }`, "invalid VNI")
}

func testAccMSOL3OutNodeInterfacesConfiguredNodeIDConfig(siteName, l3outName string) string {
	return testAccL3OutNodeInterfacesConfig(siteName, l3outName, `nodes = {
    "1/101" = { node_id = 101 }
  }`, "invalid computed input")
}

func testAccMSOL3OutNodeInterfacesConfiguredEncapsulationConfig(siteName, l3outName string) string {
	return testAccL3OutNodeInterfacesConfig(siteName, l3outName, `nodes = {
    "1/101" = {
      floating_svi_interfaces = { "vlan103" = { encapsulation = { value = 104 } } }
    }
  }`, "invalid computed encapsulation value")
}

func testAccMSOL3OutNodeInterfacesInvalidSecondaryIPConfig(siteName, l3outName string) string {
	return testAccL3OutNodeInterfacesConfig(siteName, l3outName, `nodes = {
    "1/101" = {
      routed_interfaces = { "eth1/11" = { secondary_ips = { "192.0.2.1/33" = {} } } }
    }
  }`, "invalid secondary IP")
}

func TestAccMSOL3OutNodeChannels(t *testing.T) {
	site, name := testAccSiteName(), testAccResourceName("terraform_l3out_channels")

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccProviderPreCheck(t)
			testAccVersionCheck(t, "4.4")
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				PreConfig: func() { fmt.Println("Test: Create an L3Out with PC and VPC UUIDs from the same apply") },
				Config:    testAccMSOL3OutNodeChannelsCreateConfig(site, name),
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccCheckL3OutPCInterface(),
					testAccCheckL3OutVPCInterface("1"),
				),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
			{
				PreConfig: func() { fmt.Println("Test: Clear VPC SVI side B secondary IPs while retaining side A") },
				Config:    testAccMSOL3OutNodeChannelsClearSideBConfig(site, name),
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccCheckL3OutPCInterface(),
					testAccCheckL3OutVPCInterface("0"),
				),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
			{
				PreConfig: func() { fmt.Println("Test: Reject removing a node required by a retained VPC SVI on apply") },
				Config:    testAccMSOL3OutNodeChannelsWithoutSideBConfig(site, name),
				ExpectError: regexp.MustCompile(
					`(?s)L3Out node is required by an interface.*Node "1/102" is required by interface`,
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Remove the VPC SVI and side-B node while preserving the PC") },
				Config:    testAccMSOL3OutNodeChannelsPCOnlyConfig(site, name),
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccCheckL3OutPCInterface(),
					resource.TestCheckResourceAttr("mso_l3out.test", "nodes.%", "1"),
					resource.TestCheckResourceAttr("mso_l3out.test", "nodes.1/101.svi_interfaces.%", "0"),
					resource.TestCheckResourceAttr("data.mso_l3out.nodes", "nodes.%", "1"),
					resource.TestCheckResourceAttr("data.mso_l3out.nodes", "nodes.1/101.svi_interfaces.%", "0"),
				),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
		},
	})
}

func testAccMSOL3OutNodeChannelsCreateConfig(siteName, l3outName string) string {
	return testAccL3OutNodeChannelsConfig(siteName, l3outName, `nodes = {
    "1/101" = {
      node_router_id = "192.0.2.254"
      routed_interfaces = {
        "pc.${mso_fabric_resource_policies_port_channel_interface.l3out_test.uuid}" = {
          ipv4_address = "192.0.2.1/30"
          mac          = "02:00:00:00:00:11"
          mtu          = "inherit"
        }
      }
      svi_interfaces = {
        "vpc.${mso_fabric_resource_policies_virtual_port_channel_interface.l3out_test.uuid}.vlan102" = {
          ipv4_address  = "192.0.2.9/29"
          mac           = "02:00:00:00:00:13"
          mtu           = "inherit"
          encapsulation = { scope = "local", mode = "trunk" }
          auto_state    = true
          secondary_ips = { "192.0.2.11/29" = {} }
          side_b = {
            ipv4_address = "192.0.2.10/29"
            secondary_ips = { "192.0.2.12/29" = {} }
          }
        }
      }
    }
    "1/102" = {
      node_router_id = "192.0.2.253"
    }
  }`, "PC and VPC interfaces")
}

func testAccMSOL3OutNodeChannelsClearSideBConfig(siteName, l3outName string) string {
	return testAccL3OutNodeChannelsConfig(siteName, l3outName, `nodes = {
    "1/101" = {
      node_router_id = "192.0.2.254"
      routed_interfaces = {
        "pc.${mso_fabric_resource_policies_port_channel_interface.l3out_test.uuid}" = {
          ipv4_address = "192.0.2.1/30"
          mac          = "02:00:00:00:00:11"
          mtu          = "inherit"
        }
      }
      svi_interfaces = {
        "vpc.${mso_fabric_resource_policies_virtual_port_channel_interface.l3out_test.uuid}.vlan102" = {
          ipv4_address  = "192.0.2.9/29"
          mac           = "02:00:00:00:00:13"
          mtu           = "inherit"
          encapsulation = { scope = "local", mode = "trunk" }
          auto_state    = true
          side_b = {
            ipv4_address = "192.0.2.10/29"
            secondary_ips = {}
          }
        }
      }
    }
    "1/102" = {
      node_router_id = "192.0.2.253"
    }
  }`, "VPC side B secondary IPs cleared")
}

func testAccMSOL3OutNodeChannelsWithoutSideBConfig(siteName, l3outName string) string {
	return testAccL3OutNodeChannelsConfig(siteName, l3outName, `nodes = {
    "1/101" = {
      node_router_id = "192.0.2.254"
      routed_interfaces = {
        "pc.${mso_fabric_resource_policies_port_channel_interface.l3out_test.uuid}" = {
          ipv4_address = "192.0.2.1/30"
          mac          = "02:00:00:00:00:11"
          mtu          = "inherit"
        }
      }
      svi_interfaces = {
        "vpc.${mso_fabric_resource_policies_virtual_port_channel_interface.l3out_test.uuid}.vlan102" = {
          ipv4_address  = "192.0.2.9/29"
          mac           = "02:00:00:00:00:13"
          mtu           = "inherit"
          encapsulation = { scope = "local", mode = "trunk" }
          auto_state    = true
          side_b = {
            ipv4_address = "192.0.2.10/29"
            secondary_ips = {}
          }
        }
      }
    }
  }`, "attempt to remove the required VPC node")
}

func testAccMSOL3OutNodeChannelsPCOnlyConfig(siteName, l3outName string) string {
	return testAccL3OutNodeChannelsConfig(siteName, l3outName, `nodes = {
    "1/101" = {
      node_router_id = "192.0.2.254"
      routed_interfaces = {
        "pc.${mso_fabric_resource_policies_port_channel_interface.l3out_test.uuid}" = {
          ipv4_address = "192.0.2.1/30"
          mac          = "02:00:00:00:00:11"
          mtu          = "inherit"
        }
      }
      svi_interfaces = {}
    }
  }`, "PC interface retained")
}

func testAccL3OutNodeChannelsConfig(site, name, nodes, description string) string {
	return testAccL3OutNodeInterfacesConfig(site, name, nodes, description) + `
resource "mso_fabric_policies_interface_setting" "l3out_test_portchannel" {
  template_id            = mso_template.l3out_fabric_policy.id
  name                   = "${local.l3out_name}_portchannel"
  type                   = "portchannel"
  port_channel_mode      = "lacp_active"
  port_channel_min_links = 1
  port_channel_max_links = 16
}

resource "mso_template" "l3out_fabric_resource" {
  template_name = "${local.l3out_name}_fabric_resource"
  template_type = "fabric_resource"
  sites         = [data.mso_site.l3out_test.id]
}

resource "mso_fabric_resource_policies_port_channel_interface" "l3out_test" {
  template_id                 = mso_template.l3out_fabric_resource.id
  name                        = "${local.l3out_name}_pc"
  node                        = "101"
  interfaces                  = ["1/20"]
  interface_policy_group_uuid = mso_fabric_policies_interface_setting.l3out_test_portchannel.uuid
}

resource "mso_fabric_resource_policies_virtual_port_channel_interface" "l3out_test" {
  template_id                 = mso_template.l3out_fabric_resource.id
  name                        = "${local.l3out_name}_vpc"
  node_1                      = "101"
  node_2                      = "102"
  node_1_interfaces           = ["1/21"]
  node_2_interfaces           = ["1/21"]
  interface_policy_group_uuid = mso_fabric_policies_interface_setting.l3out_test_portchannel.uuid

  depends_on = [mso_fabric_resource_policies_port_channel_interface.l3out_test]
}
`
}

func testAccCheckL3OutPCInterface() resource.TestCheckFunc {
	const pcAddress = "mso_fabric_resource_policies_port_channel_interface.l3out_test"
	return func(state *terraform.State) error {
		pc := state.RootModule().Resources[pcAddress]
		if pc == nil || pc.Primary == nil || pc.Primary.Attributes["uuid"] == "" {
			return fmt.Errorf("missing UUID for %s", pcAddress)
		}
		key := "nodes.1/101.routed_interfaces.pc." + pc.Primary.Attributes["uuid"]
		for _, address := range []string{"mso_l3out.test", "data.mso_l3out.nodes"} {
			check := resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(address, "nodes.1/101.routed_interfaces.%", "1"),
				resource.TestCheckResourceAttrPair(address, key+".path_ref", pcAddress, "uuid"),
				resource.TestCheckResourceAttr(address, key+".path_type", "pc"),
				resource.TestCheckResourceAttr(address, key+".pod_id", "1"),
				resource.TestCheckResourceAttr(address, key+".node_id", "101"),
				resource.TestCheckResourceAttr(address, key+".ipv4_address", "192.0.2.1/30"),
			)
			if err := check(state); err != nil {
				return err
			}
		}
		return nil
	}
}

func testAccCheckL3OutVPCInterface(sideBSecondaryCount string) resource.TestCheckFunc {
	const vpcAddress = "mso_fabric_resource_policies_virtual_port_channel_interface.l3out_test"
	return func(state *terraform.State) error {
		vpc := state.RootModule().Resources[vpcAddress]
		if vpc == nil || vpc.Primary == nil || vpc.Primary.Attributes["uuid"] == "" {
			return fmt.Errorf("missing UUID for %s", vpcAddress)
		}
		key := "nodes.1/101.svi_interfaces.vpc." + vpc.Primary.Attributes["uuid"] + ".vlan102"
		for _, address := range []string{"mso_l3out.test", "data.mso_l3out.nodes"} {
			checks := []resource.TestCheckFunc{
				resource.TestCheckResourceAttr(address, "nodes.%", "2"),
				resource.TestCheckResourceAttr(address, "nodes.1/101.svi_interfaces.%", "1"),
				resource.TestCheckResourceAttrPair(address, key+".path_ref", vpcAddress, "uuid"),
				resource.TestCheckResourceAttr(address, key+".path_type", "vpc"),
				resource.TestCheckResourceAttr(address, key+".node_id", "101"),
				resource.TestCheckResourceAttr(address, key+".ipv4_address", "192.0.2.9/29"),
				resource.TestCheckResourceAttr(address, key+".encapsulation.type", "vlan"),
				resource.TestCheckResourceAttr(address, key+".encapsulation.value", "102"),
				resource.TestCheckResourceAttr(address, key+".secondary_ips.%", "1"),
				resource.TestCheckResourceAttr(address, key+".secondary_ips.192.0.2.11/29.address", "192.0.2.11/29"),
				resource.TestCheckResourceAttr(address, key+".side_b.pod_id", "1"),
				resource.TestCheckResourceAttr(address, key+".side_b.node_id", "102"),
				resource.TestCheckResourceAttr(address, key+".side_b.ipv4_address", "192.0.2.10/29"),
				resource.TestCheckResourceAttr(address, key+".side_b.secondary_ips.%", sideBSecondaryCount),
			}
			if sideBSecondaryCount == "1" {
				checks = append(checks, resource.TestCheckResourceAttr(
					address, key+".side_b.secondary_ips.192.0.2.12/29.address", "192.0.2.12/29",
				))
			}
			if err := resource.ComposeAggregateTestCheckFunc(checks...)(state); err != nil {
				return err
			}
		}
		return nil
	}
}

func TestAccMSOL3OutFloatingSVIPaths(t *testing.T) {
	site, name := testAccSiteName(), testAccResourceName("terraform_l3out_floating_paths")
	physicalDomain := name + "_path_domain"
	var templateID, l3outUUID string
	physicalPath := tfjsonpath.New("nodes").AtMapKey("1/101").AtMapKey("floating_svi_interfaces").
		AtMapKey("vlan103").AtMapKey("path_attributes").AtMapKey("physical")
	const physicalAttr = "nodes.1/101.floating_svi_interfaces.vlan103.path_attributes.physical"
	domainAttr := physicalAttr + "." + physicalDomain

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccProviderPreCheck(t)
			testAccVersionCheck(t, "4.4")
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				PreConfig: func() { fmt.Println("Test: Deploy the physical domain") },
				Config:    testAccMSOL3OutFloatingSVIDeployDomainConfig(site, name),
				Check:     testAccCaptureResourceIdentifiers("mso_l3out.test", &templateID, &l3outUUID),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Read an inline physical domain path and secondary IP on a floating SVI")
					if err := testAccWaitForL3OutFloatingDomain(t.Context(), templateID, l3outUUID, physicalDomain); err != nil {
						t.Fatal(err)
					}
				},
				Config: testAccMSOL3OutFloatingSVIAddDomainPathConfig(site, name),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out.test", domainAttr+".domain", physicalDomain),
					resource.TestCheckResourceAttr("mso_l3out.test", domainAttr+".domain_type", "physical"),
					resource.TestCheckResourceAttr(
						"data.mso_l3out.nodes", domainAttr+".secondary_ips.198.51.100.3/24.address", "198.51.100.3/24",
					),
				),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
			{
				PreConfig: func() { fmt.Println("Test: Clear a floating SVI's domain paths while retaining the interface") },
				Config:    testAccMSOL3OutFloatingSVIClearDomainPathsConfig(site, name),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("data.mso_l3out.nodes", physicalPath, knownvalue.MapExact(nil)),
				},
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
		},
	})
}

// NDO deployment completion can precede fabric convergence. Probe the actual
// domain reference on the test-owned SVI through NDO, then remove the probe
// before Terraform applies the real configuration.
func testAccWaitForL3OutFloatingDomain(parent context.Context, templateID, l3outUUID, domain string) error {
	api := testAccAPIClient()
	ctx, cancel := context.WithTimeout(parent, 75*time.Second)
	defer cancel()
	endpoint := ndoapi.TemplateEndpoint(templateID)
	domainDN := "uni/phys-" + domain
	unavailable := "physical domain " + domainDN + " does not exist on the fabric"
	for {
		path, entries, err := testAccReadL3OutFloatingPaths(ctx, api, templateID, l3outUUID)
		if err != nil {
			return err
		}
		if len(entries) != 0 {
			return fmt.Errorf("expected no domain paths on the floating SVI before probing %q", domainDN)
		}
		probe := map[string]any{
			"domainType": "physicalDomain", "domain": domainDN, "primaryAddressV4": "198.51.100.2/24",
		}
		status, err := testAccPatchL3OutFloatingPath(ctx, api, endpoint, ndoapi.NewPatchPayload(
			"add", path, []map[string]any{probe},
		))
		if err == nil {
			break
		}
		if status != http.StatusBadRequest || !strings.Contains(err.Error(), unavailable) {
			return fmt.Errorf("probe floating SVI domain %q: %w", domainDN, err)
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("NDO could not resolve the deployed domain %q within 75 seconds: %w", domainDN, err)
		case <-time.After(3 * time.Second):
		}
	}

	cleanupCtx, cancelCleanup := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelCleanup()
	path, entries, err := testAccReadL3OutFloatingPaths(cleanupCtx, api, templateID, l3outUUID)
	if err != nil {
		return err
	}
	if len(entries) != 1 {
		return fmt.Errorf("expected exactly one probe path on the floating SVI, got %d", len(entries))
	}
	probe, ok := entries[0].(map[string]any)
	if !ok || probe["domain"] != domainDN || probe["domainType"] != "physicalDomain" {
		return fmt.Errorf("floating SVI path does not match probe domain %q", domainDN)
	}
	if _, err := testAccPatchL3OutFloatingPath(
		cleanupCtx, api, endpoint, ndoapi.NewRemovePatchPayload(path+"/0"),
	); err != nil {
		return fmt.Errorf("remove floating SVI domain probe %q: %w", domainDN, err)
	}
	_, entries, err = testAccReadL3OutFloatingPaths(cleanupCtx, api, templateID, l3outUUID)
	if err != nil {
		return err
	}
	if len(entries) != 0 {
		return fmt.Errorf("floating SVI domain probe %q remains after cleanup", domainDN)
	}
	return nil
}

func testAccReadL3OutFloatingPaths(
	ctx context.Context, api *client.Client, templateID, l3outUUID string,
) (string, []any, error) {
	request, err := api.MakeRestRequest(http.MethodGet, ndoapi.TemplateEndpoint(templateID), nil, true)
	if err != nil {
		return "", nil, err
	}
	response, httpResponse, err := api.Do(request.WithContext(ctx))
	if err != nil {
		return "", nil, err
	}
	if httpResponse == nil || httpResponse.StatusCode != http.StatusOK {
		return "", nil, fmt.Errorf("could not read the L3Out template for the floating SVI domain probe")
	}
	template, err := ndoapi.TemplateFromResponse(templateID, response)
	if err != nil {
		return "", nil, err
	}
	l3out, err := template.FindRequired(models.NewL3OutPath(l3outUUID, ""))
	if err != nil {
		return "", nil, err
	}
	interfaces, _, err := ndoapi.ListField(l3out.Object, "floatingSviInterfaces", ndoapi.RequiredField)
	if err != nil {
		return "", nil, err
	}
	if len(interfaces) != 1 {
		return "", nil, fmt.Errorf("expected one test floating SVI, got %d", len(interfaces))
	}
	floating, ok := interfaces[0].(map[string]any)
	if !ok || floating["pathType"] != "anchorNode" || floating["podID"] != "1" || floating["nodeID"] != "101" {
		return "", nil, fmt.Errorf("floating SVI does not match the probe's anchor node")
	}
	encap, _, err := ndoapi.MapField(floating, "encap", ndoapi.RequiredField)
	if err != nil {
		return "", nil, err
	}
	vlan, _, err := ndoapi.Int64Field(encap, "value", ndoapi.RequiredField)
	if err != nil {
		return "", nil, err
	}
	if encap["encapType"] != "vlan" || vlan != 103 {
		return "", nil, fmt.Errorf("floating SVI does not match the probe's VLAN")
	}
	svi, _, err := ndoapi.MapField(floating, "svi", ndoapi.RequiredField)
	if err != nil {
		return "", nil, err
	}
	paths, _, err := ndoapi.ListField(svi, "floatingPathAttributes", ndoapi.OptionalField)
	return l3out.PatchPath() + "/floatingSviInterfaces/0/svi/floatingPathAttributes", paths, err
}

func testAccPatchL3OutFloatingPath(
	ctx context.Context, api *client.Client, endpoint string, payload *ndoapi.PatchPayload,
) (int, error) {
	value, err := payload.ToMap()
	if err != nil {
		return 0, err
	}
	body := container.New()
	body.Array()
	body.ArrayAppend(value)
	request, err := api.MakeRestRequest(http.MethodPatch, endpoint, body, true)
	if err != nil {
		return 0, err
	}
	response, httpResponse, err := api.Do(request.WithContext(ctx))
	status := http.StatusNoContent
	if httpResponse != nil {
		status = httpResponse.StatusCode
	}
	if err != nil {
		return status, err
	}
	if response != nil {
		err = client.CheckForErrors(response, http.MethodPatch)
	}
	if err == nil && (status < 200 || status >= 300) {
		err = fmt.Errorf("NDO rejected the floating SVI domain probe with HTTP %d", status)
	}
	return status, err
}

func testAccMSOL3OutFloatingSVIDeployDomainConfig(siteName, l3outName string) string {
	return testAccL3OutFloatingSVIPathsConfig(siteName, l3outName, "")
}

func testAccMSOL3OutFloatingSVIAddDomainPathConfig(siteName, l3outName string) string {
	return testAccL3OutFloatingSVIPathsConfig(siteName, l3outName, `path_attributes = {
          physical = {
            (mso_fabric_policies_physical_domain.l3out_paths.name) = {
              ipv4_address = "198.51.100.2/24"
              secondary_ips = { "198.51.100.3/24" = {} }
            }
          }
        }`)
}

func testAccMSOL3OutFloatingSVIClearDomainPathsConfig(siteName, l3outName string) string {
	return testAccL3OutFloatingSVIPathsConfig(siteName, l3outName, "path_attributes = {}")
}

func testAccL3OutFloatingSVIPathsConfig(siteName, l3outName, paths string) string {
	nodes := fmt.Sprintf(`nodes = {
    "1/101" = {
      node_router_id = "192.0.2.254"
      floating_svi_interfaces = {
        "vlan103" = {
          ipv4_address  = "198.51.100.1/24"
          mac           = "02:00:00:00:00:14"
          mtu           = "inherit"
          encapsulation = { scope = "local", mode = "trunk" }
          auto_state    = true
          %s
        }
      }
    }
  }
  depends_on = [mso_schema_template_deploy_ndo.l3out_paths]`, paths)
	return testAccL3OutNodeInterfacesConfig(siteName, l3outName, nodes, "floating SVI physical domain paths") + `
resource "mso_template" "l3out_paths" {
  template_name = "${local.l3out_name}_path_policies"
  template_type = "fabric_policy"
  sites         = [data.mso_site.l3out_test.id]
}

resource "mso_fabric_policies_vlan_pool" "l3out_paths" {
  template_id = mso_template.l3out_paths.id
  name        = "${local.l3out_name}_path_vlans"

  vlan_range {
    from = 100
    to   = 199
  }
}

resource "mso_fabric_policies_physical_domain" "l3out_paths" {
  template_id    = mso_template.l3out_paths.id
  name           = "${local.l3out_name}_path_domain"
  vlan_pool_uuid = mso_fabric_policies_vlan_pool.l3out_paths.uuid
}

resource "mso_schema_template_deploy_ndo" "l3out_paths" {
  template_id         = mso_fabric_policies_physical_domain.l3out_paths.template_id
  template_type       = "fabric_policy"
  site_ids            = [data.mso_site.l3out_test.id]
  undeploy_on_destroy = true
  force_apply         = ""
}
`
}

func testAccL3OutNodeInterfacesConfig(siteName, l3outName, nodes, description string) string {
	return fmt.Sprintf(`%s
resource "mso_fabric_policies_vlan_pool" "l3out_interfaces" {
  template_id = mso_template.l3out_fabric_policy.id
  name        = "${local.l3out_name}_interface_vlans"

  vlan_range {
    from = 100
    to   = 199
  }
}

resource "mso_fabric_policies_l3_domain" "l3out_interfaces" {
  template_id    = mso_template.l3out_fabric_policy.id
  name           = "${local.l3out_name}_interface_domain"
  vlan_pool_uuid = mso_fabric_policies_vlan_pool.l3out_interfaces.uuid

  depends_on = [mso_fabric_policies_l3_domain.l3out_test_domain_2]
}

resource "mso_l3out" "test" {
  template_id = mso_template.l3out_test.id
  name        = local.l3out_name
  vrf_uuid    = mso_schema_template_vrf.l3out_test_vrf_1.uuid
  l3_domain   = mso_fabric_policies_l3_domain.l3out_interfaces.name
  description = %q
  %s
}

data "mso_l3out" "nodes" {
  template_id = mso_l3out.test.template_id
  name        = mso_l3out.test.name
}
`, testAccMSOL3OutPrerequisites(siteName, l3outName), description, nodes)
}

func TestAccMSOL3OutResource(t *testing.T) {
	siteName := testAccSiteName()
	l3outName := testAccResourceName("terraform_l3out")
	var templateID string
	var l3outUUID string

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccProviderPreCheck(t)
			testAccVersionCheck(t, "4.3")
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				PreConfig: func() { fmt.Println("Test: Create L3Out with direct configuration") },
				Config:    testAccMSOL3OutCreateConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccCaptureResourceIdentifiers("mso_l3out.test", &templateID, &l3outUUID),
					resource.TestCheckResourceAttr("mso_l3out.test", "name", l3outName),
					testAccCheckL3OutCompositeID("mso_l3out.test"),
					resource.TestCheckResourceAttr("mso_l3out.test", "description", "initial L3Out description"),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"l3_domain",
						"mso_fabric_policies_l3_domain.l3out_test_domain_1",
						"name",
					),
					resource.TestCheckResourceAttr("mso_l3out.test", "target_dscp", "af11"),
					resource.TestCheckResourceAttr("mso_l3out.test", "pim_enabled", "true"),
					resource.TestCheckResourceAttr("mso_l3out.test", "import_route_control_enabled", "true"),
					resource.TestCheckResourceAttrSet("mso_l3out.test", "vrf_uuid"),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Deploy standalone L3Out template") },
				Config: testAccMSOL3OutDeployConfig(
					testAccMSOL3OutCreateConfig(siteName, l3outName),
					"l3out_test",
				),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair(
						"mso_schema_template_deploy_ndo.l3out_test",
						"template_id",
						"mso_template.l3out_test",
						"id",
					),
					resource.TestCheckResourceAttr(
						"mso_schema_template_deploy_ndo.l3out_test",
						"template_type",
						"l3out",
					),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Undeploy standalone L3Out template") },
				Config:    testAccMSOL3OutCreateConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out.test", "name", l3outName),
					resource.TestCheckResourceAttrSet("mso_l3out.test", "uuid"),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Update L3Out direct configuration") },
				Config:    testAccMSOL3OutUpdateConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out.test", "description", "updated L3Out description"),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"l3_domain",
						"mso_fabric_policies_l3_domain.l3out_test_domain_2",
						"name",
					),
					resource.TestCheckResourceAttr("mso_l3out.test", "target_dscp", "expedited_forwarding"),
					resource.TestCheckResourceAttr("mso_l3out.test", "pim_enabled", "false"),
					resource.TestCheckResourceAttr("mso_l3out.test", "import_route_control_enabled", "false"),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Omit Optional+Computed attributes and preserve remote values") },
				Config:    testAccMSOL3OutOmitOptionalComputedConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out.test", "description", "updated L3Out description"),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"l3_domain",
						"mso_fabric_policies_l3_domain.l3out_test_domain_2",
						"name",
					),
					resource.TestCheckResourceAttr("mso_l3out.test", "target_dscp", "expedited_forwarding"),
					resource.TestCheckResourceAttr("mso_l3out.test", "pim_enabled", "false"),
					resource.TestCheckResourceAttr("mso_l3out.test", "import_route_control_enabled", "false"),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Clear direct string attributes and reset DSCP") },
				Config:    testAccMSOL3OutClearConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out.test", "description", ""),
					resource.TestCheckResourceAttr("mso_l3out.test", "l3_domain", ""),
					resource.TestCheckResourceAttr("mso_l3out.test", "target_dscp", "unspecified"),
					resource.TestCheckResourceAttr("mso_l3out.test", "pim_enabled", "false"),
					resource.TestCheckResourceAttr("mso_l3out.test", "import_route_control_enabled", "false"),
				),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Recreate L3Out after out-of-band deletion")
					testAccDeleteL3Out(t, templateID, l3outUUID)
				},
				Config: testAccMSOL3OutCreateConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccCaptureResourceIdentifiers("mso_l3out.test", &templateID, &l3outUUID),
					resource.TestCheckResourceAttr("mso_l3out.test", "name", l3outName),
					resource.TestCheckResourceAttr("mso_l3out.test", "description", "initial L3Out description"),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"l3_domain",
						"mso_fabric_policies_l3_domain.l3out_test_domain_1",
						"name",
					),
					resource.TestCheckResourceAttr("mso_l3out.test", "target_dscp", "af11"),
					resource.TestCheckResourceAttr("mso_l3out.test", "pim_enabled", "true"),
				),
			},
			{
				PreConfig:    func() { fmt.Println("Test: Import existing L3Out") },
				Config:       testAccMSOL3OutImportConfig(siteName, l3outName),
				ResourceName: "mso_l3out.test",
				ImportState:  true,
				ImportStateIdFunc: func(state *terraform.State) (string, error) {
					resourceState, ok := state.RootModule().Resources["mso_l3out.test"]
					if !ok {
						return "", fmt.Errorf("mso_l3out.test not found in Terraform state")
					}
					return fmt.Sprintf(
						"%s/%s",
						resourceState.Primary.Attributes["template_id"],
						resourceState.Primary.Attributes["uuid"],
					), nil
				},
				ImportStateVerify: true,
			},
			{
				PreConfig:       func() { fmt.Println("Test: Import existing L3Out by resource identity") },
				ResourceName:    "mso_l3out.test",
				ImportState:     true,
				ImportStateKind: resource.ImportBlockWithResourceIdentity,
				ImportStateCheck: func(states []*terraform.InstanceState) error {
					if len(states) != 1 {
						return fmt.Errorf("expected one imported L3Out, got %d", len(states))
					}
					attributes := states[0].Attributes
					if attributes["template_id"] != templateID || attributes["uuid"] != l3outUUID {
						return fmt.Errorf(
							"unexpected imported L3Out identity: %q/%q",
							attributes["template_id"],
							attributes["uuid"],
						)
					}
					return nil
				},
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Replace L3Out template and verify the original L3Out is deleted")
				},
				Config: testAccMSOL3OutForceNewConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccAssertResourceIDChanged("mso_l3out.test", &l3outUUID),
					testAccCheckL3OutDeleted(&templateID, &l3outUUID),
					resource.TestCheckResourceAttr("mso_l3out.test", "name", l3outName),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"template_id",
						"mso_template.l3out_test_replacement",
						"id",
					),
					resource.TestCheckResourceAttrSet("mso_l3out.test", "vrf_uuid"),
				),
			},
			{
				PreConfig:     func() { fmt.Println("Test: Reject invalid L3Out import ID") },
				ResourceName:  "mso_l3out.test",
				ImportState:   true,
				ImportStateId: "invalid-l3out-import-id",
				ExpectError: regexp.MustCompile(
					`The import ID must be in the form <template_id>/<l3out_uuid>`,
				),
			},
		},
	})
}

func testAccMSOL3OutCreateConfig(siteName, l3outName string) string {
	return fmt.Sprintf(`%s
resource "mso_l3out" "test" {
  template_id                  = mso_template.l3out_test.id
  name                         = local.l3out_name
  vrf_uuid                     = mso_schema_template_vrf.l3out_test_vrf_1.uuid
  description                  = "initial L3Out description"
  l3_domain                    = mso_fabric_policies_l3_domain.l3out_test_domain_1.name
  target_dscp                  = "af11"
  pim_enabled                  = true
  import_route_control_enabled = true
}
`, testAccMSOL3OutPrerequisites(siteName, l3outName))
}

func testAccMSOL3OutUpdateConfig(siteName, l3outName string) string {
	return fmt.Sprintf(`%s
resource "mso_l3out" "test" {
  template_id                  = mso_template.l3out_test.id
  name                         = local.l3out_name
  vrf_uuid                     = mso_schema_template_vrf.l3out_test_vrf_1.uuid
  description                  = "updated L3Out description"
  l3_domain                    = mso_fabric_policies_l3_domain.l3out_test_domain_2.name
  target_dscp                  = "expedited_forwarding"
  pim_enabled                  = false
  import_route_control_enabled = false
}
`, testAccMSOL3OutPrerequisites(siteName, l3outName))
}

func testAccMSOL3OutOmitOptionalComputedConfig(siteName, l3outName string) string {
	return fmt.Sprintf(`%s
resource "mso_l3out" "test" {
  template_id = mso_template.l3out_test.id
  name        = local.l3out_name
  vrf_uuid    = mso_schema_template_vrf.l3out_test_vrf_1.uuid
  pim_enabled = false
}
`, testAccMSOL3OutPrerequisites(siteName, l3outName))
}

func testAccMSOL3OutClearConfig(siteName, l3outName string) string {
	return fmt.Sprintf(`%s
resource "mso_l3out" "test" {
  template_id                  = mso_template.l3out_test.id
  name                         = local.l3out_name
  vrf_uuid                     = mso_schema_template_vrf.l3out_test_vrf_1.uuid
  description                  = ""
  l3_domain                    = ""
  target_dscp                  = "unspecified"
  pim_enabled                  = false
  import_route_control_enabled = false
}
`, testAccMSOL3OutPrerequisites(siteName, l3outName))
}

func testAccMSOL3OutImportConfig(siteName, l3outName string) string {
	return fmt.Sprintf(`%s
resource "mso_l3out" "test" {
  template_id = mso_template.l3out_test.id
  name        = local.l3out_name
  vrf_uuid    = mso_schema_template_vrf.l3out_test_vrf_1.uuid
  description = "updated L3Out description"
  l3_domain   = mso_fabric_policies_l3_domain.l3out_test_domain_2.name
  target_dscp = "expedited_forwarding"
  pim_enabled = false
}
`, testAccMSOL3OutPrerequisites(siteName, l3outName))
}

func testAccMSOL3OutForceNewConfig(siteName, l3outName string) string {
	return fmt.Sprintf(`%s
resource "mso_template" "l3out_test_replacement" {
  template_name = "${local.l3out_name}_replacement_template"
  template_type = "l3out"
  tenant_id     = mso_tenant.l3out_test.id
  sites         = [data.mso_site.l3out_test.id]
}

resource "mso_l3out" "test" {
  template_id = mso_template.l3out_test_replacement.id
  name        = local.l3out_name
  vrf_uuid    = mso_schema_template_vrf.l3out_test_vrf_2.uuid
}
`, testAccMSOL3OutPrerequisites(siteName, l3outName))
}

func testAccMSOL3OutDeployConfig(config, templateResource string) string {
	return fmt.Sprintf(`%s
resource "mso_schema_template_deploy_ndo" "l3out_test" {
  template_id         = mso_template.%s.id
  template_type       = "l3out"
  force_apply         = ""
  undeploy_on_destroy = true

  depends_on = [mso_l3out.test]
}
`, config, templateResource)
}

func TestAccMSOL3OutFullyConfigured(t *testing.T) {
	siteName := testAccSiteName()
	l3outName := testAccResourceName("terraform_l3out_fully_configured")
	var templateID, l3outUUID string

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccProviderPreCheck(t)
			testAccVersionCheck(t, "4.3")
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				PreConfig: func() {
					fmt.Println("Test: Create fully configured L3Out with both protocols and all route-map references")
				},
				Config: testAccMSOL3OutFullyConfiguredConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccCaptureResourceIdentifiers("mso_l3out.test", &templateID, &l3outUUID),
					testAccCheckL3OutCompositeID("mso_l3out.test"),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"template_id",
						"mso_template.l3out_test",
						"id",
					),
					resource.TestCheckResourceAttr("mso_l3out.test", "name", l3outName),
					resource.TestCheckResourceAttr("mso_l3out.test", "description", "fully configured L3Out"),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"vrf_uuid",
						"mso_schema_template_vrf.l3out_test_vrf_1",
						"uuid",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"l3_domain",
						"mso_fabric_policies_l3_domain.l3out_test_domain_1",
						"name",
					),
					resource.TestCheckResourceAttr("mso_l3out.test", "target_dscp", "expedited_forwarding"),
					resource.TestCheckResourceAttr("mso_l3out.test", "pim_enabled", "true"),
					resource.TestCheckResourceAttr("mso_l3out.test", "import_route_control_enabled", "true"),
					resource.TestCheckResourceAttr("mso_l3out.test", "bgp.enabled", "true"),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"bgp.route_dampening_ipv4_uuid",
						"mso_tenant_policies_route_map_policy_route_control.dampening_v4",
						"uuid",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"bgp.route_dampening_ipv6_uuid",
						"mso_tenant_policies_route_map_policy_route_control.dampening_v6",
						"uuid",
					),
					resource.TestCheckResourceAttr("mso_l3out.test", "ospf.enabled", "true"),
					resource.TestCheckResourceAttr("mso_l3out.test", "ospf.area_id", "0.0.0.10"),
					resource.TestCheckResourceAttr("mso_l3out.test", "ospf.area_type", "regular"),
					resource.TestCheckResourceAttr("mso_l3out.test", "ospf.cost", "10"),
					resource.TestCheckResourceAttr("mso_l3out.test", "ospf.send_redistributed_lsa", "true"),
					resource.TestCheckResourceAttr("mso_l3out.test", "ospf.originate_summary_lsa", "true"),
					resource.TestCheckResourceAttr(
						"mso_l3out.test",
						"ospf.suppress_forwarding_address_in_translated_lsa",
						"true",
					),
					resource.TestCheckResourceAttr("mso_l3out.test", "ospf.originate_default_route_always", "false"),
					resource.TestCheckResourceAttr("mso_l3out.test", "originate_default_route", "in_addition"),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"route_maps.outbound_uuid",
						"mso_tenant_policies_route_map_policy_route_control.outbound",
						"uuid",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"route_maps.interleak_uuid",
						"mso_tenant_policies_route_map_policy_route_control.interleak",
						"uuid",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"route_maps.static_route_redistribution_uuid",
						"mso_tenant_policies_route_map_policy_route_control.static",
						"uuid",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"route_maps.connected_route_redistribution_uuid",
						"mso_tenant_policies_route_map_policy_route_control.connected",
						"uuid",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"route_maps.attached_host_route_redistribution_uuid",
						"mso_tenant_policies_route_map_policy_route_control.attached",
						"uuid",
					),
					testAccCheckL3OutRoutingProtocol(&templateID, &l3outUUID, "bgpOspf"),
				),
			},
			{
				SkipFunc: func() (bool, error) {
					result, err := testAccAPIClient().CompareVersion("5.1")
					if err != nil || result > 0 {
						return result > 0, err
					}
					fmt.Println("Test: Configure route-map match rules, set rules and contexts")
					return false, nil
				},
				Config: testAccMSOL3OutFullyConfiguredWithRouteMapRulesConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					func(state *terraform.State) error {
						l3out := state.RootModule().Resources["mso_l3out.test"]
						if l3out == nil || l3out.Primary == nil || l3out.Primary.Attributes["uuid"] != l3outUUID {
							return fmt.Errorf("L3Out UUID changed while configuring route-map rules")
						}
						return nil
					},
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"route_maps.outbound_uuid",
						"mso_tenant_policies_route_map_policy_route_control.outbound",
						"uuid",
					),
					resource.TestCheckResourceAttrPair(
						"mso_tenant_policies_route_map_policy_route_control_context.outbound",
						"route_map_policy_uuid",
						"mso_tenant_policies_route_map_policy_route_control.outbound",
						"uuid",
					),
					resource.TestCheckResourceAttr(
						"mso_tenant_policies_route_map_policy_route_control_context.outbound",
						"match_rule_uuids.#",
						"1",
					),
					resource.TestCheckTypeSetElemAttrPair(
						"mso_tenant_policies_route_map_policy_route_control_context.outbound",
						"match_rule_uuids.*",
						"mso_tenant_policies_match_rule_policy.outbound",
						"uuid",
					),
					resource.TestCheckResourceAttr(
						"mso_tenant_policies_route_map_policy_route_control_context.outbound",
						"action",
						"permit",
					),
					resource.TestCheckResourceAttr(
						"mso_tenant_policies_route_map_policy_route_control_context.outbound",
						"order",
						"0",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"route_maps.interleak_uuid",
						"mso_tenant_policies_route_map_policy_route_control.interleak",
						"uuid",
					),
					resource.TestCheckResourceAttrPair(
						"mso_tenant_policies_route_map_policy_route_control_context.interleak",
						"route_map_policy_uuid",
						"mso_tenant_policies_route_map_policy_route_control.interleak",
						"uuid",
					),
					resource.TestCheckResourceAttr(
						"mso_tenant_policies_route_map_policy_route_control_context.interleak",
						"match_rule_uuids.#",
						"1",
					),
					resource.TestCheckTypeSetElemAttrPair(
						"mso_tenant_policies_route_map_policy_route_control_context.interleak",
						"match_rule_uuids.*",
						"mso_tenant_policies_match_rule_policy.interleak",
						"uuid",
					),
					resource.TestCheckResourceAttr(
						"mso_tenant_policies_route_map_policy_route_control_context.interleak",
						"action",
						"permit",
					),
					resource.TestCheckResourceAttr(
						"mso_tenant_policies_route_map_policy_route_control_context.interleak",
						"order",
						"0",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"route_maps.static_route_redistribution_uuid",
						"mso_tenant_policies_route_map_policy_route_control.static",
						"uuid",
					),
					resource.TestCheckResourceAttrPair(
						"mso_tenant_policies_route_map_policy_route_control_context.static",
						"route_map_policy_uuid",
						"mso_tenant_policies_route_map_policy_route_control.static",
						"uuid",
					),
					resource.TestCheckResourceAttr(
						"mso_tenant_policies_route_map_policy_route_control_context.static",
						"match_rule_uuids.#",
						"1",
					),
					resource.TestCheckTypeSetElemAttrPair(
						"mso_tenant_policies_route_map_policy_route_control_context.static",
						"match_rule_uuids.*",
						"mso_tenant_policies_match_rule_policy.static",
						"uuid",
					),
					resource.TestCheckResourceAttr(
						"mso_tenant_policies_route_map_policy_route_control_context.static",
						"action",
						"permit",
					),
					resource.TestCheckResourceAttr(
						"mso_tenant_policies_route_map_policy_route_control_context.static",
						"order",
						"0",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"route_maps.connected_route_redistribution_uuid",
						"mso_tenant_policies_route_map_policy_route_control.connected",
						"uuid",
					),
					resource.TestCheckResourceAttrPair(
						"mso_tenant_policies_route_map_policy_route_control_context.connected",
						"route_map_policy_uuid",
						"mso_tenant_policies_route_map_policy_route_control.connected",
						"uuid",
					),
					resource.TestCheckResourceAttr(
						"mso_tenant_policies_route_map_policy_route_control_context.connected",
						"match_rule_uuids.#",
						"1",
					),
					resource.TestCheckTypeSetElemAttrPair(
						"mso_tenant_policies_route_map_policy_route_control_context.connected",
						"match_rule_uuids.*",
						"mso_tenant_policies_match_rule_policy.connected",
						"uuid",
					),
					resource.TestCheckResourceAttr(
						"mso_tenant_policies_route_map_policy_route_control_context.connected",
						"action",
						"permit",
					),
					resource.TestCheckResourceAttr(
						"mso_tenant_policies_route_map_policy_route_control_context.connected",
						"order",
						"0",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"route_maps.attached_host_route_redistribution_uuid",
						"mso_tenant_policies_route_map_policy_route_control.attached",
						"uuid",
					),
					resource.TestCheckResourceAttrPair(
						"mso_tenant_policies_route_map_policy_route_control_context.attached",
						"route_map_policy_uuid",
						"mso_tenant_policies_route_map_policy_route_control.attached",
						"uuid",
					),
					resource.TestCheckResourceAttr(
						"mso_tenant_policies_route_map_policy_route_control_context.attached",
						"match_rule_uuids.#",
						"1",
					),
					resource.TestCheckTypeSetElemAttrPair(
						"mso_tenant_policies_route_map_policy_route_control_context.attached",
						"match_rule_uuids.*",
						"mso_tenant_policies_match_rule_policy.attached",
						"uuid",
					),
					resource.TestCheckResourceAttr(
						"mso_tenant_policies_route_map_policy_route_control_context.attached",
						"action",
						"permit",
					),
					resource.TestCheckResourceAttr(
						"mso_tenant_policies_route_map_policy_route_control_context.attached",
						"order",
						"0",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"bgp.route_dampening_ipv4_uuid",
						"mso_tenant_policies_route_map_policy_route_control.dampening_v4",
						"uuid",
					),
					resource.TestCheckResourceAttrPair(
						"mso_tenant_policies_route_map_policy_route_control_context.dampening_v4",
						"route_map_policy_uuid",
						"mso_tenant_policies_route_map_policy_route_control.dampening_v4",
						"uuid",
					),
					resource.TestCheckResourceAttr(
						"mso_tenant_policies_route_map_policy_route_control_context.dampening_v4",
						"match_rule_uuids.#",
						"1",
					),
					resource.TestCheckTypeSetElemAttrPair(
						"mso_tenant_policies_route_map_policy_route_control_context.dampening_v4",
						"match_rule_uuids.*",
						"mso_tenant_policies_match_rule_policy.dampening_v4",
						"uuid",
					),
					resource.TestCheckResourceAttr(
						"mso_tenant_policies_route_map_policy_route_control_context.dampening_v4",
						"action",
						"permit",
					),
					resource.TestCheckResourceAttr(
						"mso_tenant_policies_route_map_policy_route_control_context.dampening_v4",
						"order",
						"0",
					),
					resource.TestCheckResourceAttrPair(
						"mso_tenant_policies_route_map_policy_route_control_context.dampening_v4",
						"set_rule_uuid",
						"mso_tenant_policies_set_rule_policy.dampening_v4",
						"uuid",
					),
					resource.TestCheckTypeSetElemNestedAttrs(
						"mso_tenant_policies_match_rule_policy.dampening_v4",
						"match_prefix.*",
						map[string]string{"prefix": "203.0.113.0/24"},
					),
					resource.TestCheckResourceAttr(
						"mso_tenant_policies_set_rule_policy.dampening_v4",
						"set_dampening.0.half_life",
						"15",
					),
					resource.TestCheckResourceAttr(
						"mso_tenant_policies_set_rule_policy.dampening_v4",
						"set_dampening.0.reuse_limit",
						"750",
					),
					resource.TestCheckResourceAttr(
						"mso_tenant_policies_set_rule_policy.dampening_v4",
						"set_dampening.0.suppress_limit",
						"2000",
					),
					resource.TestCheckResourceAttr(
						"mso_tenant_policies_set_rule_policy.dampening_v4",
						"set_dampening.0.max_suppress_time",
						"60",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"bgp.route_dampening_ipv6_uuid",
						"mso_tenant_policies_route_map_policy_route_control.dampening_v6",
						"uuid",
					),
					resource.TestCheckResourceAttrPair(
						"mso_tenant_policies_route_map_policy_route_control_context.dampening_v6",
						"route_map_policy_uuid",
						"mso_tenant_policies_route_map_policy_route_control.dampening_v6",
						"uuid",
					),
					resource.TestCheckResourceAttr(
						"mso_tenant_policies_route_map_policy_route_control_context.dampening_v6",
						"match_rule_uuids.#",
						"1",
					),
					resource.TestCheckTypeSetElemAttrPair(
						"mso_tenant_policies_route_map_policy_route_control_context.dampening_v6",
						"match_rule_uuids.*",
						"mso_tenant_policies_match_rule_policy.dampening_v6",
						"uuid",
					),
					resource.TestCheckResourceAttr(
						"mso_tenant_policies_route_map_policy_route_control_context.dampening_v6",
						"action",
						"permit",
					),
					resource.TestCheckResourceAttr(
						"mso_tenant_policies_route_map_policy_route_control_context.dampening_v6",
						"order",
						"0",
					),
					resource.TestCheckResourceAttrPair(
						"mso_tenant_policies_route_map_policy_route_control_context.dampening_v6",
						"set_rule_uuid",
						"mso_tenant_policies_set_rule_policy.dampening_v6",
						"uuid",
					),
					resource.TestCheckTypeSetElemNestedAttrs(
						"mso_tenant_policies_match_rule_policy.dampening_v6",
						"match_prefix.*",
						map[string]string{"prefix": "2001:db8:10::/48"},
					),
					resource.TestCheckResourceAttr(
						"mso_tenant_policies_set_rule_policy.dampening_v6",
						"set_dampening.0.half_life",
						"15",
					),
					resource.TestCheckResourceAttr(
						"mso_tenant_policies_set_rule_policy.dampening_v6",
						"set_dampening.0.reuse_limit",
						"750",
					),
					resource.TestCheckResourceAttr(
						"mso_tenant_policies_set_rule_policy.dampening_v6",
						"set_dampening.0.suppress_limit",
						"2000",
					),
					resource.TestCheckResourceAttr(
						"mso_tenant_policies_set_rule_policy.dampening_v6",
						"set_dampening.0.max_suppress_time",
						"60",
					),
				),
			},
		},
	})
}

func testAccMSOL3OutFullyConfiguredConfig(siteName, l3outName string) string {
	return fmt.Sprintf(`%s%s
resource "mso_l3out" "test" {
  template_id                  = mso_template.l3out_test.id
  name                         = local.l3out_name
  vrf_uuid                     = mso_schema_template_vrf.l3out_test_vrf_1.uuid
  description                  = "fully configured L3Out"
  l3_domain                    = mso_fabric_policies_l3_domain.l3out_test_domain_1.name
  target_dscp                  = "expedited_forwarding"
  pim_enabled                  = true
  import_route_control_enabled = true
  originate_default_route      = "in_addition"

  bgp = {
    enabled                   = true
    route_dampening_ipv4_uuid = mso_tenant_policies_route_map_policy_route_control.dampening_v4.uuid
    route_dampening_ipv6_uuid = mso_tenant_policies_route_map_policy_route_control.dampening_v6.uuid
  }

  ospf = {
    enabled                                       = true
    area_id                                       = "0.0.0.10"
    area_type                                     = "regular"
    cost                                          = 10
    send_redistributed_lsa                        = true
    originate_summary_lsa                         = true
    suppress_forwarding_address_in_translated_lsa = true
    originate_default_route_always                = false
  }

  route_maps = {
    outbound_uuid                           = mso_tenant_policies_route_map_policy_route_control.outbound.uuid
    interleak_uuid                          = mso_tenant_policies_route_map_policy_route_control.interleak.uuid
    static_route_redistribution_uuid        = mso_tenant_policies_route_map_policy_route_control.static.uuid
    connected_route_redistribution_uuid     = mso_tenant_policies_route_map_policy_route_control.connected.uuid
    attached_host_route_redistribution_uuid = mso_tenant_policies_route_map_policy_route_control.attached.uuid
  }
}
`, testAccMSOL3OutPrerequisites(siteName, l3outName), testAccMSOL3OutRouteMapPolicyPrerequisites())
}

func testAccMSOL3OutFullyConfiguredWithRouteMapRulesConfig(siteName, l3outName string) string {
	return fmt.Sprintf(`%s
resource "mso_tenant_policies_match_rule_policy" "outbound" {
  template_id = mso_template.l3out_test_route_map_policies.id
  name        = "${local.l3out_name}_outbound_match"

  match_prefix {
    prefix = "203.0.113.0/24"
  }
}

resource "mso_tenant_policies_route_map_policy_route_control_context" "outbound" {
  template_id           = mso_template.l3out_test_route_map_policies.id
  route_map_policy_uuid = mso_tenant_policies_route_map_policy_route_control.outbound.uuid
  name                  = "outbound_context"
  order                 = 0
  action                = "permit"
  match_rule_uuids      = [mso_tenant_policies_match_rule_policy.outbound.uuid]
}

resource "mso_tenant_policies_match_rule_policy" "interleak" {
  template_id = mso_template.l3out_test_route_map_policies.id
  name        = "${local.l3out_name}_interleak_match"

  match_prefix {
    prefix = "10.10.0.0/16"
  }

  # Prevent concurrent match-rule deletes from using stale NDO array indices.
  depends_on = [mso_tenant_policies_match_rule_policy.outbound]
}

resource "mso_tenant_policies_route_map_policy_route_control_context" "interleak" {
  template_id           = mso_template.l3out_test_route_map_policies.id
  route_map_policy_uuid = mso_tenant_policies_route_map_policy_route_control.interleak.uuid
  name                  = "interleak_context"
  order                 = 0
  action                = "permit"
  match_rule_uuids      = [mso_tenant_policies_match_rule_policy.interleak.uuid]
}

resource "mso_tenant_policies_match_rule_policy" "static" {
  template_id = mso_template.l3out_test_route_map_policies.id
  name        = "${local.l3out_name}_static_match"

  match_prefix {
    prefix = "198.51.100.0/24"
  }

  # Prevent concurrent match-rule deletes from using stale NDO array indices.
  depends_on = [mso_tenant_policies_match_rule_policy.interleak]
}

resource "mso_tenant_policies_route_map_policy_route_control_context" "static" {
  template_id           = mso_template.l3out_test_route_map_policies.id
  route_map_policy_uuid = mso_tenant_policies_route_map_policy_route_control.static.uuid
  name                  = "static_context"
  order                 = 0
  action                = "permit"
  match_rule_uuids      = [mso_tenant_policies_match_rule_policy.static.uuid]
}

resource "mso_tenant_policies_match_rule_policy" "connected" {
  template_id = mso_template.l3out_test_route_map_policies.id
  name        = "${local.l3out_name}_connected_match"

  match_prefix {
    prefix = "192.0.2.0/24"
  }

  # Prevent concurrent match-rule deletes from using stale NDO array indices.
  depends_on = [mso_tenant_policies_match_rule_policy.static]
}

resource "mso_tenant_policies_route_map_policy_route_control_context" "connected" {
  template_id           = mso_template.l3out_test_route_map_policies.id
  route_map_policy_uuid = mso_tenant_policies_route_map_policy_route_control.connected.uuid
  name                  = "connected_context"
  order                 = 0
  action                = "permit"
  match_rule_uuids      = [mso_tenant_policies_match_rule_policy.connected.uuid]
}

resource "mso_tenant_policies_match_rule_policy" "attached" {
  template_id = mso_template.l3out_test_route_map_policies.id
  name        = "${local.l3out_name}_attached_match"

  match_prefix {
    prefix = "198.51.100.10/32"
  }

  # Prevent concurrent match-rule deletes from using stale NDO array indices.
  depends_on = [mso_tenant_policies_match_rule_policy.connected]
}

resource "mso_tenant_policies_route_map_policy_route_control_context" "attached" {
  template_id           = mso_template.l3out_test_route_map_policies.id
  route_map_policy_uuid = mso_tenant_policies_route_map_policy_route_control.attached.uuid
  name                  = "attached_context"
  order                 = 0
  action                = "permit"
  match_rule_uuids      = [mso_tenant_policies_match_rule_policy.attached.uuid]
}

resource "mso_tenant_policies_match_rule_policy" "dampening_v4" {
  template_id = mso_template.l3out_test_route_map_policies.id
  name        = "${local.l3out_name}_dampening_v4_match"

  match_prefix {
    prefix = "203.0.113.0/24"
  }

  # Prevent concurrent match-rule deletes from using stale NDO array indices.
  depends_on = [mso_tenant_policies_match_rule_policy.attached]
}

resource "mso_tenant_policies_set_rule_policy" "dampening_v4" {
  template_id = mso_template.l3out_test_route_map_policies.id
  name        = "${local.l3out_name}_dampening_v4_set"
  set_metric  = 100

  set_route_tag {
    value = 500
  }
  set_weight {
    value = 50
  }
  set_preference {
    value = 200
  }
  set_dampening {
    half_life         = 15
    reuse_limit       = 750
    suppress_limit    = 2000
    max_suppress_time = 60
  }
}

resource "mso_tenant_policies_route_map_policy_route_control_context" "dampening_v4" {
  template_id           = mso_template.l3out_test_route_map_policies.id
  route_map_policy_uuid = mso_tenant_policies_route_map_policy_route_control.dampening_v4.uuid
  name                  = "dampening_v4_context"
  order                 = 0
  action                = "permit"
  match_rule_uuids      = [mso_tenant_policies_match_rule_policy.dampening_v4.uuid]
  set_rule_uuid         = mso_tenant_policies_set_rule_policy.dampening_v4.uuid
}

resource "mso_tenant_policies_match_rule_policy" "dampening_v6" {
  template_id = mso_template.l3out_test_route_map_policies.id
  name        = "${local.l3out_name}_dampening_v6_match"

  match_prefix {
    prefix = "2001:db8:10::/48"
  }

  # Prevent concurrent match-rule deletes from using stale NDO array indices.
  depends_on = [mso_tenant_policies_match_rule_policy.dampening_v4]
}

resource "mso_tenant_policies_set_rule_policy" "dampening_v6" {
  template_id = mso_template.l3out_test_route_map_policies.id
  name        = "${local.l3out_name}_dampening_v6_set"
  set_metric  = 100

  set_route_tag {
    value = 500
  }
  set_weight {
    value = 50
  }
  set_preference {
    value = 200
  }
  set_dampening {
    half_life         = 15
    reuse_limit       = 750
    suppress_limit    = 2000
    max_suppress_time = 60
  }

  # Prevent concurrent set-rule deletes from using stale NDO array indices.
  depends_on = [mso_tenant_policies_set_rule_policy.dampening_v4]
}

resource "mso_tenant_policies_route_map_policy_route_control_context" "dampening_v6" {
  template_id           = mso_template.l3out_test_route_map_policies.id
  route_map_policy_uuid = mso_tenant_policies_route_map_policy_route_control.dampening_v6.uuid
  name                  = "dampening_v6_context"
  order                 = 0
  action                = "permit"
  match_rule_uuids      = [mso_tenant_policies_match_rule_policy.dampening_v6.uuid]
  set_rule_uuid         = mso_tenant_policies_set_rule_policy.dampening_v6.uuid
}
`, testAccMSOL3OutFullyConfiguredConfig(siteName, l3outName))
}

func TestAccMSOL3OutRoutingProtocol(t *testing.T) {
	siteName := testAccSiteName()
	l3outName := testAccResourceName("terraform_l3out_routing_protocol")
	var templateID, l3outUUID string

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccProviderPreCheck(t)
			testAccVersionCheck(t, "4.3")
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				PreConfig: func() { fmt.Println("Test: Create L3Out with OSPF explicitly disabled") },
				Config:    testAccMSOL3OutOSPFEmptyConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccCaptureResourceIdentifiers("mso_l3out.test", &templateID, &l3outUUID),
					resource.TestCheckResourceAttr("mso_l3out.test", "ospf.enabled", "false"),
					testAccCheckL3OutRoutingProtocol(&templateID, &l3outUUID, "none"),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Enable OSPF with only its required area settings") },
				Config:    testAccMSOL3OutOSPFMinimalConfig(siteName, l3outName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out.test", "ospf.enabled", "true"),
					resource.TestCheckResourceAttr("mso_l3out.test", "ospf.area_id", "0.0.0.1"),
					resource.TestCheckResourceAttr("mso_l3out.test", "ospf.area_type", "regular"),
					resource.TestCheckResourceAttr("mso_l3out.test", "ospf.cost", "1"),
					resource.TestCheckResourceAttr("mso_l3out.test", "ospf.send_redistributed_lsa", "false"),
					resource.TestCheckResourceAttr("mso_l3out.test", "ospf.originate_summary_lsa", "false"),
					resource.TestCheckResourceAttr(
						"mso_l3out.test",
						"ospf.suppress_forwarding_address_in_translated_lsa",
						"false",
					),
					resource.TestCheckResourceAttr("mso_l3out.test", "ospf.originate_default_route_always", "false"),
					testAccCheckL3OutRoutingProtocol(&templateID, &l3outUUID, "ospf"),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Update L3Out description with OSPF cost and controls omitted") },
				Config:    testAccMSOL3OutOSPFMinimalUpdateConfig(siteName, l3outName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("mso_l3out.test", plancheck.ResourceActionUpdate),
					},
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out.test", "description", "OSPF default settings update"),
					resource.TestCheckResourceAttr("mso_l3out.test", "ospf.cost", "1"),
					resource.TestCheckResourceAttr("mso_l3out.test", "ospf.send_redistributed_lsa", "false"),
					resource.TestCheckResourceAttr("mso_l3out.test", "ospf.originate_summary_lsa", "false"),
					resource.TestCheckResourceAttr(
						"mso_l3out.test",
						"ospf.suppress_forwarding_address_in_translated_lsa",
						"false",
					),
					testAccCheckL3OutRoutingProtocol(&templateID, &l3outUUID, "ospf"),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Enable OSPF with all attributes configured") },
				Config:    testAccMSOL3OutOSPFEnabledConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out.test", "ospf.enabled", "true"),
					resource.TestCheckResourceAttr("mso_l3out.test", "ospf.area_id", "0.0.0.1"),
					resource.TestCheckResourceAttr("mso_l3out.test", "ospf.area_type", "regular"),
					resource.TestCheckResourceAttr("mso_l3out.test", "ospf.cost", "10"),
					resource.TestCheckResourceAttr("mso_l3out.test", "ospf.send_redistributed_lsa", "true"),
					resource.TestCheckResourceAttr("mso_l3out.test", "ospf.originate_summary_lsa", "true"),
					resource.TestCheckResourceAttr(
						"mso_l3out.test",
						"ospf.suppress_forwarding_address_in_translated_lsa",
						"true",
					),
					resource.TestCheckResourceAttr("mso_l3out.test", "originate_default_route", "only"),
					resource.TestCheckResourceAttr("mso_l3out.test", "ospf.originate_default_route_always", "false"),
					testAccCheckL3OutRoutingProtocol(&templateID, &l3outUUID, "ospf"),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Update OSPF and L3Out default route") },
				Config:    testAccMSOL3OutOSPFUpdatedConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out.test", "ospf.area_id", "0.0.0.2"),
					resource.TestCheckResourceAttr("mso_l3out.test", "ospf.area_type", "nssa"),
					resource.TestCheckResourceAttr("mso_l3out.test", "ospf.cost", "20"),
					resource.TestCheckResourceAttr("mso_l3out.test", "ospf.send_redistributed_lsa", "false"),
					resource.TestCheckResourceAttr("mso_l3out.test", "ospf.originate_summary_lsa", "false"),
					resource.TestCheckResourceAttr(
						"mso_l3out.test",
						"ospf.suppress_forwarding_address_in_translated_lsa",
						"false",
					),
					resource.TestCheckResourceAttr("mso_l3out.test", "originate_default_route", "in_addition"),
					resource.TestCheckResourceAttr("mso_l3out.test", "ospf.originate_default_route_always", "true"),
					testAccCheckL3OutRoutingProtocol(&templateID, &l3outUUID, "ospf"),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Omit OSPF without changing L3Out configuration") },
				Config:    testAccMSOL3OutOSPFOmittedConfig(siteName, l3outName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out.test", "ospf.area_id", "0.0.0.2"),
					resource.TestCheckResourceAttr("mso_l3out.test", "ospf.area_type", "nssa"),
					resource.TestCheckResourceAttr("mso_l3out.test", "ospf.cost", "20"),
					resource.TestCheckResourceAttr("mso_l3out.test", "ospf.send_redistributed_lsa", "false"),
					resource.TestCheckResourceAttr("mso_l3out.test", "ospf.originate_summary_lsa", "false"),
					resource.TestCheckResourceAttr(
						"mso_l3out.test",
						"ospf.suppress_forwarding_address_in_translated_lsa",
						"false",
					),
					resource.TestCheckResourceAttr("mso_l3out.test", "originate_default_route", "in_addition"),
					resource.TestCheckResourceAttr("mso_l3out.test", "ospf.originate_default_route_always", "true"),
					testAccCheckL3OutRoutingProtocol(&templateID, &l3outUUID, "ospf"),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Update L3Out description while omitting OSPF") },
				Config:    testAccMSOL3OutOSPFOmittedUpdateConfig(siteName, l3outName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("mso_l3out.test", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out.test", "description", "OSPF omission update"),
					resource.TestCheckResourceAttr("mso_l3out.test", "ospf.area_id", "0.0.0.2"),
					resource.TestCheckResourceAttr("mso_l3out.test", "ospf.area_type", "nssa"),
					resource.TestCheckResourceAttr("mso_l3out.test", "ospf.cost", "20"),
					resource.TestCheckResourceAttr("mso_l3out.test", "ospf.send_redistributed_lsa", "false"),
					resource.TestCheckResourceAttr("mso_l3out.test", "ospf.originate_summary_lsa", "false"),
					resource.TestCheckResourceAttr(
						"mso_l3out.test",
						"ospf.suppress_forwarding_address_in_translated_lsa",
						"false",
					),
					resource.TestCheckResourceAttr("mso_l3out.test", "originate_default_route", "in_addition"),
					resource.TestCheckResourceAttr("mso_l3out.test", "ospf.originate_default_route_always", "true"),
					testAccCheckL3OutRoutingProtocol(&templateID, &l3outUUID, "ospf"),
				),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Clear L3Out default-route origination with OSPF always omitted")
				},
				Config: testAccMSOL3OutDefaultRouteEmptyConfig(siteName, l3outName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("mso_l3out.test", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out.test", "ospf.area_id", "0.0.0.2"),
					resource.TestCheckResourceAttr("mso_l3out.test", "originate_default_route", ""),
					resource.TestCheckResourceAttr("mso_l3out.test", "ospf.originate_default_route_always", "false"),
					testAccCheckL3OutRoutingProtocol(&templateID, &l3outUUID, "ospf"),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Disable OSPF with an empty object") },
				Config:    testAccMSOL3OutOSPFEmptyConfig(siteName, l3outName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("mso_l3out.test", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out.test", "ospf.enabled", "false"),
					testAccCheckL3OutRoutingProtocol(&templateID, &l3outUUID, "none"),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Explicitly disabled OSPF is equivalent to an empty object") },
				Config:    testAccMSOL3OutOSPFDisabledConfig(siteName, l3outName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out.test", "ospf.enabled", "false"),
					testAccCheckL3OutRoutingProtocol(&templateID, &l3outUUID, "none"),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Configure BGP without OSPF") },
				Config:    testAccMSOL3OutBGPConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out.test", "bgp.enabled", "true"),
					resource.TestCheckResourceAttr("mso_l3out.test", "originate_default_route", "in_addition"),
					testAccCheckL3OutRoutingProtocol(&templateID, &l3outUUID, "bgp"),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Omit BGP without changing its state") },
				Config:    testAccMSOL3OutBGPOmittedConfig(siteName, l3outName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out.test", "bgp.enabled", "true"),
					testAccCheckL3OutRoutingProtocol(&templateID, &l3outUUID, "bgp"),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Update L3Out description while omitting enabled BGP") },
				Config:    testAccMSOL3OutBGPOmittedUpdateConfig(siteName, l3outName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("mso_l3out.test", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out.test", "description", "BGP omission update"),
					resource.TestCheckResourceAttr("mso_l3out.test", "bgp.enabled", "true"),
					testAccCheckL3OutRoutingProtocol(&templateID, &l3outUUID, "bgp"),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Configure BGP and OSPF together") },
				Config:    testAccMSOL3OutBGPWithOSPFConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out.test", "bgp.enabled", "true"),
					resource.TestCheckResourceAttr("mso_l3out.test", "ospf.area_id", "0.0.0.3"),
					resource.TestCheckResourceAttr("mso_l3out.test", "ospf.area_type", "regular"),
					resource.TestCheckResourceAttr("mso_l3out.test", "originate_default_route", "in_addition"),
					resource.TestCheckResourceAttr("mso_l3out.test", "ospf.originate_default_route_always", "false"),
					testAccCheckL3OutRoutingProtocol(&templateID, &l3outUUID, "bgpOspf"),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Disable BGP while retaining OSPF") },
				Config:    testAccMSOL3OutBGPDisabledWithOSPFConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out.test", "bgp.enabled", "false"),
					resource.TestCheckResourceAttr("mso_l3out.test", "ospf.area_id", "0.0.0.3"),
					resource.TestCheckResourceAttr("mso_l3out.test", "originate_default_route", "in_addition"),
					resource.TestCheckResourceAttr("mso_l3out.test", "ospf.originate_default_route_always", "false"),
					testAccCheckL3OutRoutingProtocol(&templateID, &l3outUUID, "ospf"),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Disable both protocols with empty objects") },
				Config:    testAccMSOL3OutBothProtocolsEmptyConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out.test", "bgp.enabled", "false"),
					resource.TestCheckResourceAttr("mso_l3out.test", "ospf.enabled", "false"),
					resource.TestCheckResourceAttr("mso_l3out.test", "originate_default_route", ""),
					testAccCheckL3OutRoutingProtocol(&templateID, &l3outUUID, "none"),
				),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Update description while omitting both empty protocol objects")
				},
				Config: testAccMSOL3OutBothProtocolsOmittedAfterEmptyConfig(siteName, l3outName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("mso_l3out.test", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out.test", "description", "protocols omitted after empty"),
					resource.TestCheckResourceAttr("mso_l3out.test", "bgp.enabled", "false"),
					resource.TestCheckResourceAttr("mso_l3out.test", "ospf.enabled", "false"),
					testAccCheckL3OutRoutingProtocol(&templateID, &l3outUUID, "none"),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Explicit false matches empty objects in state") },
				Config:    testAccMSOL3OutBothProtocolsDisabledConfig(siteName, l3outName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out.test", "bgp.enabled", "false"),
					resource.TestCheckResourceAttr("mso_l3out.test", "ospf.enabled", "false"),
					testAccCheckL3OutRoutingProtocol(&templateID, &l3outUUID, "none"),
				),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Update description while omitting both explicitly disabled protocol objects")
				},
				Config: testAccMSOL3OutBothProtocolsOmittedAfterFalseConfig(siteName, l3outName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("mso_l3out.test", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out.test", "description", "protocols omitted after false"),
					resource.TestCheckResourceAttr("mso_l3out.test", "bgp.enabled", "false"),
					resource.TestCheckResourceAttr("mso_l3out.test", "ospf.enabled", "false"),
					testAccCheckL3OutRoutingProtocol(&templateID, &l3outUUID, "none"),
				),
			},
		},
	})
}

func TestAccMSOL3OutRouteMaps(t *testing.T) {
	siteName := testAccSiteName()
	l3outName := testAccResourceName("terraform_l3out_route_maps")
	var templateID, l3outUUID string

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccProviderPreCheck(t)
			testAccVersionCheck(t, "4.3")
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				PreConfig: func() { fmt.Println("Test: Configure common route maps without a routing protocol") },
				Config:    testAccMSOL3OutRouteMapsNoProtocolConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccCaptureResourceIdentifiers("mso_l3out.test", &templateID, &l3outUUID),
					resource.TestCheckNoResourceAttr("mso_l3out.test", "route_maps.outbound_uuid"),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"route_maps.interleak_uuid",
						"mso_tenant_policies_route_map_policy_route_control.interleak",
						"uuid",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"route_maps.static_route_redistribution_uuid",
						"mso_tenant_policies_route_map_policy_route_control.static",
						"uuid",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"route_maps.connected_route_redistribution_uuid",
						"mso_tenant_policies_route_map_policy_route_control.connected",
						"uuid",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"route_maps.attached_host_route_redistribution_uuid",
						"mso_tenant_policies_route_map_policy_route_control.attached",
						"uuid",
					),
					resource.TestCheckResourceAttr("mso_l3out.test", "bgp.enabled", "false"),
					resource.TestCheckResourceAttr("mso_l3out.test", "ospf.enabled", "false"),
				),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Configure BGP dampening route maps without an outbound route map")
				},
				Config: testAccMSOL3OutRouteMapsBGPConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out.test", "bgp.enabled", "true"),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"bgp.route_dampening_ipv4_uuid",
						"mso_tenant_policies_route_map_policy_route_control.dampening_v4",
						"uuid",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"bgp.route_dampening_ipv6_uuid",
						"mso_tenant_policies_route_map_policy_route_control.dampening_v6",
						"uuid",
					),
					resource.TestCheckNoResourceAttr("mso_l3out.test", "route_maps.outbound_uuid"),
					testAccCheckL3OutRoutingProtocol(&templateID, &l3outUUID, "bgp"),
				),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Clear IPv4 dampening while preserving omitted IPv6 and common route maps")
				},
				Config: testAccMSOL3OutBGPDampeningIPv4ClearConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out.test", "bgp.enabled", "true"),
					resource.TestCheckResourceAttr("mso_l3out.test", "bgp.route_dampening_ipv4_uuid", ""),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"bgp.route_dampening_ipv6_uuid",
						"mso_tenant_policies_route_map_policy_route_control.dampening_v6",
						"uuid",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"route_maps.interleak_uuid",
						"mso_tenant_policies_route_map_policy_route_control.interleak",
						"uuid",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"route_maps.static_route_redistribution_uuid",
						"mso_tenant_policies_route_map_policy_route_control.static",
						"uuid",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"route_maps.connected_route_redistribution_uuid",
						"mso_tenant_policies_route_map_policy_route_control.connected",
						"uuid",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"route_maps.attached_host_route_redistribution_uuid",
						"mso_tenant_policies_route_map_policy_route_control.attached",
						"uuid",
					),
					testAccCheckL3OutRoutingProtocol(&templateID, &l3outUUID, "bgp"),
				),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Restore both BGP dampening route maps before changing protocols")
				},
				Config: testAccMSOL3OutRouteMapsBGPConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out.test", "bgp.enabled", "true"),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"bgp.route_dampening_ipv4_uuid",
						"mso_tenant_policies_route_map_policy_route_control.dampening_v4",
						"uuid",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"bgp.route_dampening_ipv6_uuid",
						"mso_tenant_policies_route_map_policy_route_control.dampening_v6",
						"uuid",
					),
					resource.TestCheckNoResourceAttr("mso_l3out.test", "route_maps.outbound_uuid"),
					testAccCheckL3OutRoutingProtocol(&templateID, &l3outUUID, "bgp"),
				),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Disable BGP with an empty object and clear both dampening references")
				},
				Config: testAccMSOL3OutRouteMapsBGPEmptyConfig(siteName, l3outName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out.test", "bgp.enabled", "false"),
					resource.TestCheckResourceAttr("mso_l3out.test", "ospf.enabled", "false"),
					resource.TestCheckNoResourceAttr("mso_l3out.test", "bgp.route_dampening_ipv4_uuid"),
					resource.TestCheckNoResourceAttr("mso_l3out.test", "bgp.route_dampening_ipv6_uuid"),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"route_maps.interleak_uuid",
						"mso_tenant_policies_route_map_policy_route_control.interleak",
						"uuid",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"route_maps.static_route_redistribution_uuid",
						"mso_tenant_policies_route_map_policy_route_control.static",
						"uuid",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"route_maps.connected_route_redistribution_uuid",
						"mso_tenant_policies_route_map_policy_route_control.connected",
						"uuid",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"route_maps.attached_host_route_redistribution_uuid",
						"mso_tenant_policies_route_map_policy_route_control.attached",
						"uuid",
					),
					resource.TestCheckNoResourceAttr("mso_l3out.test", "route_maps.outbound_uuid"),
					testAccCheckL3OutBGPDampeningCleared(&templateID, &l3outUUID),
					testAccCheckL3OutRoutingProtocol(&templateID, &l3outUUID, "none"),
				),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Restore both BGP dampening references after an empty BGP object")
				},
				Config: testAccMSOL3OutRouteMapsBGPConfig(siteName, l3outName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out.test", "bgp.enabled", "true"),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"bgp.route_dampening_ipv4_uuid",
						"mso_tenant_policies_route_map_policy_route_control.dampening_v4",
						"uuid",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"bgp.route_dampening_ipv6_uuid",
						"mso_tenant_policies_route_map_policy_route_control.dampening_v6",
						"uuid",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"route_maps.interleak_uuid",
						"mso_tenant_policies_route_map_policy_route_control.interleak",
						"uuid",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"route_maps.static_route_redistribution_uuid",
						"mso_tenant_policies_route_map_policy_route_control.static",
						"uuid",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"route_maps.connected_route_redistribution_uuid",
						"mso_tenant_policies_route_map_policy_route_control.connected",
						"uuid",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"route_maps.attached_host_route_redistribution_uuid",
						"mso_tenant_policies_route_map_policy_route_control.attached",
						"uuid",
					),
					resource.TestCheckResourceAttr("mso_l3out.test", "ospf.enabled", "false"),
					testAccCheckL3OutRoutingProtocol(&templateID, &l3outUUID, "bgp"),
				),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Disable BGP explicitly and clear both dampening references")
				},
				Config: testAccMSOL3OutRouteMapsBGPDisabledConfig(siteName, l3outName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out.test", "bgp.enabled", "false"),
					resource.TestCheckResourceAttr("mso_l3out.test", "ospf.enabled", "false"),
					resource.TestCheckNoResourceAttr("mso_l3out.test", "bgp.route_dampening_ipv4_uuid"),
					resource.TestCheckNoResourceAttr("mso_l3out.test", "bgp.route_dampening_ipv6_uuid"),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"route_maps.interleak_uuid",
						"mso_tenant_policies_route_map_policy_route_control.interleak",
						"uuid",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"route_maps.static_route_redistribution_uuid",
						"mso_tenant_policies_route_map_policy_route_control.static",
						"uuid",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"route_maps.connected_route_redistribution_uuid",
						"mso_tenant_policies_route_map_policy_route_control.connected",
						"uuid",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"route_maps.attached_host_route_redistribution_uuid",
						"mso_tenant_policies_route_map_policy_route_control.attached",
						"uuid",
					),
					resource.TestCheckNoResourceAttr("mso_l3out.test", "route_maps.outbound_uuid"),
					testAccCheckL3OutBGPDampeningCleared(&templateID, &l3outUUID),
					testAccCheckL3OutRoutingProtocol(&templateID, &l3outUUID, "none"),
				),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Restore both dampening references and enable OSPF before the mixed clear")
				},
				Config: testAccMSOL3OutRouteMapsBGPWithOSPFConfig(siteName, l3outName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out.test", "bgp.enabled", "true"),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"bgp.route_dampening_ipv4_uuid",
						"mso_tenant_policies_route_map_policy_route_control.dampening_v4",
						"uuid",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"bgp.route_dampening_ipv6_uuid",
						"mso_tenant_policies_route_map_policy_route_control.dampening_v6",
						"uuid",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"route_maps.interleak_uuid",
						"mso_tenant_policies_route_map_policy_route_control.interleak",
						"uuid",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"route_maps.static_route_redistribution_uuid",
						"mso_tenant_policies_route_map_policy_route_control.static",
						"uuid",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"route_maps.connected_route_redistribution_uuid",
						"mso_tenant_policies_route_map_policy_route_control.connected",
						"uuid",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"route_maps.attached_host_route_redistribution_uuid",
						"mso_tenant_policies_route_map_policy_route_control.attached",
						"uuid",
					),
					resource.TestCheckResourceAttr("mso_l3out.test", "ospf.enabled", "true"),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"route_maps.outbound_uuid",
						"mso_tenant_policies_route_map_policy_route_control.outbound",
						"uuid",
					),
					testAccCheckL3OutRoutingProtocol(&templateID, &l3outUUID, "bgpOspf"),
				),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Disable BGP with IPv4 explicitly cleared while retaining OSPF and common route maps")
				},
				Config: testAccMSOL3OutRouteMapsBGPDisabledIPv4ClearConfig(siteName, l3outName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out.test", "bgp.enabled", "false"),
					resource.TestCheckResourceAttr("mso_l3out.test", "ospf.enabled", "true"),
					resource.TestCheckResourceAttr("mso_l3out.test", "bgp.route_dampening_ipv4_uuid", ""),
					resource.TestCheckNoResourceAttr("mso_l3out.test", "bgp.route_dampening_ipv6_uuid"),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"route_maps.interleak_uuid",
						"mso_tenant_policies_route_map_policy_route_control.interleak",
						"uuid",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"route_maps.static_route_redistribution_uuid",
						"mso_tenant_policies_route_map_policy_route_control.static",
						"uuid",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"route_maps.connected_route_redistribution_uuid",
						"mso_tenant_policies_route_map_policy_route_control.connected",
						"uuid",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"route_maps.attached_host_route_redistribution_uuid",
						"mso_tenant_policies_route_map_policy_route_control.attached",
						"uuid",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"route_maps.outbound_uuid",
						"mso_tenant_policies_route_map_policy_route_control.outbound",
						"uuid",
					),
					resource.TestCheckResourceAttr("mso_l3out.test", "ospf.area_id", "0.0.0.10"),
					resource.TestCheckResourceAttr("mso_l3out.test", "ospf.area_type", "regular"),
					testAccCheckL3OutBGPDampeningCleared(&templateID, &l3outUUID),
					testAccCheckL3OutRoutingProtocol(&templateID, &l3outUUID, "ospf"),
				),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Restore BGP while retaining OSPF after the mixed dampening clear")
				},
				Config: testAccMSOL3OutRouteMapsBGPWithOSPFConfig(siteName, l3outName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out.test", "bgp.enabled", "true"),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"bgp.route_dampening_ipv4_uuid",
						"mso_tenant_policies_route_map_policy_route_control.dampening_v4",
						"uuid",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"bgp.route_dampening_ipv6_uuid",
						"mso_tenant_policies_route_map_policy_route_control.dampening_v6",
						"uuid",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"route_maps.interleak_uuid",
						"mso_tenant_policies_route_map_policy_route_control.interleak",
						"uuid",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"route_maps.static_route_redistribution_uuid",
						"mso_tenant_policies_route_map_policy_route_control.static",
						"uuid",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"route_maps.connected_route_redistribution_uuid",
						"mso_tenant_policies_route_map_policy_route_control.connected",
						"uuid",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"route_maps.attached_host_route_redistribution_uuid",
						"mso_tenant_policies_route_map_policy_route_control.attached",
						"uuid",
					),
					resource.TestCheckResourceAttr("mso_l3out.test", "ospf.enabled", "true"),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"route_maps.outbound_uuid",
						"mso_tenant_policies_route_map_policy_route_control.outbound",
						"uuid",
					),
					testAccCheckL3OutRoutingProtocol(&templateID, &l3outUUID, "bgpOspf"),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Configure OSPF route maps and clear BGP dampening references") },
				Config:    testAccMSOL3OutRouteMapsOSPFConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out.test", "bgp.enabled", "false"),
					resource.TestCheckResourceAttr("mso_l3out.test", "bgp.route_dampening_ipv4_uuid", ""),
					resource.TestCheckResourceAttr("mso_l3out.test", "bgp.route_dampening_ipv6_uuid", ""),
					resource.TestCheckResourceAttr("mso_l3out.test", "ospf.enabled", "true"),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"route_maps.outbound_uuid",
						"mso_tenant_policies_route_map_policy_route_control.outbound",
						"uuid",
					),
					testAccCheckL3OutRoutingProtocol(&templateID, &l3outUUID, "ospf"),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Configure all route-map references with BGP and OSPF") },
				Config:    testAccMSOL3OutRouteMapsBGPWithOSPFConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out.test", "bgp.enabled", "true"),
					resource.TestCheckResourceAttr("mso_l3out.test", "ospf.enabled", "true"),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"route_maps.outbound_uuid",
						"mso_tenant_policies_route_map_policy_route_control.outbound",
						"uuid",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"bgp.route_dampening_ipv4_uuid",
						"mso_tenant_policies_route_map_policy_route_control.dampening_v4",
						"uuid",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"bgp.route_dampening_ipv6_uuid",
						"mso_tenant_policies_route_map_policy_route_control.dampening_v6",
						"uuid",
					),
					testAccCheckL3OutRoutingProtocol(&templateID, &l3outUUID, "bgpOspf"),
				),
			},
			{
				PreConfig:         func() { fmt.Println("Test: Import L3Out with all route-map references") },
				Config:            testAccMSOL3OutRouteMapsBGPWithOSPFConfig(siteName, l3outName),
				ResourceName:      "mso_l3out.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Clear interleak while configuring the other route-map references")
				},
				Config: testAccMSOL3OutRouteMapsInterleakClearConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out.test", "route_maps.interleak_uuid", ""),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"route_maps.outbound_uuid",
						"mso_tenant_policies_route_map_policy_route_control.outbound",
						"uuid",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"route_maps.static_route_redistribution_uuid",
						"mso_tenant_policies_route_map_policy_route_control.static",
						"uuid",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"route_maps.connected_route_redistribution_uuid",
						"mso_tenant_policies_route_map_policy_route_control.connected",
						"uuid",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"route_maps.attached_host_route_redistribution_uuid",
						"mso_tenant_policies_route_map_policy_route_control.attached",
						"uuid",
					),
					testAccCheckL3OutRoutingProtocol(&templateID, &l3outUUID, "bgpOspf"),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Restore all route-map references before replacing a policy") },
				Config:    testAccMSOL3OutRouteMapsBGPWithOSPFConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"route_maps.interleak_uuid",
						"mso_tenant_policies_route_map_policy_route_control.interleak",
						"uuid",
					),
					resource.TestCheckResourceAttr("mso_l3out.test", "bgp.enabled", "true"),
					resource.TestCheckResourceAttr("mso_l3out.test", "ospf.enabled", "true"),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"route_maps.outbound_uuid",
						"mso_tenant_policies_route_map_policy_route_control.outbound",
						"uuid",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"bgp.route_dampening_ipv4_uuid",
						"mso_tenant_policies_route_map_policy_route_control.dampening_v4",
						"uuid",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"bgp.route_dampening_ipv6_uuid",
						"mso_tenant_policies_route_map_policy_route_control.dampening_v6",
						"uuid",
					),
					testAccCheckL3OutRoutingProtocol(&templateID, &l3outUUID, "bgpOspf"),
				),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Replace interleak policy while preserving the other route maps and protocols")
				},
				Config: testAccMSOL3OutRouteMapsReplacementConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"route_maps.interleak_uuid",
						"mso_tenant_policies_route_map_policy_route_control.static",
						"uuid",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"route_maps.outbound_uuid",
						"mso_tenant_policies_route_map_policy_route_control.outbound",
						"uuid",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"route_maps.static_route_redistribution_uuid",
						"mso_tenant_policies_route_map_policy_route_control.static",
						"uuid",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"route_maps.connected_route_redistribution_uuid",
						"mso_tenant_policies_route_map_policy_route_control.connected",
						"uuid",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"route_maps.attached_host_route_redistribution_uuid",
						"mso_tenant_policies_route_map_policy_route_control.attached",
						"uuid",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"bgp.route_dampening_ipv4_uuid",
						"mso_tenant_policies_route_map_policy_route_control.dampening_v4",
						"uuid",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"bgp.route_dampening_ipv6_uuid",
						"mso_tenant_policies_route_map_policy_route_control.dampening_v6",
						"uuid",
					),
					resource.TestCheckResourceAttr("mso_l3out.test", "bgp.enabled", "true"),
					resource.TestCheckResourceAttr("mso_l3out.test", "ospf.enabled", "true"),
					testAccCheckL3OutRoutingProtocol(&templateID, &l3outUUID, "bgpOspf"),
				),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Clear interleak while preserving omitted route maps and protocols")
				},
				Config: testAccMSOL3OutRouteMapsPartialInterleakClearConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out.test", "route_maps.interleak_uuid", ""),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"route_maps.outbound_uuid",
						"mso_tenant_policies_route_map_policy_route_control.outbound",
						"uuid",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"route_maps.static_route_redistribution_uuid",
						"mso_tenant_policies_route_map_policy_route_control.static",
						"uuid",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"route_maps.connected_route_redistribution_uuid",
						"mso_tenant_policies_route_map_policy_route_control.connected",
						"uuid",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"route_maps.attached_host_route_redistribution_uuid",
						"mso_tenant_policies_route_map_policy_route_control.attached",
						"uuid",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"bgp.route_dampening_ipv4_uuid",
						"mso_tenant_policies_route_map_policy_route_control.dampening_v4",
						"uuid",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"bgp.route_dampening_ipv6_uuid",
						"mso_tenant_policies_route_map_policy_route_control.dampening_v6",
						"uuid",
					),
					resource.TestCheckResourceAttr("mso_l3out.test", "bgp.enabled", "true"),
					resource.TestCheckResourceAttr("mso_l3out.test", "ospf.enabled", "true"),
					testAccCheckL3OutRoutingProtocol(&templateID, &l3outUUID, "bgpOspf"),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Clear all route-map references while retaining BGP and OSPF") },
				Config:    testAccMSOL3OutRouteMapsClearConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out.test", "route_maps.inbound_uuid", ""),
					resource.TestCheckResourceAttr("mso_l3out.test", "route_maps.outbound_uuid", ""),
					resource.TestCheckResourceAttr("mso_l3out.test", "route_maps.interleak_uuid", ""),
					resource.TestCheckResourceAttr("mso_l3out.test", "route_maps.static_route_redistribution_uuid", ""),
					resource.TestCheckResourceAttr(
						"mso_l3out.test",
						"route_maps.connected_route_redistribution_uuid",
						"",
					),
					resource.TestCheckResourceAttr(
						"mso_l3out.test",
						"route_maps.attached_host_route_redistribution_uuid",
						"",
					),
					resource.TestCheckResourceAttr("mso_l3out.test", "bgp.route_dampening_ipv4_uuid", ""),
					resource.TestCheckResourceAttr("mso_l3out.test", "bgp.route_dampening_ipv6_uuid", ""),
					resource.TestCheckResourceAttr("mso_l3out.test", "bgp.enabled", "true"),
					resource.TestCheckResourceAttr("mso_l3out.test", "ospf.enabled", "true"),
					testAccCheckL3OutRouteMapsCleared(&templateID, &l3outUUID),
					testAccCheckL3OutRoutingProtocol(&templateID, &l3outUUID, "bgpOspf"),
				),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Attach an inbound route map and enable import route control")
				},
				Config: testAccMSOL3OutRouteMapsInboundAttachConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test", "route_maps.inbound_uuid",
						"mso_tenant_policies_route_map_policy_route_control.outbound", "uuid",
					),
					resource.TestCheckResourceAttrPair(
						"data.mso_l3out.route_maps", "route_maps.inbound_uuid",
						"mso_tenant_policies_route_map_policy_route_control.outbound", "uuid",
					),
					resource.TestCheckResourceAttr("data.mso_l3out.route_maps", "import_route_control_enabled", "true"),
				),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Replace the inbound route map while leaving import route control enabled")
				},
				Config: testAccMSOL3OutRouteMapsInboundReplaceConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test", "route_maps.inbound_uuid",
						"mso_tenant_policies_route_map_policy_route_control.interleak", "uuid",
					),
					resource.TestCheckResourceAttr("data.mso_l3out.route_maps", "import_route_control_enabled", "true"),
				),
			},
			{
				PreConfig:         func() { fmt.Println("Test: Import L3Out with an inbound route map") },
				Config:            testAccMSOL3OutImportConfig(siteName, l3outName),
				ResourceName:      "mso_l3out.test",
				ImportState:       true,
				ImportStateVerify: true,
				// These references were cleared with empty strings earlier in the
				// test. A fresh import reads them as absent.
				ImportStateVerifyIgnore: []string{
					"bgp.route_dampening_ipv4_uuid",
					"bgp.route_dampening_ipv6_uuid",
					"route_maps.attached_host_route_redistribution_uuid",
					"route_maps.connected_route_redistribution_uuid",
					"route_maps.interleak_uuid",
					"route_maps.outbound_uuid",
					"route_maps.static_route_redistribution_uuid",
				},
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Preserve the omitted inbound route map during an L3Out update")
				},
				Config: testAccMSOL3OutRouteMapsInboundOmittedConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out.test", "description", "inbound route map omitted"),
					resource.TestCheckResourceAttrPair(
						"data.mso_l3out.route_maps", "route_maps.inbound_uuid",
						"mso_tenant_policies_route_map_policy_route_control.interleak", "uuid",
					),
					resource.TestCheckResourceAttr("data.mso_l3out.route_maps", "import_route_control_enabled", "true"),
				),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Reject disabling import route control with a retained inbound route map")
				},
				Config: testAccMSOL3OutRouteMapsInboundInvalidDisableConfig(siteName, l3outName),
				ExpectError: regexp.MustCompile(
					`(?s)Invalid L3Out Import Route Control.*Clear route_maps\.inbound_uuid`,
				),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Clear the inbound route map while leaving import route control enabled")
				},
				Config: testAccMSOL3OutRouteMapsInboundClearConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out.test", "route_maps.inbound_uuid", ""),
					resource.TestCheckNoResourceAttr("data.mso_l3out.route_maps", "route_maps.inbound_uuid"),
					resource.TestCheckResourceAttr("data.mso_l3out.route_maps", "import_route_control_enabled", "true"),
				),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
		},
	})
}

func testAccMSOL3OutRouteMapsNoProtocolConfig(siteName, l3outName string) string {
	return fmt.Sprintf(`%s%s
resource "mso_l3out" "test" {
  template_id = mso_template.l3out_test.id
  name        = local.l3out_name
  vrf_uuid    = mso_schema_template_vrf.l3out_test_vrf_1.uuid

  route_maps = {
    interleak_uuid                          = mso_tenant_policies_route_map_policy_route_control.interleak.uuid
    static_route_redistribution_uuid        = mso_tenant_policies_route_map_policy_route_control.static.uuid
    connected_route_redistribution_uuid     = mso_tenant_policies_route_map_policy_route_control.connected.uuid
    attached_host_route_redistribution_uuid = mso_tenant_policies_route_map_policy_route_control.attached.uuid
  }
}
`, testAccMSOL3OutPrerequisites(siteName, l3outName), testAccMSOL3OutRouteMapPolicyPrerequisites())
}

func testAccMSOL3OutRouteMapsBGPConfig(siteName, l3outName string) string {
	return fmt.Sprintf(`%s%s
resource "mso_l3out" "test" {
  template_id = mso_template.l3out_test.id
  name        = local.l3out_name
  vrf_uuid    = mso_schema_template_vrf.l3out_test_vrf_1.uuid

  route_maps = {
    interleak_uuid                          = mso_tenant_policies_route_map_policy_route_control.interleak.uuid
    static_route_redistribution_uuid        = mso_tenant_policies_route_map_policy_route_control.static.uuid
    connected_route_redistribution_uuid     = mso_tenant_policies_route_map_policy_route_control.connected.uuid
    attached_host_route_redistribution_uuid = mso_tenant_policies_route_map_policy_route_control.attached.uuid
  }

  bgp = {
    enabled                   = true
    route_dampening_ipv4_uuid = mso_tenant_policies_route_map_policy_route_control.dampening_v4.uuid
    route_dampening_ipv6_uuid = mso_tenant_policies_route_map_policy_route_control.dampening_v6.uuid
  }
}
`, testAccMSOL3OutPrerequisites(siteName, l3outName), testAccMSOL3OutRouteMapPolicyPrerequisites())
}

func testAccMSOL3OutRouteMapsOSPFConfig(siteName, l3outName string) string {
	return fmt.Sprintf(`%s%s
resource "mso_l3out" "test" {
  template_id = mso_template.l3out_test.id
  name        = local.l3out_name
  vrf_uuid    = mso_schema_template_vrf.l3out_test_vrf_1.uuid

  route_maps = {
    outbound_uuid                          = mso_tenant_policies_route_map_policy_route_control.outbound.uuid
    interleak_uuid                          = mso_tenant_policies_route_map_policy_route_control.interleak.uuid
    static_route_redistribution_uuid        = mso_tenant_policies_route_map_policy_route_control.static.uuid
    connected_route_redistribution_uuid     = mso_tenant_policies_route_map_policy_route_control.connected.uuid
    attached_host_route_redistribution_uuid = mso_tenant_policies_route_map_policy_route_control.attached.uuid
  }

  bgp = {
    enabled                  = false
    route_dampening_ipv4_uuid = ""
    route_dampening_ipv6_uuid = ""
  }

  ospf = {
    enabled   = true
    area_id   = "0.0.0.10"
    area_type = "regular"
  }
}
`, testAccMSOL3OutPrerequisites(siteName, l3outName), testAccMSOL3OutRouteMapPolicyPrerequisites())
}

func testAccMSOL3OutRouteMapsBGPWithOSPFConfig(siteName, l3outName string) string {
	return fmt.Sprintf(`%s%s
resource "mso_l3out" "test" {
  template_id = mso_template.l3out_test.id
  name        = local.l3out_name
  vrf_uuid    = mso_schema_template_vrf.l3out_test_vrf_1.uuid

  route_maps = {
    outbound_uuid                          = mso_tenant_policies_route_map_policy_route_control.outbound.uuid
    interleak_uuid                          = mso_tenant_policies_route_map_policy_route_control.interleak.uuid
    static_route_redistribution_uuid        = mso_tenant_policies_route_map_policy_route_control.static.uuid
    connected_route_redistribution_uuid     = mso_tenant_policies_route_map_policy_route_control.connected.uuid
    attached_host_route_redistribution_uuid = mso_tenant_policies_route_map_policy_route_control.attached.uuid
  }

  bgp = {
    enabled                   = true
    route_dampening_ipv4_uuid = mso_tenant_policies_route_map_policy_route_control.dampening_v4.uuid
    route_dampening_ipv6_uuid = mso_tenant_policies_route_map_policy_route_control.dampening_v6.uuid
  }

  ospf = {
    enabled   = true
    area_id   = "0.0.0.10"
    area_type = "regular"
  }
}
`, testAccMSOL3OutPrerequisites(siteName, l3outName), testAccMSOL3OutRouteMapPolicyPrerequisites())
}

func testAccMSOL3OutRouteMapsInterleakClearConfig(siteName, l3outName string) string {
	return fmt.Sprintf(`%s%s
resource "mso_l3out" "test" {
  template_id = mso_template.l3out_test.id
  name        = local.l3out_name
  vrf_uuid    = mso_schema_template_vrf.l3out_test_vrf_1.uuid

  route_maps = {
    outbound_uuid                          = mso_tenant_policies_route_map_policy_route_control.outbound.uuid
    interleak_uuid                          = ""
    static_route_redistribution_uuid        = mso_tenant_policies_route_map_policy_route_control.static.uuid
    connected_route_redistribution_uuid     = mso_tenant_policies_route_map_policy_route_control.connected.uuid
    attached_host_route_redistribution_uuid = mso_tenant_policies_route_map_policy_route_control.attached.uuid
  }

  bgp = {
    enabled                   = true
    route_dampening_ipv4_uuid = mso_tenant_policies_route_map_policy_route_control.dampening_v4.uuid
    route_dampening_ipv6_uuid = mso_tenant_policies_route_map_policy_route_control.dampening_v6.uuid
  }

  ospf = {
    enabled   = true
    area_id   = "0.0.0.10"
    area_type = "regular"
  }
}
`, testAccMSOL3OutPrerequisites(siteName, l3outName), testAccMSOL3OutRouteMapPolicyPrerequisites())
}

func testAccMSOL3OutRouteMapsBGPEmptyConfig(siteName, l3outName string) string {
	return fmt.Sprintf(`%s%s
resource "mso_l3out" "test" {
  template_id = mso_template.l3out_test.id
  name        = local.l3out_name
  vrf_uuid    = mso_schema_template_vrf.l3out_test_vrf_1.uuid

  depends_on = [
    mso_tenant_policies_route_map_policy_route_control.outbound,
    mso_tenant_policies_route_map_policy_route_control.interleak,
    mso_tenant_policies_route_map_policy_route_control.static,
    mso_tenant_policies_route_map_policy_route_control.connected,
    mso_tenant_policies_route_map_policy_route_control.attached,
    mso_tenant_policies_route_map_policy_route_control.dampening_v4,
    mso_tenant_policies_route_map_policy_route_control.dampening_v6,
  ]

  bgp = {}
}
`, testAccMSOL3OutPrerequisites(siteName, l3outName), testAccMSOL3OutRouteMapPolicyPrerequisites())
}

func testAccMSOL3OutRouteMapsBGPDisabledConfig(siteName, l3outName string) string {
	return fmt.Sprintf(`%s%s
resource "mso_l3out" "test" {
  template_id = mso_template.l3out_test.id
  name        = local.l3out_name
  vrf_uuid    = mso_schema_template_vrf.l3out_test_vrf_1.uuid

  depends_on = [
    mso_tenant_policies_route_map_policy_route_control.outbound,
    mso_tenant_policies_route_map_policy_route_control.interleak,
    mso_tenant_policies_route_map_policy_route_control.static,
    mso_tenant_policies_route_map_policy_route_control.connected,
    mso_tenant_policies_route_map_policy_route_control.attached,
    mso_tenant_policies_route_map_policy_route_control.dampening_v4,
    mso_tenant_policies_route_map_policy_route_control.dampening_v6,
  ]

  bgp = {
    enabled = false
  }
}
`, testAccMSOL3OutPrerequisites(siteName, l3outName), testAccMSOL3OutRouteMapPolicyPrerequisites())
}

func testAccMSOL3OutRouteMapsBGPDisabledIPv4ClearConfig(siteName, l3outName string) string {
	return fmt.Sprintf(`%s%s
resource "mso_l3out" "test" {
  template_id = mso_template.l3out_test.id
  name        = local.l3out_name
  vrf_uuid    = mso_schema_template_vrf.l3out_test_vrf_1.uuid

  depends_on = [
    mso_tenant_policies_route_map_policy_route_control.outbound,
    mso_tenant_policies_route_map_policy_route_control.interleak,
    mso_tenant_policies_route_map_policy_route_control.static,
    mso_tenant_policies_route_map_policy_route_control.connected,
    mso_tenant_policies_route_map_policy_route_control.attached,
    mso_tenant_policies_route_map_policy_route_control.dampening_v4,
    mso_tenant_policies_route_map_policy_route_control.dampening_v6,
  ]

  bgp = {
    enabled                   = false
    route_dampening_ipv4_uuid = ""
  }
}
`, testAccMSOL3OutPrerequisites(siteName, l3outName), testAccMSOL3OutRouteMapPolicyPrerequisites())
}

func testAccMSOL3OutRouteMapsPartialInterleakClearConfig(siteName, l3outName string) string {
	return fmt.Sprintf(`%s%s
resource "mso_l3out" "test" {
  template_id = mso_template.l3out_test.id
  name        = local.l3out_name
  vrf_uuid    = mso_schema_template_vrf.l3out_test_vrf_1.uuid

  depends_on = [
    mso_tenant_policies_route_map_policy_route_control.outbound,
    mso_tenant_policies_route_map_policy_route_control.interleak,
    mso_tenant_policies_route_map_policy_route_control.static,
    mso_tenant_policies_route_map_policy_route_control.connected,
    mso_tenant_policies_route_map_policy_route_control.attached,
    mso_tenant_policies_route_map_policy_route_control.dampening_v4,
    mso_tenant_policies_route_map_policy_route_control.dampening_v6,
  ]

  route_maps = {
    interleak_uuid = ""
  }
}
`, testAccMSOL3OutPrerequisites(siteName, l3outName), testAccMSOL3OutRouteMapPolicyPrerequisites())
}

func testAccMSOL3OutBGPDampeningIPv4ClearConfig(siteName, l3outName string) string {
	return fmt.Sprintf(`%s%s
resource "mso_l3out" "test" {
  template_id = mso_template.l3out_test.id
  name        = local.l3out_name
  vrf_uuid    = mso_schema_template_vrf.l3out_test_vrf_1.uuid

  depends_on = [
    mso_tenant_policies_route_map_policy_route_control.outbound,
    mso_tenant_policies_route_map_policy_route_control.interleak,
    mso_tenant_policies_route_map_policy_route_control.static,
    mso_tenant_policies_route_map_policy_route_control.connected,
    mso_tenant_policies_route_map_policy_route_control.attached,
    mso_tenant_policies_route_map_policy_route_control.dampening_v4,
    mso_tenant_policies_route_map_policy_route_control.dampening_v6,
  ]

  bgp = {
    enabled                   = true
    route_dampening_ipv4_uuid = ""
  }
}
`, testAccMSOL3OutPrerequisites(siteName, l3outName), testAccMSOL3OutRouteMapPolicyPrerequisites())
}

func testAccMSOL3OutRouteMapsReplacementConfig(siteName, l3outName string) string {
	return fmt.Sprintf(`%s%s
resource "mso_l3out" "test" {
  template_id = mso_template.l3out_test.id
  name        = local.l3out_name
  vrf_uuid    = mso_schema_template_vrf.l3out_test_vrf_1.uuid

  route_maps = {
    interleak_uuid = mso_tenant_policies_route_map_policy_route_control.static.uuid
  }
}
`, testAccMSOL3OutPrerequisites(siteName, l3outName), testAccMSOL3OutRouteMapPolicyPrerequisites())
}

func testAccMSOL3OutRouteMapsClearConfig(siteName, l3outName string) string {
	return fmt.Sprintf(`%s%s
resource "mso_l3out" "test" {
  template_id = mso_template.l3out_test.id
  name        = local.l3out_name
  vrf_uuid    = mso_schema_template_vrf.l3out_test_vrf_1.uuid

  depends_on = [
    mso_tenant_policies_route_map_policy_route_control.outbound,
    mso_tenant_policies_route_map_policy_route_control.interleak,
    mso_tenant_policies_route_map_policy_route_control.static,
    mso_tenant_policies_route_map_policy_route_control.connected,
    mso_tenant_policies_route_map_policy_route_control.attached,
    mso_tenant_policies_route_map_policy_route_control.dampening_v4,
    mso_tenant_policies_route_map_policy_route_control.dampening_v6,
  ]

  route_maps = {
    inbound_uuid                            = ""
    outbound_uuid                           = ""
    interleak_uuid                          = ""
    static_route_redistribution_uuid        = ""
    connected_route_redistribution_uuid     = ""
    attached_host_route_redistribution_uuid = ""
  }

  bgp = {
    enabled                   = true
    route_dampening_ipv4_uuid = ""
    route_dampening_ipv6_uuid = ""
  }
}
`, testAccMSOL3OutPrerequisites(siteName, l3outName), testAccMSOL3OutRouteMapPolicyPrerequisites())
}

func testAccMSOL3OutRouteMapsInboundAttachConfig(siteName, l3outName string) string {
	return testAccMSOL3OutRouteMapsInboundConfig(siteName, l3outName, `
  import_route_control_enabled = true
  route_maps = {
    inbound_uuid = mso_tenant_policies_route_map_policy_route_control.outbound.uuid
  }`)
}

func testAccMSOL3OutRouteMapsInboundReplaceConfig(siteName, l3outName string) string {
	return testAccMSOL3OutRouteMapsInboundConfig(siteName, l3outName, `
  route_maps = {
    inbound_uuid = mso_tenant_policies_route_map_policy_route_control.interleak.uuid
  }`)
}

func testAccMSOL3OutRouteMapsInboundOmittedConfig(siteName, l3outName string) string {
	return testAccMSOL3OutRouteMapsInboundConfig(siteName, l3outName, `
  description = "inbound route map omitted"`)
}

func testAccMSOL3OutRouteMapsInboundInvalidDisableConfig(siteName, l3outName string) string {
	return testAccMSOL3OutRouteMapsInboundConfig(siteName, l3outName, `
  import_route_control_enabled = false`)
}

func testAccMSOL3OutRouteMapsInboundClearConfig(siteName, l3outName string) string {
	return testAccMSOL3OutRouteMapsInboundConfig(siteName, l3outName, `
  route_maps = {
    inbound_uuid = ""
  }`)
}

func testAccMSOL3OutRouteMapsInboundConfig(siteName, l3outName, settings string) string {
	return fmt.Sprintf(`%s%s
resource "mso_l3out" "test" {
  template_id = mso_template.l3out_test.id
  name        = local.l3out_name
  vrf_uuid    = mso_schema_template_vrf.l3out_test_vrf_1.uuid%s

  depends_on = [mso_tenant_policies_route_map_policy_route_control.outbound]
}

data "mso_l3out" "route_maps" {
  template_id = mso_l3out.test.template_id
  name        = mso_l3out.test.name
}
`, testAccMSOL3OutPrerequisites(siteName, l3outName), testAccMSOL3OutRouteMapPolicyPrerequisites(), settings)
}

func testAccMSOL3OutRouteMapPolicyPrerequisites() string {
	var config strings.Builder
	config.WriteString(`
resource "mso_template" "l3out_test_route_map_policies" {
  template_name = "${local.l3out_name}_route_map_policies"
  template_type = "tenant"
  tenant_id     = mso_tenant.l3out_test.id
  sites         = [data.mso_site.l3out_test.id]
}
`)
	names := []string{"outbound", "interleak", "static", "connected", "attached", "dampening_v4", "dampening_v6"}
	for index, name := range names {
		dependency := ""
		if index > 0 {
			dependency = fmt.Sprintf(
				"\n  depends_on = [mso_tenant_policies_route_map_policy_route_control.%s]\n",
				names[index-1],
			)
		}
		fmt.Fprintf(&config, `
resource "mso_tenant_policies_route_map_policy_route_control" "%s" {
  template_id = mso_template.l3out_test_route_map_policies.id
  name        = "${local.l3out_name}_%s"
%s
}
`, name, name, dependency)
	}
	return config.String()
}

func testAccMSOL3OutOSPFEmptyConfig(siteName, l3outName string) string {
	return fmt.Sprintf(`%s
resource "mso_l3out" "test" {
  template_id = mso_template.l3out_test.id
  name        = local.l3out_name
  vrf_uuid    = mso_schema_template_vrf.l3out_test_vrf_1.uuid
  ospf        = {}
}
`, testAccMSOL3OutPrerequisites(siteName, l3outName))
}

func testAccMSOL3OutOSPFDisabledConfig(siteName, l3outName string) string {
	return fmt.Sprintf(`%s
resource "mso_l3out" "test" {
  template_id = mso_template.l3out_test.id
  name        = local.l3out_name
  vrf_uuid    = mso_schema_template_vrf.l3out_test_vrf_1.uuid
  ospf = {
    enabled = false
  }
}
`, testAccMSOL3OutPrerequisites(siteName, l3outName))
}

func testAccMSOL3OutBGPConfig(siteName, l3outName string) string {
	return fmt.Sprintf(`%s
resource "mso_l3out" "test" {
  template_id = mso_template.l3out_test.id
  name        = local.l3out_name
  vrf_uuid    = mso_schema_template_vrf.l3out_test_vrf_1.uuid
  bgp = {
    enabled = true
  }
  originate_default_route = "in_addition"
}
`, testAccMSOL3OutPrerequisites(siteName, l3outName))
}

func testAccMSOL3OutBGPOmittedConfig(siteName, l3outName string) string {
	return fmt.Sprintf(`%s
resource "mso_l3out" "test" {
  template_id             = mso_template.l3out_test.id
  name                    = local.l3out_name
  vrf_uuid                = mso_schema_template_vrf.l3out_test_vrf_1.uuid
  originate_default_route = "in_addition"
}
`, testAccMSOL3OutPrerequisites(siteName, l3outName))
}

func testAccMSOL3OutBGPOmittedUpdateConfig(siteName, l3outName string) string {
	return fmt.Sprintf(`%s
resource "mso_l3out" "test" {
  template_id             = mso_template.l3out_test.id
  name                    = local.l3out_name
  vrf_uuid                = mso_schema_template_vrf.l3out_test_vrf_1.uuid
  description             = "BGP omission update"
  originate_default_route = "in_addition"
}
`, testAccMSOL3OutPrerequisites(siteName, l3outName))
}

func testAccMSOL3OutBGPWithOSPFConfig(siteName, l3outName string) string {
	return fmt.Sprintf(`%s
resource "mso_l3out" "test" {
  template_id = mso_template.l3out_test.id
  name        = local.l3out_name
  vrf_uuid    = mso_schema_template_vrf.l3out_test_vrf_1.uuid
  bgp = {
    enabled = true
  }
  ospf = {
    enabled   = true
    area_id   = "0.0.0.3"
    area_type = "regular"
  }
}
`, testAccMSOL3OutPrerequisites(siteName, l3outName))
}

func testAccMSOL3OutBGPDisabledWithOSPFConfig(siteName, l3outName string) string {
	return fmt.Sprintf(`%s
resource "mso_l3out" "test" {
  template_id = mso_template.l3out_test.id
  name        = local.l3out_name
  vrf_uuid    = mso_schema_template_vrf.l3out_test_vrf_1.uuid
  bgp = {
    enabled = false
  }
  ospf = {
    enabled   = true
    area_id   = "0.0.0.3"
    area_type = "regular"
  }
}
`, testAccMSOL3OutPrerequisites(siteName, l3outName))
}

func testAccMSOL3OutBothProtocolsEmptyConfig(siteName, l3outName string) string {
	return fmt.Sprintf(`%s
resource "mso_l3out" "test" {
  template_id             = mso_template.l3out_test.id
  name                    = local.l3out_name
  vrf_uuid                = mso_schema_template_vrf.l3out_test_vrf_1.uuid
  bgp                     = {}
  ospf                    = {}
  originate_default_route = ""
}
`, testAccMSOL3OutPrerequisites(siteName, l3outName))
}

func testAccMSOL3OutBothProtocolsOmittedAfterEmptyConfig(siteName, l3outName string) string {
	return fmt.Sprintf(`%s
resource "mso_l3out" "test" {
  template_id             = mso_template.l3out_test.id
  name                    = local.l3out_name
  vrf_uuid                = mso_schema_template_vrf.l3out_test_vrf_1.uuid
  description             = "protocols omitted after empty"
  originate_default_route = ""
}
`, testAccMSOL3OutPrerequisites(siteName, l3outName))
}

func testAccMSOL3OutBothProtocolsDisabledConfig(siteName, l3outName string) string {
	return fmt.Sprintf(`%s
resource "mso_l3out" "test" {
  template_id             = mso_template.l3out_test.id
  name                    = local.l3out_name
  vrf_uuid                = mso_schema_template_vrf.l3out_test_vrf_1.uuid
  description             = "protocols omitted after empty"
  originate_default_route = ""
  bgp = {
    enabled = false
  }
  ospf = {
    enabled = false
  }
}
`, testAccMSOL3OutPrerequisites(siteName, l3outName))
}

func testAccMSOL3OutBothProtocolsOmittedAfterFalseConfig(siteName, l3outName string) string {
	return fmt.Sprintf(`%s
resource "mso_l3out" "test" {
  template_id             = mso_template.l3out_test.id
  name                    = local.l3out_name
  vrf_uuid                = mso_schema_template_vrf.l3out_test_vrf_1.uuid
  description             = "protocols omitted after false"
  originate_default_route = ""
}
`, testAccMSOL3OutPrerequisites(siteName, l3outName))
}

func testAccMSOL3OutOSPFMinimalConfig(siteName, l3outName string) string {
	return fmt.Sprintf(`%s
resource "mso_l3out" "test" {
  template_id = mso_template.l3out_test.id
  name        = local.l3out_name
  vrf_uuid    = mso_schema_template_vrf.l3out_test_vrf_1.uuid
  ospf = {
    enabled   = true
    area_id   = "0.0.0.1"
    area_type = "regular"
  }
}
`, testAccMSOL3OutPrerequisites(siteName, l3outName))
}

func testAccMSOL3OutOSPFMinimalUpdateConfig(siteName, l3outName string) string {
	return fmt.Sprintf(`%s
resource "mso_l3out" "test" {
  template_id = mso_template.l3out_test.id
  name        = local.l3out_name
  vrf_uuid    = mso_schema_template_vrf.l3out_test_vrf_1.uuid
  description = "OSPF default settings update"
  ospf = {
    enabled   = true
    area_id   = "0.0.0.1"
    area_type = "regular"
  }
}
`, testAccMSOL3OutPrerequisites(siteName, l3outName))
}

func testAccMSOL3OutOSPFEnabledConfig(siteName, l3outName string) string {
	return fmt.Sprintf(`%s
resource "mso_l3out" "test" {
  template_id = mso_template.l3out_test.id
  name        = local.l3out_name
  vrf_uuid    = mso_schema_template_vrf.l3out_test_vrf_1.uuid
  ospf = {
    enabled = true
    area_id = "0.0.0.1"
    area_type = "regular"
    cost = 10
    send_redistributed_lsa = true
    originate_summary_lsa = true
    suppress_forwarding_address_in_translated_lsa = true
    originate_default_route_always = false
  }
  originate_default_route = "only"
}
`, testAccMSOL3OutPrerequisites(siteName, l3outName))
}

func testAccMSOL3OutOSPFUpdatedConfig(siteName, l3outName string) string {
	return fmt.Sprintf(`%s
resource "mso_l3out" "test" {
  template_id = mso_template.l3out_test.id
  name        = local.l3out_name
  vrf_uuid    = mso_schema_template_vrf.l3out_test_vrf_1.uuid
  ospf = {
    enabled = true
    area_id = "0.0.0.2"
    area_type = "nssa"
    cost = 20
    send_redistributed_lsa = false
    originate_summary_lsa = false
    suppress_forwarding_address_in_translated_lsa = false
    originate_default_route_always = true
  }
  originate_default_route = "in_addition"
}
`, testAccMSOL3OutPrerequisites(siteName, l3outName))
}

func testAccMSOL3OutDefaultRouteEmptyConfig(siteName, l3outName string) string {
	return fmt.Sprintf(`%s
resource "mso_l3out" "test" {
  template_id = mso_template.l3out_test.id
  name        = local.l3out_name
  vrf_uuid    = mso_schema_template_vrf.l3out_test_vrf_1.uuid
  ospf = {
    enabled = true
    area_id = "0.0.0.2"
    area_type = "nssa"
    cost = 20
    send_redistributed_lsa = false
    originate_summary_lsa = false
    suppress_forwarding_address_in_translated_lsa = false
  }
  originate_default_route = ""
}
`, testAccMSOL3OutPrerequisites(siteName, l3outName))
}

func testAccMSOL3OutOSPFOmittedConfig(siteName, l3outName string) string {
	return fmt.Sprintf(`%s
resource "mso_l3out" "test" {
  template_id = mso_template.l3out_test.id
  name        = local.l3out_name
  vrf_uuid    = mso_schema_template_vrf.l3out_test_vrf_1.uuid
}
`, testAccMSOL3OutPrerequisites(siteName, l3outName))
}

func testAccMSOL3OutOSPFOmittedUpdateConfig(siteName, l3outName string) string {
	return fmt.Sprintf(`%s
resource "mso_l3out" "test" {
  template_id = mso_template.l3out_test.id
  name        = local.l3out_name
  vrf_uuid    = mso_schema_template_vrf.l3out_test_vrf_1.uuid
  description = "OSPF omission update"
}
`, testAccMSOL3OutPrerequisites(siteName, l3outName))
}

func testAccCheckL3OutRoutingProtocol(templateID, l3outUUID *string, expected string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		template, err := ndoapi.GetTemplate(testAccAPIClient(), *templateID)
		if err != nil {
			return err
		}
		resolved, found, err := template.Find(models.NewL3OutPath(*l3outUUID, ""))
		if err != nil {
			return err
		}
		if !found {
			return fmt.Errorf("L3Out %q was not found in template %q", *l3outUUID, *templateID)
		}
		actual, _, err := ndoapi.StringField(resolved.Object, "routingProtocol", ndoapi.OptionalField)
		if err != nil {
			return err
		}
		if actual != expected {
			return fmt.Errorf("expected L3Out routingProtocol %q, got %q", expected, actual)
		}
		return nil
	}
}

func testAccCheckL3OutDeleted(templateID, l3outUUID *string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		// Require the original template to remain readable so its deletion cannot mask an orphaned L3Out.
		template, err := ndoapi.GetTemplate(testAccAPIClient(), *templateID)
		if err != nil {
			return err
		}
		_, found, err := template.Find(models.NewL3OutPath(*l3outUUID, ""))
		if err != nil {
			return err
		}
		if found {
			return fmt.Errorf("L3Out %q still exists in template %q after deletion", *l3outUUID, *templateID)
		}
		return nil
	}
}

func testAccCheckL3OutBGPDampeningCleared(templateID, l3outUUID *string) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		template, err := ndoapi.GetTemplate(testAccAPIClient(), *templateID)
		if err != nil {
			return err
		}
		resolved, found, err := template.Find(models.NewL3OutPath(*l3outUUID, ""))
		if err != nil {
			return err
		}
		if !found {
			return fmt.Errorf("L3Out %q was not found in template %q", *l3outUUID, *templateID)
		}
		advanced, _, err := ndoapi.MapField(resolved.Object, "advancedRouteMapRefs", ndoapi.OptionalField)
		if err != nil {
			return err
		}
		l3out, exists := state.RootModule().Resources["mso_l3out.test"]
		if !exists {
			return fmt.Errorf("mso_l3out.test was not found in Terraform state")
		}
		outbound, _, err := ndoapi.StringField(resolved.Object, "exportRouteMapRef", ndoapi.OptionalField)
		if err != nil {
			return err
		}
		if outbound != l3out.Primary.Attributes["route_maps.outbound_uuid"] {
			return fmt.Errorf("L3Out %q did not preserve its outbound route map: %s", *l3outUUID, outbound)
		}
		for _, field := range []string{"routeDampeningV4Ref", "routeDampeningV6Ref"} {
			if value, exists := advanced[field]; exists && value != nil {
				return fmt.Errorf("L3Out %q still has %s after BGP was disabled: %v", *l3outUUID, field, value)
			}
		}
		for _, reference := range []struct{ field, policy string }{
			{"interleakRef", "interleak"},
			{"staticRouteRedistRef", "static"},
			{"connectedRouteRedistRef", "connected"},
			{"attachedHostRouteRedistRef", "attached"},
		} {
			resourceName := fmt.Sprintf("mso_tenant_policies_route_map_policy_route_control.%s", reference.policy)
			policy, exists := state.RootModule().Resources[resourceName]
			if !exists {
				return fmt.Errorf("%s was not found in Terraform state", resourceName)
			}
			if advanced[reference.field] != policy.Primary.Attributes["uuid"] {
				return fmt.Errorf("L3Out %q did not preserve %s: %v", *l3outUUID, reference.field, advanced[reference.field])
			}
		}
		return nil
	}
}

func testAccCheckL3OutRouteMapsCleared(templateID, l3outUUID *string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		template, err := ndoapi.GetTemplate(testAccAPIClient(), *templateID)
		if err != nil {
			return err
		}
		resolved, found, err := template.Find(models.NewL3OutPath(*l3outUUID, ""))
		if err != nil {
			return err
		}
		if !found {
			return fmt.Errorf("L3Out %q was not found in template %q", *l3outUUID, *templateID)
		}
		for _, field := range []string{"importRouteMapRef", "exportRouteMapRef", "advancedRouteMapRefs"} {
			if value, exists := resolved.Object[field]; exists && value != nil {
				return fmt.Errorf(
					"L3Out %q still has %s after clearing all route-map references: %v",
					*l3outUUID,
					field,
					value,
				)
			}
		}
		return nil
	}
}

// testAccCaptureResourceIdentifiers copies identifiers from Terraform state into
// Go variables for use by later test callbacks. Unlike TestCheckResourceAttrSet,
// which only validates an attribute during the current step, this preserves the
// values for operations such as out-of-band deletion and replacement checks.
func testAccCaptureResourceIdentifiers(resourceName string, templateID, resourceID *string) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		resourceState, ok := state.RootModule().Resources[resourceName]
		if !ok {
			return fmt.Errorf("%s not found in Terraform state", resourceName)
		}

		if templateID != nil {
			*templateID = resourceState.Primary.Attributes["template_id"]
		}
		if resourceID != nil {
			*resourceID = resourceState.Primary.Attributes["uuid"]
		}
		if (templateID != nil && *templateID == "") || (resourceID != nil && *resourceID == "") {
			return fmt.Errorf("%s did not have the requested identifiers in state", resourceName)
		}
		return nil
	}
}

func testAccCheckL3OutCompositeID(resourceName string) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		resourceState, ok := state.RootModule().Resources[resourceName]
		if !ok {
			return fmt.Errorf("%s not found in Terraform state", resourceName)
		}
		attributes := resourceState.Primary.Attributes
		expected := fmt.Sprintf("%s/%s", attributes["template_id"], attributes["uuid"])
		if attributes["id"] != expected {
			return fmt.Errorf("unexpected L3Out ID: got %q, want %q", attributes["id"], expected)
		}
		return nil
	}
}

// testAccAssertResourceIDChanged verifies that a replacement produced a new
// remote resource ID rather than updating the existing resource in place.
func testAccAssertResourceIDChanged(resourceName string, previousID *string) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		resourceState, ok := state.RootModule().Resources[resourceName]
		if !ok {
			return fmt.Errorf("%s not found in Terraform state", resourceName)
		}
		currentID := resourceState.Primary.Attributes["uuid"]
		if currentID == "" {
			return fmt.Errorf("%s did not have a uuid in state", resourceName)
		}
		if *previousID == "" {
			return fmt.Errorf("no previous uuid was captured for %s", resourceName)
		}
		if currentID == *previousID {
			return fmt.Errorf("%s uuid did not change after template_id replacement", resourceName)
		}
		return nil
	}
}

// testAccDeleteL3Out removes the L3Out directly through NDO to simulate
// out-of-band deletion before Terraform refreshes the resource.
func testAccDeleteL3Out(t *testing.T, templateID, l3outUUID string) {
	t.Helper()
	if templateID == "" || l3outUUID == "" {
		t.Fatal("cannot delete L3Out out of band without template_id and uuid")
	}

	msoClient := testAccAPIClient()
	template, err := ndoapi.GetTemplate(msoClient, templateID)
	if err != nil {
		t.Fatalf("unable to read L3Out template for out-of-band deletion: %v", err)
	}

	resolved, found, err := template.Find(models.NewL3OutPath(l3outUUID, ""))
	if err != nil {
		t.Fatalf("unable to resolve L3Out for out-of-band deletion: %v", err)
	}
	if !found {
		t.Fatalf("L3Out %q was not found for out-of-band deletion", l3outUUID)
	}

	if _, err := msoClient.PatchbyID(
		ndoapi.TemplateEndpoint(templateID),
		ndoapi.NewRemovePatchPayload(resolved.PatchPath()),
	); err != nil {
		t.Fatalf("unable to delete L3Out out of band: %v", err)
	}
}

func TestAccMSOL3OutInvalid(t *testing.T) {
	siteName := testAccSiteName()
	l3outName := testAccResourceName("terraform_l3out_invalid")
	defaultRouteValidationMessage := `originate_default_route must be one of "only", "in_addition" when ospf.originate_default_route_always is true`
	defaultRouteValidationError := regexp.MustCompile(
		strings.ReplaceAll(regexp.QuoteMeta(defaultRouteValidationMessage), " ", `\s+`),
	)
	dampeningValidationMessage := fmt.Sprintf(
		"%s, %s may be set only when %s is one of true",
		"bgp.route_dampening_ipv4_uuid",
		"bgp.route_dampening_ipv6_uuid",
		"bgp.enabled",
	)
	dampeningValidationError := regexp.MustCompile(
		strings.ReplaceAll(regexp.QuoteMeta(dampeningValidationMessage), " ", `\s+`),
	)

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccProviderPreCheck(t)
			testAccVersionCheck(t, "4.3")
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				PreConfig: func() {
					fmt.Println("Test: Reject OSPF always-originate when the default-route mode is omitted")
				},
				Config:      testAccMSOL3OutDefaultRouteModeMissingConfig(siteName, l3outName),
				PlanOnly:    true,
				ExpectError: defaultRouteValidationError,
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Reject OSPF always-originate with an empty default-route mode")
				},
				Config:      testAccMSOL3OutDefaultRouteModeEmptyConfig(siteName, l3outName),
				PlanOnly:    true,
				ExpectError: defaultRouteValidationError,
			},
			{
				PreConfig: func() { fmt.Println("Test: Reject OSPF settings while disabled") },
				Config:    testAccMSOL3OutOSPFDisabledWithAreaConfig(siteName, l3outName),
				PlanOnly:  true,
				ExpectError: regexp.MustCompile(
					`ospf\.area_id\s+requires\s+ospf\.enabled\s+=\s+true\.`,
				),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Reject non-empty dampening references when BGP is explicitly disabled")
				},
				Config:      testAccMSOL3OutBGPDisabledWithDampeningConfig(),
				PlanOnly:    true,
				ExpectError: dampeningValidationError,
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Reject non-empty dampening references when BGP enabled defaults to false")
				},
				Config:      testAccMSOL3OutBGPDefaultDisabledWithDampeningConfig(),
				PlanOnly:    true,
				ExpectError: dampeningValidationError,
			},
			{
				PreConfig: func() { fmt.Println("Test: Reject enabled OSPF without an area ID") },
				Config:    testAccMSOL3OutInvalidOSPFWithoutAreaIDConfig(),
				PlanOnly:  true,
				ExpectError: regexp.MustCompile(
					`ospf\.area_id\s+must\s+be\s+configured\s+when\s+ospf\.enabled\s+is\s+true\.`,
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Reject enabled OSPF without an area type") },
				Config:    testAccMSOL3OutInvalidOSPFWithoutAreaTypeConfig(),
				PlanOnly:  true,
				ExpectError: regexp.MustCompile(
					`ospf\.area_type\s+must\s+be\s+configured\s+when\s+ospf\.enabled\s+is\s+true\.`,
				),
			},
			{
				PreConfig:   func() { fmt.Println("Test: Reject an empty key in the inline annotation map") },
				Config:      testAccMSOL3OutAnnotationsEmptyKeyConfig(),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`Invalid Attribute Value Length`),
			},
			{
				PreConfig:   func() { fmt.Println("Test: Reject an empty value in the inline annotation map") },
				Config:      testAccMSOL3OutAnnotationsEmptyValueConfig(),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`Invalid Attribute Value Length`),
			},
			{
				PreConfig:   func() { fmt.Println("Test: Reject a null value in the inline annotation map") },
				Config:      testAccMSOL3OutAnnotationsNullValueConfig(),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`Null Map Value`),
			},
			{
				PreConfig:   func() { fmt.Println("Test: Reject an empty name in the inline node-group map") },
				Config:      testAccMSOL3OutNodeGroupsEmptyNameConfig(),
				ExpectError: regexp.MustCompile("Invalid Attribute Value Length"),
				PlanOnly:    true,
			},
			{
				PreConfig:   func() { fmt.Println("Test: Reject a null value in the inline node-group map") },
				Config:      testAccMSOL3OutNodeGroupsNullValueConfig(),
				ExpectError: regexp.MustCompile("Null Map Value"),
				PlanOnly:    true,
			},
			{
				PreConfig:   func() { fmt.Println("Test: Reject L3Out creation in a nonexistent template") },
				Config:      testAccMSOL3OutInvalidTemplateCreateConfig(),
				ExpectError: regexp.MustCompile(`Failed to Create L3Out`),
			},
			{
				PreConfig: func() { fmt.Println("Test: Create L3Out for invalid import reference") },
				Config:    testAccMSOL3OutInvalidImportParentConfig(siteName, l3outName),
			},
			{
				PreConfig:     func() { fmt.Println("Test: Reject import when the L3Out template does not exist") },
				ResourceName:  "mso_l3out.test",
				ImportState:   true,
				ImportStateId: "00000000-0000-0000-0000-000000000000/00000000-0000-0000-0000-000000000000",
				ExpectError: regexp.MustCompile(
					`(?i)(non-existent|not found|does not exist)`,
				),
			},
		},
	})
}

func testAccMSOL3OutDefaultRouteModeMissingConfig(siteName, l3outName string) string {
	return fmt.Sprintf(`%s
resource "mso_l3out" "test" {
  template_id = mso_template.l3out_test.id
  name        = local.l3out_name
  vrf_uuid    = mso_schema_template_vrf.l3out_test_vrf_1.uuid
  ospf = {
    enabled                         = true
    area_id                         = "0.0.0.1"
    area_type                       = "regular"
    originate_default_route_always = true
  }
}
`, testAccMSOL3OutPrerequisites(siteName, l3outName))
}

func testAccMSOL3OutDefaultRouteModeEmptyConfig(siteName, l3outName string) string {
	return fmt.Sprintf(`%s
resource "mso_l3out" "test" {
  template_id = mso_template.l3out_test.id
  name        = local.l3out_name
  vrf_uuid    = mso_schema_template_vrf.l3out_test_vrf_1.uuid
  ospf = {
    enabled                         = true
    area_id                         = "0.0.0.1"
    area_type                       = "regular"
    originate_default_route_always = true
  }
  originate_default_route = ""
}
`, testAccMSOL3OutPrerequisites(siteName, l3outName))
}

func testAccMSOL3OutOSPFDisabledWithAreaConfig(siteName, l3outName string) string {
	return fmt.Sprintf(`%s
resource "mso_l3out" "test" {
  template_id = mso_template.l3out_test.id
  name        = local.l3out_name
  vrf_uuid    = mso_schema_template_vrf.l3out_test_vrf_1.uuid
  ospf = {
    enabled = false
    area_id = "0.0.0.1"
  }
}
`, testAccMSOL3OutPrerequisites(siteName, l3outName))
}

func testAccMSOL3OutBGPDisabledWithDampeningConfig() string {
	return `
resource "mso_l3out" "test" {
  template_id = "00000000-0000-0000-0000-000000000000"
  name        = "terraform_invalid_bgp_dampening"
  vrf_uuid    = "00000000-0000-0000-0000-000000000000"
  bgp = {
    enabled                   = false
    route_dampening_ipv4_uuid = "00000000-0000-0000-0000-000000000001"
    route_dampening_ipv6_uuid = "00000000-0000-0000-0000-000000000002"
  }
}
`
}

func testAccMSOL3OutBGPDefaultDisabledWithDampeningConfig() string {
	return `
resource "mso_l3out" "test" {
  template_id = "00000000-0000-0000-0000-000000000000"
  name        = "terraform_invalid_bgp_dampening_default"
  vrf_uuid    = "00000000-0000-0000-0000-000000000000"
  bgp = {
    route_dampening_ipv6_uuid = "00000000-0000-0000-0000-000000000002"
  }
}
`
}

func testAccMSOL3OutInvalidOSPFWithoutAreaIDConfig() string {
	return `
resource "mso_l3out" "test" {
  template_id = "00000000-0000-0000-0000-000000000000"
  name        = "terraform_invalid_ospf"
  vrf_uuid    = "00000000-0000-0000-0000-000000000000"
  ospf = {
    enabled   = true
    area_type = "regular"
  }
}
`
}

func testAccMSOL3OutInvalidOSPFWithoutAreaTypeConfig() string {
	return `
resource "mso_l3out" "test" {
  template_id = "00000000-0000-0000-0000-000000000000"
  name        = "terraform_invalid_ospf"
  vrf_uuid    = "00000000-0000-0000-0000-000000000000"
  ospf = {
    enabled = true
    area_id = "0.0.0.1"
  }
}
`
}

func testAccMSOL3OutAnnotationsEmptyKeyConfig() string {
	return `resource "mso_l3out" "invalid" {
  template_id = "00000000-0000-0000-0000-000000000000"
  name        = "invalid_annotations"
  vrf_uuid    = "00000000-0000-0000-0000-000000000000"
  annotations = { "" = "network" }
}`
}

func testAccMSOL3OutAnnotationsEmptyValueConfig() string {
	return `resource "mso_l3out" "invalid" {
  template_id = "00000000-0000-0000-0000-000000000000"
  name        = "invalid_annotations"
  vrf_uuid    = "00000000-0000-0000-0000-000000000000"
  annotations = { owner = "" }
}`
}

func testAccMSOL3OutAnnotationsNullValueConfig() string {
	return `resource "mso_l3out" "invalid" {
  template_id = "00000000-0000-0000-0000-000000000000"
  name        = "invalid_annotations"
  vrf_uuid    = "00000000-0000-0000-0000-000000000000"
  annotations = { owner = null }
}`
}

func testAccMSOL3OutNodeGroupsEmptyNameConfig() string {
	return `resource "mso_l3out" "invalid" {
  template_id = "00000000-0000-0000-0000-000000000000"
  name        = "invalid_node_groups"
  vrf_uuid    = "00000000-0000-0000-0000-000000000000"
  node_groups = { "" = {} }
}`
}

func testAccMSOL3OutNodeGroupsNullValueConfig() string {
	return `resource "mso_l3out" "invalid" {
  template_id = "00000000-0000-0000-0000-000000000000"
  name        = "invalid_node_groups"
  vrf_uuid    = "00000000-0000-0000-0000-000000000000"
  node_groups = { edge = null }
}`
}

func testAccMSOL3OutInvalidTemplateCreateConfig() string {
	return `
resource "mso_l3out" "test" {
  template_id = "00000000-0000-0000-0000-000000000000"
  name        = "terraform_missing_template"
  vrf_uuid    = "00000000-0000-0000-0000-000000000000"
}
`
}

func testAccMSOL3OutInvalidImportParentConfig(siteName, l3outName string) string {
	return fmt.Sprintf(`%s
resource "mso_l3out" "test" {
  template_id = mso_template.l3out_test.id
  name        = local.l3out_name
  vrf_uuid    = mso_schema_template_vrf.l3out_test_vrf_1.uuid
}
`, testAccMSOL3OutPrerequisites(siteName, l3outName))
}

func testAccMSOL3OutPrerequisites(siteName, l3outName string) string {
	return fmt.Sprintf(`
locals {
	 l3out_name = %q
}

data "mso_site" "l3out_test" {
  name = %q
}

resource "mso_tenant" "l3out_test" {
  name = "${local.l3out_name}_tenant"

  site_associations {
    site_id = data.mso_site.l3out_test.id
  }
}

resource "mso_schema" "l3out_test" {
  name = "${local.l3out_name}_schema"

  template {
    name         = "${local.l3out_name}_schema_template"
    display_name = "${local.l3out_name}_schema_template"
    tenant_id    = mso_tenant.l3out_test.id
  }
}

resource "mso_schema_site" "l3out_test" {
  schema_id     = mso_schema.l3out_test.id
  site_id       = data.mso_site.l3out_test.id
  template_name = "${local.l3out_name}_schema_template"
}

resource "mso_schema_template_vrf" "l3out_test_vrf_1" {
  name         = "${local.l3out_name}_vrf_1"
  display_name = "${local.l3out_name}_vrf_1"
  schema_id    = mso_schema.l3out_test.id
  template     = "${local.l3out_name}_schema_template"
  layer3_multicast = true

  depends_on = [mso_schema_site.l3out_test]
}

resource "mso_schema_template_vrf" "l3out_test_vrf_2" {
  name         = "${local.l3out_name}_vrf_2"
  display_name = "${local.l3out_name}_vrf_2"
  schema_id    = mso_schema.l3out_test.id
  template     = "${local.l3out_name}_schema_template"
  layer3_multicast = true

  depends_on = [mso_schema_site.l3out_test]
}

resource "mso_schema_template_deploy_ndo" "l3out_test_vrf" {
  schema_id           = mso_schema.l3out_test.id
  template_name       = "${local.l3out_name}_schema_template"
  force_apply         = ""
  undeploy_on_destroy = true

  depends_on = [
    mso_schema_template_vrf.l3out_test_vrf_1,
    mso_schema_template_vrf.l3out_test_vrf_2,
  ]
}

resource "mso_template" "l3out_fabric_policy" {
  template_name = "${local.l3out_name}_fabric_policy"
  template_type = "fabric_policy"
  sites         = [data.mso_site.l3out_test.id]
}

resource "mso_fabric_policies_l3_domain" "l3out_test_domain_1" {
  template_id = mso_template.l3out_fabric_policy.id
  name        = "${local.l3out_name}_l3_domain_1"
}

resource "mso_fabric_policies_l3_domain" "l3out_test_domain_2" {
  template_id = mso_template.l3out_fabric_policy.id
  name        = "${local.l3out_name}_l3_domain_2"
  depends_on  = [mso_fabric_policies_l3_domain.l3out_test_domain_1]
}

resource "mso_template" "l3out_test" {
  template_name = "${local.l3out_name}_template"
  template_type = "l3out"
  tenant_id     = mso_tenant.l3out_test.id
  sites         = [data.mso_site.l3out_test.id]

  depends_on = [mso_schema_template_deploy_ndo.l3out_test_vrf]
}
	`, l3outName, siteName,
	)
}

func testAccCheckL3OutAnnotations(templateID, l3outUUID *string, expected map[string]string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		if *templateID == "" || *l3outUUID == "" {
			return fmt.Errorf("L3Out template ID or UUID has not been captured")
		}
		template, err := ndoapi.GetTemplate(testAccAPIClient(), *templateID)
		if err != nil {
			return err
		}
		resolved, found, err := template.Find(models.NewL3OutPath(*l3outUUID, ""))
		if err != nil {
			return err
		}
		if !found {
			return fmt.Errorf("L3Out %q not found in template %q", *l3outUUID, *templateID)
		}
		var actual models.AnnotationsModel
		if err := actual.SetFromNDOObject(resolved.Object); err != nil {
			return err
		}
		if !maps.Equal(map[string]string(actual), expected) {
			return fmt.Errorf("unexpected remote annotations: got %v, want %v", actual, expected)
		}
		return nil
	}
}

func testAccReplaceL3OutAnnotations(t *testing.T, templateID, l3outUUID string, annotations models.AnnotationsModel) {
	t.Helper()
	template, err := ndoapi.GetTemplate(testAccAPIClient(), templateID)
	if err != nil {
		t.Fatalf("unable to read L3Out template: %v", err)
	}
	resolved, found, err := template.Find(models.NewL3OutPath(l3outUUID, ""))
	if err != nil {
		t.Fatalf("unable to resolve L3Out for annotation replacement: %v", err)
	}
	if !found {
		t.Fatalf("L3Out %q not found in template %q", l3outUUID, templateID)
	}
	_, err = testAccAPIClient().PatchbyID(
		ndoapi.TemplateEndpoint(templateID),
		ndoapi.NewPatchPayload(
			"replace",
			fmt.Sprintf("%s/tagAnnotations", resolved.PatchPath()),
			annotations.ToPayload(),
		),
	)
	if err != nil {
		t.Fatalf("unable to replace L3Out annotations out of band: %v", err)
	}
}
func TestAccMSOL3OutAnnotations(t *testing.T) {
	siteName := testAccSiteName()
	l3outName := testAccResourceName("terraform_l3out_annotations")
	var templateID, l3outUUID string

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccProviderPreCheck(t)
			testAccVersionCheck(t, "4.3")
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				PreConfig: func() { fmt.Println("Test: Create L3Out with annotations sharing a value") },
				Config:    testAccMSOL3OutAnnotationsCreateConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccCaptureResourceIdentifiers("mso_l3out.test", &templateID, &l3outUUID),
					resource.TestCheckResourceAttr("mso_l3out.test", "annotations.%", "2"),
					resource.TestCheckResourceAttr("mso_l3out.test", "annotations.foo", "shared"),
					resource.TestCheckResourceAttr("mso_l3out.test", "annotations.bar", "shared"),
					testAccCheckL3OutAnnotations(
						&templateID,
						&l3outUUID,
						map[string]string{"foo": "shared", "bar": "shared"},
					),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Reorder L3Out annotation keys without changing the plan") },
				Config:    testAccMSOL3OutAnnotationsReorderedConfig(siteName, l3outName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out.test", "annotations.%", "2"),
					testAccCheckL3OutAnnotations(
						&templateID,
						&l3outUUID,
						map[string]string{"foo": "shared", "bar": "shared"},
					),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Update and add L3Out annotations") },
				Config:    testAccMSOL3OutAnnotationsUpdateConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out.test", "annotations.%", "3"),
					resource.TestCheckResourceAttr("mso_l3out.test", "annotations.foo", "updated"),
					resource.TestCheckResourceAttr("mso_l3out.test", "annotations.bar", "shared"),
					resource.TestCheckResourceAttr("mso_l3out.test", "annotations.baz", "shared"),
					testAccCheckL3OutAnnotations(
						&templateID,
						&l3outUUID,
						map[string]string{"foo": "updated", "bar": "shared", "baz": "shared"},
					),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Remove one L3Out annotation") },
				Config:    testAccMSOL3OutAnnotationsRemoveOneConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out.test", "annotations.%", "2"),
					resource.TestCheckResourceAttr("mso_l3out.test", "annotations.foo", "updated"),
					resource.TestCheckResourceAttr("mso_l3out.test", "annotations.baz", "shared"),
					testAccCheckL3OutAnnotations(
						&templateID,
						&l3outUUID,
						map[string]string{"foo": "updated", "baz": "shared"},
					),
				),
			},
			{
				PreConfig:    func() { fmt.Println("Test: Import L3Out with annotations") },
				Config:       testAccMSOL3OutAnnotationsRemoveOneConfig(siteName, l3outName),
				ResourceName: "mso_l3out.test",
				ImportState:  true,
				ImportStateIdFunc: func(state *terraform.State) (string, error) {
					resourceState, ok := state.RootModule().Resources["mso_l3out.test"]
					if !ok {
						return "", fmt.Errorf("mso_l3out.test not found in Terraform state")
					}
					return fmt.Sprintf(
						"%s/%s",
						resourceState.Primary.Attributes["template_id"],
						resourceState.Primary.Attributes["uuid"],
					), nil
				},
				ImportStateVerify: true,
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Omit L3Out annotations and preserve remote values")
					testAccReplaceL3OutAnnotations(t, templateID, l3outUUID, models.AnnotationsModel{
						"foo": "updated", "baz": "shared", "external": "shared",
					})
				},
				Config: testAccMSOL3OutAnnotationsOmittedConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out.test", "annotations.%", "3"),
					resource.TestCheckResourceAttr("mso_l3out.test", "annotations.foo", "updated"),
					resource.TestCheckResourceAttr("mso_l3out.test", "annotations.baz", "shared"),
					resource.TestCheckResourceAttr("mso_l3out.test", "annotations.external", "shared"),
					testAccCheckL3OutAnnotations(
						&templateID,
						&l3outUUID,
						map[string]string{"foo": "updated", "baz": "shared", "external": "shared"},
					),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Remove all L3Out annotations with an empty map") },
				Config:    testAccMSOL3OutAnnotationsClearConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out.test", "annotations.%", "0"),
					testAccCheckL3OutAnnotations(&templateID, &l3outUUID, map[string]string{}),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Populate annotations from a computed map") },
				Config:    testAccMSOL3OutAnnotationsComputedCreateConfig(siteName, l3outName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectUnknownValue("mso_l3out.test", tfjsonpath.New("annotations")),
					},
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: testAccCheckL3OutAnnotations(
					&templateID,
					&l3outUUID,
					map[string]string{"owner": "computed-network", "purpose": "external-routing"},
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Update and remove annotations through a computed map") },
				Config:    testAccMSOL3OutAnnotationsComputedUpdateConfig(siteName, l3outName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectUnknownValue("mso_l3out.test", tfjsonpath.New("annotations")),
					},
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: testAccCheckL3OutAnnotations(
					&templateID,
					&l3outUUID,
					map[string]string{"owner": "computed-operations"},
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Clear annotations through a computed empty map") },
				Config:    testAccMSOL3OutAnnotationsComputedClearConfig(siteName, l3outName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectUnknownValue("mso_l3out.test", tfjsonpath.New("annotations")),
					},
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: testAccCheckL3OutAnnotations(&templateID, &l3outUUID, map[string]string{}),
			},
		},
	})
}

func testAccMSOL3OutAnnotationsCreateConfig(siteName, l3outName string) string {
	return fmt.Sprintf(`%s
resource "mso_l3out" "test" {
  template_id = mso_template.l3out_test.id
  name        = local.l3out_name
  vrf_uuid    = mso_schema_template_vrf.l3out_test_vrf_1.uuid
  description = "initial annotations"
  annotations = {
    foo = "shared"
    bar = "shared"
  }
}
`, testAccMSOL3OutPrerequisites(siteName, l3outName))
}

func testAccMSOL3OutAnnotationsReorderedConfig(siteName, l3outName string) string {
	return fmt.Sprintf(`%s
resource "mso_l3out" "test" {
  template_id = mso_template.l3out_test.id
  name        = local.l3out_name
  vrf_uuid    = mso_schema_template_vrf.l3out_test_vrf_1.uuid
  description = "initial annotations"
  annotations = {
    bar = "shared"
    foo = "shared"
  }
}
`, testAccMSOL3OutPrerequisites(siteName, l3outName))
}

func testAccMSOL3OutAnnotationsUpdateConfig(siteName, l3outName string) string {
	return fmt.Sprintf(`%s
resource "mso_l3out" "test" {
  template_id = mso_template.l3out_test.id
  name        = local.l3out_name
  vrf_uuid    = mso_schema_template_vrf.l3out_test_vrf_1.uuid
  description = "updated annotations"
  annotations = {
    bar = "shared"
    foo = "updated"
    baz = "shared"
  }
}
`, testAccMSOL3OutPrerequisites(siteName, l3outName))
}

func testAccMSOL3OutAnnotationsRemoveOneConfig(siteName, l3outName string) string {
	return fmt.Sprintf(`%s
resource "mso_l3out" "test" {
  template_id = mso_template.l3out_test.id
  name        = local.l3out_name
  vrf_uuid    = mso_schema_template_vrf.l3out_test_vrf_1.uuid
  description = "updated annotations"
  annotations = {
    foo = "updated"
    baz = "shared"
  }
}
`, testAccMSOL3OutPrerequisites(siteName, l3outName))
}

func testAccMSOL3OutAnnotationsOmittedConfig(siteName, l3outName string) string {
	return fmt.Sprintf(`%s
resource "mso_l3out" "test" {
  template_id = mso_template.l3out_test.id
  name        = local.l3out_name
  vrf_uuid    = mso_schema_template_vrf.l3out_test_vrf_1.uuid
  description = "annotations omitted"
}
`, testAccMSOL3OutPrerequisites(siteName, l3outName))
}

func testAccMSOL3OutAnnotationsClearConfig(siteName, l3outName string) string {
	return fmt.Sprintf(`%s
resource "mso_l3out" "test" {
  template_id = mso_template.l3out_test.id
  name        = local.l3out_name
  vrf_uuid    = mso_schema_template_vrf.l3out_test_vrf_1.uuid
  description = "annotations cleared"
  annotations = {}
}
`, testAccMSOL3OutPrerequisites(siteName, l3outName))
}

func testAccMSOL3OutAnnotationsComputedCreateConfig(siteName, l3outName string) string {
	return testAccMSOL3OutAnnotationsComputedConfig(siteName, l3outName, `{
    owner   = "computed-network"
    purpose = "external-routing"
  }`)
}

func testAccMSOL3OutAnnotationsComputedUpdateConfig(siteName, l3outName string) string {
	return testAccMSOL3OutAnnotationsComputedConfig(siteName, l3outName, `{
    owner = "computed-operations"
  }`)
}

func testAccMSOL3OutAnnotationsComputedClearConfig(siteName, l3outName string) string {
	return testAccMSOL3OutAnnotationsComputedConfig(siteName, l3outName, "{}")
}

func testAccMSOL3OutAnnotationsComputedConfig(siteName, l3outName, annotations string) string {
	return fmt.Sprintf(`%s
resource "terraform_data" "annotations" {
  input = %s
}

resource "mso_l3out" "test" {
  template_id = mso_template.l3out_test.id
  name        = local.l3out_name
  vrf_uuid    = mso_schema_template_vrf.l3out_test_vrf_1.uuid
  description = "computed annotations"
  annotations = terraform_data.annotations.output
}
`, testAccMSOL3OutPrerequisites(siteName, l3outName), annotations)
}

func TestAccMSOL3OutNodeGroups(t *testing.T) {
	siteName := testAccSiteName()
	l3outName := testAccResourceName("terraform_l3out_node_map")
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccProviderPreCheck(t)
			testAccVersionCheck(t, "4.3")
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				PreConfig: func() {
					fmt.Println("Test: Create named node groups with empty settings and an empty BFD object")
				},
				Config: testAccMSOL3OutNodeGroupsCreateConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out.test", "node_groups.%", "2"),
					resource.TestCheckResourceAttr("mso_l3out.test", "node_groups.edge.bfd_multi_hop.enabled", "false"),
					resource.TestCheckResourceAttr("data.mso_l3out.nodes", "node_groups.edge.bfd_multi_hop.enabled", "false"),
				),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Configure an inline node group and expose it through the parent data source")
				},
				Config: testAccMSOL3OutNodeGroupsConfiguredConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(
						"mso_l3out.test",
						"node_groups.edge.bfd_multi_hop.key",
						"inline-node-key",
					),
					resource.TestCheckResourceAttr(
						"data.mso_l3out.nodes",
						"node_groups.edge.bfd_multi_hop.key_id",
						"7",
					),
					resource.TestCheckNoResourceAttr("data.mso_l3out.nodes", "node_groups.edge.bfd_multi_hop.key"),
				),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Resolve an entire inline node-group map from a computed expression")
				},
				Config: testAccMSOL3OutNodeGroupsComputedConfig(siteName, l3outName),
				Check: resource.TestCheckResourceAttr(
					"mso_l3out.test",
					"node_groups.edge.bfd_multi_hop.key",
					"computed-map-key",
				),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Update an inline BFD key ID while preserving omitted node-group settings")
				},
				Config: testAccMSOL3OutNodeGroupsKeyIDUpdateConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out.test", "node_groups.%", "2"),
					resource.TestCheckResourceAttr("mso_l3out.test", "node_groups.edge.description", "computed node group"),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test", "node_groups.edge.node_routing_policy_uuid",
						"mso_tenant_policies_l3out_node_routing_policy.first", "uuid",
					),
					resource.TestCheckResourceAttr("mso_l3out.test", "node_groups.edge.target_dscp", "cs5"),
					resource.TestCheckResourceAttr("mso_l3out.test", "node_groups.edge.bfd_multi_hop.enabled", "true"),
					resource.TestCheckResourceAttr(
						"mso_l3out.test", "node_groups.edge.bfd_multi_hop.authentication_enabled", "true",
					),
					resource.TestCheckResourceAttr("mso_l3out.test", "node_groups.edge.bfd_multi_hop.key_id", "12"),
					resource.TestCheckResourceAttr(
						"mso_l3out.test", "node_groups.edge.bfd_multi_hop.key", "computed-map-key",
					),
					resource.TestCheckResourceAttr("mso_l3out.test", "node_groups.keep.description", ""),
					resource.TestCheckResourceAttr("mso_l3out.test", "node_groups.keep.bfd_multi_hop.enabled", "false"),
					resource.TestCheckResourceAttr(
						"data.mso_l3out.nodes", "node_groups.edge.description", "computed node group",
					),
					resource.TestCheckResourceAttrPair(
						"data.mso_l3out.nodes", "node_groups.edge.node_routing_policy_uuid",
						"mso_tenant_policies_l3out_node_routing_policy.first", "uuid",
					),
					resource.TestCheckResourceAttr("data.mso_l3out.nodes", "node_groups.edge.target_dscp", "cs5"),
					resource.TestCheckResourceAttr(
						"data.mso_l3out.nodes", "node_groups.edge.bfd_multi_hop.authentication_enabled", "true",
					),
					resource.TestCheckResourceAttr("data.mso_l3out.nodes", "node_groups.edge.bfd_multi_hop.key_id", "12"),
					resource.TestCheckNoResourceAttr("data.mso_l3out.nodes", "node_groups.edge.bfd_multi_hop.key"),
				),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Update an inline description while preserving the omitted BFD object")
				},
				Config: testAccMSOL3OutNodeGroupsDescriptionUpdateConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out.test", "node_groups.%", "2"),
					resource.TestCheckResourceAttr(
						"mso_l3out.test", "node_groups.edge.description", "updated inline node group",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test", "node_groups.edge.node_routing_policy_uuid",
						"mso_tenant_policies_l3out_node_routing_policy.first", "uuid",
					),
					resource.TestCheckResourceAttr("mso_l3out.test", "node_groups.edge.target_dscp", "cs5"),
					resource.TestCheckResourceAttr("mso_l3out.test", "node_groups.edge.bfd_multi_hop.enabled", "true"),
					resource.TestCheckResourceAttr(
						"mso_l3out.test", "node_groups.edge.bfd_multi_hop.authentication_enabled", "true",
					),
					resource.TestCheckResourceAttr("mso_l3out.test", "node_groups.edge.bfd_multi_hop.key_id", "12"),
					resource.TestCheckResourceAttr(
						"mso_l3out.test", "node_groups.edge.bfd_multi_hop.key", "computed-map-key",
					),
					resource.TestCheckResourceAttr("mso_l3out.test", "node_groups.keep.description", ""),
					resource.TestCheckResourceAttr("mso_l3out.test", "node_groups.keep.bfd_multi_hop.enabled", "false"),
					resource.TestCheckResourceAttr(
						"data.mso_l3out.nodes", "node_groups.edge.description", "updated inline node group",
					),
					resource.TestCheckResourceAttrPair(
						"data.mso_l3out.nodes", "node_groups.edge.node_routing_policy_uuid",
						"mso_tenant_policies_l3out_node_routing_policy.first", "uuid",
					),
					resource.TestCheckResourceAttr("data.mso_l3out.nodes", "node_groups.edge.target_dscp", "cs5"),
					resource.TestCheckResourceAttr(
						"data.mso_l3out.nodes", "node_groups.edge.bfd_multi_hop.authentication_enabled", "true",
					),
					resource.TestCheckResourceAttr("data.mso_l3out.nodes", "node_groups.edge.bfd_multi_hop.key_id", "12"),
					resource.TestCheckNoResourceAttr("data.mso_l3out.nodes", "node_groups.edge.bfd_multi_hop.key"),
				),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Import the parent L3Out with an authenticated inline node group")
				},
				ResourceName:            "mso_l3out.test",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"node_groups.edge.bfd_multi_hop.key"},
				ImportStateCheck: func(states []*terraform.InstanceState) error {
					if len(states) != 1 {
						return fmt.Errorf("expected one imported L3Out, got %d", len(states))
					}
					if _, exists := states[0].Attributes["node_groups.edge.bfd_multi_hop.key"]; exists {
						return fmt.Errorf("import recovered an inline node-group authentication secret")
					}
					return nil
				},
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Preserve an omitted node-group map during an unrelated parent update")
				},
				Config: testAccMSOL3OutNodeGroupsOmittedConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out.test", "node_groups.%", "2"),
					resource.TestCheckResourceAttr(
						"mso_l3out.test", "node_groups.edge.description", "updated inline node group",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test", "node_groups.edge.node_routing_policy_uuid",
						"mso_tenant_policies_l3out_node_routing_policy.first", "uuid",
					),
					resource.TestCheckResourceAttr("mso_l3out.test", "node_groups.edge.target_dscp", "cs5"),
					resource.TestCheckResourceAttr("mso_l3out.test", "node_groups.edge.bfd_multi_hop.enabled", "true"),
					resource.TestCheckResourceAttr(
						"mso_l3out.test", "node_groups.edge.bfd_multi_hop.authentication_enabled", "true",
					),
					resource.TestCheckResourceAttr("mso_l3out.test", "node_groups.edge.bfd_multi_hop.key_id", "12"),
					resource.TestCheckResourceAttr(
						"mso_l3out.test", "node_groups.edge.bfd_multi_hop.key", "computed-map-key",
					),
					resource.TestCheckResourceAttr("mso_l3out.test", "node_groups.keep.description", ""),
					resource.TestCheckResourceAttr("mso_l3out.test", "node_groups.keep.bfd_multi_hop.enabled", "false"),
					resource.TestCheckResourceAttr("data.mso_l3out.nodes", "node_groups.%", "2"),
					resource.TestCheckResourceAttr(
						"data.mso_l3out.nodes", "node_groups.edge.description", "updated inline node group",
					),
					resource.TestCheckResourceAttrPair(
						"data.mso_l3out.nodes", "node_groups.edge.node_routing_policy_uuid",
						"mso_tenant_policies_l3out_node_routing_policy.first", "uuid",
					),
					resource.TestCheckResourceAttr("data.mso_l3out.nodes", "node_groups.edge.target_dscp", "cs5"),
					resource.TestCheckResourceAttr(
						"data.mso_l3out.nodes", "node_groups.edge.bfd_multi_hop.authentication_enabled", "true",
					),
					resource.TestCheckResourceAttr("data.mso_l3out.nodes", "node_groups.edge.bfd_multi_hop.key_id", "12"),
					resource.TestCheckNoResourceAttr("data.mso_l3out.nodes", "node_groups.edge.bfd_multi_hop.key"),
				),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Update and append inline groups before removing old group indexes")
				},
				Config: testAccMSOL3OutNodeGroupsUpdateConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out.test", "node_groups.%", "3"),
					resource.TestCheckResourceAttr("mso_l3out.test", "node_groups.keep.description", "preserved group"),
					resource.TestCheckResourceAttr(
						"mso_l3out.test",
						"node_groups.new_a.bfd_multi_hop.authentication_enabled",
						"false",
					),
					resource.TestCheckResourceAttr("mso_l3out.test", "node_groups.new_z.bfd_multi_hop.enabled", "true"),
					resource.TestCheckResourceAttr(
						"mso_l3out.test", "node_groups.new_z.bfd_multi_hop.authentication_enabled", "false",
					),
					resource.TestCheckResourceAttr("data.mso_l3out.nodes", "node_groups.new_a.bfd_multi_hop.enabled", "true"),
					resource.TestCheckNoResourceAttr("mso_l3out.test", "node_groups.edge.description"),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Clear all inline node groups") },
				Config:    testAccMSOL3OutNodeGroupsClearConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out.test", "node_groups.%", "0"),
					resource.TestCheckResourceAttr("data.mso_l3out.nodes", "node_groups.%", "0"),
				),
			},
		},
	})
}

func testAccMSOL3OutNodeGroupsCreateConfig(siteName, l3outName string) string {
	return testAccMSOL3OutNodeGroupsConfig(siteName, l3outName, `node_groups = {
  edge = { bfd_multi_hop = {} }
  keep = {}
}`, "")
}

func testAccMSOL3OutNodeGroupsConfiguredConfig(siteName, l3outName string) string {
	return testAccMSOL3OutNodeGroupsConfig(siteName, l3outName, fmt.Sprintf(`node_groups = {
  edge = { %s }
  keep = {}
}`, testAccNodeGroupFullSettings("first", "inline-node-key")), `description = "configured inline groups"`)
}

func testAccMSOL3OutNodeGroupsComputedConfig(siteName, l3outName string) string {
	return fmt.Sprintf(`%s
resource "terraform_data" "node_groups" {
  input = {
    edge = {
      description = "computed node group"
      node_routing_policy_uuid = mso_tenant_policies_l3out_node_routing_policy.first.uuid
      bfd_multi_hop = {
        enabled                = true
        authentication_enabled = true
        key_id = 11
        key = "computed-map-key"
      }
    }
    keep = {}
  }
}
`, testAccMSOL3OutNodeGroupsConfig(siteName, l3outName, "node_groups = terraform_data.node_groups.output", ""))
}

func testAccMSOL3OutNodeGroupsKeyIDUpdateConfig(siteName, l3outName string) string {
	return testAccMSOL3OutNodeGroupsConfig(siteName, l3outName, `node_groups = {
  edge = { bfd_multi_hop = { enabled = true, key_id = 12 } }
  keep = {}
}`, "")
}

func testAccMSOL3OutNodeGroupsDescriptionUpdateConfig(siteName, l3outName string) string {
	return testAccMSOL3OutNodeGroupsConfig(siteName, l3outName, `node_groups = {
  edge = { description = "updated inline node group" }
  keep = {}
}`, "")
}

func testAccMSOL3OutNodeGroupsOmittedConfig(siteName, l3outName string) string {
	return testAccMSOL3OutNodeGroupsConfig(
		siteName,
		l3outName,
		"",
		`description = "parent-only update"`,
	)
}

func testAccMSOL3OutNodeGroupsUpdateConfig(siteName, l3outName string) string {
	return testAccMSOL3OutNodeGroupsConfig(siteName, l3outName, `node_groups = {
  keep = { description = "preserved group" }
  new_a = { bfd_multi_hop = { enabled = true, authentication_enabled = false } }
  new_z = { bfd_multi_hop = { enabled = true } }
}`, "")
}

func testAccMSOL3OutNodeGroupsClearConfig(siteName, l3outName string) string {
	return testAccMSOL3OutNodeGroupsConfig(siteName, l3outName, "node_groups = {}", "")
}

func testAccMSOL3OutNodeGroupsConfig(siteName, l3outName, groups, extra string) string {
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
  %s
  %s
}
data "mso_l3out" "nodes" {
  template_id = mso_l3out.test.template_id
  name = mso_l3out.test.name
}
`, testAccMSOL3OutNodeGroupPrerequisites(siteName, l3outName), groups, extra)
}

func TestAccMSOL3OutInterfaceGroups(t *testing.T) {
	siteName := testAccSiteName()
	l3outName := testAccResourceName("terraform_l3out_interface_groups")
	var templateID string
	var l3outUUID string
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccProviderPreCheck(t)
			testAccVersionCheck(t, "4.3")
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				PreConfig: func() { fmt.Println("Test: Create L3Out with four interface groups") },
				Config:    testAccMSOL3OutInterfaceGroupsCreateConfig(siteName, l3outName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccCaptureResourceIdentifiers("mso_l3out.test", &templateID, &l3outUUID),
					resource.TestCheckResourceAttr("mso_l3out.test", "interface_groups.%", "4"),
					resource.TestCheckResourceAttr("mso_l3out.test", "interface_groups.edge.bfd.key_id", "20"),
					resource.TestCheckResourceAttr(
						"mso_l3out.test",
						"interface_groups.edge.bfd_multi_hop.key_id",
						"30",
					),
					resource.TestCheckResourceAttr("mso_l3out.test", "interface_groups.edge.bfd.key", "bfd-secret"),
					resource.TestCheckResourceAttr(
						"mso_l3out.test",
						"interface_groups.edge.bfd_multi_hop.key",
						"multi-hop-secret",
					),
					resource.TestCheckResourceAttr("mso_l3out.test", "interface_groups.edge.ospf.key", "ospf-secret"),
					resource.TestCheckResourceAttr(
						"mso_l3out.test",
						"interface_groups.edge.ospf.authentication_type",
						"md5",
					),
					resource.TestCheckResourceAttr(
						"mso_l3out.test",
						"interface_groups.backup.description",
						"backup group",
					),
					resource.TestCheckResourceAttr(
						"mso_l3out.test",
						"interface_groups.middle.description",
						"middle group",
					),
					resource.TestCheckResourceAttr("mso_l3out.test", "interface_groups.tail.description", "tail group"),
				),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Update interface group attributes while retaining authentication keys")
				},
				Config: testAccMSOL3OutInterfaceGroupsUpdateConfig(siteName, l3outName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out.test", "interface_groups.edge.bfd.key_id", "21"),
					resource.TestCheckResourceAttr(
						"mso_l3out.test",
						"interface_groups.edge.bfd_multi_hop.key_id",
						"31",
					),
					resource.TestCheckResourceAttr("mso_l3out.test", "interface_groups.edge.bfd.key", "bfd-secret"),
					resource.TestCheckResourceAttr(
						"mso_l3out.test",
						"interface_groups.edge.bfd_multi_hop.key",
						"multi-hop-secret",
					),
					resource.TestCheckResourceAttr("mso_l3out.test", "interface_groups.edge.ospf.key", "ospf-secret"),
					resource.TestCheckResourceAttr(
						"mso_l3out.test",
						"interface_groups.edge.ospf.authentication_type",
						"simple",
					),
					resource.TestCheckResourceAttr(
						"mso_l3out.test",
						"interface_groups.backup.description",
						"updated backup",
					),
					testAccCheckL3OutInterfaceGroupOrder(
						&templateID,
						&l3outUUID,
						[]string{"backup", "edge", "middle", "tail"},
					),
				),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Preserve omitted keys in configured inline authentication objects")
				},
				Config: testAccMSOL3OutInterfaceGroupsPartialAuthenticationConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out.test", "interface_groups.edge.bfd.key", "bfd-secret"),
					resource.TestCheckResourceAttr(
						"mso_l3out.test",
						"interface_groups.edge.bfd_multi_hop.key",
						"multi-hop-secret",
					),
					resource.TestCheckResourceAttr("mso_l3out.test", "interface_groups.edge.ospf.key", "ospf-secret"),
				),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Rotate inline credentials while preserving omitted authentication modes and IDs")
				},
				Config: testAccMSOL3OutInterfaceGroupsModesOmittedConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out.test", "interface_groups.edge.bfd.key", "bfd-mode-omitted"),
					resource.TestCheckResourceAttr("mso_l3out.test", "interface_groups.edge.bfd.key_id", "21"),
					resource.TestCheckResourceAttr("mso_l3out.test", "interface_groups.edge.ospf.key", "ospf-mode-key"),
				),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Update and add interface groups while removing two nonadjacent groups")
				},
				Config: testAccMSOL3OutInterfaceGroupsMixedPatchConfig(siteName, l3outName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out.test", "interface_groups.%", "3"),
					resource.TestCheckResourceAttr(
						"mso_l3out.test",
						"interface_groups.edge.description",
						"edge group after mixed patch",
					),
					resource.TestCheckResourceAttr(
						"mso_l3out.test",
						"interface_groups.tail.description",
						"tail group after mixed patch",
					),
					resource.TestCheckResourceAttr("mso_l3out.test", "interface_groups.new.description", "new group"),
					testAccCheckL3OutInterfaceGroups(&templateID, &l3outUUID, map[string]string{
						"edge": "edge group after mixed patch",
						"new":  "new group",
						"tail": "tail group after mixed patch",
					}),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Retain one interface group") },
				Config:    testAccMSOL3OutInterfaceGroupsRemoveOneConfig(siteName, l3outName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out.test", "interface_groups.%", "1"),
					resource.TestCheckResourceAttr("mso_l3out.test", "interface_groups.edge.bfd.key_id", "21"),
					resource.TestCheckResourceAttr(
						"mso_l3out.test",
						"interface_groups.edge.bfd_multi_hop.key_id",
						"31",
					),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Clear all L3Out interface groups") },
				Config:    testAccMSOL3OutInterfaceGroupsEmptyConfig(siteName, l3outName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.TestCheckResourceAttr("mso_l3out.test", "interface_groups.%", "0"),
			},
			{
				PreConfig: func() { fmt.Println("Test: Add interface groups after clearing the collection") },
				Config:    testAccMSOL3OutInterfaceGroupsCreateConfig(siteName, l3outName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.TestCheckResourceAttr("mso_l3out.test", "interface_groups.%", "4"),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Omit configured interface groups during an unrelated update")
				},
				Config: testAccMSOL3OutInterfaceGroupsOmittedConfig(siteName, l3outName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out.test", "description", "interface groups omitted"),
					resource.TestCheckResourceAttr("mso_l3out.test", "interface_groups.%", "4"),
					resource.TestCheckResourceAttr(
						"mso_l3out.test",
						"interface_groups.edge.bfd_multi_hop.key_id",
						"30",
					),
					resource.TestCheckResourceAttr(
						"mso_l3out.test",
						"interface_groups.edge.bfd_multi_hop.key",
						"multi-hop-secret",
					),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Manage an interface group without optional settings") },
				Config:    testAccMSOL3OutInterfaceGroupsEmptyGroupConfig(siteName, l3outName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mso_l3out.test", "interface_groups.%", "1"),
					resource.TestCheckResourceAttr("mso_l3out.test", "interface_groups.empty.bfd.enabled", "false"),
					resource.TestCheckResourceAttr(
						"mso_l3out.test",
						"interface_groups.empty.bfd_multi_hop.enabled",
						"false",
					),
					resource.TestCheckResourceAttr("mso_l3out.test", "interface_groups.empty.ospf.enabled", "false"),
				),
			},
			{
				PreConfig:    func() { fmt.Println("Test: Import L3Out with an interface group") },
				Config:       testAccMSOL3OutInterfaceGroupsEmptyGroupConfig(siteName, l3outName),
				ResourceName: "mso_l3out.test",
				ImportState:  true,
				ImportStateIdFunc: func(state *terraform.State) (string, error) {
					l3out, ok := state.RootModule().Resources["mso_l3out.test"]
					if !ok {
						return "", fmt.Errorf("mso_l3out.test not found in Terraform state")
					}
					return l3out.Primary.Attributes["id"], nil
				},
				ImportStateVerify: true,
			},
		},
	})
}

func testAccCheckL3OutInterfaceGroupOrder(templateID, l3outUUID *string, expected []string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		template, err := ndoapi.GetTemplate(testAccAPIClient(), *templateID)
		if err != nil {
			return err
		}
		l3out, err := template.FindRequired(models.NewL3OutPath(*l3outUUID, ""))
		if err != nil {
			return err
		}
		groups, _, err := ndoapi.ListField(l3out.Object, "interfaceGroups", ndoapi.RequiredField)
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
		for index, item := range groups {
			group, ok := item.(map[string]any)
			if !ok {
				return fmt.Errorf("NDO interfaceGroups[%d] has unexpected type %T", index, item)
			}
			name, _, err := ndoapi.StringField(group, "name", ndoapi.RequiredNonEmptyField)
			if err != nil {
				return fmt.Errorf("NDO interfaceGroups[%d]: %w", index, err)
			}
			if name != expected[index] {
				return fmt.Errorf(
					"unexpected remote interface group at index %d: got %q, want %q",
					index,
					name,
					expected[index],
				)
			}
		}
		return nil
	}
}

func testAccMSOL3OutInterfaceGroupsBaseConfig(siteName, l3outName string) string {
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
`)
}

const testAccMSOL3OutInitialInterfaceGroups = `
    edge = {
      description = "edge group"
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
        key                    = "multi-hop-secret"
      }
      ospf = {
        enabled             = true
        authentication_type = "md5"
        key_id              = 10
        key                 = "ospf-secret"
      }
    }
    backup = {
      description = "backup group"
    }
    middle = {
      description = "middle group"
    }
    tail = {
      description = "tail group"
    }`

func testAccMSOL3OutInterfaceGroupsCreateConfig(siteName, l3outName string) string {
	return fmt.Sprintf(`%s
  interface_groups = {%s
  }
}
`, testAccMSOL3OutInterfaceGroupsBaseConfig(siteName, l3outName), testAccMSOL3OutInitialInterfaceGroups)
}

func testAccMSOL3OutInterfaceGroupsUpdateConfig(siteName, l3outName string) string {
	return fmt.Sprintf("%s%s", testAccMSOL3OutInterfaceGroupsBaseConfig(siteName, l3outName), `
  interface_groups = {
    edge = {
      description = "edge group"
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
        key                    = "multi-hop-secret"
      }
      ospf = {
        enabled             = true
        authentication_type = "simple"
        key_id              = 10
        key                 = "ospf-secret"
      }
    }
    backup = {
      description = "updated backup"
    }
    middle = {
      description = "middle group"
    }
    tail = {
      description = "tail group"
    }
  }
}
`)
}

func testAccMSOL3OutInterfaceGroupsMixedPatchConfig(siteName, l3outName string) string {
	return fmt.Sprintf("%s%s", testAccMSOL3OutInterfaceGroupsBaseConfig(siteName, l3outName), `
  interface_groups = {
    edge = {
      description = "edge group after mixed patch"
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
        key                    = "multi-hop-secret"
      }
      ospf = {
        enabled             = true
        authentication_type = "simple"
        key_id              = 10
        key                 = "ospf-secret"
      }
    }
    new = {
      description = "new group"
    }
    tail = {
      description = "tail group after mixed patch"
    }
  }
}
`)
}

func testAccMSOL3OutInterfaceGroupsRemoveOneConfig(siteName, l3outName string) string {
	return fmt.Sprintf("%s%s", testAccMSOL3OutInterfaceGroupsBaseConfig(siteName, l3outName), `
  interface_groups = {
    edge = {
      description = "edge group"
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
        key                    = "multi-hop-secret"
      }
      ospf = {
        enabled             = true
        authentication_type = "simple"
        key_id              = 10
        key                 = "ospf-secret"
      }
    }
  }
}
`)
}

func testAccMSOL3OutInterfaceGroupsEmptyConfig(siteName, l3outName string) string {
	return fmt.Sprintf("%s%s", testAccMSOL3OutInterfaceGroupsBaseConfig(siteName, l3outName), `
  interface_groups = {}
}
`)
}

func testAccMSOL3OutInterfaceGroupsEmptyGroupConfig(siteName, l3outName string) string {
	return fmt.Sprintf("%s%s", testAccMSOL3OutInterfaceGroupsBaseConfig(siteName, l3outName), `
  interface_groups = {
    empty = {}
  }
}
`)
}

func testAccMSOL3OutInterfaceGroupsOmittedConfig(siteName, l3outName string) string {
	return fmt.Sprintf("%s%s", testAccMSOL3OutInterfaceGroupsBaseConfig(siteName, l3outName), `
  description = "interface groups omitted"
}
`)
}

func TestAccMSOL3OutInterfaceGroupReferences(t *testing.T) {
	siteName := testAccSiteName()
	l3outName := testAccResourceName("terraform_l3out_group_refs")
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccProviderPreCheck(t)
			testAccVersionCheck(t, "5.1")
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				PreConfig: func() {
					fmt.Println("Test: Configure L3Out interface group tenant references and four NetFlow types")
				},
				Config: testAccMSOL3OutInterfaceGroupAllReferencesConfig(siteName, l3outName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"interface_groups.edge.interface_routing_policy_uuid",
						"mso_tenant_policies_l3out_interface_routing_policy.routing",
						"uuid",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"interface_groups.edge.custom_qos_policy_uuid",
						"mso_tenant_policies_custom_qos_policy.qos",
						"uuid",
					),
					resource.TestCheckResourceAttr(
						"mso_l3out.test",
						"interface_groups.edge.netflow_monitor_uuids.%",
						"4",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"interface_groups.edge.netflow_monitor_uuids.ipv4",
						"mso_tenant_policies_netflow_monitor.ipv4",
						"uuid",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"interface_groups.edge.netflow_monitor_uuids.ipv6",
						"mso_tenant_policies_netflow_monitor.ipv6",
						"uuid",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"interface_groups.edge.netflow_monitor_uuids.ce",
						"mso_tenant_policies_netflow_monitor.ce",
						"uuid",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"interface_groups.edge.netflow_monitor_uuids.unspecified",
						"mso_tenant_policies_netflow_monitor.unspecified",
						"uuid",
					),
					resource.TestCheckResourceAttr("mso_l3out.test", "interface_groups.edge.qos_priority", "level6"),
				),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Replace interface group NetFlow map with two references")
				},
				Config: testAccMSOL3OutInterfaceGroupTwoReferencesConfig(siteName, l3outName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(
						"mso_l3out.test",
						"interface_groups.edge.netflow_monitor_uuids.%",
						"2",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"interface_groups.edge.netflow_monitor_uuids.ipv4",
						"mso_tenant_policies_netflow_monitor.ipv4",
						"uuid",
					),
					resource.TestCheckResourceAttrPair(
						"mso_l3out.test",
						"interface_groups.edge.netflow_monitor_uuids.ce",
						"mso_tenant_policies_netflow_monitor.ce",
						"uuid",
					),
				),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Clear parent interface group tenant references and NetFlow monitors")
				},
				Config: testAccMSOL3OutInterfaceGroupClearReferencesConfig(siteName, l3outName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(
						"mso_l3out.test",
						"interface_groups.edge.interface_routing_policy_uuid",
						"",
					),
					resource.TestCheckResourceAttr(
						"mso_l3out.test",
						"interface_groups.edge.custom_qos_policy_uuid",
						"",
					),
					resource.TestCheckResourceAttr(
						"mso_l3out.test",
						"interface_groups.edge.qos_priority",
						"unspecified",
					),
					resource.TestCheckResourceAttr(
						"mso_l3out.test",
						"interface_groups.edge.netflow_monitor_uuids.%",
						"0",
					),
				),
			},
		},
	})
}

func testAccMSOL3OutInterfaceGroupReferenceBaseConfig(siteName, l3outName string) string {
	return fmt.Sprintf("%s%s%s", testAccMSOL3OutPrerequisites(
		siteName,
		l3outName,
	), testAccMSOL3OutInterfaceGroupPolicyTenantReferencesConfig(), `
resource "mso_l3out" "test" {
  template_id = mso_template.l3out_test.id
  name        = local.l3out_name
  vrf_uuid    = mso_schema_template_vrf.l3out_test_vrf_1.uuid
  # Keep tenant policies until the L3Out and any preserved associations are removed.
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
  interface_groups = {
    edge = {
      interface_routing_policy_uuid = mso_tenant_policies_l3out_interface_routing_policy.routing.uuid
      custom_qos_policy_uuid        = mso_tenant_policies_custom_qos_policy.qos.uuid
      qos_priority                  = "level6"
`)
}

func testAccMSOL3OutInterfaceGroupAllReferencesConfig(siteName, l3outName string) string {
	return fmt.Sprintf("%s%s", testAccMSOL3OutInterfaceGroupReferenceBaseConfig(siteName, l3outName), `
      netflow_monitor_uuids = {
        ipv4        = mso_tenant_policies_netflow_monitor.ipv4.uuid
        ipv6        = mso_tenant_policies_netflow_monitor.ipv6.uuid
        ce          = mso_tenant_policies_netflow_monitor.ce.uuid
        unspecified = mso_tenant_policies_netflow_monitor.unspecified.uuid
      }
    }
  }
}
`)
}

func testAccMSOL3OutInterfaceGroupTwoReferencesConfig(siteName, l3outName string) string {
	return fmt.Sprintf("%s%s", testAccMSOL3OutInterfaceGroupReferenceBaseConfig(siteName, l3outName), `
      netflow_monitor_uuids = {
        ipv4 = mso_tenant_policies_netflow_monitor.ipv4.uuid
        ce   = mso_tenant_policies_netflow_monitor.ce.uuid
      }
    }
  }
}
`)
}

func testAccMSOL3OutInterfaceGroupClearReferencesConfig(siteName, l3outName string) string {
	return fmt.Sprintf("%s%s%s", testAccMSOL3OutPrerequisites(
		siteName,
		l3outName,
	), testAccMSOL3OutInterfaceGroupPolicyTenantReferencesConfig(), `
resource "mso_l3out" "test" {
  template_id = mso_template.l3out_test.id
  name        = local.l3out_name
  vrf_uuid    = mso_schema_template_vrf.l3out_test_vrf_1.uuid
  # Keep tenant policies until the L3Out and any preserved associations are removed.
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
  interface_groups = {
    edge = {
      interface_routing_policy_uuid = ""
      custom_qos_policy_uuid        = ""
      qos_priority                  = "unspecified"
      netflow_monitor_uuids         = {}
    }
  }
}
`)
}

func testAccMSOL3OutInvalidInterfaceGroupEmptyNameConfig() string {
	return `
resource "mso_l3out" "test" {
  template_id = "template"
  name        = "test"
  vrf_uuid    = "vrf"
  interface_groups = {
    "" = {}
  }
}
`
}

func testAccMSOL3OutInvalidInterfaceGroupNullConfig() string {
	return `
resource "mso_l3out" "test" {
  template_id = "template"
  name        = "test"
  vrf_uuid    = "vrf"
  interface_groups = {
    edge = null
  }
}
`
}

func testAccMSOL3OutInvalidInterfaceGroupEmptyNetFlowUUIDConfig() string {
	return `
resource "mso_l3out" "test" {
  template_id = "template"
  name        = "test"
  vrf_uuid    = "vrf"
  interface_groups = {
    edge = {
      netflow_monitor_uuids = {
        ipv4 = ""
      }
    }
  }
}
`
}

func testAccMSOL3OutInvalidInterfaceGroupNullNetFlowUUIDConfig() string {
	return `
resource "mso_l3out" "test" {
  template_id = "template"
  name        = "test"
  vrf_uuid    = "vrf"
  interface_groups = {
    edge = {
      netflow_monitor_uuids = {
        ipv4 = null
      }
    }
  }
}
`
}

func testAccMSOL3OutInterfaceGroupsPartialAuthenticationConfig(siteName, l3outName string) string {
	return testAccMSOL3OutInterfaceGroupsBaseConfig(siteName, l3outName) + `
  interface_groups = {
    edge = {
      description = "edge group"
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
    backup = {
      description = "updated backup"
    }
    middle = {
      description = "middle group"
    }
    tail = {
      description = "tail group"
    }
  }
}
`
}

func TestAccMSOL3OutInterfaceGroupsInvalid(t *testing.T) {
	siteName := testAccSiteName()
	l3outName := testAccResourceName("terraform_l3out_intf_guard")
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccProviderPreCheck(t)
			testAccVersionCheck(t, "4.3")
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				PreConfig:   func() { fmt.Println("Test: Reject an empty inline interface group name") },
				Config:      testAccMSOL3OutInvalidInterfaceGroupEmptyNameConfig(),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`Invalid Attribute Value Length`),
			},
			{
				PreConfig:   func() { fmt.Println("Test: Reject a null inline interface group") },
				Config:      testAccMSOL3OutInvalidInterfaceGroupNullConfig(),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`Null Map Value`),
			},
			{
				PreConfig:   func() { fmt.Println("Test: Reject an empty inline NetFlow monitor UUID") },
				Config:      testAccMSOL3OutInvalidInterfaceGroupEmptyNetFlowUUIDConfig(),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`Invalid Attribute Value Length`),
			},
			{
				PreConfig:   func() { fmt.Println("Test: Reject a null inline NetFlow monitor UUID") },
				Config:      testAccMSOL3OutInvalidInterfaceGroupNullNetFlowUUIDConfig(),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`Null Map Value`),
			},
			{
				PreConfig:   func() { fmt.Println("Test: Reject credentials without a mode in a new L3Out inline group") },
				Config:      testAccMSOL3OutInterfaceGroupsInvalidAuthenticationCreateConfig(siteName, l3outName),
				ExpectError: regexp.MustCompile(`bfd.key and bfd.key_id require effective`),
			},
			{
				PreConfig: func() { fmt.Println("Test: Create inline groups before validating a new group addition") },
				Config:    testAccMSOL3OutInterfaceGroupsCreateConfig(siteName, l3outName),
			},
			{
				PreConfig:   func() { fmt.Println("Test: Reject credentials without a mode in a new inline group addition") },
				Config:      testAccMSOL3OutInterfaceGroupsInvalidAuthenticationUpdateConfig(siteName, l3outName),
				ExpectError: regexp.MustCompile(`bfd.key and bfd.key_id require effective`),
			},
		},
	})
}

func TestAccMSOL3OutInterfaceGroupsComputed(t *testing.T) {
	siteName := testAccSiteName()
	l3outName := testAccResourceName("terraform_l3out_intf_computed")
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccProviderPreCheck(t)
			testAccVersionCheck(t, "4.3")
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				PreConfig: func() { fmt.Println("Test: Create interface groups from a computed map") },
				Config: testAccMSOL3OutInterfaceGroupsComputedConfig(
					siteName,
					l3outName,
					"computed initial",
					"computed-secret",
					false,
				),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(
						"mso_l3out.test",
						"interface_groups.edge.description",
						"computed initial",
					),
					resource.TestCheckResourceAttr(
						"mso_l3out.test",
						"interface_groups.edge.bfd.key",
						"computed-secret",
					),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Update a computed group map and authentication key") },
				Config: testAccMSOL3OutInterfaceGroupsComputedConfig(
					siteName,
					l3outName,
					"computed updated",
					"computed-rotated",
					false,
				),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(
						"mso_l3out.test",
						"interface_groups.edge.description",
						"computed updated",
					),
					resource.TestCheckResourceAttr(
						"mso_l3out.test",
						"interface_groups.edge.bfd.key",
						"computed-rotated",
					),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Clear interface groups using a computed empty map") },
				Config:    testAccMSOL3OutInterfaceGroupsComputedConfig(siteName, l3outName, "", "", true),
				Check:     resource.TestCheckResourceAttr("mso_l3out.test", "interface_groups.%", "0"),
			},
		},
	})
}

func testAccMSOL3OutInterfaceGroupsComputedConfig(siteName, l3outName, description, key string, clear bool) string {
	input := "{}"
	if !clear {
		input = fmt.Sprintf(`{
   edge = {
    description = %q
    bfd = {
     enabled = true
     authentication_enabled = true
     key_id = 7
     key = %q
    }
   }
  }`, description, key)
	}
	return fmt.Sprintf(`%s
 interface_groups = terraform_data.groups.output
}
resource "terraform_data" "groups" {
 input = %s
}
`, testAccMSOL3OutInterfaceGroupsBaseConfig(siteName, l3outName), input)
}

func testAccMSOL3OutInterfaceGroupsModesOmittedConfig(siteName, l3outName string) string {
	return testAccMSOL3OutInterfaceGroupsBaseConfig(siteName, l3outName) + `
  interface_groups = {
    edge = {
      description = "edge group"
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
    backup = {
      description = "updated backup"
    }
    middle = {
      description = "middle group"
    }
    tail = {
      description = "tail group"
    }
  }
}
`
}

const testAccMSOL3OutInvalidInterfaceGroupAuthentication = `
    invalid = {
      bfd = {
        enabled = true
        key_id  = 21
      }
    }`

func testAccMSOL3OutInterfaceGroupsInvalidAuthenticationCreateConfig(siteName, l3outName string) string {
	return fmt.Sprintf(`%s
resource "mso_l3out" "test" {
  template_id = mso_template.l3out_test.id
  name        = local.l3out_name
  vrf_uuid    = mso_schema_template_vrf.l3out_test_vrf_1.uuid
  interface_groups = {%s
  }
}
`, testAccMSOL3OutPrerequisites(siteName, l3outName), testAccMSOL3OutInvalidInterfaceGroupAuthentication)
}

func testAccMSOL3OutInterfaceGroupsInvalidAuthenticationUpdateConfig(siteName, l3outName string) string {
	return fmt.Sprintf(`%s
  interface_groups = {%s%s
  }
}
`, testAccMSOL3OutInterfaceGroupsBaseConfig(siteName, l3outName),
		testAccMSOL3OutInvalidInterfaceGroupAuthentication, testAccMSOL3OutInitialInterfaceGroups)
}

func TestAccMSOL3OutStaticRoutes(t *testing.T) {
	siteName := testAccSiteName()
	l3outName := testAccResourceName("terraform_l3out_static_routes")
	var templateID, l3outUUID string

	const resourceAddress = "mso_l3out.test"
	const dataSourceAddress = "data.mso_l3out.nodes"
	const ipv4 = "203.0.113.0/24"
	const ipv6 = "2001:db8:20::/64"
	const firstHop = "198.51.100.2"
	const secondHop = "198.51.100.3"
	const ipv6Hop = "2001:db8:10::2"
	const routes = "nodes.1/101.static_routes"
	const routeIPv4 = routes + "." + ipv4
	const routeIPv6 = routes + "." + ipv6
	const hopsIPv4 = routeIPv4 + ".next_hops"
	const trackListAddress = "mso_tenant_policies_ipsla_track_list.l3out_routes"
	const monitoringPolicyAddress = "mso_tenant_policies_ipsla_monitoring_policy.l3out_routes"

	nodesPath := tfjsonpath.New("nodes")
	routesPath := nodesPath.AtMapKey("1/101").AtMapKey("static_routes")
	hopsIPv6Path := routesPath.AtMapKey(ipv6).AtMapKey("next_hops")

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccProviderPreCheck(t)
			testAccVersionCheck(t, "4.4")
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				PreConfig: func() { fmt.Println("Test: Create an L3Out with IPv4 and IPv6 routes and next hops") },
				Config:    testAccMSOL3OutStaticRoutesCreateConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccCaptureResourceIdentifiers(resourceAddress, &templateID, &l3outUUID),
					resource.TestCheckResourceAttr(resourceAddress, routes+".%", "2"),
					resource.TestCheckResourceAttr(dataSourceAddress, routeIPv4+".prefix", ipv4),
					resource.TestCheckResourceAttr(resourceAddress, routeIPv4+".administrative_distance", "1"),
					resource.TestCheckResourceAttr(resourceAddress, routeIPv4+".bfd_tracking", "false"),
					resource.TestCheckResourceAttr(resourceAddress, routeIPv4+".next_hop_null", "false"),
					resource.TestCheckResourceAttr(resourceAddress, hopsIPv4+".%", "2"),
					resource.TestCheckResourceAttr(resourceAddress, hopsIPv4+"."+firstHop+".administrative_distance", "0"),
					resource.TestCheckResourceAttr(dataSourceAddress, hopsIPv4+"."+secondHop+".ip", secondHop),
					resource.TestCheckResourceAttr(dataSourceAddress, routeIPv6+".prefix", ipv6),
					resource.TestCheckResourceAttr(dataSourceAddress, routeIPv6+".next_hops."+ipv6Hop+".ip", ipv6Hop),
				),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
			{
				PreConfig:         func() { fmt.Println("Test: Import L3Out with static routes and next hops") },
				Config:            testAccMSOL3OutStaticRoutesCreateConfig(siteName, l3outName),
				ResourceName:      resourceAddress,
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				PreConfig: func() { fmt.Println("Test: Attach IPSLA references and switch the IPv6 route to Null0") },
				Config:    testAccMSOL3OutStaticRoutesAttachPoliciesConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair(
						resourceAddress, routeIPv4+".track_policy_uuid",
						trackListAddress, "uuid",
					),
					resource.TestCheckResourceAttrPair(
						dataSourceAddress, routeIPv4+".track_policy_uuid",
						trackListAddress, "uuid",
					),
					resource.TestCheckResourceAttrPair(
						resourceAddress, hopsIPv4+"."+firstHop+".monitoring_policy_uuid",
						monitoringPolicyAddress, "uuid",
					),
					resource.TestCheckResourceAttrPair(
						dataSourceAddress, hopsIPv4+"."+firstHop+".monitoring_policy_uuid",
						monitoringPolicyAddress, "uuid",
					),
					resource.TestCheckResourceAttr(resourceAddress, routeIPv4+".bfd_tracking", "true"),
					resource.TestCheckResourceAttr(dataSourceAddress, routeIPv4+".description", "IPv4 route"),
					resource.TestCheckResourceAttr(resourceAddress, routeIPv6+".next_hop_null", "true"),
					resource.TestCheckResourceAttr(dataSourceAddress, hopsIPv4+"."+firstHop+".description", "Primary hop"),
				),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(dataSourceAddress, hopsIPv6Path, knownvalue.MapSizeExact(0)),
				},
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Restore a managed next hop after out-of-band removal")
					testAccL3OutRemoveStaticNextHop(t, templateID, l3outUUID, ipv4, secondHop)
				},
				Config: testAccMSOL3OutStaticRoutesAttachPoliciesConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(dataSourceAddress, hopsIPv4+".%", "2"),
					resource.TestCheckResourceAttr(dataSourceAddress, hopsIPv4+"."+secondHop+".ip", secondHop),
				),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
			{
				PreConfig: func() { fmt.Println("Test: Clear a route and a next hop while clearing retained references") },
				Config:    testAccMSOL3OutStaticRoutesRemoveEntriesConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceAddress, routes+".%", "1"),
					resource.TestCheckResourceAttr(resourceAddress, hopsIPv4+".%", "1"),
					resource.TestCheckResourceAttr(resourceAddress, routeIPv4+".administrative_distance", "7"),
					resource.TestCheckResourceAttr(resourceAddress, routeIPv4+".description", ""),
					resource.TestCheckResourceAttr(resourceAddress, routeIPv4+".track_policy_uuid", ""),
					resource.TestCheckResourceAttr(resourceAddress, hopsIPv4+"."+firstHop+".monitoring_policy_uuid", ""),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Omit the next-hop map while retaining the static route") },
				Config:    testAccMSOL3OutStaticRoutesOmitNextHopsConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(dataSourceAddress, routeIPv4+".description", "Hop remains"),
					resource.TestCheckResourceAttr(dataSourceAddress, hopsIPv4+"."+firstHop+".ip", firstHop),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Set the route map to null and preserve remote membership") },
				Config:    testAccMSOL3OutStaticRoutesNullMapConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(dataSourceAddress, "description", "Leave routes unmanaged"),
					resource.TestCheckResourceAttr(resourceAddress, routes+".%", "1"),
					resource.TestCheckResourceAttr(dataSourceAddress, hopsIPv4+".%", "1"),
					resource.TestCheckResourceAttr(dataSourceAddress, hopsIPv4+"."+firstHop+".ip", firstHop),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Clear the static-route map and retain the node") },
				Config:    testAccMSOL3OutStaticRoutesClearMapConfig(siteName, l3outName),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(resourceAddress, routesPath, knownvalue.MapSizeExact(0)),
					statecheck.ExpectKnownValue(dataSourceAddress, routesPath, knownvalue.MapSizeExact(0)),
				},
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
			{
				PreConfig: func() { fmt.Println("Test: Recreate a static route before removing its parent node") },
				Config:    testAccMSOL3OutStaticRoutesRecreateConfig(siteName, l3outName),
				Check:     resource.TestCheckResourceAttr(resourceAddress, routeIPv4+".prefix", ipv4),
			},
			{
				PreConfig: func() { fmt.Println("Test: Report the NDO error when the last interface is removed") },
				Config:    testAccMSOL3OutStaticRoutesRemoveInterfaceConfig(siteName, l3outName),
				ExpectError: regexp.MustCompile(
					`(?s)Failed to Update L3Out.*node 1-101.*interface configured`,
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Remove the node and its existing static route") },
				Config:    testAccMSOL3OutStaticRoutesRemoveNodeConfig(siteName, l3outName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(resourceAddress, plancheck.ResourceActionUpdate),
						plancheck.ExpectKnownValue(resourceAddress, nodesPath, knownvalue.MapSizeExact(0)),
					},
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(dataSourceAddress, nodesPath, knownvalue.MapSizeExact(0)),
				},
			},
		},
	})
}

func testAccMSOL3OutStaticRoutesCreateConfig(siteName, l3outName string) string {
	return testAccL3OutStaticRoutesConfig(siteName, l3outName, `static_routes = {
    "203.0.113.0/24" = {
      description = "IPv4 route"
      next_hops = {
        "198.51.100.2" = { description = "Primary hop" }
        "198.51.100.3" = {}
      }
    }
    "2001:db8:20::/64" = {
      next_hops = { "2001:db8:10::2" = {} }
    }
  }`, "Create routes and next hops")
}

func testAccMSOL3OutStaticRoutesAttachPoliciesConfig(siteName, l3outName string) string {
	return testAccL3OutStaticRoutesConfig(siteName, l3outName, `static_routes = {
    "203.0.113.0/24" = {
      administrative_distance = 7
      bfd_tracking            = true
      track_policy_uuid       = mso_tenant_policies_ipsla_track_list.l3out_routes.uuid
      next_hops = {
        "198.51.100.2" = {
          monitoring_policy_uuid = mso_tenant_policies_ipsla_monitoring_policy.l3out_routes.uuid
        }
        "198.51.100.3" = {}
      }
    }
    "2001:db8:20::/64" = {
      next_hop_null = true
      next_hops     = {}
    }
  }`, "Attach policy references and switch to Null0")
}

func testAccMSOL3OutStaticRoutesRemoveEntriesConfig(siteName, l3outName string) string {
	return testAccL3OutStaticRoutesConfig(siteName, l3outName, `static_routes = {
    "203.0.113.0/24" = {
      description       = ""
      track_policy_uuid = ""
      next_hops = {
        "198.51.100.2" = {
          description           = ""
          monitoring_policy_uuid = ""
        }
      }
    }
  }`, "Remove a route and next hop and clear references")
}

func testAccMSOL3OutStaticRoutesOmitNextHopsConfig(siteName, l3outName string) string {
	return testAccL3OutStaticRoutesConfig(siteName, l3outName, `static_routes = {
    "203.0.113.0/24" = { description = "Hop remains" }
  }`, "Omit next hops")
}

func testAccMSOL3OutStaticRoutesNullMapConfig(siteName, l3outName string) string {
	return testAccL3OutStaticRoutesConfig(siteName, l3outName, "static_routes = null", "Leave routes unmanaged")
}

func testAccMSOL3OutStaticRoutesClearMapConfig(siteName, l3outName string) string {
	return testAccL3OutStaticRoutesConfig(siteName, l3outName, "static_routes = {}", "Clear static routes")
}

func testAccMSOL3OutStaticRoutesRecreateConfig(siteName, l3outName string) string {
	return testAccL3OutStaticRoutesConfig(siteName, l3outName, `static_routes = {
    "203.0.113.0/24" = { next_hop_null = true }
  }`, "Recreate a static route")
}

func testAccMSOL3OutStaticRoutesRemoveInterfaceConfig(siteName, l3outName string) string {
	return testAccL3OutNodeInterfacesConfig(siteName, l3outName, `nodes = {
    "1/101" = {
      node_router_id    = "192.0.2.254"
      routed_interfaces = {}
    }
  }`, "Remove the interface and retain the node and route") + testAccL3OutStaticRoutePolicyConfig
}

func testAccMSOL3OutStaticRoutesRemoveNodeConfig(siteName, l3outName string) string {
	return testAccL3OutNodeInterfacesConfig(siteName, l3outName, "nodes = {}", "Remove node and route") +
		testAccL3OutStaticRoutePolicyConfig
}

func testAccL3OutStaticRoutesConfig(site, name, routes, description string) string {
	nodes := fmt.Sprintf(`nodes = {
    "1/101" = {
      node_router_id = "192.0.2.254"
      routed_interfaces = {
        "eth1/11" = {
          ipv4_address = "198.51.100.1/29"
          ipv6_address = "2001:db8:10::1/64"
          mac          = "02:00:00:00:00:11"
          mtu          = "inherit"
        }
      }
      %s
    }
  }`, routes)
	return testAccL3OutNodeInterfacesConfig(site, name, nodes, description) + testAccL3OutStaticRoutePolicyConfig
}

const testAccL3OutStaticRoutePolicyConfig = `
resource "mso_template" "l3out_routes" {
  template_name = "${local.l3out_name}_routing_policies"
  template_type = "tenant"
  tenant_id     = mso_tenant.l3out_test.id
}

resource "mso_tenant_policies_ipsla_track_list" "l3out_routes" {
  template_id = mso_template.l3out_routes.id
  name        = "track_list"
}

resource "mso_tenant_policies_ipsla_monitoring_policy" "l3out_routes" {
  template_id = mso_template.l3out_routes.id
  name        = "monitoring_policy"
  sla_type    = "icmp"

  depends_on = [mso_tenant_policies_ipsla_track_list.l3out_routes]
}
`

func testAccL3OutRemoveStaticNextHop(t *testing.T, templateID, l3outUUID, prefix, ip string) {
	t.Helper()
	if templateID == "" || l3outUUID == "" {
		t.Fatal("L3Out identifiers must be available before changing the test fixture")
	}
	api := testAccAPIClient()
	template, err := ndoapi.GetTemplate(api, templateID)
	if err != nil {
		t.Fatal(err)
	}
	selector := models.NewL3OutPath(l3outUUID, "").WithSteps(
		ndoapi.PathStep{
			Field: "nodes",
			Selector: &ndoapi.ObjectSelector{Keys: []ndoapi.ObjectIdentifier{
				{Field: "podID", Value: "1"},
				{Field: "nodeID", Value: "101"},
			}},
		},
		ndoapi.PathStep{
			Field: "staticRoutes",
			Selector: &ndoapi.ObjectSelector{Keys: []ndoapi.ObjectIdentifier{
				{Field: "prefix", Value: prefix},
			}},
		},
		ndoapi.PathStep{
			Field: "nextHops",
			Selector: &ndoapi.ObjectSelector{Keys: []ndoapi.ObjectIdentifier{
				{Field: "nextHopIP", Value: ip},
			}},
		},
	)
	hop, err := template.FindRequired(selector)
	if err != nil {
		t.Fatal(err)
	}
	operation := ndoapi.NewRemovePatchPayload(hop.PatchPath())
	if _, err := api.PatchbyID(ndoapi.TemplateEndpoint(templateID), operation); err != nil {
		t.Fatalf("remove the test next hop: %s", err)
	}
}

func TestAccMSOL3OutBGPPeers(t *testing.T) {
	site, name := testAccSiteName(), testAccResourceName("terraform_l3out_bgp_peers")
	password, rotatedPassword := testAccResourceName("Bgp9"), testAccResourceName("Bgp8")
	var templateID, l3outUUID string
	const resourceAddress = "mso_l3out.test"
	const dataSourceAddress = "data.mso_l3out.nodes"
	const v4 = "198.51.100.2"
	const v6 = "2001:db8:10::2"
	const paired = "198.51.100.3,2001:db8:10::3"
	const retained = "198.51.100.4"
	const replacement = "198.51.100.2,2001:db8:10::2"
	const subinterfacePeer = "198.51.100.10"
	const floatingPeer = "203.0.113.2"
	const nodeGroupPeer = "192.0.2.2"
	const groupPeerAttribute = "node_groups.edge.bgp_peers." + nodeGroupPeer
	const passwordAttribute = groupPeerAttribute + ".password"
	const authenticationAttribute = groupPeerAttribute + ".authentication_enabled"
	const vpcPeer = "192.0.2.11,2001:db8:20::3"
	const staticRoute = "198.18.0.0/15"
	const staticNextHop = "198.51.100.5"

	subinterfaceASN := tfjsonpath.New("nodes").AtMapKey("1/101").AtMapKey("routed_subinterfaces").
		AtMapKey("eth1/12.vlan101").AtMapKey("bgp_peers").AtMapKey(subinterfacePeer).AtMapKey("remote_asn")
	floatingASN := tfjsonpath.New("nodes").AtMapKey("1/101").AtMapKey("floating_svi_interfaces").
		AtMapKey("vxlan5000").AtMapKey("bgp_peers").AtMapKey(floatingPeer).AtMapKey("remote_asn")
	nodeGroupASN := tfjsonpath.New("node_groups").AtMapKey("edge").AtMapKey("bgp_peers").
		AtMapKey(nodeGroupPeer).AtMapKey("remote_asn")
	staticRouteDescription := tfjsonpath.New("nodes").AtMapKey("1/101").AtMapKey("static_routes").
		AtMapKey(staticRoute).AtMapKey("description")
	staticNextHopIP := tfjsonpath.New("nodes").AtMapKey("1/101").AtMapKey("static_routes").
		AtMapKey(staticRoute).AtMapKey("next_hops").AtMapKey(staticNextHop).AtMapKey("ip")
	expectEmptyPlan := resource.ConfigPlanChecks{
		PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
	}
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccProviderPreCheck(t)
			testAccVersionCheck(t, "4.4")
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				PreConfig: func() { fmt.Println("Test: Create BGP peers on all five parent types and add a static route") },
				Config:    testAccMSOL3OutBGPPeersCreateConfig(site, name, password),
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccCaptureResourceIdentifiers(resourceAddress, &templateID, &l3outUUID),
					resource.TestCheckResourceAttr(dataSourceAddress, authenticationAttribute, "true"),
					resource.TestCheckNoResourceAttr(dataSourceAddress, passwordAttribute),
					testAccCheckL3OutPeerPassword(resourceAddress, passwordAttribute, password),
				),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownOutputValue("pc_peers", knownvalue.MapSizeExact(4)),
					statecheck.ExpectKnownOutputValueAtPath(
						"pc_peers", tfjsonpath.New(v4).AtMapKey("ipv4_address"), knownvalue.StringExact(v4),
					),
					statecheck.ExpectKnownOutputValueAtPath(
						"pc_peers", tfjsonpath.New(v4).AtMapKey("remote_asn"), knownvalue.Int64Exact(65001),
					),
					statecheck.ExpectKnownOutputValueAtPath(
						"pc_peers", tfjsonpath.New(v6).AtMapKey("ipv6_address"), knownvalue.StringExact(v6),
					),
					statecheck.ExpectKnownOutputValueAtPath(
						"pc_peers", tfjsonpath.New(v6).AtMapKey("remote_asn"), knownvalue.Int64Exact(65002),
					),
					statecheck.ExpectKnownOutputValueAtPath(
						"pc_peers", tfjsonpath.New(paired).AtMapKey("ipv4_address"), knownvalue.StringExact("198.51.100.3"),
					),
					statecheck.ExpectKnownOutputValueAtPath(
						"pc_peers", tfjsonpath.New(paired).AtMapKey("ipv6_address"), knownvalue.StringExact("2001:db8:10::3"),
					),
					statecheck.ExpectKnownOutputValueAtPath(
						"pc_peers", tfjsonpath.New(retained).AtMapKey("authentication_enabled"), knownvalue.Bool(false),
					),
					statecheck.ExpectKnownOutputValue("pc_peer_policy_matches", knownvalue.ObjectExact(map[string]knownvalue.Check{
						"prefix":   knownvalue.Bool(true),
						"inbound":  knownvalue.Bool(true),
						"outbound": knownvalue.Bool(true),
					})),
					statecheck.ExpectKnownOutputValueAtPath(
						"pc_peers", tfjsonpath.New(retained).AtMapKey("bgp_controls").AtMapKey("send_extended_community"),
						knownvalue.Bool(true),
					),
					statecheck.ExpectKnownOutputValueAtPath(
						"pc_peers", tfjsonpath.New(retained).AtMapKey("bgp_controls").AtMapKey("send_domain_path"),
						knownvalue.Bool(false),
					),
					statecheck.ExpectKnownOutputValueAtPath(
						"pc_peers", tfjsonpath.New(retained).AtMapKey("peer_controls").AtMapKey("enabled"),
						knownvalue.Bool(true),
					),
					statecheck.ExpectKnownOutputValueAtPath(
						"pc_peers", tfjsonpath.New(retained).AtMapKey("address_families").AtMapKey("unicast"),
						knownvalue.Bool(true),
					),
					statecheck.ExpectKnownOutputValueAtPath(
						"pc_peers", tfjsonpath.New(retained).AtMapKey("private_as_controls").AtMapKey("enabled"),
						knownvalue.Bool(true),
					),
					statecheck.ExpectKnownOutputValueAtPath(
						"vpc_peers", tfjsonpath.New(vpcPeer).AtMapKey("remote_asn"), knownvalue.Int64Exact(65008),
					),
					statecheck.ExpectKnownValue(
						resourceAddress,
						subinterfaceASN,
						knownvalue.Int64Exact(65006),
					),
					statecheck.ExpectKnownValue(
						dataSourceAddress, floatingASN,
						knownvalue.Int64Exact(65007),
					),
					statecheck.ExpectKnownValue(dataSourceAddress, nodeGroupASN, knownvalue.Int64Exact(65005)),
					statecheck.ExpectKnownValue(resourceAddress,
						tfjsonpath.New("nodes").AtMapKey("1/101").AtMapKey("static_routes").AtMapKey(staticRoute).AtMapKey("prefix"),
						knownvalue.StringExact(staticRoute),
					),
				},
				ConfigPlanChecks: expectEmptyPlan,
			},
			{
				PreConfig:               func() { fmt.Println("Test: Import an L3Out with BGP authentication status") },
				Config:                  testAccMSOL3OutImportConfig(site, name),
				ResourceName:            resourceAddress,
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{passwordAttribute},
				ImportStateCheck: func(states []*terraform.InstanceState) error {
					if len(states) != 1 || states[0].Attributes[authenticationAttribute] != "true" {
						return fmt.Errorf("import did not retain the observed BGP authentication status")
					}
					if _, present := states[0].Attributes[passwordAttribute]; present {
						return fmt.Errorf("import included a BGP password")
					}
					return nil
				},
			},
			{
				PreConfig: func() { fmt.Println("Test: Enable private-AS removal on a retained BGP peer") },
				Config:    testAccMSOL3OutBGPPeersPrivateASConfig(site, name),
				Check:     testAccCheckL3OutBGPPeerPrivateAS(&templateID, &l3outUUID),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownOutputValueAtPath(
						"pc_peers", tfjsonpath.New(retained).AtMapKey("private_as_controls").AtMapKey("remove_all"),
						knownvalue.Bool(true),
					),
				},
				ConfigPlanChecks: expectEmptyPlan,
			},
			{
				PreConfig:   func() { fmt.Println("Test: Reject duplicate BGP peer addresses across paired and single keys") },
				Config:      testAccMSOL3OutBGPPeersDuplicateAddressConfig(site, name),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`(?s)Invalid L3Out BGP peer key.*already used by another peer on this parent`),
			},
			{
				PreConfig: func() { fmt.Println("Test: Replace overlapping peer keys and clear settings on a retained peer") },
				Config:    testAccMSOL3OutBGPPeersReplaceConfig(site, name),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(dataSourceAddress, groupPeerAttribute+".description", "Managed neighbor"),
					resource.TestCheckResourceAttr(dataSourceAddress, authenticationAttribute, "true"),
					testAccCheckL3OutPeerPassword(resourceAddress, passwordAttribute, password),
				),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownOutputValue("pc_peers", knownvalue.MapSizeExact(3)),
					statecheck.ExpectKnownOutputValueAtPath(
						"pc_peers", tfjsonpath.New(replacement).AtMapKey("remote_asn"), knownvalue.Int64Exact(65012),
					),
					statecheck.ExpectKnownOutputValueAtPath(
						"pc_peers", tfjsonpath.New("2001:db8:10::3").AtMapKey("remote_asn"), knownvalue.Int64Exact(65013),
					),
					statecheck.ExpectKnownOutputValueAtPath(
						"pc_peers", tfjsonpath.New(retained).AtMapKey("description"), knownvalue.StringExact("Retained peer"),
					),
					statecheck.ExpectKnownOutputValueAtPath(
						"pc_peers", tfjsonpath.New(retained).AtMapKey("peer_prefix_policy_uuid"), knownvalue.StringExact(""),
					),
					statecheck.ExpectKnownOutputValueAtPath(
						"pc_peers", tfjsonpath.New(retained).AtMapKey("route_maps").AtMapKey("inbound_uuid"), knownvalue.StringExact(""),
					),
					statecheck.ExpectKnownOutputValueAtPath(
						"pc_peer_policy_matches", tfjsonpath.New("outbound"), knownvalue.Bool(true),
					),
					statecheck.ExpectKnownOutputValueAtPath(
						"pc_peers", tfjsonpath.New(retained).AtMapKey("bgp_controls").AtMapKey("send_extended_community"),
						knownvalue.Bool(false),
					),
					statecheck.ExpectKnownOutputValueAtPath(
						"pc_peers", tfjsonpath.New(retained).AtMapKey("bgp_controls").AtMapKey("send_domain_path"),
						knownvalue.Bool(true),
					),
					statecheck.ExpectKnownOutputValueAtPath(
						"pc_peers", tfjsonpath.New(retained).AtMapKey("peer_controls").AtMapKey("enabled"),
						knownvalue.Bool(false),
					),
					statecheck.ExpectKnownOutputValueAtPath(
						"pc_peers", tfjsonpath.New(retained).AtMapKey("address_families").AtMapKey("enabled"),
						knownvalue.Bool(false),
					),
					statecheck.ExpectKnownOutputValueAtPath(
						"pc_peers", tfjsonpath.New(retained).AtMapKey("private_as_controls").AtMapKey("enabled"),
						knownvalue.Bool(false),
					),
				},
				ConfigPlanChecks: expectEmptyPlan,
			},
			{
				PreConfig: func() { fmt.Println("Test: Update an interface and route while preserving omitted BGP peers") },
				Config:    testAccMSOL3OutBGPPeersOmittedConfig(site, name),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownOutputValue("pc_peers", knownvalue.MapSizeExact(3)),
					statecheck.ExpectKnownOutputValueAtPath(
						"pc_peers", tfjsonpath.New(replacement).AtMapKey("remote_asn"), knownvalue.Int64Exact(65012),
					),
					statecheck.ExpectKnownOutputValue("pc_target_dscp", knownvalue.StringExact("af11")),
					statecheck.ExpectKnownValue(
						dataSourceAddress, staticRouteDescription, knownvalue.StringExact("Route retained while peers clear"),
					),
					statecheck.ExpectKnownValue(dataSourceAddress, staticNextHopIP, knownvalue.StringExact(staticNextHop)),
				},
				ConfigPlanChecks: expectEmptyPlan,
			},
			{
				PreConfig: func() { fmt.Println("Test: Rotate the password of a retained BGP peer") },
				Config:    testAccMSOL3OutBGPPeersRotatePasswordConfig(site, name, rotatedPassword),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(dataSourceAddress, authenticationAttribute, "true"),
					testAccCheckL3OutPeerPassword(resourceAddress, passwordAttribute, rotatedPassword),
				),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(resourceAddress, plancheck.ResourceActionUpdate),
					},
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Restore BGP authentication disabled out of band")
					testAccDisableL3OutBGPPeerAuthentication(t, templateID, l3outUUID, nodeGroupPeer)
				},
				Config: testAccMSOL3OutBGPPeersRotatePasswordConfig(site, name, rotatedPassword),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(dataSourceAddress, authenticationAttribute, "true"),
					testAccCheckL3OutPeerPassword(resourceAddress, passwordAttribute, rotatedPassword),
				),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(resourceAddress, plancheck.ResourceActionUpdate),
					},
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
			{
				PreConfig: func() { fmt.Println("Test: Clear PC peers and disable authentication on a retained node-group peer") },
				Config:    testAccMSOL3OutBGPPeersClearConfig(site, name),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(dataSourceAddress, authenticationAttribute, "false"),
					resource.TestCheckNoResourceAttr(dataSourceAddress, passwordAttribute),
					testAccCheckL3OutPeerPassword(resourceAddress, passwordAttribute, ""),
				),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownOutputValue("pc_peers", knownvalue.MapSizeExact(0)),
					statecheck.ExpectKnownOutputValue("vpc_peers", knownvalue.MapSizeExact(1)),
					statecheck.ExpectKnownOutputValueAtPath(
						"vpc_peers", tfjsonpath.New(vpcPeer).AtMapKey("remote_asn"), knownvalue.Int64Exact(65008),
					),
					statecheck.ExpectKnownValue(
						resourceAddress,
						subinterfaceASN,
						knownvalue.Int64Exact(65006),
					),
					statecheck.ExpectKnownValue(dataSourceAddress, floatingASN, knownvalue.Int64Exact(65007)),
					statecheck.ExpectKnownValue(dataSourceAddress, nodeGroupASN, knownvalue.Int64Exact(65005)),
					statecheck.ExpectKnownValue(
						dataSourceAddress, staticRouteDescription, knownvalue.StringExact("Route retained while peers clear"),
					),
					statecheck.ExpectKnownValue(dataSourceAddress, staticNextHopIP, knownvalue.StringExact(staticNextHop)),
				},
				ConfigPlanChecks: expectEmptyPlan,
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Re-enable authentication on a retained BGP peer after clearing its password")
				},
				Config: testAccMSOL3OutBGPPeersReenableAuthenticationConfig(site, name, rotatedPassword),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(dataSourceAddress, authenticationAttribute, "true"),
					testAccCheckL3OutPeerPassword(resourceAddress, passwordAttribute, rotatedPassword),
				),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownOutputValue("pc_peers", knownvalue.MapSizeExact(0)),
				},
				ConfigPlanChecks: expectEmptyPlan,
			},
		},
	})
}

const testAccMSOL3OutBGPPeersStaticRoute = `static_routes = {
        "198.18.0.0/15" = { next_hops = { "198.51.100.5" = {} } }
      }`

const testAccMSOL3OutBGPPeersUpdatedStaticRoute = `static_routes = {
        "198.18.0.0/15" = { description = "Route retained while peers clear" }
      }`

func testAccMSOL3OutBGPPeersCreateConfig(siteName, l3outName, password string) string {
	return testAccMSOL3OutBGPPeersInitialConfig(siteName, l3outName, fmt.Sprintf("password = %q", password), false)
}

func testAccMSOL3OutBGPPeersPrivateASConfig(siteName, l3outName string) string {
	return testAccMSOL3OutBGPPeersInitialConfig(siteName, l3outName, "", true)
}

func testAccMSOL3OutBGPPeersInitialConfig(siteName, l3outName, groupPeerSettings string, removeAll bool) string {
	peers := fmt.Sprintf(`bgp_peers = {
            "198.51.100.2" = { remote_asn = 65001 }
            "2001:db8:10::2" = { remote_asn = 65002 }
            "198.51.100.3,2001:db8:10::3" = { remote_asn = 65003 }
            "198.51.100.4" = {
              remote_asn = 65004
              description = "Retained peer"
              peer_prefix_policy_uuid = mso_tenant_policies_bgp_peer_prefix_policy.l3out_test.uuid
              route_maps = {
                inbound_uuid  = mso_tenant_policies_route_map_policy_route_control.l3out_peer_route.uuid
                outbound_uuid = mso_tenant_policies_route_map_policy_route_control.l3out_peer_route.uuid
              }
              bgp_controls = {
                enabled                 = true
                send_extended_community = true
                send_domain_path        = false
              }
              peer_controls = {
                enabled = true
                bfd     = false
              }
              address_families = {
                enabled   = true
                unicast   = true
                multicast = false
              }
              private_as_controls = {
                enabled               = true
                remove_all            = %t
                replace_with_local_as = false
              }
            }
          }`, removeAll)
	return testAccMSOL3OutBGPPeersConfig(
		siteName, l3outName, groupPeerSettings, peers, testAccMSOL3OutBGPPeersStaticRoute, "Create peers and routes",
	)
}

func testAccMSOL3OutBGPPeersDuplicateAddressConfig(siteName, l3outName string) string {
	const peers = `bgp_peers = {
            "198.51.100.2" = { remote_asn = 65001 }
            "198.51.100.2,2001:db8:10::2" = { remote_asn = 65002 }
          }`
	return testAccMSOL3OutBGPPeersConfig(
		siteName, l3outName, "", peers, testAccMSOL3OutBGPPeersStaticRoute, "Invalid duplicate peer",
	)
}

func testAccMSOL3OutBGPPeersReplaceConfig(siteName, l3outName string) string {
	const peers = `bgp_peers = {
            "198.51.100.2,2001:db8:10::2" = { remote_asn = 65012 }
            "2001:db8:10::3" = { remote_asn = 65013 }
            "198.51.100.4" = {
              peer_prefix_policy_uuid = ""
              route_maps = { inbound_uuid = "" }
              bgp_controls = {
                enabled                 = true
                send_extended_community = false
                send_domain_path        = true
              }
              peer_controls       = {}
              address_families    = { enabled = false }
              private_as_controls = {}
            }
          }`
	return testAccMSOL3OutBGPPeersConfig(
		siteName, l3outName, `description = "Managed neighbor"`, peers, testAccMSOL3OutBGPPeersStaticRoute, "Replace peers",
	)
}

func testAccMSOL3OutBGPPeersOmittedConfig(siteName, l3outName string) string {
	return testAccMSOL3OutBGPPeersConfig(
		siteName, l3outName, "", `target_dscp = "af11"`, testAccMSOL3OutBGPPeersUpdatedStaticRoute, "Preserve peers",
	)
}

func testAccMSOL3OutBGPPeersRotatePasswordConfig(siteName, l3outName, password string) string {
	return testAccMSOL3OutBGPPeersConfig(
		siteName, l3outName, fmt.Sprintf("password = %q", password), `target_dscp = "af11"`,
		testAccMSOL3OutBGPPeersUpdatedStaticRoute, "Preserve peers",
	)
}

func testAccMSOL3OutBGPPeersClearConfig(siteName, l3outName string) string {
	return testAccMSOL3OutBGPPeersConfig(
		siteName, l3outName, `password = ""`, "bgp_peers = {}", testAccMSOL3OutBGPPeersUpdatedStaticRoute, "Clear PC peers",
	)
}

func testAccMSOL3OutBGPPeersReenableAuthenticationConfig(siteName, l3outName, password string) string {
	return testAccMSOL3OutBGPPeersConfig(
		siteName, l3outName, fmt.Sprintf("password = %q", password), "bgp_peers = {}",
		testAccMSOL3OutBGPPeersUpdatedStaticRoute, "Clear PC peers",
	)
}

func testAccMSOL3OutBGPPeersConfig(site, name, groupPeerSettings, pcSettings, routes, description string) string {
	body := fmt.Sprintf(`bgp = { enabled = true }
  node_groups = {
    edge = {
      bgp_peers = {
        "192.0.2.2" = {
          remote_asn = 65005
          %s
        }
      }
    }
  }
  nodes = {
    "1/101" = {
      node_router_id      = "192.0.2.254"
      node_group_policies = ["edge"]
      routed_interfaces = {
        "pc.${mso_fabric_resource_policies_port_channel_interface.l3out_test.uuid}" = {
          ipv4_address = "198.51.100.1/29"
          ipv6_address = "2001:db8:10::1/64"
          mac          = "02:00:00:00:00:11"
          mtu          = "inherit"
          %s
        }
      }
      routed_subinterfaces = {
        "eth1/12.vlan101" = {
          ipv4_address = "198.51.100.9/29"
          mac          = "02:00:00:00:00:12"
          mtu          = "inherit"
          bgp_peers    = { "198.51.100.10" = { remote_asn = 65006 } }
        }
      }
      svi_interfaces = {
        "vpc.${mso_fabric_resource_policies_virtual_port_channel_interface.l3out_test.uuid}.vlan102" = {
          ipv4_address  = "192.0.2.9/29"
          ipv6_address  = "2001:db8:20::1/64"
          mac           = "02:00:00:00:00:13"
          mtu           = "inherit"
          encapsulation = { scope = "local", mode = "trunk" }
          auto_state    = true
          side_b = {
            ipv4_address = "192.0.2.10/29"
            ipv6_address = "2001:db8:20::2/64"
          }
          bgp_peers = { "192.0.2.11,2001:db8:20::3" = { remote_asn = 65008 } }
        }
      }
      floating_svi_interfaces = {
        "vxlan5000" = {
          ipv4_address  = "203.0.113.1/24"
          mac           = "02:00:00:00:00:14"
          mtu           = "inherit"
          encapsulation = { scope = "vrf", mode = "trunk" }
          auto_state    = true
          bgp_peers     = { "203.0.113.2" = { remote_asn = 65007 } }
        }
      }
      %s
    }
    "1/102" = {
      node_router_id      = "192.0.2.253"
      node_group_policies = ["edge"]
    }
  }`, groupPeerSettings, pcSettings, routes)
	return testAccL3OutNodeChannelsConfig(site, name, body, description) + `
resource "mso_template" "l3out_peer_policies" {
  template_name = "${local.l3out_name}_peer_policies"
  template_type = "tenant"
  tenant_id     = mso_tenant.l3out_test.id
}

resource "mso_tenant_policies_route_map_policy_route_control" "l3out_peer_route" {
  template_id = mso_template.l3out_peer_policies.id
  name        = "peer_route_map"
}

resource "mso_tenant_policies_bgp_peer_prefix_policy" "l3out_test" {
  template_id = mso_template.l3out_peer_policies.id
  name        = "peer_prefix_policy"
}

locals {
  l3out_routed_pc = data.mso_l3out.nodes.nodes["1/101"].routed_interfaces[
    "pc.${mso_fabric_resource_policies_port_channel_interface.l3out_test.uuid}"
  ]
  l3out_retained_pc_peer    = try(local.l3out_routed_pc.bgp_peers["198.51.100.4"], null)
  l3out_peer_prefix_uuid    = mso_tenant_policies_bgp_peer_prefix_policy.l3out_test.uuid
  l3out_peer_route_map_uuid = mso_tenant_policies_route_map_policy_route_control.l3out_peer_route.uuid
}

output "pc_peers" {
  value = local.l3out_routed_pc.bgp_peers
}

output "pc_target_dscp" {
  value = local.l3out_routed_pc.target_dscp
}

output "pc_peer_policy_matches" {
  value = {
    prefix   = try(local.l3out_retained_pc_peer.peer_prefix_policy_uuid == local.l3out_peer_prefix_uuid, false)
    inbound  = try(local.l3out_retained_pc_peer.route_maps.inbound_uuid == local.l3out_peer_route_map_uuid, false)
    outbound = try(local.l3out_retained_pc_peer.route_maps.outbound_uuid == local.l3out_peer_route_map_uuid, false)
  }
}

output "vpc_peers" {
  value = data.mso_l3out.nodes.nodes["1/101"].svi_interfaces[
    "vpc.${mso_fabric_resource_policies_virtual_port_channel_interface.l3out_test.uuid}.vlan102"
  ].bgp_peers
}
`
}

func testAccCheckL3OutPeerPassword(resourceAddress, attribute, expected string) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		peerParent := state.RootModule().Resources[resourceAddress]
		if peerParent == nil || peerParent.Primary == nil {
			return fmt.Errorf("could not find the BGP peer's parent in state")
		}
		if observed, present := peerParent.Primary.Attributes[attribute]; !present || observed != expected {
			return fmt.Errorf("stored BGP password does not match the applied value")
		}
		return nil
	}
}

func testAccCheckL3OutBGPPeerPrivateAS(templateID, l3outUUID *string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		template, err := ndoapi.GetTemplate(testAccAPIClient(), *templateID)
		if err != nil {
			return err
		}
		peerPath := models.NewL3OutPath(*l3outUUID, "").WithSteps(
			ndoapi.PathStep{
				Field: "interfaces",
				Selector: &ndoapi.ObjectSelector{Keys: []ndoapi.ObjectIdentifier{
					{Field: "pathType", Value: "pc"},
				}},
			},
			ndoapi.PathStep{
				Field: "bgpPeers",
				Selector: &ndoapi.ObjectSelector{Keys: []ndoapi.ObjectIdentifier{
					{Field: "peerAddressV4", Value: "198.51.100.4"},
				}},
			},
		)
		peer, err := template.FindRequired(peerPath)
		if err != nil {
			return err
		}
		controls, _, err := ndoapi.MapField(peer.Object, "privateASControls", ndoapi.RequiredField)
		if err != nil {
			return err
		}
		for field, want := range map[string]bool{"removeAll": true, "removeExclusive": true, "replaceWithLocalAS": false} {
			got, _, err := ndoapi.BoolField(controls, field, ndoapi.RequiredField)
			if err != nil {
				return err
			}
			if got != want {
				return fmt.Errorf("NDO private-AS flag %s is %t, want %t", field, got, want)
			}
		}
		return nil
	}
}

func testAccDisableL3OutBGPPeerAuthentication(t *testing.T, templateID, l3outUUID, peerAddress string) {
	t.Helper()
	api := testAccAPIClient()
	template, err := ndoapi.GetTemplate(api, templateID)
	if err != nil {
		t.Fatal(err)
	}
	peerPath := models.NewL3OutPath(l3outUUID, "").WithSteps(
		ndoapi.PathStep{
			Field: "nodeGroups",
			Selector: &ndoapi.ObjectSelector{Keys: []ndoapi.ObjectIdentifier{
				{Field: "name", Value: "edge"},
			}},
		},
		ndoapi.PathStep{
			Field: "bgpPeers",
			Selector: &ndoapi.ObjectSelector{Keys: []ndoapi.ObjectIdentifier{
				{Field: "peerAddressV4", Value: peerAddress},
			}},
		},
	)
	peer, err := template.FindRequired(peerPath)
	if err != nil {
		t.Fatal(err)
	}
	if enabled, _, err := ndoapi.BoolField(peer.Object, "authEnabled", ndoapi.RequiredField); err != nil || !enabled {
		t.Fatal("expected the BGP peer to have authentication enabled before changing it out of band")
	}
	operations := ndoapi.NewPatchOperations(peer.Object, peer.PatchPath())
	operations.Set("authEnabled", false)
	operations.Remove("password")
	if _, err := operations.Apply(api, ndoapi.TemplateEndpoint(templateID)); err != nil {
		t.Fatal(err)
	}
}
