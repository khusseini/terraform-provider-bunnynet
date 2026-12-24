// Copyright (c) BunnyWay d.o.o.
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"fmt"

	"github.com/bunnyway/terraform-provider-bunnynet/internal/api"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/list"
	listschema "github.com/hashicorp/terraform-plugin-framework/list/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ list.ListResource = &DnsRecordListResource{}
var _ list.ListResourceWithConfigure = &DnsRecordListResource{}

func NewDnsRecordListResource() list.ListResource {
	return &DnsRecordListResource{}
}

type DnsRecordListResource struct {
	client *api.Client
}

type DnsRecordListModel struct {
	Zone    types.Int64  `tfsdk:"zone"`
	Type    types.String `tfsdk:"type"`
	Name    types.String `tfsdk:"name"`
	Comment types.String `tfsdk:"comment"`
}

func (l *DnsRecordListResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_dns_record"
}

func (l *DnsRecordListResource) ListResourceConfigSchema(ctx context.Context, req list.ListResourceSchemaRequest, resp *list.ListResourceSchemaResponse) {
	resp.Schema = listschema.Schema{
		MarkdownDescription: "This list resource lists the DNS records of a zone in [Bunny DNS](https://bunny.net/dns/).",

		Attributes: map[string]listschema.Attribute{
			"zone": listschema.Int64Attribute{
				Required:    true,
				Description: dnsRecordDescription.Zone,
			},
			"type": listschema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "List only the records of this type. A `CNAME` also lists the `Flatten` record at the apex of the zone, which bunny.net stores a `CNAME` there as.",
			},
			"name": listschema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "List only the records of this name. Use <code>name = \"\"</code> for apex domain records.",
			},
			"comment": listschema.StringAttribute{
				Optional:    true,
				Description: "List only the records with this comment.",
			},
		},
	}
}

func (l *DnsRecordListResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (l *DnsRecordListResource) List(ctx context.Context, req list.ListRequest, stream *list.ListResultsStream) {
	var config DnsRecordListModel
	diags := req.Config.Get(ctx, &config)
	if diags.HasError() {
		stream.Results = list.ListResultsStreamDiagnostics(diags)
		return
	}

	zone, err := l.client.GetDnsZoneFresh(ctx, config.Zone.ValueInt64())
	if err != nil {
		stream.Results = list.ListResultsStreamDiagnostics(diagnosticsOf("Error listing dns records", err))
		return
	}

	stream.Results = func(push func(list.ListResult) bool) {
		for _, record := range filterDnsRecords(zone.Records, config) {
			record.Zone = zone.Id

			result := req.NewListResult(ctx)
			result.DisplayName = fmt.Sprintf("%s %s", mapKeyToValue(dnsRecordTypeMap, record.Type), record.Name)

			dataTf, diags := dnsRecordApiToTf(ctx, record, config.Type)
			result.Diagnostics.Append(diags...)
			result.Diagnostics.Append(result.Identity.Set(ctx, dnsRecordIdentityOf(dataTf))...)
			if req.IncludeResource {
				result.Diagnostics.Append(result.Resource.Set(ctx, &dataTf)...)
			}

			if !push(result) {
				return
			}
		}
	}
}

// filterDnsRecords keeps the records that match every field the config gives: its type, name and comment.
func filterDnsRecords(records []api.DnsRecord, config DnsRecordListModel) []api.DnsRecord {
	var out []api.DnsRecord
	for _, record := range records {
		if !config.Type.IsNull() && dnsRecordTypeWritten(record, config.Type) != config.Type.ValueString() {
			continue
		}

		if !config.Name.IsNull() && record.Name != config.Name.ValueString() {
			continue
		}

		if !config.Comment.IsNull() && record.Comment != config.Comment.ValueString() {
			continue
		}

		out = append(out, record)
	}

	return out
}

func diagnosticsOf(summary string, err error) diag.Diagnostics {
	var diags diag.Diagnostics
	diags.AddError(summary, err.Error())

	return diags
}
