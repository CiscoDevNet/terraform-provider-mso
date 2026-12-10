package ndoapi

import (
	"context"
	"fmt"
	"net/http"
	"net/url"

	"github.com/ciscoecosystem/mso-go-client/client"
	"github.com/ciscoecosystem/mso-go-client/container"
)

// SitePolicyType identifies a site policy supported by GetSitePolicy.
type SitePolicyType string

const (
	SitePortChannelInterface        SitePolicyType = "pc"
	SiteVirtualPortChannelInterface SitePolicyType = "vpc"
)

// GetSitePolicy retrieves one site policy summary by UUID.
func GetSitePolicy(
	ctx context.Context, msoClient *client.Client, siteID string, policyType SitePolicyType, uuid string,
) (map[string]any, error) {
	requestPath, collection, err := sitePolicyEndpoint(siteID, policyType, uuid)
	if err != nil {
		return nil, err
	}
	request, err := msoClient.MakeRestRequest(http.MethodGet, requestPath, nil, true)
	if err != nil {
		return nil, err
	}
	response, status, err := msoClient.Do(request.WithContext(ctx))
	if err := errorForObjectNotFound(requestPath, status, err); err != nil {
		return nil, err
	}
	return sitePolicyFromResponse(policyType, uuid, collection, response, status)
}

func sitePolicyEndpoint(siteID string, policyType SitePolicyType, uuid string) (string, string, error) {
	var endpoint, collection string
	switch policyType {
	case SitePortChannelInterface:
		endpoint, collection = "pcsummary", "pcs"
	case SiteVirtualPortChannelInterface:
		endpoint, collection = "vpcsummary", "vpcs"
	default:
		return "", "", fmt.Errorf("unsupported site policy type %q", policyType)
	}

	query := url.Values{"uuid": {uuid}}
	return "api/v1/" + endpoint + "/site/" + url.PathEscape(siteID) + "?" + query.Encode(), collection, nil
}

func sitePolicyFromResponse(
	policyType SitePolicyType, uuid, collection string, response *container.Container, status *http.Response,
) (map[string]any, error) {
	if response == nil {
		return nil, fmt.Errorf("empty %s summary response", policyType)
	}
	if status != nil && status.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s summary returned HTTP status %d", policyType, status.StatusCode)
	}
	if err := client.CheckForErrors(response, http.MethodGet); err != nil {
		return nil, err
	}
	envelope, ok := response.Data().(map[string]any)
	if !ok {
		return nil, fmt.Errorf("invalid %s summary response type %T", policyType, response.Data())
	}
	spec, _, err := MapField(envelope, "spec", RequiredField)
	if err != nil {
		return nil, err
	}
	entries, _, err := ListField(spec, collection, OptionalField)
	if err != nil {
		return nil, err
	}
	if len(entries) != 1 {
		return nil, fmt.Errorf("expected one %s for UUID %q, got %d", policyType, uuid, len(entries))
	}
	entry, ok := entries[0].(map[string]any)
	if !ok {
		return nil, fmt.Errorf("invalid %s summary entry type %T", policyType, entries[0])
	}
	return entry, nil
}
