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

// scriptStub holds one script: its draft code, its live code if any, and whether a publish fails.
type scriptStub struct {
	draft, live string
	fail        bool
	published   int
	// ignore answers a publish with success and changes nothing; other is a draft another run writes right before it.
	ignore bool
	other  string
}

func (s *scriptStub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case strings.HasSuffix(r.URL.Path, "/publish") && s.fail:
		w.WriteHeader(http.StatusInternalServerError)
	case strings.HasSuffix(r.URL.Path, "/publish"):
		if s.other != "" {
			s.draft = s.other
		}
		if !s.ignore {
			s.live = s.draft
		}
		s.published++
		w.WriteHeader(http.StatusNoContent)
	case strings.HasSuffix(r.URL.Path, "/releases/active") && s.live == "":
		w.WriteHeader(http.StatusNotFound)
	case strings.HasSuffix(r.URL.Path, "/releases/active"):
		_ = json.NewEncoder(w).Encode(ComputeScriptRelease{Uuid: "u", Code: s.live})
	case strings.HasSuffix(r.URL.Path, "/code") && r.Method == http.MethodPost:
		var body struct{ Code string }
		_ = json.NewDecoder(r.Body).Decode(&body)
		s.draft = body.Code
		w.WriteHeader(http.StatusNoContent)
	case strings.HasSuffix(r.URL.Path, "/code"):
		_ = json.NewEncoder(w).Encode(map[string]string{"code": s.draft})
	case r.Method == http.MethodPost && r.URL.Path == "/compute/script":
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"Id":1}`))
	default:
		_, _ = w.Write([]byte(`{"Id":1}`))
	}
}

// A script whose live release is not the wished content differs, so that the next apply publishes it.
func TestComputeScriptWithoutItsReleaseDiffersUntilPublished(t *testing.T) {
	stub := &scriptStub{fail: true}
	server := httptest.NewServer(stub)
	defer server.Close()
	client := NewClient("key", server.URL, server.URL, "test")
	ctx := context.Background()
	wish := ComputeScript{Id: 1, Name: "guard", Content: "a"}

	// apply does what a plan does: read, and update when the content differs.
	apply := func() (changed bool) {
		t.Helper()
		held, err := client.GetComputeScript(ctx, 1)
		if err != nil {
			t.Fatal(err)
		}
		if held.Content == wish.Content {
			return false
		}
		if _, err := client.UpdateComputeScript(ctx, wish, held); err != nil {
			t.Fatal(err)
		}
		return true
	}

	if _, err := client.CreateComputeScript(ctx, wish); err == nil {
		t.Fatal("a create whose publish fails ended without an error")
	}
	if _, err := client.UpdateComputeScript(ctx, wish, ComputeScript{Id: 1}); err == nil {
		t.Fatal("an update whose publish fails ended without an error")
	}
	stub.fail = false
	if !apply() || stub.live != "a" {
		t.Fatalf("after a failed publish the next apply did not publish: live %q", stub.live)
	}
	if apply() {
		t.Fatal("an apply of a published script changed something")
	}
	for name, live := range map[string]string{"switched off": "", "another release": "old"} {
		stub.live = live
		if !apply() || stub.live != "a" {
			t.Errorf("%s: not published again, live %q", name, stub.live)
		}
	}
}

// A publish that succeeds but leaves another code live ends the call with an error.
func TestComputeScriptPublishIsReadBack(t *testing.T) {
	for name, stub := range map[string]*scriptStub{
		"publish changes nothing":  {ignore: true},
		"another draft in between": {other: "theirs"},
	} {
		server := httptest.NewServer(stub)
		client := NewClient("key", server.URL, server.URL, "test")
		ctx := context.Background()
		wish := ComputeScript{Id: 1, Name: "guard", Content: "a"}
		if _, err := client.CreateComputeScript(ctx, wish); err == nil {
			t.Errorf("%s: create ended without an error", name)
		}
		if _, err := client.UpdateComputeScript(ctx, wish, ComputeScript{Id: 1, Name: "guard"}); err == nil {
			t.Errorf("%s: update ended without an error", name)
		}
		server.Close()
	}
}
