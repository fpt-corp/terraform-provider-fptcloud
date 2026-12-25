package fptcloud_mfke

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"terraform-provider-fptcloud/commons"
	fptcloud_dfke "terraform-provider-fptcloud/fptcloud/dfke"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fastReconcileWait shortens the waits for a test.
func fastReconcileWait(t *testing.T) {
	t.Helper()
	old := clusterReconcileWait
	clusterReconcileWait = reconcileWait{interval: time.Millisecond, start: 100 * time.Millisecond, timeout: 5 * time.Second, stable: 3, maxErrs: 3}
	t.Cleanup(func() { clusterReconcileWait = old })
}

// fakeCluster serves one cluster. Status reads go through `states`, the last of
// which repeats; every write restarts them from `afterWrite`.
type fakeCluster struct {
	mu         sync.Mutex
	states     []string // "500" answers with a server error
	afterWrite []string
	writes     []string // last path element group, "(busy)" when an operation was still running
	reads      int
}

func (f *fakeCluster) ServeHTTP(rw http.ResponseWriter, req *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	path := req.URL.Path
	switch {
	case strings.HasSuffix(path, "/user/tenants/enabled"):
		_, _ = rw.Write([]byte(`{"id": "user-1"}`))
	case strings.HasSuffix(path, "/vpc_user"):
		_, _ = rw.Write([]byte(`{"data": {"platform": "OSP"}}`))
	case req.Method == http.MethodGet && strings.Contains(path, "/get-shoot-specific/"):
		f.reads++
		state := f.states[0]
		if len(f.states) > 1 {
			f.states = f.states[1:]
		}
		if state == "500" {
			rw.WriteHeader(http.StatusInternalServerError)
			return
		}
		_, _ = rw.Write([]byte(`{"data": {
			"metadata": {"name": "base-mgmt-ab12cd34"},
			"spec": {"kubernetes": {"version": "1.34.6"}, "networking": {"pods": "100.96.0.0/11", "services": "100.64.0.0/13"}},
			"status": {"lastOperation": {"type": "Reconcile", "state": "` + state + `", "progress": 50}}}}`))
	case req.Method != http.MethodGet:
		name := "other"
		for _, n := range []string{"upgrade_version_cluster", "edit-multiple-network", "configure-worker", "tag"} {
			if strings.Contains(path, n) {
				name = n
				break
			}
		}
		if len(f.states) > 1 {
			name += " (busy)"
		}
		f.writes = append(f.writes, name)
		f.states = append([]string{}, f.afterWrite...)
		_, _ = rw.Write([]byte(`{"error": false}`))
	default:
		rw.WriteHeader(http.StatusInternalServerError)
	}
}

func newFakeCluster(t *testing.T, f *fakeCluster) *resourceManagedKubernetesEngine {
	t.Helper()
	fastReconcileWait(t)
	server := httptest.NewServer(f)
	t.Cleanup(server.Close)
	client, err := commons.NewClientForTestingWithServer(server)
	require.NoError(t, err)
	return &resourceManagedKubernetesEngine{client: client, mfkeClient: newMfkeApiClient(client), tenancyClient: fptcloud_dfke.NewTenancyApiClient(client)}
}

func TestWaitForReconcile(t *testing.T) {
	cases := []struct {
		name       string
		states     []string
		changeSent bool
		minReads   int
		wantErr    string
	}{
		{"idle cluster", []string{"Succeeded"}, false, 3, ""},
		{"operation running before the change", []string{"Processing", "Processing", "Succeeded"}, false, 5, ""},
		{"failed before the change", []string{"Failed"}, false, 3, ""},
		{"previous result is not taken for the new one", []string{"Succeeded", "Succeeded", "Succeeded", "Succeeded", "Processing", "Succeeded"}, true, 8, ""},
		{"next operation follows at once", []string{"Processing", "Succeeded", "Processing", "Succeeded"}, true, 6, ""},
		{"error is retried by the platform", []string{"Processing", "Error", "Processing", "Succeeded"}, true, 6, ""},
		{"change that starts nothing", []string{"Succeeded"}, true, 4, ""},
		{"change fails", []string{"Failed", "Processing", "Failed"}, true, 5, "Reconcile Failed"},
		{"short API outage", []string{"Processing", "500", "500", "Succeeded"}, true, 6, ""},
		{"API down", []string{"500"}, true, 3, "cannot read the cluster status"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := &fakeCluster{states: c.states}
			d := newFakeCluster(t, f).waitForReconcile(context.Background(), networkCluster("1.34.6", nil), c.changeSent)
			if c.wantErr == "" {
				require.Nil(t, d)
			} else {
				require.NotNil(t, d)
				assert.Contains(t, d.Detail(), c.wantErr)
			}
			assert.GreaterOrEqual(t, f.reads, c.minReads)
		})
	}
}

func TestWaitForReconcile_StopsOnTimeoutAndCancel(t *testing.T) {
	r := newFakeCluster(t, &fakeCluster{states: []string{"Processing"}})
	clusterReconcileWait.timeout = 20 * time.Millisecond
	d := r.waitForReconcile(context.Background(), networkCluster("1.34.6", nil), true)
	require.NotNil(t, d)
	assert.Contains(t, d.Detail(), "timed out")

	clusterReconcileWait.timeout = time.Minute
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	require.NotNil(t, r.waitForReconcile(ctx, networkCluster("1.34.6", nil), true))
}

// A version upgrade, a network list change, and a pool change while extra
// networks are in use, must each reach an idle cluster. Tags are sent right after them and do not matter
// here.
func TestDiff_WaitsBetweenChanges(t *testing.T) {
	base, ci := baseNetworkPool("base", "net-cluster"), networkPool("ci", "net-ci")
	ci2 := networkPool("ci2", "net-ci")
	one := networkCluster("1.34.6", nil, base)
	two := networkCluster("1.34.6", []string{"net-ci"}, base, ci)
	cases := []struct {
		name     string
		from, to *managedKubernetesEngine
		want     []string // "(busy)": sent during a running operation
	}{
		{"add network and pool", one, two, []string{"edit-multiple-network", "configure-worker"}},
		{"remove network and pool", two, one, []string{"configure-worker (busy)", "edit-multiple-network"}},
		{"add a pool to a known network", two, networkCluster("1.34.6", []string{"net-ci"}, base, ci, ci2), []string{"configure-worker"}},
		{"upgrade", one, networkCluster("1.35.12", nil, base), []string{"upgrade_version_cluster"}},
		{"upgrade, add network and pool", one, networkCluster("1.35.12", []string{"net-ci"}, base, ci), []string{"upgrade_version_cluster", "edit-multiple-network", "configure-worker"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := &fakeCluster{
				states:     []string{"Processing", "Processing", "Succeeded"},
				afterWrite: []string{"Succeeded", "Processing", "Processing", "Succeeded"},
			}
			from, to := *c.from, *c.to // Diff refreshes `from`
			for _, m := range []*managedKubernetesEngine{&from, &to} {
				m.HibernationSchedules = types.ListNull(types.StringType)
				m.AutoUpgradeExpression = types.ListNull(types.StringType)
				m.ClusterAutoscaler = types.ObjectNull(nil)
				m.ClusterEndpointAccess = types.ObjectNull(nil)
				m.Tags = stringsToSet(nil)
				for _, p := range m.Pools {
					p.PoolTags = stringsToSet(nil) // a set without element type never equals itself
				}
			}
			d := newFakeCluster(t, f).Diff(context.Background(), &from, &to)
			require.Nil(t, d)

			got := []string{}
			for _, w := range f.writes {
				if !strings.HasPrefix(w, "tag") {
					got = append(got, w)
				}
			}
			assert.Equal(t, c.want, got)
		})
	}
}
