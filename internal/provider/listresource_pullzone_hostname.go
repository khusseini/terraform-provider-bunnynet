// Copyright (c) BunnyWay d.o.o.
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"errors"
	"fmt"

	"github.com/bunnyway/terraform-provider-bunnynet/internal/api"
	"github.com/hashicorp/terraform-plugin-framework/list"
	listschema "github.com/hashicorp/terraform-plugin-framework/list/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ list.ListResource = &PullzoneHostnameListResource{}
var _ list.ListResourceWithConfigure = &PullzoneHostnameListResource{}

func NewPullzoneHostnameListResource() list.ListResource {
	return &PullzoneHostnameListResource{}
}

type PullzoneHostnameListResource struct {
	client *api.Client
}

type PullzoneHostnameListModel struct {
	Pullzone types.Int64  `tfsdk:"pullzone"`
	Name     types.String `tfsdk:"name"`
}

func (l *PullzoneHostnameListResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_pullzone_hostname"
}

func (l *PullzoneHostnameListResource) ListResourceConfigSchema(ctx context.Context, req list.ListResourceSchemaRequest, resp *list.ListResourceSchemaResponse) {
	resp.Schema = listschema.Schema{
		MarkdownDescription: "This list resource lists the host names of a pull zone in [Bunny CDN](https://bunny.net/cdn/).",

		Attributes: map[string]listschema.Attribute{
			"pullzone": listschema.Int64Attribute{
				Required:    true,
				Description: "The ID of the pull zone whose host names are listed.",
			},
			"name": listschema.StringAttribute{
				Optional:    true,
				Description: "List only the host name of this name.",
			},
		},
	}
}

func (l *PullzoneHostnameListResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (l *PullzoneHostnameListResource) List(ctx context.Context, req list.ListRequest, stream *list.ListResultsStream) {
	var config PullzoneHostnameListModel
	diags := req.Config.Get(ctx, &config)
	if diags.HasError() {
		stream.Results = list.ListResultsStreamDiagnostics(diags)
		return
	}

	hostnames, err := l.client.ListPullzoneHostnames(ctx, config.Pullzone.ValueInt64())
	if errors.Is(err, api.ErrNotFound) {
		// what lives under a parent that is gone is gone with it
		stream.Results = func(push func(list.ListResult) bool) {}
		return
	}

	if err != nil {
		stream.Results = list.ListResultsStreamDiagnostics(diagnosticsOf("Error listing host names", err))
		return
	}

	stream.Results = func(push func(list.ListResult) bool) {
		for _, hostname := range filterPullzoneHostnames(hostnames, config.Name) {
			result := req.NewListResult(ctx)
			result.DisplayName = hostname.Name

			dataTf, diags := (&PullzoneHostnameResource{}).convertApiToModel(hostname)
			result.Diagnostics.Append(diags...)
			result.Diagnostics.Append(result.Identity.Set(ctx, pullzoneHostnameIdentityOf(dataTf))...)
			if req.IncludeResource {
				result.Diagnostics.Append(result.Resource.Set(ctx, &dataTf)...)
			}

			if !push(result) {
				return
			}
		}
	}
}

// filterPullzoneHostnames keeps the host names of the name, or all of them when no name is given.
func filterPullzoneHostnames(hostnames []api.PullzoneHostname, name types.String) []api.PullzoneHostname {
	if name.IsNull() || name.IsUnknown() {
		return hostnames
	}

	var out []api.PullzoneHostname
	for _, hostname := range hostnames {
		if hostname.Name == name.ValueString() {
			out = append(out, hostname)
		}
	}

	return out
}
