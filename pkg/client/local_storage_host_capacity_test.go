package client

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLocalStorageHostCapacities(t *testing.T) {
	const item = `{"hostUuid":"` + dataVolumeVM + `","totalCapacity":9007199254740993,"availableCapacity":0,"totalPhysicalCapacity":100,"availablePhysicalCapacity":0}`
	for _, fixture := range []struct {
		name, response, host string
		want                 int
	}{
		{"empty", `{"inventories":[]}`, "", 0},
		{"exact host", `{"inventories":[` + item + `]}`, dataVolumeVM, 1},
		{"wrong host", `{"inventories":[` + item + `]}`, dataVolumeJob, -1},
		{"duplicate host", `{"inventories":[` + item + "," + item + `]}`, "", -1},
		{"unknown capacity", `{"inventories":[{"hostUuid":"` + dataVolumeVM + `","totalCapacity":1}]}`, "", -1},
		{"missing list", `{}`, "", -1},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				if req.Method != http.MethodGet || req.URL.Path != "/zstack/v1/primary-storage/local-storage/"+dataVolumeID+"/capacities" ||
					req.URL.Query().Get("hostUuid") != fixture.host || req.Header.Get("Authorization") == "" {
					t.Errorf("unexpected signed request: %s %s", req.Method, req.URL.RequestURI())
				}
				w.Header().Set("Content-Type", "application/json")
				fmt.Fprint(w, fixture.response)
			}))
			defer server.Close()
			got, err := dataVolumeTestClient(t, server).ListLocalStorageHostDiskCapacities(context.Background(), dataVolumeID, fixture.host)
			if fixture.want < 0 {
				if err == nil {
					t.Fatalf("unknown or wrong capacity accepted: %v", got)
				}
				return
			}
			if err != nil || len(got) != fixture.want || len(got) == 1 && (got[0].TotalCapacity != 9007199254740993 || got[0].AvailableCapacity != 0) {
				t.Fatalf("wrong capacity: %+v, %v", got, err)
			}
		})
	}
}
