package models

import (
	"context"
	"maps"

	"github.com/CiscoDevNet/terraform-provider-mso/internal/ndoapi"
	"github.com/CiscoDevNet/terraform-provider-mso/internal/tfplugin"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	datasourceschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

var nodeGroupBFDMultiHopTypes = map[string]attr.Type{
	"enabled":                types.BoolType,
	"authentication_enabled": types.BoolType,
	"key_id":                 types.Int64Type,
	"key":                    types.StringType,
}

// Enabled controls the BFD authentication object independently from authentication and protocol enablement.
type nodeGroupBFDMultiHopModel struct {
	Enabled               types.Bool   `tfsdk:"enabled"`
	AuthenticationEnabled types.Bool   `tfsdk:"authentication_enabled"`
	KeyID                 types.Int64  `tfsdk:"key_id"`
	Key                   types.String `tfsdk:"key"`
}

func nodeGroupBFDFromTerraform(ctx context.Context, value types.Object, diagnostics *diag.Diagnostics) nodeGroupBFDMultiHopModel {
	var model nodeGroupBFDMultiHopModel
	if !value.IsNull() && !value.IsUnknown() {
		diagnostics.Append(value.As(ctx, &model, basetypes.ObjectAsOptions{})...)
	}
	return model
}

func (model nodeGroupBFDMultiHopModel) payload() map[string]any {
	// NDO requires authEnabled when a new authentication object is configured.
	payload := map[string]any{"authEnabled": false}
	if value := tfplugin.KnownBoolPointer(model.AuthenticationEnabled); value != nil {
		payload["authEnabled"] = *value
	}
	if value := tfplugin.KnownInt64Pointer(model.KeyID); value != nil {
		payload["keyID"] = *value
	}
	if value := tfplugin.KnownStringPointer(model.Key); value != nil && *value != "" {
		payload["key"] = map[string]any{"value": *value}
	}
	return payload
}

func nodeGroupBFDFromNDO(ctx context.Context, object map[string]any, previous types.Object, diagnostics *diag.Diagnostics) (types.Object, error) {
	model := nodeGroupBFDMultiHopModel{
		Enabled:               types.BoolValue(false),
		AuthenticationEnabled: types.BoolNull(),
		KeyID:                 types.Int64Null(),
		Key:                   types.StringNull(),
	}
	bfd, exists, err := ndoapi.MapField(object, "bfdMultiHop", ndoapi.OptionalField)
	if err != nil {
		return types.ObjectNull(nodeGroupBFDMultiHopTypes), err
	}
	if exists {
		model.Enabled = types.BoolValue(true)
		auth, present, err := ndoapi.BoolField(bfd, "authEnabled", ndoapi.OptionalField)
		if err != nil {
			return types.ObjectNull(nodeGroupBFDMultiHopTypes), err
		}
		model.AuthenticationEnabled = tfplugin.BoolOrNull(auth, present)
		keyID, present, err := ndoapi.Int64Field(bfd, "keyID", ndoapi.OptionalField)
		if err != nil {
			return types.ObjectNull(nodeGroupBFDMultiHopTypes), err
		}
		if present {
			model.KeyID = types.Int64Value(keyID)
		}
		key, _, err := ndoapi.MapField(bfd, "key", ndoapi.OptionalField)
		if err != nil {
			return types.ObjectNull(nodeGroupBFDMultiHopTypes), err
		}
		for _, name := range []string{"ref", "value"} {
			if _, _, err := ndoapi.StringField(key, name, ndoapi.OptionalField); err != nil {
				return types.ObjectNull(nodeGroupBFDMultiHopTypes), err
			}
		}
		// NDO returns an opaque reference. A configured key can only be retained
		// from prior resource state, never recovered or verified from that reference.
		old := nodeGroupBFDFromTerraform(ctx, previous, diagnostics)
		if !old.Key.IsUnknown() {
			model.Key = old.Key
		}
	}
	value, conversionDiagnostics := types.ObjectValueFrom(ctx, nodeGroupBFDMultiHopTypes, model)
	diagnostics.Append(conversionDiagnostics...)
	return value, nil
}

func setNodeGroupBFDOperations(ctx context.Context, existing map[string]any, operations *ndoapi.PatchOperations, plan, configuration, state types.Object, diagnostics *diag.Diagnostics) error {
	if configuration.IsNull() {
		return nil
	}
	if configuration.IsUnknown() {
		configuration = plan
	}
	configured := nodeGroupBFDFromTerraform(ctx, configuration, diagnostics)
	if diagnostics.HasError() {
		return nil
	}
	planned := nodeGroupBFDFromTerraform(ctx, plan, diagnostics)
	if diagnostics.HasError() {
		return nil
	}
	if !planned.Enabled.ValueBool() {
		operations.Remove("bfdMultiHop")
		return nil
	}
	current, _, err := ndoapi.MapField(existing, "bfdMultiHop", ndoapi.OptionalField)
	if err != nil {
		return err
	}
	merged := maps.Clone(current)
	if merged == nil {
		merged = map[string]any{"authEnabled": false}
	}
	if !configured.AuthenticationEnabled.IsNull() {
		if value := tfplugin.KnownBoolPointer(planned.AuthenticationEnabled); value != nil {
			merged["authEnabled"] = *value
		}
	}
	if value := tfplugin.KnownInt64Pointer(planned.KeyID); !configured.KeyID.IsNull() && value != nil {
		keyID, exists, err := ndoapi.Int64Field(current, "keyID", ndoapi.OptionalField)
		if err != nil {
			return err
		}
		if !exists || keyID != *value {
			merged["keyID"] = *value
		}
	}
	previous := nodeGroupBFDFromTerraform(ctx, state, diagnostics)
	if value := tfplugin.KnownStringPointer(planned.Key); !configured.Key.IsNull() && value != nil {
		if *value == "" {
			delete(merged, "key")
		} else {
			currentAuth, _, err := ndoapi.BoolField(current, "authEnabled", ndoapi.OptionalField)
			if err != nil {
				return err
			}
			_, keyExists := current["key"]
			if !keyExists || !planned.Key.Equal(previous.Key) ||
				(!currentAuth && planned.AuthenticationEnabled.ValueBool()) {
				merged["key"] = map[string]any{"value": *value}
			}
		}
	}
	operations.Set("bfdMultiHop", merged)
	return nil
}

func nodeGroupBFDResourceAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"enabled": schema.BoolAttribute{
			Optional:            true,
			Computed:            true,
			Default:             booldefault.StaticBool(false),
			MarkdownDescription: "Whether the multi-hop BFD authentication settings object is configured.",
		},
		"authentication_enabled": schema.BoolAttribute{
			Optional:            true,
			Computed:            true,
			MarkdownDescription: "Whether multi-hop BFD authentication is enabled.",
		},
		"key_id": schema.Int64Attribute{
			Optional:            true,
			Computed:            true,
			MarkdownDescription: "Multi-hop BFD authentication key ID.",
		},
		"key": schema.StringAttribute{
			Optional:            true,
			Computed:            true,
			Sensitive:           true,
			PlanModifiers:       []planmodifier.String{stringplanmodifier.UseNonNullStateForUnknown()},
			MarkdownDescription: "Multi-hop BFD authentication key. NDO does not return this value.",
		},
	}
}

func nodeGroupBFDDataSourceAttributes() map[string]datasourceschema.Attribute {
	return map[string]datasourceschema.Attribute{
		"enabled": datasourceschema.BoolAttribute{
			Computed:            true,
			MarkdownDescription: "Whether the multi-hop BFD authentication settings object exists in NDO.",
		},
		"authentication_enabled": datasourceschema.BoolAttribute{
			Computed:            true,
			MarkdownDescription: "Whether multi-hop BFD authentication is enabled.",
		},
		"key_id": datasourceschema.Int64Attribute{
			Computed:            true,
			MarkdownDescription: "Multi-hop BFD authentication key ID.",
		},
	}
}
