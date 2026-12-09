package models

import (
	"fmt"

	"github.com/CiscoDevNet/terraform-provider-mso/internal/ndoapi"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	datasourceschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/identityschema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// ESGAnnotationModel locates one annotation on an ESG.
type ESGAnnotationModel struct {
	ID           types.String `tfsdk:"id"`
	SchemaID     types.String `tfsdk:"schema_id"`
	TemplateName types.String `tfsdk:"template_name"`
	ANPName      types.String `tfsdk:"anp_name"`
	ESGName      types.String `tfsdk:"esg_name"`
	AnnotationModel
}

// ESGAnnotationIdentityModel identifies one annotation independently of its value.
type ESGAnnotationIdentityModel struct {
	SchemaID     types.String `tfsdk:"schema_id"`
	TemplateName types.String `tfsdk:"template_name"`
	ANPName      types.String `tfsdk:"anp_name"`
	ESGName      types.String `tfsdk:"esg_name"`
	Key          types.String `tfsdk:"key"`
}

func (identity ESGAnnotationIdentityModel) ID() string {
	return fmt.Sprintf(
		"%s/%s/%s/%s/%s",
		identity.SchemaID.ValueString(),
		identity.TemplateName.ValueString(),
		identity.ANPName.ValueString(),
		identity.ESGName.ValueString(),
		identity.Key.ValueString(),
	)
}

func (data ESGAnnotationModel) Path() ndoapi.Path {
	return data.AnnotationModel.Path(
		ESGPath(data.TemplateName.ValueString(), data.ANPName.ValueString(), data.ESGName.ValueString()),
	)
}

func (data *ESGAnnotationModel) SetFromNDOObject(
	schemaID, templateName, anpName, esgName string,
	object map[string]any,
) error {
	err := data.AnnotationModel.SetFromNDOObject(object)
	if data.Key.IsNull() || data.Key.IsUnknown() || data.Key.ValueString() == "" {
		return err
	}
	data.SchemaID = types.StringValue(schemaID)
	data.TemplateName = types.StringValue(templateName)
	data.ANPName = types.StringValue(anpName)
	data.ESGName = types.StringValue(esgName)
	identity := ESGAnnotationIdentityModel{
		SchemaID:     data.SchemaID,
		TemplateName: data.TemplateName,
		ANPName:      data.ANPName,
		ESGName:      data.ESGName,
		Key:          data.Key,
	}
	data.ID = types.StringValue(identity.ID())
	return err
}

func ESGAnnotationIdentitySchema() identityschema.Schema {
	return identityschema.Schema{
		Attributes: map[string]identityschema.Attribute{
			"schema_id": identityschema.StringAttribute{
				Description:       "UUID of the schema containing the ESG.",
				RequiredForImport: true,
			},
			"template_name": identityschema.StringAttribute{
				Description:       "Name of the template containing the ESG.",
				RequiredForImport: true,
			},
			"anp_name": identityschema.StringAttribute{
				Description:       "Name of the ANP containing the ESG.",
				RequiredForImport: true,
			},
			"esg_name": identityschema.StringAttribute{
				Description:       "Name of the ESG containing the annotation.",
				RequiredForImport: true,
			},
			"key": identityschema.StringAttribute{
				Description:       "Key of the ESG annotation.",
				RequiredForImport: true,
			},
		},
	}
}

func ESGAnnotationResourceSchema() schema.Schema {
	return schema.Schema{
		MarkdownDescription: "Manages one annotation on an ESG.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
				MarkdownDescription: "Stable identity composed of the schema, template, ANP, ESG, and annotation key.",
			},
			"schema_id": schema.StringAttribute{
				Required: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
				MarkdownDescription: "UUID of the schema containing the ESG.",
			},
			"template_name": schema.StringAttribute{
				Required: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
				MarkdownDescription: "Name of the template containing the ESG.",
			},
			"anp_name": schema.StringAttribute{
				Required: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
				MarkdownDescription: "Name of the ANP containing the ESG.",
			},
			"esg_name": schema.StringAttribute{
				Required: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
				MarkdownDescription: "Name of the ESG containing the annotation.",
			},
			"key": schema.StringAttribute{
				Required: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
				MarkdownDescription: "Unique annotation key on the ESG.",
			},
			"value": schema.StringAttribute{
				Required: true,
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
				MarkdownDescription: "Value of the annotation.",
			},
		},
	}
}

func ESGAnnotationDataSourceSchema() datasourceschema.Schema {
	return datasourceschema.Schema{
		MarkdownDescription: "Reads one annotation on an ESG.",
		Attributes: map[string]datasourceschema.Attribute{
			"id": datasourceschema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Stable identity composed of the schema, template, ANP, ESG, and annotation key.",
			},
			"schema_id": datasourceschema.StringAttribute{
				Required:            true,
				MarkdownDescription: "UUID of the schema containing the ESG.",
			},
			"template_name": datasourceschema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Name of the template containing the ESG.",
			},
			"anp_name": datasourceschema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Name of the ANP containing the ESG.",
			},
			"esg_name": datasourceschema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Name of the ESG containing the annotation.",
			},
			"key": datasourceschema.StringAttribute{
				Required: true,
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
				MarkdownDescription: "Annotation key to find on the ESG.",
			},
			"value": datasourceschema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Value of the annotation.",
			},
		},
	}
}
