package fptcloud_mfke

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"terraform-provider-fptcloud/commons"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	diag2 "github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

// On OSP a cluster has a network list: the cluster network (network_id) plus
// extra subnets registered with edit-multiple-network (the "Edit Network"
// dialog of the portal) or with network_non_default_ids on create. A worker
// pool can sit on any network of that list; the shoot then records it in
// workers[].providerConfig.networkID and adds the subnet CIDR to
// networking.nodes. A pool on a subnet outside the list is refused with
// 422 "Network ... is not registered in the cluster network list".

// setToSortedStrings returns the known string elements of a set, sorted, so
// that request payloads and comparisons do not depend on set order.
func setToSortedStrings(s types.Set) []string {
	out := make([]string, 0)
	if s.IsNull() || s.IsUnknown() {
		return out
	}
	for _, e := range s.Elements() {
		if v, ok := e.(types.String); ok && !v.IsNull() && !v.IsUnknown() && v.ValueString() != "" {
			out = append(out, v.ValueString())
		}
	}
	sort.Strings(out)
	return out
}

// stringsToSet builds a set value from network IDs; an empty input gives an
// empty (not null) set.
func stringsToSet(ids []string) types.Set {
	values := make([]attr.Value, 0, len(ids))
	for _, id := range ids {
		values = append(values, types.StringValue(id))
	}
	return types.SetValueMust(types.StringType, values)
}

// additionalNetworkIds returns the IDs of infrastructureConfig.additionalNetworks,
// sorted, without empty entries.
func additionalNetworkIds(specs []additionalNetworkSpec) []string {
	ids := make([]string, 0, len(specs))
	for _, n := range specs {
		if n.Id != "" {
			ids = append(ids, n.Id)
		}
	}
	sort.Strings(ids)
	return ids
}

// ospPoolNetworkId is the network of a worker pool on OSP: the pool's own
// providerConfig.networkID when the pool sits on an extra network, otherwise
// the cluster network.
func ospPoolNetworkId(workerNetworkId string, clusterNetworkId string) string {
	if workerNetworkId != "" {
		return workerNetworkId
	}
	return clusterNetworkId
}

// validateOspPoolNetworks checks, on OSP, that additional_network_ids does not
// repeat the cluster network, that every pool sits on the cluster network or on
// one of additional_network_ids, and that base pools sit on the cluster network.
// Pools without network_id use the cluster network.
func validateOspPoolNetworks(clusterNetworkId string, additional []string, pools []*managedKubernetesEnginePool) *diag2.ErrorDiagnostic {
	allowed := map[string]bool{clusterNetworkId: true}
	for _, id := range additional {
		if id == clusterNetworkId {
			d := diag2.NewErrorDiagnostic(
				"Invalid additional_network_ids",
				fmt.Sprintf("additional_network_ids must not contain the cluster network_id (%s)", clusterNetworkId),
			)
			return &d
		}
		allowed[id] = true
	}
	for _, pool := range pools {
		if pool == nil || pool.NetworkID.IsNull() || pool.NetworkID.IsUnknown() || pool.NetworkID.ValueString() == "" {
			continue
		}
		if !allowed[pool.NetworkID.ValueString()] {
			d := diag2.NewErrorDiagnostic(
				fmt.Sprintf("Worker network ID mismatch (%s and %s)", clusterNetworkId, pool.NetworkID.ValueString()),
				fmt.Sprintf("Network ID of worker group \"%s\" must be the cluster network_id or one of additional_network_ids", pool.WorkerPoolID.ValueString()),
			)
			return &d
		}
		// The API accepts such a base pool on create but then refuses every
		// later worker pool update of that cluster.
		if pool.WorkerBase.ValueBool() && pool.NetworkID.ValueString() != clusterNetworkId {
			d := diag2.NewErrorDiagnostic(
				"Base worker group must use the cluster network",
				fmt.Sprintf("Worker group \"%s\" has worker_base = true, so its network_id must be the cluster network_id (%s), not %s", pool.WorkerPoolID.ValueString(), clusterNetworkId, pool.NetworkID.ValueString()),
			)
			return &d
		}
	}
	return nil
}

// networkListSteps plans a change of the cluster network list from `from` to
// `to` around a worker pool update: networks are added before the pools (a
// new pool may use them) and removed after (a pool may still be moving off
// them). It returns the list to send before the pool update (nil when nothing
// is added) and the list to send after it (nil when nothing is removed).
func networkListSteps(from, to []string) (before []string, after []string) {
	fromSet := map[string]bool{}
	for _, id := range from {
		fromSet[id] = true
	}
	toSet := map[string]bool{}
	for _, id := range to {
		toSet[id] = true
	}

	union := append([]string{}, from...)
	added := false
	for _, id := range to {
		if !fromSet[id] {
			union = append(union, id)
			added = true
		}
	}
	sort.Strings(union)

	removed := false
	for _, id := range from {
		if !toSet[id] {
			removed = true
		}
	}

	if added {
		before = union
	}
	if removed {
		after = append([]string{}, to...)
		sort.Strings(after)
	}
	return before, after
}

// editClusterNetworks replaces the cluster network list (OSP only).
func (r *resourceManagedKubernetesEngine) editClusterNetworks(ctx context.Context, vpcId, platform, clusterId, k8sVersion, clusterNetworkId string, ids []string) *diag2.ErrorDiagnostic {
	platform = strings.ToLower(platform)
	body := managedKubernetesEngineEditNetworks{
		NetworkID:            clusterNetworkId,
		NetworkNonDefaultIds: ids,
	}

	v1Path := commons.ApiPath.ManagedFKEEditMultipleNetwork(vpcId, platform, clusterId)
	v2Path := commons.ApiPath.ManagedFKEEditMultipleNetworkV2(vpcId, platform, clusterId)
	path, fallbackPath := v1Path, v2Path
	if requiresV2API(platform, k8sVersion) {
		path, fallbackPath = v2Path, v1Path
	}

	tflog.Info(ctx, fmt.Sprintf("Setting cluster network list of %s: network_id %s, network_non_default_ids %v", clusterId, clusterNetworkId, ids))
	resp, err := r.mfkeClient.sendPatchV2Aware(ctx, path, fallbackPath, platform, body)
	if err != nil {
		d := diag2.NewErrorDiagnostic(errorCallingApi(path), err.Error())
		return &d
	}
	return r.CheckForError(resp)
}

// validateClusterNetworksUpdate checks the planned pools against the planned
// network list. It runs before any step of an update, so that a wrong
// network_id is reported while the cluster is still untouched.
func (r *resourceManagedKubernetesEngine) validateClusterNetworksUpdate(ctx context.Context, from, to *managedKubernetesEngine) *diag2.ErrorDiagnostic {
	toIds := setToSortedStrings(to.AdditionalNetworkIds)

	// Nothing to check, and no API call, while every pool sits on the cluster
	// network and no extra network is declared.
	if len(toIds) == 0 && allPoolsOnNetwork(to.Pools, to.NetworkID.ValueString()) {
		return nil
	}

	vpcId := from.VpcId.ValueString()
	platform, err := r.tenancyClient.GetVpcPlatform(ctx, vpcId)
	if err != nil {
		d := diag2.NewErrorDiagnostic(platformVpcErrorPrefix+vpcId, err.Error())
		return &d
	}
	if !strings.EqualFold(platform, "osp") {
		if len(toIds) > 0 {
			d := diag2.NewErrorDiagnostic("additional_network_ids is not supported", "additional_network_ids is only supported on OSP VPCs")
			return &d
		}
		return nil
	}

	return validateOspPoolNetworks(to.NetworkID.ValueString(), toIds, to.Pools)
}

// updateClusterNetworksBefore registers the networks being added, which has to
// happen before the worker pool update, and waits until the cluster has them
// (see waitForReconcile). It returns the list to send after the
// pool update, or nil when nothing is removed. additional_network_ids is only
// ever non-empty on OSP: validateClusterNetworksUpdate rejects it elsewhere.
func (r *resourceManagedKubernetesEngine) updateClusterNetworksBefore(ctx context.Context, from, to *managedKubernetesEngine) ([]string, *diag2.ErrorDiagnostic) {
	before, after := networkListSteps(setToSortedStrings(from.AdditionalNetworkIds), setToSortedStrings(to.AdditionalNetworkIds))
	if before != nil {
		if d := r.waitForReconcile(ctx, from, false); d != nil {
			return nil, d
		}
		if d := r.editClusterNetworks(ctx, from.VpcId.ValueString(), "osp", from.Id.ValueString(), from.K8SVersion.ValueString(), from.NetworkID.ValueString(), before); d != nil {
			return nil, d
		}
		if d := r.waitForReconcile(ctx, from, true); d != nil {
			return nil, d
		}
	} else if len(setToSortedStrings(to.AdditionalNetworkIds)) > 0 && r.DiffPool(ctx, from, to) {
		// The network may have been added moments ago, by the portal or by an
		// apply that stopped halfway.
		if d := r.waitForReconcile(ctx, from, false); d != nil {
			return nil, d
		}
	}
	return after, nil
}

// allPoolsOnNetwork reports whether every pool with a known network_id sits on
// the given network.
func allPoolsOnNetwork(pools []*managedKubernetesEnginePool, networkId string) bool {
	for _, pool := range pools {
		if pool == nil || pool.NetworkID.IsNull() || pool.NetworkID.IsUnknown() || pool.NetworkID.ValueString() == "" {
			continue
		}
		if pool.NetworkID.ValueString() != networkId {
			return false
		}
	}
	return true
}

// validateImmutablePoolNetwork rejects moving an existing worker pool to
// another network: configure-worker accepts the change, but only nodes created
// afterwards use the new network, so the pool would end up split across two
// subnets. Pools are matched by name.
func validateImmutablePoolNetwork(planPools, statePools []*managedKubernetesEnginePool) diag2.Diagnostic {
	stateByName := map[string]*managedKubernetesEnginePool{}
	for _, pool := range statePools {
		if pool != nil {
			stateByName[pool.WorkerPoolID.ValueString()] = pool
		}
	}
	for _, planPool := range planPools {
		if planPool == nil {
			continue
		}
		statePool, ok := stateByName[planPool.WorkerPoolID.ValueString()]
		if !ok {
			continue
		}
		planVal, stateVal := planPool.NetworkID, statePool.NetworkID
		if planVal.IsNull() || planVal.IsUnknown() || planVal.ValueString() == "" ||
			stateVal.IsNull() || stateVal.IsUnknown() || stateVal.ValueString() == "" {
			continue
		}
		if planVal.ValueString() != stateVal.ValueString() {
			return diag2.NewErrorDiagnostic(
				"network_id cannot be changed in worker pool",
				fmt.Sprintf("Worker group \"%s\" is on network %s; its network_id cannot be changed to %s. Add a new worker group on that network instead.",
					planPool.WorkerPoolID.ValueString(), stateVal.ValueString(), planVal.ValueString()),
			)
		}
	}
	return nil
}
