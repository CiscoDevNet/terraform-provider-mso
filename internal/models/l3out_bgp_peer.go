package models

import (
	"fmt"
	"maps"

	"github.com/CiscoDevNet/terraform-provider-mso/internal/ndoapi"
	"github.com/CiscoDevNet/terraform-provider-mso/internal/tfplugin"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	datasourceschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/mapplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var l3OutPeerLocalASNConfig = ndoapi.NewTranslationMap(map[string]string{
	"no_prepend": "no-prepend",
	"replace_as": "replace-as",
	"dual_as":    "dual-as",
})

type l3OutPeerBooleanControl struct {
	hcl  string
	wire string
}

type l3OutPeerControl struct {
	hcl    string
	wire   string
	fields []l3OutPeerBooleanControl
}

var l3OutPeerControls = []l3OutPeerControl{
	{
		hcl: "bgp_controls", wire: "bgpControls",
		fields: []l3OutPeerBooleanControl{
			{"allow_self_as", "allowSelfAS"},
			{"override_as", "asOverride"},
			{"disabled_peer_as_check", "disablePeerASCheck"},
			{"next_hop_self", "nextHopSelf"},
			{"send_community", "sendCommunity"},
			{"send_extended_community", "sendExtendedCommunity"},
			{"send_domain_path", "sendDomainPath"},
		},
	},
	{
		hcl: "peer_controls", wire: "peerControls",
		fields: []l3OutPeerBooleanControl{
			{"bfd", "bfd"},
			{"disable_peer_connected_check", "disableConnectedCheck"},
		},
	},
	{
		hcl: "address_families", wire: "addressTypeControls",
		fields: []l3OutPeerBooleanControl{
			{"unicast", "afUcast"},
			{"multicast", "afMast"},
		},
	},
	{
		hcl: "private_as_controls", wire: "privateASControls",
		fields: []l3OutPeerBooleanControl{
			{"remove_all", "removeAll"},
			{"replace_with_local_as", "replaceWithLocalAS"},
		},
	},
}

func l3OutBGPPeersSchemaField() l3OutField {
	result := l3OutMapField(
		"BGP peers keyed by address or an IPv4,IPv6 pair. Omit to preserve peers or set to {} to remove them.",
		l3OutBGPPeerSchemaFields(),
		l3OutBGPPeerKeysValidator{},
	)
	resource := result.resource.(schema.MapNestedAttribute)
	resource.PlanModifiers = []planmodifier.Map{mapplanmodifier.UseNonNullStateForUnknown()}
	result.resource = resource
	return result
}

func l3OutBGPPeerObjectType() types.ObjectType {
	return l3OutBGPPeersSchemaField().resource.(schema.MapNestedAttribute).NestedObject.Type().(types.ObjectType)
}

func l3OutBGPPeerSchemaFields() l3OutSchemaFields {
	const authenticationDescription = "Whether authentication is enabled on the existing BGP peer."
	fields := l3OutSchemaFields{
		"ipv4_address": l3OutStringField("IPv4 peer address derived from the map key.", true),
		"ipv6_address": l3OutStringField("IPv6 peer address derived from the map key.", true),
		"authentication_enabled": {
			resource:   schema.BoolAttribute{Computed: true, MarkdownDescription: authenticationDescription},
			dataSource: datasourceschema.BoolAttribute{Computed: true, MarkdownDescription: authenticationDescription},
		},
		"password": {resource: schema.StringAttribute{
			Optional: true, Computed: true, Sensitive: true,
			PlanModifiers:       []planmodifier.String{stringplanmodifier.UseNonNullStateForUnknown()},
			MarkdownDescription: "BGP authentication password. An empty string disables authentication and clears the password.",
		}},
		"description": l3OutStringField("Description of the peer.", false),
		"remote_asn":  l3OutIntField("Remote autonomous system number.", false),
		"admin_state": l3OutStringField("Administrative state of the peer.", false,
			stringvalidator.OneOf("enabled", "disabled")),
		"allowed_self_as_count": l3OutIntField("Allowed number of local AS occurrences.", false),
		"ebgp_multi_hop_ttl":    l3OutIntField("eBGP multihop TTL.", false),
		"local_asn":             l3OutIntField("Local autonomous system number.", false),
		"local_asn_config": l3OutStringField("Local AS configuration.", false,
			stringvalidator.OneOf("none", "no_prepend", "replace_as", "dual_as")),
		"peer_prefix_policy_uuid": l3OutStringField("BGP peer-prefix policy UUID.", false),
		"site_of_origin":          l3OutStringField("Site of origin of the peer.", false),
		"weight":                  l3OutIntField("BGP peer weight.", false),
		"route_maps": l3OutObjectField("Route-map references for this peer.", l3OutSchemaFields{
			"inbound_uuid":  l3OutStringField("Inbound route-map UUID.", false),
			"outbound_uuid": l3OutStringField("Outbound route-map UUID.", false),
		}),
	}
	for _, control := range l3OutPeerControls {
		fields[control.hcl] = control.SchemaField()
	}
	return fields
}

func (control l3OutPeerControl) SchemaField() l3OutField {
	fields := l3OutSchemaFields{"enabled": l3OutBoolField("Enable this peer settings object.")}
	names := make([]string, 0, len(control.fields))
	for _, field := range control.fields {
		fields[field.hcl] = l3OutBoolField("Whether " + field.hcl + " is enabled.")
		names = append(names, field.hcl)
	}
	result := l3OutObjectField("BGP peer settings. Omit to preserve, or set to {} to remove the object.", fields)
	resource := result.resource.(schema.SingleNestedAttribute)
	resource.PlanModifiers = []planmodifier.Object{tfplugin.UseConfiguredDisabledObject("enabled")}
	resource.Validators = []validator.Object{
		tfplugin.AllowAttributesOnlyWhenValue("enabled", []attr.Value{types.BoolValue(true)}, nil, names...),
	}
	result.resource = resource
	return result
}

type l3OutBGPPeerModel struct {
	ipv4Address           types.String
	ipv6Address           types.String
	authenticationEnabled types.Bool
	password              types.String
	description           types.String
	remoteASN             types.Int64
	adminState            types.String
	allowedSelfASCount    types.Int64
	multiHopTTL           types.Int64
	siteOfOrigin          types.String
	localASN              types.Int64
	localASNConfig        types.String
	peerPrefixPolicyUUID  types.String
	weight                types.Int64
	routeMaps             types.Object
	controls              map[string]types.Object
}

func l3OutBGPPeerFromTerraform(attributes map[string]attr.Value) l3OutBGPPeerModel {
	model := l3OutBGPPeerModel{
		password:             l3OutInterfaceAttribute[types.String](attributes, "password"),
		description:          l3OutInterfaceAttribute[types.String](attributes, "description"),
		remoteASN:            l3OutInterfaceAttribute[types.Int64](attributes, "remote_asn"),
		adminState:           l3OutInterfaceAttribute[types.String](attributes, "admin_state"),
		allowedSelfASCount:   l3OutInterfaceAttribute[types.Int64](attributes, "allowed_self_as_count"),
		multiHopTTL:          l3OutInterfaceAttribute[types.Int64](attributes, "ebgp_multi_hop_ttl"),
		siteOfOrigin:         l3OutInterfaceAttribute[types.String](attributes, "site_of_origin"),
		localASN:             l3OutInterfaceAttribute[types.Int64](attributes, "local_asn"),
		localASNConfig:       l3OutInterfaceAttribute[types.String](attributes, "local_asn_config"),
		peerPrefixPolicyUUID: l3OutInterfaceAttribute[types.String](attributes, "peer_prefix_policy_uuid"),
		weight:               l3OutInterfaceAttribute[types.Int64](attributes, "weight"),
		routeMaps:            l3OutInterfaceAttribute[types.Object](attributes, "route_maps"),
		controls:             make(map[string]types.Object, len(l3OutPeerControls)),
	}
	for _, control := range l3OutPeerControls {
		model.controls[control.hcl] = l3OutInterfaceAttribute[types.Object](attributes, control.hcl)
	}
	return model
}

func (model *l3OutBGPPeerModel) SetFromNDOObject(keyType types.ObjectType, key l3OutPeerKey, object map[string]any) error {
	model.ipv4Address = tfplugin.StringOrNull(key.v4, key.v4 != "", nil)
	model.ipv6Address = tfplugin.StringOrNull(key.v6, key.v6 != "", nil)
	var err error
	if model.authenticationEnabled, err = l3OutReadBool(object, "authEnabled", false); err != nil {
		return err
	}
	for _, field := range []struct {
		wire       string
		target     *types.String
		clearEmpty bool
	}{
		{"description", &model.description, true},
		{"adminState", &model.adminState, false},
		{"siteOfOrigin", &model.siteOfOrigin, true},
		{"localAsnConfig", &model.localASNConfig, false},
		{"peerPrefixRef", &model.peerPrefixPolicyUUID, true},
	} {
		value, found, err := ndoapi.StringField(object, field.wire, ndoapi.OptionalField)
		if err != nil {
			return err
		}
		if field.clearEmpty {
			*field.target = tfplugin.StringOrEmpty(value, found, nil)
		} else {
			*field.target = tfplugin.StringOrNull(value, found, nil)
		}
	}
	if !model.localASNConfig.IsNull() {
		model.localASNConfig = types.StringValue(l3OutPeerLocalASNConfig.ToSchema(model.localASNConfig.ValueString()))
	}
	for _, field := range []struct {
		wire   string
		target *types.Int64
	}{
		{"peerAsn", &model.remoteASN},
		{"allowedSelfASCount", &model.allowedSelfASCount},
		{"ebpgMultiHopTTL", &model.multiHopTTL},
		{"localAsn", &model.localASN},
		{"weight", &model.weight},
	} {
		*field.target, err = l3OutReadInt64(object, field.wire)
		if err != nil {
			return err
		}
	}
	model.routeMaps, err = l3OutReadPeerRouteMaps(keyType.AttrTypes["route_maps"].(types.ObjectType), object)
	if err != nil {
		return err
	}
	model.controls = make(map[string]types.Object, len(l3OutPeerControls))
	for _, control := range l3OutPeerControls {
		value, err := control.SetFromNDOObject(keyType.AttrTypes[control.hcl].(types.ObjectType), object)
		if err != nil {
			return err
		}
		model.controls[control.hcl] = value
	}
	return nil
}

func l3OutReadPeerRouteMaps(objectType types.ObjectType, object map[string]any) (types.Object, error) {
	values := make(map[string]attr.Value, 2)
	for attribute, field := range map[string]string{
		"inbound_uuid": "importRouteMapRef", "outbound_uuid": "exportRouteMapRef",
	} {
		value, found, err := ndoapi.StringField(object, field, ndoapi.OptionalField)
		if err != nil {
			return types.Object{}, err
		}
		values[attribute] = tfplugin.StringOrEmpty(value, found, nil)
	}
	return l3OutBGPPeerObjectValue(objectType, values)
}

func (control l3OutPeerControl) SetFromNDOObject(objectType types.ObjectType, object map[string]any) (types.Object, error) {
	raw, found, err := ndoapi.MapField(object, control.wire, ndoapi.OptionalField)
	if err != nil {
		return types.Object{}, err
	}
	values := map[string]attr.Value{"enabled": types.BoolValue(found)}
	for _, field := range control.fields {
		value, err := l3OutReadBool(raw, field.wire, false)
		if err != nil {
			return types.Object{}, err
		}
		values[field.hcl] = value
	}
	return l3OutBGPPeerObjectValue(objectType, values)
}

func (model l3OutBGPPeerModel) TerraformValue(objectType types.ObjectType) (types.Object, error) {
	values := map[string]attr.Value{
		"ipv4_address":            model.ipv4Address,
		"ipv6_address":            model.ipv6Address,
		"authentication_enabled":  model.authenticationEnabled,
		"password":                model.password,
		"description":             model.description,
		"remote_asn":              model.remoteASN,
		"admin_state":             model.adminState,
		"allowed_self_as_count":   model.allowedSelfASCount,
		"ebgp_multi_hop_ttl":      model.multiHopTTL,
		"site_of_origin":          model.siteOfOrigin,
		"local_asn":               model.localASN,
		"local_asn_config":        model.localASNConfig,
		"peer_prefix_policy_uuid": model.peerPrefixPolicyUUID,
		"weight":                  model.weight,
		"route_maps":              model.routeMaps,
	}
	for name, control := range model.controls {
		values[name] = control
	}
	return l3OutBGPPeerObjectValue(objectType, values)
}

func l3OutBGPPeerObjectValue(objectType types.ObjectType, attributes map[string]attr.Value) (types.Object, error) {
	result, diagnostics := types.ObjectValue(objectType.AttrTypes, attributes)
	if diagnostics.HasError() {
		return types.Object{}, fmt.Errorf("convert BGP peer settings: %s", diagnostics.Errors()[0].Detail())
	}
	return result, nil
}

func (plan l3OutBGPPeerModel) ToPayload(
	key l3OutPeerKey, config l3OutBGPPeerModel, existing map[string]any, previousPassword types.String,
) (map[string]any, error) {
	value := l3OutCloneObject(existing)
	if existing == nil {
		if key.v4 != "" {
			value["peerAddressV4"] = key.v4
		}
		if key.v6 != "" {
			value["peerAddressV6"] = key.v6
		}
		value["authEnabled"] = false
	}
	if err := l3OutApplyPeerPassword(value, plan.password, config.password, previousPassword); err != nil {
		return nil, err
	}
	l3OutSetPeerText(value, "description", plan.description, config.description)
	l3OutSetPeerText(value, "siteOfOrigin", plan.siteOfOrigin, config.siteOfOrigin)
	l3OutSetPeerText(value, "peerPrefixRef", plan.peerPrefixPolicyUUID, config.peerPrefixPolicyUUID)
	l3OutSetString(value, "adminState", plan.adminState, config.adminState, nil)
	l3OutSetString(value, "localAsnConfig", plan.localASNConfig, config.localASNConfig, l3OutPeerLocalASNConfig.ToAPI)
	l3OutSetInt64(value, "peerAsn", plan.remoteASN, config.remoteASN)
	l3OutSetInt64(value, "allowedSelfASCount", plan.allowedSelfASCount, config.allowedSelfASCount)
	l3OutSetInt64(value, "ebpgMultiHopTTL", plan.multiHopTTL, config.multiHopTTL)
	l3OutSetInt64(value, "localAsn", plan.localASN, config.localASN)
	l3OutSetInt64(value, "weight", plan.weight, config.weight)

	peerRouteMaps := l3OutConfiguredScalar(plan.routeMaps, config.routeMaps)
	for attribute, field := range map[string]string{
		"inbound_uuid": "importRouteMapRef", "outbound_uuid": "exportRouteMapRef",
	} {
		l3OutSetPeerText(value, field, l3OutInterfaceAttribute[types.String](plan.routeMaps.Attributes(), attribute),
			l3OutInterfaceAttribute[types.String](peerRouteMaps.Attributes(), attribute))
	}
	for _, control := range l3OutPeerControls {
		if err := control.Apply(value, plan.controls[control.hcl], config.controls[control.hcl]); err != nil {
			return nil, err
		}
	}
	return value, nil
}

func l3OutApplyPeerPassword(object map[string]any, plan, config, previous types.String) error {
	if config.IsNull() {
		return nil
	}
	password := l3OutConfiguredScalar(plan, config)
	if password.IsNull() || password.IsUnknown() {
		return fmt.Errorf("BGP peer password is still unknown")
	}
	if password.ValueString() == "" {
		object["authEnabled"] = false
		delete(object, "password")
		return nil
	}
	if object["authEnabled"] == true && password.Equal(previous) {
		return nil
	}
	object["authEnabled"] = true
	object["password"] = map[string]any{"value": password.ValueString()}
	return nil
}

func l3OutSetPeerText(object map[string]any, field string, plan, config types.String) {
	value := tfplugin.KnownStringPointer(l3OutConfiguredScalar(plan, config))
	if value == nil {
		return
	}
	if *value == "" {
		delete(object, field)
	} else {
		object[field] = *value
	}
}

func (control l3OutPeerControl) Apply(parent map[string]any, plan, config types.Object) error {
	configured := l3OutConfiguredScalar(plan, config)
	if configured.IsNull() {
		return nil
	}
	configuredFields, plannedFields := configured.Attributes(), plan.Attributes()
	enabled := l3OutConfiguredScalar(
		l3OutInterfaceAttribute[types.Bool](plannedFields, "enabled"),
		l3OutInterfaceAttribute[types.Bool](configuredFields, "enabled"),
	)
	if enabled.IsNull() && l3OutInterfaceAttribute[types.Bool](configuredFields, "enabled").IsUnknown() {
		return nil
	}
	if !enabled.ValueBool() {
		delete(parent, control.wire)
		return nil
	}
	existing, found, err := ndoapi.MapField(parent, control.wire, ndoapi.OptionalField)
	if err != nil {
		return err
	}
	fields := maps.Clone(existing)
	if fields == nil {
		fields = make(map[string]any, len(control.fields))
	}
	for _, field := range control.fields {
		l3OutSetBool(fields, field.wire, l3OutInterfaceAttribute[types.Bool](plannedFields, field.hcl),
			l3OutInterfaceAttribute[types.Bool](configuredFields, field.hcl), false)
	}
	if !found {
		for _, field := range control.fields {
			if _, configured := fields[field.wire]; !configured {
				fields[field.wire] = false
			}
		}
	}
	if control.wire == "privateASControls" {
		// NDO requires exclusive removal when either of these modes is active.
		if fields["removeAll"] == true || fields["replaceWithLocalAS"] == true {
			fields["removeExclusive"] = true
		} else if !found {
			fields["removeExclusive"] = false
		}
	}
	parent[control.wire] = fields
	return nil
}
