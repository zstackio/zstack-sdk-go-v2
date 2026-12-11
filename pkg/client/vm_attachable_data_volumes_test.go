// Copyright (c) ZStack.io, Inc.

package client

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestVmAttachableDataVolumesReadsFullInventory(t *testing.T) {
	for _, tc := range []struct {
		name, payload string
		size          int
	}{
		{"empty", `{"inventories":[]}`, 0},
		{"one", `{"inventories":[{"uuid":"` + dataVolumeID + `"}]}`, 1},
		{"many", `{"inventories":[{"uuid":"` + dataVolumeID + `"},{"uuid":"` + dataVolumeJob + `"}]}`, 2},
		{"missing", `{"inventory":{"uuid":"` + dataVolumeID + `"}}`, -1},
		{"null", `{"inventories":null}`, -1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet || r.URL.RequestURI() != "/zstack/v1/vm-instances/"+dataVolumeVM+"/data-volume-candidates" ||
					r.Header.Get("Authorization") == "" {
					t.Errorf("unexpected SDK request: %s %s", r.Method, r.URL.RequestURI())
				}
				fmt.Fprint(w, tc.payload)
			}))
			defer server.Close()
			rows, err := dataVolumeTestClient(t, server).ListVmAttachableDataVolumes(dataVolumeVM)
			if tc.size < 0 {
				if err == nil {
					t.Fatal("missing inventory treated as complete")
				}
				return
			}
			if err != nil || rows == nil || len(rows) != tc.size {
				t.Fatalf("got %v, %v, want %d rows", rows, err, tc.size)
			}
			if len(rows) == 2 && rows[1].UUID != dataVolumeJob {
				t.Fatal("second returned candidate lost its identity")
			}
		})
	}
}
