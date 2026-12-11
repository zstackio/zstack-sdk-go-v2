// Copyright (c) ZStack.io, Inc.

package client

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/zstackio/zstack-sdk-go-v2/pkg/param"
)

// DeleteDataVolumeAsync submits ordinary deletion once. The caller must
// persist job and volume before submission and verify the actual storage
// outcome separately from the Cloud Job result.
func (cli *ZSClient) DeleteDataVolumeAsync(ctx context.Context, job, volume string) (DataVolumeAsyncResult, error) {
	if cli.readOnly || !asyncID(job) || !asyncID(volume) {
		return DataVolumeAsyncResult{}, ErrAsyncRequest
	}
	path := "v1/volumes/" + strings.ToLower(volume) + "?deleteMode=" + string(param.DeleteModePermissive)
	return cli.dataVolumeDeletionJob(ctx, strings.ToLower(job), path, http.MethodDelete)
}

// QueryDataVolumeDeletion reads the original Job. Its empty success receipt
// has no volume identity and does not prove that the storage was released.
func (cli *ZSClient) QueryDataVolumeDeletion(ctx context.Context, job string) (DataVolumeAsyncResult, error) {
	if !asyncID(job) {
		return DataVolumeAsyncResult{}, ErrAsyncRequest
	}
	job = strings.ToLower(job)
	return cli.dataVolumeDeletionJob(ctx, job, "v1/api-jobs/"+job, http.MethodGet)
}

func (cli *ZSClient) dataVolumeDeletionJob(ctx context.Context, job, path, method string) (DataVolumeAsyncResult, error) {
	result, err := cli.resourceJobRequest(ctx, job, path, method, nil, func(receipt map[string]json.RawMessage) bool {
		return len(receipt) == 0
	})
	if err != nil {
		return DataVolumeAsyncResult{}, err
	}
	return DataVolumeAsyncResult{State: result.State, JobID: result.JobID}, nil
}
