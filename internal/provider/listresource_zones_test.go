// Copyright (c) BunnyWay d.o.o.
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"testing"

	"github.com/bunnyway/terraform-provider-bunnynet/internal/api"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestFilterPullzones(t *testing.T) {
	zones := []api.Pullzone{{Id: 1, Name: "shop"}, {Id: 2, Name: "shop2"}}

	if got := filterPullzones(zones, types.StringNull()); len(got) != 2 {
		t.Errorf("no name lists %d pull zones, want 2", len(got))
	}

	if got := filterPullzones(zones, types.StringValue("shop")); len(got) != 1 || got[0].Id != 1 {
		t.Errorf("a name lists %v, want exactly the pull zone 1, not the one it is a prefix of", got)
	}
}

func TestFilterStorageZones(t *testing.T) {
	zones := []api.StorageZone{{Id: 1, Name: "content"}, {Id: 2, Name: "content-old"}}

	if got := filterStorageZones(zones, types.StringNull()); len(got) != 2 {
		t.Errorf("no name lists %d storage zones, want 2", len(got))
	}

	if got := filterStorageZones(zones, types.StringValue("content")); len(got) != 1 || got[0].Id != 1 {
		t.Errorf("a name lists %v, want exactly the storage zone 1", got)
	}
}
