package models

import (
	"github.com/CiscoDevNet/terraform-provider-mso/internal/tfplugin"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	datasourceschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/identityschema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

func esgEPGSelectorParentDescriptions() map[string]string {
	return map[string]string{
		"schema_id": "UUID of the schema containing the ESG.", "template_name": "Name of the schema template containing the ESG.",
		"anp_name": "Name of the ANP containing the ESG.", "esg_name": "Name of the owning ESG.",
	}
}

func (kind ESGEPGSelectorKind) referenceDescriptions() map[string]string {
	descriptions := map[string]string{
		"name":          "Name of the referenced EPG.",
		"schema_id":     "UUID of the schema defining the EPG. Defaults to the ESG's schema.",
		"template_name": "Name of the template defining the EPG. Defaults to the ESG's template.",
	}
	if kind == ESGEPGSelector {
		descriptions["anp_name"] = "Name of the ANP defining the EPG. Defaults to the ESG's ANP."
	}
	return descriptions
}

func (kind ESGEPGSelectorKind) ResourceIdentitySchema() identityschema.Schema {
	attributes := make(map[string]identityschema.Attribute)
	for name, description := range esgEPGSelectorParentDescriptions() {
		attributes[name] = identityschema.StringAttribute{Description: description, RequiredForImport: true}
	}
	for name, description := range kind.referenceDescriptions() {
		attributes[kind.ReferenceAttribute()+"_"+name] = identityschema.StringAttribute{Description: description, RequiredForImport: true}
	}
	return identityschema.Schema{Attributes: attributes}
}

func (kind ESGEPGSelectorKind) resourceEntryAttributes(standalone bool) map[string]schema.Attribute {
	reference := make(map[string]schema.Attribute)
	for name, description := range kind.referenceDescriptions() {
		attribute := schema.StringAttribute{
			Required:            name == "name",
			Optional:            name != "name",
			Computed:            name != "name",
			Validators:          []validator.String{stringvalidator.LengthAtLeast(1)},
			MarkdownDescription: description,
		}
		if standalone && name == "name" {
			attribute.PlanModifiers = []planmodifier.String{stringplanmodifier.RequiresReplace()}
		}
		reference[name] = attribute
	}
	description := schema.StringAttribute{
		Optional:            true,
		Computed:            true,
		MarkdownDescription: "Description of the selector. Omit to preserve the description, or set to an empty string to clear it.",
	}
	if standalone {
		description.PlanModifiers = []planmodifier.String{stringplanmodifier.UseStateForUnknown()}
	}
	return map[string]schema.Attribute{
		kind.ReferenceAttribute(): schema.SingleNestedAttribute{
			Required:            true,
			Attributes:          reference,
			MarkdownDescription: "The EPG targeted by this selector.",
		},
		"description": description,
	}
}

func (kind ESGEPGSelectorKind) ResourceSchema() schema.Schema {
	attributes := kind.resourceEntryAttributes(true)
	attributes["id"] = schema.StringAttribute{
		Computed:            true,
		PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
		MarkdownDescription: "Stable identity composed of the owning ESG and the complete EPG reference.",
	}
	for name, description := range esgEPGSelectorParentDescriptions() {
		attributes[name] = schema.StringAttribute{
			Required:            true,
			PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			Validators:          []validator.String{stringvalidator.LengthAtLeast(1)},
			MarkdownDescription: description,
		}
	}
	return schema.Schema{
		MarkdownDescription: "Manages one " + kind.Title() + ".",
		Attributes:          attributes,
	}
}

func (kind ESGEPGSelectorKind) dataSourceEntryAttributes(lookup bool) map[string]datasourceschema.Attribute {
	reference := make(map[string]datasourceschema.Attribute)
	for name, description := range kind.referenceDescriptions() {
		attribute := datasourceschema.StringAttribute{
			Required:            lookup && name == "name",
			Optional:            lookup && name != "name",
			Computed:            !lookup || name != "name",
			MarkdownDescription: description,
		}
		if lookup {
			attribute.Validators = []validator.String{stringvalidator.LengthAtLeast(1)}
		}
		reference[name] = attribute
	}
	return map[string]datasourceschema.Attribute{
		kind.ReferenceAttribute(): datasourceschema.SingleNestedAttribute{
			Required:            lookup,
			Computed:            !lookup,
			Attributes:          reference,
			MarkdownDescription: "The EPG targeted by this selector.",
		},
		"description": datasourceschema.StringAttribute{
			Computed:            true,
			MarkdownDescription: "Description of the selector.",
		},
	}
}

func (kind ESGEPGSelectorKind) DataSourceSchema() datasourceschema.Schema {
	attributes := kind.dataSourceEntryAttributes(true)
	attributes["id"] = datasourceschema.StringAttribute{
		Computed:            true,
		MarkdownDescription: "Stable identity composed of the owning ESG and the complete EPG reference.",
	}
	for name, description := range esgEPGSelectorParentDescriptions() {
		attributes[name] = datasourceschema.StringAttribute{
			Required:            true,
			Validators:          []validator.String{stringvalidator.LengthAtLeast(1)},
			MarkdownDescription: description,
		}
	}
	return datasourceschema.Schema{
		MarkdownDescription: "Reads one " + kind.Title() + ".",
		Attributes:          attributes,
	}
}

func (kind ESGEPGSelectorKind) inlineResourceAttribute() schema.SetNestedAttribute {
	return schema.SetNestedAttribute{
		Optional:      true,
		Computed:      true,
		PlanModifiers: []planmodifier.Set{tfplugin.UseStateForUnconfiguredSet()},
		NestedObject: schema.NestedAttributeObject{
			Attributes: kind.resourceEntryAttributes(false),
		},
		MarkdownDescription: "Selectors of this type on the ESG. Omit to observe selectors managed elsewhere. " +
			"Configure to manage the complete collection, or set to an empty set to remove every selector of this type.",
	}
}

func (kind ESGEPGSelectorKind) inlineDataSourceAttribute() datasourceschema.SetNestedAttribute {
	return datasourceschema.SetNestedAttribute{
		Computed: true,
		NestedObject: datasourceschema.NestedAttributeObject{
			Attributes: kind.dataSourceEntryAttributes(false),
		},
		MarkdownDescription: "Selectors of this type observed on the ESG.",
	}
}
