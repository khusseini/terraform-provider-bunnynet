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

var _ list.ListResource = &PullzoneListResource{}
var _ list.ListResourceWithConfigure = &PullzoneListResource{}

func NewPullzoneListResource() list.ListResource {
	return &PullzoneListResource{}
}

type PullzoneListResource struct {
	client *api.Client
}

type PullzoneListModel struct {
	Name types.String `tfsdk:"name"`
}

func (l *PullzoneListResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_pullzone"
}

func (l *PullzoneListResource) ListResourceConfigSchema(ctx context.Context, req list.ListResourceSchemaRequest, resp *list.ListResourceSchemaResponse) {
	resp.Schema = listschema.Schema{
		MarkdownDescription: "This list resource lists the pull zones of the account in [Bunny CDN](https://bunny.net/cdn/).",

		Attributes: map[string]listschema.Attribute{
			"name": listschema.StringAttribute{
				Optional:    true,
				Description: "List only the pull zone of this name.",
			},
		},
	}
}

func (l *PullzoneListResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (l *PullzoneListResource) List(ctx context.Context, req list.ListRequest, stream *list.ListResultsStream) {
	var config PullzoneListModel
	diags := req.Config.Get(ctx, &config)
	if diags.HasError() {
		stream.Results = list.ListResultsStreamDiagnostics(diags)
		return
	}

	zones, err := l.client.ListPullzones(ctx)
	if err != nil {
		stream.Results = list.ListResultsStreamDiagnostics(diagnosticsOf("Error listing zones", err))
		return
	}

	stream.Results = func(push func(list.ListResult) bool) {
		for _, zone := range filterPullzones(zones, config.Name) {
			result := req.NewListResult(ctx)
			result.DisplayName = zone.Name

			dataTf, diags := pullzoneApiToTf(zone)
			result.Diagnostics.Append(diags...)
			result.Diagnostics.Append(result.Identity.Set(ctx, pullzoneIdentityOf(dataTf))...)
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
func filterPullzones(zones []api.Pullzone, name types.String) []api.Pullzone {
	if name.IsNull() || name.IsUnknown() {
		return zones
	}

	var out []api.Pullzone
	for _, zone := range zones {
		if zone.Name == name.ValueString() {
			out = append(out, zone)
		}
	}

	return out
}
