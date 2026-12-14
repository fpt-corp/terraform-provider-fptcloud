package fptcloud_mfke

import (
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
)

func namedPools(names ...string) []*managedKubernetesEnginePool {
	pools := make([]*managedKubernetesEnginePool, 0, len(names))
	for _, n := range names {
		pools = append(pools, &managedKubernetesEnginePool{WorkerPoolID: types.StringValue(n)})
	}
	return pools
}

func TestValidateClusterName(t *testing.T) {
	cases := map[string]bool{ // name -> ok
		"terraform-test":        true,
		"a":                     true,
		strings.Repeat("a", 36): true,
		strings.Repeat("a", 37): false,
		"Terraform":             false,
		"-test":                 false,
		"test-":                 false,
		"te--st":                false,
		"te_st":                 false,
		"":                      true, // not known: skipped
	}
	for name, ok := range cases {
		if got := !validateClusterName(name).HasError(); got != ok {
			t.Errorf("validateClusterName(%q) ok = %v, want %v", name, got, ok)
		}
	}
}

func TestValidateCreateNames(t *testing.T) {
	// 22 + 9 = 31 for the cluster id, so the pool name may have 15 characters.
	cluster := strings.Repeat("c", 22)
	if d := validateCreateNames(cluster, namedPools(strings.Repeat("p", 15))); d.HasError() {
		t.Fatalf("31+15 = 46 should pass: %v", d)
	}
	if d := validateCreateNames(cluster+"c", namedPools(strings.Repeat("p", 15))); !d.HasError() {
		t.Fatal("32+15 = 47 should fail")
	}
	if d := validateCreateNames("short", namedPools(strings.Repeat("p", 16))); !d.HasError() {
		t.Fatal("a 16-character pool name should fail")
	}
	if d := validateCreateNames("short", namedPools("Pool_1")); !d.HasError() {
		t.Fatal("an invalid pool name should fail")
	}
	// Unknown pool names are skipped.
	unknown := []*managedKubernetesEnginePool{{WorkerPoolID: types.StringUnknown()}}
	if d := validateCreateNames("short", unknown); d.HasError() {
		t.Fatalf("unknown pool name should be skipped: %v", d)
	}
	// All errors are reported, not just the first.
	if d := validateCreateNames("short", namedPools(strings.Repeat("a", 16), "B")); d.ErrorsCount() != 2 {
		t.Fatalf("want 2 errors, got %d: %v", d.ErrorsCount(), d)
	}
}

func TestValidateUpdateNames(t *testing.T) {
	clusterId := strings.Repeat("c", 40) // an old cluster with a long id
	state := namedPools("old-long-pool")
	// The existing pool is kept even though 40+13 > 46.
	if d := validateUpdateNames(clusterId, state, namedPools("old-long-pool")); d.HasError() {
		t.Fatalf("existing pool must not be checked: %v", d)
	}
	// A new pool must fit: 40 + 6 = 46.
	if d := validateUpdateNames(clusterId, state, namedPools("old-long-pool", "gpu-01")); d.HasError() {
		t.Fatalf("40+6 = 46 should pass: %v", d)
	}
	d := validateUpdateNames(clusterId, state, namedPools("old-long-pool", "gpu-001"))
	if !d.HasError() || !strings.Contains(d[0].Detail(), "at most 6 characters") {
		t.Fatalf("40+7 should fail and suggest 6 characters: %v", d)
	}
}
