package vaultkv_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// Older Vaults answer /sys/mounts with the mounts as top-level keys, and newer
// ones repeat them under "data".
func TestListMountsReadsBothResponseLayouts(t *testing.T) {
	const mounts = `{"secret/": {"type": "kv", "options": {"version": "2"}}}`

	for name, body := range map[string]string{
		"top level":  mounts,
		"under data": `{"request_id": "abc", "data": ` + mounts + `}`,
	} {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write([]byte(body))
			}))
			defer srv.Close()

			got, err := newTestClient(t, srv.URL).ListMounts()
			if err != nil {
				t.Fatalf("ListMounts: %s", err)
			}
			if len(got) != 1 || got["secret"].Type != "kv" {
				t.Fatalf("got mounts %v, want only secret of type kv", got)
			}
		})
	}
}
