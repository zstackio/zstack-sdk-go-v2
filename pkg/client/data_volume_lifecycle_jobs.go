// Copyright (c) ZStack.io, Inc.
package client

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/zstackio/zstack-sdk-go-v2/pkg/param"
)

// ControlDataVolumeAsync submits one detach, ordinary delete, recover, or expunge job.
// The caller supplies the original job ID and confirms the resulting inventory.
func (cli *ZSClient) ControlDataVolumeAsync(ctx context.Context, job, volume, vm, action string) (VMControlResult, error) {
	if cli.readOnly || !asyncID(job) || !asyncID(volume) {
		return VMControlResult{}, ErrAsyncRequest
	}
	job, volume, vm = strings.ToLower(job), strings.ToLower(volume), strings.ToLower(vm)
	path := "v1/volumes/" + volume
	var body []byte
	method := http.MethodDelete
	switch action {
	case "detach":
		if !asyncID(vm) {
			return VMControlResult{}, ErrAsyncRequest
		}
		path += "/vm-instances?vmUuid=" + vm
		body, _ = json.Marshal(struct {
			VM string `json:"vmUuid"`
		}{vm})
	case "delete":
		if vm != "" {
			return VMControlResult{}, ErrAsyncRequest
		}
		path += "?deleteMode=Permissive"
	case "restore", "expunge":
		if vm != "" {
			return VMControlResult{}, ErrAsyncRequest
		}
		method = http.MethodPut
		path += "/actions"
		body = []byte(`{"expungeDataVolume":{}}`)
		if action == "restore" {
			body = []byte(`{"recoverDataVolume":{}}`)
		}
	default:
		return VMControlResult{}, ErrAsyncRequest
	}
	return cli.resourceJobRequest(ctx, job, path, method, body, volumeControlReceipt(action, volume))
}

// QueryDataVolumeControl reads the fixed prior job for the expected action.
func (cli *ZSClient) QueryDataVolumeControl(ctx context.Context, job, volume, action string) (VMControlResult, error) {
	if !asyncID(job) || !asyncID(volume) || (action != "detach" && action != "delete" && action != "restore" && action != "expunge") {
		return VMControlResult{}, ErrAsyncRequest
	}
	job = strings.ToLower(job)
	return cli.resourceJobRequest(ctx, job, "v1/api-jobs/"+job, http.MethodGet, nil, volumeControlReceipt(action, strings.ToLower(volume)))
}

func volumeControlReceipt(action, volume string) func(map[string]json.RawMessage) bool {
	return func(receipt map[string]json.RawMessage) bool {
		if raw, ok := receipt["inventory"]; ok {
			var result struct {
				ID   string `json:"uuid"`
				VM   string `json:"vmInstanceUuid"`
				Type string `json:"type"`
			}
			return json.Unmarshal(raw, &result) == nil && result.ID == volume && result.VM == "" &&
				(action == "detach" || action == "restore" && result.Type == "Data")
		}
		return action != "restore" && emptyVolumeActionReceipt(receipt)
	}
}

func emptyVolumeActionReceipt(receipt map[string]json.RawMessage) bool {
	return len(receipt) == 0 || len(receipt) == 1 && string(receipt["success"]) == "true"
}

// CreateDiskOfferingAsync submits an offering under a caller-assigned identity.
func (cli *ZSClient) CreateDiskOfferingAsync(ctx context.Context, job string, req param.CreateDiskOfferingParam) (VMControlResult, error) {
	id := req.Params.ResourceUuid
	if cli.readOnly || !asyncID(job) || id == nil || !asyncID(*id) || req.Params.DiskSize <= 0 {
		return VMControlResult{}, ErrAsyncRequest
	}
	offering := strings.ToLower(*id)
	req.Params.ResourceUuid = &offering
	body, err := json.Marshal(req)
	if err != nil {
		return VMControlResult{}, ErrAsyncRequest
	}
	return cli.resourceJobRequest(ctx, strings.ToLower(job), "v1/disk-offerings", http.MethodPost, body, volumeOfferingReceipt(offering))
}

// DeleteDiskOfferingAsync submits deletion of the exact offering.
func (cli *ZSClient) DeleteDiskOfferingAsync(ctx context.Context, job, offering string) (VMControlResult, error) {
	if cli.readOnly || !asyncID(job) || !asyncID(offering) {
		return VMControlResult{}, ErrAsyncRequest
	}
	return cli.resourceJobRequest(ctx, strings.ToLower(job), "v1/disk-offerings/"+strings.ToLower(offering)+"?deleteMode=Enforcing", http.MethodDelete, nil, emptyVolumeActionReceipt)
}

// QueryDiskOfferingJob reads the original creation or deletion receipt.
func (cli *ZSClient) QueryDiskOfferingJob(ctx context.Context, job, offering string, deleting bool) (VMControlResult, error) {
	if !asyncID(job) || !asyncID(offering) {
		return VMControlResult{}, ErrAsyncRequest
	}
	match := emptyVolumeActionReceipt
	if !deleting {
		match = volumeOfferingReceipt(strings.ToLower(offering))
	}
	job = strings.ToLower(job)
	return cli.resourceJobRequest(ctx, job, "v1/api-jobs/"+job, http.MethodGet, nil, match)
}

func volumeOfferingReceipt(offering string) func(map[string]json.RawMessage) bool {
	return func(receipt map[string]json.RawMessage) bool {
		var inventory struct {
			ID string `json:"uuid"`
		}
		return json.Unmarshal(receipt["inventory"], &inventory) == nil && inventory.ID == offering
	}
}
