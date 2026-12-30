// Copyright (c) BunnyWay d.o.o.
// SPDX-License-Identifier: MPL-2.0

package api

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

// A refresh asks bunny.net again, so a change made by hand is seen; the reads after it share that one answer.
func TestRefreshPullzoneSeesAChangeMadeElsewhere(t *testing.T) {
	script, calls := 7, 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		_, _ = fmt.Fprintf(w, `{"Id":42,"MiddlewareScriptId":%d}`, script)
	}))
	defer server.Close()

	client := NewClient("key", server.URL, server.URL, "test")
	ctx := context.Background()

	if _, err := client.GetPullzone(ctx, 42); err != nil {
		t.Fatal(err)
	}
	script = 0

	fresh, err := client.RefreshPullzone(ctx, 42)
	if err != nil {
		t.Fatal(err)
	}
	again, err := client.GetPullzone(ctx, 42)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []Pullzone{fresh, again} {
		if p.MiddlewareScriptId != 0 {
			t.Errorf("middleware script = %d, want none", p.MiddlewareScriptId)
		}
	}
	if calls != 2 {
		t.Errorf("calls = %d, want 2", calls)
	}
}
