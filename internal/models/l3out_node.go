package models

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/CiscoDevNet/terraform-provider-mso/internal/ndoapi"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type l3OutNodeKey struct {
	Pod  int64
	Node int64
}

func (key l3OutNodeKey) String() string {
	return fmt.Sprintf("%d/%d", key.Pod, key.Node)
}

func parseL3OutNodeKey(key string) (l3OutNodeKey, error) {
	pod, node, found := strings.Cut(key, "/")
	if !found {
		return l3OutNodeKey{}, errors.New("expected a pod and node ID separated by /, for example 1/101")
	}
	podID, validPod := l3OutPositiveDecimal(pod)
	nodeID, validNode := l3OutPositiveDecimal(node)
	if !validPod || !validNode {
		return l3OutNodeKey{}, errors.New("pod and node IDs must be positive decimals without leading zeros")
	}
	return l3OutNodeKey{Pod: podID, Node: nodeID}, nil
}

func l3OutPositiveDecimal(text string) (int64, bool) {
	value, err := strconv.ParseInt(text, 10, 64)
	return value, err == nil && value > 0 && strconv.FormatInt(value, 10) == text
}

type l3OutNodeModel struct {
	PodID                 types.Int64  `tfsdk:"pod_id"`
	NodeID                types.Int64  `tfsdk:"node_id"`
	RouterID              types.String `tfsdk:"node_router_id"`
	GroupPolicies         types.List   `tfsdk:"node_group_policies"`
	LoopbackIP            types.String `tfsdk:"node_loopback_ip"`
	UseRouterIDAsLoopback types.Bool   `tfsdk:"use_router_id_as_loopback"`
	RoutedInterfaces      types.Map    `tfsdk:"routed_interfaces"`
	RoutedSubinterfaces   types.Map    `tfsdk:"routed_subinterfaces"`
	SVIInterfaces         types.Map    `tfsdk:"svi_interfaces"`
	FloatingSVIInterfaces types.Map    `tfsdk:"floating_svi_interfaces"`
	StaticRoutes          types.Map    `tfsdk:"static_routes"`
}

func (node *l3OutNodeModel) interfaceMap(collection l3OutInterfaceCollection) *types.Map {
	switch collection.wire {
	case l3OutRoutedInterfaces:
		return &node.RoutedInterfaces
	case l3OutRoutedSubinterfaces:
		return &node.RoutedSubinterfaces
	case l3OutSVIInterfaces:
		return &node.SVIInterfaces
	default:
		return &node.FloatingSVIInterfaces
	}
}

func l3OutWireNodeKey(object map[string]any) (l3OutNodeKey, error) {
	var key l3OutNodeKey
	var err error
	key.Pod, err = l3OutWireNodeID(object, "podID")
	if err != nil {
		return key, err
	}
	key.Node, err = l3OutWireNodeID(object, "nodeID")
	return key, err
}

func l3OutWireNodeID(object map[string]any, field string) (int64, error) {
	var value int64
	var err error
	if text, ok := object[field].(string); ok {
		value, err = strconv.ParseInt(text, 10, 64)
	} else {
		value, _, err = ndoapi.Int64Field(object, field, ndoapi.RequiredField)
	}
	if err != nil || value < 1 {
		return 0, fmt.Errorf("NDO field %q must be a positive ID", field)
	}
	return value, nil
}

func (node *l3OutNodeModel) SetFromNDOObject(object map[string]any, key l3OutNodeKey) error {
	node.PodID, node.NodeID = types.Int64Value(key.Pod), types.Int64Value(key.Node)
	var err error
	node.RouterID, err = l3OutReadString(object, "routerID")
	if err != nil {
		return err
	}
	node.UseRouterIDAsLoopback, err = l3OutReadBool(object, "useRouteIDAsLoopback", false)
	if err != nil {
		return err
	}
	groupPolicies, exists, err := l3OutReadStringList(object, "nodeGroups")
	if err != nil {
		return err
	}
	if !exists {
		group, _, err := ndoapi.StringField(object, "group", ndoapi.OptionalField)
		if err != nil {
			return err
		}
		if group != "" {
			groupPolicies = []string{group}
		}
	}
	node.GroupPolicies = l3OutStringList(groupPolicies)
	loopbacks, _, err := l3OutReadStringList(object, "loopbackIPs")
	if err != nil {
		return err
	}
	loopback := ""
	if len(loopbacks) > 0 {
		loopback = loopbacks[0]
	}
	node.LoopbackIP = types.StringValue(loopback)
	node.StaticRoutes, err = l3OutRouteEntries.read(object, l3OutStaticRouteObjectType())
	return err
}

func (node l3OutNodeModel) ToPayload(original map[string]any, key l3OutNodeKey, config l3OutNodeModel) (map[string]any, error) {
	value := l3OutCloneObject(original)
	if original == nil {
		value["podID"], value["nodeID"] = strconv.FormatInt(key.Pod, 10), strconv.FormatInt(key.Node, 10)
	}
	if err := l3OutRouteEntries.merge(value, node.StaticRoutes, config.StaticRoutes); err != nil {
		return nil, err
	}
	l3OutSetString(value, "routerID", node.RouterID, config.RouterID, nil)
	l3OutSetBool(value, "useRouteIDAsLoopback", node.UseRouterIDAsLoopback, config.UseRouterIDAsLoopback, false)
	names, err := l3OutConfiguredStringList(node.GroupPolicies, config.GroupPolicies)
	if err != nil {
		return nil, fmt.Errorf("node_group_policies: %w", err)
	}
	if names != nil {
		_, usingList, err := ndoapi.ListField(value, "nodeGroups", ndoapi.OptionalField)
		if err != nil {
			return nil, err
		}
		if usingList || len(names) > 1 {
			value["nodeGroups"] = names
			// NDO 5.2+ stores a legacy group as a single-element list. Keep
			// the observed encoding on update when the list is present.
			if legacy, _ := value["group"].(string); legacy != "" {
				delete(value, "group")
			}
		} else if len(names) == 1 {
			value["group"] = names[0]
		} else if _, exists := value["group"]; exists {
			value["group"] = ""
		}
	}
	loopback := l3OutConfiguredScalar(node.LoopbackIP, config.LoopbackIP)
	asRouterID := l3OutConfiguredScalar(node.UseRouterIDAsLoopback, config.UseRouterIDAsLoopback)
	if loopback.ValueString() != "" {
		effective, err := l3OutReadBool(value, "useRouteIDAsLoopback", false)
		if err != nil {
			return nil, err
		}
		if effective.ValueBool() {
			return nil, fmt.Errorf("node_loopback_ip requires use_router_id_as_loopback to be disabled")
		}
	}
	if asRouterID.ValueBool() {
		delete(value, "loopbackIPs")
	} else if !loopback.IsNull() {
		if loopback.ValueString() == "" {
			delete(value, "loopbackIPs")
		} else {
			current, _, err := l3OutReadStringList(value, "loopbackIPs")
			if err != nil {
				return nil, err
			}
			if len(current) == 0 || current[0] != loopback.ValueString() {
				value["loopbackIPs"] = []any{loopback.ValueString()}
			}
		}
	}
	return value, nil
}
