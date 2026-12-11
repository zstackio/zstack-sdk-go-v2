package client

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/zstackio/zstack-sdk-go-v2/pkg/param"
)

func TestDataVolumeLifecycleOriginalJobs(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		action, method, path, receipt string
	}{
		{"detach", http.MethodDelete, dataVolumePath + "/vm-instances?vmUuid=" + dataVolumeVM, `{"inventory":{"uuid":"` + dataVolumeID + `"}}`},
		{"delete", http.MethodDelete, dataVolumePath + "?deleteMode=Permissive", `{}`},
		{"restore", http.MethodPut, dataVolumePath + "/actions", `{"inventory":{"uuid":"` + dataVolumeID + `","type":"Data"}}`},
		{"expunge", http.MethodPut, dataVolumePath + "/actions", `{"success":true}`},
		{"create-offering", http.MethodPost, "/zstack/v1/disk-offerings", `{"inventory":{"uuid":"` + dataVolumeID + `"}}`},
		{"delete-offering", http.MethodDelete, "/zstack/v1/disk-offerings/" + dataVolumeID + "?deleteMode=Enforcing", `{}`},
	} {
		t.Run(tc.action, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				if req.Method == http.MethodGet && req.URL.RequestURI() == dataJobPath {
					fmt.Fprint(w, tc.receipt)
					return
				}
				if req.Method != tc.method || req.URL.RequestURI() != tc.path || req.Header.Get("X-Job-UUID") != dataVolumeJob ||
					req.Header.Get("Authorization") == "" {
					t.Errorf("unexpected request: %s %s", req.Method, req.URL.RequestURI())
				}
				if tc.action == "restore" {
					body, err := io.ReadAll(req.Body)
					if err != nil || string(body) != `{"recoverDataVolume":{}}` {
						t.Errorf("unexpected recovery body %q: %v", body, err)
					}
				}
				w.WriteHeader(http.StatusAccepted)
				fmt.Fprintf(w, `{"location":%q}`, dataJobPath)
			}))
			defer server.Close()
			client := dataVolumeTestClient(t, server)
			var sent, observed VMControlResult
			var err error
			switch tc.action {
			case "create-offering":
				id := dataVolumeID
				sent, err = client.CreateDiskOfferingAsync(ctx, dataVolumeJob, param.CreateDiskOfferingParam{Params: param.CreateDiskOfferingParamDetail{ResourceUuid: &id, DiskSize: 1}})
			case "delete-offering":
				sent, err = client.DeleteDiskOfferingAsync(ctx, dataVolumeJob, dataVolumeID)
			default:
				vm := ""
				if tc.action == "detach" {
					vm = dataVolumeVM
				}
				sent, err = client.ControlDataVolumeAsync(ctx, dataVolumeJob, dataVolumeID, vm, tc.action)
			}
			if err != nil || sent.State != "accepted" || sent.JobID != dataVolumeJob {
				t.Fatalf("bad submission: %+v, %v", sent, err)
			}
			if tc.action == "create-offering" || tc.action == "delete-offering" {
				observed, err = client.QueryDiskOfferingJob(ctx, dataVolumeJob, dataVolumeID, tc.action == "delete-offering")
			} else {
				observed, err = client.QueryDataVolumeControl(ctx, dataVolumeJob, dataVolumeID, tc.action)
			}
			if err != nil || observed.State != "succeeded" || observed.JobID != dataVolumeJob {
				t.Fatalf("bad original-job result: %+v, %v", observed, err)
			}
		})
	}
}

func TestRestoreDataVolumeRejectsUnrelatedReceipt(t *testing.T) {
	for _, receipt := range []string{
		`{}`,
		`{"inventory":{"uuid":"` + dataVolumeVM + `","type":"Data"}}`,
		`{"inventory":{"uuid":"` + dataVolumeID + `","type":"Root"}}`,
		`{"inventory":{"uuid":"` + dataVolumeID + `","type":"Data","vmInstanceUuid":"` + dataVolumeVM + `"}}`,
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			if req.Method != http.MethodGet || req.URL.RequestURI() != dataJobPath {
				t.Errorf("query did not use original job: %s %s", req.Method, req.URL.RequestURI())
			}
			fmt.Fprint(w, receipt)
		}))
		result, err := dataVolumeTestClient(t, server).QueryDataVolumeControl(context.Background(), dataVolumeJob, dataVolumeID, "restore")
		server.Close()
		if err != ErrAsyncResponse || result.State != "" {
			t.Errorf("unverified receipt %s: %+v, %v", receipt, result, err)
		}
	}
}
