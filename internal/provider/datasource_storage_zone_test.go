// Copyright (c) BunnyWay d.o.o.
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bunnyway/terraform-provider-bunnynet/internal/api"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// readStorageZone runs the data source once against a local server that lists
// the given zones, and returns what the data source answered.
func readStorageZone(t *testing.T, name string, zones []api.StorageZone) (datasource.ReadResponse, string) {
	t.Helper()

	var search string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		search = r.URL.Query().Get("search")
		_ = json.NewEncoder(w).Encode(zones)
	}))
	t.Cleanup(server.Close)

	ctx := context.Background()
	ds := &StorageZoneDataSource{}
	ds.Configure(ctx, datasource.ConfigureRequest{ProviderData: api.NewClient("key", server.URL, server.URL, "test")}, &datasource.ConfigureResponse{})

	var schemaResp datasource.SchemaResponse
	ds.Schema(ctx, datasource.SchemaRequest{}, &schemaResp)

	objectType := schemaResp.Schema.Type().TerraformType(ctx).(tftypes.Object)
	values := map[string]tftypes.Value{}
	for attr, typ := range objectType.AttributeTypes {
		values[attr] = tftypes.NewValue(typ, nil)
	}
	values["name"] = tftypes.NewValue(tftypes.String, name)

	config := tfsdk.Config{Schema: schemaResp.Schema, Raw: tftypes.NewValue(objectType, values)}
	resp := datasource.ReadResponse{State: tfsdk.State{Schema: schemaResp.Schema, Raw: tftypes.NewValue(objectType, nil)}}
	ds.Read(ctx, datasource.ReadRequest{Config: config}, &resp)

	if search != name {
		t.Fatalf("search %q, want the name to be asked for", search)
	}

	var errs []string
	for _, d := range resp.Diagnostics.Errors() {
		errs = append(errs, d.Summary()+": "+d.Detail())
	}

	return resp, strings.Join(errs, "\n")
}

func TestStorageZoneDataSourceReadsTheZoneOfTheExactName(t *testing.T) {
	zones := []api.StorageZone{
		{Id: 1, Name: "site-assets", Region: "DE", Password: "other"},
		{Id: 2, Name: "site", Region: "NY", Password: "secret", StorageHostname: "ny.storage.example"},
	}

	resp, errs := readStorageZone(t, "site", zones)
	if errs != "" {
		t.Fatalf("errors %q, want none", errs)
	}

	for attr, want := range map[string]string{"region": "NY", "password": "secret", "hostname": "ny.storage.example"} {
		var got string
		resp.State.GetAttribute(context.Background(), path.Root(attr), &got)
		if got != want {
			t.Fatalf("%s %q, want %q", attr, got, want)
		}
	}

	var id int64
	resp.State.GetAttribute(context.Background(), path.Root("id"), &id)
	if id != 2 {
		t.Fatalf("id %d, want 2", id)
	}
}

func TestStorageZoneDataSourceReportsNoMatch(t *testing.T) {
	zones := []api.StorageZone{{Id: 1, Name: "site-assets"}}

	_, errs := readStorageZone(t, "site", zones)
	if !strings.Contains(errs, "Could not fetch storage zone") || !strings.Contains(errs, `storage zone "site" not found`) {
		t.Fatalf("errors %q, want a missing storage zone", errs)
	}
}
