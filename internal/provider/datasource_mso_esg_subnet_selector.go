package provider

import (
	"context"
	"fmt"

	"github.com/CiscoDevNet/terraform-provider-mso/internal/models"
	"github.com/CiscoDevNet/terraform-provider-mso/internal/ndoapi"
	"github.com/ciscoecosystem/mso-go-client/client"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
)

var _ datasource.DataSource = &ESGSubnetSelectorDataSource{}
var _ datasource.DataSourceWithConfigure = &ESGSubnetSelectorDataSource{}

type ESGSubnetSelectorDataSource struct {
	kind   models.ESGSubnetSelectorKind
	client *client.Client
}

func NewESGSubnetSelectorDataSource() datasource.DataSource {
	return &ESGSubnetSelectorDataSource{kind: models.ESGSubnetSelectorInternal}
}

func init() {
	registerDataSource("mso_esg_subnet_selector", NewESGSubnetSelectorDataSource)
}

func (selector *ESGSubnetSelectorDataSource) Metadata(_ context.Context, request datasource.MetadataRequest, response *datasource.MetadataResponse) {
	response.TypeName = request.ProviderTypeName + "_" + subnetSelectorTypeName(selector.kind)
}

func (selector *ESGSubnetSelectorDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, response *datasource.SchemaResponse) {
	response.Schema = models.ESGSubnetSelectorDataSourceSchema(selector.kind)
}

func (selector *ESGSubnetSelectorDataSource) Configure(_ context.Context, request datasource.ConfigureRequest, response *datasource.ConfigureResponse) {
	if request.ProviderData == nil {
		return
	}
	configuredClient, ok := request.ProviderData.(*client.Client)
	if !ok {
		response.Diagnostics.AddError("Unexpected Data Source Configure Type", fmt.Sprintf("Expected *client.Client, got %T", request.ProviderData))
		return
	}
	selector.client = configuredClient
}

func (selector *ESGSubnetSelectorDataSource) Read(ctx context.Context, request datasource.ReadRequest, response *datasource.ReadResponse) {
	model := getESGSubnetSelector(ctx, request.Config, selector.kind, &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}
	identity := model.ESGSubnetSelectorIdentity
	schemaDocument, err := ndoapi.GetSchema(selector.client, identity.SchemaID.ValueString())
	if err != nil {
		response.Diagnostics.AddError(esgDiagnosticTitle(err, ""), err.Error())
		return
	}
	resolved, err := schemaDocument.FindRequired(identity.Path(selector.kind))
	if err != nil {
		response.Diagnostics.AddError(esgSubnetSelectorDiagnosticTitle(err, selector.kind), err.Error())
		return
	}
	var data models.ESGExternalSubnetSelectorModel
	if err := data.SetFromNDOObject(identity, selector.kind, resolved.Object); err != nil {
		response.Diagnostics.AddError("Failed to Read ESG Subnet Selector", err.Error())
		return
	}
	response.Diagnostics.Append(setESGSubnetSelector(ctx, &response.State, data, selector.kind)...)
}
