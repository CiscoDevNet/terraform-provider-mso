package provider

import (
	"context"
	"fmt"

	"github.com/CiscoDevNet/terraform-provider-mso/internal/models"
	"github.com/CiscoDevNet/terraform-provider-mso/internal/ndoapi"
	"github.com/ciscoecosystem/mso-go-client/client"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
)

var _ datasource.DataSource = &L3OutNodeGroupPolicyDataSource{}
var _ datasource.DataSourceWithConfigure = &L3OutNodeGroupPolicyDataSource{}

type L3OutNodeGroupPolicyDataSource struct {
	client *client.Client
}

func NewL3OutNodeGroupPolicyDataSource() datasource.DataSource {
	return &L3OutNodeGroupPolicyDataSource{}
}

func init() {
	registerDataSource("mso_l3out_node_group_policy", NewL3OutNodeGroupPolicyDataSource)
}

func (d *L3OutNodeGroupPolicyDataSource) Metadata(_ context.Context, request datasource.MetadataRequest, response *datasource.MetadataResponse) {
	response.TypeName = fmt.Sprintf("%s_l3out_node_group_policy", request.ProviderTypeName)
}

func (d *L3OutNodeGroupPolicyDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, response *datasource.SchemaResponse) {
	response.Schema = models.L3OutNodeGroupPolicyDataSourceSchema()
}

func (d *L3OutNodeGroupPolicyDataSource) Configure(_ context.Context, request datasource.ConfigureRequest, response *datasource.ConfigureResponse) {
	if request.ProviderData == nil {
		return
	}
	configuredClient, ok := request.ProviderData.(*client.Client)
	if !ok {
		response.Diagnostics.AddError(
			"Unexpected Data Source Configure Type",
			fmt.Sprintf("Expected *client.Client, got %T", request.ProviderData),
		)
		return
	}
	d.client = configuredClient
}

func (d *L3OutNodeGroupPolicyDataSource) Read(ctx context.Context, request datasource.ReadRequest, response *datasource.ReadResponse) {
	var config models.L3OutNodeGroupPolicyModel
	response.Diagnostics.Append(request.Config.Get(ctx, &config)...)
	if response.Diagnostics.HasError() {
		return
	}
	template, err := ndoapi.GetTemplate(d.client, config.TemplateID.ValueString())
	if err != nil {
		response.Diagnostics.AddError(l3OutDiagnosticTitle(err, ""), err.Error())
		return
	}
	resolved, err := template.FindRequired(config.Path())
	if err != nil {
		response.Diagnostics.AddError(l3OutDiagnosticTitle(err, "L3Out Node Group Policy Not Found"), err.Error())
		return
	}
	var data models.L3OutNodeGroupPolicyModel
	if err := data.SetFromNDOObject(
		ctx,
		config.TemplateID.ValueString(),
		config.L3OutUUID.ValueString(),
		resolved.Object,
		models.L3OutNodeGroupPolicyModel{},
		&response.Diagnostics,
	); err != nil {
		response.Diagnostics.AddError("Failed to Read L3Out Node Group Policy", err.Error())
		return
	}
	if response.Diagnostics.HasError() {
		return
	}
	data = data.DataSourceValue(ctx, &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}
	response.Diagnostics.Append(response.State.Set(ctx, &data)...)
}
