package models

import (
	"context"
	"fmt"

	"github.com/CiscoDevNet/terraform-provider-mso/internal/ndoapi"
	"github.com/CiscoDevNet/terraform-provider-mso/internal/tfplugin"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	datasourceschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

var interfaceGroupOSPFTypes = map[string]attr.Type{
	"enabled":             types.BoolType,
	"authentication_type": types.StringType,
	"key_id":              types.Int64Type,
	"key":                 types.StringType,
}

type interfaceGroupOSPFModel struct {
	Enabled            types.Bool   `tfsdk:"enabled"`
	AuthenticationType types.String `tfsdk:"authentication_type"`
	KeyID              types.Int64  `tfsdk:"key_id"`
	Key                types.String `tfsdk:"key"`
}

func interfaceGroupOSPFResourceAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"enabled": schema.BoolAttribute{
			Optional:            true,
			Computed:            true,
			Default:             booldefault.StaticBool(false),
			MarkdownDescription: "Whether the OSPF authentication settings object is configured.",
		},
		"authentication_type": schema.StringAttribute{
			Optional: true,
			Computed: true,
			Validators: []validator.String{
				stringvalidator.OneOf("none", "simple", "md5"),
			},
			MarkdownDescription: "OSPF authentication mode.",
		},
		"key_id": schema.Int64Attribute{
			Optional:            true,
			Computed:            true,
			MarkdownDescription: "OSPF authentication key ID.",
		},
		"key": schema.StringAttribute{
			Optional:            true,
			Computed:            true,
			Sensitive:           true,
			MarkdownDescription: "OSPF authentication key.",
		},
	}
}

func interfaceGroupOSPFDataSourceAttributes() map[string]datasourceschema.Attribute {
	return map[string]datasourceschema.Attribute{
		"enabled": datasourceschema.BoolAttribute{
			Computed:            true,
			MarkdownDescription: "Whether the OSPF authentication settings object is configured.",
		},
		"authentication_type": datasourceschema.StringAttribute{
			Computed:            true,
			MarkdownDescription: "OSPF authentication mode.",
		},
		"key_id": datasourceschema.Int64Attribute{
			Computed:            true,
			MarkdownDescription: "OSPF authentication key ID.",
		},
	}
}

func interfaceGroupOSPFPayload(ctx context.Context, value types.Object, diagnostics *diag.Diagnostics) map[string]any {
	if value.IsNull() || value.IsUnknown() {
		return nil
	}
	var model interfaceGroupOSPFModel
	diagnostics.Append(value.As(ctx, &model, basetypes.ObjectAsOptions{})...)
	if diagnostics.HasError() || !model.Enabled.ValueBool() {
		return nil
	}
	payload := map[string]any{"enabled": true}
	if pointer := tfplugin.KnownStringPointer(model.AuthenticationType); pointer != nil {
		payload["authType"] = *pointer
	}
	if pointer := tfplugin.KnownInt64Pointer(model.KeyID); pointer != nil {
		payload["keyID"] = *pointer
	}
	if pointer := tfplugin.KnownStringPointer(model.Key); pointer != nil {
		payload["key"] = map[string]any{"value": *pointer}
	}
	return payload
}

func interfaceGroupOSPFFromNDO(object map[string]any, previous types.Object) (types.Object, error) {
	protocol, exists, err := ndoapi.MapField(object, "ospf", ndoapi.OptionalField)
	if err != nil {
		return types.ObjectNull(interfaceGroupOSPFTypes), err
	}
	values := map[string]attr.Value{
		"enabled":             types.BoolValue(false),
		"authentication_type": types.StringNull(),
		"key_id":              types.Int64Null(),
		"key":                 types.StringNull(),
	}
	if exists {
		enabled, present, err := ndoapi.BoolField(protocol, "enabled", ndoapi.OptionalField)
		if err != nil {
			return types.ObjectNull(interfaceGroupOSPFTypes), fmt.Errorf("NDO ospf: %w", err)
		}
		if !present {
			enabled = true // Object presence represents configured settings when enabled is omitted.
		}
		values["enabled"] = types.BoolValue(enabled)
		if enabled {
			mode, present, err := ndoapi.StringField(protocol, "authType", ndoapi.OptionalField)
			if err != nil {
				return types.ObjectNull(interfaceGroupOSPFTypes), fmt.Errorf("NDO ospf: %w", err)
			}
			values["authentication_type"] = tfplugin.StringOrNull(mode, present, nil)
			keyID, present, err := ndoapi.Int64Field(protocol, "keyID", ndoapi.OptionalField)
			if err != nil {
				return types.ObjectNull(interfaceGroupOSPFTypes), fmt.Errorf("NDO ospf: %w", err)
			}
			authenticated := mode == "md5" || mode == "simple"
			if present && authenticated {
				values["key_id"] = types.Int64Value(keyID)
			}
			_, present, err = ndoapi.MapField(protocol, "key", ndoapi.OptionalField)
			if err != nil {
				return types.ObjectNull(interfaceGroupOSPFTypes), fmt.Errorf("NDO ospf: %w", err)
			}
			if authenticated && !present && !previous.IsNull() && !previous.IsUnknown() {
				if key, ok := previous.Attributes()["key"].(types.String); ok && !key.IsNull() && !key.IsUnknown() {
					return types.ObjectNull(interfaceGroupOSPFTypes),
						fmt.Errorf("NDO ospf.key reference is missing for configured authentication")
				}
			}
			if present && authenticated && !previous.IsNull() && !previous.IsUnknown() {
				if key, ok := previous.Attributes()["key"].(types.String); ok && !key.IsUnknown() {
					values["key"] = key
				}
			}
		}
	}
	result, diagnostics := types.ObjectValue(interfaceGroupOSPFTypes, values)
	if diagnostics.HasError() {
		return types.ObjectNull(interfaceGroupOSPFTypes), fmt.Errorf(
			"unable to represent ospf state: %s",
			diagnostics.Errors()[0].Detail(),
		)
	}
	return result, nil
}

func interfaceGroupOSPFAddPatchOperation(ctx context.Context, diagnostics *diag.Diagnostics, operations *ndoapi.PatchOperations, existing map[string]any, plan, configuration, state types.Object) error {
	if configuration.IsNull() {
		return nil
	}
	if configuration.IsUnknown() {
		configuration = plan
	}
	desired := interfaceGroupOSPFPayload(ctx, plan, diagnostics)
	if desired == nil {
		operations.Remove("ospf")
		return nil
	}
	return setInterfaceGroupProtocolPatch(
		operations,
		existing,
		"ospf",
		desired,
		configuration,
		state,
		interfaceGroupOSPFAuthenticated,
	)
}

func interfaceGroupOSPFAuthenticated(protocol map[string]any) bool {
	return protocol["authType"] == "md5" || protocol["authType"] == "simple"
}
