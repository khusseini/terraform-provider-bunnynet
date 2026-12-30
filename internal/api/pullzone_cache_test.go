// Copyright (c) BunnyWay d.o.o.
// SPDX-License-Identifier: MPL-2.0

package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

// The reads of one run share one call, and an answer that was on its way while the zone changed is not kept.
func TestGetPullzoneCallsOnce(t *testing.T) {
	calls, drop := 0, true
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if drop {
			pullzoneCache.Delete(43)
			drop = false
		}
		_, _ = w.Write([]byte(`{"Id":43}`))
	}))
	defer server.Close()

	client := NewClient("key", server.URL, server.URL, "test")
	for range 4 {
		if _, err := client.GetPullzone(context.Background(), 43); err != nil {
			t.Fatal(err)
		}
	}

	if calls != 2 {
		t.Errorf("calls = %d, want 2: the dropped answer and one for the other reads", calls)
	}
}
