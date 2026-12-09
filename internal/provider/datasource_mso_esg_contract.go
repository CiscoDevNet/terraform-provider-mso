package provider

import (
	"context"
	"fmt"

	"github.com/CiscoDevNet/terraform-provider-mso/internal/models"
	"github.com/ciscoecosystem/mso-go-client/client"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/path"
)

var _ datasource.DataSourceWithConfigure = &esgContractDataSource{}

type esgContractDataSource struct {
	client   *client.Client
	kind     models.ESGContractKind
	typeName string
}

func NewESGContractDataSource() datasource.DataSource {
	return &esgContractDataSource{kind: models.ESGContractRelationship, typeName: "esg_contract"}
}

func init() {
	registerDataSource("mso_esg_contract", NewESGContractDataSource)
}

func (d *esgContractDataSource) Metadata(_ context.Context, request datasource.MetadataRequest, response *datasource.MetadataResponse) {
	response.TypeName = request.ProviderTypeName + "_" + d.typeName
}

func (d *esgContractDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, response *datasource.SchemaResponse) {
	response.Schema = models.ESGContractDataSourceSchema(d.kind)
}

func (d *esgContractDataSource) Configure(_ context.Context, request datasource.ConfigureRequest, response *datasource.ConfigureResponse) {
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

func (d *esgContractDataSource) Read(ctx context.Context, request datasource.ReadRequest, response *datasource.ReadResponse) {
	var configuration models.ESGContractModel
	response.Diagnostics.Append(request.Config.Get(ctx, &configuration)...)
	if response.Diagnostics.HasError() {
		return
	}
	entry, err := configuration.Entry(d.kind)
	if err != nil {
		response.Diagnostics.AddAttributeError(path.Root("contract"), "Invalid "+d.kind.Title(), err.Error())
		return
	}
	parent, err := getESGContractParent(d.client, configuration)
	if err != nil {
		response.Diagnostics.AddError(esgDiagnosticTitle(err, ""), err.Error())
		return
	}
	_, found, err := models.FindESGContractEntry(parent.Object, d.kind, entry)
	if err != nil {
		response.Diagnostics.AddError("Failed to Read "+d.kind.Title()+" Collection", err.Error())
		return
	}
	if !found {
		response.Diagnostics.AddError(d.kind.Title()+" Not Found", "The requested contract entry was not found on the ESG.")
		return
	}
	data, diagnostics := configuration.WithEntry(entry, d.kind)
	response.Diagnostics.Append(diagnostics...)
	if !response.Diagnostics.HasError() {
		response.Diagnostics.Append(response.State.Set(ctx, &data)...)
	}
}
