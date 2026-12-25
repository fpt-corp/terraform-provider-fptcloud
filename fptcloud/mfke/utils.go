package fptcloud_mfke

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"terraform-provider-fptcloud/commons"
	fptcloud_edge_gateway "terraform-provider-fptcloud/fptcloud/edge_gateway"
	fptcloud_subnet "terraform-provider-fptcloud/fptcloud/subnet"
	"time"
	"unicode"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	diag2 "github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

// GenerateRandomSuffix generates 8 random characters using lowercase letters and digits
func GenerateRandomSuffix() string {
	const alphabet = "abcdefghijklmnopqrstuvwxyz0123456789"
	result := make([]byte, 8)
	randomBytes := make([]byte, 8)
	if _, err := rand.Read(randomBytes); err != nil {
		// Fallback to a simple pattern if crypto/rand fails (should never happen)
		return "abc12345"
	}
	for i := 0; i < 8; i++ {
		result[i] = alphabet[int(randomBytes[i])%len(alphabet)]
	}
	return string(result)
}

// checkClusterName checks if cluster_name ends with exactly 8 characters after a dash
// Pattern: *-XXXXXXXX where X is any alphanumeric character (exactly 8 chars after last dash)
func checkClusterName(clusterName string) bool {
	pattern := regexp.MustCompile(`-[a-zA-Z0-9]{8}$`)
	return pattern.MatchString(clusterName)
}

// getNetworkInfoByPlatform network_id, network name
func getNetworkInfoByPlatform(ctx context.Context, client fptcloud_subnet.SubnetService, vpcId, platform string, w *managedKubernetesEngineDataWorker, data *managedKubernetesEngineData) (string, string, error) {
	if strings.ToLower(platform) == "vmw" {
		// For VMW platform, try to get network ID from worker's network name
		networkName := w.ProviderConfig.NetworkName
		tflog.Info(ctx, fmt.Sprintf("DEBUG: Worker %s - networkName from ProviderConfig: '%s'", w.Name, networkName))
		if networkName != "" {
			// Use FindSubnetByName to get both network ID and name
			subnet, err := client.FindSubnetByName(fptcloud_subnet.FindSubnetDTO{
				NetworkName: networkName,
				VpcId:       vpcId,
			})
			if err == nil && subnet != nil {
				return subnet.NetworkID, subnet.NetworkName, nil
			}
		}

		// Fallback: try to get network ID from cluster's networking config
		clusterNetworkID := data.Spec.Networking.Nodes
		if clusterNetworkID != "" {
			// Try to find the network name for this network ID
			networks, err := client.ListSubnet(vpcId)
			if err == nil {
				for _, n := range *networks {
					if n.NetworkID == clusterNetworkID {
						return n.NetworkID, n.NetworkName, nil
					}
				}
			}
			// If we can't find the network name, return the network ID and empty name
			return clusterNetworkID, "", nil
		}

		// Final fallback to empty values
		return "", networkName, nil
	} else {
		// OSP: a pool on an extra network of the cluster network list records
		// it in providerConfig.networkID; otherwise it uses the cluster network.
		networkId := ospPoolNetworkId(w.ProviderConfig.NetworkID, data.Spec.Provider.InfrastructureConfig.Networks.Id)
		return getNetworkByIdOrName(ctx, client, vpcId, "", networkId)
	}
}

// getNetworkByIdOrName network_id, network name
func getNetworkByIdOrName(ctx context.Context, client fptcloud_subnet.SubnetService, vpcId string, networkName string, networkId string) (string, string, error) {
	if networkName != "" && networkId != "" {
		return "", "", errors.New("only specify network name or id")
	}

	if networkName != "" {
		tflog.Info(ctx, "Resolving network ID for VPC "+vpcId+", network "+networkName)

		networks, err := client.FindSubnetByName(fptcloud_subnet.FindSubnetDTO{
			NetworkName: networkName,
			NetworkID:   networkId,
			VpcId:       vpcId,
		})
		if err != nil {
			return "", "", err
		}

		return networks.NetworkID, networks.NetworkName, nil
	} else {
		tflog.Info(ctx, "Resolving network ID for VPC "+vpcId+", network_id "+networkId)

		networks, err := client.ListSubnet(vpcId)
		if err != nil {
			return "", "", err
		}

		for _, n := range *networks {
			if n.NetworkID == networkId {
				return n.NetworkID, n.NetworkName, nil
			}
		}

		return "", "", errors.New("no such network found")
	}
}

func TopFields() map[string]schema.Attribute {
	topLevelAttributes := map[string]schema.Attribute{}
	// Required string fields
	requiredStrings := []string{
		"vpc_id", "cluster_name", "network_id",
	}
	// Optional string fields
	optionalStrings := []string{
		"k8s_version", "internal_subnet_lb", "edge_gateway_name", "auto_upgrade_timezone", "edge_gateway_id", "network_type",
		"network_overlay", "purpose", "pod_network", "pod_prefix", "service_network", "service_prefix",
	}
	// Required int fields
	requiredInts := []string{}
	// Optional int fields
	optionalInts := []string{"k8s_max_pod"}
	// Optional bool fields
	optionalBools := []string{"is_enable_auto_upgrade"}
	// Optional list fields
	optionalLists := []string{"auto_upgrade_expression"}

	for _, attribute := range requiredStrings {
		topLevelAttributes[attribute] = schema.StringAttribute{
			Required:      true,
			PlanModifiers: forceNewPlanModifiersString,
			Description:   descriptions[attribute],
		}
	}
	for _, attribute := range optionalStrings {
		topLevelAttributes[attribute] = schema.StringAttribute{
			Optional:    true,
			Computed:    true,
			Description: descriptions[attribute],
		}
	}
	for _, attribute := range requiredInts {
		topLevelAttributes[attribute] = schema.Int64Attribute{
			Required:      true,
			PlanModifiers: forceNewPlanModifiersInt,
			Description:   descriptions[attribute],
		}
	}
	for _, attribute := range optionalInts {
		topLevelAttributes[attribute] = schema.Int64Attribute{
			Optional:    true,
			Computed:    true,
			Description: descriptions[attribute],
		}
	}
	for _, attribute := range optionalBools {
		topLevelAttributes[attribute] = schema.BoolAttribute{
			Optional:    true,
			Computed:    true,
			Description: descriptions[attribute],
		}
	}
	for _, attribute := range optionalLists {
		topLevelAttributes[attribute] = schema.ListAttribute{
			Optional:    true,
			Computed:    true,
			ElementType: types.StringType,
			Description: descriptions[attribute],
		}
	}

	// The API accepts only a fixed list of timezones; checking it here makes a
	// wrong value fail at plan time instead of during apply.
	topLevelAttributes["auto_upgrade_timezone"] = schema.StringAttribute{
		Optional:    true,
		Computed:    true,
		Description: descriptions["auto_upgrade_timezone"],
		Validators:  []validator.String{autoUpgradeTimezoneValidator{}},
	}

	// tags is a Set, not a List: the API returns a cluster's tags in its own
	// order, so an ordered type would report a spurious diff — or an
	// inconsistent-result error — whenever that order differs from the config.
	topLevelAttributes["tags"] = schema.SetAttribute{
		Optional:    true,
		Computed:    true,
		ElementType: types.StringType,
		Description: descriptions["tags"],
	}

	// additional_network_ids is a Set for the same reason as tags. When it is
	// left out, the plan keeps the list the platform reports, so a list set on
	// the portal is not removed.
	topLevelAttributes["additional_network_ids"] = schema.SetAttribute{
		Optional:      true,
		Computed:      true,
		ElementType:   types.StringType,
		Description:   descriptions["additional_network_ids"],
		PlanModifiers: []planmodifier.Set{setplanmodifier.UseStateForUnknown()},
	}

	// Special handling for is_running - not computed, with default value
	topLevelAttributes["is_running"] = schema.BoolAttribute{
		Optional:    true,
		Computed:    true,
		Description: descriptions["is_running"],
		Default:     booldefault.StaticBool(true),
	}

	topLevelAttributes["cluster_autoscaler"] = schema.ObjectAttribute{
		Description: "Configuration for cluster autoscaler.",
		Optional:    true,
		Computed:    true,
		AttributeTypes: map[string]attr.Type{
			"is_enable_auto_scaling":           types.BoolType,
			"scale_down_delay_after_add":       types.Int64Type,
			"scale_down_delay_after_delete":    types.Int64Type,
			"scale_down_delay_after_failure":   types.Int64Type,
			"scale_down_unneeded_time":         types.Int64Type,
			"scale_down_utilization_threshold": types.Float64Type,
			"scan_interval":                    types.Int64Type,
			"expander":                         types.StringType,
		},
	}

	topLevelAttributes["cluster_endpoint_access"] = schema.ObjectAttribute{
		Description: "Configuration for cluster endpoint access.",
		Optional:    true,
		Computed:    true,
		AttributeTypes: map[string]attr.Type{
			"type":       types.StringType,
			"allow_cidr": types.ListType{ElemType: types.StringType},
		},
	}

	topLevelAttributes["hibernation_schedules"] = schema.ListAttribute{
		Description: "List of hibernation schedules for the cluster. Each schedule specifies a start and end time in cron format.",
		Optional:    true,
		ElementType: types.ObjectType{
			AttrTypes: map[string]attr.Type{
				"start":    types.StringType,
				"end":      types.StringType,
				"location": types.StringType,
			},
		},
	}

	return topLevelAttributes
}

func PoolFields() map[string]schema.Attribute {
	poolLevelAttributes := map[string]schema.Attribute{}
	// Required string fields
	requiredStrings := []string{
		"name", "storage_profile", "worker_type",
	}
	// Optional string fields
	optionalStrings := []string{"gpu_sharing_client", "driver_installation_type", "network_name", "network_id", "container_runtime", "gpu_driver_version", "vgpu_id"}
	// Required int fields
	requiredInts := []string{"worker_disk_size", "scale_min", "scale_max"}
	// Optional int fields
	optionalInts := []string{"max_client"}
	// Required bool fields
	requiredBools := []string{}
	// Optional bool fields
	optionalBools := []string{"worker_base", "is_enable_auto_repair"}
	// Optional list fields
	optionalLists := []string{}

	for _, attribute := range requiredStrings {
		poolLevelAttributes[attribute] = schema.StringAttribute{
			Required:    true,
			Description: descriptions[attribute],
		}
	}
	for _, attribute := range optionalStrings {
		poolLevelAttributes[attribute] = schema.StringAttribute{
			Optional:    true,
			Computed:    true,
			Description: descriptions[attribute],
		}
	}
	for _, attribute := range requiredInts {
		poolLevelAttributes[attribute] = schema.Int64Attribute{
			Required:    true,
			Description: descriptions[attribute],
		}
	}
	for _, attribute := range optionalInts {
		poolLevelAttributes[attribute] = schema.Int64Attribute{
			Optional:    true,
			Computed:    true,
			Description: descriptions[attribute],
		}
	}
	for _, attribute := range requiredBools {
		poolLevelAttributes[attribute] = schema.BoolAttribute{
			Required:    true,
			Description: descriptions[attribute],
		}
	}

	for _, attribute := range optionalBools {
		poolLevelAttributes[attribute] = schema.BoolAttribute{
			Optional:    true,
			Computed:    true,
			Description: descriptions[attribute],
		}
	}
	for _, attribute := range optionalLists {
		poolLevelAttributes[attribute] = schema.ListAttribute{
			Optional:    true,
			Computed:    true,
			ElementType: types.StringType,
			Description: descriptions[attribute],
		}
	}

	// tags is a Set because the API returns a pool's tags in its own order, so
	// an ordered type would reject that order as inconsistent with the plan.
	//
	// It is Optional but NOT Computed, unlike most attributes here. Cluster
	// tags propagate down to every pool, so the API always reports them as part
	// of the pool's set — but this attribute holds only the pool's OWN extra
	// tags. Marking it Computed would make Terraform require the planned value
	// to equal either the config or the prior state, which rules out the
	// provider reconciling the two; leaving it Optional lets the read subtract
	// the inherited tags and keep what the user actually declared.
	poolLevelAttributes["pool_tags"] = schema.SetAttribute{
		Optional:    true,
		ElementType: types.StringType,
		Description: descriptions["pool_tags"],
	}

	// kv is a Set (not a List): entries are unordered key/value pairs, so
	// reordering them in config must not produce a plan diff, and the API
	// response order (a Go map, effectively random) must not be rejected as
	// inconsistent with the plan.
	poolLevelAttributes["kv"] = schema.SetAttribute{
		Optional: true,
		Computed: true,
		ElementType: types.ObjectType{
			AttrTypes: map[string]attr.Type{
				"name":  types.StringType,
				"value": types.StringType,
			},
		},
	}

	// taints is a Set for the same reason as kv: entries are unordered, so
	// reordering them in config must not produce a plan diff, and the API
	// response order must not be rejected as inconsistent with the plan.
	poolLevelAttributes["taints"] = schema.SetAttribute{
		Optional: true,
		Computed: true,
		ElementType: types.ObjectType{
			AttrTypes: map[string]attr.Type{
				"key":    types.StringType,
				"value":  types.StringType,
				"effect": types.StringType,
			},
		},
	}

	return poolLevelAttributes
}

// MapTerraformToJson map terraform to json to CREATE
func MapTerraformToJson(r *resourceManagedKubernetesEngine, ctx context.Context, from *managedKubernetesEngine, to *managedKubernetesEngineJson, vpcId string) *diag2.ErrorDiagnostic {
	to.ClusterName = from.ClusterName.ValueString()
	to.K8SVersion = from.K8SVersion.ValueString()
	to.Purpose = from.Purpose.ValueString()
	defaultNetworkID, defaultNetworkName, err := getNetworkByIdOrName(ctx, r.subnetClient, vpcId, "", from.NetworkID.ValueString())

	if err != nil {
		d := diag2.NewErrorDiagnostic("Error getting default network", err.Error())
		return &d
	}

	pools := make([]*managedKubernetesEnginePoolJson, 0)
	for _, item := range from.Pools {
		name := item.WorkerPoolID.ValueString()

		// KVs
		kvs := make([]map[string]string, 0)
		if !item.Kv.IsNull() && !item.Kv.IsUnknown() {
			// Sort KV blocks by key name for a deterministic request payload
			for _, kv := range sortKVByKey(item.Kv) {
				if kv.Name.IsNull() && kv.Value.IsNull() {
					continue
				}
				key := kv.Name.ValueString()
				val := kv.Value.ValueString()
				if key == "" && val == "" {
					continue
				}

				// Skip system-generated keys when sending request
				if isSystemGeneratedKey(key) {
					continue
				}

				kvs = append(kvs, map[string]string{key: val})
			}
		}

		// Automatically add required system-generated keys for GPU pools
		if item.VGpuID.ValueString() != "" {
			// Check which required GPU labels are already present
			hasMigConfig := false
			hasWorkerType := false
			migConfigValue := "all-1g.6gb" // default value

			if !item.Kv.IsNull() && !item.Kv.IsUnknown() {
				for _, kvElement := range item.Kv.Elements() {
					if kvObj, ok := kvElement.(types.Object); ok {
						kvAttrs := kvObj.Attributes()
						name := kvAttrs["name"].(types.String).ValueString()
						value := kvAttrs["value"].(types.String).ValueString()

						if name == "nvidia.com/mig.config" {
							hasMigConfig = true
							migConfigValue = value // use user-specified value
						}
						if name == "worker.fptcloud/type" {
							hasWorkerType = true
						}
					}
				}
			}

			// Add nvidia.com/mig.config if not present, or use user-specified value
			if !hasMigConfig {
				kvs = append(kvs, map[string]string{"nvidia.com/mig.config": migConfigValue})
			}

			// Add worker.fptcloud/type if not present
			if !hasWorkerType {
				kvs = append(kvs, map[string]string{"worker.fptcloud/type": "gpu"})
			}
		}

		// Taints
		taints := make([]map[string]interface{}, 0)
		if !item.Taints.IsNull() && !item.Taints.IsUnknown() {
			for _, taintElement := range item.Taints.Elements() {
				if taintObj, ok := taintElement.(types.Object); ok {
					taintAttrs := taintObj.Attributes()
					key := taintAttrs["key"].(types.String)
					value := taintAttrs["value"].(types.String)
					effect := taintAttrs["effect"].(types.String)

					if key.IsNull() && value.IsNull() && effect.IsNull() {
						continue
					}
					keyStr := key.ValueString()
					valStr := value.ValueString()
					effectStr := effect.ValueString()
					if keyStr == "" && valStr == "" && effectStr == "" {
						continue
					}
					taintMap := map[string]interface{}{
						keyStr: map[string]string{
							"value":  valStr,
							"effect": effectStr,
						},
					}
					taints = append(taints, taintMap)
				}
			}
		}

		newItem := &managedKubernetesEnginePoolJson{
			StorageProfile:         item.StorageProfile.ValueString(),
			WorkerType:             item.WorkerType.ValueString(),
			WorkerDiskSize:         item.WorkerDiskSize.ValueInt64(),
			ScaleMin:               item.ScaleMin.ValueInt64(),
			ScaleMax:               item.ScaleMax.ValueInt64(),
			IsEnableAutoRepair:     item.IsEnableAutoRepair.ValueBool(),
			WorkerPoolID:           &name,
			WorkerBase:             item.WorkerBase.ValueBool(),
			VGpuID:                 item.VGpuID.ValueString(),
			MaxClient:              item.MaxClient.ValueInt64(),
			GpuSharingClient:       item.GpuSharingClient.ValueString(),
			GpuDriverVersion:       item.GpuDriverVersion.ValueString(),
			DriverInstallationType: item.DriverInstallationType.ValueString(),
			Tags:                   mergeClusterAndPoolTagIds(from.Tags, item.PoolTags),
			IsCreate:               true,
			IsScale:                false,
			IsOthers:               false,
			ContainerRuntime:       item.ContainerRuntime.ValueString(),
			Kv:                     kvs,
			Taints:                 taints,
		}
		if item.VGpuID.ValueString() != "" {
			newItem.IsDisplayGPU = true
		} else {
			newItem.IsDisplayGPU = false
		}

		if item.ScaleMin.ValueInt64() == item.ScaleMax.ValueInt64() {
			newItem.AutoScale = false
		} else {
			newItem.AutoScale = true
		}

		if item.NetworkName.ValueString() == "" && item.NetworkID.ValueString() == "" {
			newItem.NetworkName = defaultNetworkName
			newItem.NetworkID = defaultNetworkID
		} else if item.NetworkID.ValueString() == "" {
			// If network_id is empty but network_name is provided, use cluster's network_id
			newItem.NetworkName = item.NetworkName.ValueString()
			newItem.NetworkID = defaultNetworkID
		} else if item.NetworkName.ValueString() == "" {
			// network_id is provided but network_name is empty: use the cluster's
			// network_name when the pool is on the cluster network, otherwise the
			// name of the pool's own network (OSP: a network of additional_network_ids).
			newItem.NetworkName = defaultNetworkName
			newItem.NetworkID = item.NetworkID.ValueString()
			if newItem.NetworkID != defaultNetworkID {
				_, networkName, err := getNetworkByIdOrName(ctx, r.subnetClient, vpcId, "", newItem.NetworkID)
				if err != nil {
					d := diag2.NewErrorDiagnostic("Error getting network by id", err.Error())
					return &d
				}
				newItem.NetworkName = networkName
			}
		} else {
			if item.NetworkName.ValueString() == "" {
				_, networkName, err := getNetworkByIdOrName(ctx, r.subnetClient, vpcId, "", item.NetworkID.ValueString())
				if err != nil {
					d := diag2.NewErrorDiagnostic("Error getting network by id", err.Error())
					return &d
				}
				newItem.NetworkName = networkName
				newItem.NetworkID = item.NetworkID.ValueString()
			} else {
				networkID, _, err := getNetworkByIdOrName(ctx, r.subnetClient, vpcId, item.NetworkName.ValueString(), "")
				if err != nil {
					d := diag2.NewErrorDiagnostic("Error getting network by name", err.Error())
					return &d
				}
				newItem.NetworkID = networkID
				newItem.NetworkName = item.NetworkName.ValueString()
			}
		}

		pools = append(pools, newItem)
	}
	to.Pools = pools

	to.NetworkID = from.NetworkID.ValueString()
	to.PodNetwork = from.PodNetwork.ValueString()
	to.PodPrefix = from.PodPrefix.ValueString()
	to.ServiceNetwork = from.ServiceNetwork.ValueString()
	to.ServicePrefix = from.ServicePrefix.ValueString()
	to.K8SMaxPod = from.K8SMaxPod.ValueInt64()
	to.NetworkType = from.NetworkType.ValueString()
	to.NetworkOverlay = from.NetworkOverlay.ValueString()
	to.EdgeGatewayId = from.EdgeGatewayId.ValueString()

	platform, e := r.tenancyClient.GetVpcPlatform(ctx, vpcId)
	if e != nil {
		d := diag2.NewErrorDiagnostic("Error getting platform for VPC "+vpcId, e.Error())
		return &d
	}

	// Both platforms take the same wire field; only the meaning of the value differs
	// (OSP: subnet ID, VMW: subnet CIDR).
	to.InternalSubnetLb = from.InternalSubnetLb.ValueString()

	if strings.ToLower(platform) == "osp" {
		to.EdgeGatewayId = ""
		to.EdgeGatewayName = ""
		to.NetworkNonDefaultIds = setToSortedStrings(from.AdditionalNetworkIds)
	} else {
		// get edge gateway name
		edgeGatewayId := to.EdgeGatewayId
		edge, err := r.GetEdgeGateway(ctx, edgeGatewayId, vpcId)
		if err != nil {
			return err
		}
		to.EdgeGatewayName = edge.Name
	}

	if !from.ClusterEndpointAccess.IsNull() && !from.ClusterEndpointAccess.IsUnknown() {
		attrs := from.ClusterEndpointAccess.Attributes()

		typeStr := attrs["type"].(types.String).ValueString()

		allowCidrsAttr := attrs["allow_cidr"].(types.List)
		var allowCidrs []string
		for _, v := range allowCidrsAttr.Elements() {
			allowCidrs = append(allowCidrs, v.(types.String).ValueString())
		}

		to.ClusterEndpointAccess = &ClusterEndpointAccessJson{
			Type:      typeStr,
			AllowCidr: allowCidrs,
		}
	}

	if !from.IsEnableAutoUpgrade.IsNull() && !from.IsEnableAutoUpgrade.IsUnknown() {
		to.IsEnableAutoUpgrade = from.IsEnableAutoUpgrade.ValueBool()
	}

	if !from.AutoUpgradeExpression.IsNull() && !from.AutoUpgradeExpression.IsUnknown() {
		var exprs []string
		for _, e := range from.AutoUpgradeExpression.Elements() {
			if str, ok := e.(types.String); ok && !str.IsNull() && !str.IsUnknown() {
				exprs = append(exprs, str.ValueString())
			}
		}
		to.AutoUpgradeExpression = exprs
	}

	if !from.AutoUpgradeTimezone.IsNull() && !from.AutoUpgradeTimezone.IsUnknown() {
		to.AutoUpgradeTimezone = from.AutoUpgradeTimezone.ValueString()
	}

	if !from.ClusterAutoscaler.IsNull() && !from.ClusterAutoscaler.IsUnknown() {
		autoscalerAttrs := from.ClusterAutoscaler.Attributes()

		clusterAutoscaler := map[string]interface{}{
			"isEnableAutoScaling":           autoscalerAttrs["is_enable_auto_scaling"].(types.Bool).ValueBool(),
			"scaleDownDelayAfterAdd":        autoscalerAttrs["scale_down_delay_after_add"].(types.Int64).ValueInt64(),
			"scaleDownDelayAfterDelete":     autoscalerAttrs["scale_down_delay_after_delete"].(types.Int64).ValueInt64(),
			"scaleDownDelayAfterFailure":    autoscalerAttrs["scale_down_delay_after_failure"].(types.Int64).ValueInt64(),
			"scaleDownUnneededTime":         autoscalerAttrs["scale_down_unneeded_time"].(types.Int64).ValueInt64(),
			"scaleDownUtilizationThreshold": autoscalerAttrs["scale_down_utilization_threshold"].(types.Float64).ValueFloat64(),
			"scanInterval":                  autoscalerAttrs["scan_interval"].(types.Int64).ValueInt64(),
			"expander":                      strings.ToLower(autoscalerAttrs["expander"].(types.String).ValueString()),
		}

		to.ClusterAutoscaler = clusterAutoscaler
	}

	to.Tags = listToTagIds(from.Tags)

	to.TypeCreate = "create"

	return nil
}

// remapPools
func (r *resourceManagedKubernetesEngine) remapPools(item *managedKubernetesEnginePool, name string, clusterNetworkID string, clusterNetworkName string, clusterTags types.Set) *managedKubernetesEnginePoolJson {

	var workerPoolID *string
	if name == "" || name == "worker-new" || item.WorkerPoolID.IsNull() || item.WorkerPoolID.IsUnknown() {
		workerPoolID = nil // new pool
	} else {
		workerPoolID = &name // existing pool
	}

	kvs := make([]map[string]string, 0)
	if !item.Kv.IsNull() && !item.Kv.IsUnknown() {
		// Sort KV blocks by key name for a deterministic request payload
		for _, kv := range sortKVByKey(item.Kv) {
			if kv.Name.IsNull() && kv.Value.IsNull() {
				continue
			}
			key := kv.Name.ValueString()
			val := kv.Value.ValueString()
			if key == "" && val == "" {
				continue
			}

			// Skip system-generated keys when sending request
			if isSystemGeneratedKey(key) {
				continue
			}

			kvs = append(kvs, map[string]string{key: val})
		}
	}

	taints := make([]map[string]interface{}, 0)
	if !item.Taints.IsNull() && !item.Taints.IsUnknown() {
		for _, taintElement := range item.Taints.Elements() {
			if taintObj, ok := taintElement.(types.Object); ok {
				taintAttrs := taintObj.Attributes()
				key := taintAttrs["key"].(types.String)
				value := taintAttrs["value"].(types.String)
				effect := taintAttrs["effect"].(types.String)

				if key.IsNull() && value.IsNull() && effect.IsNull() {
					continue
				}
				keyStr := key.ValueString()
				valStr := value.ValueString()
				effectStr := effect.ValueString()
				if keyStr == "" && valStr == "" && effectStr == "" {
					continue
				}
				taintMap := map[string]interface{}{
					keyStr: map[string]string{
						"value":  valStr,
						"effect": effectStr,
					},
				}
				taints = append(taints, taintMap)
			}
		}
	}

	// Handle network ID and name for VMW platform
	networkID := item.NetworkID.ValueString()
	networkName := item.NetworkName.ValueString()

	// If network ID is empty (common for VMW platform), use cluster's network ID and name
	if networkID == "" {
		networkID = clusterNetworkID
		networkName = clusterNetworkName
	}

	newItem := &managedKubernetesEnginePoolJson{
		WorkerPoolID:           workerPoolID,
		StorageProfile:         item.StorageProfile.ValueString(),
		WorkerType:             item.WorkerType.ValueString(),
		WorkerDiskSize:         item.WorkerDiskSize.ValueInt64(),
		ScaleMin:               item.ScaleMin.ValueInt64(),
		ScaleMax:               item.ScaleMax.ValueInt64(),
		MaxClient:              item.MaxClient.ValueInt64(),
		NetworkID:              networkID,
		NetworkName:            networkName,
		VGpuID:                 item.VGpuID.ValueString(),
		DriverInstallationType: item.DriverInstallationType.ValueString(),
		GpuDriverVersion:       item.GpuDriverVersion.ValueString(),
		Tags:                   mergeClusterAndPoolTagIds(clusterTags, item.PoolTags),
		GpuSharingClient:       item.GpuSharingClient.ValueString(),
		ContainerRuntime:       item.ContainerRuntime.ValueString(),
		Kv:                     kvs,
		Taints:                 taints,
		AutoScale:              item.ScaleMin.ValueInt64() != item.ScaleMax.ValueInt64(),
		IsDisplayGPU:           false,
		IsCreate:               false,
		IsScale:                false,
		IsOthers:               false,
		IsEnableAutoRepair:     item.IsEnableAutoRepair.ValueBool(),
		WorkerBase:             item.WorkerBase.ValueBool(),
	}

	// Set IsDisplayGPU if VGpuID is set
	if item.VGpuID.ValueString() != "" {
		newItem.IsDisplayGPU = true
	}
	// Set IsCreate for new pool
	if workerPoolID == nil {
		newItem.IsCreate = true
	}

	return newItem
}

// checkForError
func (r *resourceManagedKubernetesEngine) CheckForError(a []byte) *diag2.ErrorDiagnostic {
	var re map[string]interface{}
	err := json.Unmarshal(a, &re)
	if err != nil {
		res := diag2.NewErrorDiagnostic("Error unmarshalling response", err.Error())
		return &res
	}
	if e, ok := re["error"]; ok {
		if e == true {
			res := diag2.NewErrorDiagnostic("Response contained an error field", "Response body was "+string(a))
			return &res
		}
	}
	return nil
}

// diff
func (r *resourceManagedKubernetesEngine) Diff(ctx context.Context, from *managedKubernetesEngine, to *managedKubernetesEngine) *diag2.ErrorDiagnostic {
	// Check the pool networks first: the steps below change the cluster one by
	// one, and a version upgrade cannot be undone.
	if err := r.validateClusterNetworksUpdate(ctx, from, to); err != nil {
		return err
	}

	// Handle Version changes
	if from.K8SVersion != to.K8SVersion {
		err := r.upgradeVersion(ctx, from, to)
		if err != nil {
			return err
		}
	}

	// Handle is_running changes
	if from.IsRunning.ValueBool() != to.IsRunning.ValueBool() {
		err := r.updateIsRunning(ctx, to, from)
		if err != nil {
			return err
		}
	}

	// Handle hibernation schedules changes
	if !to.HibernationSchedules.Equal(from.HibernationSchedules) {
		err := r.updateHibernationSchedules(ctx, to, from)
		if err != nil {
			return err
		}
	}

	// Handle auto upgrade version changes
	if from.IsEnableAutoUpgrade.ValueBool() != to.IsEnableAutoUpgrade.ValueBool() ||
		!to.AutoUpgradeTimezone.Equal(from.AutoUpgradeTimezone) ||
		!to.AutoUpgradeExpression.Equal(from.AutoUpgradeExpression) {

		if err := r.updateAutoUpgradeVersion(ctx, to, from); err != nil {
			return err
		}
	}

	// Handle cluster endpoint CIDR changes
	if !to.ClusterEndpointAccess.Equal(from.ClusterEndpointAccess) {
		err := r.updateClusterEndpointCIDR(ctx, to, from)
		if err != nil {
			return err
		}
	}

	if !to.ClusterAutoscaler.Equal(from.ClusterAutoscaler) {
		err := r.updateClusterAutoscaler(ctx, to, from)
		if err != nil {
			return err
		}
	}

	// Handle internal subnet LB changes
	if !to.InternalSubnetLb.Equal(from.InternalSubnetLb) {
		err := r.updateInternalSubnetLb(ctx, to, from)
		if err != nil {
			return err
		}
	}

	// Worker pool changes. configure-worker rewrites the tags of every pool it
	// is given, and the platform derives the cluster's own tag set from those,
	// so a pool update can drop cluster tags it wasn't told about.
	//
	// Note updateWorkerPools refreshes `from` from the API as its first step,
	// so from.Tags is not the prior configuration afterwards — compare the tag
	// sets before calling it.
	tagsChanged := !to.Tags.Equal(from.Tags)

	// Cluster network list (OSP): networks are added before the pool update,
	// because a new pool may use them, and removed after it. Computed before
	// updateWorkerPools, which refreshes `from`.
	networksAfter, networkErr := r.updateClusterNetworksBefore(ctx, from, to)
	if networkErr != nil {
		return networkErr
	}

	poolsChanged := r.DiffPool(ctx, from, to)
	if poolsChanged {
		if err := r.updateWorkerPools(ctx, from, to); err != nil {
			return err
		}
	}

	if networksAfter != nil {
		// Let the nodes of a removed pool go before their network does.
		if err := r.waitForReconcile(ctx, to, poolsChanged); err != nil {
			return err
		}
		if err := r.editClusterNetworks(ctx, to.VpcId.ValueString(), "osp", to.Id.ValueString(), to.K8SVersion.ValueString(), to.NetworkID.ValueString(), networksAfter); err != nil {
			return err
		}
	}

	// Cluster tags go last: the tagging endpoint is authoritative and
	// propagates down to every pool, so applying it after a pool update
	// restores anything configure-worker clobbered. Run it whenever the tags
	// changed, and also after any pool update, for that reason.
	if tagsChanged || poolsChanged {
		if err := r.updateClusterTags(ctx, to, from); err != nil {
			return err
		}
	}

	return nil
}

// diffPool
func (r *resourceManagedKubernetesEngine) DiffPool(ctx context.Context, from *managedKubernetesEngine, to *managedKubernetesEngine) bool {
	fromPool := map[string]*managedKubernetesEnginePool{}
	toPool := map[string]*managedKubernetesEnginePool{}

	kvMap := func(p *managedKubernetesEnginePool) map[string]string {
		m := map[string]string{}
		// Treat both null and empty Set as empty map for comparison
		if !p.Kv.IsNull() && !p.Kv.IsUnknown() {
			for _, kvElement := range p.Kv.Elements() {
				if kvObj, ok := kvElement.(types.Object); ok {
					kvAttrs := kvObj.Attributes()
					k := kvAttrs["name"].(types.String).ValueString()
					v := kvAttrs["value"].(types.String).ValueString()
					if k != "" || v != "" {
						m[k] = v
					}
				}
			}
		}
		return m
	}

	taintMap := func(p *managedKubernetesEnginePool) map[string]interface{} {
		m := map[string]interface{}{}
		if !p.Taints.IsNull() && !p.Taints.IsUnknown() {
			for _, taintElement := range p.Taints.Elements() {
				if taintObj, ok := taintElement.(types.Object); ok {
					taintAttrs := taintObj.Attributes()
					k := taintAttrs["key"].(types.String).ValueString()
					v := taintAttrs["value"].(types.String).ValueString()
					effect := taintAttrs["effect"].(types.String).ValueString()
					if k != "" || v != "" || effect != "" {
						m[k] = map[string]string{
							"value":  v,
							"effect": effect,
						}
					}
				}
			}
		}
		return m
	}
	for _, pool := range from.Pools {
		if pool == nil {
			continue
		}
		fromPool[pool.WorkerPoolID.ValueString()] = pool
	}
	for _, pool := range to.Pools {
		if pool == nil {
			continue
		}
		toPool[pool.WorkerPoolID.ValueString()] = pool
	}
	if len(fromPool) != len(toPool) {
		return true
	}
	for name, f := range fromPool {
		// A pool the plan does not name is being removed. Changing a pool's name
		// is a delete plus a create, so the counts can still match; this lookup
		// is what catches it, and dereferencing the missing side used to panic.
		t, ok := toPool[name]
		if !ok {
			return true
		}

		// Skip KV comparison for system-generated labels (like nvidia.com/device-plugin.config)
		userDefinedKvMap := filterUserDefinedKV(kvMap(f))
		userDefinedTvMap := filterUserDefinedKV(kvMap(t))

		if f.ScaleMin != t.ScaleMin ||
			f.ScaleMax != t.ScaleMax ||
			f.WorkerBase != t.WorkerBase ||
			f.IsEnableAutoRepair != t.IsEnableAutoRepair ||
			!f.PoolTags.Equal(t.PoolTags) ||
			f.MaxClient != t.MaxClient ||
			f.GpuSharingClient.ValueString() != t.GpuSharingClient.ValueString() ||
			!reflect.DeepEqual(userDefinedKvMap, userDefinedTvMap) ||
			!reflect.DeepEqual(taintMap(f), taintMap(t)) {
			return true
		}
	}
	return false
}

// InternalRead
func (r *resourceManagedKubernetesEngine) InternalRead(ctx context.Context, id string, state *managedKubernetesEngine) (*managedKubernetesEngineReadResponse, error) {
	vpcId := state.VpcId.ValueString()
	tflog.Info(ctx, "Reading state of cluster ID "+id+", VPC ID "+vpcId)
	platform, err := r.tenancyClient.GetVpcPlatform(ctx, vpcId)
	if err != nil {
		return nil, err
	}
	platform = strings.ToLower(platform)
	v1Path := commons.ApiPath.ManagedFKEGet(vpcId, platform, id)
	v2Path := commons.ApiPath.ManagedFKEGetV2(vpcId, platform, id)
	primaryPath, fallbackPath := v1Path, v2Path
	if requiresV2API(platform, state.K8SVersion.ValueString()) {
		primaryPath, fallbackPath = v2Path, v1Path
	}
	a, err := r.mfkeClient.sendGetV2Aware(primaryPath, fallbackPath, platform)
	if err != nil {
		return nil, err
	}

	// Cluster read response
	var d managedKubernetesEngineReadResponse
	err = json.Unmarshal(a, &d)
	if err != nil {
		return nil, err
	}
	if d.Error {
		return nil, fmt.Errorf("error: %v", d.Mess)
	}
	data := d.Data

	// auto_upgrade_expression and auto_upgrade_timezone and is_enable_auto_upgrade
	if data.Spec.AutoUpgrade != nil {
		autoUpgradeInfo := data.Spec.AutoUpgrade

		isEnabled := len(autoUpgradeInfo.TimeUpgrade) > 0
		state.IsEnableAutoUpgrade = types.BoolValue(isEnabled)
		state.AutoUpgradeTimezone = types.StringValue(autoUpgradeInfo.TimeZone)

		if isEnabled {
			listVal, diags := types.ListValueFrom(ctx, types.StringType, autoUpgradeInfo.TimeUpgrade)
			if diags.HasError() {
				return nil, fmt.Errorf("error creating auto_upgrade_expression list for state: %v", diags)
			}
			state.AutoUpgradeExpression = listVal
		} else {
			state.AutoUpgradeExpression = types.ListNull(types.StringType)
		}
	} else {
		state.IsEnableAutoUpgrade = types.BoolValue(false)
		state.AutoUpgradeTimezone = types.StringNull()
		state.AutoUpgradeExpression = types.ListNull(types.StringType)
	}

	// tags
	state.Tags = tagSpecsToList(data.Tags)

	// id
	state.Id = types.StringValue(data.Metadata.Name)

	// cluster_name
	state.ClusterName = types.StringValue(getClusterName(data.Metadata.Name))

	// vpc_id
	state.VpcId = types.StringValue(vpcId)

	// k8s_version
	state.K8SVersion = types.StringValue(data.Spec.Kubernetes.Version)

	// pod_network, pod_prefix
	podNetwork := strings.Split(data.Spec.Networking.Pods, "/")
	state.PodNetwork = types.StringValue(podNetwork[0])
	state.PodPrefix = types.StringValue(podNetwork[1])

	// service_network, service_prefix
	serviceNetwork := strings.Split(data.Spec.Networking.Services, "/")
	state.ServiceNetwork = types.StringValue(serviceNetwork[0])
	state.ServicePrefix = types.StringValue(serviceNetwork[1])

	// k8s_max_pod
	state.K8SMaxPod = types.Int64Value(int64(data.Spec.Kubernetes.Kubelet.MaxPods))

	// network_overlay
	state.NetworkOverlay = types.StringValue(data.Spec.Networking.ProviderConfig.Ipip)

	// network_type
	state.NetworkType = types.StringValue(data.Spec.Networking.Type)

	// purpose
	if strings.Contains(data.Spec.SeedSelector.MatchLabels.GardenerCloudPurpose, "public") {
		state.Purpose = types.StringValue("public")
	} else if strings.Contains(data.Spec.SeedSelector.MatchLabels.GardenerCloudPurpose, "firewall") {
		state.Purpose = types.StringValue("firewall")
	} else {
		state.Purpose = types.StringValue("private")
	}

	// internal_subnet_lb
	// OSP reports it as a subnet ID under internalNetworksLB; VMW reports it as a CIDR
	// under networks.lbv2Subnet.
	if strings.ToLower(platform) == "osp" {
		internalSubnetLb := ""
		if lb := data.Spec.Provider.InfrastructureConfig.InternalNetworksLB; lb != nil {
			internalSubnetLb = lb.Id
		}
		state.InternalSubnetLb = types.StringValue(internalSubnetLb)
	} else {
		state.InternalSubnetLb = types.StringValue(data.Spec.Provider.InfrastructureConfig.Networks.Lbv2Subnet)
	}

	// additional_network_ids (OSP): the extra networks of the cluster network list
	if strings.ToLower(platform) == "osp" {
		state.AdditionalNetworkIds = stringsToSet(additionalNetworkIds(data.Spec.Provider.InfrastructureConfig.AdditionalNetworks))
	} else {
		state.AdditionalNetworkIds = stringsToSet(nil)
	}

	// network_id of Cluster
	if strings.ToLower(platform) == "osp" && data.Spec.Provider.InfrastructureConfig.Networks.Id != "" {
		// The cluster network is the infrastructure network; a worker may sit
		// on another network of the cluster network list.
		clusterNetworkID, _, err := getNetworkByIdOrName(ctx, r.subnetClient, vpcId, "", data.Spec.Provider.InfrastructureConfig.Networks.Id)
		if err == nil {
			state.NetworkID = types.StringValue(clusterNetworkID)
		} else {
			tflog.Warn(ctx, fmt.Sprintf("DEBUG: Error getting cluster network info: %v", err))
		}
	} else if len(data.Spec.Provider.Workers) > 0 {
		// Use the first worker to determine cluster network info
		clusterNetworkID, _, err := getNetworkInfoByPlatform(ctx, r.subnetClient, vpcId, platform, data.Spec.Provider.Workers[0], &data)
		if err == nil {
			state.NetworkID = types.StringValue(clusterNetworkID)
			tflog.Info(ctx, fmt.Sprintf("DEBUG: Set cluster NetworkID to: '%s'", clusterNetworkID))
		} else {
			tflog.Warn(ctx, fmt.Sprintf("DEBUG: Error getting cluster network info: %v", err))
		}
	}

	// cluster_autoscaler
	state.ClusterAutoscaler, _ = internalReadClusterAutoscaler(data.Spec.Kubernetes.ClusterAutoscaler)

	// cluster_endpoint_access
	state.ClusterEndpointAccess, _ = internalReadClusterEndpointAccess(data)

	// edge_gateway_id
	// if data.Spec.Provider.InfrastructureConfig.Networks.Id != "" {
	// state.EdgeGatewayId = types.StringValue(data.Spec.Provider.InfrastructureConfig.Networks.Id)
	// } else {
	// state.EdgeGatewayId = types.StringNull()
	// }
	// edge_gateway_name and edge_gateway_id
	gatewayRef := data.Spec.Provider.InfrastructureConfig.Networks.GatewayRef
	if gatewayRef.Id != "" {
		state.EdgeGatewayId = types.StringValue(gatewayRef.Id)
		state.EdgeGatewayName = types.StringValue(gatewayRef.Name)
	} else {
		state.EdgeGatewayName = types.StringNull()
		state.EdgeGatewayId = types.StringNull()
	}

	// is_running reflects the desired hibernation state (spec.hibernation),
	// not transient control-plane health: a cluster still provisioning (or
	// whose first status condition just isn't a True/False health check,
	// as seen on v2/OSP responses) is not "hibernated", so treat a missing
	// or disabled hibernation spec as running.
	isRunning := true
	if data.Spec.Hibernate != nil {
		isRunning = !data.Spec.Hibernate.Enabled
	}
	state.IsRunning = types.BoolValue(isRunning)

	// hibernation_schedules
	if data.Spec.Hibernate != nil && data.Spec.Hibernate.Schedules != nil {
		var schedulesFromAPI []HibernationSchedule

		for _, apiSchedule := range data.Spec.Hibernate.Schedules {
			schedulesFromAPI = append(schedulesFromAPI, HibernationSchedule{
				Start:    types.StringValue(apiSchedule.Start),
				End:      types.StringValue(apiSchedule.End),
				Location: types.StringValue(apiSchedule.Location),
			})
		}

		hibernationScheduleObjectType := types.ObjectType{
			AttrTypes: map[string]attr.Type{
				"start":    types.StringType,
				"end":      types.StringType,
				"location": types.StringType,
			},
		}

		state.HibernationSchedules, _ = types.ListValueFrom(ctx, hibernationScheduleObjectType, schedulesFromAPI)
	} else {
		state.HibernationSchedules = types.ListNull(types.ObjectType{
			AttrTypes: map[string]attr.Type{
				"start":    types.StringType,
				"end":      types.StringType,
				"location": types.StringType,
			},
		})
	}

	// pools
	apiPools := make([]*managedKubernetesEnginePool, 0)

	for _, worker := range data.Spec.Provider.Workers {
		flavorPoolKey := "fptcloud.com/flavor_pool_" + worker.Name
		flavorId, ok := data.Metadata.Labels[flavorPoolKey]
		if !ok {
			return nil, errors.New("missing flavor ID on label " + flavorPoolKey)
		}
		autoRepair := worker.AutoRepair()
		networkId, networkName, e := getNetworkInfoByPlatform(ctx, r.subnetClient, vpcId, platform, worker, &data)
		if e != nil {
			return nil, e
		}

		item := &managedKubernetesEnginePool{
			// name
			WorkerPoolID: types.StringValue(worker.Name),
			// storage_profile
			StorageProfile: types.StringValue(worker.Volume.Type),
			// worker_type
			WorkerType: types.StringValue(flavorId),
			// worker_disk_size
			WorkerDiskSize: types.Int64Value(int64(parseNumber(worker.Volume.Size))),
			// scale_min
			ScaleMin: types.Int64Value(int64(worker.Minimum)),
			// scale_max
			ScaleMax: types.Int64Value(int64(worker.Maximum)),
			// network_id
			NetworkID: types.StringValue(networkId),
			// network_name
			NetworkName: types.StringValue(networkName),
			// is_enable_auto_repair
			IsEnableAutoRepair: types.BoolValue(autoRepair),
			// container_runtime
			ContainerRuntime: types.StringValue(worker.Cri.Name),
			// tags — the pool's own tags, with the inherited cluster ones removed
			PoolTags: poolOwnTags(worker.Tags, data.Tags, declaredPoolTags(state, worker.Name)),
			// vgpu_id
			VGpuID: types.StringValue(worker.ProviderConfig.VGpuID),
			// driver_installation_type
			DriverInstallationType: types.StringValue(worker.Machine.Image.DriverInstallationType),
			// gpu_driver_version
			GpuDriverVersion: types.StringValue(worker.Machine.Image.GpuDriverVersion),
			// worker_base
			WorkerBase: types.BoolValue(worker.IsWorkerBase()),
		}

		// max_client and gpu_sharing_client
		if worker.ProviderConfig.VGpuID != "" {
			// Read MaxClient from addons configuration
			maxClientFromAPI := r.MaxClientFromAddons(&data.Spec, worker.Name)
			item.MaxClient = types.Int64Value(maxClientFromAPI)

			// Read GpuSharingClient from addons configuration
			gpuSharingClientFromAPI := r.GpuSharingClientFromAddons(&data.Spec, worker.Name)
			item.GpuSharingClient = types.StringValue(gpuSharingClientFromAPI)
		} else {
			// Non-GPU pools: set default values
			item.MaxClient = types.Int64Value(0)
			item.GpuSharingClient = types.StringValue("")
		}

		// kv
		labelMap := make(map[string]string)
		if len(worker.Labels) > 0 {
			// Convert labels to map for filtering
			for _, l := range worker.Labels {
				switch m := l.(type) {
				case map[string]interface{}:
					for k, v := range m {
						vs := fmt.Sprint(v)
						labelMap[k] = vs
					}
				case map[string]string:
					for k, v := range m {
						labelMap[k] = v
					}
				}
			}
		}

		// Filter out system-generated labels
		userDefinedLabels := filterUserDefinedKV(labelMap)

		// kv is a Set, so element order carries no meaning to Terraform -
		// no need to preserve/derive an order when rebuilding it from the
		// API's label map.
		kvElements := make([]attr.Value, 0, len(userDefinedLabels))
		for k, v := range userDefinedLabels {
			kvElements = append(kvElements, types.ObjectValueMust(
				map[string]attr.Type{
					"name":  types.StringType,
					"value": types.StringType,
				},
				map[string]attr.Value{
					"name":  types.StringValue(k),
					"value": types.StringValue(v),
				},
			))
		}
		item.Kv = types.SetValueMust(
			types.ObjectType{
				AttrTypes: map[string]attr.Type{
					"name":  types.StringType,
					"value": types.StringType,
				},
			},
			kvElements,
		)

		// taints
		taintElements := make([]attr.Value, 0)
		if len(worker.Taints) > 0 {
			for _, t := range worker.Taints {
				switch taintData := t.(type) {
				case map[string]interface{}:
					for key, taintValue := range taintData {
						if taintMap, ok := taintValue.(map[string]interface{}); ok {
							value := ""
							effect := ""
							if v, exists := taintMap["value"]; exists {
								value = fmt.Sprint(v)
							}
							if e, exists := taintMap["effect"]; exists {
								effect = fmt.Sprint(e)
							}
							taintElements = append(taintElements, types.ObjectValueMust(
								map[string]attr.Type{
									"key":    types.StringType,
									"value":  types.StringType,
									"effect": types.StringType,
								},
								map[string]attr.Value{
									"key":    types.StringValue(key),
									"value":  types.StringValue(value),
									"effect": types.StringValue(effect),
								},
							))
						}
					}
				}
			}
		}

		// Always create a set, even if empty
		item.Taints = types.SetValueMust(
			types.ObjectType{
				AttrTypes: map[string]attr.Type{
					"key":    types.StringType,
					"value":  types.StringType,
					"effect": types.StringType,
				},
			},
			taintElements,
		)

		apiPools = append(apiPools, item)
	}

	state.Pools = apiPools

	return &d, nil
}

// getEdgeGateway
func (r *resourceManagedKubernetesEngine) GetEdgeGateway(_ context.Context, edgeId string, vpcId string) (*fptcloud_edge_gateway.EdgeGatewayData, *diag2.ErrorDiagnostic) {
	path := commons.ApiPath.EdgeGatewayList(vpcId)
	res, err := r.client.SendGetRequest(path)
	if err != nil {
		d := diag2.NewErrorDiagnostic(errorCallingApi(path), err.Error())
		return nil, &d
	}
	var resp fptcloud_edge_gateway.EdgeGatewayResponse
	if err = json.Unmarshal(res, &resp); err != nil {
		diag := diag2.NewErrorDiagnostic(errorCallingApi(path), err.Error())
		return nil, &diag
	}
	for _, item := range resp.Data {
		if item.EdgeGatewayId == edgeId {
			return &item, nil
		}
	}
	diag := diag2.NewErrorDiagnostic("No such Edge Gateway in this VPC", fmt.Sprintf("No edge gateway with ID %s was found in VPC %s", edgeId, vpcId))
	return nil, &diag
}

// getClusterName
func getClusterName(name string) string {
	var indices []int
	for i, c := range name {
		if c == '-' {
			indices = append(indices, i)
		}
	}
	if len(indices) == 0 {
		return name
	}
	last := indices[len(indices)-1]
	clusterName := string([]rune(name)[:last])
	return clusterName
}

// parseNumber
func parseNumber(s string) int {
	out := ""
	for _, c := range s {
		if unicode.IsDigit(c) {
			out += string(c)
		}
	}
	if out == "" {
		out = "0"
	}
	f, _ := strconv.Atoi(out)
	return f
}

// errorCallingApi
func errorCallingApi(s string) string {
	return fmt.Sprintf("Error calling path: %s", s)
}

// listToTagIds converts a types.List of tag IDs into the string slice the API
// expects. It always returns a non-nil slice so an emptied-out list serialises
// as [] rather than null, which the API reads as "clear all tags".
func listToTagIds(tagsList types.Set) []string {
	tags := []string{}
	if tagsList.IsNull() || tagsList.IsUnknown() {
		return tags
	}

	for _, element := range tagsList.Elements() {
		if stringVal, ok := element.(types.String); ok {
			if v := strings.TrimSpace(stringVal.ValueString()); v != "" {
				tags = append(tags, v)
			}
		}
	}

	return tags
}

// Cluster tags propagate down to every worker pool: the API stores a pool's
// tags as cluster ∪ pool, both on create and on configure-worker, and removing
// a tag from the cluster removes it from the pools too. The propagation is one
// way — a pool tag never reaches the cluster.
//
// A pool's `tags` therefore holds the EFFECTIVE set, inherited tags included,
// which is exactly what the API reports back. Modelling it as "extra tags only"
// and subtracting the cluster's tags on read cannot work: the subtraction has
// to know what the user declared, but on refresh and update the provider reads
// into prior state, which is itself the result of the previous subtraction. The
// value never settles, and Terraform rejects a post-apply value that differs
// from the plan.
//
// The practical consequence is that a cluster tag must also be listed in every
// pool's `tags`, since propagation puts it there. mergeClusterAndPoolTagIds
// still unions the two when writing, so the API call stays correct either way —
// but leaving it out of the pool makes plan and state disagree as soon as the
// API propagates it down.

// poolOwnTags strips the tags a pool inherited from the cluster, leaving the
// ones set on the pool itself — which is what `tags` in a pools block means.
//
// poolTags and clusterTags both come from the same API response, so this never
// feeds on its own previous output: subtracting twice yields the same answer.
//
// declared is what the configuration asked for on this pool. A tag listed there
// is kept even when the cluster carries it too, because the user spelled it
// out: dropping it would make the value after apply differ from the plan, which
// Terraform rejects. The effective set on the pool is identical either way,
// since the cluster propagates that tag down regardless.
func poolOwnTags(poolTags []TagSpec, clusterTags []TagSpec, declared types.Set) types.Set {
	inherited := make(map[string]struct{}, len(clusterTags))
	for _, tag := range clusterTags {
		inherited[tag.Id] = struct{}{}
	}

	for _, id := range listToTagIds(declared) {
		delete(inherited, id)
	}

	own := make([]string, 0, len(poolTags))
	for _, tag := range poolTags {
		if _, ok := inherited[tag.Id]; ok {
			continue
		}
		own = append(own, tag.Id)
	}

	// pool_tags is Optional but not Computed, so null and [] are distinct
	// values Terraform compares against the plan. A pool that declared nothing
	// must read back as null, not as an empty set.
	if len(own) == 0 && declared.IsNull() {
		return types.SetNull(types.StringType)
	}

	return tagIdsToList(own)
}

// declaredPoolTags returns the tags the caller's model already holds for the
// named pool — the plan on create and update, prior state on a refresh — or a
// null set when that pool is not there yet, as on import.
func declaredPoolTags(state *managedKubernetesEngine, poolName string) types.Set {
	if state == nil {
		return types.SetNull(types.StringType)
	}

	for _, pool := range state.Pools {
		if pool != nil && pool.WorkerPoolID.ValueString() == poolName {
			return pool.PoolTags
		}
	}

	return types.SetNull(types.StringType)
}

// mergeClusterAndPoolTagIds builds the combined set the API expects for a pool,
// keeping the cluster's tags first and dropping duplicates.
func mergeClusterAndPoolTagIds(clusterTags types.Set, poolTags types.Set) []string {
	merged := listToTagIds(clusterTags)
	seen := make(map[string]struct{}, len(merged))
	for _, id := range merged {
		seen[id] = struct{}{}
	}

	for _, id := range listToTagIds(poolTags) {
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		merged = append(merged, id)
	}

	return merged
}

// tagSpecsToList converts the tag objects the API returns into a types.Set of
// their IDs, which is what Terraform tracks.
func tagSpecsToList(tags []TagSpec) types.Set {
	ids := make([]string, 0, len(tags))
	for _, tag := range tags {
		ids = append(ids, tag.Id)
	}

	return tagIdsToList(ids)
}

// tagIdsToList converts tag IDs read back from the API into a types.Set.
func tagIdsToList(tags []string) types.Set {
	elements := []attr.Value{}
	for _, tag := range tags {
		if strings.TrimSpace(tag) != "" {
			elements = append(elements, types.StringValue(strings.TrimSpace(tag)))
		}
	}

	return types.SetValueMust(types.StringType, elements)
}

func (w *managedKubernetesEngineDataWorker) AutoRepair() bool {
	autoRepair := false
	if label, ok := w.Annotations["worker.fptcloud.com/node-auto-repair"]; ok {
		autoRepair = label == "true"
	}

	return autoRepair
}

// MaxClient reads the maxClient value from the addons configuration
// The maxClient is stored in spec.addons.gpuOperator.timeSliceConfig.maxClient
// Format: ["pool-name:value"] e.g. ["gpu-test:2"]
func (r *resourceManagedKubernetesEngine) MaxClientFromAddons(spec *managedKubernetesEngineDataSpec, poolName string) int64 {
	if spec.Addons == nil || spec.Addons.GpuOperator == nil || spec.Addons.GpuOperator.TimeSliceConfig == nil {
		return 0
	}

	for _, maxClientStr := range spec.Addons.GpuOperator.TimeSliceConfig.MaxClient {
		// Parse format "pool-name:value" e.g. "gpu-test:2"
		if strings.HasPrefix(maxClientStr, poolName+":") {
			parts := strings.Split(maxClientStr, ":")
			if len(parts) == 2 {
				if value, err := strconv.ParseInt(parts[1], 10, 64); err == nil {
					return value
				}
			}
		}
	}
	return 0
}

func (r *resourceManagedKubernetesEngine) GpuSharingClientFromAddons(spec *managedKubernetesEngineDataSpec, poolName string) string {
	if spec.Addons == nil || spec.Addons.GpuOperator == nil || spec.Addons.GpuOperator.TimeSliceConfig == nil {
		return ""
	}

	// Check if this pool has TimeSliceConfig (maxClient configuration)
	for _, maxClientStr := range spec.Addons.GpuOperator.TimeSliceConfig.MaxClient {
		if strings.HasPrefix(maxClientStr, poolName+":") {
			// If pool has TimeSliceConfig, it means gpu_sharing_client = "timeSlicing"
			return "timeSlicing"
		}
	}

	// If no TimeSliceConfig found for this pool, gpu_sharing_client = "" (empty)
	return ""
}

func (w *managedKubernetesEngineDataWorker) IsWorkerBase() bool {
	return w.SystemComponents.Allow
}

// upgradeVersion
func (r *resourceManagedKubernetesEngine) upgradeVersion(ctx context.Context, from *managedKubernetesEngine, to *managedKubernetesEngine) *diag2.ErrorDiagnostic {
	vpcId := from.VpcId.ValueString()
	clusterId := from.Id.ValueString()
	targetVersion := to.K8SVersion.ValueString()
	platform, err := r.tenancyClient.GetVpcPlatform(ctx, vpcId)
	if err != nil {
		d := diag2.NewErrorDiagnostic(platformVpcErrorPrefix+vpcId, err.Error())
		return &d
	}
	platform = strings.ToLower(platform)
	if platform == "osp" {
		// While another operation runs, the API holds the upgrade request back
		// for longer than the gateway waits: the call fails with a 504, yet the
		// upgrade starts later.
		if d := r.waitForReconcile(ctx, from, false); d != nil {
			return d
		}
	}
	v1Path := commons.ApiPath.ManagedFKEUpgradeVersion(vpcId, platform, clusterId, targetVersion)
	v2Path := commons.ApiPath.ManagedFKEUpgradeVersionV2(vpcId, platform, clusterId, targetVersion)
	path, fallbackPath := v1Path, v2Path
	if requiresV2API(platform, from.K8SVersion.ValueString()) {
		path, fallbackPath = v2Path, v1Path
	}
	body, err := r.mfkeClient.sendPatchV2Aware(ctx, path, fallbackPath, platform, struct{}{})
	if err != nil {
		d := diag2.NewErrorDiagnostic(
			fmt.Sprintf("Error upgrading version to %s", to.K8SVersion.ValueString()),
			err.Error(),
		)
		return &d
	}
	if diagErr2 := r.CheckForError(body); diagErr2 != nil {
		return diagErr2
	}
	return nil
}

func (r *resourceManagedKubernetesEngine) updateIsRunning(ctx context.Context, to *managedKubernetesEngine, from *managedKubernetesEngine) *diag2.ErrorDiagnostic {
	vpcId := from.VpcId.ValueString()
	platform, err := r.tenancyClient.GetVpcPlatform(ctx, vpcId)
	if err != nil {
		d := diag2.NewErrorDiagnostic(platformVpcErrorPrefix+vpcId, err.Error())
		return &d
	}

	platform = strings.ToLower(platform)
	isWakeup := to.IsRunning.ValueBool()
	v1Path := commons.ApiPath.ManagedFKEHibernate(vpcId, platform, from.Id.ValueString(), isWakeup)
	v2Path := commons.ApiPath.ManagedFKEHibernateV2(vpcId, platform, from.Id.ValueString(), isWakeup)
	path, fallbackPath := v1Path, v2Path
	if requiresV2API(platform, from.K8SVersion.ValueString()) {
		path, fallbackPath = v2Path, v1Path
	}

	resp, err := r.mfkeClient.sendPatchV2Aware(ctx, path, fallbackPath, platform, nil)
	if err != nil {
		d := diag2.NewErrorDiagnostic(errorCallingApi(path), err.Error())
		return &d
	}
	if diagErr := r.CheckForError(resp); diagErr != nil {
		return diagErr
	}
	return nil
}

// updateClusterTags replaces the cluster's tag set with the one in the plan.
// The endpoint takes the full set on every call, so an empty list clears all
// tags. Unlike the other cluster endpoints this one has no v2 variant.
func (r *resourceManagedKubernetesEngine) updateClusterTags(ctx context.Context, to *managedKubernetesEngine, from *managedKubernetesEngine) *diag2.ErrorDiagnostic {
	vpcId := from.VpcId.ValueString()
	clusterId := from.Id.ValueString()
	platform, err := r.tenancyClient.GetVpcPlatform(ctx, vpcId)
	if err != nil {
		d := diag2.NewErrorDiagnostic(platformVpcErrorPrefix+vpcId, err.Error())
		return &d
	}

	platform = strings.ToLower(platform)
	path := commons.ApiPath.ManagedFKETags(vpcId, platform, clusterId)

	body := managedKubernetesEngineTagsRequest{Tags: listToTagIds(to.Tags)}

	resp, err := r.mfkeClient.sendPatch(ctx, path, platform, body)
	if err != nil {
		d := diag2.NewErrorDiagnostic(errorCallingApi(path), err.Error())
		return &d
	}
	if diagErr := r.CheckForError(resp); diagErr != nil {
		return diagErr
	}

	return nil
}

func (r *resourceManagedKubernetesEngine) updateAutoUpgradeVersion(ctx context.Context, to *managedKubernetesEngine, from *managedKubernetesEngine) *diag2.ErrorDiagnostic {
	vpcId := from.VpcId.ValueString()
	clusterId := from.Id.ValueString()
	platform, err := r.tenancyClient.GetVpcPlatform(ctx, vpcId)
	if err != nil {
		d := diag2.NewErrorDiagnostic(platformVpcErrorPrefix+vpcId, err.Error())
		return &d
	}

	platform = strings.ToLower(platform)
	v1Path := commons.ApiPath.ManagedFKEAutoUpgradeVersion(vpcId, platform, clusterId)
	v2Path := commons.ApiPath.ManagedFKEAutoUpgradeVersionV2(vpcId, platform, clusterId)
	path, fallbackPath := v1Path, v2Path
	if requiresV2API(platform, from.K8SVersion.ValueString()) {
		path, fallbackPath = v2Path, v1Path
	}

	exprs := []string{}
	if !to.AutoUpgradeExpression.IsNull() && !to.AutoUpgradeExpression.IsUnknown() {
		for _, e := range to.AutoUpgradeExpression.Elements() {
			if str, ok := e.(types.String); ok && !str.IsNull() && !str.IsUnknown() {
				exprs = append(exprs, str.ValueString())
			}
		}
	}

	body := map[string]interface{}{
		"is_enable_auto_upgrade":  to.IsEnableAutoUpgrade.ValueBool(),
		"auto_upgrade_expression": exprs,
		"auto_upgrade_timezone":   to.AutoUpgradeTimezone.ValueString(),
	}

	resp, err := r.mfkeClient.sendPatchV2Aware(ctx, path, fallbackPath, platform, body)
	if err != nil {
		d := diag2.NewErrorDiagnostic(errorCallingApi(path), err.Error())
		return &d
	}
	if diagErr := r.CheckForError(resp); diagErr != nil {
		return diagErr
	}
	return nil
}

func (r *resourceManagedKubernetesEngine) updateHibernationSchedules(ctx context.Context, plan *managedKubernetesEngine, state *managedKubernetesEngine) *diag2.ErrorDiagnostic {
	vpcId := state.VpcId.ValueString()

	var hibernationSchedulesFromPlan []HibernationSchedule
	diags := plan.HibernationSchedules.ElementsAs(ctx, &hibernationSchedulesFromPlan, false)
	if diags.HasError() {
		d := diag2.NewErrorDiagnostic("Parsing hibernation schedules failed", diags.Errors()[0].Summary())
		return &d
	}

	var schedulesForJson []HibernationScheduleJson
	for _, scheduleData := range hibernationSchedulesFromPlan {
		if scheduleData.Start.IsNull() || scheduleData.End.IsNull() || scheduleData.Location.IsNull() {
			tflog.Warn(ctx, "Skipping one hibernation schedule because it has null values.")
			continue
		}
		schedulesForJson = append(schedulesForJson, HibernationScheduleJson{
			Start:    scheduleData.Start.ValueString(),
			End:      scheduleData.End.ValueString(),
			Location: scheduleData.Location.ValueString(),
		})
	}

	requestBody := HibernationSchedulesRequest{Schedules: schedulesForJson}
	if len(requestBody.Schedules) == 0 {
		requestBody.Schedules = []HibernationScheduleJson{}
	}

	platform, err := r.tenancyClient.GetVpcPlatform(ctx, vpcId)
	if err != nil {
		d := diag2.NewErrorDiagnostic("Error getting platform for VPC "+vpcId, err.Error())
		return &d
	}

	platform = strings.ToLower(platform)
	v1Path := commons.ApiPath.ManagedFKEHibernationSchedules(vpcId, platform, state.Id.ValueString())
	v2Path := commons.ApiPath.ManagedFKEHibernationSchedulesV2(vpcId, platform, state.Id.ValueString())
	path, fallbackPath := v1Path, v2Path
	if requiresV2API(platform, state.K8SVersion.ValueString()) {
		path, fallbackPath = v2Path, v1Path
	}
	resp, err := r.mfkeClient.sendPatchV2Aware(ctx, path, fallbackPath, platform, requestBody)
	if err != nil {
		d := diag2.NewErrorDiagnostic(errorCallingApi(path), err.Error())
		return &d
	}

	if diagErr := r.CheckForError(resp); diagErr != nil {
		return diagErr
	}

	tflog.Info(ctx, "Successfully updated hibernation schedules.")
	return nil
}

func (r *resourceManagedKubernetesEngine) updateClusterEndpointCIDR(ctx context.Context, plan *managedKubernetesEngine, state *managedKubernetesEngine,
) *diag2.ErrorDiagnostic {
	vpcId := state.VpcId.ValueString()
	platform, err := r.tenancyClient.GetVpcPlatform(ctx, vpcId)
	if err != nil {
		d := diag2.NewErrorDiagnostic("Error getting platform", err.Error())
		return &d
	}
	platform = strings.ToLower(platform)
	v1Path := commons.ApiPath.ManagedFKEUpdateEndpointCIDR(vpcId, platform, state.Id.ValueString())
	v2Path := commons.ApiPath.ManagedFKEUpdateEndpointCIDRV2(vpcId, platform, state.Id.ValueString())
	path, fallbackPath := v1Path, v2Path
	if requiresV2API(platform, state.K8SVersion.ValueString()) {
		path, fallbackPath = v2Path, v1Path
	}

	// Lấy type từ state
	endpointAccess := state.ClusterEndpointAccess.Attributes()
	endpointType := endpointAccess["type"].(types.String).ValueString()

	// Convert allow_cidr (types.List -> []string)
	allowCidrsList := plan.ClusterEndpointAccess.Attributes()["allow_cidr"].(types.List)
	var allowCidrs []string
	for _, e := range allowCidrsList.Elements() {
		if s, ok := e.(types.String); ok && !s.IsNull() {
			allowCidrs = append(allowCidrs, s.ValueString())
		}
	}

	requestBody := map[string]interface{}{
		"type":      endpointType, // lấy từ state
		"allowCidr": allowCidrs,   // đúng key name theo API
	}

	resp, err := r.mfkeClient.sendPatchV2Aware(ctx, path, fallbackPath, platform, requestBody)
	if err != nil {
		d := diag2.NewErrorDiagnostic(errorCallingApi(path), err.Error())
		return &d
	}

	tflog.Info(ctx, "Cluster endpoint CIDR API response: "+string(resp))
	tflog.Info(ctx, "Successfully updated cluster endpoint CIDR.")

	if diagErr := r.CheckForError(resp); diagErr != nil {
		return diagErr
	}

	return nil
}

func (r *resourceManagedKubernetesEngine) updateClusterAutoscaler(ctx context.Context, plan *managedKubernetesEngine, state *managedKubernetesEngine) *diag2.ErrorDiagnostic {
	vpcId := state.VpcId.ValueString()
	platform, err := r.tenancyClient.GetVpcPlatform(ctx, vpcId)
	if err != nil {
		d := diag2.NewErrorDiagnostic("Error getting platform", err.Error())
		return &d
	}
	platform = strings.ToLower(platform)
	v1Path := commons.ApiPath.ManagedFKEUpdateClusterAutoscaler(vpcId, platform, state.Id.ValueString())
	v2Path := commons.ApiPath.ManagedFKEUpdateClusterAutoscalerV2(vpcId, platform, state.Id.ValueString())
	path, fallbackPath := v1Path, v2Path
	if requiresV2API(platform, state.K8SVersion.ValueString()) {
		path, fallbackPath = v2Path, v1Path
	}

	// Get cluster autoscaler attributes from plan
	autoscalerAttrs := plan.ClusterAutoscaler.Attributes()

	requestBody := map[string]interface{}{
		"isEnableAutoScaling":           autoscalerAttrs["is_enable_auto_scaling"].(types.Bool).ValueBool(),
		"scaleDownDelayAfterAdd":        autoscalerAttrs["scale_down_delay_after_add"].(types.Int64).ValueInt64(),
		"scaleDownDelayAfterDelete":     autoscalerAttrs["scale_down_delay_after_delete"].(types.Int64).ValueInt64(),
		"scaleDownDelayAfterFailure":    autoscalerAttrs["scale_down_delay_after_failure"].(types.Int64).ValueInt64(),
		"scaleDownUnneededTime":         autoscalerAttrs["scale_down_unneeded_time"].(types.Int64).ValueInt64(),
		"scaleDownUtilizationThreshold": autoscalerAttrs["scale_down_utilization_threshold"].(types.Float64).ValueFloat64(),
		"scanInterval":                  autoscalerAttrs["scan_interval"].(types.Int64).ValueInt64(),
		"expander":                      strings.ToLower(autoscalerAttrs["expander"].(types.String).ValueString()),
	}

	resp, err := r.mfkeClient.sendPatchV2Aware(ctx, path, fallbackPath, platform, requestBody)
	if err != nil {
		d := diag2.NewErrorDiagnostic(errorCallingApi(path), err.Error())
		return &d
	}

	tflog.Info(ctx, "Cluster autoscaler API response: "+string(resp))

	// Check for API errors in response
	if diagErr := r.CheckForError(resp); diagErr != nil {
		return diagErr
	}

	tflog.Info(ctx, "Successfully updated cluster autoscaler.")

	return nil
}

func (r *resourceManagedKubernetesEngine) updateInternalSubnetLb(ctx context.Context, plan *managedKubernetesEngine, state *managedKubernetesEngine) *diag2.ErrorDiagnostic {
	vpcId := state.VpcId.ValueString()
	platform, err := r.tenancyClient.GetVpcPlatform(ctx, vpcId)
	if err != nil {
		d := diag2.NewErrorDiagnostic(platformVpcErrorPrefix+vpcId, err.Error())
		return &d
	}
	platform = strings.ToLower(platform)

	internalSubnetLb := plan.InternalSubnetLb.ValueString()
	if internalSubnetLb == "" {
		d := diag2.NewErrorDiagnostic(
			"internal_subnet_lb cannot be removed",
			"Detaching the internal subnet LB from an existing cluster is not supported; specify a subnet or destroy the cluster.",
		)
		return &d
	}

	// VMW takes the CIDR verbatim, OSP expects the full subnet descriptor
	var payload interface{} = internalSubnetLb
	if platform == "osp" {
		subnet, diagErr := r.findNetworkSubnetById(vpcId, internalSubnetLb)
		if diagErr != nil {
			return diagErr
		}
		payload = map[string]interface{}{
			"label4sending": subnet.Name,
			"label":         subnet.Description,
			"value":         subnet.ID,
			"cidr":          fmt.Sprintf("%s/%d", subnet.DefaultGateway, subnet.SubnetPrefixLength),
			"networkType":   subnet.NetworkType,
		}
	}

	// seedName is only known to the shoot itself, so read it back from the cluster
	cluster, err := r.InternalRead(ctx, state.Id.ValueString(), state)
	if err != nil {
		d := diag2.NewErrorDiagnostic("Error reading cluster state", err.Error())
		return &d
	}

	requestBody := map[string]interface{}{
		"internal_subnet_lb": payload,
		"seedName":           cluster.Data.Spec.SeedName,
	}

	v1Path := commons.ApiPath.ManagedFKEConfigInternalSubnetLb(vpcId, platform, state.Id.ValueString())
	v2Path := commons.ApiPath.ManagedFKEConfigInternalSubnetLbV2(vpcId, platform, state.Id.ValueString())
	path, fallbackPath := v1Path, v2Path
	if requiresV2API(platform, cluster.Data.Spec.Kubernetes.Version) {
		path, fallbackPath = v2Path, v1Path
	}
	resp, err := r.mfkeClient.sendPatchV2Aware(ctx, path, fallbackPath, platform, requestBody)
	if err != nil {
		d := diag2.NewErrorDiagnostic(errorCallingApi(path), err.Error())
		return &d
	}

	if diagErr := r.CheckForError(resp); diagErr != nil {
		return diagErr
	}

	tflog.Info(ctx, "Successfully updated internal subnet LB.")
	return nil
}

// findNetworkSubnetById resolves the subnet backing internal_subnet_lb. SubnetService is
// not used here because none of its endpoints report networkType or the prefix length,
// both of which config-internal-subnet-lb requires.
func (r *resourceManagedKubernetesEngine) findNetworkSubnetById(vpcId string, subnetId string) (*networkSubnet, *diag2.ErrorDiagnostic) {
	path := commons.ApiPath.Subnet(vpcId)
	res, err := r.client.SendGetRequest(path)
	if err != nil {
		d := diag2.NewErrorDiagnostic(errorCallingApi(path), err.Error())
		return nil, &d
	}

	var subnets networkSubnetListResponse
	if err = json.Unmarshal(res, &subnets); err != nil {
		d := diag2.NewErrorDiagnostic("Error unmarshalling subnets of VPC "+vpcId, err.Error())
		return nil, &d
	}

	for _, s := range subnets.Data {
		if s.ID == subnetId {
			return &s, nil
		}
	}

	d := diag2.NewErrorDiagnostic(
		"Subnet not found for internal_subnet_lb",
		fmt.Sprintf("No subnet with ID %s exists in VPC %s", subnetId, vpcId),
	)
	return nil, &d
}

func (r *resourceManagedKubernetesEngine) updateWorkerPools(ctx context.Context, from *managedKubernetesEngine, to *managedKubernetesEngine) *diag2.ErrorDiagnostic {
	// Read current cluster state
	d, err := r.InternalRead(ctx, from.Id.ValueString(), from)
	if err != nil {
		di := diag2.NewErrorDiagnostic("Error reading cluster state", err.Error())
		return &di
	}

	vpcId := from.VpcId.ValueString()
	platform, err := r.tenancyClient.GetVpcPlatform(ctx, vpcId)
	if err != nil {
		d := diag2.NewErrorDiagnostic(platformVpcErrorPrefix+vpcId, err.Error())
		return &d
	}

	platform = strings.ToLower(platform)

	// Get cluster's network name for VMW platform
	clusterNetworkName := ""
	if strings.ToLower(platform) == "vmw" {
		// For VMW platform, try to get network name from subnet service
		subnets, err := r.subnetClient.ListSubnet(vpcId)
		if err == nil {
			for _, subnet := range *subnets {
				if subnet.NetworkID == from.NetworkID.ValueString() {
					clusterNetworkName = subnet.Name
					break
				}
			}
		}
	}

	// Prepare pools data
	pools := []*managedKubernetesEnginePoolJson{}
	for _, pool := range to.Pools {
		item := r.remapPools(pool, pool.WorkerPoolID.ValueString(), from.NetworkID.ValueString(), clusterNetworkName, to.Tags)
		pools = append(pools, item)
	}

	// Prepare request body
	body := managedKubernetesEngineEditWorker{
		K8sVersion:        to.K8SVersion.ValueString(),
		CurrentNetworking: d.Data.Spec.Networking.Nodes,
		Pools:             pools,
		TypeConfigure:     "configure",
	}

	// Call API to configure workers
	v1Path := commons.ApiPath.ManagedFKEConfigWorker(vpcId, platform, from.Id.ValueString())
	v2Path := commons.ApiPath.ManagedFKEConfigWorkerV2(vpcId, platform, from.Id.ValueString())
	path, fallbackPath := v1Path, v2Path
	if requiresV2API(platform, d.Data.Spec.Kubernetes.Version) {
		path, fallbackPath = v2Path, v1Path
	}
	res, err := r.mfkeClient.sendPatchV2Aware(ctx, path, fallbackPath, platform, body)
	if err != nil {
		d := diag2.NewErrorDiagnostic("Error configuring worker", err.Error())
		return &d
	}
	if e2 := r.CheckForError(res); e2 != nil {
		return e2
	}

	return nil
}

// isSystemGeneratedKey checks if a key is system-generated
func isSystemGeneratedKey(key string) bool {
	systemKeys := []string{
		"nvidia.com/device-plugin.config", // System auto-generates this for GPU pools
		// Add more system-generated keys here if needed
	}

	for _, systemKey := range systemKeys {
		if key == systemKey {
			return true
		}
	}
	return false
}

// System-generated keys like "nvidia.com/device-plugin.config" should be ignored
func filterUserDefinedKV(kvMap map[string]string) map[string]string {
	userDefined := make(map[string]string)

	for k, v := range kvMap {
		if !isSystemGeneratedKey(k) {
			userDefined[k] = v
		}
	}

	return userDefined
}

// sortKVByKey returns the kv entries as a slice sorted by name, for callers
// that need deterministic ordering (e.g. building the API request payload).
// kv itself is a Set in the schema, where element order carries no meaning
// to Terraform, so this is purely a determinism convenience, not something
// that affects plan/apply consistency.
func sortKVByKey(kvSet types.Set) []KV {
	if kvSet.IsNull() || kvSet.IsUnknown() {
		return nil
	}

	kvElements := kvSet.Elements()
	kvs := make([]KV, 0, len(kvElements))
	for _, kvElement := range kvElements {
		if kvObj, ok := kvElement.(types.Object); ok {
			kvAttrs := kvObj.Attributes()
			kvs = append(kvs, KV{
				Name:  kvAttrs["name"].(types.String),
				Value: kvAttrs["value"].(types.String),
			})
		}
	}

	sort.Slice(kvs, func(i, j int) bool {
		return kvs[i].Name.ValueString() < kvs[j].Name.ValueString()
	})

	return kvs
}

func internalReadClusterAutoscaler(ca managedKubernetesEngineDataClusterAutoscaler) (types.Object, diag2.Diagnostics) {
	var (
		scaleDownAdd, scaleDownDel, scaleDownFail int64
		scaleDownUnneeded, scanInterval           int64
	)

	if d, err := time.ParseDuration(ca.ScaleDownDelayAfterAdd); err == nil {
		scaleDownAdd = int64(d.Seconds())
	}
	if d, err := time.ParseDuration(ca.ScaleDownDelayAfterDelete); err == nil {
		scaleDownDel = int64(d.Seconds())
	}
	if d, err := time.ParseDuration(ca.ScaleDownDelayAfterFailure); err == nil {
		scaleDownFail = int64(d.Seconds())
	}
	if d, err := time.ParseDuration(ca.ScaleDownUnneededTime); err == nil {
		scaleDownUnneeded = int64(d.Seconds())
	}
	if d, err := time.ParseDuration(ca.ScanInterval); err == nil {
		scanInterval = int64(d.Seconds())
	}

	typesMap := map[string]attr.Type{
		"is_enable_auto_scaling":           types.BoolType,
		"scale_down_delay_after_add":       types.Int64Type,
		"scale_down_delay_after_delete":    types.Int64Type,
		"scale_down_delay_after_failure":   types.Int64Type,
		"scale_down_unneeded_time":         types.Int64Type,
		"scale_down_utilization_threshold": types.Float64Type,
		"scan_interval":                    types.Int64Type,
		"expander":                         types.StringType,
	}

	values := map[string]attr.Value{
		"is_enable_auto_scaling":           types.BoolValue(true),
		"scale_down_delay_after_add":       types.Int64Value(scaleDownAdd),
		"scale_down_delay_after_delete":    types.Int64Value(scaleDownDel),
		"scale_down_delay_after_failure":   types.Int64Value(scaleDownFail),
		"scale_down_unneeded_time":         types.Int64Value(scaleDownUnneeded),
		"scale_down_utilization_threshold": types.Float64Value(ca.ScaleDownUtilizationThreshold),
		"scan_interval":                    types.Int64Value(scanInterval),
		"expander":                         types.StringValue(ca.Expander),
	}

	return types.ObjectValue(typesMap, values)
}

func internalReadClusterEndpointAccess(data managedKubernetesEngineData) (types.Object, diag2.Diagnostics) {
	return clusterEndpointAccessFrom(data.Metadata.Labels, data.Spec.Extensions)
}

// clusterEndpointAccessFrom reads cluster_endpoint_access from the shoot labels
// and extensions. The cluster list endpoint returns both too, so the
// fptcloud_managed_kubernetes_engines_v1 data source shares it.
func clusterEndpointAccessFrom(labels map[string]string, extensions []ExtensionSpec) (types.Object, diag2.Diagnostics) {
	accessMap := map[string]attr.Value{
		"type": types.StringValue("public"),
		"allow_cidr": types.ListValueMust(types.StringType, []attr.Value{
			types.StringValue("0.0.0.0/0"),
		}),
	}

	// Determine cluster type from metadata labels
	if _, hasACL := labels["extensions.extensions.gardener.cloud/acl"]; hasACL {
		accessMap["type"] = types.StringValue("public")
	} else if _, hasPrivateNetwork := labels["extensions.extensions.gardener.cloud/private-network"]; hasPrivateNetwork {
		for _, extension := range extensions {
			if extension.Type == "private-network" && extension.ProviderConfig != nil {
				if privateCluster, exists := extension.ProviderConfig["privateCluster"].(bool); exists {
					if privateCluster {
						accessMap["type"] = types.StringValue("private")
					} else {
						accessMap["type"] = types.StringValue("mixed")
					}
				}
				break
			}
		}
	}

	// Parse extensions field to get CIDR configuration
	for _, extension := range extensions {
		if extension.ProviderConfig == nil {
			continue
		}

		var cidrValues []attr.Value

		// ACL type (public)
		if extension.Type == "acl" {
			if rule, ok := extension.ProviderConfig["rule"].(map[string]interface{}); ok {
				if cidrs, exists := rule["cidrs"].([]interface{}); exists {
					for _, cidr := range cidrs {
						if cidrStr, ok := cidr.(string); ok {
							cidrValues = append(cidrValues, types.StringValue(cidrStr))
						}
					}
				}
			}
		}

		// private-network type (private/mixed)
		if extension.Type == "private-network" {
			if allowCIDRs, exists := extension.ProviderConfig["allowCIDRs"].([]interface{}); exists {
				for _, cidr := range allowCIDRs {
					if cidrStr, ok := cidr.(string); ok {
						cidrValues = append(cidrValues, types.StringValue(cidrStr))
					}
				}
			}
		}

		// Update if found any CIDR values
		if len(cidrValues) > 0 {
			accessMap["allow_cidr"] = types.ListValueMust(types.StringType, cidrValues)
		}
	}

	return types.ObjectValue(
		map[string]attr.Type{
			"type":       types.StringType,
			"allow_cidr": types.ListType{ElemType: types.StringType},
		},
		accessMap,
	)
}

func (m *MfkeApiClient) checkServiceAccount(ctx context.Context, vpcId string, platform string) (bool, error) {
	path := commons.ApiPath.ManagedFKECheckEnableServiceAccount(vpcId, strings.ToLower(platform))

	maxRetries := 10
	var lastErr error

	for attempt := 1; attempt <= maxRetries; attempt++ {
		tflog.Info(ctx, fmt.Sprintf("Checking service account (attempt %d/%d): %s", attempt, maxRetries, path))

		_, err := m.sendGet(path, strings.ToUpper(platform))
		if err == nil {
			// No error means status code is 200, service account is enabled
			tflog.Info(ctx, "Service account check passed")
			return true, nil
		}

		// Check if it's an HTTPError to get status code
		var httpErr commons.HTTPError
		if errors.As(err, &httpErr) {
			// If status code is 200 (shouldn't happen, but just in case)
			if httpErr.Code == 200 {
				tflog.Info(ctx, "Service account check passed")
				return true, nil
			}
			// Non-200 status code
			lastErr = fmt.Errorf("service account check returned status code %d", httpErr.Code)
		} else {
			// Network or other error
			lastErr = err
		}

		if attempt < maxRetries {
			tflog.Info(ctx, "Service account check failed, retrying in 1 second...")
			time.Sleep(1 * time.Second)
			continue
		}
	}

	return false, lastErr
}

// func (m *MfkeApiClient) checkQuotaResource(ctx context.Context, vpcId string, platform string) (bool, error) {
// path := commons.ApiPath.ManagedFKECheckQuotaResource(vpcId, strings.ToLower(platform))

// tflog.Info(ctx, fmt.Sprintf("Checking quota resource: %s", path))

// responseBody, err := m.sendPost(ctx, path, strings.ToUpper(platform), nil)
// if err != nil {
// // Check if it's an HTTPError (non-200 status code from HTTP layer)
// var httpErr commons.HTTPError
// if errors.As(err, &httpErr) {
// // Try to parse the response body if available
// var quotaResp quotaResourceResponse
// if parseErr := json.Unmarshal([]byte(httpErr.Reason), &quotaResp); parseErr == nil {
// // If we can parse the response, use the message from API
// if len(quotaResp.Mess) > 0 {
// return false, errors.New(strings.Join(quotaResp.Mess, "; "))
// }
// }
// return false, fmt.Errorf("quota resource check returned status code %d: %s", httpErr.Code, httpErr.Reason)
// }
// // Network or other error
// return false, err
// }

// // Parse response to check status_code
// var quotaResp quotaResourceResponse
// if err := json.Unmarshal(responseBody, &quotaResp); err != nil {
// return false, fmt.Errorf("error parsing quota resource response: %w", err)
// }

// // Check status_code from response
// if quotaResp.StatusCode == 200 {
// tflog.Info(ctx, "Quota resource check passed")
// return true, nil
// }

// // Non-200 status code, return message from API
// errorMsg := fmt.Sprintf("quota resource check failed with status code %d", quotaResp.StatusCode)
// if len(quotaResp.Mess) > 0 {
// errorMsg = strings.Join(quotaResp.Mess, "; ")
// }
// return false, errors.New(errorMsg)
// }
