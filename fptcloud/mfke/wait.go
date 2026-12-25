package fptcloud_mfke

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"terraform-provider-fptcloud/commons"
	"time"

	diag2 "github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

// The platform applies a change of a cluster asynchronously and merges changes
// sent close together into one reconciliation. The cloud controller manager
// only picks up a new cluster network in the reconciliation after the one that
// added it, so when a network and the pool using it end up in the same one, the
// nodes of that pool stay without an InternalIP. Changes of the network list
// and of the worker pools are therefore sent one reconciliation apart.

// reconcileWait holds the timings of waitForReconcile.
type reconcileWait struct {
	interval time.Duration // between two status reads
	start    time.Duration // how long a change may take to show up as a running operation
	timeout  time.Duration // for the whole wait
	stable   int           // consecutive finished reads needed, as another operation may follow at once
	maxErrs  int           // consecutive failed reads tolerated
}

var clusterReconcileWait = reconcileWait{
	interval: 5 * time.Second,
	start:    2 * time.Minute,
	timeout:  30 * time.Minute,
	stable:   3,
	maxErrs:  5,
}

// clusterStatus reads the last operation of a cluster.
func (m *MfkeApiClient) clusterStatus(vpcId, platform, clusterId, k8sVersion string) (*managedKubernetesEngineDataStatus, error) {
	path, fallbackPath := commons.ApiPath.ManagedFKEGet(vpcId, platform, clusterId), commons.ApiPath.ManagedFKEGetV2(vpcId, platform, clusterId)
	if requiresV2API(platform, k8sVersion) {
		path, fallbackPath = fallbackPath, path
	}
	a, err := m.sendGetV2Aware(path, fallbackPath, platform)
	if err != nil {
		return nil, err
	}
	var response struct {
		Data struct {
			Status managedKubernetesEngineDataStatus `json:"status"`
		} `json:"data"`
		Mess  []string `json:"mess"`
		Error bool     `json:"error"`
	}
	if err = json.Unmarshal(a, &response); err != nil {
		return nil, err
	}
	if response.Error {
		return nil, fmt.Errorf("error: %v", response.Mess)
	}
	return &response.Data.Status, nil
}

// waitForReconcile waits until no operation is running on an OSP cluster. With
// changeSent, a change was just sent: a finished operation only counts once a
// running one was seen, or when none showed up for clusterReconcileWait.start.
func (r *resourceManagedKubernetesEngine) waitForReconcile(ctx context.Context, cluster *managedKubernetesEngine, changeSent bool) *diag2.ErrorDiagnostic {
	w := clusterReconcileWait
	id := cluster.Id.ValueString()
	fail := func(detail string) *diag2.ErrorDiagnostic {
		d := diag2.NewErrorDiagnostic("Error waiting for cluster "+id+" to be reconciled",
			detail+". Changes sent so far stay on the cluster; check it on the portal, then run apply again.")
		return &d
	}

	begin := time.Now()
	started, finished, errs, last := !changeSent, 0, 0, "unknown"
	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()
	for {
		status, err := r.mfkeClient.clusterStatus(cluster.VpcId.ValueString(), "osp", id, cluster.K8SVersion.ValueString())
		if err != nil {
			finished = 0
			if errs++; errs >= w.maxErrs {
				return fail("cannot read the cluster status: " + err.Error())
			}
		} else {
			errs = 0
			op := status.LastOperation
			last = fmt.Sprintf("%s %s %d%%", op.Type, op.State, op.Progress)
			tflog.Info(ctx, "Last operation of cluster "+id+": "+last)
			switch state := strings.ToLower(op.State); state {
			case "succeeded", "failed", "aborted":
				if finished++; finished >= w.stable && (started || time.Since(begin) >= w.start) {
					// Without a change of ours, a failed operation is no
					// reason to refuse the update that may repair the cluster.
					if changeSent && state != "succeeded" {
						return fail("the last operation is " + last)
					}
					return nil
				}
			default: // Pending, Processing, or Error, which the platform retries
				started, finished = true, 0
			}
		}
		if time.Since(begin) >= w.timeout {
			return fail(fmt.Sprintf("timed out after %s, the last operation is %s", w.timeout, last))
		}
		select {
		case <-ctx.Done():
			return fail(ctx.Err().Error())
		case <-ticker.C:
		}
	}
}
