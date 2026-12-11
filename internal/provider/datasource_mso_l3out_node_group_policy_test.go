package provider

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccMSOL3OutNodeGroupPolicyDataSource(t *testing.T) {
	siteName := testAccSiteName()
	l3outName := testAccResourceName("terraform_l3out_node_data")
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccProviderPreCheck(t)
			testAccVersionCheck(t, "4.3")
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				PreConfig:   func() { fmt.Println("Test: Reject node-group data source without a name") },
				Config:      testAccMSOL3OutNodeGroupDataSourceMissingNameConfig(),
				ExpectError: regexp.MustCompile("Missing required argument"),
				PlanOnly:    true,
			},
			{
				PreConfig:   func() { fmt.Println("Test: Reject node-group data source with a nonexistent template") },
				Config:      testAccMSOL3OutNodeGroupDataSourceMissingTemplateConfig(),
				ExpectError: regexp.MustCompile("L3Out Template Not Found"),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Read a node group by its parent UUID and name without exposing the key")
				},
				Config: testAccMSOL3OutNodeGroupDataSourceCreateConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair(
						"data.mso_l3out_node_group_policy.test", "id", "mso_l3out_node_group_policy.test", "id",
					),
					resource.TestCheckResourceAttrPair(
						"data.mso_l3out_node_group_policy.test", "template_id", "mso_template.l3out_test", "id",
					),
					resource.TestCheckResourceAttrPair(
						"data.mso_l3out_node_group_policy.test", "l3out_uuid", "mso_l3out.test", "uuid",
					),
					resource.TestCheckResourceAttr("data.mso_l3out_node_group_policy.test", "name", "edge"),
					resource.TestCheckResourceAttr(
						"data.mso_l3out_node_group_policy.test", "description", "fully configured node group",
					),
					resource.TestCheckResourceAttrPair(
						"data.mso_l3out_node_group_policy.test", "node_routing_policy_uuid",
						"mso_tenant_policies_l3out_node_routing_policy.first", "uuid",
					),
					resource.TestCheckResourceAttr("data.mso_l3out_node_group_policy.test", "target_dscp", "cs5"),
					resource.TestCheckResourceAttr("data.mso_l3out_node_group_policy.test", "bfd_multi_hop.enabled", "true"),
					resource.TestCheckResourceAttr(
						"data.mso_l3out_node_group_policy.test", "bfd_multi_hop.authentication_enabled", "true",
					),
					resource.TestCheckResourceAttr(
						"data.mso_l3out_node_group_policy.test",
						"bfd_multi_hop.key_id",
						"7",
					),
					resource.TestCheckNoResourceAttr("data.mso_l3out_node_group_policy.test", "bfd_multi_hop.key"),
				),
			},
			{
				PreConfig: func() {
					fmt.Println("Test: Refresh the same node-group data source after updating the resource")
				},
				Config: testAccMSOL3OutNodeGroupDataSourceUpdateConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(
						"data.mso_l3out_node_group_policy.test", "description", "refreshed node group",
					),
					resource.TestCheckResourceAttrPair(
						"data.mso_l3out_node_group_policy.test", "node_routing_policy_uuid",
						"mso_tenant_policies_l3out_node_routing_policy.second", "uuid",
					),
					resource.TestCheckResourceAttr("data.mso_l3out_node_group_policy.test", "target_dscp", "cs3"),
					resource.TestCheckResourceAttr("data.mso_l3out_node_group_policy.test", "bfd_multi_hop.enabled", "true"),
					resource.TestCheckResourceAttr(
						"data.mso_l3out_node_group_policy.test", "bfd_multi_hop.authentication_enabled", "true",
					),
					resource.TestCheckResourceAttr("data.mso_l3out_node_group_policy.test", "bfd_multi_hop.key_id", "8"),
					resource.TestCheckNoResourceAttr("data.mso_l3out_node_group_policy.test", "bfd_multi_hop.key"),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Read a retained BFD object with authentication disabled") },
				Config:    testAccMSOL3OutNodeGroupDataSourceAuthenticationDisabledConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(
						"data.mso_l3out_node_group_policy.test", "description", "refreshed node group",
					),
					resource.TestCheckResourceAttrPair(
						"data.mso_l3out_node_group_policy.test", "node_routing_policy_uuid",
						"mso_tenant_policies_l3out_node_routing_policy.second", "uuid",
					),
					resource.TestCheckResourceAttr("data.mso_l3out_node_group_policy.test", "target_dscp", "cs3"),
					resource.TestCheckResourceAttr("data.mso_l3out_node_group_policy.test", "bfd_multi_hop.enabled", "true"),
					resource.TestCheckResourceAttr(
						"data.mso_l3out_node_group_policy.test", "bfd_multi_hop.authentication_enabled", "false",
					),
					resource.TestCheckResourceAttr("data.mso_l3out_node_group_policy.test", "bfd_multi_hop.key_id", "8"),
					resource.TestCheckNoResourceAttr("data.mso_l3out_node_group_policy.test", "bfd_multi_hop.key"),
				),
			},
			{
				PreConfig: func() { fmt.Println("Test: Refresh the data source after removing BFD settings") },
				Config:    testAccMSOL3OutNodeGroupDataSourceBFDRemovedConfig(siteName, l3outName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(
						"data.mso_l3out_node_group_policy.test", "description", "refreshed node group",
					),
					resource.TestCheckResourceAttrPair(
						"data.mso_l3out_node_group_policy.test", "node_routing_policy_uuid",
						"mso_tenant_policies_l3out_node_routing_policy.second", "uuid",
					),
					resource.TestCheckResourceAttr("data.mso_l3out_node_group_policy.test", "target_dscp", "cs3"),
					resource.TestCheckResourceAttr("data.mso_l3out_node_group_policy.test", "bfd_multi_hop.enabled", "false"),
					resource.TestCheckNoResourceAttr(
						"data.mso_l3out_node_group_policy.test", "bfd_multi_hop.authentication_enabled",
					),
					resource.TestCheckNoResourceAttr("data.mso_l3out_node_group_policy.test", "bfd_multi_hop.key_id"),
					resource.TestCheckNoResourceAttr("data.mso_l3out_node_group_policy.test", "bfd_multi_hop.key"),
				),
			},
			{
				PreConfig:   func() { fmt.Println("Test: Report a missing node group in an existing L3Out") },
				Config:      testAccMSOL3OutNodeGroupDataSourceMissingGroupConfig(siteName, l3outName),
				ExpectError: regexp.MustCompile("L3Out Node Group Policy Not Found"),
			},
			{
				PreConfig:   func() { fmt.Println("Test: Report a missing parent L3Out for the node-group data source") },
				Config:      testAccMSOL3OutNodeGroupDataSourceMissingParentConfig(siteName, l3outName),
				ExpectError: regexp.MustCompile("L3Out Not Found"),
			},
		},
	})
}

func testAccMSOL3OutNodeGroupDataSourceMissingNameConfig() string {
	return `data "mso_l3out_node_group_policy" "test" {
  template_id = "missing"
  l3out_uuid = "missing"
}`
}

func testAccMSOL3OutNodeGroupDataSourceMissingTemplateConfig() string {
	return `data "mso_l3out_node_group_policy" "test" {
  template_id = "00000000-0000-0000-0000-000000000000"
  l3out_uuid = "00000000-0000-0000-0000-000000000000"
  name = "edge"
}`
}

func testAccMSOL3OutNodeGroupDataSourceCreateConfig(siteName, l3outName string) string {
	return testAccMSOL3OutNodeGroupConfig(
		siteName, l3outName, "edge", testAccNodeGroupFullSettings("first", "datasource-node-key"),
		testAccMSOL3OutNodeGroupDataSource("mso_l3out.test.uuid", "mso_l3out_node_group_policy.test.name"),
	)
}

func testAccMSOL3OutNodeGroupDataSourceUpdateConfig(siteName, l3outName string) string {
	return testAccMSOL3OutNodeGroupConfig(
		siteName, l3outName, "edge", `
  description = "refreshed node group"
  node_routing_policy_uuid = mso_tenant_policies_l3out_node_routing_policy.second.uuid
  target_dscp = "cs3"
  bfd_multi_hop = {
    enabled = true
    key_id = 8
  }
`,
		testAccMSOL3OutNodeGroupDataSource("mso_l3out.test.uuid", "mso_l3out_node_group_policy.test.name"),
	)
}

func testAccMSOL3OutNodeGroupDataSourceAuthenticationDisabledConfig(siteName, l3outName string) string {
	return testAccMSOL3OutNodeGroupConfig(
		siteName, l3outName, "edge",
		`bfd_multi_hop = { enabled = true, authentication_enabled = false }`,
		testAccMSOL3OutNodeGroupDataSource("mso_l3out.test.uuid", "mso_l3out_node_group_policy.test.name"),
	)
}

func testAccMSOL3OutNodeGroupDataSourceBFDRemovedConfig(siteName, l3outName string) string {
	return testAccMSOL3OutNodeGroupConfig(
		siteName, l3outName, "edge", `bfd_multi_hop = { enabled = false }`,
		testAccMSOL3OutNodeGroupDataSource("mso_l3out.test.uuid", "mso_l3out_node_group_policy.test.name"),
	)
}

func testAccMSOL3OutNodeGroupDataSourceMissingGroupConfig(siteName, l3outName string) string {
	return testAccMSOL3OutNodeGroupConfig(
		siteName, l3outName, "edge", "",
		testAccMSOL3OutNodeGroupDataSource("mso_l3out.test.uuid", `"missing"`),
	)
}

func testAccMSOL3OutNodeGroupDataSourceMissingParentConfig(siteName, l3outName string) string {
	return testAccMSOL3OutNodeGroupConfig(
		siteName, l3outName, "edge", "",
		testAccMSOL3OutNodeGroupDataSource(`"00000000-0000-0000-0000-000000000000"`, `"edge"`),
	)
}

func testAccMSOL3OutNodeGroupDataSource(parentUUID, name string) string {
	return fmt.Sprintf(`
data "mso_l3out_node_group_policy" "test" {
  template_id = mso_l3out.test.template_id
  l3out_uuid = %s
  name = %s
}
`, parentUUID, name)
}
