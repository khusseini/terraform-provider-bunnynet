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

var _ list.ListResource = &StorageZoneListResource{}
var _ list.ListResourceWithConfigure = &StorageZoneListResource{}

func NewStorageZoneListResource() list.ListResource {
	return &StorageZoneListResource{}
}

type StorageZoneListResource struct {
	client *api.Client
}

type StorageZoneListModel struct {
	Name types.String `tfsdk:"name"`
}

func (l *StorageZoneListResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_storage_zone"
}

func (l *StorageZoneListResource) ListResourceConfigSchema(ctx context.Context, req list.ListResourceSchemaRequest, resp *list.ListResourceSchemaResponse) {
	resp.Schema = listschema.Schema{
		MarkdownDescription: "This list resource lists the storage zones of the account in [Bunny Storage](https://bunny.net/storage/).",

		Attributes: map[string]listschema.Attribute{
			"name": listschema.StringAttribute{
				Optional:    true,
				Description: "List only the storage zone of this name.",
			},
		},
	}
}

func (l *StorageZoneListResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (l *StorageZoneListResource) List(ctx context.Context, req list.ListRequest, stream *list.ListResultsStream) {
	var config StorageZoneListModel
	diags := req.Config.Get(ctx, &config)
	if diags.HasError() {
		stream.Results = list.ListResultsStreamDiagnostics(diags)
		return
	}

	zones, err := l.client.ListStorageZones(ctx)
	if err != nil {
		stream.Results = list.ListResultsStreamDiagnostics(diagnosticsOf("Error listing zones", err))
		return
	}

	stream.Results = func(push func(list.ListResult) bool) {
		for _, zone := range filterStorageZones(zones, config.Name) {
			result := req.NewListResult(ctx)
			result.DisplayName = zone.Name

			dataTf, diags := storageZoneApiToTf(zone)
			result.Diagnostics.Append(diags...)
			result.Diagnostics.Append(result.Identity.Set(ctx, storageZoneIdentityOf(dataTf))...)
			if req.IncludeResource {
				result.Diagnostics.Append(result.Resource.Set(ctx, &dataTf)...)
			}

			if !push(result) {
				return
			}
		}
	}
}

// filterDnsZones keeps the zones of the name, or all of them when no name is given.
func filterStorageZones(zones []api.StorageZone, name types.String) []api.StorageZone {
	if name.IsNull() || name.IsUnknown() {
		return zones
	}

	var out []api.StorageZone
	for _, zone := range zones {
		if zone.Name == name.ValueString() {
			out = append(out, zone)
		}
	}

	return out
}
