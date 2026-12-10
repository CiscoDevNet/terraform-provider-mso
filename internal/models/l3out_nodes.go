package models

import (
	"context"
	"fmt"
	"maps"
	"reflect"
	"slices"

	"github.com/CiscoDevNet/terraform-provider-mso/internal/ndoapi"
	"github.com/CiscoDevNet/terraform-provider-mso/internal/tfplugin"
	"github.com/hashicorp/terraform-plugin-framework-validators/mapvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	datasourceschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/mapplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

// L3OutPortChannelInterfaceResolver resolves a PC or VPC interface UUID within one site.
type L3OutPortChannelInterfaceResolver func(
	policyType ndoapi.SitePolicyType, uuid string,
) (SitePortChannelInterfaceModel, error)

type l3OutWireNode struct {
	value map[string]any
	index int
}

type l3OutHierarchy struct {
	nodes      map[l3OutNodeKey]l3OutWireNode
	interfaces map[string][]l3OutWireInterface
}

func readL3OutHierarchy(object map[string]any, resolve L3OutPortChannelInterfaceResolver) (l3OutHierarchy, error) {
	result := l3OutHierarchy{
		nodes:      make(map[l3OutNodeKey]l3OutWireNode),
		interfaces: make(map[string][]l3OutWireInterface, len(l3OutNDOInterfaceCollections)),
	}
	nodes, _, err := ndoapi.ListField(object, "nodes", ndoapi.OptionalField)
	if err != nil {
		return result, err
	}
	for index, item := range nodes {
		value, ok := item.(map[string]any)
		if !ok {
			return result, fmt.Errorf("nodes[%d]: unexpected object type %T", index, item)
		}
		key, err := l3OutWireNodeKey(value)
		if err != nil {
			return result, fmt.Errorf("nodes[%d]: %w", index, err)
		}
		if _, duplicate := result.nodes[key]; duplicate {
			return result, fmt.Errorf("NDO L3Out contains duplicate node %q", key.String())
		}
		result.nodes[key] = l3OutWireNode{value: value, index: index}
	}

	for _, collection := range l3OutNDOInterfaceCollections {
		entries, err := collection.entriesFromNDOObject(object, resolve)
		if err != nil {
			return result, err
		}
		if len(entries) > 0 {
			result.interfaces[collection.wire] = entries
		}
	}
	return result, nil
}

// L3OutNodesModel represents the aggregate node collection. Nil configuration
// leaves membership unmanaged, while an empty map clears it.
type L3OutNodesModel map[l3OutNodeKey]l3OutNodeModel

// SetFromNDOObject projects the NDO arrays into the same node map on the
// resource and the data source.
func (nodes *L3OutNodesModel) SetFromNDOObject(
	object map[string]any, previous types.Map, resolve L3OutPortChannelInterfaceResolver, diagnostics *diag.Diagnostics,
) error {
	hierarchy, err := readL3OutHierarchy(object, resolve)
	if err != nil {
		return err
	}
	result := make(L3OutNodesModel, len(hierarchy.nodes))
	for key, entry := range hierarchy.nodes {
		var node l3OutNodeModel
		if err := node.SetFromNDOObject(entry.value, key); err != nil {
			return fmt.Errorf("node %q: %w", key, err)
		}
		result[key] = node
	}

	objectType := l3OutNodeObjectType().(types.ObjectType)
	previousNodes := previous.Elements()
	for _, collection := range l3OutNDOInterfaceCollections {
		nested := objectType.AttrTypes[collection.terraform].(types.MapType)
		ifaceType := nested.ElemType.(types.ObjectType)
		interfaces := make(map[l3OutNodeKey]map[string]attr.Value)
		for _, iface := range hierarchy.interfaces[collection.wire] {
			if _, found := result[iface.node]; !found {
				return fmt.Errorf("interface %q references missing node %q", iface.key, iface.node)
			}
			previousNode := l3OutInterfaceAttribute[types.Object](previousNodes, iface.node.String())
			previousInterfaces := l3OutInterfaceAttribute[types.Map](previousNode.Attributes(), collection.terraform)
			previousInterface := l3OutInterfaceAttribute[types.Object](previousInterfaces.Elements(), iface.key.String())
			decoded, err := collection.SetFromNDOObject(ifaceType, iface, previousInterface.Attributes())
			if err != nil {
				return fmt.Errorf("interface %q: %w", iface.key, err)
			}
			if interfaces[iface.node] == nil {
				interfaces[iface.node] = make(map[string]attr.Value)
			}
			interfaces[iface.node][iface.key.String()] = decoded
		}
		for key, node := range result {
			value, conversionDiagnostics := types.MapValue(ifaceType, interfaces[key])
			diagnostics.Append(conversionDiagnostics...)
			if diagnostics.HasError() {
				return nil
			}
			*node.interfaceMap(collection) = value
			result[key] = node
		}
	}

	*nodes = result
	return nil
}

func (nodes L3OutNodesModel) TerraformValue(ctx context.Context, diagnostics *diag.Diagnostics) types.Map {
	objectType := l3OutNodeObjectType()
	if nodes == nil {
		return types.MapNull(objectType)
	}
	entries := make(map[string]l3OutNodeModel, len(nodes))
	for key, node := range nodes {
		entries[key.String()] = node
	}
	value, conversionDiagnostics := types.MapValueFrom(ctx, objectType, entries)
	diagnostics.Append(conversionDiagnostics...)
	return value
}

func l3OutNodesDataSourceValue(nodes types.Map, diagnostics *diag.Diagnostics) types.Map {
	nodeType := l3OutNodesDataSourceAttribute().NestedObject.Type().(types.ObjectType)
	return l3OutProjectObjectMap(nodes, nodeType, diagnostics, func(node map[string]attr.Value) {
		for _, collection := range l3OutNDOInterfaceCollections {
			interfaceType := nodeType.AttrTypes[collection.terraform].(types.MapType).ElemType.(types.ObjectType)
			interfaces := l3OutInterfaceAttribute[types.Map](node, collection.terraform)
			node[collection.terraform] = l3OutProjectObjectMap(
				interfaces, interfaceType, diagnostics,
				func(iface map[string]attr.Value) {
					peers := l3OutInterfaceAttribute[types.Map](iface, "bgp_peers")
					iface["bgp_peers"] = l3OutBGPPeersDataSourceValue(peers, diagnostics)
				},
			)
		}
	})
}

func l3OutProjectObjectMap(
	value types.Map, objectType types.ObjectType, diagnostics *diag.Diagnostics, project func(map[string]attr.Value),
) types.Map {
	if value.IsNull() {
		return types.MapNull(objectType)
	}
	if value.IsUnknown() {
		return types.MapUnknown(objectType)
	}
	entries := value.Elements()
	projected := make(map[string]attr.Value, len(entries))
	for key, item := range entries {
		attributes := item.(types.Object).Attributes()
		project(attributes)
		object, conversion := types.ObjectValue(objectType.AttrTypes, attributes)
		diagnostics.Append(conversion...)
		projected[key] = object
	}
	result, conversion := types.MapValue(objectType, projected)
	diagnostics.Append(conversion...)
	return result
}

// ToPayload flattens the configured hierarchy for an L3Out create.
func (nodes L3OutNodesModel) ToPayload(
	configuration L3OutNodesModel, resolve L3OutPortChannelInterfaceResolver, diagnostics *diag.Diagnostics,
) map[string]any {
	if configuration == nil {
		return nil
	}
	final, ok := nodes.desiredHierarchy(l3OutHierarchy{}, configuration, types.Map{}, resolve, diagnostics)
	if !ok {
		return nil
	}
	wireNodes := make([]map[string]any, 0, len(final.nodes))
	for _, key := range slices.SortedFunc(maps.Keys(final.nodes), compareL3OutNodeKeys) {
		wireNodes = append(wireNodes, final.nodes[key].value)
	}
	payload := map[string]any{"nodes": wireNodes}
	for _, collection := range l3OutNDOInterfaceCollections {
		ifaces := final.interfaces[collection.wire]
		if len(ifaces) == 0 {
			continue
		}
		items := make([]map[string]any, 0, len(ifaces))
		for _, iface := range ifaces {
			items = append(items, iface.value)
		}
		payload[collection.wire] = items
	}
	return payload
}

func compareL3OutNodeKeys(a, b l3OutNodeKey) int {
	if a.Pod < b.Pod || (a.Pod == b.Pod && a.Node < b.Node) {
		return -1
	}
	if a == b {
		return 0
	}
	return 1
}

// L3OutNodesFromTerraform decodes planned and configured node settings. The
// configured collection controls membership even when the plan has readback.
func L3OutNodesFromTerraform(
	ctx context.Context, plan, config types.Map, diagnostics *diag.Diagnostics,
) (L3OutNodesModel, L3OutNodesModel) {
	if config.IsNull() {
		return nil, nil
	}
	if config.IsUnknown() {
		config = plan
	}
	if config.IsUnknown() || config.IsNull() {
		diagnostics.AddAttributeError(path.Root("nodes"), "Unresolved L3Out nodes", "Node membership must be known.")
		return nil, nil
	}
	plannedNodes, configuredNodes := plan.Elements(), config.Elements()
	plannedResult := make(L3OutNodesModel, len(configuredNodes))
	configuredResult := make(L3OutNodesModel, len(configuredNodes))
	for _, name := range slices.Sorted(maps.Keys(configuredNodes)) {
		nodePath := path.Root("nodes").AtMapKey(name)
		key, err := parseL3OutNodeKey(name)
		if err != nil {
			diagnostics.AddAttributeError(nodePath, "Invalid L3Out node identity", err.Error())
			continue
		}
		planned, _ := plannedNodes[name].(types.Object)
		configured, ok := l3OutKnownMapObject(configuredNodes[name], planned)
		if !ok {
			diagnostics.AddAttributeError(nodePath, "Unresolved L3Out node", "The node settings must be known.")
			continue
		}
		var plannedNode, configuredNode l3OutNodeModel
		var conversionDiagnostics diag.Diagnostics
		if !planned.IsNull() && !planned.IsUnknown() {
			conversionDiagnostics.Append(planned.As(ctx, &plannedNode, basetypes.ObjectAsOptions{})...)
		}
		conversionDiagnostics.Append(configured.As(ctx, &configuredNode, basetypes.ObjectAsOptions{})...)
		if conversionDiagnostics.HasError() {
			diagnostics.AddAttributeError(
				nodePath, "Unable to read L3Out node settings", conversionDiagnostics.Errors()[0].Detail(),
			)
			continue
		}
		plannedResult[key] = plannedNode
		configuredResult[key] = configuredNode
	}
	return plannedResult, configuredResult
}

func (nodes L3OutNodesModel) desiredHierarchy(
	current l3OutHierarchy, configuration L3OutNodesModel, previousNodes types.Map,
	resolve L3OutPortChannelInterfaceResolver, diagnostics *diag.Diagnostics,
) (l3OutHierarchy, bool) {
	desired := l3OutHierarchy{
		nodes:      make(map[l3OutNodeKey]l3OutWireNode, len(configuration)),
		interfaces: make(map[string][]l3OutWireInterface, len(l3OutNDOInterfaceCollections)),
	}
	for _, key := range slices.SortedFunc(maps.Keys(configuration), compareL3OutNodeKeys) {
		value, err := nodes[key].ToPayload(current.nodes[key].value, key, configuration[key])
		if err != nil {
			diagnostics.AddAttributeError(path.Root("nodes").AtMapKey(key.String()), "Invalid L3Out node settings", err.Error())
			continue
		}
		desired.nodes[key] = l3OutWireNode{value: value}
	}
	if diagnostics.HasError() {
		return desired, false
	}

	for _, collection := range l3OutNDOInterfaceCollections {
		collection.planEntries(&desired, current, nodes, configuration, previousNodes, resolve, diagnostics)
	}
	if diagnostics.HasError() {
		return desired, false
	}
	validateL3OutNodeReferences(desired, diagnostics)
	return desired, !diagnostics.HasError()
}

func l3OutKnownMapObject(value attr.Value, plan types.Object) (types.Object, bool) {
	config, ok := value.(types.Object)
	if !ok || config.IsNull() {
		return types.Object{}, false
	}
	if config.IsUnknown() {
		config = plan
	}
	return config, !config.IsNull() && !config.IsUnknown()
}

func validateL3OutNodeReferences(desired l3OutHierarchy, diagnostics *diag.Diagnostics) {
	for key, interfaces := range l3OutInterfaceNodes(desired) {
		if _, exists := desired.nodes[key]; !exists {
			diagnostics.AddAttributeError(
				path.Root("nodes"),
				"L3Out node is required by an interface",
				fmt.Sprintf(
					"Node %q is required by interface %q. Keep the node or remove the interface.", key.String(), interfaces[0],
				),
			)
		}
	}
}

func l3OutInterfaceNodes(hierarchy l3OutHierarchy) map[l3OutNodeKey][]string {
	result := make(map[l3OutNodeKey][]string)
	for _, collection := range l3OutNDOInterfaceCollections {
		for _, iface := range hierarchy.interfaces[collection.wire] {
			result[iface.node] = append(result[iface.node], iface.key.String())
			if iface.sideB.Node > 0 {
				result[iface.sideB] = append(result[iface.sideB], iface.key.String())
			}
		}
	}
	return result
}

// AddPatchOperations reconciles the configured hierarchy.
func (nodes L3OutNodesModel) AddPatchOperations(
	operations *ndoapi.PatchOperations, resolved ndoapi.ResolvedObject, configuration L3OutNodesModel,
	previousNodes types.Map, resolve L3OutPortChannelInterfaceResolver, diagnostics *diag.Diagnostics,
) {
	if configuration == nil {
		return
	}
	current, err := readL3OutHierarchy(resolved.Object, resolve)
	if err != nil {
		diagnostics.AddError("Unable to read L3Out hierarchy for reconciliation", err.Error())
		return
	}
	desired, ok := nodes.desiredHierarchy(current, configuration, previousNodes, resolve, diagnostics)
	if !ok {
		return
	}
	patches := ndoapi.NewPatchOperations(resolved.Object, resolved.PatchPath())
	nodeDeletes, err := patchL3OutNodeEntries(patches, resolved, current, desired)
	if err != nil {
		diagnostics.AddError("Unable to calculate L3Out node changes", err.Error())
		return
	}
	for _, collection := range l3OutNDOInterfaceCollections {
		err := collection.AddPatchOperations(
			patches, resolved,
			current.interfaces[collection.wire], desired.interfaces[collection.wire],
		)
		if err != nil {
			diagnostics.AddError("Unable to calculate L3Out interface changes", err.Error())
			return
		}
	}
	patches.Append(nodeDeletes...)
	operations.Append(patches.Operations()...)
}

func patchL3OutNodeEntries(
	operations *ndoapi.PatchOperations, resolved ndoapi.ResolvedObject, current, desired l3OutHierarchy,
) ([]*ndoapi.PatchPayload, error) {
	prefix := resolved.PatchPath() + "/nodes"
	_, exists, err := ndoapi.ListField(resolved.Object, "nodes", ndoapi.OptionalField)
	if err != nil {
		return nil, err
	}
	additions := make([]any, 0)
	for _, key := range slices.SortedFunc(maps.Keys(desired.nodes), compareL3OutNodeKeys) {
		next := desired.nodes[key]
		old, found := current.nodes[key]
		if !found {
			additions = append(additions, next.value)
			continue
		}
		entryPath := fmt.Sprintf("%s/%d", prefix, old.index)
		if err := patchL3OutWireObject(operations, entryPath, old.value, next.value); err != nil {
			return nil, fmt.Errorf("node %q: %w", key.String(), err)
		}
	}
	l3OutAppendEntries(operations, prefix, "nodes", exists, additions)
	deletes := make([]*ndoapi.PatchPayload, 0)
	deletedKeys := make([]l3OutNodeKey, 0)
	for key := range current.nodes {
		if _, retained := desired.nodes[key]; !retained {
			deletedKeys = append(deletedKeys, key)
		}
	}
	slices.SortFunc(deletedKeys, func(a, b l3OutNodeKey) int { return current.nodes[b].index - current.nodes[a].index })
	for _, key := range deletedKeys {
		old := current.nodes[key]
		deletes = append(deletes, ndoapi.NewRemovePatchPayload(fmt.Sprintf("%s/%d", prefix, old.index)))
	}
	return deletes, nil
}

func l3OutAppendEntries(
	operations *ndoapi.PatchOperations, prefix, field string, exists bool, additions []any,
) {
	if len(additions) == 0 {
		return
	}
	if !exists {
		operations.Set(field, additions)
		return
	}
	for _, entry := range additions {
		operations.Append(ndoapi.NewPatchPayload("add", prefix+"/-", entry))
	}
}

// Diff a fully merged desired object against the raw snapshot. Fields missing
// from desired are removals. The merge retains unowned fields and collections.
func patchL3OutWireObject(
	operations *ndoapi.PatchOperations, prefix string, existing, desired map[string]any,
) error {
	entry := ndoapi.NewPatchOperations(existing, prefix)
	for _, field := range slices.Sorted(maps.Keys(desired)) {
		value := desired[field]
		old, exists := existing[field]
		if exists && reflect.DeepEqual(value, old) {
			continue
		}
		if !exists || old == nil {
			entry.Set(field, value)
			continue
		}
		switch object := value.(type) {
		case map[string]any:
			current, ok := old.(map[string]any)
			if !ok {
				return fmt.Errorf("invalid NDO object at field %q", field)
			}
			if err := patchL3OutWireObject(entry, prefix+"/"+field, current, object); err != nil {
				return err
			}
		case []any:
			switch field {
			case "floatingPathAttributes", l3OutPathSecondaryIPs, l3OutInterfaceSecondaryIPs,
				l3OutStaticRoutes, l3OutNextHops, l3OutBGPPeersField:
			default:
				entry.Set(field, value)
				continue
			}
			current, ok := old.([]any)
			if !ok {
				return fmt.Errorf("invalid NDO array at field %q", field)
			}
			if field == l3OutBGPPeersField {
				if err := l3OutAddBGPPeerPatchOperations(entry, prefix+"/"+field, current, object); err != nil {
					return err
				}
				continue
			}
			if err := patchL3OutNestedEntries(entry, prefix+"/"+field, field, current, object); err != nil {
				return err
			}
		default:
			entry.Set(field, value)
		}
	}
	for _, field := range slices.Sorted(maps.Keys(existing)) {
		if _, retained := desired[field]; !retained {
			entry.Remove(field)
		}
	}
	operations.Append(entry.Operations()...)
	return nil
}

func patchL3OutNestedEntries(
	operations *ndoapi.PatchOperations, prefix, field string, existing, desired []any,
) error {
	current := make(map[string]int, len(existing))
	currentKeys := make([]string, len(existing))
	for index, item := range existing {
		key, err := l3OutNestedEntryKey(field, item)
		if err != nil {
			return err
		}
		if _, duplicate := current[key]; duplicate {
			return fmt.Errorf("duplicate NDO child in %q", field)
		}
		current[key] = index
		currentKeys[index] = key
	}
	seen := make(map[string]bool, len(desired))
	for _, item := range desired {
		key, err := l3OutNestedEntryKey(field, item)
		if err != nil {
			return err
		}
		seen[key] = true
		index, found := current[key]
		if !found {
			operations.Append(ndoapi.NewPatchPayload("add", prefix+"/-", item))
			continue
		}
		old, next := existing[index].(map[string]any), item.(map[string]any)
		if err := patchL3OutWireObject(operations, fmt.Sprintf("%s/%d", prefix, index), old, next); err != nil {
			return err
		}
	}
	for index := len(existing) - 1; index >= 0; index-- {
		if !seen[currentKeys[index]] {
			operations.Append(ndoapi.NewRemovePatchPayload(fmt.Sprintf("%s/%d", prefix, index)))
		}
	}
	return nil
}

func l3OutNestedEntryKey(field string, value any) (string, error) {
	object, ok := value.(map[string]any)
	if !ok {
		return "", fmt.Errorf("unexpected NDO child type in %q", field)
	}
	switch field {
	case "floatingPathAttributes":
		key, err := l3OutReadDomainKey(object)
		if err != nil {
			return "", err
		}
		kind, dn, err := key.wireNames()
		return kind + "/" + dn, err
	case l3OutPathSecondaryIPs, l3OutInterfaceSecondaryIPs:
		key, _, err := ndoapi.StringField(object, "address", ndoapi.RequiredNonEmptyField)
		return key, err
	case l3OutStaticRoutes:
		return l3OutRouteEntries.ndoKey(object)
	case l3OutNextHops:
		return l3OutHopEntries.ndoKey(object)
	default:
		return "", fmt.Errorf("unsupported L3Out child array %q", field)
	}
}

func l3OutNodesResourceAttribute() schema.MapNestedAttribute {
	return schema.MapNestedAttribute{
		Optional: true,
		Computed: true,
		PlanModifiers: []planmodifier.Map{
			mapplanmodifier.UseNonNullStateForUnknown(),
		},
		NestedObject: schema.NestedAttributeObject{
			Attributes: l3OutNodeSchemaFields().resourceAttributes(),
		},
		Validators: []validator.Map{mapvalidator.NoNullValues(), mapvalidator.KeysAre(tfplugin.ValidateString(
			"Invalid L3Out node key", "Each node key must contain the pod and node ID, for example 1/101.",
			func(key string) error {
				_, err := parseL3OutNodeKey(key)
				return err
			},
		))},
		MarkdownDescription: "Nodes keyed by pod and node ID, for example 1/101. An empty map clears the node hierarchy.",
	}
}

func l3OutNodesDataSourceAttribute() datasourceschema.MapNestedAttribute {
	return datasourceschema.MapNestedAttribute{
		Computed: true,
		NestedObject: datasourceschema.NestedAttributeObject{
			Attributes: l3OutNodeSchemaFields().dataSourceAttributes(),
		},
		MarkdownDescription: "Nodes and their interfaces, keyed by pod and node ID.",
	}
}

func l3OutNodeObjectType() attr.Type {
	return l3OutNodesResourceAttribute().NestedObject.Type()
}

func l3OutNodeSchemaFields() l3OutSchemaFields {
	return l3OutSchemaFields{
		"pod_id":                    l3OutIntField("Pod ID.", true),
		"node_id":                   l3OutIntField("Node ID.", true),
		"node_router_id":            l3OutStringField("Router ID of the node.", false),
		"node_group_policies":       l3OutStringListField("Names of the node group policies."),
		"node_loopback_ip":          l3OutStringField("Explicit node loopback IP address.", false),
		"use_router_id_as_loopback": l3OutBoolField("Use the router ID as the node loopback address."),
		"routed_interfaces": l3OutInterfaceMap(
			l3OutRoutedInterfaces, "Routed interfaces keyed by physical path or port-channel UUID.",
		),
		"routed_subinterfaces": l3OutInterfaceMap(
			l3OutRoutedSubinterfaces, "Routed subinterfaces keyed by path or port-channel UUID and encapsulation.",
		),
		"svi_interfaces": l3OutInterfaceMap(
			l3OutSVIInterfaces, "SVIs keyed by path, port-channel UUID, or virtual port-channel UUID and encapsulation.",
		),
		"floating_svi_interfaces": l3OutInterfaceMap(
			l3OutFloatingSVIInterfaces, "Floating SVIs anchored on the node and keyed by encapsulation.",
		),
		"static_routes": l3OutStaticRoutesField(),
	}
}

// Keep a single list of fields for both schemas and share types and descriptions.
type l3OutField struct {
	resource   schema.Attribute
	dataSource datasourceschema.Attribute
}

type l3OutSchemaFields map[string]l3OutField

func (fields l3OutSchemaFields) resourceAttributes() map[string]schema.Attribute {
	result := make(map[string]schema.Attribute, len(fields))
	for name, field := range fields {
		result[name] = field.resource
	}
	return result
}

func (fields l3OutSchemaFields) dataSourceAttributes() map[string]datasourceschema.Attribute {
	result := make(map[string]datasourceschema.Attribute, len(fields))
	for name, field := range fields {
		if field.dataSource != nil {
			result[name] = field.dataSource
		}
	}
	return result
}

func l3OutStringField(description string, computedOnly bool, validators ...validator.String) l3OutField {
	return l3OutField{
		resource: schema.StringAttribute{
			Optional: !computedOnly, Computed: true, MarkdownDescription: description, Validators: validators,
		},
		dataSource: datasourceschema.StringAttribute{Computed: true, MarkdownDescription: description},
	}
}

func l3OutBoolField(description string) l3OutField {
	return l3OutField{
		resource:   schema.BoolAttribute{Optional: true, Computed: true, MarkdownDescription: description},
		dataSource: datasourceschema.BoolAttribute{Computed: true, MarkdownDescription: description},
	}
}

func l3OutIntField(description string, computedOnly bool) l3OutField {
	return l3OutField{
		resource:   schema.Int64Attribute{Optional: !computedOnly, Computed: true, MarkdownDescription: description},
		dataSource: datasourceschema.Int64Attribute{Computed: true, MarkdownDescription: description},
	}
}

func l3OutStringListField(description string) l3OutField {
	return l3OutField{
		resource: schema.ListAttribute{
			ElementType: types.StringType, Optional: true, Computed: true, MarkdownDescription: description,
			Validators: []validator.List{tfplugin.NoNullListValues()},
		},
		dataSource: datasourceschema.ListAttribute{
			ElementType: types.StringType, Computed: true, MarkdownDescription: description,
		},
	}
}

func l3OutMapField(description string, fields l3OutSchemaFields, validators ...validator.Map) l3OutField {
	return l3OutField{
		resource: schema.MapNestedAttribute{
			Optional:            true,
			Computed:            true,
			NestedObject:        schema.NestedAttributeObject{Attributes: fields.resourceAttributes()},
			Validators:          append([]validator.Map{mapvalidator.NoNullValues()}, validators...),
			MarkdownDescription: description,
		},
		dataSource: datasourceschema.MapNestedAttribute{
			Computed:            true,
			NestedObject:        datasourceschema.NestedAttributeObject{Attributes: fields.dataSourceAttributes()},
			MarkdownDescription: description,
		},
	}
}

func l3OutObjectField(description string, fields l3OutSchemaFields) l3OutField {
	return l3OutField{
		resource: schema.SingleNestedAttribute{
			Optional: true, Computed: true, Attributes: fields.resourceAttributes(), MarkdownDescription: description,
		},
		dataSource: datasourceschema.SingleNestedAttribute{
			Computed: true, Attributes: fields.dataSourceAttributes(), MarkdownDescription: description,
		},
	}
}

// Initialize state from the target schema so fields that do not apply to a
// variant stay typed null and the resource and data source use the same shape.
func l3OutNullAttributes(objectType types.ObjectType) map[string]attr.Value {
	result := make(map[string]attr.Value, len(objectType.AttrTypes))
	for name, field := range objectType.AttrTypes {
		switch field := field.(type) {
		case basetypes.StringType:
			result[name] = types.StringNull()
		case basetypes.Int64Type:
			result[name] = types.Int64Null()
		case basetypes.BoolType:
			result[name] = types.BoolNull()
		case types.ListType:
			result[name] = types.ListNull(field.ElemType)
		case types.MapType:
			result[name] = types.MapNull(field.ElemType)
		case types.ObjectType:
			result[name] = types.ObjectNull(field.AttrTypes)
		}
	}
	return result
}

func l3OutReadString(object map[string]any, field string) (types.String, error) {
	value, found, err := ndoapi.StringField(object, field, ndoapi.OptionalField)
	return tfplugin.StringOrNull(value, found, nil), err
}

func l3OutReadBool(object map[string]any, field string, stringEncoded bool) (types.Bool, error) {
	if value, ok := object[field].(bool); ok {
		return types.BoolValue(value), nil
	}
	if !stringEncoded {
		value, found, err := ndoapi.BoolField(object, field, ndoapi.OptionalField)
		return tfplugin.BoolOrNull(value, found), err
	}
	value, found, err := ndoapi.StringField(object, field, ndoapi.OptionalField)
	if !found || err != nil {
		return types.BoolNull(), err
	}
	switch value {
	case "enabled":
		return types.BoolValue(true), nil
	case "disabled":
		return types.BoolValue(false), nil
	default:
		return types.BoolNull(), fmt.Errorf("NDO field %q has an unsupported enablement value", field)
	}
}

func l3OutReadInt64(object map[string]any, field string) (types.Int64, error) {
	value, found, err := ndoapi.Int64Field(object, field, ndoapi.OptionalField)
	if !found || err != nil {
		return types.Int64Null(), err
	}
	return types.Int64Value(value), nil
}

// Resolve configured expressions from the plan without treating unconfigured
// values carried into the plan as writes.
func l3OutConfiguredScalar[T attr.Value](plan, config T) T {
	if config.IsUnknown() {
		if plan.IsUnknown() {
			var null T
			return null
		}
		return plan
	}
	return config
}

func l3OutSetString(object map[string]any, field string, plan, config types.String, transform func(string) string) {
	value := tfplugin.KnownStringPointer(l3OutConfiguredScalar(plan, config))
	if value == nil {
		return
	}
	if transform != nil {
		object[field] = transform(*value)
		return
	}
	object[field] = *value
}

func l3OutSetBool(object map[string]any, field string, plan, config types.Bool, stringEncoded bool) {
	value := tfplugin.KnownBoolPointer(l3OutConfiguredScalar(plan, config))
	if value == nil {
		return
	}
	if !stringEncoded {
		object[field] = *value
	} else if *value {
		object[field] = "enabled"
	} else {
		object[field] = "disabled"
	}
}

func l3OutSetInt64(object map[string]any, field string, plan, config types.Int64) {
	value := tfplugin.KnownInt64Pointer(l3OutConfiguredScalar(plan, config))
	if value == nil {
		return
	}
	current, found, err := ndoapi.Int64Field(object, field, ndoapi.OptionalField)
	if err != nil || !found || current != *value {
		object[field] = *value
	}
}

func l3OutReadStringList(object map[string]any, field string) ([]string, bool, error) {
	values, found, err := ndoapi.ListField(object, field, ndoapi.OptionalField)
	if !found || err != nil {
		return nil, found, err
	}
	result := make([]string, len(values))
	for index, value := range values {
		item, ok := value.(string)
		if !ok {
			return nil, false, fmt.Errorf("NDO field %q entry %d has unexpected type %T", field, index, value)
		}
		result[index] = item
	}
	return result, true, nil
}

func l3OutStringList(values []string) types.List {
	elements := make([]attr.Value, 0, len(values))
	for _, value := range values {
		elements = append(elements, types.StringValue(value))
	}
	return types.ListValueMust(types.StringType, elements)
}

func l3OutConfiguredStringList(plan, config types.List) ([]any, error) {
	value := l3OutConfiguredScalar(plan, config)
	if value.IsNull() || value.IsUnknown() {
		return nil, nil
	}
	planned := plan.Elements()
	elements := make([]any, 0, len(value.Elements()))
	for index, element := range value.Elements() {
		if element.IsUnknown() && index < len(planned) {
			element = planned[index]
		}
		text, ok := element.(types.String)
		if !ok || text.IsNull() {
			return nil, fmt.Errorf("list element %d must be a non-null string", index)
		}
		if text.IsUnknown() {
			return nil, nil
		}
		elements = append(elements, text.ValueString())
	}
	return elements, nil
}

func l3OutCloneObject(value map[string]any) map[string]any {
	if value == nil {
		return make(map[string]any)
	}
	return maps.Clone(value)
}
