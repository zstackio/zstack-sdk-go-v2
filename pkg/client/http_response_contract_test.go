package client

import (
	"io"
	"net/http"
	"testing"

	"github.com/zstackio/zstack-sdk-go-v2/pkg/param"
)

func TestRequiredJSONResponse(t *testing.T) {
	for _, tc := range []struct{ name, body string }{
		{"empty", ""}, {"malformed", `{"inventory":`}, {"null", "null"},
		{"plain_text", "upstream error"}, {"trailing", `{} broken`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cli := newTestZSClient(t, func(w http.ResponseWriter, r *http.Request) {
				_, _ = io.WriteString(w, tc.body)
			})
			var result interface{}
			for _, call := range []struct {
				name   string
				invoke func() error
			}{
				{"post", func() error { return cli.Post("v1/things", nil, &result) }},
				{"put", func() error { return cli.Put("v1/things", "id", nil, &result) }},
				{"list", func() error { return cli.List("v1/things", &param.QueryParam{}, &result) }},
			} {
				t.Run(call.name, func(t *testing.T) {
					if err := call.invoke(); err == nil {
						t.Fatal("expected response decoding error")
					}
				})
			}
		})
	}
}

func TestAsyncPostRejectsEmptyCompletedJob(t *testing.T) {
	cli := newTestZSClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			w.WriteHeader(http.StatusAccepted)
			_, _ = io.WriteString(w, `{"location":"http://`+r.Host+`/zstack/v1/api-jobs/unit"}`)
		}
	})
	var result interface{}
	if err := cli.Post("v1/things", nil, &result); err == nil {
		t.Fatal("expected empty job response error")
	}
}
