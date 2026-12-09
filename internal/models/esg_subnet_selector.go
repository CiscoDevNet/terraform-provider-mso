package models

import (
	"context"
	"fmt"
	"net/netip"

	"github.com/CiscoDevNet/terraform-provider-mso/internal/ndoapi"
	"github.com/CiscoDevNet/terraform-provider-mso/internal/tfplugin"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	datasourceschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/identityschema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// ESGSubnetSelectorKind identifies an NDO collection of ESG subnet selectors.
type ESGSubnetSelectorKind string

const (
	ESGSubnetSelectorInternal ESGSubnetSelectorKind = "ipSubnetSelectors"
	ESGSubnetSelectorExternal ESGSubnetSelectorKind = "extSubnetSelectors"
)

func (kind ESGSubnetSelectorKind) Collection() string {
	return string(kind)
}

// ESGSubnetSelectorIdentity identifies an ESG subnet selector by its exact IP or CIDR string.
type ESGSubnetSelectorIdentity struct {
	SchemaID     types.String `tfsdk:"schema_id"`
	TemplateName types.String `tfsdk:"template_name"`
	ANPName      types.String `tfsdk:"anp_name"`
	ESGName      types.String `tfsdk:"esg_name"`
	IP           types.String `tfsdk:"ip"`
}

func (identity ESGSubnetSelectorIdentity) ID() string {
	return fmt.Sprintf("%s/%s/%s/%s/%s", identity.SchemaID.ValueString(), identity.TemplateName.ValueString(),
		identity.ANPName.ValueString(), identity.ESGName.ValueString(), identity.IP.ValueString())
}

func (identity ESGSubnetSelectorIdentity) ParentPath() ndoapi.Path {
	return ESGPath(identity.TemplateName.ValueString(), identity.ANPName.ValueString(), identity.ESGName.ValueString())
}

func (identity ESGSubnetSelectorIdentity) Path(kind ESGSubnetSelectorKind) ndoapi.Path {
	return identity.ParentPath().WithSteps(ndoapi.PathStep{
		Field: kind.Collection(),
		Selector: &ndoapi.ObjectSelector{
			Keys: []ndoapi.ObjectIdentifier{{Field: "ip", Value: identity.IP.ValueString()}},
		},
	})
}

// ESGSubnetSelectorModel is the Terraform state for one internal ESG subnet selector.
type ESGSubnetSelectorModel struct {
	ESGSubnetSelectorIdentity
	ID          types.String `tfsdk:"id"`
	Description types.String `tfsdk:"description"`
}

// ESGSubnetSelectorEntry is one decoded selector with its exact IP and mutable fields.
type ESGSubnetSelectorEntry struct {
	IP          string
	Description types.String
	Shared      types.Bool
}

func esgSubnetSelectorEntryFromNDO(kind ESGSubnetSelectorKind, object map[string]any) (ESGSubnetSelectorEntry, error) {
	var entry ESGSubnetSelectorEntry
	var err error
	entry.IP, _, err = ndoapi.StringField(object, "ip", ndoapi.RequiredNonEmptyField)
	if err != nil {
		return entry, err
	}
	description, exists, err := ndoapi.StringField(object, "description", ndoapi.OptionalField)
	if err != nil {
		return entry, err
	}
	entry.Description = tfplugin.StringOrEmpty(description, exists, nil)
	if kind == ESGSubnetSelectorExternal {
		shared, _, err := ndoapi.BoolField(object, "shared", ndoapi.OptionalField)
		if err != nil {
			return entry, err
		}
		entry.Shared = types.BoolValue(shared)
	}
	return entry, nil
}

func (entry ESGSubnetSelectorEntry) ToPayload(kind ESGSubnetSelectorKind) map[string]any {
	payload := map[string]any{"ip": entry.IP}
	if description := tfplugin.KnownStringPointer(entry.Description); description != nil && *description != "" {
		payload["description"] = *description
	}
	if kind == ESGSubnetSelectorExternal {
		if shared := tfplugin.KnownBoolPointer(entry.Shared); shared != nil {
			payload["shared"] = *shared
		}
	}
	return payload
}

func (entry ESGSubnetSelectorEntry) AddPatchOperations(
	kind ESGSubnetSelectorKind, configuration ESGSubnetSelectorEntry, operations *ndoapi.PatchOperations,
) {
	if !configuration.Description.IsNull() {
		operations.SetString("description", tfplugin.KnownStringPointer(entry.Description), nil, true)
	}
	if kind == ESGSubnetSelectorExternal && !configuration.Shared.IsNull() {
		if shared := tfplugin.KnownBoolPointer(entry.Shared); shared != nil {
			operations.Set("shared", *shared)
		}
	}
}

func ESGSubnetSelectorIdentitySchema() identityschema.Schema {
	attributes := make(map[string]identityschema.Attribute, len(esgSubnetSelectorIdentityDescriptions))
	for name, description := range esgSubnetSelectorIdentityDescriptions {
		attributes[name] = identityschema.StringAttribute{Description: description, RequiredForImport: true}
	}
	return identityschema.Schema{Attributes: attributes}
}

var esgSubnetSelectorIdentityDescriptions = map[string]string{
	"schema_id":     "UUID of the schema containing the ESG.",
	"template_name": "Name of the template containing the ESG.",
	"anp_name":      "Name of the ANP containing the ESG.",
	"esg_name":      "Name of the ESG containing the selector.",
	"ip":            "IP address or CIDR of the selector.",
}

func esgSubnetSelectorIdentityValidators(name string) []validator.String {
	switch name {
	case "schema_id":
		return nil
	case "ip":
		return []validator.String{esgSubnetIPValidator{}}
	default:
		return []validator.String{stringvalidator.LengthAtLeast(1)}
	}
}

func ESGSubnetSelectorResourceSchema(kind ESGSubnetSelectorKind) schema.Schema {
	attributes := esgSubnetSelectorResourceFields(kind)
	for name, description := range esgSubnetSelectorIdentityDescriptions {
		attributes[name] = schema.StringAttribute{
			Required: true,
			PlanModifiers: []planmodifier.String{
				stringplanmodifier.RequiresReplace(),
			},
			Validators:          esgSubnetSelectorIdentityValidators(name),
			MarkdownDescription: description,
		}
	}
	attributes["id"] = schema.StringAttribute{
		Computed: true,
		PlanModifiers: []planmodifier.String{
			stringplanmodifier.UseStateForUnknown(),
		},
		MarkdownDescription: "Stable Terraform identity for the ESG and selector IP.",
	}
	return schema.Schema{
		MarkdownDescription: "Manages one subnet selector on a template ESG.",
		Attributes:          attributes,
	}
}

func ESGSubnetSelectorDataSourceSchema(kind ESGSubnetSelectorKind) datasourceschema.Schema {
	attributes := esgSubnetSelectorDataSourceFields(kind)
	for name, description := range esgSubnetSelectorIdentityDescriptions {
		attributes[name] = datasourceschema.StringAttribute{
			Required:            true,
			Validators:          esgSubnetSelectorIdentityValidators(name),
			MarkdownDescription: description,
		}
	}
	attributes["id"] = datasourceschema.StringAttribute{
		Computed:            true,
		MarkdownDescription: "Stable Terraform identity for the ESG and selector IP.",
	}
	return datasourceschema.Schema{
		MarkdownDescription: "Reads one subnet selector on a template ESG.",
		Attributes:          attributes,
	}
}

func esgSubnetSelectorResourceFields(kind ESGSubnetSelectorKind) map[string]schema.Attribute {
	attributes := map[string]schema.Attribute{
		"description": schema.StringAttribute{
			Optional: true,
			Computed: true,
			PlanModifiers: []planmodifier.String{
				stringplanmodifier.UseNonNullStateForUnknown(),
			},
			MarkdownDescription: "Description of the subnet selector. Set to an empty string to clear it.",
		},
	}
	if kind == ESGSubnetSelectorExternal {
		attributes["shared"] = schema.BoolAttribute{
			Optional: true,
			Computed: true,
			PlanModifiers: []planmodifier.Bool{
				boolplanmodifier.UseNonNullStateForUnknown(),
			},
			MarkdownDescription: "Whether the external subnet selector is shared. NDO defaults to false on create.",
		}
	}
	return attributes
}

func esgSubnetSelectorDataSourceFields(kind ESGSubnetSelectorKind) map[string]datasourceschema.Attribute {
	attributes := map[string]datasourceschema.Attribute{
		"description": datasourceschema.StringAttribute{
			Computed:            true,
			MarkdownDescription: "Description of the subnet selector.",
		},
	}
	if kind == ESGSubnetSelectorExternal {
		attributes["shared"] = datasourceschema.BoolAttribute{
			Computed:            true,
			MarkdownDescription: "Whether the external subnet selector is shared.",
		}
	}
	return attributes
}

type esgSubnetIPValidator struct{}

func (esgSubnetIPValidator) Description(context.Context) string {
	return "Value must be an IPv4 or IPv6 address or CIDR."
}

func (validator esgSubnetIPValidator) MarkdownDescription(ctx context.Context) string {
	return validator.Description(ctx)
}

func (validator esgSubnetIPValidator) ValidateString(ctx context.Context, request validator.StringRequest, response *validator.StringResponse) {
	if request.ConfigValue.IsNull() || request.ConfigValue.IsUnknown() {
		return
	}
	value := request.ConfigValue.ValueString()
	if address, err := netip.ParseAddr(value); err == nil && address.Zone() == "" {
		return
	}
	if _, err := netip.ParsePrefix(value); err == nil {
		return
	}
	response.Diagnostics.AddAttributeError(request.Path, "Invalid Subnet Selector IP", validator.Description(ctx))
}
