package models

import (
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/CiscoDevNet/terraform-provider-mso/internal/ndoapi"
	"github.com/CiscoDevNet/terraform-provider-mso/internal/tfplugin"
	"github.com/hashicorp/terraform-plugin-framework-validators/mapvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	datasourceschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const (
	l3OutRoutedInterfaces      = "interfaces"
	l3OutRoutedSubinterfaces   = "subInterfaces"
	l3OutSVIInterfaces         = "sviInterfaces"
	l3OutFloatingSVIInterfaces = "floatingSviInterfaces"
	l3OutInterfaceSecondaryIPs = "secondary"
)

var (
	l3OutPhysicalInterfacePath = regexp.MustCompile(`^eth[1-9][0-9]*(/[1-9][0-9]*)+$`)
	l3OutInterfaceReference    = regexp.MustCompile(`^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)
)

var l3OutInterfaceModes = ndoapi.NewTranslationMap(map[string]string{
	"multicast_dynamic": "multicast",
	"multicast_master":  "multicastMaster",
	"unicast_master":    "unicastMaster",
	"trunk_native":      "access8021p",
})

type l3OutWireInterface struct {
	node, sideB l3OutNodeKey
	key         l3OutInterfaceKey
	value       map[string]any
	index       int
}

// Interface references are unique within an NDO collection even though
// Terraform nests them under nodes. Physical and anchor node entries also
// include the node in their identity.
func (iface l3OutWireInterface) identity() string {
	if iface.key.PathRef != "" {
		return iface.key.String()
	}
	return iface.node.String() + "/" + iface.key.String()
}

type l3OutInterfaceKey struct {
	Path       string
	PathType   string
	PathRef    string
	EncapType  string
	EncapValue int64
}

func (key l3OutInterfaceKey) String() string {
	selector := key.Path
	if key.PathRef != "" {
		selector = key.PathType + "." + key.PathRef
	}
	if key.EncapType == "" {
		return selector
	}
	encapsulation := key.EncapType + strconv.FormatInt(key.EncapValue, 10)
	if selector == "" {
		return encapsulation
	}
	return selector + "." + encapsulation
}

func parseL3OutInterfaceKey(collection, key string) (l3OutInterfaceKey, error) {
	var result l3OutInterfaceKey
	selector := key
	switch collection {
	case l3OutFloatingSVIInterfaces:
		result.PathType = "anchorNode"
		kind, value, err := parseL3OutEncapsulation(key)
		result.EncapType, result.EncapValue = kind, value
		return result, err
	case l3OutRoutedSubinterfaces, l3OutSVIInterfaces:
		suffix := strings.LastIndexByte(key, '.')
		if suffix < 0 {
			return result, errors.New("expected an encapsulation suffix, for example .vlan100 or .vxlan5000")
		}
		selector = key[:suffix]
		kind, value, err := parseL3OutEncapsulation(key[suffix+1:])
		if err != nil {
			return result, err
		}
		result.EncapType, result.EncapValue = kind, value
	case l3OutRoutedInterfaces:
		// Routed interfaces identify the path without an encapsulation suffix.
	default:
		return result, fmt.Errorf("unknown L3Out interface collection %q", collection)
	}

	if l3OutPhysicalInterfacePath.MatchString(selector) {
		result.PathType, result.Path = "port", selector
		return result, nil
	}
	pathType, ref, hasRef := strings.Cut(selector, ".")
	if !hasRef || (pathType != "pc" && pathType != "vpc") {
		return result, errors.New("expected a physical interface path such as eth1/2 or a port-channel interface reference")
	}
	if pathType == "vpc" && collection != l3OutSVIInterfaces {
		return result, errors.New("virtual port channels are supported only for SVIs")
	}
	if !l3OutInterfaceReference.MatchString(ref) {
		return result, fmt.Errorf("expected a lowercase UUID after %s.", pathType)
	}
	result.PathType, result.PathRef = pathType, ref
	return result, nil
}

func parseL3OutEncapsulation(key string) (string, int64, error) {
	var kind string
	var minValue, maxValue int64
	switch {
	case strings.HasPrefix(key, "vlan"):
		kind, minValue, maxValue = "vlan", 1, 4094
	case strings.HasPrefix(key, "vxlan"):
		kind, minValue, maxValue = "vxlan", 5000, 16777215
	default:
		return "", 0, errors.New("expected an encapsulation such as vlan100 or vxlan5000")
	}
	value, valid := l3OutPositiveDecimal(key[len(kind):])
	if !valid || value < minValue || value > maxValue {
		return "", 0, fmt.Errorf("%s encapsulation must be a decimal from %d through %d without leading zeros",
			strings.ToUpper(kind), minValue, maxValue)
	}
	return kind, value, nil
}

func l3OutReadInterface(
	collection string, value map[string]any, resolve L3OutPortChannelInterfaceResolver,
) (l3OutWireInterface, error) {
	iface := l3OutWireInterface{value: value}
	var err error
	iface.key.PathType, _, err = ndoapi.StringField(value, "pathType", ndoapi.RequiredNonEmptyField)
	if err != nil {
		return iface, err
	}
	switch iface.key.PathType {
	case "port":
		iface.key.Path, _, err = ndoapi.StringField(value, "path", ndoapi.RequiredNonEmptyField)
	case "pc", "vpc":
		iface.key.PathRef, _, err = ndoapi.StringField(value, "pathRef", ndoapi.RequiredNonEmptyField)
	case "anchorNode":
	default:
		return iface, fmt.Errorf("unsupported NDO interface path type %q", iface.key.PathType)
	}
	if err != nil {
		return iface, err
	}
	if collection != l3OutRoutedInterfaces {
		encap, _, err := ndoapi.MapField(value, "encap", ndoapi.RequiredField)
		if err != nil {
			return iface, err
		}
		iface.key.EncapType, _, err = ndoapi.StringField(encap, "encapType", ndoapi.RequiredNonEmptyField)
		if err != nil {
			return iface, err
		}
		iface.key.EncapValue, _, err = ndoapi.Int64Field(encap, "value", ndoapi.RequiredField)
		if err != nil {
			return iface, err
		}
	}
	parsed, err := parseL3OutInterfaceKey(collection, iface.key.String())
	if err != nil || parsed.PathType != iface.key.PathType {
		return iface, fmt.Errorf("unexpected NDO interface identity for %s", collection)
	}
	if iface.key.PathRef == "" {
		iface.node, err = l3OutWireNodeKey(value)
	} else {
		iface.node, iface.sideB, err = l3OutResolvePortChannelInterfaceNodes(iface.key, resolve)
	}
	return iface, err
}

func l3OutResolvePortChannelInterfaceNodes(
	key l3OutInterfaceKey, resolve L3OutPortChannelInterfaceResolver,
) (l3OutNodeKey, l3OutNodeKey, error) {
	if resolve == nil {
		return l3OutNodeKey{}, l3OutNodeKey{}, fmt.Errorf("cannot resolve the node for interface %q", key.String())
	}
	portChannelInterface, err := resolve(ndoapi.SitePolicyType(key.PathType), key.PathRef)
	if err != nil {
		return l3OutNodeKey{}, l3OutNodeKey{}, fmt.Errorf("resolve interface %q: %w", key.String(), err)
	}
	pod, node, sideB := portChannelInterface.PodID, portChannelInterface.NodeID, portChannelInterface.PeerNodeID
	if pod < 1 || node < 1 || (key.PathType == "vpc" && (sideB < 1 || node == sideB)) {
		return l3OutNodeKey{}, l3OutNodeKey{}, fmt.Errorf("interface %q resolved to invalid node topology", key.String())
	}
	a := l3OutNodeKey{Pod: pod, Node: node}
	if key.PathType == "vpc" {
		return a, l3OutNodeKey{Pod: pod, Node: sideB}, nil
	}
	return a, l3OutNodeKey{}, nil
}

func l3OutInterfaceSchemaFields() l3OutSchemaFields {
	fields := l3OutAddressFields()
	fields["pod_id"] = l3OutIntField("Resolved pod ID of the interface. For a VPC this identifies side A.", true)
	fields["node_id"] = l3OutIntField("Resolved node ID of the interface. For a VPC this identifies side A.", true)
	fields["path_type"] = l3OutStringField("NDO interface path type.", true)
	fields["interface_group"] = l3OutStringField("Name of an interface group on the L3Out.", false)
	fields["mac"] = l3OutStringField("MAC address of the interface.", false)
	fields["mtu"] = l3OutStringField("Interface MTU or inherit.", false)
	fields["bgp_peers"] = l3OutBGPPeersSchemaField()
	fields["target_dscp"] = l3OutField{
		resource: targetDSCPResourceAttribute("DSCP level of the interface."),
		dataSource: datasourceschema.StringAttribute{
			Computed: true, MarkdownDescription: "DSCP level of the interface.",
		},
	}
	return fields
}

func l3OutInterfacePathSchemaFields() l3OutSchemaFields {
	fields := l3OutInterfaceSchemaFields()
	fields["path"] = l3OutStringField("Physical path of the interface, when applicable.", true)
	fields["path_ref"] = l3OutStringField("Port-channel or virtual port-channel UUID, when applicable.", true)
	return fields
}

func l3OutAddressFields() l3OutSchemaFields {
	return l3OutSchemaFields{
		"ipv4_address":            l3OutStringField("IPv4 address of the interface.", false),
		"ipv6_address":            l3OutStringField("IPv6 address of the interface.", false),
		"ipv6_link_local_address": l3OutStringField("IPv6 link-local address of the interface.", false),
		"ipv6_dad":                l3OutBoolField("Enable IPv6 duplicate address detection."),
		"secondary_ips":           l3OutSecondaryIPsField(),
	}
}

func l3OutSecondaryIPsField() l3OutField {
	return l3OutMapField(
		"Secondary IPs keyed by address or address prefix. Omit to preserve addresses or set to {} to remove them.",
		l3OutSchemaFields{
			"address":      l3OutStringField("Secondary IP address derived from the map key.", true),
			"dhcp_relay":   l3OutBoolField("Enable DHCP relay for this secondary address."),
			"nd_ra_prefix": l3OutBoolField("Enable neighbor discovery router advertisement for this address."),
			"ipv6_dad":     l3OutBoolField("Enable IPv6 duplicate address detection."),
		}, mapvalidator.KeysAre(tfplugin.IPAddressOrPrefix(
			"Invalid L3Out secondary IP key",
			"Each secondary IP key must be an IPv4 or IPv6 address, optionally with a prefix length.",
		)),
	)
}

type l3OutInterfaceModel struct {
	InterfaceGroup types.String
	MAC            types.String
	MTU            types.String
	TargetDSCP     types.String
}

type l3OutInterfaceAddressesModel struct {
	IPv4Address          types.String
	IPv6Address          types.String
	IPv6LinkLocalAddress types.String
	IPv6DAD              types.Bool
}

type l3OutSecondaryIPModel struct {
	DHCPRelay  types.Bool
	NDRAPrefix types.Bool
	IPv6DAD    types.Bool
}

// Absent attributes and unknown objects supply null values when extracting their typed fields.
func l3OutInterfaceAttribute[T attr.Value](attributes map[string]attr.Value, name string) T {
	value, _ := attributes[name].(T)
	return value
}

func l3OutInterfaceFromTerraform(attributes map[string]attr.Value) l3OutInterfaceModel {
	return l3OutInterfaceModel{
		InterfaceGroup: l3OutInterfaceAttribute[types.String](attributes, "interface_group"),
		MAC:            l3OutInterfaceAttribute[types.String](attributes, "mac"),
		MTU:            l3OutInterfaceAttribute[types.String](attributes, "mtu"),
		TargetDSCP:     l3OutInterfaceAttribute[types.String](attributes, "target_dscp"),
	}
}

func l3OutInterfaceAddressesFromTerraform(attributes map[string]attr.Value) l3OutInterfaceAddressesModel {
	return l3OutInterfaceAddressesModel{
		IPv4Address:          l3OutInterfaceAttribute[types.String](attributes, "ipv4_address"),
		IPv6Address:          l3OutInterfaceAttribute[types.String](attributes, "ipv6_address"),
		IPv6LinkLocalAddress: l3OutInterfaceAttribute[types.String](attributes, "ipv6_link_local_address"),
		IPv6DAD:              l3OutInterfaceAttribute[types.Bool](attributes, "ipv6_dad"),
	}
}

func l3OutSecondaryIPFromTerraform(attributes map[string]attr.Value) l3OutSecondaryIPModel {
	return l3OutSecondaryIPModel{
		DHCPRelay:  l3OutInterfaceAttribute[types.Bool](attributes, "dhcp_relay"),
		NDRAPrefix: l3OutInterfaceAttribute[types.Bool](attributes, "nd_ra_prefix"),
		IPv6DAD:    l3OutInterfaceAttribute[types.Bool](attributes, "ipv6_dad"),
	}
}

func l3OutInterfaceObjectValue(objectType types.ObjectType, attributes map[string]attr.Value) (types.Object, error) {
	result, diagnostics := types.ObjectValue(objectType.AttrTypes, attributes)
	if diagnostics.HasError() {
		return types.Object{}, fmt.Errorf("convert L3Out interface settings: %s", diagnostics.Errors()[0].Detail())
	}
	return result, nil
}

func l3OutReadInterfaceAddresses(
	target map[string]attr.Value, objectType types.ObjectType, object map[string]any, field string,
	previous map[string]attr.Value,
) error {
	addresses, _, err := ndoapi.MapField(object, field, ndoapi.OptionalField)
	if err != nil {
		return err
	}
	ipv4, err := l3OutReadString(addresses, "primaryV4")
	if err != nil {
		return err
	}
	ipv6, err := l3OutReadString(addresses, "primaryV6")
	if err != nil {
		return err
	}
	dad, err := l3OutReadBool(addresses, "ipV6DAD", true)
	if err != nil {
		return err
	}
	linkLocal, err := l3OutReadString(addresses, "linkLocalV6")
	if err != nil {
		return err
	}
	target["ipv4_address"] = l3OutPreserveAddressClear(ipv4, previous, "ipv4_address")
	target["ipv6_address"] = l3OutPreserveAddressClear(ipv6, previous, "ipv6_address")
	target["ipv6_link_local_address"] = l3OutPreserveAddressClear(linkLocal, previous, "ipv6_link_local_address")
	target["ipv6_dad"] = dad
	return l3OutReadSecondary(target, objectType, addresses, l3OutInterfaceSecondaryIPs)
}

// NDO can omit a cleared address. Preserve a clear already represented in
// Terraform, but let a populated NDO value surface as drift.
func l3OutPreserveAddressClear(observed types.String, previous map[string]attr.Value, field string) types.String {
	prior, ok := previous[field].(types.String)
	if observed.IsNull() && ok && prior.Equal(types.StringValue("")) {
		return prior
	}
	return observed
}

func l3OutSetAddress(object map[string]any, field string, plan, config types.String) {
	value := l3OutConfiguredScalar(plan, config)
	if value.IsNull() || value.IsUnknown() || (value.ValueString() == "" && object[field] == nil) {
		return
	}
	object[field] = value.ValueString()
}

func l3OutApplyInterfaceAddresses(target map[string]any, field string, plan, config map[string]attr.Value) error {
	current, exists, err := ndoapi.MapField(target, field, ndoapi.OptionalField)
	if err != nil {
		return err
	}
	addresses := l3OutCloneObject(current)
	planned, configured := l3OutInterfaceAddressesFromTerraform(plan), l3OutInterfaceAddressesFromTerraform(config)
	l3OutSetAddress(addresses, "primaryV4", planned.IPv4Address, configured.IPv4Address)
	l3OutSetAddress(addresses, "primaryV6", planned.IPv6Address, configured.IPv6Address)
	l3OutSetAddress(addresses, "linkLocalV6", planned.IPv6LinkLocalAddress, configured.IPv6LinkLocalAddress)
	l3OutSetBool(addresses, "ipV6DAD", planned.IPv6DAD, configured.IPv6DAD, true)
	if err := l3OutApplySecondary(addresses, l3OutInterfaceSecondaryIPs, plan, config); err != nil {
		return err
	}
	if exists || len(addresses) > 0 {
		target[field] = addresses
	}
	return nil
}

func l3OutReadSecondary(
	target map[string]attr.Value, parentType types.ObjectType, object map[string]any, field string,
) error {
	items, err := l3OutSecondaryByAddress(object, field)
	if err != nil {
		return err
	}
	objectType := parentType.AttrTypes["secondary_ips"].(types.MapType).ElemType.(types.ObjectType)
	entries := make(map[string]attr.Value, len(items))
	for address, entry := range items {
		relay, err := l3OutReadBool(entry, "dhcpRelay", false)
		if err != nil {
			return err
		}
		dad, err := l3OutReadBool(entry, "ipV6DAD", true)
		if err != nil {
			return err
		}
		ra, err := l3OutReadBool(entry, "v6RAPrefix", false)
		if err != nil {
			return err
		}
		secondaryIP, err := l3OutInterfaceObjectValue(objectType, map[string]attr.Value{
			"address":      types.StringValue(address),
			"dhcp_relay":   relay,
			"nd_ra_prefix": ra,
			"ipv6_dad":     dad,
		})
		if err != nil {
			return err
		}
		entries[address] = secondaryIP
	}
	value, diagnostics := types.MapValue(objectType, entries)
	if diagnostics.HasError() {
		return fmt.Errorf("convert L3Out secondary addresses: %s", diagnostics.Errors()[0].Detail())
	}
	target["secondary_ips"] = value
	return nil
}

func l3OutApplySecondary(object map[string]any, field string, plan, config map[string]attr.Value) error {
	planned := l3OutInterfaceAttribute[types.Map](plan, "secondary_ips")
	configured := l3OutInterfaceAttribute[types.Map](config, "secondary_ips")
	if configured.IsUnknown() {
		configured = planned
		if configured.IsNull() || configured.IsUnknown() {
			return fmt.Errorf("secondary address membership is still unknown")
		}
	}
	if configured.IsNull() {
		return nil
	}
	existing, err := l3OutSecondaryByAddress(object, field)
	if err != nil {
		return err
	}
	plannedEntries, configuredEntries := planned.Elements(), configured.Elements()
	result := make([]any, 0, len(configuredEntries))
	for _, address := range slices.Sorted(maps.Keys(configuredEntries)) {
		planObject := l3OutInterfaceAttribute[types.Object](plannedEntries, address)
		configObject, ok := l3OutKnownMapObject(configuredEntries[address], planObject)
		if !ok {
			return fmt.Errorf("secondary address %q configuration is not known", address)
		}
		entry := l3OutCloneObject(existing[address])
		entry["address"] = address
		planned := l3OutSecondaryIPFromTerraform(planObject.Attributes())
		configured := l3OutSecondaryIPFromTerraform(configObject.Attributes())
		l3OutSetBool(entry, "dhcpRelay", planned.DHCPRelay, configured.DHCPRelay, false)
		l3OutSetBool(entry, "v6RAPrefix", planned.NDRAPrefix, configured.NDRAPrefix, false)
		l3OutSetBool(entry, "ipV6DAD", planned.IPv6DAD, configured.IPv6DAD, true)
		result = append(result, entry)
	}
	if len(result) > 0 || object[field] != nil {
		object[field] = result
	}
	return nil
}

func l3OutSecondaryByAddress(object map[string]any, field string) (map[string]map[string]any, error) {
	items, _, err := ndoapi.ListField(object, field, ndoapi.OptionalField)
	if err != nil {
		return nil, err
	}
	entries := make(map[string]map[string]any, len(items))
	for index, value := range items {
		entry, ok := value.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("unexpected %s entry at index %d", field, index)
		}
		address, _, err := ndoapi.StringField(entry, "address", ndoapi.RequiredNonEmptyField)
		if err != nil {
			return nil, err
		}
		if _, exists := entries[address]; exists {
			return nil, fmt.Errorf("NDO field %q contains a duplicate secondary address", field)
		}
		entries[address] = entry
	}
	return entries, nil
}

func (model *l3OutInterfaceModel) SetFromNDOObject(object map[string]any) error {
	var err error
	if model.InterfaceGroup, err = l3OutReadString(object, "group"); err != nil {
		return err
	}
	if model.MAC, err = l3OutReadString(object, "mac"); err != nil {
		return err
	}
	if model.MTU, err = l3OutReadString(object, "mtu"); err != nil {
		return err
	}
	model.TargetDSCP, err = l3OutReadString(object, "targetDscp")
	if err == nil && !model.TargetDSCP.IsNull() {
		model.TargetDSCP = types.StringValue(targetDSCPTranslation.ToSchema(model.TargetDSCP.ValueString()))
	}
	return err
}
