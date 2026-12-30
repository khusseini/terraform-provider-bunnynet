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

var _ list.ListResource = &ComputeScriptListResource{}
var _ list.ListResourceWithConfigure = &ComputeScriptListResource{}

func NewComputeScriptListResource() list.ListResource {
	return &ComputeScriptListResource{}
}

type ComputeScriptListResource struct {
	client *api.Client
}

type ComputeScriptListModel struct {
	Name types.String `tfsdk:"name"`
}

func (l *ComputeScriptListResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_compute_script"
}

func (l *ComputeScriptListResource) ListResourceConfigSchema(ctx context.Context, req list.ListResourceSchemaRequest, resp *list.ListResourceSchemaResponse) {
	resp.Schema = listschema.Schema{
		MarkdownDescription: "This list resource lists the compute scripts of the account in [Bunny Edge Scripting](https://bunny.net/edge-scripting/).",

		Attributes: map[string]listschema.Attribute{
			"name": listschema.StringAttribute{
				Optional:    true,
				Description: "List only the script of this name.",
			},
		},
	}
}

func (l *ComputeScriptListResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (l *ComputeScriptListResource) List(ctx context.Context, req list.ListRequest, stream *list.ListResultsStream) {
	var config ComputeScriptListModel
	diags := req.Config.Get(ctx, &config)
	if diags.HasError() {
		stream.Results = list.ListResultsStreamDiagnostics(diags)
		return
	}

	scripts, err := l.client.ListComputeScripts(ctx)
	if err != nil {
		stream.Results = list.ListResultsStreamDiagnostics(diagnosticsOf("Error listing compute scripts", err))
		return
	}

	stream.Results = func(push func(list.ListResult) bool) {
		for _, script := range filterComputeScripts(scripts, config.Name) {
			result := req.NewListResult(ctx)
			result.DisplayName = script.Name

			resource := &ComputeScriptResource{}
			if req.IncludeResource {
				full, err := l.client.GetComputeScript(ctx, script.Id)
				if err != nil {
					result.Diagnostics.Append(diagnosticsOf("Error fetching compute script", err)...)
					if !push(result) {
						return
					}

					continue
				}

				script = full
			}

			dataTf, diags := resource.convertApiToModel(script)
			result.Diagnostics.Append(diags...)
			result.Diagnostics.Append(result.Identity.Set(ctx, computeScriptIdentityOf(dataTf))...)
			if req.IncludeResource {
				result.Diagnostics.Append(result.Resource.Set(ctx, &dataTf)...)
			}

			if !push(result) {
				return
			}
		}
	}
}

// filterComputeScripts keeps the scripts of the name, or all of them when no name is given.
func filterComputeScripts(scripts []api.ComputeScript, name types.String) []api.ComputeScript {
	if name.IsNull() || name.IsUnknown() {
		return scripts
	}

	var out []api.ComputeScript
	for _, script := range scripts {
		if script.Name == name.ValueString() {
			out = append(out, script)
		}
	}

	return out
}
