// Copyright (c) BunnyWay d.o.o.
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"testing"

	"github.com/bunnyway/terraform-provider-bunnynet/internal/api"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestFilterComputeScripts(t *testing.T) {
	scripts := []api.ComputeScript{{Id: 1, Name: "guard"}, {Id: 2, Name: "guard-old"}}

	if got := filterComputeScripts(scripts, types.StringNull()); len(got) != 2 {
		t.Errorf("no name lists %d scripts, want 2", len(got))
	}

	if got := filterComputeScripts(scripts, types.StringValue("guard")); len(got) != 1 || got[0].Id != 1 {
		t.Errorf("a name lists %v, want exactly the script 1, not the one it is a prefix of", got)
	}
}

func TestFilterComputeScriptVariables(t *testing.T) {
	variables := []api.ComputeScriptVariable{{Id: 1, Name: "ISSUER"}, {Id: 2, Name: "ISSUER_OLD"}}

	if got := filterComputeScriptVariables(variables, types.StringNull()); len(got) != 2 {
		t.Errorf("no name lists %d variables, want 2", len(got))
	}

	if got := filterComputeScriptVariables(variables, types.StringValue("ISSUER")); len(got) != 1 || got[0].Id != 1 {
		t.Errorf("a name lists %v, want exactly the variable 1", got)
	}
}

func TestFilterPullzoneEdgerules(t *testing.T) {
	rules := []api.PullzoneEdgerule{
		{Id: "a", Description: "gate", OrderIndex: 1},
		{Id: "b", Description: "gate", OrderIndex: 2},
		{Id: "c", Description: "gate two", OrderIndex: 1},
	}
	none := PullzoneEdgeruleListModel{Description: types.StringNull(), Priority: types.Int64Null()}

	if got := filterPullzoneEdgerules(rules, none); len(got) != 3 {
		t.Errorf("no filter lists %d rules, want 3", len(got))
	}

	byDescription := PullzoneEdgeruleListModel{Description: types.StringValue("gate"), Priority: types.Int64Null()}
	if got := filterPullzoneEdgerules(rules, byDescription); len(got) != 2 {
		t.Errorf("a description lists %v, want the rules a and b, not the one it is a prefix of", got)
	}

	both := PullzoneEdgeruleListModel{Description: types.StringValue("gate"), Priority: types.Int64Value(2)}
	if got := filterPullzoneEdgerules(rules, both); len(got) != 1 || got[0].Id != "b" {
		t.Errorf("a description and a priority list %v, want exactly the rule b", got)
	}
}

func TestFilterPullzoneHostnames(t *testing.T) {
	hostnames := []api.PullzoneHostname{{Id: 1, Name: "a.example"}, {Id: 2, Name: "a.example.org"}}

	if got := filterPullzoneHostnames(hostnames, types.StringNull()); len(got) != 2 {
		t.Errorf("no name lists %d host names, want 2", len(got))
	}

	if got := filterPullzoneHostnames(hostnames, types.StringValue("a.example")); len(got) != 1 || got[0].Id != 1 {
		t.Errorf("a name lists %v, want exactly the host name 1", got)
	}
}
