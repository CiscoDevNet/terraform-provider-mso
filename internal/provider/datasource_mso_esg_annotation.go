package provider

import (
	"context"
	"fmt"

	"github.com/CiscoDevNet/terraform-provider-mso/internal/models"
	"github.com/CiscoDevNet/terraform-provider-mso/internal/ndoapi"
	"github.com/ciscoecosystem/mso-go-client/client"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

var _ datasource.DataSource = &ESGAnnotationDataSource{}
var _ datasource.DataSourceWithConfigure = &ESGAnnotationDataSource{}

type ESGAnnotationDataSource struct {
	client *client.Client
}

func NewESGAnnotationDataSource() datasource.DataSource {
	return &ESGAnnotationDataSource{}
}

func init() {
	registerDataSource("mso_esg_annotation", NewESGAnnotationDataSource)
}

func (d *ESGAnnotationDataSource) Metadata(_ context.Context, request datasource.MetadataRequest, response *datasource.MetadataResponse) {
	response.TypeName = fmt.Sprintf("%s_esg_annotation", request.ProviderTypeName)
}

func (d *ESGAnnotationDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, response *datasource.SchemaResponse) {
	response.Schema = models.ESGAnnotationDataSourceSchema()
}

func (d *ESGAnnotationDataSource) Configure(ctx context.Context, request datasource.ConfigureRequest, response *datasource.ConfigureResponse) {
	if request.ProviderData == nil {
		return
	}
	configuredClient, ok := request.ProviderData.(*client.Client)
	if !ok {
		response.Diagnostics.AddError("Unexpected Data Source Configure Type", fmt.Sprintf("Expected *client.Client, got %T", request.ProviderData))
		return
	}
	d.client = configuredClient
	tflog.Debug(ctx, "MSO ESG Annotation Data Source: Configure Completed")
}

func (d *ESGAnnotationDataSource) Read(ctx context.Context, request datasource.ReadRequest, response *datasource.ReadResponse) {
	var config models.ESGAnnotationModel
	response.Diagnostics.Append(request.Config.Get(ctx, &config)...)
	if response.Diagnostics.HasError() {
		return
	}
	schemaDocument, err := ndoapi.GetSchema(d.client, config.SchemaID.ValueString())
	if err != nil {
		response.Diagnostics.AddError(esgDiagnosticTitle(err, ""), err.Error())
		return
	}
	resolved, err := schemaDocument.FindRequired(config.Path())
	if err != nil {
		response.Diagnostics.AddError(esgDiagnosticTitle(err, "ESG Annotation Not Found"), err.Error())
		return
	}
	var annotation models.ESGAnnotationModel
	if err := annotation.SetFromNDOObject(config.SchemaID.ValueString(), config.TemplateName.ValueString(), config.ANPName.ValueString(), config.ESGName.ValueString(), resolved.Object); err != nil {
		response.Diagnostics.AddError("Failed to Read ESG Annotation", err.Error())
		return
	}
	response.Diagnostics.Append(response.State.Set(ctx, &annotation)...)
}
