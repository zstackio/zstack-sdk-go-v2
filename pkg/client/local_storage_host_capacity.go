// Copyright (c) ZStack.io, Inc.
package client

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"

	"github.com/zstackio/zstack-sdk-go-v2/pkg/view"
)

// ListLocalStorageHostDiskCapacities lists the capacity of hosts on a primary
// storage. An optional host UUID restricts the result to that specific host.
func (cli *ZSClient) ListLocalStorageHostDiskCapacities(ctx context.Context, storage, host string) ([]view.HostDiskCapacityView, error) {
	if !asyncID(storage) || host != "" && !asyncID(host) {
		return nil, ErrAsyncRequest
	}
	storage, host = strings.ToLower(storage), strings.ToLower(host)
	target := cli.getGetURL("v1/primary-storage/local-storage", storage, "capacities")
	if host != "" {
		target += "?" + url.Values{"hostUuid": {host}}.Encode()
	}
	_, _, response, err := cli.httpGet(ctx, target, true)
	if err != nil {
		return nil, err
	}
	var receipt struct {
		Inventories []struct {
			HostUUID     string `json:"hostUuid"`
			Total        *int64 `json:"totalCapacity"`
			Free         *int64 `json:"availableCapacity"`
			Physical     *int64 `json:"totalPhysicalCapacity"`
			PhysicalFree *int64 `json:"availablePhysicalCapacity"`
		} `json:"inventories"`
	}
	if json.Unmarshal([]byte(response.String()), &receipt) != nil || receipt.Inventories == nil {
		return nil, ErrAsyncResponse
	}
	rows := receipt.Inventories
	result := make([]view.HostDiskCapacityView, 0, len(rows))
	seen := make(map[string]bool, len(rows))
	for _, row := range rows {
		if !asyncID(row.HostUUID) || (host != "" && row.HostUUID != host) || seen[row.HostUUID] ||
			row.Total == nil || row.Free == nil || row.Physical == nil || row.PhysicalFree == nil ||
			*row.Total < 0 || *row.Free < 0 || *row.Physical < 0 || *row.PhysicalFree < 0 {
			return nil, ErrAsyncResponse
		}
		seen[row.HostUUID] = true
		result = append(result, view.HostDiskCapacityView{
			HostUuid: row.HostUUID, TotalCapacity: *row.Total, AvailableCapacity: *row.Free,
			TotalPhysicalCapacity: *row.Physical, AvailablePhysicalCapacity: *row.PhysicalFree,
		})
	}
	return result, nil
}
