// Copyright (c) BunnyWay d.o.o.
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"testing"

	"github.com/bunnyway/terraform-provider-bunnynet/internal/api"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func listedRecordIds(records []api.DnsRecord) []int64 {
	var ids []int64
	for _, record := range records {
		ids = append(ids, record.Id)
	}

	return ids
}

func TestFilterDnsRecords(t *testing.T) {
	records := []api.DnsRecord{
		{Id: 1, Type: api.DnsRecordTypeA, Name: "www", Comment: "shop"},
		{Id: 2, Type: api.DnsRecordTypeA, Name: "www", Comment: "someone-else"},
		{Id: 3, Type: 1, Name: "www", Comment: "shop"},
		{Id: 4, Type: dnsRecordTypeFlatten, Name: "", Comment: "shop"},
		{Id: 5, Type: dnsRecordTypeFlatten, Name: "www", Comment: "shop"},
	}

	tests := []struct {
		name   string
		config DnsRecordListModel
		want   []int64
	}{
		{"no filter lists every record", DnsRecordListModel{Type: types.StringNull(), Name: types.StringNull(), Comment: types.StringNull()}, []int64{1, 2, 3, 4, 5}},
		{"type, name and comment all hold", DnsRecordListModel{Type: types.StringValue("A"), Name: types.StringValue("www"), Comment: types.StringValue("shop")}, []int64{1}},
		{"a comment keeps the records of another maker out", DnsRecordListModel{Type: types.StringValue("A"), Name: types.StringValue("www"), Comment: types.StringValue("someone-else")}, []int64{2}},
		{"an empty name is the apex", DnsRecordListModel{Type: types.StringNull(), Name: types.StringValue(""), Comment: types.StringNull()}, []int64{4}},
		{"a CNAME at the apex finds the Flatten record bunny.net stores it as", DnsRecordListModel{Type: types.StringValue("CNAME"), Name: types.StringValue(""), Comment: types.StringValue("shop")}, []int64{4}},
		{"a CNAME elsewhere does not find a Flatten record", DnsRecordListModel{Type: types.StringValue("CNAME"), Name: types.StringValue("www"), Comment: types.StringNull()}, nil},
		{"Flatten finds the Flatten record by its own name", DnsRecordListModel{Type: types.StringValue("Flatten"), Name: types.StringNull(), Comment: types.StringNull()}, []int64{4, 5}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := listedRecordIds(filterDnsRecords(records, test.config))
			if len(got) != len(test.want) {
				t.Fatalf("got records %v, want %v", got, test.want)
			}

			for i := range got {
				if got[i] != test.want[i] {
					t.Fatalf("got records %v, want %v", got, test.want)
				}
			}
		})
	}
}

func TestDnsRecordTypeWritten(t *testing.T) {
	flatten := api.DnsRecord{Type: dnsRecordTypeFlatten, Name: ""}
	if got := dnsRecordTypeWritten(flatten, types.StringValue("CNAME")); got != "CNAME" {
		t.Errorf("a CNAME written at the apex is %q, want CNAME", got)
	}

	if got := dnsRecordTypeWritten(flatten, types.StringNull()); got != "Flatten" {
		t.Errorf("a record nobody wrote is %q, want Flatten", got)
	}

	elsewhere := api.DnsRecord{Type: dnsRecordTypeFlatten, Name: "www"}
	if got := dnsRecordTypeWritten(elsewhere, types.StringValue("CNAME")); got != "Flatten" {
		t.Errorf("a Flatten record that is not at the apex is %q, want Flatten", got)
	}
}

func TestFilterDnsZones(t *testing.T) {
	zones := []api.DnsZone{{Id: 1, Domain: "a.example"}, {Id: 2, Domain: "b.example"}}

	if got := filterDnsZones(zones, types.StringNull()); len(got) != 2 {
		t.Errorf("no domain lists %d zones, want 2", len(got))
	}

	if got := filterDnsZones(zones, types.StringValue("b.example")); len(got) != 1 || got[0].Id != 2 {
		t.Errorf("a domain lists %v, want the zone 2", got)
	}
}
