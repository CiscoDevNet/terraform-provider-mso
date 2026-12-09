package models

import (
	"fmt"
	"strings"

	"github.com/CiscoDevNet/terraform-provider-mso/internal/ndoapi"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	datasourceschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// ContractReference identifies a contract in an NDO schema template.
type ContractReference struct {
	SchemaID     string
	TemplateName string
	Name         string
}

func contractReferenceResourceAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"name": schema.StringAttribute{
			Required:            true,
			Validators:          []validator.String{stringvalidator.LengthAtLeast(1)},
			MarkdownDescription: "The name of the referenced contract.",
		},
		"schema_id": schema.StringAttribute{
			Optional:            true,
			Computed:            true,
			Validators:          []validator.String{stringvalidator.LengthAtLeast(1)},
			MarkdownDescription: "The ID of the schema containing the contract. Defaults to the ESG's schema.",
		},
		"template_name": schema.StringAttribute{
			Optional:            true,
			Computed:            true,
			Validators:          []validator.String{stringvalidator.LengthAtLeast(1)},
			MarkdownDescription: "The name of the template containing the contract. Defaults to the ESG's template.",
		},
	}
}

func contractReferenceDataSourceAttributes(lookup bool) map[string]datasourceschema.Attribute {
	return map[string]datasourceschema.Attribute{
		"name": datasourceschema.StringAttribute{
			Required:            lookup,
			Computed:            !lookup,
			Validators:          []validator.String{stringvalidator.LengthAtLeast(1)},
			MarkdownDescription: "The name of the referenced contract.",
		},
		"schema_id": datasourceschema.StringAttribute{
			Optional:            lookup,
			Computed:            true,
			Validators:          []validator.String{stringvalidator.LengthAtLeast(1)},
			MarkdownDescription: "The ID of the schema containing the contract.",
		},
		"template_name": datasourceschema.StringAttribute{
			Optional:            lookup,
			Computed:            true,
			Validators:          []validator.String{stringvalidator.LengthAtLeast(1)},
			MarkdownDescription: "The name of the template containing the contract.",
		},
	}
}

func contractReferenceAttributeTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"schema_id":     types.StringType,
		"template_name": types.StringType,
		"name":          types.StringType,
	}
}

func (reference ContractReference) terraformAttributes() map[string]attr.Value {
	return map[string]attr.Value{
		"schema_id":     types.StringValue(reference.SchemaID),
		"template_name": types.StringValue(reference.TemplateName),
		"name":          types.StringValue(reference.Name),
	}
}

func (reference ContractReference) ndoObject() map[string]any {
	return map[string]any{
		"schemaId":     reference.SchemaID,
		"templateName": reference.TemplateName,
		"contractName": reference.Name,
	}
}

func (reference ContractReference) ndoPath() string {
	return fmt.Sprintf("/schemas/%s/templates/%s/contracts/%s", reference.SchemaID, reference.TemplateName, reference.Name)
}

// NDO reads can contain the reference as a path or a structured object.
func contractReferenceFromNDO(raw any) (ContractReference, error) {
	switch value := raw.(type) {
	case string:
		reference, hasPrefix := strings.CutPrefix(value, "/schemas/")
		schemaID, templateAndName, hasTemplate := strings.Cut(reference, "/templates/")
		templateName, name, hasContract := strings.Cut(templateAndName, "/contracts/")
		if !hasPrefix || !hasTemplate || !hasContract || schemaID == "" || templateName == "" || name == "" {
			return ContractReference{}, fmt.Errorf("NDO contractRef has a malformed path")
		}
		return ContractReference{SchemaID: schemaID, TemplateName: templateName, Name: name}, nil
	case map[string]any:
		schemaID, _, err := ndoapi.StringField(value, "schemaId", ndoapi.RequiredNonEmptyField)
		if err != nil {
			return ContractReference{}, err
		}
		templateName, _, err := ndoapi.StringField(value, "templateName", ndoapi.RequiredNonEmptyField)
		if err != nil {
			return ContractReference{}, err
		}
		name, _, err := ndoapi.StringField(value, "contractName", ndoapi.RequiredNonEmptyField)
		if err != nil {
			return ContractReference{}, err
		}
		return ContractReference{SchemaID: schemaID, TemplateName: templateName, Name: name}, nil
	default:
		return ContractReference{}, fmt.Errorf("NDO contractRef has unexpected type %T", raw)
	}
}
