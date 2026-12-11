package models

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/netip"
	"slices"
	"strings"

	"github.com/CiscoDevNet/terraform-provider-mso/internal/ndoapi"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	datasourceschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const l3OutBGPPeersField = "bgpPeers"

type l3OutPeerKey struct {
	v4 string
	v6 string
}

func (key l3OutPeerKey) String() string {
	if key.v4 == "" {
		return key.v6
	}
	if key.v6 == "" {
		return key.v4
	}
	return key.v4 + "," + key.v6
}

func parseL3OutPeerAddress(raw string) (string, bool, error) {
	if strings.ContainsRune(raw, '/') {
		prefix, err := netip.ParsePrefix(raw)
		if err != nil {
			return "", false, errors.New("expected an IPv4 or IPv6 prefix")
		}
		return prefix.String(), prefix.Addr().Is4(), nil
	}
	address, err := netip.ParseAddr(raw)
	if err != nil || address.Zone() != "" {
		return "", false, errors.New("expected an IPv4 or IPv6 address without a zone")
	}
	return address.String(), address.Is4(), nil
}

func parseL3OutPeerKey(raw string) (l3OutPeerKey, error) {
	first, second, paired := strings.Cut(raw, ",")
	address, ipv4, err := parseL3OutPeerAddress(first)
	if err != nil {
		return l3OutPeerKey{}, err
	}
	var key l3OutPeerKey
	if ipv4 {
		key.v4 = address
	} else {
		key.v6 = address
	}
	if paired {
		ipv6Address, secondIsIPv4, err := parseL3OutPeerAddress(second)
		if err != nil || !ipv4 || secondIsIPv4 {
			return l3OutPeerKey{}, errors.New("a paired peer key must contain IPv4 followed by IPv6, separated by a comma")
		}
		key.v6 = ipv6Address
	}
	if key.String() != raw {
		return l3OutPeerKey{}, fmt.Errorf("use the canonical peer key %q", key.String())
	}
	return key, nil
}

func l3OutPeerKeyFromNDO(row map[string]any) (l3OutPeerKey, error) {
	var key l3OutPeerKey
	for _, field := range []struct {
		wire   string
		ipv4   bool
		target *string
	}{
		{"peerAddressV4", true, &key.v4},
		{"peerAddressV6", false, &key.v6},
	} {
		raw, _, err := ndoapi.StringField(row, field.wire, ndoapi.OptionalField)
		if err != nil {
			return l3OutPeerKey{}, err
		}
		if raw == "" {
			continue
		}
		address, ipv4, err := parseL3OutPeerAddress(raw)
		if err != nil || ipv4 != field.ipv4 {
			return l3OutPeerKey{}, fmt.Errorf("NDO BGP peer has an invalid address at %q", field.wire)
		}
		*field.target = address
	}
	if key.v4 == "" && key.v6 == "" {
		return l3OutPeerKey{}, errors.New("NDO BGP peer has no address")
	}
	return key, nil
}

func claimL3OutPeerAddresses(key l3OutPeerKey, used map[string]bool) error {
	for _, address := range []string{key.v4, key.v6} {
		if address != "" && used[address] {
			return fmt.Errorf("address %q is already used by another peer on this parent", address)
		}
	}
	if key.v4 != "" {
		used[key.v4] = true
	}
	if key.v6 != "" {
		used[key.v6] = true
	}
	return nil
}

type l3OutBGPPeerKeysValidator struct{}

func (l3OutBGPPeerKeysValidator) Description(context.Context) string {
	return "Peer keys contain one address or an IPv4 and IPv6 pair. Each address is unique within the parent."
}

func (v l3OutBGPPeerKeysValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (l3OutBGPPeerKeysValidator) ValidateMap(_ context.Context, req validator.MapRequest, resp *validator.MapResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	used := make(map[string]bool)
	for _, rawKey := range slices.Sorted(maps.Keys(req.ConfigValue.Elements())) {
		key, err := parseL3OutPeerKey(rawKey)
		if err == nil {
			err = claimL3OutPeerAddresses(key, used)
		}
		if err != nil {
			resp.Diagnostics.AddAttributeError(req.Path.AtMapKey(rawKey), "Invalid L3Out BGP peer key", err.Error())
		}
	}
}

type l3OutPeerRow struct {
	key   l3OutPeerKey
	value map[string]any
	index int
}

func l3OutReadPeerRows(items []any) ([]l3OutPeerRow, error) {
	result := make([]l3OutPeerRow, 0, len(items))
	used := make(map[string]bool)
	for index, item := range items {
		row, ok := item.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("invalid NDO BGP peer at index %d", index)
		}
		key, err := l3OutPeerKeyFromNDO(row)
		if err != nil {
			return nil, fmt.Errorf("NDO BGP peer at index %d: %w", index, err)
		}
		if err := claimL3OutPeerAddresses(key, used); err != nil {
			return nil, err
		}
		result = append(result, l3OutPeerRow{key: key, value: row, index: index})
	}
	return result, nil
}

func l3OutBGPPeersFromNDO(object map[string]any, previous types.Map) (types.Map, error) {
	peerType := l3OutBGPPeerObjectType()
	raw, _, err := ndoapi.ListField(object, l3OutBGPPeersField, ndoapi.OptionalField)
	if err != nil {
		return types.MapNull(peerType), err
	}
	rows, err := l3OutReadPeerRows(raw)
	if err != nil {
		return types.MapNull(peerType), err
	}
	items := make(map[string]attr.Value, len(rows))
	previousPeers := previous.Elements()
	for _, row := range rows {
		var model l3OutBGPPeerModel
		if err := model.SetFromNDOObject(peerType, row.key, row.value); err != nil {
			return types.MapNull(peerType), fmt.Errorf("read BGP peer %q: %w", row.key, err)
		}
		priorPeer := l3OutInterfaceAttribute[types.Object](previousPeers, row.key.String())
		priorPassword := l3OutInterfaceAttribute[types.String](priorPeer.Attributes(), "password")
		// NDO exposes authentication status but does not provide a readable password.
		// Keep the last applied value only while that same peer has the expected status.
		if !priorPassword.IsNull() && !priorPassword.IsUnknown() &&
			model.authenticationEnabled.ValueBool() == (priorPassword.ValueString() != "") {
			model.password = priorPassword
		}
		value, err := model.TerraformValue(peerType)
		if err != nil {
			return types.MapNull(peerType), err
		}
		items[row.key.String()] = value
	}
	value, diagnostics := types.MapValue(peerType, items)
	if diagnostics.HasError() {
		return types.MapNull(peerType), fmt.Errorf("convert L3Out BGP peers: %s", diagnostics.Errors()[0].Detail())
	}
	return value, nil
}

func l3OutBGPPeersDataSourceValue(peers types.Map, diagnostics *diag.Diagnostics) types.Map {
	attribute := l3OutBGPPeersSchemaField().dataSource.(datasourceschema.MapNestedAttribute)
	objectType := attribute.NestedObject.Type().(types.ObjectType)
	return l3OutProjectObjectMap(peers, objectType, diagnostics, func(attributes map[string]attr.Value) {
		delete(attributes, "password")
	})
}

func l3OutApplyBGPPeers(object map[string]any, plan, config, previous types.Map) error {
	if config.IsNull() {
		return nil
	}
	if config.IsUnknown() {
		config = plan
		if config.IsNull() || config.IsUnknown() {
			return errors.New("BGP peer membership is still unknown")
		}
	}
	raw, exists, err := ndoapi.ListField(object, l3OutBGPPeersField, ndoapi.OptionalField)
	if err != nil {
		return err
	}
	rows, err := l3OutReadPeerRows(raw)
	if err != nil {
		return err
	}
	current := make(map[l3OutPeerKey]map[string]any, len(rows))
	for _, row := range rows {
		current[row.key] = row.value
	}

	configured, planned := config.Elements(), plan.Elements()
	previousPeers := previous.Elements()
	result := make([]any, 0, len(configured))
	used := make(map[string]bool)
	for _, rawKey := range slices.Sorted(maps.Keys(configured)) {
		key, err := parseL3OutPeerKey(rawKey)
		if err != nil {
			return fmt.Errorf("invalid BGP peer key %q: %w", rawKey, err)
		}
		if err := claimL3OutPeerAddresses(key, used); err != nil {
			return err
		}
		planObject, _ := planned[rawKey].(types.Object)
		configObject, ok := l3OutKnownMapObject(configured[rawKey], planObject)
		if !ok {
			return fmt.Errorf("BGP peer %q settings are still unknown", rawKey)
		}
		model := l3OutBGPPeerFromTerraform(planObject.Attributes())
		priorPeer := l3OutInterfaceAttribute[types.Object](previousPeers, rawKey)
		priorPassword := l3OutInterfaceAttribute[types.String](priorPeer.Attributes(), "password")
		desired, err := model.ToPayload(
			key, l3OutBGPPeerFromTerraform(configObject.Attributes()), current[key], priorPassword,
		)
		if err != nil {
			return fmt.Errorf("BGP peer %q: %w", rawKey, err)
		}
		result = append(result, desired)
	}
	if exists || len(result) > 0 {
		object[l3OutBGPPeersField] = result
	}
	return nil
}

func l3OutAddBGPPeerPatchOperations(
	operations *ndoapi.PatchOperations, arrayPath string, currentRows, desiredRows []any,
) error {
	current, err := l3OutReadPeerRows(currentRows)
	if err != nil {
		return err
	}
	desired, err := l3OutReadPeerRows(desiredRows)
	if err != nil {
		return err
	}
	currentByKey := make(map[l3OutPeerKey]l3OutPeerRow, len(current))
	for _, row := range current {
		currentByKey[row.key] = row
	}
	retained := make(map[l3OutPeerKey]bool, len(desired))
	additions := make([]l3OutPeerRow, 0)
	for _, row := range desired {
		old, found := currentByKey[row.key]
		if !found {
			additions = append(additions, row)
			continue
		}
		retained[row.key] = true
		// Diff authentication separately so a password rotation replaces the
		// whole command object without trying to edit its read-only NDO reference.
		changed, original := maps.Clone(row.value), maps.Clone(old.value)
		for _, field := range []string{"password", "authEnabled", "peerAddressV4", "peerAddressV6"} {
			delete(changed, field)
			delete(original, field)
		}
		entryPath := fmt.Sprintf("%s/%d", arrayPath, old.index)
		if err := patchL3OutWireObject(operations, entryPath, original, changed); err != nil {
			return fmt.Errorf("patch BGP peer %q: %w", row.key, err)
		}
		auth := ndoapi.NewPatchOperations(old.value, entryPath)
		if password, configured := row.value["password"]; configured {
			auth.Set("password", password)
		}
		if enabled, configured := row.value["authEnabled"]; configured {
			auth.Set("authEnabled", enabled)
		}
		if _, present := row.value["password"]; !present {
			auth.Remove("password")
		}
		operations.Append(auth.Operations()...)
	}
	// Removing before appending also handles replacements that reuse one
	// address from a removed single or paired peer.
	for i := len(current) - 1; i >= 0; i-- {
		if !retained[current[i].key] {
			operations.Append(ndoapi.NewRemovePatchPayload(fmt.Sprintf("%s/%d", arrayPath, current[i].index)))
		}
	}
	for _, row := range additions {
		operations.Append(ndoapi.NewPatchPayload("add", arrayPath+"/-", row.value))
	}
	return nil
}
