package fptcloud_mfke

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"terraform-provider-fptcloud/commons"

	diag2 "github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var k8sVersionPath = path.Root("k8s_version")

// k8sVersionInfo is one entry of the get_k8s_versions response. The response
// also carries a large os_version tree per entry; it is not needed here and is
// left out so json.Unmarshal skips it.
type k8sVersionInfo struct {
	Value      string `json:"value"`
	Disable    bool   `json:"disable"`
	Deprecated bool   `json:"deprecated"`
	Default    bool   `json:"default"`
	IsBeta     bool   `json:"is_beta"`
	Platform   string `json:"platform"`
}

type k8sVersionsResponse struct {
	Data       []k8sVersionInfo `json:"data"`
	Error      bool             `json:"error"`
	Mess       []string         `json:"mess"`
	StatusCode int              `json:"status_code"`
}

// k8sVersionsCache keeps the version list for the life of the provider
// process, so planning many clusters in one VPC asks the API only once.
// The key includes the client pointer, so two provider configurations
// (e.g. aliases for two regions) never share an entry.
var k8sVersionsCache sync.Map

// getK8sVersions returns the Kubernetes versions the VPC's region offers for
// the platform. The fpt-region header set by sendRequestWithHeader makes the
// list region specific.
func (m *MfkeApiClient) getK8sVersions(vpcId string, platform string) ([]k8sVersionInfo, error) {
	platform = strings.ToLower(platform)
	key := fmt.Sprintf("%p|%s|%s|%s", m.Client, m.Client.Region, vpcId, platform)
	if cached, ok := k8sVersionsCache.Load(key); ok {
		return cached.([]k8sVersionInfo), nil
	}

	a, err := m.sendGet(commons.ApiPath.ManagedFKEK8sVersions(vpcId, platform), platform)
	if err != nil {
		return nil, err
	}
	var response k8sVersionsResponse
	if err = json.Unmarshal(a, &response); err != nil {
		return nil, fmt.Errorf("error decoding Kubernetes versions: %w", err)
	}
	if response.Error {
		return nil, fmt.Errorf("error getting Kubernetes versions: %v", response.Mess)
	}

	versions := make([]k8sVersionInfo, 0, len(response.Data))
	for _, v := range response.Data {
		v.Value = strings.TrimPrefix(strings.TrimSpace(v.Value), "v")
		if v.Value == "" {
			continue
		}
		if v.Platform != "" && !strings.EqualFold(v.Platform, platform) {
			continue
		}
		versions = append(versions, v)
	}
	if len(versions) == 0 {
		return nil, fmt.Errorf("the API returned no Kubernetes versions for platform %s", platform)
	}
	sortK8sVersionsDesc(versions)

	k8sVersionsCache.Store(key, versions)
	return versions, nil
}

// parseK8sVersion splits "1.35.12" into its numeric parts. A missing patch
// counts as 0.
func parseK8sVersion(version string) ([3]int, error) {
	var out [3]int
	parts := strings.Split(strings.TrimPrefix(strings.TrimSpace(version), "v"), ".")
	if len(parts) < 2 || len(parts) > 3 {
		return out, fmt.Errorf("invalid Kubernetes version %q, expected MAJOR.MINOR.PATCH", version)
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return out, fmt.Errorf("invalid Kubernetes version %q, expected MAJOR.MINOR.PATCH", version)
		}
		out[i] = n
	}
	return out, nil
}

// compareK8sVersion returns -1, 0 or 1. Both versions must parse.
func compareK8sVersion(a, b [3]int) int {
	for i := 0; i < 3; i++ {
		if a[i] < b[i] {
			return -1
		}
		if a[i] > b[i] {
			return 1
		}
	}
	return 0
}

func sortK8sVersionsDesc(versions []k8sVersionInfo) {
	sort.SliceStable(versions, func(i, j int) bool {
		a, errA := parseK8sVersion(versions[i].Value)
		b, errB := parseK8sVersion(versions[j].Value)
		if errA != nil || errB != nil {
			return errB != nil && errA == nil
		}
		return compareK8sVersion(a, b) > 0
	})
}

func findK8sVersion(version string, list []k8sVersionInfo) *k8sVersionInfo {
	for i := range list {
		if list[i].Value == version {
			return &list[i]
		}
	}
	return nil
}

func describeK8sVersions(list []k8sVersionInfo) string {
	names := make([]string, 0, len(list))
	for _, v := range list {
		label := v.Value
		switch {
		case v.Default:
			label += " (default)"
		case v.IsBeta:
			label += " (beta)"
		}
		names = append(names, label)
	}
	return strings.Join(names, ", ")
}

func enabledK8sVersions(list []k8sVersionInfo) []k8sVersionInfo {
	out := []k8sVersionInfo{}
	for _, v := range list {
		if !v.Disable {
			out = append(out, v)
		}
	}
	return out
}

// defaultK8sVersion picks the version a new cluster gets when k8s_version is
// left out: the one the API marks default, else the newest enabled non-beta
// one, else the newest enabled one.
func defaultK8sVersion(list []k8sVersionInfo) (string, bool) {
	enabled := enabledK8sVersions(list)
	for _, v := range enabled {
		if v.Default {
			return v.Value, true
		}
	}
	for _, v := range enabled {
		if !v.IsBeta {
			return v.Value, true
		}
	}
	if len(enabled) > 0 {
		return enabled[0].Value, true
	}
	return "", false
}

// validateK8sVersionForCreate accepts only versions the region still offers
// for new clusters.
func validateK8sVersionForCreate(version string, list []k8sVersionInfo) diag2.Diagnostics {
	var diags diag2.Diagnostics
	enabled := enabledK8sVersions(list)
	if v := findK8sVersion(version, list); v != nil && !v.Disable {
		return diags
	}
	diags.AddAttributeError(k8sVersionPath,
		"Invalid k8s_version",
		fmt.Sprintf("k8s_version %q cannot be used to create a cluster in this region. Supported versions: %s",
			version, describeK8sVersions(enabled)),
	)
	return diags
}

// validateK8sVersionUpgradePath holds the rules that need no version list:
// no downgrade, and at most one minor version per upgrade. An unchanged
// version is always accepted, so clusters on versions the region no longer
// offers can still be updated.
func validateK8sVersionUpgradePath(from, to string) diag2.Diagnostics {
	var diags diag2.Diagnostics
	if from == "" || to == "" || from == to {
		return diags
	}
	f, errF := parseK8sVersion(from)
	t, errT := parseK8sVersion(to)
	if errT != nil {
		diags.AddAttributeError(k8sVersionPath, "Invalid k8s_version format", errT.Error())
		return diags
	}
	if errF != nil {
		diags.AddAttributeError(k8sVersionPath, "Invalid k8s_version format",
			fmt.Sprintf("cannot parse the cluster's current version: %s", errF.Error()))
		return diags
	}
	if compareK8sVersion(t, f) < 0 {
		diags.AddAttributeError(k8sVersionPath, "k8s_version downgrade not allowed",
			fmt.Sprintf("Cannot downgrade k8s_version from %s to %s", from, to))
		return diags
	}
	if t[0] != f[0] || t[1] > f[1]+1 {
		diags.AddAttributeError(k8sVersionPath, "k8s_version upgrade too large",
			fmt.Sprintf("Can only upgrade k8s_version by one minor version at a time (from %s to %s)", from, to))
	}
	return diags
}

// validateK8sVersionUpgrade checks an upgrade against the region's list. The
// target only has to exist in the list: a version disabled for new clusters
// can still be the next step for an old one, and the backend has the final
// say. A warning points to a newer enabled patch of the same minor if any.
func validateK8sVersionUpgrade(from, to string, list []k8sVersionInfo) diag2.Diagnostics {
	diags := validateK8sVersionUpgradePath(from, to)
	if diags.HasError() || from == to || to == "" {
		return diags
	}
	f, _ := parseK8sVersion(from)
	t, _ := parseK8sVersion(to)

	if findK8sVersion(to, list) == nil {
		candidates := []k8sVersionInfo{}
		for _, v := range list {
			pv, err := parseK8sVersion(v.Value)
			if err != nil || pv[0] != f[0] || pv[1] > f[1]+1 || compareK8sVersion(pv, f) <= 0 {
				continue
			}
			candidates = append(candidates, v)
		}
		detail := fmt.Sprintf("k8s_version %q is not offered in this region.", to)
		if len(candidates) > 0 {
			detail += fmt.Sprintf(" Versions you can upgrade to from %s: %s", from, describeK8sVersions(candidates))
		} else {
			detail += fmt.Sprintf(" No upgrade is available from %s.", from)
		}
		diags.AddAttributeError(k8sVersionPath, "Invalid k8s_version", detail)
		return diags
	}

	for _, v := range list {
		pv, err := parseK8sVersion(v.Value)
		if err != nil || v.Disable || pv[0] != t[0] || pv[1] != t[1] || compareK8sVersion(pv, t) <= 0 {
			continue
		}
		// list is sorted newest first, so this is the newest enabled patch.
		diags.AddAttributeWarning(k8sVersionPath, "Newer patch version available",
			fmt.Sprintf("k8s_version %s has a newer patch in this region: %s", to, v.Value))
		break
	}
	return diags
}

// k8sVersionListUnavailable is the warning shown when the version list cannot
// be fetched: the client-side check is skipped and the backend decides.
func k8sVersionListUnavailable(err error) diag2.Diagnostics {
	var diags diag2.Diagnostics
	diags.AddAttributeWarning(k8sVersionPath, "Could not check k8s_version",
		fmt.Sprintf("Getting the supported Kubernetes versions failed, so k8s_version was not checked; the API will check it instead. Cause: %s", err))
	return diags
}

// checkCreateK8sVersion fills in the region's default version when
// k8s_version is not set, and otherwise checks it can be used for a new
// cluster. Without the version list a default cannot be picked, so that case
// is an error; a set version is then left for the backend to check.
func (r *resourceManagedKubernetesEngine) checkCreateK8sVersion(vpcId, platform string, version *types.String) diag2.Diagnostics {
	var diags diag2.Diagnostics
	list, err := r.mfkeClient.getK8sVersions(vpcId, platform)
	if version.IsNull() || version.IsUnknown() || version.ValueString() == "" {
		if err != nil {
			diags.AddAttributeError(k8sVersionPath, "Cannot choose a default k8s_version",
				fmt.Sprintf("Getting the supported Kubernetes versions failed; set k8s_version explicitly. Cause: %s", err))
			return diags
		}
		def, ok := defaultK8sVersion(list)
		if !ok {
			diags.AddAttributeError(k8sVersionPath, "Cannot choose a default k8s_version",
				"The region offers no Kubernetes version for new clusters; set k8s_version explicitly.")
			return diags
		}
		*version = types.StringValue(def)
		return diags
	}
	if err != nil {
		return k8sVersionListUnavailable(err)
	}
	return validateK8sVersionForCreate(version.ValueString(), list)
}

// checkUpgradeK8sVersion checks a k8s_version change. An unchanged version
// makes no API call, so clusters on versions the region no longer lists keep
// working.
func (r *resourceManagedKubernetesEngine) checkUpgradeK8sVersion(vpcId, platform, from, to string) diag2.Diagnostics {
	if from == "" || to == "" || from == to {
		return nil
	}
	if diags := validateK8sVersionUpgradePath(from, to); diags.HasError() {
		return diags
	}
	list, err := r.mfkeClient.getK8sVersions(vpcId, platform)
	if err != nil {
		return k8sVersionListUnavailable(err)
	}
	return validateK8sVersionUpgrade(from, to, list)
}
