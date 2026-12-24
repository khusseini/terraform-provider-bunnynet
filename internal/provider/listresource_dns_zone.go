// Copyright (c) BunnyWay d.o.o.
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"fmt"

	"github.com/bunnyway/terraform-provider-bunnynet/internal/api"
	"github.com/hashicorp/terraform-plugin-framework/list"
	listschema "github.com/hashicorp/terraform-plugin-framework/list/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ list.ListResource = &DnsZoneListResource{}
var _ list.ListResourceWithConfigure = &DnsZoneListResource{}

func NewDnsZoneListResource() list.ListResource {
	return &DnsZoneListResource{}
}

type DnsZoneListResource struct {
	client *api.Client
}

type DnsZoneListModel struct {
	Domain types.String `tfsdk:"domain"`
}

func (l *DnsZoneListResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_dns_zone"
}

func (l *DnsZoneListResource) ListResourceConfigSchema(ctx context.Context, req list.ListResourceSchemaRequest, resp *list.ListResourceSchemaResponse) {
	resp.Schema = listschema.Schema{
		MarkdownDescription: "This list resource lists the DNS zones of the account in [Bunny DNS](https://bunny.net/dns/).",

		Attributes: map[string]listschema.Attribute{
			"domain": listschema.StringAttribute{
				Optional:    true,
				Description: "List only the zone of this domain name.",
			},
		},
	}
}

func (l *DnsZoneListResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}

	client, ok := req.ProviderData.(*api.Client)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected List Resource Configure Type",
			fmt.Sprintf("Expected *api.Client, got: %T. Please report this issue to the provider developers.", req.ProviderData),
		)

		return
	}

	l.client = client
}

func (l *DnsZoneListResource) List(ctx context.Context, req list.ListRequest, stream *list.ListResultsStream) {
	var config DnsZoneListModel
	diags := req.Config.Get(ctx, &config)
	if diags.HasError() {
		stream.Results = list.ListResultsStreamDiagnostics(diags)
		return
	}

	zones, err := l.client.ListDnsZones(ctx)
	if err != nil {
		stream.Results = list.ListResultsStreamDiagnostics(diagnosticsOf("Error listing dns zones", err))
		return
	}

	stream.Results = func(push func(list.ListResult) bool) {
		for _, zone := range filterDnsZones(zones, config.Domain) {
			result := req.NewListResult(ctx)
			result.DisplayName = zone.Domain

			dataTf, diags := dnsZoneApiToTf(zone)
			result.Diagnostics.Append(diags...)
			result.Diagnostics.Append(result.Identity.Set(ctx, dnsZoneIdentityOf(dataTf))...)
			if req.IncludeResource {
				result.Diagnostics.Append(result.Resource.Set(ctx, &dataTf)...)
			}

			if !push(result) {
				return
			}
		}
	}
}

// filterDnsZones keeps the zones of the domain, or all of them when no domain is given.
func filterDnsZones(zones []api.DnsZone, domain types.String) []api.DnsZone {
	if domain.IsNull() || domain.IsUnknown() {
		return zones
	}

	var out []api.DnsZone
	for _, zone := range zones {
		if zone.Domain == domain.ValueString() {
			out = append(out, zone)
		}
	}

	return out
}
