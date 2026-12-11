package models

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/CiscoDevNet/terraform-provider-mso/internal/ndoapi"
	"github.com/CiscoDevNet/terraform-provider-mso/internal/tfplugin"
	"github.com/hashicorp/terraform-plugin-framework-validators/mapvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const l3OutPathSecondaryIPs = "secondaryAddresses"

var l3OutVMMProviders = map[string]string{
	"cloudfoundry": "CloudFoundry",
	"kubernetes":   "Kubernetes",
	"microsoft":    "Microsoft",
	"nutanix":      "Nutanix",
	"openshift":    "OpenShift",
	"openstack":    "OpenStack",
	"redhat":       "Redhat",
	"vmware":       "VMware",
}

func l3OutPathFields() l3OutSchemaFields {
	providers := make(l3OutSchemaFields, len(l3OutVMMProviders))
	for provider := range l3OutVMMProviders {
		providers[provider] = l3OutDomainMap("VMM path attributes keyed by domain name.")
	}
	return l3OutSchemaFields{
		"physical": l3OutDomainMap("Physical path attributes keyed by domain name."),
		"vmm":      l3OutObjectField("VMM path attributes grouped by provider.", providers),
	}
}

func l3OutDomainMap(description string) l3OutField {
	return l3OutMapField(description, l3OutDomainFields(), mapvalidator.KeysAre(stringvalidator.LengthAtLeast(1)))
}

func l3OutPathAttributesField() l3OutField {
	field := l3OutObjectField(
		"Floating SVI path attributes grouped by domain type and VMM provider.", l3OutPathFields(),
	)
	resource := field.resource.(schema.SingleNestedAttribute)
	// The physical and VMM branches describe one NDO collection. Omitting a
	// branch in a configured object removes its members from that collection.
	resource.PlanModifiers = []planmodifier.Object{tfplugin.EmptyOmittedMapsInConfiguredObject()}
	field.resource = resource
	return field
}

func l3OutDomainFields() l3OutSchemaFields {
	return l3OutSchemaFields{
		"domain_type":         l3OutStringField("Domain type resolved from the path attributes.", true),
		"domain_provider":     l3OutStringField("VMM provider, when applicable.", true),
		"domain":              l3OutStringField("Domain name resolved from the path attributes.", true),
		"ipv4_address":        l3OutStringField("IPv4 address for this domain.", false),
		"ipv6_address":        l3OutStringField("IPv6 address for this domain.", false),
		"forged_transmit":     l3OutBoolField("Allow forged transmit for this domain."),
		"mac_address_change":  l3OutBoolField("Allow MAC address changes for this domain."),
		"promiscuous_mode":    l3OutBoolField("Allow promiscuous mode for this domain."),
		"enhanced_lag_policy": l3OutStringField("Name of the enhanced LAG policy in this VMM domain.", false),
		"secondary_ips":       l3OutSecondaryIPsField(),
	}
}

type l3OutDomainKey struct {
	branch, provider, name string
}

type l3OutPathRow struct {
	key   l3OutDomainKey
	value map[string]any
}

type l3OutPathSettings struct {
	ipv4Address       types.String
	ipv6Address       types.String
	forgedTransmit    types.Bool
	macAddressChange  types.Bool
	promiscuousMode   types.Bool
	enhancedLAGPolicy types.String
}

func (key l3OutDomainKey) wireNames() (string, string, error) {
	if key.name == "" {
		return "", "", fmt.Errorf("a floating SVI domain name cannot be empty")
	}
	if key.branch == "physical" {
		return "physicalDomain", "uni/phys-" + key.name, nil
	}
	if key.branch == "vmm" {
		if provider, ok := l3OutVMMProviders[key.provider]; ok {
			return "vmmDomain", "uni/vmmp-" + provider + "/dom-" + key.name, nil
		}
	}
	return "", "", fmt.Errorf("unsupported floating SVI domain type or provider")
}

func l3OutReadDomainKey(object map[string]any) (l3OutDomainKey, error) {
	var key l3OutDomainKey
	kind, _, err := ndoapi.StringField(object, "domainType", ndoapi.RequiredNonEmptyField)
	if err != nil {
		return key, err
	}
	dn, _, err := ndoapi.StringField(object, "domain", ndoapi.RequiredNonEmptyField)
	if err != nil {
		return key, err
	}
	if kind == "physicalDomain" {
		name, found := strings.CutPrefix(dn, "uni/phys-")
		if found && name != "" {
			return l3OutDomainKey{branch: "physical", name: name}, nil
		}
	}
	if kind == "vmmDomain" {
		rest, found := strings.CutPrefix(dn, "uni/vmmp-")
		provider, name, split := strings.Cut(rest, "/dom-")
		if found && split && name != "" {
			for label, wire := range l3OutVMMProviders {
				if provider == wire {
					return l3OutDomainKey{branch: "vmm", provider: label, name: name}, nil
				}
			}
		}
	}
	return key, fmt.Errorf("NDO floating SVI path contains an unsupported domain identity")
}

func l3OutReadPathRows(object map[string]any) ([]l3OutPathRow, bool, error) {
	items, exists, err := ndoapi.ListField(object, "floatingPathAttributes", ndoapi.OptionalField)
	if err != nil {
		return nil, false, err
	}
	rows := make([]l3OutPathRow, 0, len(items))
	domains := make(map[l3OutDomainKey]struct{}, len(items))
	for index, item := range items {
		entry, ok := item.(map[string]any)
		if !ok {
			return nil, false, fmt.Errorf("unexpected floatingPathAttributes entry at index %d", index)
		}
		key, err := l3OutReadDomainKey(entry)
		if err != nil {
			return nil, false, fmt.Errorf("floatingPathAttributes[%d]: %w", index, err)
		}
		if _, duplicate := domains[key]; duplicate {
			return nil, false, fmt.Errorf("NDO floating SVI path contains a duplicate domain")
		}
		domains[key] = struct{}{}
		rows = append(rows, l3OutPathRow{key: key, value: entry})
	}
	return rows, exists, nil
}

func (settings *l3OutPathSettings) SetFromNDOObject(object map[string]any) error {
	var err error
	if settings.enhancedLAGPolicy, err = l3OutReadString(object, "enhancedLagPolicy"); err != nil {
		return err
	}
	if settings.forgedTransmit, err = l3OutReadBool(object, "forgedTransmit", true); err != nil {
		return err
	}
	if settings.ipv4Address, err = l3OutReadString(object, "primaryAddressV4"); err != nil {
		return err
	}
	if settings.ipv6Address, err = l3OutReadString(object, "primaryAddressV6"); err != nil {
		return err
	}
	if settings.macAddressChange, err = l3OutReadBool(object, "macAddrChange", true); err != nil {
		return err
	}
	settings.promiscuousMode, err = l3OutReadBool(object, "promiscuousMode", true)
	return err
}

func l3OutPathSettingsFromTerraform(attributes map[string]attr.Value) l3OutPathSettings {
	var settings l3OutPathSettings
	settings.ipv4Address, _ = attributes["ipv4_address"].(types.String)
	settings.ipv6Address, _ = attributes["ipv6_address"].(types.String)
	settings.forgedTransmit, _ = attributes["forged_transmit"].(types.Bool)
	settings.macAddressChange, _ = attributes["mac_address_change"].(types.Bool)
	settings.promiscuousMode, _ = attributes["promiscuous_mode"].(types.Bool)
	settings.enhancedLAGPolicy, _ = attributes["enhanced_lag_policy"].(types.String)
	return settings
}

func l3OutReadPathAttributes(
	object map[string]any, objectType types.ObjectType, previous types.Object,
) (types.Object, error) {
	rows, _, err := l3OutReadPathRows(object)
	if err != nil {
		return types.Object{}, err
	}

	physicalType := objectType.AttrTypes["physical"].(types.MapType)
	vmmType := objectType.AttrTypes["vmm"].(types.ObjectType)
	physical := make(map[string]attr.Value)
	providers := make(map[string]map[string]attr.Value)
	previousAttributes := previous.Attributes()
	previousPhysical := l3OutInterfaceAttribute[types.Map](previousAttributes, "physical")
	previousVMM := l3OutInterfaceAttribute[types.Object](previousAttributes, "vmm").Attributes()
	for index, row := range rows {
		key := row.key
		target := physical
		itemType := physicalType.ElemType.(types.ObjectType)
		previousDomains := previousPhysical
		if key.branch == "vmm" {
			target = providers[key.provider]
			if target == nil {
				target = make(map[string]attr.Value)
				providers[key.provider] = target
			}
			itemType = vmmType.AttrTypes[key.provider].(types.MapType).ElemType.(types.ObjectType)
			previousDomains = l3OutInterfaceAttribute[types.Map](previousVMM, key.provider)
		}
		var settings l3OutPathSettings
		if err := settings.SetFromNDOObject(row.value); err != nil {
			return types.Object{}, fmt.Errorf("floatingPathAttributes[%d]: %w", index, err)
		}
		previousPaths := previousDomains.Elements()
		previousSettings := l3OutInterfaceAttribute[types.Object](previousPaths, key.name).Attributes()
		result := map[string]attr.Value{
			"domain_type":         types.StringValue(key.branch),
			"domain_provider":     types.StringNull(),
			"domain":              types.StringValue(key.name),
			"ipv4_address":        l3OutPreserveAddressClear(settings.ipv4Address, previousSettings, "ipv4_address"),
			"ipv6_address":        l3OutPreserveAddressClear(settings.ipv6Address, previousSettings, "ipv6_address"),
			"forged_transmit":     settings.forgedTransmit,
			"mac_address_change":  settings.macAddressChange,
			"promiscuous_mode":    settings.promiscuousMode,
			"enhanced_lag_policy": settings.enhancedLAGPolicy,
		}
		if key.provider != "" {
			result["domain_provider"] = types.StringValue(key.provider)
		}
		if err := l3OutReadSecondary(result, itemType, row.value, l3OutPathSecondaryIPs); err != nil {
			return types.Object{}, fmt.Errorf("floatingPathAttributes[%d]: %w", index, err)
		}
		target[key.name] = types.ObjectValueMust(itemType.AttrTypes, result)
	}

	vmm := make(map[string]attr.Value, len(vmmType.AttrTypes))
	for label, providerType := range vmmType.AttrTypes {
		vmm[label] = types.MapValueMust(providerType.(types.MapType).ElemType, providers[label])
	}
	return types.ObjectValueMust(objectType.AttrTypes, map[string]attr.Value{
		"physical": types.MapValueMust(physicalType.ElemType, physical),
		"vmm":      types.ObjectValueMust(vmmType.AttrTypes, vmm),
	}), nil
}

// Preserve omitted fields on each retained domain and replace membership with
// the set of configured domain keys. The VMM provider branches share one NDO
// array with the physical branches.
func l3OutApplyPathAttributes(object map[string]any, planned, config types.Object) error {
	configured := l3OutConfiguredScalar(planned, config)
	if configured.IsNull() {
		return nil
	}
	rows, exists, err := l3OutReadPathRows(object)
	if err != nil {
		return err
	}
	existing := make(map[l3OutDomainKey]map[string]any, len(rows))
	for _, row := range rows {
		existing[row.key] = row.value
	}

	plannedAttributes, configuredAttributes := planned.Attributes(), configured.Attributes()
	physical, _ := plannedAttributes["physical"].(types.Map)
	physicalConfig, _ := configuredAttributes["physical"].(types.Map)
	physicalPaths, err := l3OutApplyPathMap(existing, physical, physicalConfig, "physical", "")
	if err != nil {
		return err
	}
	result := append(make([]any, 0, len(rows)), physicalPaths...)
	vmm, _ := plannedAttributes["vmm"].(types.Object)
	vmmConfig, _ := configuredAttributes["vmm"].(types.Object)
	if vmmConfig.IsUnknown() {
		vmmConfig = vmm
		if vmmConfig.IsUnknown() || vmmConfig.IsNull() {
			return fmt.Errorf("floating SVI VMM domain membership is still unknown")
		}
	}
	plannedProviders, configuredProviders := vmm.Attributes(), vmmConfig.Attributes()
	for _, provider := range slices.Sorted(maps.Keys(configuredProviders)) {
		domains, _ := plannedProviders[provider].(types.Map)
		domainConfig, _ := configuredProviders[provider].(types.Map)
		providerPaths, err := l3OutApplyPathMap(existing, domains, domainConfig, "vmm", provider)
		if err != nil {
			return err
		}
		result = append(result, providerPaths...)
	}
	if exists || len(result) > 0 {
		object["floatingPathAttributes"] = result
	}
	return nil
}

func l3OutApplyPathMap(
	existing map[l3OutDomainKey]map[string]any, planned, configured types.Map, branch, provider string,
) ([]any, error) {
	if configured.IsUnknown() {
		configured = planned
		if configured.IsNull() || configured.IsUnknown() {
			return nil, fmt.Errorf("floating SVI %s domain membership is still unknown", branch)
		}
	}
	if configured.IsNull() {
		return nil, nil
	}
	plannedEntries, configuredEntries := planned.Elements(), configured.Elements()
	result := make([]any, 0, len(configuredEntries))
	for _, name := range slices.Sorted(maps.Keys(configuredEntries)) {
		key := l3OutDomainKey{branch: branch, provider: provider, name: name}
		domainType, domain, err := key.wireNames()
		if err != nil {
			return nil, err
		}
		planObject, _ := plannedEntries[name].(types.Object)
		configObject, ok := l3OutKnownMapObject(configuredEntries[name], planObject)
		if !ok {
			return nil, fmt.Errorf("floating SVI domain %q configuration is not known", name)
		}
		planAttributes, configAttributes := planObject.Attributes(), configObject.Attributes()
		settings := l3OutPathSettingsFromTerraform(planAttributes)
		payload := settings.ToPayload(l3OutPathSettingsFromTerraform(configAttributes), existing[key])
		payload["domainType"], payload["domain"] = domainType, domain
		if err := l3OutApplySecondary(payload, l3OutPathSecondaryIPs, planAttributes, configAttributes); err != nil {
			return nil, err
		}
		result = append(result, payload)
	}
	return result, nil
}

func (settings l3OutPathSettings) ToPayload(config l3OutPathSettings, existing map[string]any) map[string]any {
	payload := l3OutCloneObject(existing)
	l3OutSetAddress(payload, "primaryAddressV4", settings.ipv4Address, config.ipv4Address)
	l3OutSetAddress(payload, "primaryAddressV6", settings.ipv6Address, config.ipv6Address)
	l3OutSetBool(payload, "forgedTransmit", settings.forgedTransmit, config.forgedTransmit, true)
	l3OutSetBool(payload, "macAddrChange", settings.macAddressChange, config.macAddressChange, true)
	l3OutSetBool(payload, "promiscuousMode", settings.promiscuousMode, config.promiscuousMode, true)
	l3OutSetString(payload, "enhancedLagPolicy", settings.enhancedLAGPolicy, config.enhancedLAGPolicy, nil)
	return payload
}
