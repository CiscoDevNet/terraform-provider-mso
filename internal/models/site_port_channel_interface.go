package models

import (
	"errors"
	"fmt"
	"strconv"

	"github.com/CiscoDevNet/terraform-provider-mso/internal/ndoapi"
)

// SitePortChannelInterfaceModel identifies the leaf or leaf pair for a site PC or VPC interface.
type SitePortChannelInterfaceModel struct {
	PodID      int64
	NodeID     int64
	PeerNodeID int64
}

func (portChannelInterface *SitePortChannelInterfaceModel) SetFromNDOObject(
	policyType ndoapi.SitePolicyType, object map[string]any,
) error {
	var nodeField string
	switch policyType {
	case ndoapi.SitePortChannelInterface:
		nodeField = "node"
	case ndoapi.SiteVirtualPortChannelInterface:
		nodeField = "node1"
	default:
		return fmt.Errorf("unsupported site port-channel interface policy type %q", policyType)
	}

	pod, err := sitePortChannelInterfaceID(object, "pod")
	if err != nil {
		return err
	}
	node, err := sitePortChannelInterfaceID(object, nodeField)
	if err != nil {
		return err
	}
	result := SitePortChannelInterfaceModel{PodID: pod, NodeID: node}
	if policyType == ndoapi.SiteVirtualPortChannelInterface {
		result.PeerNodeID, err = sitePortChannelInterfaceID(object, "node2")
		if err != nil {
			return err
		}
		if result.PeerNodeID == result.NodeID {
			return errors.New("VPC references the same node on both sides")
		}
	}
	*portChannelInterface = result
	return nil
}

func sitePortChannelInterfaceID(object map[string]any, field string) (int64, error) {
	if raw, ok := object[field].(string); ok {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err == nil && id > 0 {
			return id, nil
		}
		return 0, fmt.Errorf("NDO topology field %q must be a positive integer", field)
	}
	id, _, err := ndoapi.Int64Field(object, field, ndoapi.RequiredField)
	if err != nil {
		return 0, err
	}
	if id <= 0 {
		return 0, fmt.Errorf("NDO topology field %q must be a positive integer", field)
	}
	return id, nil
}
