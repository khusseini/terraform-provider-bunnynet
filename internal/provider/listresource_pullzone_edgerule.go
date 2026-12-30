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

var _ list.ListResource = &PullzoneEdgeruleListResource{}
var _ list.ListResourceWithConfigure = &PullzoneEdgeruleListResource{}

func NewPullzoneEdgeruleListResource() list.ListResource {
	return &PullzoneEdgeruleListResource{}
}

type PullzoneEdgeruleListResource struct {
	client *api.Client
}

type PullzoneEdgeruleListModel struct {
	Pullzone    types.Int64  `tfsdk:"pullzone"`
	Description types.String `tfsdk:"description"`
	Priority    types.Int64  `tfsdk:"priority"`
}

func (l *PullzoneEdgeruleListResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_pullzone_edgerule"
}

func (l *PullzoneEdgeruleListResource) ListResourceConfigSchema(ctx context.Context, req list.ListResourceSchemaRequest, resp *list.ListResourceSchemaResponse) {
	resp.Schema = listschema.Schema{
		MarkdownDescription: "This list resource lists the edge rules of a pull zone in [Bunny CDN](https://bunny.net/cdn/).",

		Attributes: map[string]listschema.Attribute{
			"pullzone": listschema.Int64Attribute{
				Required:    true,
				Description: "The ID of the pull zone whose edge rules are listed.",
			},
			"description": listschema.StringAttribute{
				Optional:    true,
				Description: "List only the edge rules with this description.",
			},
			"priority": listschema.Int64Attribute{
				Optional:    true,
				Description: "List only the edge rule with this priority.",
			},
		},
	}
}

func (l *PullzoneEdgeruleListResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (l *PullzoneEdgeruleListResource) List(ctx context.Context, req list.ListRequest, stream *list.ListResultsStream) {
	var config PullzoneEdgeruleListModel
	diags := req.Config.Get(ctx, &config)
	if diags.HasError() {
		stream.Results = list.ListResultsStreamDiagnostics(diags)
		return
	}

	rules, err := l.client.ListPullzoneEdgerules(ctx, config.Pullzone.ValueInt64())
	if errors.Is(err, api.ErrNotFound) {
		// what lives under a parent that is gone is gone with it
		stream.Results = func(push func(list.ListResult) bool) {}
		return
	}

	if err != nil {
		stream.Results = list.ListResultsStreamDiagnostics(diagnosticsOf("Error listing edge rules", err))
		return
	}

	stream.Results = func(push func(list.ListResult) bool) {
		for _, rule := range filterPullzoneEdgerules(rules, config) {
			result := req.NewListResult(ctx)
			result.DisplayName = rule.Description

			dataTf, diags := (&PullzoneEdgeruleResource{}).convertApiToModel(rule, false)
			result.Diagnostics.Append(diags...)
			result.Diagnostics.Append(result.Identity.Set(ctx, pullzoneEdgeruleIdentityOf(dataTf))...)
			if req.IncludeResource {
				result.Diagnostics.Append(result.Resource.Set(ctx, &dataTf)...)
			}

			if !push(result) {
				return
			}
		}
	}
}

// filterPullzoneEdgerules keeps the edge rules that match every field the config gives: its description and priority.
func filterPullzoneEdgerules(rules []api.PullzoneEdgerule, config PullzoneEdgeruleListModel) []api.PullzoneEdgerule {
	var out []api.PullzoneEdgerule
	for _, rule := range rules {
		if !config.Description.IsNull() && !config.Description.IsUnknown() && rule.Description != config.Description.ValueString() {
			continue
		}

		if !config.Priority.IsNull() && !config.Priority.IsUnknown() && rule.OrderIndex != config.Priority.ValueInt64() {
			continue
		}

		out = append(out, rule)
	}

	return out
}
