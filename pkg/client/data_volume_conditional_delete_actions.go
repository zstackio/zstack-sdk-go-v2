// Copyright (c) ZStack.io, Inc.

package client

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
)

// SupportsConditionalDataVolumeDeletion reports the capability advertised for the exact volume.
// An older Cloud can omit this capability.
func (cli *ZSClient) SupportsConditionalDataVolumeDeletion(ctx context.Context, volume string) (bool, error) {
	if !asyncID(volume) {
		return false, ErrAsyncRequest
	}
	path := cli.getGetURL("v1/volumes", strings.ToLower(volume), "capabilities")
	_, _, reply, err := cli.httpGet(ctx, path, false)
	if err != nil {
		return false, err
	}
	flag, err := reply.Get("capabilities", "ConditionalDataVolumeDeletion")
	if err != nil {
		return false, nil
	}
	supported, _ := flag.Interface().(bool)
	return supported, nil
}

// ConditionalDeleteDataVolumeAsync submits one job that can only apply the
// expected Cloud disposition, either Recycle or Direct. It never retries
// using the ordinary deletion endpoint.
func (cli *ZSClient) ConditionalDeleteDataVolumeAsync(ctx context.Context, job, volume, disposition string) (VMControlResult, error) {
	if cli.readOnly || !asyncID(job) || !asyncID(volume) || (disposition != "Recycle" && disposition != "Direct") {
		return VMControlResult{}, ErrAsyncRequest
	}
	path := "v1/volumes/" + strings.ToLower(volume) + "/conditional-deletion?expectedDisposition=" + disposition
	return cli.resourceJobRequest(ctx, strings.ToLower(job), path, http.MethodDelete, nil, conditionalDeleteReceipt)
}

// QueryDataVolumeDeletion reads the original ordinary or conditional deletion job.
func (cli *ZSClient) QueryDataVolumeDeletion(ctx context.Context, job string) (VMControlResult, error) {
	if !asyncID(job) {
		return VMControlResult{}, ErrAsyncRequest
	}
	job = strings.ToLower(job)
	return cli.resourceJobRequest(ctx, job, "v1/api-jobs/"+job, http.MethodGet, nil, conditionalDeleteReceipt)
}

func conditionalDeleteReceipt(receipt map[string]json.RawMessage) bool {
	return len(receipt) == 0 || len(receipt) == 1 && string(receipt["success"]) == "true"
}
