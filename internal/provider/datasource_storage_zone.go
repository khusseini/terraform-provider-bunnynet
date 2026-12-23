// Copyright (c) BunnyWay d.o.o.
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"fmt"
	"github.com/bunnyway/terraform-provider-bunnynet/internal/api"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	dschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
)

var _ datasource.DataSource = &StorageZoneDataSource{}
var _ datasource.DataSourceWithConfigure = &StorageZoneDataSource{}

func NewStorageZoneDataSource() datasource.DataSource {
	return &StorageZoneDataSource{}
}

type StorageZoneDataSource struct {
	client *api.Client
}

func (d *StorageZoneDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_storage_zone"
}

func (d *StorageZoneDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	rResp := resource.SchemaResponse{}

	r := StorageZoneResource{}
	r.Schema(ctx, resource.SchemaRequest{}, &rResp)

	if rResp.Diagnostics.HasError() {
		resp.Diagnostics = rResp.Diagnostics
		return
	}

	attributes := make(map[string]dschema.Attribute, len(rResp.Schema.Attributes))

	for k, v := range rResp.Schema.Attributes {
		if k == "name" {
			attributes[k] = dschema.StringAttribute{
				Required:            true,
				Description:         v.GetDescription(),
				MarkdownDescription: v.GetMarkdownDescription(),
			}
			continue
		}

		attributes[k] = resourceAttrToDatasourceAttr(v)
	}

	resp.Schema = dschema.Schema{
		MarkdownDescription: "This data source represents a bunny.net storage zone, found by its name.",
		Attributes:          attributes,
	}
}

func (d *StorageZoneDataSource) Configure(ctx context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}

	client, ok := req.ProviderData.(*api.Client)

	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Data Source Configure Type",
			fmt.Sprintf("Expected *api.Client, got: %T. Please report this issue to the provider developers.", req.ProviderData),
		)

		return
	}

	d.client = client
}

func (d *StorageZoneDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data StorageZoneResourceModel

	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	zone, err := d.client.GetStorageZoneByName(ctx, data.Name.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Could not fetch storage zone", err.Error())
		return
	}

	dataResult, diags := storageZoneApiToTf(zone)
	if diags.HasError() {
		resp.Diagnostics.Append(diags...)
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &dataResult)...)
}
