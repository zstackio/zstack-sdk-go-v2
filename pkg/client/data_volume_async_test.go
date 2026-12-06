package client

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/zstackio/zstack-sdk-go-v2/pkg/param"
)

const (
	dataVolumeID   = "11111111111111111111111111111111"
	dataVolumeVM   = "22222222222222222222222222222222"
	dataVolumeJob  = "33333333333333333333333333333333"
	dataVolumePath = "/zstack/v1/volumes/" + dataVolumeID
	dataJobPath    = "/zstack/v1/api-jobs/" + dataVolumeJob
)

func dataVolumeTestClient(t *testing.T, server *httptest.Server) *ZSClient {
	t.Helper()
	address, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(address.Port())
	if err != nil {
		t.Fatal(err)
	}
	config := NewZSConfig(address.Hostname(), port, "zstack").AccessKey("test-ak", "test-sk").RetryTimes(2)
	return &ZSClient{ZSHttpClient: &ZSHttpClient{ZSConfig: config, httpClient: server.Client()}}
}

func TestDataVolumeAttachableVMs(t *testing.T) {
	for _, tc := range []struct {
		name, payload string
		want          []string
	}{
		{"empty", `{"inventories":[]}`, []string{}},
		{"one", `{"inventories":[{"uuid":"` + dataVolumeVM + `"}]}`, []string{dataVolumeVM}},
		{"multiple", `{"inventories":[{"uuid":"` + dataVolumeVM + `"},{"uuid":"` + dataVolumeJob + `"}]}`, []string{dataVolumeVM, dataVolumeJob}},
		{"missing", `{}`, nil},
		{"null", `{"inventories":null}`, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				if req.Method != http.MethodGet || req.URL.RequestURI() != dataVolumePath+"/candidate-vm-instances" || req.Header.Get("Authorization") == "" {
					t.Errorf("unexpected candidate request: %s %s", req.Method, req.URL.RequestURI())
				}
				w.Header().Set("Content-Type", "application/json")
				fmt.Fprint(w, tc.payload)
			}))
			defer server.Close()
			got, err := dataVolumeTestClient(t, server).GetDataVolumeAttachableVm(dataVolumeID)
			if tc.want == nil {
				if err == nil {
					t.Fatal("missing candidate list treated as an empty result")
				}
				return
			}
			ids := make([]string, 0, len(got))
			for _, vm := range got {
				ids = append(ids, vm.UUID)
			}
			if err != nil || !reflect.DeepEqual(ids, tc.want) {
				t.Fatalf("candidates %v, error %v, want %v", ids, err, tc.want)
			}
		})
	}
}

func TestDataVolumeJobRecovery(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name, path, receipt string
		submit              func(*ZSClient) (DataVolumeAsyncResult, error)
		query               func(*ZSClient) (DataVolumeAsyncResult, error)
	}{
		{"create", "/zstack/v1/volumes/data", `{"inventory":{"uuid":"` + dataVolumeID + `","type":"Data","size":1073741824,"createDate":"2026-12-06 12:00:01"}}`, func(cli *ZSClient) (DataVolumeAsyncResult, error) {
			id := dataVolumeID
			return cli.CreateDataVolumeAsync(ctx, dataVolumeJob, param.CreateDataVolumeParam{Params: param.CreateDataVolumeParamDetail{ResourceUuid: &id, Name: "验收盘"}})
		}, func(cli *ZSClient) (DataVolumeAsyncResult, error) {
			return cli.QueryDataVolumeCreation(ctx, dataVolumeJob, dataVolumeID)
		}},
		{"attach", dataVolumePath + "/vm-instances/" + dataVolumeVM, `{"inventory":{"uuid":"` + dataVolumeID + `","vmInstanceUuid":"` + dataVolumeVM + `","type":"Data","size":1073741824}}`, func(cli *ZSClient) (DataVolumeAsyncResult, error) {
			return cli.AttachDataVolumeToVmAsync(ctx, dataVolumeJob, dataVolumeID, dataVolumeVM, param.AttachDataVolumeToVmParam{})
		}, func(cli *ZSClient) (DataVolumeAsyncResult, error) {
			return cli.QueryDataVolumeAttachment(ctx, dataVolumeJob, dataVolumeID, dataVolumeVM)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				if req.Header.Get("Authorization") == "" {
					t.Error("unsigned request")
				}
				w.Header().Set("Content-Type", "application/json")
				switch count := calls.Add(1); count {
				case 1:
					if req.Method != http.MethodPost || req.URL.RequestURI() != tc.path || req.Header.Get("X-Job-UUID") != dataVolumeJob || req.Header.Get("Content-Type") != "application/json; charset=utf-8" {
						t.Error("submission did not use the persisted job and target")
					}
					var body param.CreateDataVolumeParam
					if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
						t.Error("invalid request body", err)
					}
					if tc.name == "create" && (body.Params.ResourceUuid == nil || *body.Params.ResourceUuid != dataVolumeID || body.Params.Name != "验收盘") {
						t.Error("creation lost the persisted volume UUID or description")
					}
					panic(http.ErrAbortHandler) // The Cloud accepted the mutation, then the response was lost.
				case 2, 3:
					if req.Method != http.MethodGet || req.URL.RequestURI() != dataJobPath || req.Header.Get("X-Job-UUID") != "" {
						t.Error("recovery did not query only the original job")
					}
					if count == 2 {
						w.WriteHeader(http.StatusAccepted)
						return
					}
					fmt.Fprint(w, tc.receipt)
				default:
					t.Error("unexpected repeated request")
				}
			}))
			defer server.Close()
			if got, err := tc.submit(dataVolumeTestClient(t, server)); err != ErrAsyncRequest || got.State != "" || calls.Load() != 1 {
				t.Fatalf("lost response should leave one unknown write: %+v, %v, calls=%d", got, err, calls.Load())
			}
			reopened := dataVolumeTestClient(t, server)
			reopened.readOnly = true
			if got, err := tc.query(reopened); err != nil || got.State != "running" || got.JobID != dataVolumeJob || got.Inventory != nil || calls.Load() != 2 {
				t.Fatalf("expected original pending job: %+v, %v, calls=%d", got, err, calls.Load())
			}
			got, err := tc.query(reopened)
			if err != nil || got.State != "succeeded" || got.JobID != dataVolumeJob || got.Inventory == nil || got.Inventory.UUID != dataVolumeID || got.Inventory.Size != 1073741824 || calls.Load() != 3 {
				t.Fatalf("expected original completed job: %+v, %v, calls=%d", got, err, calls.Load())
			}
		})
	}
}

func TestDataVolumeAttachmentJobReceipts(t *testing.T) {
	for _, tc := range []struct {
		name, body, state string
		status            int
		wantErr           error
	}{
		{"accepted original job", `{"location":"http://cloud-internal.example/zstack/v1/api-jobs/` + dataVolumeJob + `"}`, "accepted", 202, nil},
		{"unrelated job", `{"location":"/zstack/v1/api-jobs/` + dataVolumeID + `"}`, "", 202, ErrAsyncResponse},
		{"definite failure", `{"error":{"code":"TEST.FAILURE"}}`, "failed", 503, nil},
		{"unknown failure", `{}`, "", 503, ErrAsyncResponse},
		{"expired job", ``, "", 404, ErrAsyncNotFound},
		{"wrong volume", `{"inventory":{"uuid":"` + dataVolumeJob + `","vmInstanceUuid":"` + dataVolumeVM + `"}}`, "", 200, ErrAsyncResponse},
		{"wrong VM", `{"inventory":{"uuid":"` + dataVolumeID + `","vmInstanceUuid":"` + dataVolumeJob + `"}}`, "", 200, ErrAsyncResponse},
		{"missing VM", `{"inventory":{"uuid":"` + dataVolumeID + `"}}`, "", 200, ErrAsyncResponse},
		{"root volume", `{"inventory":{"uuid":"` + dataVolumeID + `","vmInstanceUuid":"` + dataVolumeVM + `","type":"Root"}}`, "", 200, ErrAsyncResponse},
		{"unrelated success", `{"success":true}`, "", 200, ErrAsyncResponse},
		{"redirect", ``, "", 307, ErrAsyncResponse},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				calls.Add(1)
				w.Header().Set("Location", "/unexpected")
				w.WriteHeader(tc.status)
				fmt.Fprint(w, tc.body)
			}))
			defer server.Close()
			cli := dataVolumeTestClient(t, server)
			var result DataVolumeAsyncResult
			var err error
			if tc.status == 202 || tc.status == 307 {
				result, err = cli.AttachDataVolumeToVmAsync(context.Background(), dataVolumeJob, dataVolumeID, dataVolumeVM, param.AttachDataVolumeToVmParam{})
			} else {
				result, err = cli.QueryDataVolumeAttachment(context.Background(), dataVolumeJob, dataVolumeID, dataVolumeVM)
			}
			if err != tc.wantErr || result.State != tc.state || result.Inventory != nil || calls.Load() != 1 {
				t.Fatalf("result %+v, error %v, requests %d", result, err, calls.Load())
			}
		})
	}
}

func TestDataVolumeRejectsInvalidIDsAndReadOnlyWrites(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		t.Error("invalid or prohibited request reached the Cloud")
	}))
	defer server.Close()
	ctx := context.Background()
	cli := dataVolumeTestClient(t, server)
	if _, err := cli.GetDataVolumeAttachableVm(strings.Repeat("a", 32) + "/actions"); err != ErrAsyncRequest {
		t.Fatal("candidate query accepted invalid ID", err)
	}
	if _, err := cli.CreateDataVolumeAsync(ctx, dataVolumeJob, param.CreateDataVolumeParam{}); err != ErrAsyncRequest {
		t.Fatal("creation accepted missing resource UUID", err)
	}
	cli.readOnly = true
	volume := dataVolumeID
	if _, err := cli.CreateDataVolumeAsync(ctx, dataVolumeJob, param.CreateDataVolumeParam{Params: param.CreateDataVolumeParamDetail{ResourceUuid: &volume}}); err != ErrAsyncRequest {
		t.Fatal("read-only SDK accepted creation", err)
	}
	if _, err := cli.AttachDataVolumeToVmAsync(ctx, dataVolumeJob, dataVolumeID, dataVolumeVM, param.AttachDataVolumeToVmParam{}); err != ErrAsyncRequest {
		t.Fatal("read-only SDK accepted attachment", err)
	}
}

func TestDataVolumeCreationRejectsAnAttachmentReceipt(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		fmt.Fprintf(w, `{"inventory":{"uuid":%q,"type":"Data","vmInstanceUuid":%q}}`, dataVolumeID, dataVolumeVM)
	}))
	defer server.Close()
	result, err := dataVolumeTestClient(t, server).QueryDataVolumeCreation(context.Background(), dataVolumeJob, dataVolumeID)
	if err != ErrAsyncResponse || result.Inventory != nil {
		t.Fatalf("attachment receipt accepted as independent volume creation: %+v, %v", result, err)
	}
}
