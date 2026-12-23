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

// readDnsRecord runs the data source once against a local server that answers
// with the records of one zone, and returns what the data source answered.
func readDnsRecord(t *testing.T, zone int64, records []api.DnsRecord, id *int64) (datasource.ReadResponse, string) {
	t.Helper()

	return dnsRecordReader(t, zone, &records)(id)
}

// dnsRecordReader returns a function that runs the data source against a local
// server that answers with the records of one zone as they are when it is called.
func dnsRecordReader(t *testing.T, zone int64, records *[]api.DnsRecord) func(id *int64) (datasource.ReadResponse, string) {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(api.DnsZone{Id: zone, Domain: "example.test", Records: *records})
	}))
	t.Cleanup(server.Close)

	ctx := context.Background()
	ds := &DnsRecordDataSource{}
	ds.Configure(ctx, datasource.ConfigureRequest{ProviderData: api.NewClient("key", server.URL, server.URL, "test")}, &datasource.ConfigureResponse{})

	var schemaResp datasource.SchemaResponse
	ds.Schema(ctx, datasource.SchemaRequest{}, &schemaResp)

	return func(id *int64) (datasource.ReadResponse, string) {
		return readWith(ctx, ds, schemaResp, zone, id)
	}
}

func readWith(ctx context.Context, ds *DnsRecordDataSource, schemaResp datasource.SchemaResponse, zone int64, id *int64) (datasource.ReadResponse, string) {
	objectType := schemaResp.Schema.Type().TerraformType(ctx).(tftypes.Object)
	values := map[string]tftypes.Value{}
	for name, typ := range objectType.AttributeTypes {
		values[name] = tftypes.NewValue(typ, nil)
	}
	values["zone"] = tftypes.NewValue(tftypes.Number, zone)
	values["name"] = tftypes.NewValue(tftypes.String, "www")
	values["type"] = tftypes.NewValue(tftypes.String, "A")
	if id != nil {
		values["id"] = tftypes.NewValue(tftypes.Number, *id)
	}

	config := tfsdk.Config{Schema: schemaResp.Schema, Raw: tftypes.NewValue(objectType, values)}
	resp := datasource.ReadResponse{State: tfsdk.State{Schema: schemaResp.Schema, Raw: tftypes.NewValue(objectType, nil)}}
	ds.Read(ctx, datasource.ReadRequest{Config: config}, &resp)

	var errs []string
	for _, d := range resp.Diagnostics.Errors() {
		errs = append(errs, d.Summary()+": "+d.Detail())
	}

	return resp, strings.Join(errs, "\n")
}

func TestDnsRecordDataSourceRefusesMoreThanOneMatch(t *testing.T) {
	records := []api.DnsRecord{
		{Id: 1, Type: api.DnsRecordTypeA, Name: "www", Value: "192.0.2.1"},
		{Id: 2, Type: api.DnsRecordTypeA, Name: "www", Value: "192.0.2.2"},
		{Id: 3, Type: api.DnsRecordTypeAAAA, Name: "www", Value: "2001:db8::1"},
	}

	_, errs := readDnsRecord(t, 9001, records, nil)
	if !strings.Contains(errs, "Found more than one DNS record") || !strings.Contains(errs, "2 records A www") {
		t.Fatalf("errors %q, want the two matching records to be refused", errs)
	}
}

func TestDnsRecordDataSourceReadsTheOneMatch(t *testing.T) {
	records := []api.DnsRecord{
		{Id: 1, Type: api.DnsRecordTypeA, Name: "www", Value: "192.0.2.1"},
		{Id: 3, Type: api.DnsRecordTypeAAAA, Name: "www", Value: "2001:db8::1"},
		{Id: 4, Type: api.DnsRecordTypeA, Name: "other", Value: "192.0.2.4"},
	}

	resp, errs := readDnsRecord(t, 9002, records, nil)
	if errs != "" {
		t.Fatalf("errors %q, want none", errs)
	}

	var value string
	resp.State.GetAttribute(context.Background(), path.Root("value"), &value)
	if value != "192.0.2.1" {
		t.Fatalf("value %q, want 192.0.2.1", value)
	}
}

func TestDnsRecordDataSourceChoosesAmongMatchesById(t *testing.T) {
	records := []api.DnsRecord{
		{Id: 1, Type: api.DnsRecordTypeA, Name: "www", Value: "192.0.2.1"},
		{Id: 2, Type: api.DnsRecordTypeA, Name: "www", Value: "192.0.2.2"},
	}
	id := int64(2)

	resp, errs := readDnsRecord(t, 9003, records, &id)
	if errs != "" {
		t.Fatalf("errors %q, want none", errs)
	}

	var value string
	resp.State.GetAttribute(context.Background(), path.Root("value"), &value)
	if value != "192.0.2.2" {
		t.Fatalf("value %q, want 192.0.2.2", value)
	}
}

func TestDnsRecordDataSourceReportsNoMatch(t *testing.T) {
	_, errs := readDnsRecord(t, 9004, nil, nil)
	if !strings.Contains(errs, "Could not find DNS record") {
		t.Fatalf("errors %q, want a missing record", errs)
	}
}

func TestDnsRecordDataSourceSeesARecordAddedAtTheVendorAfterTheFirstRead(t *testing.T) {
	records := []api.DnsRecord{{Id: 1, Type: api.DnsRecordTypeA, Name: "www", Value: "192.0.2.1"}}
	read := dnsRecordReader(t, 9005, &records)

	if _, errs := read(nil); errs != "" {
		t.Fatalf("errors %q, want none while the zone holds one record", errs)
	}

	records = append(records, api.DnsRecord{Id: 2, Type: api.DnsRecordTypeA, Name: "www", Value: "192.0.2.2"})

	_, errs := read(nil)
	if !strings.Contains(errs, "Found more than one DNS record") {
		t.Fatalf("errors %q, want the record added at the vendor to be seen and refused", errs)
	}
}
