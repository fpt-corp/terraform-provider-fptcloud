package fptcloud_mfke

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"terraform-provider-fptcloud/commons"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// k8sVersionsFixture is a cut-down get_k8s_versions response (hanoi-vn, OSP),
// with os_version trimmed to one key: it is ignored by the decoder.
const k8sVersionsFixture = `{
  "data": [
    {"default": false, "deprecated": false, "disable": false, "is_beta": true,  "is_v2": true,  "label": "v1.37.4",  "os_version": {"floor5": "22.4.13220250604"}, "platform": "OSP", "value": "1.37.4"},
    {"default": false, "deprecated": false, "disable": true,  "is_beta": true,  "is_v2": true,  "label": "v1.37.2",  "platform": "OSP", "value": "1.37.2"},
    {"default": false, "deprecated": false, "disable": false, "is_beta": true,  "is_v2": true,  "label": "v1.36.8",  "platform": "OSP", "value": "1.36.8"},
    {"default": false, "deprecated": false, "disable": true,  "is_beta": false, "is_v2": true,  "label": "v1.35.6",  "platform": "OSP", "value": "1.35.6"},
    {"default": true,  "deprecated": false, "disable": false, "is_beta": false, "is_v2": true,  "label": "v1.35.12", "platform": "OSP", "value": "1.35.12"},
    {"default": false, "deprecated": false, "disable": false, "is_beta": false, "is_v2": false, "label": "v1.34.6",  "platform": "OSP", "value": "1.34.6"},
    {"default": false, "deprecated": false, "disable": false, "is_beta": false, "is_v2": true,  "label": "v1.33.12", "platform": "OSP", "value": "1.33.12"},
    {"default": false, "deprecated": true,  "disable": true,  "is_beta": false, "is_v2": false, "label": "v1.32.5 ", "platform": "OSP", "value": "1.32.5 "},
    {"default": false, "deprecated": true,  "disable": true,  "is_beta": false, "is_v2": false, "label": "v1.31.4 ", "platform": "OSP", "value": "1.31.4"},
    {"default": false, "deprecated": true,  "disable": true,  "is_beta": false, "is_v2": false, "label": "v1.30.8 ", "platform": "OSP", "value": "1.30.8"},
    {"default": false, "deprecated": false, "disable": false, "is_beta": false, "is_v2": false, "label": "v1.99.0",  "platform": "VMW", "value": "1.99.0"}
  ],
  "error": false,
  "mess": ["Get k8s versions successfully"],
  "status_code": 200,
  "type": "success"
}`

func newK8sVersionsServer(t *testing.T, body string, calls *int32) *MfkeApiClient {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
		atomic.AddInt32(calls, 1)
		assert.True(t, strings.HasSuffix(req.URL.Path, "/v1/xplat/fke/vpc/vpc-1/m-fke/osp/get_k8s_versions"), req.URL.Path)
		assert.Equal(t, "OSP", req.Header.Get("infra-type"))
		_, _ = rw.Write([]byte(body))
	}))
	t.Cleanup(server.Close)
	client, err := commons.NewClientForTestingWithServer(server)
	require.NoError(t, err)
	return newMfkeApiClient(client)
}

func fixtureVersions(t *testing.T) []k8sVersionInfo {
	t.Helper()
	var calls int32
	list, err := newK8sVersionsServer(t, k8sVersionsFixture, &calls).getK8sVersions("vpc-1", "OSP")
	require.NoError(t, err)
	return list
}

func versionValues(list []k8sVersionInfo) []string {
	out := []string{}
	for _, v := range list {
		out = append(out, v.Value)
	}
	return out
}

func TestGetK8sVersions_ParsesFiltersSortsAndCaches(t *testing.T) {
	var calls int32
	client := newK8sVersionsServer(t, k8sVersionsFixture, &calls)

	list, err := client.getK8sVersions("vpc-1", "OSP")
	require.NoError(t, err)

	// trimmed, other platform dropped, newest first (1.35.12 before 1.35.6)
	assert.Equal(t, []string{"1.37.4", "1.37.2", "1.36.8", "1.35.12", "1.35.6", "1.34.6", "1.33.12", "1.32.5", "1.31.4", "1.30.8"}, versionValues(list))

	_, err = client.getK8sVersions("vpc-1", "osp")
	require.NoError(t, err)
	assert.Equal(t, int32(1), atomic.LoadInt32(&calls), "second call must come from the cache")
}

func TestGetK8sVersions_APIError(t *testing.T) {
	var calls int32
	client := newK8sVersionsServer(t, `{"data": [], "error": true, "mess": ["boom"], "status_code": 500}`, &calls)

	_, err := client.getK8sVersions("vpc-1", "osp")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "boom")

	// errors are not cached
	_, _ = client.getK8sVersions("vpc-1", "osp")
	assert.Equal(t, int32(2), atomic.LoadInt32(&calls))
}

func TestDefaultK8sVersion(t *testing.T) {
	list := fixtureVersions(t)
	def, ok := defaultK8sVersion(list)
	require.True(t, ok)
	assert.Equal(t, "1.35.12", def)

	// no default flag: newest enabled non-beta
	noDefault := []k8sVersionInfo{
		{Value: "1.37.4", IsBeta: true},
		{Value: "1.36.0", Disable: true},
		{Value: "1.34.6"},
	}
	def, ok = defaultK8sVersion(noDefault)
	require.True(t, ok)
	assert.Equal(t, "1.34.6", def)

	_, ok = defaultK8sVersion([]k8sVersionInfo{{Value: "1.30.8", Disable: true}})
	assert.False(t, ok)
}

func TestValidateK8sVersionForCreate(t *testing.T) {
	list := fixtureVersions(t)

	for _, v := range []string{"1.37.4", "1.36.8", "1.35.12", "1.34.6", "1.33.12"} {
		assert.False(t, validateK8sVersionForCreate(v, list).HasError(), v)
	}

	for _, v := range []string{"1.35.6", "1.32.5", "1.31.4", "1.28.13", "1.99.0"} {
		diags := validateK8sVersionForCreate(v, list)
		require.True(t, diags.HasError(), v)
		detail := diags[0].Detail()
		assert.Contains(t, detail, "1.35.12 (default)")
		assert.Contains(t, detail, "1.37.4 (beta)")
		supported := detail[strings.Index(detail, "Supported versions:"):]
		assert.NotContains(t, supported, "1.35.6")
		assert.NotContains(t, supported, "1.32.5")
	}
}

func TestValidateK8sVersionUpgradePath(t *testing.T) {
	cases := []struct {
		from, to string
		wantErr  string
	}{
		{"1.31.4", "1.31.4", ""},
		{"1.31.4", "1.32.5", ""},
		{"1.35.6", "1.35.12", ""},
		{"", "1.35.12", ""},
		{"1.35.12", "1.35.6", "downgrade"},
		{"1.35.12", "1.34.6", "downgrade"},
		{"1.33.12", "1.35.12", "too large"},
		{"1.35.12", "2.0.0", "too large"},
		{"1.35.12", "abc", "format"},
	}
	for _, c := range cases {
		diags := validateK8sVersionUpgradePath(c.from, c.to)
		if c.wantErr == "" {
			assert.False(t, diags.HasError(), "%s -> %s: %v", c.from, c.to, diags)
			continue
		}
		require.True(t, diags.HasError(), "%s -> %s", c.from, c.to)
		assert.Contains(t, diags[0].Summary(), c.wantErr, "%s -> %s", c.from, c.to)
	}
}

func TestValidateK8sVersionUpgrade(t *testing.T) {
	list := fixtureVersions(t)

	t.Run("old cluster can take a disabled next step", func(t *testing.T) {
		diags := validateK8sVersionUpgrade("1.31.4", "1.32.5", list)
		assert.False(t, diags.HasError(), diags)
	})

	t.Run("unchanged version is never checked against the list", func(t *testing.T) {
		assert.Empty(t, validateK8sVersionUpgrade("1.28.13", "1.28.13", list))
	})

	t.Run("enabled target", func(t *testing.T) {
		assert.Empty(t, validateK8sVersionUpgrade("1.34.6", "1.35.12", list))
	})

	t.Run("disabled patch warns about newer enabled patch", func(t *testing.T) {
		diags := validateK8sVersionUpgrade("1.34.6", "1.35.6", list)
		require.False(t, diags.HasError())
		require.Len(t, diags, 1)
		assert.Contains(t, diags[0].Detail(), "1.35.12")
	})

	t.Run("target not in the list suggests reachable versions", func(t *testing.T) {
		diags := validateK8sVersionUpgrade("1.34.6", "1.35.1", list)
		require.True(t, diags.HasError())
		detail := diags[0].Detail()
		assert.Contains(t, detail, "1.35.12")
		assert.Contains(t, detail, "1.35.6")
		assert.NotContains(t, detail, "1.36.8")
		assert.NotContains(t, detail, "1.33.12")
	})

	t.Run("path rules still apply", func(t *testing.T) {
		assert.True(t, validateK8sVersionUpgrade("1.33.12", "1.35.12", list).HasError())
	})
}
