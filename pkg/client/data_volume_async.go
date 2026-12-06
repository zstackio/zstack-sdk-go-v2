// Copyright (c) ZStack.io, Inc.
package client

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/zstackio/zstack-sdk-go-v2/pkg/param"
	"github.com/zstackio/zstack-sdk-go-v2/pkg/util/jsonutils"
	"github.com/zstackio/zstack-sdk-go-v2/pkg/view"
)

// DataVolumeAsyncResult reports an API job. Inventory is the job receipt, so
// callers still query current volume placement and attachment before acting.
type DataVolumeAsyncResult struct {
	State, JobID string
	Inventory    *view.VolumeInventoryView
}

// CreateDataVolumeAsync submits once with a job ID and volume UUID persisted
// by the caller. An error can leave the request accepted by the Cloud.
func (cli *ZSClient) CreateDataVolumeAsync(ctx context.Context, job string, params param.CreateDataVolumeParam) (DataVolumeAsyncResult, error) {
	if cli.readOnly || !asyncID(job) || params.Params.ResourceUuid == nil || !asyncID(*params.Params.ResourceUuid) {
		return DataVolumeAsyncResult{}, ErrAsyncRequest
	}
	volume := strings.ToLower(*params.Params.ResourceUuid)
	params.Params.ResourceUuid = &volume
	body, err := json.Marshal(params)
	if err != nil {
		return DataVolumeAsyncResult{}, ErrAsyncRequest
	}
	return cli.dataVolumeJob(ctx, strings.ToLower(job), volume, "", "v1/volumes/data", http.MethodPost, body)
}

// AttachDataVolumeToVmAsync submits once for the existing volume and original
// target VM. The caller persists this action's job ID before submitting.
func (cli *ZSClient) AttachDataVolumeToVmAsync(ctx context.Context, job, volume, vm string, params param.AttachDataVolumeToVmParam) (DataVolumeAsyncResult, error) {
	if cli.readOnly || !asyncID(job) || !asyncID(volume) || !asyncID(vm) {
		return DataVolumeAsyncResult{}, ErrAsyncRequest
	}
	volume, vm = strings.ToLower(volume), strings.ToLower(vm)
	body, err := json.Marshal(params)
	if err != nil {
		return DataVolumeAsyncResult{}, ErrAsyncRequest
	}
	return cli.dataVolumeJob(ctx, strings.ToLower(job), volume, vm, "v1/volumes/"+volume+"/vm-instances/"+vm, http.MethodPost, body)
}

// QueryDataVolumeCreation reads only the original job for the expected volume.
func (cli *ZSClient) QueryDataVolumeCreation(ctx context.Context, job, volume string) (DataVolumeAsyncResult, error) {
	if !asyncID(job) || !asyncID(volume) {
		return DataVolumeAsyncResult{}, ErrAsyncRequest
	}
	job = strings.ToLower(job)
	return cli.dataVolumeJob(ctx, job, strings.ToLower(volume), "", "v1/api-jobs/"+job, http.MethodGet, nil)
}

// QueryDataVolumeAttachment reads the original attachment job and checks both
// identities in the receipt. A missing job remains unknown.
func (cli *ZSClient) QueryDataVolumeAttachment(ctx context.Context, job, volume, vm string) (DataVolumeAsyncResult, error) {
	if !asyncID(job) || !asyncID(volume) || !asyncID(vm) {
		return DataVolumeAsyncResult{}, ErrAsyncRequest
	}
	job = strings.ToLower(job)
	return cli.dataVolumeJob(ctx, job, strings.ToLower(volume), strings.ToLower(vm), "v1/api-jobs/"+job, http.MethodGet, nil)
}

func (cli *ZSClient) dataVolumeJob(ctx context.Context, job, volume, vm, path, method string, body []byte) (DataVolumeAsyncResult, error) {
	var inventory *view.VolumeInventoryView
	result, err := cli.resourceJobRequest(ctx, job, path, method, body, func(receipt map[string]json.RawMessage) bool {
		raw, err := jsonutils.Parse(receipt["inventory"])
		if err != nil || raw == nil {
			return false
		}
		var observed view.VolumeInventoryView
		if raw.Unmarshal(&observed) != nil || observed.UUID != volume || (observed.Type != "" && observed.Type != "Data") || observed.VmInstanceUuid != vm {
			return false
		}
		inventory = &observed
		return true
	})
	if err != nil {
		return DataVolumeAsyncResult{}, err
	}
	return DataVolumeAsyncResult{State: result.State, JobID: result.JobID, Inventory: inventory}, nil
}
