package provider

import (
	"context"
	"fmt"

	"github.com/CiscoDevNet/terraform-provider-mso/internal/models"
	"github.com/CiscoDevNet/terraform-provider-mso/internal/ndoapi"
	"github.com/ciscoecosystem/mso-go-client/client"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/path"
)

var _ datasource.DataSourceWithConfigure = &esgEPGSelectorDataSource{}

type esgEPGSelectorDataSource struct {
	kind   models.ESGEPGSelectorKind
	client *client.Client
}

func NewESGEPGSelectorDataSource() datasource.DataSource {
	return &esgEPGSelectorDataSource{kind: models.ESGEPGSelector}
}

func NewESGExternalEPGSelectorDataSource() datasource.DataSource {
	return &esgEPGSelectorDataSource{kind: models.ESGExternalEPGSelector}
}

func init() {
	registerDataSource("mso_esg_epg_selector", NewESGEPGSelectorDataSource)
	registerDataSource("mso_esg_external_epg_selector", NewESGExternalEPGSelectorDataSource)
}

func (d *esgEPGSelectorDataSource) Metadata(_ context.Context, request datasource.MetadataRequest, response *datasource.MetadataResponse) {
	response.TypeName = request.ProviderTypeName + d.kind.TerraformSuffix()
}

func (d *esgEPGSelectorDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, response *datasource.SchemaResponse) {
	response.Schema = d.kind.DataSourceSchema()
}

func (d *esgEPGSelectorDataSource) Configure(_ context.Context, request datasource.ConfigureRequest, response *datasource.ConfigureResponse) {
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

func (d *esgEPGSelectorDataSource) Read(ctx context.Context, request datasource.ReadRequest, response *datasource.ReadResponse) {
	parent, config := readESGEPGSelector(ctx, d.kind, request.Config, &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}
	reference, diagnostics := d.kind.EffectiveReference(config.Reference, parent)
	response.Diagnostics.Append(diagnostics...)
	if response.Diagnostics.HasError() {
		return
	}
	if !d.kind.HasCompleteReference(reference) {
		response.Diagnostics.AddAttributeError(
			path.Root(d.kind.ReferenceAttribute()),
			"Incomplete "+d.kind.Title()+" Reference",
			"The complete EPG reference is required.",
		)
		return
	}
	config.Reference = reference
	schema, err := ndoapi.GetSchema(d.client, parent.SchemaID.ValueString())
	if err != nil {
		response.Diagnostics.AddError(esgDiagnosticTitle(err, ""), err.Error())
		return
	}
	object, _, err := findESGEPGSelector(schema, d.kind, parent, config)
	if err != nil {
		response.Diagnostics.AddError(esgEPGSelectorDiagnosticTitle(d.kind, err), err.Error())
		return
	}
	entry, err := d.kind.EntryFromNDO(object)
	if err != nil {
		response.Diagnostics.AddError("Failed to Read "+d.kind.Title(), err.Error())
		return
	}
	response.Diagnostics.Append(response.State.Set(ctx, d.kind.TerraformState(parent, entry))...)
}
