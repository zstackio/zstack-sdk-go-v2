// Copyright (c) ZStack.io, Inc.

package client

import (
	"strings"

	"github.com/zstackio/zstack-sdk-go-v2/pkg/view"
)

// ListVmAttachableDataVolumes reads the complete candidate inventory for a VM.
// It distinguishes a successfully returned empty list from a missing list.
func (cli *ZSClient) ListVmAttachableDataVolumes(vm string) ([]view.VolumeInventoryView, error) {
	if !asyncID(vm) {
		return nil, ErrAsyncRequest
	}
	rows := make([]view.VolumeInventoryView, 0)
	if err := cli.GetWithSpec("v1/vm-instances", strings.ToLower(vm), "data-volume-candidates", responseKeyInventories, nil, &rows); err != nil {
		return nil, err
	}
	if rows == nil {
		return nil, ErrAsyncResponse
	}
	return rows, nil
}
