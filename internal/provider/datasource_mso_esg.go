package provider

import (
	"context"
	"fmt"

	"github.com/CiscoDevNet/terraform-provider-mso/internal/models"
	"github.com/CiscoDevNet/terraform-provider-mso/internal/ndoapi"
	"github.com/ciscoecosystem/mso-go-client/client"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
)

var _ datasource.DataSource = &ESGDataSource{}
var _ datasource.DataSourceWithConfigure = &ESGDataSource{}

// ESGDataSource reads an ESG from an NDO schema template.
type ESGDataSource struct {
	client *client.Client
}

func NewESGDataSource() datasource.DataSource {
	return &ESGDataSource{}
}

func init() {
	registerDataSource("mso_esg", NewESGDataSource)
}

func (d *ESGDataSource) Metadata(_ context.Context, request datasource.MetadataRequest, response *datasource.MetadataResponse) {
	response.TypeName = fmt.Sprintf("%s_esg", request.ProviderTypeName)
}

func (d *ESGDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, response *datasource.SchemaResponse) {
	response.Schema = models.ESGDataSourceSchema()
}

func (d *ESGDataSource) Configure(_ context.Context, request datasource.ConfigureRequest, response *datasource.ConfigureResponse) {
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

func (d *ESGDataSource) Read(ctx context.Context, request datasource.ReadRequest, response *datasource.ReadResponse) {
	var configuration models.ESGModel
	response.Diagnostics.Append(request.Config.Get(ctx, &configuration)...)
	if response.Diagnostics.HasError() {
		return
	}
	schemaID := configuration.SchemaID.ValueString()
	schemaDocument, err := ndoapi.GetSchema(d.client, schemaID)
	if err != nil {
		response.Diagnostics.AddError(esgDiagnosticTitle(err, ""), err.Error())
		return
	}
	resolved, err := schemaDocument.FindRequired(configuration.Path())
	if err != nil {
		response.Diagnostics.AddError(esgDiagnosticTitle(err, ""), err.Error())
		return
	}
	var data models.ESGModel
	if err := data.SetFromNDOObject(
		ctx, schemaID, configuration.TemplateName.ValueString(), configuration.ANPName.ValueString(), resolved.Object,
	); err != nil {
		response.Diagnostics.AddError("Failed to Decode ESG", err.Error())
		return
	}
	response.Diagnostics.Append(response.State.Set(ctx, &data)...)
}
