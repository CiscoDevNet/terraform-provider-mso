package models

import (
	"fmt"
	"maps"
	"net/netip"
	"slices"

	"github.com/CiscoDevNet/terraform-provider-mso/internal/ndoapi"
	"github.com/CiscoDevNet/terraform-provider-mso/internal/tfplugin"
	"github.com/hashicorp/terraform-plugin-framework-validators/mapvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const (
	l3OutStaticRoutes = "staticRoutes"
	l3OutNextHops     = "nextHops"
)

type l3OutRouteCollection struct {
	wire, wireKey, key, wirePreference, reference, wireReference string
	parseKey                                                     func(string) (string, error)
}

var (
	l3OutRouteEntries = l3OutRouteCollection{
		wire: l3OutStaticRoutes, wireKey: "prefix", key: "prefix", wirePreference: "fallbackPref",
		reference: "track_policy_uuid", wireReference: "trackPolicyRef",
		parseKey: l3OutRoutePrefix,
	}
	l3OutHopEntries = l3OutRouteCollection{
		wire: l3OutNextHops, wireKey: "nextHopIP", key: "ip", wirePreference: "preference",
		reference: "monitoring_policy_uuid", wireReference: "monitoringPolicyRef",
		parseKey: l3OutNextHopIP,
	}
)

func l3OutRoutePrefix(key string) (string, error) {
	prefix, err := netip.ParsePrefix(key)
	if err != nil {
		return "", fmt.Errorf("expected an IPv4 or IPv6 destination prefix, such as 192.0.2.0/24")
	}
	return prefix.Masked().String(), nil
}

func l3OutNextHopIP(key string) (string, error) {
	address, err := netip.ParseAddr(key)
	if err != nil || address.Zone() != "" {
		return "", fmt.Errorf("expected an IPv4 or IPv6 next-hop address without a prefix length or zone")
	}
	return address.String(), nil
}

func (collection l3OutRouteCollection) validateKey(key string) error {
	canonical, err := collection.parseKey(key)
	if err != nil {
		return err
	}
	if canonical != key {
		return fmt.Errorf("use the canonical spelling %q", canonical)
	}
	return nil
}

func (collection l3OutRouteCollection) schemaFields() l3OutSchemaFields {
	if collection.wire == l3OutNextHops {
		return l3OutSchemaFields{
			"ip":                      l3OutStringField("Next-hop IP address derived from the map key.", true),
			"description":             l3OutStringField("Description of the next hop. An empty string clears it.", false),
			"administrative_distance": l3OutIntField("Administrative preference of the next hop.", false),
			"monitoring_policy_uuid": l3OutStringField(
				"UUID of the IPSLA monitoring policy. An empty string removes the reference.", false,
			),
		}
	}
	return l3OutSchemaFields{
		"prefix":                  l3OutStringField("Destination prefix derived from the map key.", true),
		"description":             l3OutStringField("Description of the static route. An empty string clears it.", false),
		"administrative_distance": l3OutIntField("Fallback administrative distance of the static route.", false),
		"bfd_tracking":            l3OutBoolField("Enable BFD tracking for the static route."),
		"track_policy_uuid": l3OutStringField(
			"UUID of the IPSLA track list. An empty string removes the reference.", false,
		),
		"next_hop_null": l3OutBoolField("Install a Null0 next hop for the static route."),
		"next_hops": l3OutMapField(
			"Next hops keyed by IP address. Omit to preserve membership or set an empty map to clear it.",
			l3OutHopEntries.schemaFields(),
			mapvalidator.KeysAre(tfplugin.ValidateString(
				"Invalid L3Out next-hop IP",
				"Each next-hop key must be a canonical IPv4 or IPv6 address.", l3OutHopEntries.validateKey,
			)),
		),
	}
}

func l3OutStaticRoutesField() l3OutField {
	return l3OutMapField(
		"Static routes keyed by destination prefix. Omit to preserve membership or set an empty map to clear it.",
		l3OutRouteEntries.schemaFields(),
		mapvalidator.KeysAre(tfplugin.ValidateString(
			"Invalid L3Out static-route prefix",
			"Each static-route key must be a canonical IPv4 or IPv6 destination prefix.", l3OutRouteEntries.validateKey,
		)),
	)
}

func l3OutStaticRouteObjectType() types.ObjectType {
	return (schema.NestedAttributeObject{Attributes: l3OutRouteEntries.schemaFields().resourceAttributes()}).
		Type().(types.ObjectType)
}

func (collection l3OutRouteCollection) ndoKey(object map[string]any) (string, error) {
	value, _, err := ndoapi.StringField(object, collection.wireKey, ndoapi.RequiredNonEmptyField)
	if err != nil {
		return "", err
	}
	return collection.parseKey(value)
}

func (collection l3OutRouteCollection) rows(object map[string]any) (map[string]map[string]any, error) {
	items, _, err := ndoapi.ListField(object, collection.wire, ndoapi.OptionalField)
	if err != nil {
		return nil, err
	}
	rows := make(map[string]map[string]any, len(items))
	for index, item := range items {
		entry, ok := item.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("NDO %s[%d] has unexpected type %T", collection.wire, index, item)
		}
		key, err := collection.ndoKey(entry)
		if err != nil {
			return nil, fmt.Errorf("NDO %s[%d]: %w", collection.wire, index, err)
		}
		if _, exists := rows[key]; exists {
			return nil, fmt.Errorf("NDO %s contains duplicate normalized key %q", collection.wire, key)
		}
		rows[key] = entry
	}
	return rows, nil
}

func (collection l3OutRouteCollection) read(
	object map[string]any, itemType types.ObjectType,
) (types.Map, error) {
	rows, err := collection.rows(object)
	if err != nil {
		return types.Map{}, err
	}
	entries := make(map[string]attr.Value, len(rows))
	for key, object := range rows {
		attributes, err := collection.readEntry(object, key, itemType)
		if err != nil {
			return types.Map{}, fmt.Errorf("NDO %s entry %q: %w", collection.wire, key, err)
		}
		value, diagnostics := types.ObjectValue(itemType.AttrTypes, attributes)
		if diagnostics.HasError() {
			return types.Map{}, fmt.Errorf(
				"cannot represent %s entry %q: %s", collection.wire, key, diagnostics.Errors()[0].Detail(),
			)
		}
		entries[key] = value
	}
	result, diagnostics := types.MapValue(itemType, entries)
	if diagnostics.HasError() {
		return types.Map{}, fmt.Errorf("cannot represent NDO %s: %s", collection.wire, diagnostics.Errors()[0].Detail())
	}
	return result, nil
}

func (collection l3OutRouteCollection) readEntry(
	object map[string]any, key string, itemType types.ObjectType,
) (map[string]attr.Value, error) {
	attributes := l3OutNullAttributes(itemType)
	attributes[collection.key] = types.StringValue(key)
	for name, field := range map[string]string{
		"description":        "description",
		collection.reference: collection.wireReference,
	} {
		value, found, err := ndoapi.StringField(object, field, ndoapi.OptionalField)
		if err != nil {
			return nil, err
		}
		attributes[name] = tfplugin.StringOrEmpty(value, found, nil)
	}
	distance, err := l3OutReadInt64(object, collection.wirePreference)
	if err != nil {
		return nil, err
	}
	attributes["administrative_distance"] = distance
	if collection.wire == l3OutStaticRoutes {
		for name, field := range map[string]string{"bfd_tracking": "enableBFDTracking", "next_hop_null": "nullNextHop"} {
			value, err := l3OutReadBool(object, field, false)
			if err != nil {
				return nil, err
			}
			attributes[name] = value
		}
		hopType := itemType.AttrTypes["next_hops"].(types.MapType).ElemType.(types.ObjectType)
		hops, err := l3OutHopEntries.read(object, hopType)
		if err != nil {
			return nil, err
		}
		attributes["next_hops"] = hops
	}
	return attributes, nil
}

func (collection l3OutRouteCollection) merge(
	object map[string]any, planned, configured types.Map,
) error {
	if configured.IsNull() {
		return nil
	}
	if configured.IsUnknown() {
		configured = planned
		if configured.IsNull() || configured.IsUnknown() {
			return fmt.Errorf("%s membership is still unknown", collection.wire)
		}
	}
	current, err := collection.rows(object)
	if err != nil {
		return err
	}
	plannedEntries, configuredEntries := planned.Elements(), configured.Elements()
	result := make([]any, 0, len(configuredEntries))
	for _, key := range slices.Sorted(maps.Keys(configuredEntries)) {
		if err := collection.validateKey(key); err != nil {
			return fmt.Errorf("invalid %s entry %q: %w", collection.wire, key, err)
		}
		planObject, _ := plannedEntries[key].(types.Object)
		configObject, ok := l3OutKnownMapObject(configuredEntries[key], planObject)
		if !ok {
			return fmt.Errorf("%s entry %q is still unknown", collection.wire, key)
		}
		entry := l3OutCloneObject(current[key])
		if current[key] == nil {
			entry[collection.wireKey] = key
			entry[collection.wirePreference] = int64(0)
			if collection.wire == l3OutStaticRoutes {
				entry[collection.wirePreference] = int64(1)
				entry["enableBFDTracking"] = false
				entry["nullNextHop"] = false
			}
		}
		if err := collection.mergeEntry(entry, planObject.Attributes(), configObject.Attributes()); err != nil {
			return fmt.Errorf("%s entry %q: %w", collection.wire, key, err)
		}
		result = append(result, entry)
	}
	// A controller with no collection already has the desired membership.
	if object[collection.wire] != nil || len(result) > 0 {
		object[collection.wire] = result
	}
	return nil
}

func (collection l3OutRouteCollection) mergeEntry(entry map[string]any, planned, configured map[string]attr.Value) error {
	for name, field := range map[string]string{
		"description":        "description",
		collection.reference: collection.wireReference,
	} {
		plan, _ := planned[name].(types.String)
		config, _ := configured[name].(types.String)
		value := tfplugin.KnownStringPointer(l3OutConfiguredScalar(plan, config))
		if value == nil {
			continue
		}
		if *value == "" {
			delete(entry, field)
		} else {
			entry[field] = *value
		}
	}
	planDistance, _ := planned["administrative_distance"].(types.Int64)
	configDistance, _ := configured["administrative_distance"].(types.Int64)
	l3OutSetInt64(entry, collection.wirePreference, planDistance, configDistance)
	if collection.wire == l3OutNextHops {
		return nil
	}
	for name, field := range map[string]string{"bfd_tracking": "enableBFDTracking", "next_hop_null": "nullNextHop"} {
		plan, _ := planned[name].(types.Bool)
		config, _ := configured[name].(types.Bool)
		l3OutSetBool(entry, field, plan, config, false)
	}
	planHops, _ := planned["next_hops"].(types.Map)
	configHops, _ := configured["next_hops"].(types.Map)
	return l3OutHopEntries.merge(entry, planHops, configHops)
}
