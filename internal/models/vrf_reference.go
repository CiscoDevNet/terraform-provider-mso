package models

import (
	"fmt"
	"strings"

	"github.com/CiscoDevNet/terraform-provider-mso/internal/ndoapi"
	"github.com/CiscoDevNet/terraform-provider-mso/internal/tfplugin"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	datasourceschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// VRFReference identifies a VRF by name in an NDO schema template.
type VRFReference struct {
	Name         string
	SchemaID     string
	TemplateName string
}

func vrfReferenceResourceAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"name": schema.StringAttribute{
			Required:            true,
			Validators:          []validator.String{stringvalidator.LengthAtLeast(1)},
			MarkdownDescription: "Name of the VRF.",
		},
		"schema_id": schema.StringAttribute{
			Optional: true,
			Computed: true,
			PlanModifiers: []planmodifier.String{
				stringplanmodifier.UseNonNullStateForUnknown(),
			},
			Validators: []validator.String{stringvalidator.LengthAtLeast(1)},
			MarkdownDescription: "UUID of the schema defining the VRF. Defaults to the ESG's schema on create. " +
				"Omit to retain the current VRF schema on update.",
		},
		"template_name": schema.StringAttribute{
			Optional: true,
			Computed: true,
			PlanModifiers: []planmodifier.String{
				stringplanmodifier.UseNonNullStateForUnknown(),
			},
			Validators: []validator.String{stringvalidator.LengthAtLeast(1)},
			MarkdownDescription: "Name of the template defining the VRF. Defaults to the ESG's template on create. " +
				"Omit to retain the current VRF template on update.",
		},
	}
}

func vrfReferenceDataSourceAttributes() map[string]datasourceschema.Attribute {
	return map[string]datasourceschema.Attribute{
		"name": datasourceschema.StringAttribute{
			Computed:            true,
			MarkdownDescription: "Name of the VRF.",
		},
		"schema_id": datasourceschema.StringAttribute{
			Computed:            true,
			MarkdownDescription: "UUID of the schema defining the VRF.",
		},
		"template_name": datasourceschema.StringAttribute{
			Computed:            true,
			MarkdownDescription: "Name of the template defining the VRF.",
		},
	}
}

func vrfReferenceFromTerraform(plan, configuration types.Object, fallback VRFReference) VRFReference {
	if plan.IsNull() || plan.IsUnknown() {
		return VRFReference{}
	}
	attributes := plan.Attributes()
	configured := configuration.Attributes()
	name, _ := attributes["name"].(types.String)
	return VRFReference{
		Name:         name.ValueString(),
		SchemaID:     vrfScopeValue(attributes["schema_id"], configured["schema_id"], fallback.SchemaID),
		TemplateName: vrfScopeValue(attributes["template_name"], configured["template_name"], fallback.TemplateName),
	}
}

func vrfScopeValue(planned, configured attr.Value, fallback string) string {
	// The plan can carry a prior value for an omitted locator.
	if configured != nil && configured.IsNull() {
		return fallback
	}
	value, _ := planned.(types.String)
	return value.ValueString()
}

func (reference VRFReference) terraformValue() (types.Object, diag.Diagnostics) {
	return types.ObjectValue(
		map[string]attr.Type{
			"name":          types.StringType,
			"schema_id":     types.StringType,
			"template_name": types.StringType,
		},
		map[string]attr.Value{
			"name":          tfplugin.StringOrNull(reference.Name, reference.Name != "", nil),
			"schema_id":     tfplugin.StringOrNull(reference.SchemaID, reference.SchemaID != "", nil),
			"template_name": tfplugin.StringOrNull(reference.TemplateName, reference.TemplateName != "", nil),
		},
	)
}

func vrfReferenceFromNDO(object map[string]any) (VRFReference, error) {
	if _, exists := object["vrfRef"]; !exists {
		return VRFReference{}, nil
	}
	value, _, err := ndoapi.StringField(object, "vrfRef", ndoapi.RequiredNonEmptyField)
	if err != nil {
		return VRFReference{}, err
	}
	reference, hasPrefix := strings.CutPrefix(value, "/schemas/")
	schemaID, templateAndVRF, hasTemplate := strings.Cut(reference, "/templates/")
	templateName, name, hasVRF := strings.Cut(templateAndVRF, "/vrfs/")
	if !hasPrefix || !hasTemplate || !hasVRF || schemaID == "" || templateName == "" || name == "" {
		return VRFReference{}, fmt.Errorf("NDO vrfRef %q is malformed", value)
	}
	return VRFReference{
		Name:         name,
		SchemaID:     schemaID,
		TemplateName: templateName,
	}, nil
}

func (reference VRFReference) ndoPath() string {
	return fmt.Sprintf("/schemas/%s/templates/%s/vrfs/%s", reference.SchemaID, reference.TemplateName, reference.Name)
}

func (reference VRFReference) ndoObject() map[string]any {
	return map[string]any{
		"vrfName":      reference.Name,
		"schemaId":     reference.SchemaID,
		"templateName": reference.TemplateName,
	}
}
