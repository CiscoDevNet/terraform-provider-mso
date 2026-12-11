package models

import (
	"strings"
	"testing"

	"github.com/CiscoDevNet/terraform-provider-mso/internal/ndoapi"
)

func TestSitePortChannelInterfaceModelSetFromNDOObject(t *testing.T) {
	tests := []struct {
		name       string
		policyType ndoapi.SitePolicyType
		object     map[string]any
		want       SitePortChannelInterfaceModel
		wantError  string
	}{
		{
			name:       "port channel",
			policyType: ndoapi.SitePortChannelInterface,
			object:     map[string]any{"pod": "1", "node": float64(101)},
			want:       SitePortChannelInterfaceModel{PodID: 1, NodeID: 101},
		},
		{
			name:       "virtual port channel preserves NDO node order",
			policyType: ndoapi.SiteVirtualPortChannelInterface,
			object:     map[string]any{"pod": float64(1), "node1": "102", "node2": "101"},
			want:       SitePortChannelInterfaceModel{PodID: 1, NodeID: 102, PeerNodeID: 101},
		},
		{
			name:       "virtual port channel rejects the same node twice",
			policyType: ndoapi.SiteVirtualPortChannelInterface,
			object:     map[string]any{"pod": "1", "node1": "101", "node2": "101"},
			wantError:  "same node on both sides",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var portChannelInterface SitePortChannelInterfaceModel
			err := portChannelInterface.SetFromNDOObject(test.policyType, test.object)
			if test.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), test.wantError) {
					t.Fatalf("expected error containing %q, got %v", test.wantError, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if portChannelInterface != test.want {
				t.Fatalf("expected %+v, got %+v", test.want, portChannelInterface)
			}
		})
	}
}
