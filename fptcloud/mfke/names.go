package fptcloud_mfke

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
)

// Name limits of the cluster (Gardener shoot) and its worker pools.
//
// The shoot name is cluster_name plus "-" and an 8-character id that the
// provider or the API appends. Gardener accepts pool names of up to 15
// characters, but node names are built as
// fke-<shoot>-<pool>-<5 chars>-<5 chars> and must fit a 63-character DNS
// label, so shoot and pool together may use 63-4-1-1-5-1-5 = 46 characters.
// A longer node name is cut short, the node no longer matches its machine
// and never joins the cluster.
const (
	clusterIdSuffixLen     = 9 // "-" + 8-character id
	maxPoolNameLen         = 15
	maxShootPlusPoolLen    = 46
	maxClusterPlusPoolName = maxShootPlusPoolLen - clusterIdSuffixLen // 37
)

var dnsLabelRegexp = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?$`)

var clusterNamePath = path.Root("cluster_name")

func poolNamePath(i int) path.Path {
	return path.Root("pools").AtListIndex(i).AtName("name")
}

// validateClusterName checks cluster_name of a new cluster. Existing clusters
// are not checked: cluster_name cannot change, and the cluster already runs.
func validateClusterName(name string) diag.Diagnostics {
	var diags diag.Diagnostics
	if name == "" {
		return diags
	}
	if !dnsLabelRegexp.MatchString(name) || strings.Contains(name, "--") {
		diags.AddAttributeError(clusterNamePath, "Invalid cluster_name",
			fmt.Sprintf("cluster_name %q may only contain lowercase letters, digits and '-', must start and end with a letter or digit, and may not contain '--'.", name))
		return diags
	}
	// The shortest pool name has one character.
	if limit := maxClusterPlusPoolName - 1; len(name) > limit {
		diags.AddAttributeError(clusterNamePath, "cluster_name is too long",
			fmt.Sprintf("cluster_name %q has %d characters; it may have at most %d, because the cluster gets an 8-character id and node names must fit in 63 characters.", name, len(name), limit))
	}
	return diags
}

// validatePoolNameLengths checks the name of every pool that is not in
// existingPools. shootNameLen is the length of the full cluster id (0 when
// it is not known), used to keep node names within 63 characters. Existing
// pools are left alone so that a running cluster can still be updated.
func validatePoolNameLengths(shootNameLen int, pools []*managedKubernetesEnginePool, existingPools map[string]bool) diag.Diagnostics {
	var diags diag.Diagnostics
	for i, pool := range pools {
		if pool == nil || pool.WorkerPoolID.IsUnknown() || pool.WorkerPoolID.IsNull() {
			continue
		}
		name := pool.WorkerPoolID.ValueString()
		if existingPools[name] {
			continue
		}
		p := poolNamePath(i)
		if !dnsLabelRegexp.MatchString(name) {
			diags.AddAttributeError(p, "Invalid worker pool name",
				fmt.Sprintf("Worker pool name %q may only contain lowercase letters, digits and '-', and must start and end with a letter or digit.", name))
			continue
		}
		if len(name) > maxPoolNameLen {
			diags.AddAttributeError(p, "Worker pool name is too long",
				fmt.Sprintf("Worker pool name %q has %d characters; it may have at most %d.", name, len(name), maxPoolNameLen))
			continue
		}
		if shootNameLen > 0 && shootNameLen+len(name) > maxShootPlusPoolLen {
			diags.AddAttributeError(p, "Cluster and worker pool names are too long",
				fmt.Sprintf("The cluster id (%d characters) and worker pool name %q (%d characters) together have %d characters; they may have at most %d, because node names are built from both and must fit in 63 characters. Shorten the pool name to at most %d characters.",
					shootNameLen, name, len(name), shootNameLen+len(name), maxShootPlusPoolLen, max(maxShootPlusPoolLen-shootNameLen, 0)))
		}
	}
	return diags
}

// validateCreateNames checks cluster_name and pool names of a new cluster.
func validateCreateNames(clusterName string, pools []*managedKubernetesEnginePool) diag.Diagnostics {
	diags := validateClusterName(clusterName)
	shootLen := 0
	if clusterName != "" && !diags.HasError() {
		shootLen = len(clusterName) + clusterIdSuffixLen
	}
	diags.Append(validatePoolNameLengths(shootLen, pools, nil)...)
	return diags
}

// validateUpdateNames checks the pools that the update adds. clusterId is the
// full cluster id from state.
func validateUpdateNames(clusterId string, statePools, planPools []*managedKubernetesEnginePool) diag.Diagnostics {
	existing := map[string]bool{}
	for _, pool := range statePools {
		if pool != nil {
			existing[pool.WorkerPoolID.ValueString()] = true
		}
	}
	return validatePoolNameLengths(len(clusterId), planPools, existing)
}
