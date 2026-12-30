// Copyright (c) BunnyWay d.o.o.
// SPDX-License-Identifier: MPL-2.0

package api

import (
	"context"
)

func (c *Client) CreateDnsScript(ctx context.Context, data ComputeScript) (ComputeScript, error) {
	return c.CreateComputeScript(ctx, data)
}

func (c *Client) UpdateDnsScript(ctx context.Context, data ComputeScript, previousData ComputeScript) (ComputeScript, error) {
	return c.UpdateComputeScript(ctx, data, previousData)
}
