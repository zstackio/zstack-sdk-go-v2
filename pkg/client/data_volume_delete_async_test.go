// Copyright (c) ZStack.io, Inc.

package client

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestDataVolumeDeleteRecovery(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "" {
			t.Error("unsigned Cloud request")
		}
		switch n := calls.Add(1); n {
		case 1:
			if r.Method != http.MethodDelete || r.URL.RequestURI() != dataVolumePath+"?deleteMode=Permissive" ||
				r.Header.Get("X-Job-UUID") != dataVolumeJob {
				t.Errorf("unexpected submission %s %s", r.Method, r.URL.RequestURI())
			}
			body, err := io.ReadAll(r.Body)
			if err != nil || len(body) != 0 {
				t.Errorf("unexpected submission body %q, %v", body, err)
			}
			// Cloud accepted the write before the client got its response.
			panic(http.ErrAbortHandler)
		case 2, 3:
			if r.Method != http.MethodGet || r.URL.RequestURI() != dataJobPath || r.Header.Get("X-Job-UUID") != "" {
				t.Errorf("recovery did not read the original Job: %s %s", r.Method, r.URL.RequestURI())
			}
			if n == 2 {
				w.WriteHeader(http.StatusNotFound)
			} else {
				fmt.Fprint(w, "{}")
			}
		default:
			t.Errorf("unexpected extra request %d", n)
		}
	}))
	defer server.Close()

	cli := dataVolumeTestClient(t, server)
	ctx := context.Background()
	if _, err := cli.DeleteDataVolumeAsync(ctx, dataVolumeJob, dataVolumeID); !errors.Is(err, ErrAsyncRequest) {
		t.Fatalf("lost response = %v", err)
	}
	if _, err := cli.QueryDataVolumeDeletion(ctx, dataVolumeJob); !errors.Is(err, ErrAsyncNotFound) {
		t.Fatalf("missing job = %v", err)
	}
	result, err := cli.QueryDataVolumeDeletion(ctx, dataVolumeJob)
	if err != nil || result.State != "succeeded" || result.JobID != dataVolumeJob || result.Inventory != nil {
		t.Fatalf("job result = %+v, %v", result, err)
	}
	if calls.Load() != 3 {
		t.Fatalf("requests = %d", calls.Load())
	}
}

func TestDataVolumeDeleteRejectsUnverifiedResults(t *testing.T) {
	for _, tc := range []struct {
		name, body, wantState string
		status                int
		wantErr               error
	}{
		{name: "no job result", status: 204, wantErr: ErrAsyncResponse},
		{name: "null", status: 200, body: "null", wantErr: ErrAsyncResponse},
		{name: "unrelated result", status: 200, body: `{"inventory":{"uuid":"11111111111111111111111111111111"}}`, wantErr: ErrAsyncResponse},
		{name: "wrong job", status: 202, body: `{"location":"/zstack/v1/api-jobs/22222222222222222222222222222222"}`, wantErr: ErrAsyncResponse},
		{name: "Cloud rejection", status: 503, body: `{"error":{"code":"OPERATION_ERROR"}}`, wantState: "failed"},
		{name: "still running", status: 202, wantState: "running"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				fmt.Fprint(w, tc.body)
			}))
			defer server.Close()

			cli := dataVolumeTestClient(t, server)
			result, err := cli.QueryDataVolumeDeletion(context.Background(), dataVolumeJob)
			if !errors.Is(err, tc.wantErr) || result.State != tc.wantState {
				t.Fatalf("job result = %+v, %v", result, err)
			}
		})
	}
}
