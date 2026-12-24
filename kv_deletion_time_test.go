package vaultkv_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// TestKVDeletedFollowsDeletionTime proves that a version counts as deleted
// only once its deletion time has passed. On a mount with
// delete_version_after set, Vault gives every live version a deletion time
// in the future.
func TestKVDeletedFollowsDeletionTime(t *testing.T) {
	stamp := func(d time.Duration) string {
		return time.Now().Add(d).UTC().Format(time.RFC3339Nano)
	}

	for _, tc := range []struct {
		name         string
		deletionTime string
		deleted      bool
	}{
		{"no deletion time", "", false},
		{"scheduled for later", stamp(time.Hour), false},
		{"already passed", stamp(-time.Hour), true},
		{"just deleted by a server whose clock runs ahead", stamp(10 * time.Second), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			version := fmt.Sprintf(`{"created_time":"2024-01-01T00:00:00Z","deletion_time":%q,"destroyed":false`, tc.deletionTime)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch r.URL.Path {
				case "/v1/sys/internal/ui/mounts":
					_, _ = w.Write([]byte(`{"data":{"secret":{"secret/":{"type":"kv","options":{"version":"2"}}}}}`))
				case "/v1/secret/data/thing":
					fmt.Fprintf(w, `{"data":{"data":{"foo":"bar"},"metadata":%s,"version":1}}}`, version)
				case "/v1/secret/metadata/thing":
					fmt.Fprintf(w, `{"data":{"current_version":1,"oldest_version":1,"versions":{"1":%s}}}}`, version)
				default:
					w.WriteHeader(http.StatusNotFound)
					_, _ = w.Write([]byte(`{"errors":[]}`))
				}
			}))
			defer srv.Close()
			kv := newTestClient(t, srv.URL).NewKV()

			var out map[string]string
			meta, err := kv.Get("secret/thing", &out, nil)
			if err != nil {
				t.Fatalf("Get returned error: %s", err)
			}
			if meta.Deleted != tc.deleted {
				t.Errorf("Get: want Deleted %t, got %t", tc.deleted, meta.Deleted)
			}

			versions, err := kv.Versions("secret/thing")
			if err != nil {
				t.Fatalf("Versions returned error: %s", err)
			}
			if len(versions) != 1 {
				t.Fatalf("want 1 version, got %d", len(versions))
			}
			if versions[0].Deleted != tc.deleted {
				t.Errorf("Versions: want Deleted %t, got %t", tc.deleted, versions[0].Deleted)
			}
		})
	}
}
