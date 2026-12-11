package models

import (
	"fmt"
	"maps"
	"slices"
	"strconv"

	"github.com/CiscoDevNet/terraform-provider-mso/internal/ndoapi"
	"github.com/CiscoDevNet/terraform-provider-mso/internal/tfplugin"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type l3OutInterfaceCollection struct {
	wire, terraform string
}

var l3OutNDOInterfaceCollections = []l3OutInterfaceCollection{
	{l3OutRoutedInterfaces, "routed_interfaces"},
	{l3OutRoutedSubinterfaces, "routed_subinterfaces"},
	{l3OutSVIInterfaces, "svi_interfaces"},
	{l3OutFloatingSVIInterfaces, "floating_svi_interfaces"},
}

func (collection l3OutInterfaceCollection) entriesFromNDOObject(
	object map[string]any, resolve L3OutPortChannelInterfaceResolver,
) ([]l3OutWireInterface, error) {
	items, _, err := ndoapi.ListField(object, collection.wire, ndoapi.OptionalField)
	if err != nil {
		return nil, err
	}
	entries := make([]l3OutWireInterface, 0, len(items))
	seen := make(map[string]bool, len(items))
	for index, item := range items {
		value, ok := item.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("%s[%d]: unexpected object type %T", collection.wire, index, item)
		}
		iface, err := l3OutReadInterface(collection.wire, value, resolve)
		if err != nil {
			return nil, fmt.Errorf("%s[%d]: %w", collection.wire, index, err)
		}
		iface.index = index
		identity := iface.identity()
		if seen[identity] {
			return nil, fmt.Errorf("%s[%d]: duplicate interface identity %q", collection.wire, index, identity)
		}
		seen[identity] = true
		entries = append(entries, iface)
	}
	return entries, nil
}

func l3OutInterfaceMap(collection, description string) l3OutField {
	var fields l3OutSchemaFields
	switch collection {
	case l3OutRoutedInterfaces:
		fields = l3OutRoutedInterfaceSchemaFields()
	case l3OutRoutedSubinterfaces:
		fields = l3OutRoutedSubinterfaceSchemaFields()
	case l3OutSVIInterfaces:
		fields = l3OutSVIInterfaceSchemaFields()
	case l3OutFloatingSVIInterfaces:
		fields = l3OutFloatingSVIInterfaceSchemaFields()
	}
	return l3OutMapField(description, fields, l3OutInterfaceKeyValidator(collection))
}

func l3OutInterfaceKeyValidator(collection string) validator.Map {
	return tfplugin.ValidateMapEntries(
		"Each interface key must use the path or reference and the encapsulation supported by its interface type.",
		func(key string, value attr.Value, entryPath path.Path, diagnostics *diag.Diagnostics) {
			parsed, err := parseL3OutInterfaceKey(collection, key)
			if err != nil {
				diagnostics.AddAttributeError(entryPath, "Invalid L3Out interface key", err.Error())
				return
			}
			object, ok := value.(types.Object)
			if !ok || object.IsNull() || object.IsUnknown() {
				return
			}
			fields := object.Attributes()
			if sideB, exists := fields["side_b"]; exists && !sideB.IsNull() && !sideB.IsUnknown() && parsed.PathType != "vpc" {
				diagnostics.AddAttributeError(
					entryPath.AtName("side_b"), "Invalid L3Out SVI side B",
					"Side-B settings require an SVI key starting with vpc.",
				)
			}
			if microBFD, exists := fields["micro_bfd"]; exists &&
				!microBFD.IsNull() && !microBFD.IsUnknown() && parsed.PathType != "pc" {
				diagnostics.AddAttributeError(
					entryPath.AtName("micro_bfd"), "Invalid L3Out micro-BFD",
					"Micro-BFD settings require a routed interface key starting with pc.",
				)
			}
		},
	)
}

func (collection l3OutInterfaceCollection) SetFromNDOObject(
	objectType types.ObjectType, iface l3OutWireInterface, previous map[string]attr.Value,
) (types.Object, error) {
	common := l3OutInterfaceModel{}
	if err := common.SetFromNDOObject(iface.value); err != nil {
		return types.Object{}, err
	}
	attributes := l3OutNullAttributes(objectType)
	attributes["pod_id"], attributes["node_id"] = types.Int64Value(iface.node.Pod), types.Int64Value(iface.node.Node)
	attributes["path_type"] = types.StringValue(iface.key.PathType)
	if iface.key.Path != "" {
		attributes["path"] = types.StringValue(iface.key.Path)
	}
	if iface.key.PathRef != "" {
		attributes["path_ref"] = types.StringValue(iface.key.PathRef)
	}
	attributes["interface_group"], attributes["mac"] = common.InterfaceGroup, common.MAC
	attributes["mtu"], attributes["target_dscp"] = common.MTU, common.TargetDSCP
	peers, err := l3OutBGPPeersFromNDO(iface.value, l3OutInterfaceAttribute[types.Map](previous, "bgp_peers"))
	if err != nil {
		return types.Object{}, err
	}
	attributes["bgp_peers"] = peers
	if err := l3OutReadInterfaceAddresses(attributes, objectType, iface.value, "addresses", previous); err != nil {
		return types.Object{}, err
	}

	switch collection.wire {
	case l3OutRoutedInterfaces:
		var model l3OutRoutedInterfaceModel
		err = model.SetFromNDOObject(objectType, iface, attributes)
	case l3OutRoutedSubinterfaces:
		var model l3OutRoutedSubinterfaceModel
		err = model.SetFromNDOObject(objectType, iface, attributes)
	case l3OutSVIInterfaces:
		var model l3OutSVIInterfaceModel
		sideB := l3OutInterfaceAttribute[types.Object](previous, "side_b")
		err = model.SetFromNDOObject(objectType, iface, attributes, sideB.Attributes())
	case l3OutFloatingSVIInterfaces:
		var model l3OutFloatingSVIInterfaceModel
		paths := l3OutInterfaceAttribute[types.Object](previous, "path_attributes")
		err = model.SetFromNDOObject(objectType, iface, attributes, paths)
	default:
		err = fmt.Errorf("unknown L3Out interface collection %q", collection.wire)
	}
	if err != nil {
		return types.Object{}, err
	}
	return l3OutInterfaceObjectValue(objectType, attributes)
}

func (collection l3OutInterfaceCollection) ToPayload(
	iface l3OutWireInterface, original map[string]any, plan, config map[string]attr.Value, previousPeers types.Map,
) (map[string]any, error) {
	value := l3OutCloneObject(original)
	if original == nil {
		value["pathType"] = iface.key.PathType
		if iface.key.PathRef == "" {
			value["podID"], value["nodeID"] = strconv.FormatInt(iface.node.Pod, 10), strconv.FormatInt(iface.node.Node, 10)
		}
		if iface.key.Path != "" {
			value["path"] = iface.key.Path
		}
		if iface.key.PathRef != "" {
			value["pathRef"] = iface.key.PathRef
		}
		if iface.key.EncapType != "" {
			value["encap"] = map[string]any{"encapType": iface.key.EncapType, "value": iface.key.EncapValue}
		}
		value["addresses"] = map[string]any{}
	}

	planned, configured := l3OutInterfaceFromTerraform(plan), l3OutInterfaceFromTerraform(config)
	l3OutSetString(value, "group", planned.InterfaceGroup, configured.InterfaceGroup, nil)
	l3OutSetString(value, "mac", planned.MAC, configured.MAC, nil)
	l3OutSetString(value, "mtu", planned.MTU, configured.MTU, nil)
	l3OutSetString(value, "targetDscp", planned.TargetDSCP, configured.TargetDSCP, targetDSCPTranslation.ToAPI)
	if err := l3OutApplyInterfaceAddresses(value, "addresses", plan, config); err != nil {
		return nil, err
	}
	if err := l3OutApplyBGPPeers(value, l3OutInterfaceAttribute[types.Map](plan, "bgp_peers"),
		l3OutInterfaceAttribute[types.Map](config, "bgp_peers"), previousPeers); err != nil {
		return nil, err
	}

	var err error
	switch collection.wire {
	case l3OutRoutedInterfaces:
		model := l3OutRoutedInterfaceFromTerraform(plan)
		err = model.ToPayload(value, iface.key.PathType, l3OutRoutedInterfaceFromTerraform(config))
	case l3OutRoutedSubinterfaces:
		model := l3OutRoutedSubinterfaceFromTerraform(plan)
		err = model.ToPayload(value, l3OutRoutedSubinterfaceFromTerraform(config))
	case l3OutSVIInterfaces:
		model := l3OutSVIInterfaceFromTerraform(plan)
		err = model.ToPayload(value, original == nil, iface.key.PathType, l3OutSVIInterfaceFromTerraform(config))
	case l3OutFloatingSVIInterfaces:
		model := l3OutFloatingSVIInterfaceFromTerraform(plan)
		err = model.ToPayload(value, original == nil, l3OutFloatingSVIInterfaceFromTerraform(config))
	default:
		err = fmt.Errorf("unknown L3Out interface collection %q", collection.wire)
	}
	if err != nil {
		return nil, err
	}
	return value, nil
}

func (collection l3OutInterfaceCollection) planEntries(
	desired *l3OutHierarchy, current l3OutHierarchy, plan, config L3OutNodesModel, previousNodes types.Map,
	resolve L3OutPortChannelInterfaceResolver, diagnostics *diag.Diagnostics,
) {
	currentByID := make(map[string]l3OutWireInterface)
	currentByNode := make(map[l3OutNodeKey][]l3OutWireInterface)
	priorNodes := previousNodes.Elements()
	for _, iface := range current.interfaces[collection.wire] {
		currentByID[iface.identity()] = iface
		currentByNode[iface.node] = append(currentByNode[iface.node], iface)
	}
	seen := make(map[string]bool)
	for _, node := range slices.SortedFunc(maps.Keys(desired.nodes), compareL3OutNodeKeys) {
		nodePath := path.Root("nodes").AtMapKey(node.String()).AtName(collection.terraform)
		plannedNode, configuredNode := plan[node], config[node]
		previousNode := l3OutInterfaceAttribute[types.Object](priorNodes, node.String())
		previousInterfaces := l3OutInterfaceAttribute[types.Map](previousNode.Attributes(), collection.terraform).Elements()
		plannedInterfaces := *plannedNode.interfaceMap(collection)
		configuredInterfaces := *configuredNode.interfaceMap(collection)
		if configuredInterfaces.IsNull() {
			for _, iface := range currentByNode[node] {
				l3OutAddDesiredInterface(desired, collection.wire, iface, nodePath, seen, diagnostics)
			}
			continue
		}
		if configuredInterfaces.IsUnknown() {
			configuredInterfaces = plannedInterfaces
		}
		if configuredInterfaces.IsUnknown() || configuredInterfaces.IsNull() {
			diagnostics.AddAttributeError(nodePath, "Unresolved L3Out interfaces", "Interface membership must be known.")
			continue
		}
		plannedEntries, configuredEntries := plannedInterfaces.Elements(), configuredInterfaces.Elements()
		for _, key := range slices.Sorted(maps.Keys(configuredEntries)) {
			ifacePath := nodePath.AtMapKey(key)
			selector, err := parseL3OutInterfaceKey(collection.wire, key)
			if err != nil {
				diagnostics.AddAttributeError(ifacePath, "Invalid L3Out interface identity", err.Error())
				continue
			}
			iface := l3OutWireInterface{node: node, key: selector}
			if selector.PathRef != "" {
				owner, sideB, err := l3OutResolvePortChannelInterfaceNodes(selector, resolve)
				if err != nil {
					diagnostics.AddAttributeError(ifacePath, "Unable to resolve L3Out interface", err.Error())
					continue
				}
				if owner != node {
					diagnostics.AddAttributeError(
						ifacePath, "L3Out interface is under the wrong node",
						fmt.Sprintf("The interface resolves to node %q.", owner.String()),
					)
					continue
				}
				iface.sideB = sideB
			}
			planObject, _ := plannedEntries[key].(types.Object)
			configObject, ok := l3OutKnownMapObject(configuredEntries[key], planObject)
			if !ok {
				diagnostics.AddAttributeError(ifacePath, "Unresolved L3Out interface", "The interface settings must be known.")
				continue
			}
			base := currentByID[iface.identity()]
			previousInterface := l3OutInterfaceAttribute[types.Object](previousInterfaces, key)
			previousPeers := l3OutInterfaceAttribute[types.Map](previousInterface.Attributes(), "bgp_peers")
			value, err := collection.ToPayload(
				iface, base.value, planObject.Attributes(), configObject.Attributes(), previousPeers,
			)
			if err != nil {
				diagnostics.AddAttributeError(ifacePath, "Invalid L3Out interface settings", err.Error())
				continue
			}
			iface.value = value
			l3OutAddDesiredInterface(desired, collection.wire, iface, ifacePath, seen, diagnostics)
		}
	}
}

func l3OutAddDesiredInterface(
	desired *l3OutHierarchy, collection string, iface l3OutWireInterface, ifacePath path.Path,
	seen map[string]bool, diagnostics *diag.Diagnostics,
) {
	identity := iface.identity()
	if seen[identity] {
		diagnostics.AddAttributeError(
			ifacePath, "Duplicate L3Out interface", "This interface is already declared on the L3Out.",
		)
		return
	}
	seen[identity] = true
	desired.interfaces[collection] = append(desired.interfaces[collection], iface)
}

func (collection l3OutInterfaceCollection) AddPatchOperations(
	operations *ndoapi.PatchOperations, resolved ndoapi.ResolvedObject,
	current, desired []l3OutWireInterface,
) error {
	prefix := resolved.PatchPath() + "/" + collection.wire
	_, exists, err := ndoapi.ListField(resolved.Object, collection.wire, ndoapi.OptionalField)
	if err != nil {
		return err
	}
	byID := make(map[string]l3OutWireInterface, len(current))
	for _, iface := range current {
		byID[iface.identity()] = iface
	}
	seen := make(map[string]bool, len(desired))
	additions := make([]any, 0)
	for _, next := range desired {
		id := next.identity()
		seen[id] = true
		old, found := byID[id]
		if !found {
			additions = append(additions, next.value)
			continue
		}
		entryPath := fmt.Sprintf("%s/%d", prefix, old.index)
		if err := patchL3OutWireObject(operations, entryPath, old.value, next.value); err != nil {
			return fmt.Errorf("%s interface %q: %w", collection.wire, id, err)
		}
	}
	l3OutAppendEntries(operations, prefix, collection.wire, exists, additions)

	for i := len(current) - 1; i >= 0; i-- {
		old := current[i]
		if seen[old.identity()] {
			continue
		}
		operations.Append(ndoapi.NewRemovePatchPayload(fmt.Sprintf("%s/%d", prefix, old.index)))
	}
	return nil
}
