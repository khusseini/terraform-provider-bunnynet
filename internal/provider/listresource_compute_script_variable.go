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

var _ list.ListResource = &ComputeScriptVariableListResource{}
var _ list.ListResourceWithConfigure = &ComputeScriptVariableListResource{}

func NewComputeScriptVariableListResource() list.ListResource {
	return &ComputeScriptVariableListResource{}
}

type ComputeScriptVariableListResource struct {
	client *api.Client
}

type ComputeScriptVariableListModel struct {
	Script types.Int64  `tfsdk:"script"`
	Name   types.String `tfsdk:"name"`
}

func (l *ComputeScriptVariableListResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_compute_script_variable"
}

func (l *ComputeScriptVariableListResource) ListResourceConfigSchema(ctx context.Context, req list.ListResourceSchemaRequest, resp *list.ListResourceSchemaResponse) {
	resp.Schema = listschema.Schema{
		MarkdownDescription: "This list resource lists the variables of a compute script in [Bunny Edge Scripting](https://bunny.net/edge-scripting/).",

		Attributes: map[string]listschema.Attribute{
			"script": listschema.Int64Attribute{
				Required:    true,
				Description: "The ID of the script whose variables are listed.",
			},
			"name": listschema.StringAttribute{
				Optional:    true,
				Description: "List only the variable of this name.",
			},
		},
	}
}

func (l *ComputeScriptVariableListResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (l *ComputeScriptVariableListResource) List(ctx context.Context, req list.ListRequest, stream *list.ListResultsStream) {
	var config ComputeScriptVariableListModel
	diags := req.Config.Get(ctx, &config)
	if diags.HasError() {
		stream.Results = list.ListResultsStreamDiagnostics(diags)
		return
	}

	variables, err := l.client.ListComputeScriptVariables(ctx, config.Script.ValueInt64())
	if errors.Is(err, api.ErrNotFound) {
		// what lives under a parent that is gone is gone with it
		stream.Results = func(push func(list.ListResult) bool) {}
		return
	}

	if err != nil {
		stream.Results = list.ListResultsStreamDiagnostics(diagnosticsOf("Error listing compute script variables", err))
		return
	}

	stream.Results = func(push func(list.ListResult) bool) {
		for _, variable := range filterComputeScriptVariables(variables, config.Name) {
			result := req.NewListResult(ctx)
			result.DisplayName = variable.Name

			dataTf, diags := (&ComputeScriptVariableResource{}).convertApiToModel(variable)
			result.Diagnostics.Append(diags...)
			result.Diagnostics.Append(result.Identity.Set(ctx, computeScriptVariableIdentityOf(dataTf))...)
			if req.IncludeResource {
				result.Diagnostics.Append(result.Resource.Set(ctx, &dataTf)...)
			}

			if !push(result) {
				return
			}
		}
	}
}

// filterComputeScriptVariables keeps the variables of the name, or all of them when no name is given.
func filterComputeScriptVariables(variables []api.ComputeScriptVariable, name types.String) []api.ComputeScriptVariable {
	if name.IsNull() || name.IsUnknown() {
		return variables
	}

	var out []api.ComputeScriptVariable
	for _, variable := range variables {
		if variable.Name == name.ValueString() {
			out = append(out, variable)
		}
	}

	return out
}
