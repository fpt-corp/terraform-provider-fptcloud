package fptcloud_mfke

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"terraform-provider-fptcloud/commons"
	fptcloud_dfke "terraform-provider-fptcloud/fptcloud/dfke"
	fptcloud_subnet "terraform-provider-fptcloud/fptcloud/subnet"

	diag2 "github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

var (
	_ resource.Resource                = &resourceManagedKubernetesEngine{}
	_ resource.ResourceWithConfigure   = &resourceManagedKubernetesEngine{}
	_ resource.ResourceWithImportState = &resourceManagedKubernetesEngine{}
	_ resource.ResourceWithModifyPlan  = &resourceManagedKubernetesEngine{}

	forceNewPlanModifiersString = []planmodifier.String{
		stringplanmodifier.RequiresReplace(),
	}

	forceNewPlanModifiersInt = []planmodifier.Int64{
		int64planmodifier.RequiresReplace(),
	}
)

const (
	platformVpcErrorPrefix = "Error getting platform for VPC "
)

func NewResourceManagedKubernetesEngine() resource.Resource {
	return &resourceManagedKubernetesEngine{}
}

func (r *resourceManagedKubernetesEngine) Metadata(_ context.Context, request resource.MetadataRequest, response *resource.MetadataResponse) {
	response.TypeName = request.ProviderTypeName + "_managed_kubernetes_engine_v1"
}

func (r *resourceManagedKubernetesEngine) Schema(_ context.Context, _ resource.SchemaRequest, response *resource.SchemaResponse) {
	topLevelAttributes := TopFields()
	poolAttributes := PoolFields()

	topLevelAttributes["id"] = schema.StringAttribute{
		Computed: true,
	}

	response.Schema = schema.Schema{
		Description: "Manage managed FKE clusters.",
		Attributes:  topLevelAttributes,
		Blocks: map[string]schema.Block{
			"pools": schema.ListNestedBlock{
				NestedObject: schema.NestedBlockObject{
					Attributes: poolAttributes,
				},
			},
		},
	}
}

func (r *resourceManagedKubernetesEngine) Create(ctx context.Context, request resource.CreateRequest, response *resource.CreateResponse) {
	var state managedKubernetesEngine
	diags := request.Plan.Get(ctx, &state)

	response.Diagnostics.Append(diags...)
	if response.Diagnostics.HasError() {
		return
	}

	platform, err := r.tenancyClient.GetVpcPlatform(ctx, state.VpcId.ValueString())
	if err != nil {
		response.Diagnostics.Append(diag2.NewErrorDiagnostic("Error getting VPC platform", err.Error()))
		return
	}

	// Set all defaults in one place
	SetDefaults(&state)

	// Default or check k8s_version against the region's version list
	response.Diagnostics.Append(r.checkCreateK8sVersion(state.VpcId.ValueString(), platform, &state.K8SVersion)...)
	if response.Diagnostics.HasError() {
		return
	}

	// Validate all in one place
	if !ValidateCreate(&state, response) {
		return
	}

	var f managedKubernetesEngineJson
	errDiag := MapTerraformToJson(r, ctx, &state, &f, state.VpcId.ValueString())

	if errDiag != nil {
		response.Diagnostics.Append(errDiag)
		return
	}

	if checkClusterName(f.ClusterName) {
		originalName := f.ClusterName
		randomSuffix := GenerateRandomSuffix()
		f.ClusterName = fmt.Sprintf("%s-%s", f.ClusterName, randomSuffix)
		tflog.Info(ctx, fmt.Sprintf("Auto-generated random suffix for cluster_name: %s -> %s", originalName, f.ClusterName))
	}

	if err := validateNetwork(&state, platform); err != nil {
		response.Diagnostics.Append(err)
		return
	}

	// Check service account before creating
	serviceAccountEnabled, err := r.mfkeClient.checkServiceAccount(ctx, state.VpcId.ValueString(), platform)
	if err != nil {
		response.Diagnostics.Append(diag2.NewErrorDiagnostic("Error checking service account, please try again", err.Error()))
		return
	}
	if !serviceAccountEnabled {
		response.Diagnostics.Append(diag2.NewErrorDiagnostic("VPC does not have service account", "VPC does not have service account"))
		return
	}

	// Check quota resource before creating
	// quotaCheckPassed, err := r.mfkeClient.checkQuotaResource(ctx, state.VpcId.ValueString(), platform)
	// if err != nil {
	// 	response.Diagnostics.Append(diag2.NewErrorDiagnostic("Error checking quota resource", err.Error()))
	// 	return
	// }
	// if !quotaCheckPassed {
	// 	response.Diagnostics.Append(diag2.NewErrorDiagnostic("Quota resource check failed", "Quota resource check failed"))
	// 	return
	// }

	path := commons.ApiPath.ManagedFKECreate(state.VpcId.ValueString(), strings.ToLower(platform))
	if requiresV2API(platform, f.K8SVersion) {
		path = commons.ApiPath.ManagedFKECreateV2(state.VpcId.ValueString(), strings.ToLower(platform))
		f.IsV2 = true
	}
	tflog.Info(ctx, "Calling path "+path)
	a, err := r.mfkeClient.sendPost(ctx, path, platform, f)

	if err != nil {
		response.Diagnostics.Append(diag2.NewErrorDiagnostic(errorCallingApi(path), err.Error()))
		return
	}

	errorResponse := r.CheckForError(a)
	if errorResponse != nil {
		response.Diagnostics.Append(errorResponse)
		return
	}

	var createResponse managedKubernetesEngineCreateResponse
	if err = json.Unmarshal(a, &createResponse); err != nil {
		response.Diagnostics.Append(diag2.NewErrorDiagnostic("Error unmarshalling response", err.Error()))
		return
	}

	// Build slug: if cluster_name already ends with cluster_id, use cluster_name directly
	// Otherwise, append cluster_id to cluster_name
	var slug string
	suffix := "-" + createResponse.Kpi.ClusterId
	if strings.HasSuffix(createResponse.Kpi.ClusterName, suffix) {
		slug = createResponse.Kpi.ClusterName
	} else {
		slug = fmt.Sprintf("%s-%s", createResponse.Kpi.ClusterName, createResponse.Kpi.ClusterId)
	}

	tflog.Info(ctx, "Created cluster with id "+slug)

	if _, err = r.InternalRead(ctx, slug, &state); err != nil {
		response.Diagnostics.Append(diag2.NewErrorDiagnostic("Error reading cluster state", err.Error()))
		return
	}

	diags = response.State.Set(ctx, &state)
	response.Diagnostics.Append(diags...)
	if response.Diagnostics.HasError() {
		return
	}
}

func (r *resourceManagedKubernetesEngine) Read(ctx context.Context, request resource.ReadRequest, response *resource.ReadResponse) {
	var state managedKubernetesEngine
	diags := request.State.Get(ctx, &state)
	tflog.Info(ctx, "State after request.State.Get: "+fmt.Sprintf("%#v", state))

	response.Diagnostics.Append(diags...)
	if response.Diagnostics.HasError() {
		return
	}

	_, err := r.InternalRead(ctx, state.Id.ValueString(), &state)
	if err != nil {
		response.Diagnostics.Append(diag2.NewErrorDiagnostic(errorCallingApi("internalRead"), err.Error()))
		return
	}

	diags = response.State.Set(ctx, &state)

	response.Diagnostics.Append(diags...)
	if response.Diagnostics.HasError() {
		return
	}
}

func (r *resourceManagedKubernetesEngine) Update(ctx context.Context, request resource.UpdateRequest, response *resource.UpdateResponse) {
	var state managedKubernetesEngine
	diags := request.State.Get(ctx, &state)

	response.Diagnostics.Append(diags...)
	if response.Diagnostics.HasError() {
		return
	}

	var plan managedKubernetesEngine
	request.Plan.Get(ctx, &plan)

	// Default optional fields in plan to state if not specified
	SetDefaultsUpdate(&plan, &state)

	// Validate all in one place for update
	if !ValidateUpdate(&state, &plan, response) {
		return
	}

	// Check a k8s_version change against the region's version list
	if plan.K8SVersion.ValueString() != state.K8SVersion.ValueString() {
		platform, err := r.tenancyClient.GetVpcPlatform(ctx, state.VpcId.ValueString())
		if err != nil {
			response.Diagnostics.Append(diag2.NewErrorDiagnostic(platformVpcErrorPrefix+state.VpcId.ValueString(), err.Error()))
			return
		}
		response.Diagnostics.Append(r.checkUpgradeK8sVersion(state.VpcId.ValueString(), platform,
			state.K8SVersion.ValueString(), plan.K8SVersion.ValueString())...)
		if response.Diagnostics.HasError() {
			return
		}
	}

	response.Diagnostics.Append(diags...)
	if response.Diagnostics.HasError() {
		return
	}

	tflog.Info(ctx, "[DEBUG] State in Update: "+fmt.Sprintf("%#v", state))
	tflog.Info(ctx, "[DEBUG] Plan in Update: "+fmt.Sprintf("%#v", plan))

	errDiag := r.Diff(ctx, &state, &plan)
	if errDiag != nil {
		response.Diagnostics.Append(errDiag)
		return
	}

	// Refresh into the plan, not into prior state: what this writes back has to
	// match what was planned, and the plan is also what tells InternalRead which
	// pool tags the user spelled out.
	plan.Id = state.Id
	_, err := r.InternalRead(ctx, state.Id.ValueString(), &plan)
	if err != nil {
		response.Diagnostics.Append(diag2.NewErrorDiagnostic("Error refreshing state", err.Error()))
		return
	}

	diags = response.State.Set(ctx, &plan)
	response.Diagnostics.Append(diags...)
	if response.Diagnostics.HasError() {
		return
	}
}

func (r *resourceManagedKubernetesEngine) Delete(ctx context.Context, request resource.DeleteRequest, response *resource.DeleteResponse) {
	var state managedKubernetesEngine
	diags := request.State.Get(ctx, &state)
	response.Diagnostics.Append(diags...)
	if response.Diagnostics.HasError() {
		return
	}

	vpcId := state.VpcId.ValueString()
	cluster := state.ClusterName.ValueString()
	clusterId := state.Id.ValueString()

	platform, err := r.tenancyClient.GetVpcPlatform(ctx, vpcId)
	if err != nil {
		response.Diagnostics.Append(diag2.NewErrorDiagnostic(platformVpcErrorPrefix+vpcId, err.Error()))
		return
	}

	platformLower := strings.ToLower(platform)
	v1Path := commons.ApiPath.ManagedFKEDelete(vpcId, platformLower, clusterId)
	v2Path := commons.ApiPath.ManagedFKEDeleteV2(vpcId, platformLower, clusterId)
	path, fallbackPath := v1Path, v2Path
	if requiresV2API(platform, state.K8SVersion.ValueString()) {
		path, fallbackPath = v2Path, v1Path
	}

	tflog.Info(ctx, "Attempting to delete cluster "+cluster+", DELETE "+path)

	_, err = r.mfkeClient.sendDeleteV2Aware(path, fallbackPath, platformLower)
	if err != nil {
		tflog.Error(ctx, "Error deleting cluster "+cluster+": "+err.Error())
		response.Diagnostics.Append(diag2.NewErrorDiagnostic(errorCallingApi(path), err.Error()))
		return
	}

	tflog.Info(ctx, "Successfully deleted cluster "+cluster)
}

// ModifyPlan checks k8s_version against the region's version list at plan
// time, and shows the region's default version in the plan when k8s_version
// is left out on create. It only calls the API when k8s_version is new or
// changes, and leaves the check to Create/Update when vpc_id is not known yet.
func (r *resourceManagedKubernetesEngine) ModifyPlan(ctx context.Context, request resource.ModifyPlanRequest, response *resource.ModifyPlanResponse) {
	if request.Plan.Raw.IsNull() {
		return
	}

	response.Diagnostics.Append(planNameDiagnostics(ctx, request)...)
	if response.Diagnostics.HasError() || r.mfkeClient == nil || r.tenancyClient == nil {
		return
	}

	var planVersion, vpcId types.String
	response.Diagnostics.Append(request.Plan.GetAttribute(ctx, k8sVersionPath, &planVersion)...)
	response.Diagnostics.Append(request.Plan.GetAttribute(ctx, path.Root("vpc_id"), &vpcId)...)
	if response.Diagnostics.HasError() || vpcId.IsUnknown() || vpcId.IsNull() || vpcId.ValueString() == "" {
		return
	}

	isCreate := request.State.Raw.IsNull()
	var stateVersion string
	if !isCreate {
		var sv types.String
		response.Diagnostics.Append(request.State.GetAttribute(ctx, k8sVersionPath, &sv)...)
		if response.Diagnostics.HasError() {
			return
		}
		stateVersion = sv.ValueString()
		if planVersion.IsUnknown() || planVersion.IsNull() || planVersion.ValueString() == stateVersion {
			return
		}
	}

	platform, err := r.tenancyClient.GetVpcPlatform(ctx, vpcId.ValueString())
	if err != nil {
		// Create/Update report this error themselves.
		tflog.Warn(ctx, "Skipping k8s_version plan check: "+err.Error())
		return
	}

	if isCreate {
		version := planVersion
		diags := r.checkCreateK8sVersion(vpcId.ValueString(), platform, &version)
		if !planVersion.IsUnknown() || !diags.HasError() {
			response.Diagnostics.Append(diags...)
		}
		// An unset k8s_version that cannot be defaulted yet is left
		// unknown; Create tries again and reports the error.
		if planVersion.IsUnknown() && !diags.HasError() {
			response.Diagnostics.Append(response.Plan.SetAttribute(ctx, k8sVersionPath, version)...)
		}
		return
	}

	response.Diagnostics.Append(r.checkUpgradeK8sVersion(vpcId.ValueString(), platform, stateVersion, planVersion.ValueString())...)
}

// planNameDiagnostics checks cluster and pool names at plan time. Values that
// are not known yet are skipped; Create and Update check them again.
func planNameDiagnostics(ctx context.Context, request resource.ModifyPlanRequest) diag2.Diagnostics {
	var planPools []*managedKubernetesEnginePool
	if d := request.Plan.GetAttribute(ctx, path.Root("pools"), &planPools); d.HasError() {
		planPools = nil
	}

	if request.State.Raw.IsNull() {
		var clusterName types.String
		if d := request.Plan.GetAttribute(ctx, clusterNamePath, &clusterName); d.HasError() || clusterName.IsUnknown() {
			return validatePoolNameLengths(0, planPools, nil)
		}
		return validateCreateNames(clusterName.ValueString(), planPools)
	}

	var clusterId types.String
	var statePools []*managedKubernetesEnginePool
	if d := request.State.GetAttribute(ctx, path.Root("id"), &clusterId); d.HasError() {
		return nil
	}
	if d := request.State.GetAttribute(ctx, path.Root("pools"), &statePools); d.HasError() {
		return nil
	}
	return validateUpdateNames(clusterId.ValueString(), statePools, planPools)
}

func (r *resourceManagedKubernetesEngine) ImportState(ctx context.Context, request resource.ImportStateRequest, response *resource.ImportStateResponse) {
	tflog.Info(ctx, "Importing MFKE cluster ID "+request.ID)

	var state managedKubernetesEngine

	id := request.ID
	pieces := strings.Split(id, "/")
	if len(pieces) != 2 {
		response.Diagnostics.Append(diag2.NewErrorDiagnostic("Invalid format", "must be in format vpcId/clusterId"))
		return
	}

	vpcId := pieces[0]
	clusterId := pieces[1]

	state.VpcId = types.StringValue(vpcId)

	state.Id = types.StringValue(clusterId)

	_, err := r.InternalRead(ctx, clusterId, &state)
	if err != nil {
		response.Diagnostics.Append(diag2.NewErrorDiagnostic(errorCallingApi("internalRead"), err.Error()))
		return
	}

	diags := response.State.Set(ctx, &state)
	response.Diagnostics.Append(diags...)
	if response.Diagnostics.HasError() {
		return
	}
}

func (r *resourceManagedKubernetesEngine) Configure(_ context.Context, request resource.ConfigureRequest, response *resource.ConfigureResponse) {
	if request.ProviderData == nil {
		return
	}

	client, ok := request.ProviderData.(*commons.Client)
	if !ok {
		response.Diagnostics.AddError(
			"Unexpected Resource Configure Type",
			fmt.Sprintf("Expected *commons.Client, got: %T. Please report this issue to the provider developers.", request.ProviderData),
		)

		return
	}

	r.client = client
	r.mfkeClient = newMfkeApiClient(r.client)
	r.subnetClient = fptcloud_subnet.NewSubnetService(r.client)
	r.tenancyClient = fptcloud_dfke.NewTenancyApiClient(r.client)
}
