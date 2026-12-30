package fptcloud_mgpu_cluster

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"terraform-provider-fptcloud/commons"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const mfkeRecord = `{"name":"c1","kubernetes_version":"1.34.6","operator_version":{"gpu_operator":"","network_operator":""},"mig_strategy":"","status":"NOTREADY","worker_groups":[{"name":"gpu","driver_type":"PRE_INSTALL","driver_version":"515","deploy_operand":true,"gpu_type":"L4","sharing_client_type":"NONE","max_client":0}]}`

func newMfkeGpuServer(t *testing.T, missing bool, calls *[]string, put *map[string]interface{}) (*MgpuClusterApiClient, mfkeGpuTarget) {
	base := "/v2/xplat/fke-gpu/common/m-fke/vpc/v1/gpu-clusters/c1"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		*calls = append(*calls, req.Method+" "+req.URL.Path)
		switch {
		case req.Method == http.MethodGet && req.URL.Path == base && missing:
			w.WriteHeader(http.StatusNotFound)
		case req.Method == http.MethodGet && req.URL.Path == base:
			_, _ = w.Write([]byte(mfkeRecord))
		case req.Method == http.MethodPost && req.URL.Path == base+"/activate":
			missing = false
		case req.Method == http.MethodPut && req.URL.Path == base:
			body, _ := io.ReadAll(req.Body)
			require.NoError(t, json.Unmarshal(body, put))
		default:
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	t.Cleanup(server.Close)
	client, err := commons.NewClientWithURL("key", server.URL, "VN/SGN2", "tenant", 1)
	require.NoError(t, err)
	return newMgpuClusterApiClient(client), mfkeGpuTarget{vpcId: "v1", clusterName: "c1", platform: "osp", region: "saigon-02-vn", tenantId: "t1", isV2: true}
}

func TestWriteMfkeGpuSoftwareActivatesThenInstalls(t *testing.T) {
	calls := []string{}
	put := map[string]interface{}{}
	api, target := newMfkeGpuServer(t, true, &calls, &put)

	err := api.writeMfkeGpuSoftware(context.Background(), target, mfkeGpuDesired{
		operatorVersion: "v25.10.1",
		migStrategy:     "SINGLE",
		sharing:         map[string]mfkeGpuSharing{"gpu": {clientType: "TIMESLICING", maxClient: 4}},
	})

	require.NoError(t, err)
	assert.Len(t, calls, 4)
	assert.Equal(t, "SINGLE", put["mig_strategy"])
	assert.Equal(t, "v25.10.1", put["operator_version"].(map[string]interface{})["gpu_operator"])
	worker := put["worker_groups"].([]interface{})[0].(map[string]interface{})
	assert.Equal(t, "TIMESLICING", worker["sharing_client_type"])
	assert.Equal(t, float64(4), worker["max_client"])
	assert.Equal(t, true, worker["enable_operand"])
	assert.Equal(t, "PRE_INSTALL", worker["driver_type"])
}

func TestWriteMfkeGpuSoftwareRejectsUnknownWorkerGroup(t *testing.T) {
	calls := []string{}
	put := map[string]interface{}{}
	api, target := newMfkeGpuServer(t, false, &calls, &put)

	err := api.writeMfkeGpuSoftware(context.Background(), target, mfkeGpuDesired{
		operatorVersion: "v25.10.1",
		sharing:         map[string]mfkeGpuSharing{"other": {clientType: "MPS", maxClient: 2}},
	})

	require.ErrorContains(t, err, "other")
	assert.Empty(t, put)
}

func TestMfkeGpuSoftwareSchemaIsValid(t *testing.T) {
	response := &resource.SchemaResponse{}
	NewResourceManagedKubernetesGpuSoftware().Schema(context.Background(), resource.SchemaRequest{}, response)

	assert.False(t, response.Schema.ValidateImplementation(context.Background()).HasError())
}

func TestValidateMfkeGpuSoftware(t *testing.T) {
	valid := mfkeGpuSoftwareModel{
		GpuOperatorVersion: types.StringValue("v25.10.1"),
		MigStrategy:        types.StringValue("SINGLE"),
		GpuSharing:         map[string]mfkeGpuSharingModel{"gpu": {SharingClientType: types.StringValue("TIMESLICING"), MaxClient: types.Int64Value(4)}},
	}
	assert.Empty(t, validateMfkeGpuSoftware(valid))

	invalid := mfkeGpuSoftwareModel{
		GpuOperatorVersion: types.StringValue(""),
		MigStrategy:        types.StringValue("x"),
		GpuSharing:         map[string]mfkeGpuSharingModel{"gpu": {SharingClientType: types.StringValue("x"), MaxClient: types.Int64Value(1)}},
	}
	assert.Len(t, validateMfkeGpuSoftware(invalid), 4)
}

func TestResetRemovedSharing(t *testing.T) {
	desired := resetRemovedSharing(
		mfkeGpuDesired{sharing: map[string]mfkeGpuSharing{"kept": {clientType: "MPS", maxClient: 2}}},
		map[string]mfkeGpuSharingModel{"kept": {}, "removed": {}},
	)

	assert.Equal(t, mfkeGpuSharing{clientType: "MPS", maxClient: 2}, desired.sharing["kept"])
	assert.Equal(t, mfkeGpuSharing{clientType: "NONE"}, desired.sharing["removed"])
	assert.True(t, requiresV2API("1.34.6"))
}
