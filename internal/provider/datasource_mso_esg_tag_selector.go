package provider

import (
	"context"
	"fmt"

	"github.com/CiscoDevNet/terraform-provider-mso/internal/models"
	"github.com/CiscoDevNet/terraform-provider-mso/internal/ndoapi"
	"github.com/ciscoecosystem/mso-go-client/client"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSourceWithConfigure = &ESGTagSelectorDataSource{}

type ESGTagSelectorDataSource struct {
	client *client.Client
}

func NewESGTagSelectorDataSource() datasource.DataSource {
	return &ESGTagSelectorDataSource{}
}

func init() {
	registerDataSource("mso_esg_tag_selector", NewESGTagSelectorDataSource)
}

func (d *ESGTagSelectorDataSource) Metadata(_ context.Context, request datasource.MetadataRequest, response *datasource.MetadataResponse) {
	response.TypeName = fmt.Sprintf("%s_esg_tag_selector", request.ProviderTypeName)
}

func (d *ESGTagSelectorDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, response *datasource.SchemaResponse) {
	response.Schema = models.ESGTagSelectorDataSourceSchema()
}

func (d *ESGTagSelectorDataSource) Configure(_ context.Context, request datasource.ConfigureRequest, response *datasource.ConfigureResponse) {
	if request.ProviderData == nil {
		return
	}
	configuredClient, ok := request.ProviderData.(*client.Client)
	if !ok {
		response.Diagnostics.AddError("Unexpected Data Source Configure Type", fmt.Sprintf("Expected *client.Client, got %T", request.ProviderData))
		return
	}
	d.client = configuredClient
}

func (d *ESGTagSelectorDataSource) Read(ctx context.Context, request datasource.ReadRequest, response *datasource.ReadResponse) {
	var configuration models.ESGTagSelectorModel
	response.Diagnostics.Append(request.Config.Get(ctx, &configuration)...)
	if response.Diagnostics.HasError() {
		return
	}
	schema, err := ndoapi.GetSchema(d.client, configuration.SchemaID.ValueString())
	if err != nil {
		response.Diagnostics.AddError(esgDiagnosticTitle(err, ""), err.Error())
		return
	}
	object, _, err := resolveESGTagSelector(schema, configuration)
	if err != nil {
		response.Diagnostics.AddError(esgTagSelectorDiagnosticTitle(err), err.Error())
		return
	}
	if err := configuration.SetFromNDOObject(object); err != nil {
		response.Diagnostics.AddError("Failed to Decode ESG Tag Selector", err.Error())
		return
	}
	configuration.ID = types.StringValue(configuration.Identity().ID())
	response.Diagnostics.Append(response.State.Set(ctx, &configuration)...)
}
