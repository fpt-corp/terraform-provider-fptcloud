package fptcloud_mfke

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"terraform-provider-fptcloud/commons"
	fptcloud_dfke "terraform-provider-fptcloud/fptcloud/dfke"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func networkPool(name, networkId string) *managedKubernetesEnginePool {
	p := &managedKubernetesEnginePool{WorkerPoolID: types.StringValue(name)}
	if networkId == "" {
		p.NetworkID = types.StringNull()
	} else {
		p.NetworkID = types.StringValue(networkId)
	}
	return p
}

func baseNetworkPool(name, networkId string) *managedKubernetesEnginePool {
	p := networkPool(name, networkId)
	p.WorkerBase = types.BoolValue(true)
	return p
}

func TestSetToSortedStrings(t *testing.T) {
	assert.Equal(t, []string{}, setToSortedStrings(types.SetNull(types.StringType)))
	assert.Equal(t, []string{}, setToSortedStrings(types.SetUnknown(types.StringType)))
	assert.Equal(t, []string{"a", "b"}, setToSortedStrings(stringsToSet([]string{"b", "a"})))
	assert.False(t, stringsToSet(nil).IsNull(), "no networks is an empty set, not null")
}

func TestAdditionalNetworkIds(t *testing.T) {
	assert.Equal(t, []string{}, additionalNetworkIds(nil))
	assert.Equal(t, []string{"net-a", "net-b"}, additionalNetworkIds([]additionalNetworkSpec{{Id: "net-b"}, {Id: ""}, {Id: "net-a"}}))
}

func TestOspPoolNetworkId(t *testing.T) {
	assert.Equal(t, "net-ci", ospPoolNetworkId("net-ci", "net-cluster"))
	assert.Equal(t, "net-cluster", ospPoolNetworkId("", "net-cluster"))
}

func TestValidateOspPoolNetworks(t *testing.T) {
	cases := []struct {
		name       string
		additional []string
		pools      []*managedKubernetesEnginePool
		wantErr    string
	}{
		{"all on cluster network", nil, []*managedKubernetesEnginePool{networkPool("base", "net-cluster"), networkPool("other", "")}, ""},
		{"pool on a registered network", []string{"net-ci"}, []*managedKubernetesEnginePool{networkPool("base", "net-cluster"), networkPool("ci", "net-ci")}, ""},
		{"pool on an unregistered network", nil, []*managedKubernetesEnginePool{networkPool("base", "net-cluster"), networkPool("ci", "net-ci")}, `worker group "ci" must be the cluster network_id or one of additional_network_ids`},
		{"cluster network listed as additional", []string{"net-cluster"}, []*managedKubernetesEnginePool{networkPool("base", "net-cluster")}, "must not contain the cluster network_id"},
		{"base pool on the cluster network", []string{"net-ci"}, []*managedKubernetesEnginePool{baseNetworkPool("base", "net-cluster"), networkPool("ci", "net-ci")}, ""},
		{"base pool without network_id", []string{"net-ci"}, []*managedKubernetesEnginePool{baseNetworkPool("base", "")}, ""},
		{"base pool on a registered extra network", []string{"net-ci"}, []*managedKubernetesEnginePool{baseNetworkPool("base", "net-ci")}, `Worker group "base" has worker_base = true`},
		{"nil pool", nil, []*managedKubernetesEnginePool{nil, networkPool("base", "net-cluster")}, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d := validateOspPoolNetworks("net-cluster", c.additional, c.pools)
			if c.wantErr == "" {
				assert.Nil(t, d)
				return
			}
			require.NotNil(t, d)
			assert.Contains(t, d.Summary()+" "+d.Detail(), c.wantErr)
		})
	}
}

func TestNetworkListSteps(t *testing.T) {
	cases := []struct {
		name               string
		from, to           []string
		wantBefore, wantAf []string
	}{
		{"unchanged", []string{"a"}, []string{"a"}, nil, nil},
		{"empty", nil, nil, nil, nil},
		{"add", []string{"a"}, []string{"b", "a"}, []string{"a", "b"}, nil},
		{"remove", []string{"a", "b"}, []string{"a"}, nil, []string{"a"}},
		{"remove all", []string{"a"}, []string{}, nil, []string{}},
		{"replace: add first, remove after the pools", []string{"a"}, []string{"b"}, []string{"a", "b"}, []string{"b"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			before, after := networkListSteps(c.from, c.to)
			assert.Equal(t, c.wantBefore, before)
			assert.Equal(t, c.wantAf, after)
		})
	}
}

func TestValidateImmutablePoolNetwork(t *testing.T) {
	state := []*managedKubernetesEnginePool{networkPool("base", "net-cluster"), networkPool("ci", "net-ci")}

	assert.Nil(t, validateImmutablePoolNetwork(
		[]*managedKubernetesEnginePool{networkPool("ci", "net-ci"), networkPool("base", "net-cluster")}, state),
		"pools are matched by name, not position")
	assert.Nil(t, validateImmutablePoolNetwork(
		[]*managedKubernetesEnginePool{networkPool("base", "net-cluster"), networkPool("ci", "net-ci"), networkPool("new", "net-other")}, state),
		"a new pool may use any network")
	assert.Nil(t, validateImmutablePoolNetwork(
		[]*managedKubernetesEnginePool{networkPool("base", ""), nil}, state))

	d := validateImmutablePoolNetwork([]*managedKubernetesEnginePool{networkPool("ci", "net-cluster")}, state)
	require.NotNil(t, d)
	assert.Contains(t, d.Detail(), `Worker group "ci" is on network net-ci`)
}

func TestAllPoolsOnNetwork(t *testing.T) {
	assert.True(t, allPoolsOnNetwork([]*managedKubernetesEnginePool{networkPool("base", "net-cluster"), networkPool("x", ""), nil}, "net-cluster"))
	assert.False(t, allPoolsOnNetwork([]*managedKubernetesEnginePool{networkPool("base", "net-cluster"), networkPool("ci", "net-ci")}, "net-cluster"))
}

// TestShootDecodesClusterNetworks checks the JSON names of the fields the
// read path uses: infrastructureConfig.additionalNetworks and a worker's
// providerConfig.networkID, as the detail endpoint returns them on OSP.
func TestShootDecodesClusterNetworks(t *testing.T) {
	body := `{
		"spec": {
			"networking": {"nodes": "10.0.1.0/27,10.0.2.0/26"},
			"provider": {
				"infrastructureConfig": {
					"networks": {"id": "net-cluster", "workers": "10.0.2.0/26"},
					"additionalNetworks": [{"id": "net-ci"}]
				},
				"workers": [
					{"name": "base", "providerConfig": {"networkID": null, "networkName": null}},
					{"name": "ci", "providerConfig": {"networkID": "net-ci", "networkName": null}}
				]
			}
		}
	}`
	var data managedKubernetesEngineData
	require.NoError(t, json.Unmarshal([]byte(body), &data))

	infra := data.Spec.Provider.InfrastructureConfig
	assert.Equal(t, []string{"net-ci"}, additionalNetworkIds(infra.AdditionalNetworks))
	require.Len(t, data.Spec.Provider.Workers, 2)
	assert.Equal(t, "net-cluster", ospPoolNetworkId(data.Spec.Provider.Workers[0].ProviderConfig.NetworkID, infra.Networks.Id))
	assert.Equal(t, "net-ci", ospPoolNetworkId(data.Spec.Provider.Workers[1].ProviderConfig.NetworkID, infra.Networks.Id))
}

func TestPoolNetworkIds_OspUsesWorkerNetwork(t *testing.T) {
	d := &datasourceManagedKubernetesEngine{}
	fixture := strings.Replace(shootResponseFixture,
		`"providerConfig": {"networkName": null, "vGpuId": "e1c4c0eb-781b-45ff-8811-1d17bf4ceb3d"}`,
		`"providerConfig": {"networkID": "net-ci", "networkName": null, "vGpuId": "e1c4c0eb-781b-45ff-8811-1d17bf4ceb3d"}`, 1)
	require.NotEqual(t, shootResponseFixture, fixture, "fixture must contain the gpu worker providerConfig")
	shoot := decodeShoot(t, fixture)

	ids := d.poolNetworkIds(context.Background(), "vpc-1", "osp", shoot)

	assert.Equal(t, map[string]string{
		"worker-pckhpezz": "d146b97f-caa7-45aa-96c8-8f9bb021fddf",
		"worker-gpu":      "net-ci",
	}, ids)
}

func TestEditClusterNetworks_SendsNetworkList(t *testing.T) {
	var gotPath, gotMethod, gotInfra string
	var gotBody map[string]interface{}
	server := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
		gotPath, gotMethod, gotInfra = req.URL.Path, req.Method, req.Header.Get("infra-type")
		raw, _ := io.ReadAll(req.Body)
		_ = json.Unmarshal(raw, &gotBody)
		_, _ = rw.Write([]byte(`{"error": false, "mess": ["Edit multiple network is successfully."], "status_code": 200}`))
	}))
	defer server.Close()
	client, err := commons.NewClientForTestingWithServer(server)
	require.NoError(t, err)
	r := &resourceManagedKubernetesEngine{client: client, mfkeClient: newMfkeApiClient(client)}

	d := r.editClusterNetworks(context.Background(), "vpc-1", "OSP", "base-mgmt-ab12cd34", "1.34.6", "net-cluster", []string{"net-ci"})

	require.Nil(t, d)
	assert.Equal(t, http.MethodPatch, gotMethod)
	assert.True(t, strings.HasSuffix(gotPath, "/v1/xplat/fke/vpc/vpc-1/m-fke/osp/v2/edit-multiple-network/shoots/base-mgmt-ab12cd34"), gotPath)
	assert.Equal(t, "OSP", gotInfra)
	assert.Equal(t, "net-cluster", gotBody["network_id"])
	assert.Equal(t, []interface{}{"net-ci"}, gotBody["network_non_default_ids"])
}

func TestEditClusterNetworks_EmptyListIsSentAsArray(t *testing.T) {
	var raw []byte
	server := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
		raw, _ = io.ReadAll(req.Body)
		_, _ = rw.Write([]byte(`{"error": false}`))
	}))
	defer server.Close()
	client, err := commons.NewClientForTestingWithServer(server)
	require.NoError(t, err)
	r := &resourceManagedKubernetesEngine{client: client, mfkeClient: newMfkeApiClient(client)}

	require.Nil(t, r.editClusterNetworks(context.Background(), "vpc-1", "osp", "c-1", "1.34.6", "net-cluster", []string{}))
	assert.Contains(t, string(raw), `"network_non_default_ids":[]`, "removing every extra network sends an empty list, not null")
}

func TestEditClusterNetworks_ApiError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
		_, _ = rw.Write([]byte(`{"error": true, "mess": ["Network x is not registered"], "status_code": 422}`))
	}))
	defer server.Close()
	client, err := commons.NewClientForTestingWithServer(server)
	require.NoError(t, err)
	r := &resourceManagedKubernetesEngine{client: client, mfkeClient: newMfkeApiClient(client)}

	d := r.editClusterNetworks(context.Background(), "vpc-1", "osp", "c-1", "1.34.6", "net-cluster", []string{"x"})
	require.NotNil(t, d)
	assert.Contains(t, d.Detail(), "not registered")
}

// TestResourceModelMatchesSchema reads a state with every attribute null into
// the resource model, which fails if a tfsdk tag and a schema attribute
// disagree (for example additional_network_ids).
func TestResourceModelMatchesSchema(t *testing.T) {
	ctx := context.Background()
	resp := &resource.SchemaResponse{}
	(&resourceManagedKubernetesEngine{}).Schema(ctx, resource.SchemaRequest{}, resp)
	require.False(t, resp.Diagnostics.HasError(), resp.Diagnostics)

	objType := resp.Schema.Type().TerraformType(ctx).(tftypes.Object)
	values := map[string]tftypes.Value{}
	for name, typ := range objType.AttributeTypes {
		values[name] = tftypes.NewValue(typ, nil)
	}
	state := tfsdk.State{Schema: resp.Schema, Raw: tftypes.NewValue(objType, values)}

	var model managedKubernetesEngine
	diags := state.Get(ctx, &model)
	require.False(t, diags.HasError(), diags)
	assert.True(t, model.AdditionalNetworkIds.IsNull())
}

// updateRecorder serves the VPC platform lookup and records every other
// request that is not a GET.
func updateRecorder(t *testing.T, platform string) (*resourceManagedKubernetesEngine, *[]string) {
	t.Helper()
	writes := &[]string{}
	server := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
		switch {
		case req.Method != http.MethodGet:
			*writes = append(*writes, req.Method+" "+req.URL.Path)
			_, _ = rw.Write([]byte(`{"error": false}`))
		case strings.Contains(req.URL.Path, "/get-shoot-specific/"):
			_, _ = rw.Write([]byte(`{"data": {"status": {"lastOperation": {"type": "Reconcile", "state": "Succeeded", "progress": 100}}}}`))
		case strings.HasSuffix(req.URL.Path, "/user/tenants/enabled"):
			_, _ = rw.Write([]byte(`{"id": "user-1"}`))
		case strings.HasSuffix(req.URL.Path, "/vpc_user"):
			_, _ = rw.Write([]byte(`{"data": {"platform": "` + platform + `"}}`))
		default:
			rw.WriteHeader(http.StatusInternalServerError)
		}
	}))
	t.Cleanup(server.Close)
	client, err := commons.NewClientForTestingWithServer(server)
	require.NoError(t, err)
	return &resourceManagedKubernetesEngine{
		client:        client,
		mfkeClient:    newMfkeApiClient(client),
		tenancyClient: fptcloud_dfke.NewTenancyApiClient(client),
	}, writes
}

func networkCluster(version string, additional []string, pools ...*managedKubernetesEnginePool) *managedKubernetesEngine {
	return &managedKubernetesEngine{
		Id:                   types.StringValue("base-mgmt-ab12cd34"),
		VpcId:                types.StringValue("vpc-1"),
		K8SVersion:           types.StringValue(version),
		NetworkID:            types.StringValue("net-cluster"),
		AdditionalNetworkIds: stringsToSet(additional),
		Pools:                pools,
	}
}

// A wrong pool network must be reported before the version upgrade, the first
// step of an update, is sent.
func TestDiff_ChecksPoolNetworksBeforeChangingTheCluster(t *testing.T) {
	cases := []struct {
		name    string
		to      *managedKubernetesEngine
		wantErr string
	}{
		{"pool on an unregistered network", networkCluster("1.34.6", nil, baseNetworkPool("base", "net-cluster"), networkPool("ci", "net-ci")), "one of additional_network_ids"},
		{"base pool on an extra network", networkCluster("1.34.6", []string{"net-ci"}, baseNetworkPool("base", "net-ci")), "worker_base = true"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r, writes := updateRecorder(t, "osp")
			from := networkCluster("1.33.5", nil, baseNetworkPool("base", "net-cluster"))

			d := r.Diff(context.Background(), from, c.to)

			require.NotNil(t, d)
			assert.Contains(t, d.Detail(), c.wantErr)
			assert.Empty(t, *writes, "nothing may be sent to the platform")
		})
	}
}

func TestValidateClusterNetworksUpdate_Vmw(t *testing.T) {
	r, _ := updateRecorder(t, "vmw")
	from := networkCluster("1.31.4", nil, networkPool("a", "net-cluster"))

	assert.Nil(t, r.validateClusterNetworksUpdate(context.Background(), from,
		networkCluster("1.31.4", nil, baseNetworkPool("a", "net-other"), networkPool("b", "net-cluster"))),
		"VMW pools choose their network freely")

	d := r.validateClusterNetworksUpdate(context.Background(), from,
		networkCluster("1.31.4", []string{"net-ci"}, networkPool("a", "net-cluster")))
	require.NotNil(t, d)
	assert.Contains(t, d.Detail(), "only supported on OSP")
}

func TestUpdateClusterNetworksBefore(t *testing.T) {
	fastReconcileWait(t)
	r, writes := updateRecorder(t, "osp")

	after, d := r.updateClusterNetworksBefore(context.Background(), networkCluster("1.34.6", nil), networkCluster("1.34.6", nil))
	require.Nil(t, d)
	assert.Nil(t, after)
	assert.Empty(t, *writes, "an unchanged list is not sent")

	after, d = r.updateClusterNetworksBefore(context.Background(), networkCluster("1.34.6", []string{"net-a"}), networkCluster("1.34.6", []string{"net-b"}))
	require.Nil(t, d)
	assert.Equal(t, []string{"net-b"}, after, "net-a is removed after the pool update")
	require.Len(t, *writes, 1)
	assert.Contains(t, (*writes)[0], "/v2/edit-multiple-network/shoots/base-mgmt-ab12cd34")
}
