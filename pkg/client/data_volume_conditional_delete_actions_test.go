// Copyright (c) ZStack.io, Inc.

package client

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestSupportsConditionalDataVolumeDeletion(t *testing.T) {
	for _, value := range []string{`{}`, `{"ConditionalDataVolumeDeletion":"true"}`, `{"ConditionalDataVolumeDeletion":true}`} {
		t.Run(value, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				if req.Method != http.MethodGet || req.URL.RequestURI() != dataVolumePath+"/capabilities" || req.Header.Get("Authorization") == "" {
					t.Errorf("unexpected capability request: %s %s", req.Method, req.URL.RequestURI())
				}
				w.Header().Set("Content-Type", "application/json")
				fmt.Fprintf(w, `{"capabilities":%s}`, value)
			}))
			defer server.Close()
			supported, err := dataVolumeTestClient(t, server).SupportsConditionalDataVolumeDeletion(context.Background(), dataVolumeID)
			if err != nil || supported != (value == `{"ConditionalDataVolumeDeletion":true}`) {
				t.Fatalf("unexpected capability: %v, %v", supported, err)
			}
		})
	}
}

func TestConditionalDeleteDataVolumeUsesOriginalJob(t *testing.T) {
	for _, tc := range []struct {
		name, disposition, jobState, reply string
		status                             int
	}{
		{"recycle", "Recycle", "succeeded", `{}`, http.StatusOK},
		{"policy_changed", "Direct", "failed", `{"error":{"code":"SYS.1006"}}`, http.StatusServiceUnavailable},
		{"lost_response", "Recycle", "running", "", http.StatusAccepted},
		{"older_cloud", "Recycle", "", "", http.StatusNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var writes atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch {
				case req.Method == http.MethodDelete && req.URL.RequestURI() == dataVolumePath+"/conditional-deletion?expectedDisposition="+tc.disposition:
					writes.Add(1)
					if req.Header.Get("X-Job-UUID") != dataVolumeJob || req.Header.Get("Authorization") == "" {
						t.Error("conditional delete lost the original job or authentication")
					}
					if tc.name == "older_cloud" {
						w.WriteHeader(http.StatusNotFound)
						return
					}
					w.WriteHeader(http.StatusAccepted)
					fmt.Fprintf(w, `{"location":"%s"}`, dataJobPath)
				case req.Method == http.MethodGet && req.URL.RequestURI() == dataJobPath:
					w.WriteHeader(tc.status)
					fmt.Fprint(w, tc.reply)
				default:
					t.Errorf("unexpected request: %s %s", req.Method, req.URL.RequestURI())
					w.WriteHeader(http.StatusBadRequest)
				}
			}))
			defer server.Close()
			ctx := context.Background()
			client := dataVolumeTestClient(t, server)
			if _, err := client.ConditionalDeleteDataVolumeAsync(ctx, dataVolumeJob, dataVolumeID, ""); err != ErrAsyncRequest {
				t.Fatalf("missing disposition accepted: %v", err)
			}
			sent, err := client.ConditionalDeleteDataVolumeAsync(ctx, dataVolumeJob, dataVolumeID, tc.disposition)
			if tc.name == "older_cloud" {
				if err == nil || writes.Load() != 1 {
					t.Fatalf("unsupported route retried or treated as accepted: %+v %v, writes: %d", sent, err, writes.Load())
				}
				return
			}
			if err != nil || sent.State != "accepted" || sent.JobID != dataVolumeJob {
				t.Fatalf("unexpected submit result: %+v, %v", sent, err)
			}
			observed, err := client.QueryDataVolumeDeletion(ctx, dataVolumeJob)
			if err != nil || observed.State != tc.jobState || observed.JobID != dataVolumeJob || writes.Load() != 1 {
				t.Fatalf("unexpected original job result: %+v %v, writes: %d", observed, err, writes.Load())
			}
		})
	}
}
