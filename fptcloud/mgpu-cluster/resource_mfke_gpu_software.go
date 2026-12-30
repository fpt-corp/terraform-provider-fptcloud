package fptcloud_mgpu_cluster

import (
	"context"
	"fmt"
	"strings"
	"terraform-provider-fptcloud/commons"
	fptcloud_dfke "terraform-provider-fptcloud/fptcloud/dfke"
	fptcloud_vpc "terraform-provider-fptcloud/fptcloud/vpc"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                   = &resourceManagedKubernetesGpuSoftware{}
	_ resource.ResourceWithConfigure      = &resourceManagedKubernetesGpuSoftware{}
	_ resource.ResourceWithImportState    = &resourceManagedKubernetesGpuSoftware{}
	_ resource.ResourceWithValidateConfig = &resourceManagedKubernetesGpuSoftware{}
)

type resourceManagedKubernetesGpuSoftware struct {
	client        *commons.Client
	api           *MgpuClusterApiClient
	tenancyClient *fptcloud_dfke.TenancyApiClient
	vpcClient     fptcloud_vpc.Service
}

type mfkeGpuSoftwareModel struct {
	Id                 types.String                   `tfsdk:"id"`
	VpcId              types.String                   `tfsdk:"vpc_id"`
	ClusterName        types.String                   `tfsdk:"cluster_name"`
	K8SVersion         types.String                   `tfsdk:"k8s_version"`
	GpuOperatorVersion types.String                   `tfsdk:"gpu_operator_version"`
	MigStrategy        types.String                   `tfsdk:"mig_strategy"`
	GpuSharing         map[string]mfkeGpuSharingModel `tfsdk:"gpu_sharing"`
}

type mfkeGpuSharingModel struct {
	SharingClientType types.String `tfsdk:"sharing_client_type"`
	MaxClient         types.Int64  `tfsdk:"max_client"`
}

func NewResourceManagedKubernetesGpuSoftware() resource.Resource {
	return &resourceManagedKubernetesGpuSoftware{}
}

func (r *resourceManagedKubernetesGpuSoftware) Metadata(_ context.Context, request resource.MetadataRequest, response *resource.MetadataResponse) {
	response.TypeName = request.ProviderTypeName + "_managed_kubernetes_gpu_software"
}

func (r *resourceManagedKubernetesGpuSoftware) Schema(_ context.Context, _ resource.SchemaRequest, response *resource.SchemaResponse) {
	replace := []planmodifier.String{stringplanmodifier.RequiresReplace()}
	response.Schema = schema.Schema{
		Description: "Installs the GPU Operator on a Managed FKE cluster that has a GPU worker pool.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"vpc_id":       schema.StringAttribute{Required: true, PlanModifiers: replace, Description: "VPC ID."},
			"cluster_name": schema.StringAttribute{Required: true, PlanModifiers: replace, Description: "Full cluster name, the id of fptcloud_managed_kubernetes_engine_v1."},
			"k8s_version":  schema.StringAttribute{Required: true, Description: "Kubernetes version of the cluster."},
			"gpu_operator_version": schema.StringAttribute{
				Required:    true,
				Description: "GPU Operator version, for example v25.10.1.",
			},
			"mig_strategy": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString("SINGLE"),
				Description: "SINGLE or MIXED.",
			},
			"gpu_sharing": schema.MapNestedAttribute{
				Optional:    true,
				Description: "GPU sharing per worker group, keyed by worker group name.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"sharing_client_type": schema.StringAttribute{
							Required: true,
						},
						"max_client": schema.Int64Attribute{
							Required: true,
						},
					},
				},
			},
		},
	}
}

func validateMfkeGpuSoftware(model mfkeGpuSoftwareModel) []string {
	problems := []string{}
	if !model.GpuOperatorVersion.IsUnknown() && model.GpuOperatorVersion.ValueString() == "" {
		problems = append(problems, "gpu_operator_version must not be empty")
	}
	if v := model.MigStrategy; !v.IsNull() && !v.IsUnknown() && v.ValueString() != "SINGLE" && v.ValueString() != "MIXED" {
		problems = append(problems, "mig_strategy must be SINGLE or MIXED")
	}
	for name, sharing := range model.GpuSharing {
		if v := sharing.SharingClientType; !v.IsUnknown() && v.ValueString() != "TIMESLICING" && v.ValueString() != "MPS" {
			problems = append(problems, fmt.Sprintf("gpu_sharing[%q].sharing_client_type must be TIMESLICING or MPS", name))
		}
		if v := sharing.MaxClient; !v.IsUnknown() && (v.ValueInt64() < 2 || v.ValueInt64() > 48) {
			problems = append(problems, fmt.Sprintf("gpu_sharing[%q].max_client must be between 2 and 48", name))
		}
	}
	return problems
}

func (r *resourceManagedKubernetesGpuSoftware) ValidateConfig(ctx context.Context, request resource.ValidateConfigRequest, response *resource.ValidateConfigResponse) {
	var config mfkeGpuSoftwareModel
	if request.Config.Get(ctx, &config).HasError() {
		return
	}
	for _, problem := range validateMfkeGpuSoftware(config) {
		response.Diagnostics.AddError("Invalid GPU software configuration", problem)
	}
}

func (r *resourceManagedKubernetesGpuSoftware) Configure(_ context.Context, request resource.ConfigureRequest, response *resource.ConfigureResponse) {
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
	r.api = newMgpuClusterApiClient(client)
	r.tenancyClient = fptcloud_dfke.NewTenancyApiClient(client)
	r.vpcClient = fptcloud_vpc.NewService(client)
}

func (r *resourceManagedKubernetesGpuSoftware) target(ctx context.Context, model mfkeGpuSoftwareModel) (mfkeGpuTarget, error) {
	platform, err := r.tenancyClient.GetVpcPlatform(ctx, model.VpcId.ValueString())
	if err != nil {
		return mfkeGpuTarget{}, fmt.Errorf("error getting VPC platform: %w", err)
	}
	tenant, err := r.vpcClient.GetTenant(ctx)
	if err != nil {
		return mfkeGpuTarget{}, fmt.Errorf("error resolving tenant: %w", err)
	}
	if tenant == nil || tenant.Id == "" {
		return mfkeGpuTarget{}, fmt.Errorf("could not resolve tenant id")
	}
	return mfkeGpuTarget{
		vpcId:       model.VpcId.ValueString(),
		clusterName: model.ClusterName.ValueString(),
		platform:    strings.ToLower(platform),
		region:      gpuSoftwareRegion(r.client.Region),
		tenantId:    tenant.Id,
		isV2:        requiresV2API(model.K8SVersion.ValueString()),
	}, nil
}

func mfkeDesiredFromModel(model mfkeGpuSoftwareModel) mfkeGpuDesired {
	sharing := map[string]mfkeGpuSharing{}
	for name, s := range model.GpuSharing {
		sharing[name] = mfkeGpuSharing{clientType: s.SharingClientType.ValueString(), maxClient: s.MaxClient.ValueInt64()}
	}
	return mfkeGpuDesired{
		operatorVersion: model.GpuOperatorVersion.ValueString(),
		migStrategy:     model.MigStrategy.ValueString(),
		sharing:         sharing,
	}
}

func resetRemovedSharing(desired mfkeGpuDesired, prior map[string]mfkeGpuSharingModel) mfkeGpuDesired {
	for name := range prior {
		if _, ok := desired.sharing[name]; !ok {
			desired.sharing[name] = mfkeGpuSharing{clientType: gpuValueNone}
		}
	}
	return desired
}

func (r *resourceManagedKubernetesGpuSoftware) apply(ctx context.Context, model *mfkeGpuSoftwareModel, prior map[string]mfkeGpuSharingModel) error {
	target, err := r.target(ctx, *model)
	if err != nil {
		return err
	}
	if err := r.api.writeMfkeGpuSoftware(ctx, target, resetRemovedSharing(mfkeDesiredFromModel(*model), prior)); err != nil {
		return err
	}
	model.Id = model.ClusterName
	return nil
}

func (r *resourceManagedKubernetesGpuSoftware) Create(ctx context.Context, request resource.CreateRequest, response *resource.CreateResponse) {
	var plan mfkeGpuSoftwareModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &plan)...)
	if response.Diagnostics.HasError() {
		return
	}
	if err := r.apply(ctx, &plan, nil); err != nil {
		response.Diagnostics.AddError("Error installing GPU software", err.Error())
		return
	}
	response.Diagnostics.Append(response.State.Set(ctx, &plan)...)
}

func (r *resourceManagedKubernetesGpuSoftware) Update(ctx context.Context, request resource.UpdateRequest, response *resource.UpdateResponse) {
	var plan, state mfkeGpuSoftwareModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &plan)...)
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}
	if err := r.apply(ctx, &plan, state.GpuSharing); err != nil {
		response.Diagnostics.AddError("Error updating GPU software", err.Error())
		return
	}
	response.Diagnostics.Append(response.State.Set(ctx, &plan)...)
}

func mfkeModelFromRead(prior mfkeGpuSoftwareModel, read *gpuSoftwareReadResponse) mfkeGpuSoftwareModel {
	model := prior
	model.Id = prior.ClusterName
	model.GpuOperatorVersion = types.StringValue(read.OperatorVersion[gpuOperatorKey])
	if read.MigStrategy != "" {
		model.MigStrategy = types.StringValue(strings.ToUpper(read.MigStrategy))
	}
	if read.KubernetesVersion != "" {
		model.K8SVersion = types.StringValue(read.KubernetesVersion)
	}
	if prior.GpuSharing != nil {
		model.GpuSharing = map[string]mfkeGpuSharingModel{}
		for _, w := range read.WorkerGroups {
			if _, ok := prior.GpuSharing[w.Name]; ok {
				model.GpuSharing[w.Name] = mfkeGpuSharingModel{
					SharingClientType: types.StringValue(w.SharingClientType),
					MaxClient:         types.Int64Value(w.MaxClient),
				}
			}
		}
	}
	return model
}

func (r *resourceManagedKubernetesGpuSoftware) Read(ctx context.Context, request resource.ReadRequest, response *resource.ReadResponse) {
	var state mfkeGpuSoftwareModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}
	target, err := r.target(ctx, state)
	if err != nil {
		response.Diagnostics.AddError("Error reading GPU software", err.Error())
		return
	}
	read, _, err := r.api.readMfkeGpuSoftware(target)
	if err != nil && isNotFoundError(err) {
		response.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		response.Diagnostics.AddError("Error reading GPU software", err.Error())
		return
	}
	if read.OperatorVersion[gpuOperatorKey] == "" {
		response.State.RemoveResource(ctx)
		return
	}
	model := mfkeModelFromRead(state, read)
	response.Diagnostics.Append(response.State.Set(ctx, &model)...)
}

func (r *resourceManagedKubernetesGpuSoftware) Delete(ctx context.Context, request resource.DeleteRequest, response *resource.DeleteResponse) {
	var state mfkeGpuSoftwareModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}
	target, err := r.target(ctx, state)
	if err != nil {
		response.Diagnostics.AddError("Error removing GPU software", err.Error())
		return
	}
	if _, _, err := r.api.readMfkeGpuSoftware(target); err != nil && isNotFoundError(err) {
		return
	}
	if err := r.api.writeMfkeGpuSoftware(ctx, target, resetRemovedSharing(mfkeGpuDesired{sharing: map[string]mfkeGpuSharing{}}, state.GpuSharing)); err != nil {
		response.Diagnostics.AddError("Error removing GPU software", err.Error())
	}
}

func (r *resourceManagedKubernetesGpuSoftware) ImportState(ctx context.Context, request resource.ImportStateRequest, response *resource.ImportStateResponse) {
	parts := strings.Split(request.ID, "/")
	if len(parts) != 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" {
		response.Diagnostics.AddError("Invalid import ID", "Expected <vpc_id>/<cluster_name>/<k8s_version>")
		return
	}
	response.Diagnostics.Append(response.State.SetAttribute(ctx, path.Root("id"), parts[1])...)
	response.Diagnostics.Append(response.State.SetAttribute(ctx, path.Root("vpc_id"), parts[0])...)
	response.Diagnostics.Append(response.State.SetAttribute(ctx, path.Root("cluster_name"), parts[1])...)
	response.Diagnostics.Append(response.State.SetAttribute(ctx, path.Root("k8s_version"), parts[2])...)
}
