// Copyright (c) BunnyWay d.o.o.
// SPDX-License-Identifier: MPL-2.0

package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// A script serves its published release only, so a create and every change of the code publish it, once.
func TestComputeScriptIsPublishedOnCreateAndOnUpdate(t *testing.T) {
	published, code := 0, ""
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/publish"):
			published++
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPost && r.URL.Path == "/compute/script":
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"Id":1}`))
		case strings.HasSuffix(r.URL.Path, "/releases/active"):
			_ = json.NewEncoder(w).Encode(ComputeScriptRelease{Uuid: "u", Code: code})
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/code"):
			var body struct{ Code string }
			_ = json.NewDecoder(r.Body).Decode(&body)
			code = body.Code
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPost:
			w.WriteHeader(http.StatusOK)
		default:
			_, _ = w.Write([]byte(`{"Id":1}`))
		}
	}))
	defer server.Close()

	client := NewClient("key", server.URL, server.URL, "test")
	ctx := context.Background()

	for name, apply := range map[string]func() error{
		"create": func() error {
			_, err := client.CreateComputeScript(ctx, ComputeScript{Name: "guard", Content: "a"})
			return err
		},
		"create of a dns script": func() error {
			_, err := client.CreateDnsScript(ctx, ComputeScript{Name: "guard", Content: "a"})
			return err
		},
		"update of a script that was never published": func() error {
			_, err := client.UpdateComputeScript(ctx, ComputeScript{Id: 1, Content: "b"}, ComputeScript{Id: 1, Content: "a"})
			return err
		},
	} {
		published = 0
		if err := apply(); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if published != 1 {
			t.Errorf("%s: published %d times, want 1", name, published)
		}
	}
}
