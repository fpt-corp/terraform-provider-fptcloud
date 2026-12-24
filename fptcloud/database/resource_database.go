package fptcloud_database

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	common "terraform-provider-fptcloud/commons"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	diag2 "github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

var (
	_ resource.Resource                = &resourceDatabase{}
	_ resource.ResourceWithConfigure   = &resourceDatabase{}
	_ resource.ResourceWithImportState = &resourceDatabase{}
	_ resource.ResourceWithModifyPlan  = &resourceDatabase{}
)

const (
	maskedPassword     = "********"
	errorCallingApi    = "Error calling API"
	mixedChangeMessage = "cannot change compute/disk (node_cpu, node_ram, data_disk_size, flavor, flavor_id) and storage_profile in the same apply; apply them separately"
)

type resourceDatabase struct {
	client         *common.Client
	dataBaseClient *databaseApiClient
}

type databaseResourceModel struct {
	Id                   types.String `tfsdk:"id" json:"id,omitempty"`
	VpcId                types.String `tfsdk:"vpc_id" json:"vpc_id"`
	NetworkId            types.String `tfsdk:"network_id" json:"network_id"`
	VmNetwork            types.String `tfsdk:"vm_network" json:"vm_network"`
	TypeConfig           types.String `tfsdk:"type_config" json:"type_config"`
	TypeDb               types.String `tfsdk:"type_db" json:"type_db"`
	Version              types.String `tfsdk:"version" json:"version"`
	VdcName              types.String `tfsdk:"vdc_name" json:"vdc_name"`
	IsCluster            types.String `tfsdk:"is_cluster" json:"is_cluster"`
	MasterCount          types.Int64  `tfsdk:"master_count" json:"master_count"`
	WorkerCount          types.Int64  `tfsdk:"worker_count" json:"worker_count"`
	NodeCpu              types.Int64  `tfsdk:"node_cpu" json:"node_cpu"`
	NodeCore             types.Int64  `tfsdk:"node_core" json:"node_core"`
	NodeRam              types.Int64  `tfsdk:"node_ram" json:"node_ram"`
	DataDiskSize         types.Int64  `tfsdk:"data_disk_size" json:"data_disk_size"`
	IsAutoscaling        types.Bool   `tfsdk:"is_autoscaling"`
	AutoscaleFlavorList  types.String `tfsdk:"autoscale_flavor_list"`
	CpuThreshold         types.Int64  `tfsdk:"cpu_threshold"`
	RamThreshold         types.Int64  `tfsdk:"ram_threshold"`
	TracingInterval      types.Int64  `tfsdk:"tracing_interval"`
	StorageThreshold     types.Int64  `tfsdk:"storage_threshold"`
	StorageScale         types.Int64  `tfsdk:"storage_scale"`
	ActualNodeCpu        types.Int64  `tfsdk:"actual_node_cpu"`
	ActualNodeRam        types.Int64  `tfsdk:"actual_node_ram"`
	ActualFlavor         types.String `tfsdk:"actual_flavor"`
	ActualFlavorId       types.String `tfsdk:"actual_flavor_id"`
	ActualDataDiskSize   types.Int64  `tfsdk:"actual_data_disk_size"`
	ClusterName          types.String `tfsdk:"cluster_name" json:"cluster_name"`
	DatabaseName         types.String `tfsdk:"database_name" json:"database_name"`
	VhostName            types.String `tfsdk:"vhost_name" json:"vhost_name"`
	IsPublic             types.String `tfsdk:"is_public" json:"is_public"`
	AdminPassword        types.String `tfsdk:"admin_password" json:"admin_password"`
	StorageProfile       types.String `tfsdk:"storage_profile" json:"storage_profile"`
	EdgeId               types.String `tfsdk:"edge_id" json:"edge_id"`
	Edition              types.String `tfsdk:"edition" json:"edition"`
	FlavorId             types.String `tfsdk:"flavor_id" json:"flavor_id"`
	IsOps                types.String `tfsdk:"is_ops" json:"is_ops"`
	Flavor               types.String `tfsdk:"flavor" json:"flavor"`
	NumberOfNode         types.Int64  `tfsdk:"number_of_node" json:"number_of_node"`
	NumberOfShard        types.Int64  `tfsdk:"number_of_shard" json:"number_of_shard"`
	DomainName           types.String `tfsdk:"domain_name" json:"domain_name"`
	MaintenanceEmail     types.String `tfsdk:"maintenance_email"`
	DayOfWeekMaintenance types.Int64  `tfsdk:"day_of_week_maintenance"`
	TimeMaintenance      types.String `tfsdk:"time_maintenance"`
	TagIds               types.String `tfsdk:"tag_ids"`
	Nodes                types.List   `tfsdk:"nodes"`
}

var timeout = 1800 * time.Second

func NewResourceDatabase() resource.Resource {
	return &resourceDatabase{}
}

func (r *resourceDatabase) Metadata(ctx context.Context, request resource.MetadataRequest, response *resource.MetadataResponse) {
	response.TypeName = request.ProviderTypeName + "_database"
}

func (m *databaseApiClient) applyTagToCluster(clusterId string, tagIds string) error {
	body := map[string]interface{}{
		"cluster_id": clusterId,
		"tag_ids":    tagIds,
	}

	path := common.ApiPath.DatabaseApplyTags()
	_, err := m.sendPost(path, body)
	return err
}

func (r *resourceDatabase) Create(ctx context.Context, request resource.CreateRequest, response *resource.CreateResponse) {
	// Get current state of the resource
	var currentState databaseResourceModel
	diags := request.Plan.Get(ctx, &currentState)

	response.Diagnostics.Append(diags...)
	if response.Diagnostics.HasError() {
		return
	}

	if currentState.MaintenanceEmail.IsNull() ||
		currentState.DayOfWeekMaintenance.IsNull() ||
		currentState.TimeMaintenance.IsNull() {
		response.Diagnostics.AddError(
			"Missing maintenance configuration",
			"maintenance_email, day_of_week_maintenance, time_maintenance are required when creating database",
		)
		return
	}

	f := databaseJson{}
	r.remap(&currentState, &f)
	_, err := json.Marshal(f)
	if err != nil {
		response.Diagnostics.Append(diag2.NewErrorDiagnostic("Error marshalling JSON", err.Error()))
		return
	}

	path := common.ApiPath.DatabaseCreate()
	tflog.Debug(ctx, "Calling path "+path)

	answer, err := r.dataBaseClient.sendPostForAnswer(path, f)
	tflog.Info(ctx, fmt.Sprintf("Create response: status_code=%s, body=%s",
		answer.StatusText(), truncateBody(answer.Body)))

	if err != nil {
		if answer.StatusCode == 0 {
			response.Diagnostics.Append(diag2.NewErrorDiagnostic(
				errorCallingApi,
				fmt.Sprintf("failed calling path %s: %v", path, err),
			))
			return
		}
		response.Diagnostics.Append(diag2.NewErrorDiagnostic(
			errorCallingApi,
			fmt.Sprintf("failed calling path %s: status_code=%d, body=%s",
				path, answer.StatusCode, truncateBody(answer.Body)),
		))
		return
	}

	a := answer.Body
	errorResponse := r.checkForError(a)
	if errorResponse != nil {
		response.Diagnostics.Append(errorResponse)
		return
	}

	clusterId, createDiag := clusterIdFromCreateResponse(ctx, a)
	if createDiag != nil {
		response.Diagnostics.Append(createDiag)
		return
	}
	currentState.Id = types.StringValue(clusterId)
	currentState.Nodes = emptyNodesList()
	currentState.ActualNodeCpu, currentState.ActualNodeRam = currentState.NodeCpu, currentState.NodeRam
	currentState.ActualDataDiskSize = currentState.DataDiskSize
	currentState.ActualFlavorId, currentState.ActualFlavor = currentState.FlavorId, currentState.Flavor

	// Save the state as soon as the cluster exists, so a failure in a later step does not lose track of it.
	response.Diagnostics.Append(response.State.Set(ctx, &currentState)...)
	if response.Diagnostics.HasError() {
		return
	}

	// ===== APPLY TAG AFTER CREATE =====
	if !currentState.TagIds.IsNull() && !currentState.TagIds.IsUnknown() {
		tagIds := strings.TrimSpace(currentState.TagIds.ValueString())
		response.Diagnostics.Append(diags...)
		if response.Diagnostics.HasError() {
			return
		}

		tflog.Info(ctx, "Applying tags to database cluster after create")
		err = r.dataBaseClient.applyTagToCluster(clusterId, tagIds)
		if err != nil {
			response.Diagnostics.Append(
				diag2.NewErrorDiagnostic(
					"Error applying tag to database",
					err.Error(),
				),
			)
			return
		}
	}

	// Autoscale is turned on once the cluster has all its nodes and is running.
	if currentState.autoscaleOn() {
		tflog.Info(ctx, "Waiting for the cluster to be ready before turning autoscale on")
		if err := r.waitClusterReady(ctx, clusterId, currentState.VpcId); err != nil {
			response.Diagnostics.AddError("Cluster is not ready for autoscale", err.Error())
			return
		}
		if err := r.applyAutoscale(ctx, clusterId, &currentState, nil); err != nil {
			response.Diagnostics.AddError("Error turning autoscale on", err.Error())
			return
		}
	}

	response.Diagnostics.Append(saveDriftSnapshot(ctx, response.Private, databaseSnapshot(&currentState))...)
}

func clusterIdFromCreateResponse(ctx context.Context, body []byte) (string, *diag2.ErrorDiagnostic) {
	var createResponse databaseCreateResponse
	if err := json.Unmarshal(body, &createResponse); err != nil {
		res := diag2.NewErrorDiagnostic(
			"Error unmarshalling response",
			fmt.Sprintf("%v. Response body was %s", err, truncateBody(body)),
		)
		return "", &res
	}
	tflog.Info(ctx, fmt.Sprintf("Create response: Type=%s, ErrorCode=%d, Message=%s",
		createResponse.Type, createResponse.ErrorCode, createResponse.Message))
	tflog.Debug(ctx, "Create response body: "+truncateBody(body))

	if createResponse.ErrorCode != 0 {
		res := diag2.NewErrorDiagnostic(
			"Error creating database",
			fmt.Sprintf("API returned error_code %d: %s",
				createResponse.ErrorCode, apiMessage(apiString(createResponse.Message), body)),
		)
		return "", &res
	}

	switch strings.ToLower(strings.TrimSpace(createResponse.Type)) {
	case "error":
		res := diag2.NewErrorDiagnostic(
			"Error creating database",
			apiMessage(apiString(createResponse.Message), body),
		)
		return "", &res

	case "success":
		msg := createResponse.Message
		if msg == "" {
			msg = "database created successfully"
		}
		tflog.Info(ctx, msg)

		clusterId := strings.TrimSpace(createResponse.Data.ClusterId)
		if clusterId == "" {
			res := diag2.NewErrorDiagnostic(
				"Database created without a cluster id",
				"The API reported success but returned no cluster_id, so the cluster cannot be tracked. Response body was "+truncateBody(body),
			)
			return "", &res
		}
		return clusterId, nil

	default:
		res := diag2.NewErrorDiagnostic(
			"Unexpected response when creating the database",
			fmt.Sprintf("The API answered with type %q instead of success or error. Response body was %s",
				createResponse.Type, truncateBody(body)),
		)
		return "", &res
	}
}

func (r *resourceDatabase) Read(ctx context.Context, request resource.ReadRequest, response *resource.ReadResponse) {
	tflog.Info(ctx, "Calling Read method")
	var state databaseResourceModel
	diags := request.State.Get(ctx, &state)

	response.Diagnostics.Append(diags...)
	if response.Diagnostics.HasError() {
		tflog.Info(ctx, "Error getting state in read method")
		return
	}

	// Keep the value of number_of_node from the state
	originalFlavorId := state.FlavorId
	originalAdminPassword := state.AdminPassword
	appliedCpu, appliedRam, appliedDisk := state.NodeCpu, state.NodeRam, state.DataDiskSize
	tflog.Info(ctx, "Original FlavorId: "+originalFlavorId.ValueString())

	var timeStart = time.Now()
	var timeout = 10 * time.Minute
	var err2 = errors.New("init error (read)")

	for time.Since(timeStart) < timeout && err2 != nil {
		err2 = r.internalRead(ctx, state.Id.ValueString(), &state)
		tflog.Info(ctx, "state_id"+state.Id.ValueString())
		if err2 != nil {
			tflog.Info(ctx, "err2: "+err2.Error())
			time.Sleep(10 * time.Second)
			continue
		}
	}
	if err2 != nil && err2.Error() != "init error (read)" {
		tflog.Info(ctx, "Error reading database currentState2")
		tflog.Info(ctx, err2.Error())
		response.Diagnostics.Append(diag2.NewErrorDiagnostic("Error reading database currentState", err2.Error()))
		response.Diagnostics.Append(diag2.NewErrorDiagnostic(errorCallingApi, err2.Error()))
	}

	if err2 == nil {
		// actual_* always hold what the portal has; node_cpu, node_ram and data_disk_size hold it too, except
		// where autoscale raised a size above what was applied: that size is kept so the plan has no change.
		state.ActualFlavor = types.StringValue(r.actualFlavorName(state.VpcId.ValueString(), state.IsOps.ValueString(), state.ActualFlavorId.ValueString(), originalFlavorId.ValueString(), state.Flavor.ValueString()))
		if err := r.refreshAutoscaleState(state.Id.ValueString(), &state); err != nil {
			response.Diagnostics.Append(diag2.NewErrorDiagnostic("Error reading autoscale settings", err.Error()))
		}
		if keepAppliedSize(appliedCpu, state.ActualNodeCpu.ValueInt64(), state.computeScaleOn()) {
			tflog.Info(ctx, fmt.Sprintf("node_cpu was raised to %d by autoscale; keeping applied %d", state.ActualNodeCpu.ValueInt64(), appliedCpu.ValueInt64()))
			state.NodeCpu = appliedCpu
		}
		if keepAppliedSize(appliedRam, state.ActualNodeRam.ValueInt64(), state.computeScaleOn()) {
			tflog.Info(ctx, fmt.Sprintf("node_ram was raised to %d by autoscale; keeping applied %d", state.ActualNodeRam.ValueInt64(), appliedRam.ValueInt64()))
			state.NodeRam = appliedRam
		}
		if keepAppliedSize(appliedDisk, state.ActualDataDiskSize.ValueInt64(), state.storageScaleOn()) {
			tflog.Info(ctx, fmt.Sprintf("data_disk_size was raised to %d by autoscale; keeping applied %d", state.ActualDataDiskSize.ValueInt64(), appliedDisk.ValueInt64()))
			state.DataDiskSize = appliedDisk
		}
	}

	// If the NumberOfNode field is reset or has no value after calling internalRead, restore it from the old state.
	if state.FlavorId.IsNull() || state.FlavorId.IsUnknown() {
		state.FlavorId = originalFlavorId
		tflog.Info(ctx, "Restored original FlavorId from previous state")
	}
	if !originalAdminPassword.IsNull() && !originalAdminPassword.IsUnknown() {
		if state.AdminPassword.IsNull() ||
			state.AdminPassword.IsUnknown() ||
			state.AdminPassword.ValueString() == "********" {

			state.AdminPassword = originalAdminPassword
		}
	}

	tflog.Debug(ctx, fmt.Sprintf("READING: number of node is %d (%d master, %d worker)", state.NumberOfNode, state.MasterCount, state.WorkerCount))
	diags = response.State.Set(ctx, &state)
	response.Diagnostics.Append(diags...)
	if response.Diagnostics.HasError() {
		return
	}
}

func (r *resourceDatabase) Update(ctx context.Context, request resource.UpdateRequest, response *resource.UpdateResponse) {
	var plan databaseResourceModel
	var state databaseResourceModel

	response.Diagnostics.Append(request.Plan.Get(ctx, &plan)...)
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	if err := r.updateResources(ctx, &plan, &state); err != nil {
		response.Diagnostics.Append(diag2.NewErrorDiagnostic("Error updating database resources", err.Error()))
		return
	}
	if err := r.applyAutoscale(ctx, state.Id.ValueString(), &plan, &state); err != nil {
		response.Diagnostics.Append(diag2.NewErrorDiagnostic("Error updating autoscale", err.Error()))
		return
	}

	// Only handle tag_ids update
	if !plan.TagIds.IsNull() && !plan.TagIds.IsUnknown() {
		tagIds := strings.TrimSpace(plan.TagIds.ValueString())

		tflog.Info(ctx, "Applying tags to existing database cluster")
		err := r.dataBaseClient.applyTagToCluster(
			state.Id.ValueString(),
			tagIds,
		)
		if err != nil {
			response.Diagnostics.Append(
				diag2.NewErrorDiagnostic(
					"Error applying tag to database",
					err.Error(),
				),
			)
			return
		}
	}

	plan.Id = state.Id
	plan.Nodes = state.Nodes
	// Read the cluster back: the actual_* attributes hold what the portal has after this update. A value the plan
	// already fixed (no resize was planned) is kept; the next refresh brings it up to date.
	refreshed := databaseResourceModel{VpcId: state.VpcId}
	err := r.internalRead(ctx, state.Id.ValueString(), &refreshed)
	if err != nil {
		tflog.Warn(ctx, "Could not read the cluster back after the update: "+err.Error())
		if plan.Nodes.IsNull() || plan.Nodes.IsUnknown() {
			plan.Nodes = emptyNodesList()
		}
		refreshed.ActualNodeCpu, refreshed.ActualNodeRam, refreshed.ActualDataDiskSize = plan.NodeCpu, plan.NodeRam, plan.DataDiskSize
		refreshed.ActualFlavorId = plan.FlavorId
	} else if plan.Nodes.IsNull() || plan.Nodes.IsUnknown() {
		plan.Nodes = refreshed.Nodes
	}
	if plan.ActualNodeCpu.IsUnknown() {
		plan.ActualNodeCpu = refreshed.ActualNodeCpu
	}
	if plan.ActualNodeRam.IsUnknown() {
		plan.ActualNodeRam = refreshed.ActualNodeRam
	}
	if plan.ActualDataDiskSize.IsUnknown() {
		plan.ActualDataDiskSize = refreshed.ActualDataDiskSize
	}
	if plan.ActualFlavorId.IsUnknown() {
		plan.ActualFlavorId = refreshed.ActualFlavorId
	}
	if plan.ActualFlavor.IsUnknown() {
		if err != nil {
			plan.ActualFlavor = plan.Flavor
		} else {
			plan.ActualFlavor = types.StringValue(r.actualFlavorName(plan.VpcId.ValueString(), plan.IsOps.ValueString(), plan.ActualFlavorId.ValueString(), plan.FlavorId.ValueString(), plan.Flavor.ValueString()))
		}
	}

	response.Diagnostics.Append(response.State.Set(ctx, &plan)...)
	response.Diagnostics.Append(saveDriftSnapshot(ctx, response.Private, databaseSnapshot(&plan))...)
}

func (r *resourceDatabase) Delete(ctx context.Context, request resource.DeleteRequest, response *resource.DeleteResponse) {
	var state databaseResourceModel
	diags := request.State.Get(ctx, &state)

	response.Diagnostics.Append(diags...)
	if response.Diagnostics.HasError() {
		return
	}

	path := common.ApiPath.DatabaseDelete(state.Id.ValueString())
	tflog.Debug(ctx, "Calling path "+path)
	_, err := r.dataBaseClient.sendDelete(path)
	if err != nil {
		response.Diagnostics.Append(diag2.NewErrorDiagnostic(errorCallingApi, fmt.Sprintf("failed calling path %s: %v", path, err)))
		return
	}
}

func (r *resourceDatabase) Schema(ctx context.Context, request resource.SchemaRequest, response *resource.SchemaResponse) {
	response.Schema = schema.Schema{
		Description: "Provides a Fpt database cluster which can be used to store data.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
				Description:   "The Id of the database cluster.",
			},
			"vpc_id": schema.StringAttribute{
				Required:    true,
				Description: "The VPC Id of the database cluster.",
			},
			"network_id": schema.StringAttribute{
				Required:    true,
				Description: "The network Id of the database cluster.",
			},
			"vm_network": schema.StringAttribute{
				Required:    true,
				Description: "The VM network of the database cluster.",
			},
			"type_config": schema.StringAttribute{
				Required:    true,
				Description: "The type of configuration of the database cluster (short-config or custom-config).",
			},
			"type_db": schema.StringAttribute{
				Required:    true,
				Description: "The type of database of the database cluster",
			},
			"version": schema.StringAttribute{
				Required:    true,
				Description: "The version of the database cluster.",
			},
			"vdc_name": schema.StringAttribute{
				Required:    true,
				Description: "The VDC name of the database cluster.",
			},
			"is_cluster": schema.StringAttribute{
				Required:    true,
				Description: "Whether the database is a cluster. Must be `yes` or `no`.",
				Validators:  []validator.String{yesNoValidator{}},
			},
			"master_count": schema.Int64Attribute{
				Required:    true,
				Description: "The number of master nodes in the database cluster.",
			},
			"worker_count": schema.Int64Attribute{
				Required:    true,
				Description: "The number of worker nodes in the database cluster.",
			},
			"node_cpu": schema.Int64Attribute{
				Required:    true,
				Description: "The number of CPUs in each node of the database cluster.",
			},
			"node_core": schema.Int64Attribute{
				Required:    true,
				Description: "The number of cores in each node of the database cluster.",
			},
			"node_ram": schema.Int64Attribute{
				Required:    true,
				Description: "The amount of RAM in each node of the database cluster.",
			},
			"data_disk_size": schema.Int64Attribute{
				Required:    true,
				Description: "The size of the data disk in each node of the database cluster.",
			},
			"is_autoscaling": schema.BoolAttribute{
				Optional: true,
				Description: "Turns Vertical Scaling (autoscale) on (`true`) or off. Left out, Terraform does not manage autoscale. " +
					"Needs compute settings, storage settings, or both. To turn it off, node_cpu, node_ram and data_disk_size must first equal the `actual_*` values.",
			},
			"autoscale_flavor_list": schema.StringAttribute{
				Optional:    true,
				Description: "Compute autoscale: flavor ids the cluster may scale to, separated by commas. It must include the cluster's current flavor. Set it with `cpu_threshold`, `ram_threshold` and `tracing_interval`, or leave all four out.",
			},
			"cpu_threshold": schema.Int64Attribute{
				Optional:    true,
				Description: "Compute autoscale: CPU usage (%) that triggers a scale up. One of 50, 60, 70, 80, 85, 90-100.",
			},
			"ram_threshold": schema.Int64Attribute{
				Optional:    true,
				Description: "Compute autoscale: RAM usage (%) that triggers a scale up. One of 50, 60, 70, 80, 85, 90-100.",
			},
			"tracing_interval": schema.Int64Attribute{
				Optional:    true,
				Description: "Compute autoscale: minutes the usage is watched before scaling. One of 5, 10, 15.",
			},
			"storage_threshold": schema.Int64Attribute{
				Optional:    true,
				Description: "Storage autoscale: disk usage (%) that triggers a scale up. 50 to 80, step 5. Set it with `storage_scale`, or leave both out.",
			},
			"storage_scale": schema.Int64Attribute{
				Optional:    true,
				Description: "Storage autoscale: how much the disk grows (%). 10 to 100, step 10.",
			},
			"actual_node_cpu": schema.Int64Attribute{
				Computed:    true,
				Description: "CPU of each node on the portal, as of the last refresh.",
			},
			"actual_node_ram": schema.Int64Attribute{
				Computed:    true,
				Description: "RAM (GB) of each node on the portal, as of the last refresh.",
			},
			"actual_flavor": schema.StringAttribute{
				Computed:    true,
				Description: "Flavor name of the nodes on the portal, as of the last refresh.",
			},
			"actual_flavor_id": schema.StringAttribute{
				Computed:    true,
				Description: "Flavor id of the nodes on the portal, as of the last refresh.",
			},
			"actual_data_disk_size": schema.Int64Attribute{
				Computed:    true,
				Description: "Data disk size (GB) of each node on the portal, as of the last refresh.",
			},
			"cluster_name": schema.StringAttribute{
				Required:    true,
				Description: "The name of the database cluster.",
			},
			"database_name": schema.StringAttribute{
				Required:    true,
				Description: "The name of the database in the database cluster.",
			},
			"vhost_name": schema.StringAttribute{
				Required:    true,
				Description: "The name of the RabbitMQ database.",
			},
			"is_public": schema.StringAttribute{
				Required:    true,
				Description: "Whether the database is public or not.",
			},
			"admin_password": schema.StringAttribute{
				Required:    true,
				Sensitive:   true,
				Description: "The admin password of the database cluster.",
			},
			"storage_profile": schema.StringAttribute{
				Required:    true,
				Description: "The storage profile of the database cluster.",
			},
			"edge_id": schema.StringAttribute{
				Required:    true,
				Description: "The edge Id of the database cluster.",
			},
			"edition": schema.StringAttribute{
				Required:    true,
				Description: "The edition of the database cluster.",
			},
			"flavor_id": schema.StringAttribute{
				Required:    true,
				Description: "The flavor_id of the database cluster.",
			},
			"is_ops": schema.StringAttribute{
				Required:    true,
				Description: "Whether the database is OpenStack or VMware",
			},
			"flavor": schema.StringAttribute{
				Required:    true,
				Description: "The flavor of the database cluster.",
			},
			"number_of_node": schema.Int64Attribute{
				Required:    true,
				Description: "The number of nodes in the database cluster.",
			},
			"number_of_shard": schema.Int64Attribute{
				Required:    true,
				Description: "The number of shards in the database cluster.",
			},
			"domain_name": schema.StringAttribute{
				Required:    true,
				Description: "The domain name of the database cluster.",
			},
			"maintenance_email": schema.StringAttribute{
				Optional:    true,
				Description: "Email used for maintenance notification",
			},
			"day_of_week_maintenance": schema.Int64Attribute{
				Optional:    true,
				Description: "Maintenance day of week (0-6)",
			},
			"time_maintenance": schema.StringAttribute{
				Optional:    true,
				Description: "Maintenance time (HH:mm)",
			},
			"tag_ids": schema.StringAttribute{
				Optional:    true,
				Description: "List of tag IDs applied to the database",
			},
			"nodes": schema.ListAttribute{
				Computed:      true,
				PlanModifiers: []planmodifier.List{listplanmodifier.UseStateForUnknown()},
				Description:   "List of nodes (VMs) in the database cluster",
				ElementType: types.ObjectType{
					AttrTypes: map[string]attr.Type{
						"id":             types.StringType,
						"name":           types.StringType,
						"cluster_name":   types.StringType,
						"cluster_id":     types.StringType,
						"vpc_id":         types.StringType,
						"vdc_name":       types.StringType,
						"vmw_id":         types.StringType,
						"status":         types.StringType,
						"platform":       types.StringType,
						"org_name":       types.StringType,
						"ip_address":     types.StringType,
						"ip_private":     types.StringType,
						"network_name":   types.StringType,
						"database_role":  types.StringType,
						"guest_os":       types.StringType,
						"number_of_cpus": types.Int64Type,
						"memory_mb":      types.Int64Type,
						"data_disk_size": types.Int64Type,
						"is_deployed":    types.BoolType,
						"created_at":     types.StringType,
						"updated_at":     types.StringType,
					},
				},
			},
		},
	}
}

func (r *resourceDatabase) ImportState(ctx context.Context, request resource.ImportStateRequest, response *resource.ImportStateResponse) {
	var state databaseResourceModel

	state.Id = types.StringValue(request.ID)
	err := r.internalRead(ctx, request.ID, &state)
	if err != nil {
		response.Diagnostics.Append(diag2.NewErrorDiagnostic("Error calling API in Import State Method", err.Error()))
		return
	}

	diags := response.State.Set(ctx, &state)
	response.Diagnostics.Append(diags...)
	if response.Diagnostics.HasError() {
		return
	}
}

func (r *resourceDatabase) Configure(ctx context.Context, request resource.ConfigureRequest, response *resource.ConfigureResponse) {
	tflog.Info(ctx, "Configuring")
	if request.ProviderData == nil {
		return
	}

	client, ok := request.ProviderData.(*common.Client)
	if !ok {
		response.Diagnostics.AddError(
			"Unexpected Resource Configure Type",
			fmt.Sprintf("Expected *internal.ClientV1, got: %T. Please report this issue to the provider developers.", request.ProviderData),
		)

		return
	}

	r.client = client
	r.dataBaseClient = newDatabaseApiClient(r.client)
}

// Get resource data from API, then update to terrafrom state
func (r *resourceDatabase) internalRead(ctx context.Context, databaseId string, state *databaseResourceModel) error {
	vpcId := state.VpcId.ValueString()
	tflog.Info(ctx, "Reading state of Database Id "+databaseId+", VPC Id "+vpcId)

	var nodeTotal = 0
	var timeStart = time.Now()
	var status = "undefined"
	var node databaseNode
	var cluster databaseData

	for nodeTotal == 0 && time.Since(timeStart) < timeout && status != "failed" {
		tflog.Info(ctx, "Getting database detail from API")
		path := common.ApiPath.DatabaseGet(databaseId)
		tflog.Debug(ctx, "Calling path "+path)
		a, err := r.dataBaseClient.sendGet(path)
		if err != nil {
			return fmt.Errorf("failed calling path %s: %v", path, err)
		}
		// Convert response to Go struct
		var d databaseReadResponse
		err = json.Unmarshal(a, &d)
		if d.Code == "400" {
			// Syncing VM information when creating database successfully but not yet ready
			if d.Message == "'node-role.database.node'" {
				continue
			}
			// Sometimes the connection pool gets clogged
			if strings.HasPrefix(d.Message, "HTTPConnectionPool:") {
				continue
			}
		}

		cluster = d.Data.Cluster
		node = d.Data.Node
		status = cluster.Status
		if err != nil {
			return err
		}

		// Update node_total
		nodeTotal = int(node.Total)
		if node.Total == 0 {
			tflog.Info(ctx, "Waiting for nodes to be provisioned. Time waited: "+strconv.Itoa(int(time.Since(timeStart).Seconds()))+" seconds.")
			time.Sleep(30 * time.Second)
		}
	}

	if status == "failed" {
		return fmt.Errorf("failed to provision nodes for database! Server error")
	} else if nodeTotal == 0 {
		return fmt.Errorf("Request time out! Can not provision nodes for database")
	} else {
		tflog.Info(ctx, "Provisioned nodes for database successfully!")
		// Update resource status to state
		state.VpcId = types.StringValue(cluster.VpcId)
		state.NetworkId = types.StringValue(cluster.NetworkId)
		state.VmNetwork = types.StringValue(cluster.VmNetwork)
		state.Id = types.StringValue(cluster.ClusterId)
		state.TypeConfig = types.StringValue(cluster.TypeConfig)
		state.TypeDb = types.StringValue(cluster.TypeDb)
		state.Version = types.StringValue(cluster.Version)
		state.IsCluster = types.StringValue(cluster.IsCluster)
		state.MasterCount = types.Int64Value(int64(cluster.MasterCount))
		state.WorkerCount = types.Int64Value(int64(cluster.WorkerCount))
		state.NodeCore = types.Int64Value(int64(cluster.NodeCore))
		state.ActualNodeCpu = types.Int64Value(int64(cluster.NodeCpu))
		state.ActualNodeRam = types.Int64Value(int64(cluster.NodeRam))
		state.ActualDataDiskSize = types.Int64Value(int64(cluster.DataDiskSize))
		state.ActualFlavorId = types.StringValue(cluster.FlavorId)
		state.NodeCpu = types.Int64Value(int64(cluster.NodeCpu))
		state.NodeRam = types.Int64Value(int64(cluster.NodeRam))
		state.DataDiskSize = types.Int64Value(int64(cluster.DataDiskSize))
		state.ClusterName = types.StringValue(cluster.ClusterName)
		state.DatabaseName = types.StringValue(cluster.DatabaseName)
		// The API only returns a masked password: keep the one recorded in the state.
		if masked := cluster.AdminPassword == "" || cluster.AdminPassword == maskedPassword; !masked || state.AdminPassword.IsNull() || state.AdminPassword.IsUnknown() {
			state.AdminPassword = types.StringValue(cluster.AdminPassword)
		}
		state.StorageProfile = types.StringValue(cluster.StorageProfile)
		state.EdgeId = types.StringValue(cluster.EdgeId)
		// The server does not return domain_name, so the state value is kept.
		state.Edition = keepIfSameText(state.Edition, cluster.EngineEdition)
		if len(node.Items) > 0 {
			state.VdcName = keepIfSameText(state.VdcName, node.Items[0].VdcName)
		}

		// Build nodes list (returns empty list if data is null or parsing fails)
		state.Nodes = r.buildNodesList(ctx, node.Items)
	}
	return nil
}

// nodeAttrTypes returns the attribute types for a database node object
func nodeAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"id":             types.StringType,
		"name":           types.StringType,
		"cluster_name":   types.StringType,
		"cluster_id":     types.StringType,
		"vpc_id":         types.StringType,
		"vdc_name":       types.StringType,
		"vmw_id":         types.StringType,
		"status":         types.StringType,
		"platform":       types.StringType,
		"org_name":       types.StringType,
		"ip_address":     types.StringType,
		"ip_private":     types.StringType,
		"network_name":   types.StringType,
		"database_role":  types.StringType,
		"guest_os":       types.StringType,
		"number_of_cpus": types.Int64Type,
		"memory_mb":      types.Int64Type,
		"data_disk_size": types.Int64Type,
		"is_deployed":    types.BoolType,
		"created_at":     types.StringType,
		"updated_at":     types.StringType,
	}
}

// emptyNodesList returns an empty list of nodes
func emptyNodesList() types.List {
	return types.ListValueMust(types.ObjectType{AttrTypes: nodeAttrTypes()}, []attr.Value{})
}

// buildNodesList converts the API response node items to a types.List for Terraform state
// Returns an empty list if items is nil/empty or if parsing fails
func (r *resourceDatabase) buildNodesList(ctx context.Context, items []databaseNodeItem) types.List {
	attrTypes := nodeAttrTypes()

	// Return empty list if items is empty
	if len(items) == 0 {
		tflog.Debug(ctx, "No node items to build, returning empty list")
		return emptyNodesList()
	}

	nodeObjects := make([]attr.Value, 0, len(items))
	for _, item := range items {
		guestOs := types.StringNull()
		if item.GuestOs != nil {
			guestOs = types.StringValue(*item.GuestOs)
		}

		nodeObj, diags := types.ObjectValue(attrTypes, map[string]attr.Value{
			"id":             types.StringValue(item.Id),
			"name":           types.StringValue(item.Name),
			"cluster_name":   types.StringValue(item.ClusterName),
			"cluster_id":     types.StringValue(item.ClusterId),
			"vpc_id":         types.StringValue(item.VpcId),
			"vdc_name":       types.StringValue(item.VdcName),
			"vmw_id":         types.StringValue(item.VmwId),
			"status":         types.StringValue(item.Status),
			"platform":       types.StringValue(item.Platform),
			"org_name":       types.StringValue(item.OrgName),
			"ip_address":     types.StringValue(item.IpAddress),
			"ip_private":     types.StringValue(item.IpPrivate),
			"network_name":   types.StringValue(item.NetworkName),
			"database_role":  types.StringValue(item.DatabaseRole),
			"guest_os":       guestOs,
			"number_of_cpus": types.Int64Value(int64(item.NumberOfCpus)),
			"memory_mb":      types.Int64Value(int64(item.MemoryMb)),
			"data_disk_size": types.Int64Value(int64(item.DataDiskSize)),
			"is_deployed":    types.BoolValue(item.IsDeployed),
			"created_at":     types.StringValue(item.CreatedAt),
			"updated_at":     types.StringValue(item.UpdatedAt),
		})
		if diags.HasError() {
			// Log warning and skip this item instead of failing
			tflog.Warn(ctx, fmt.Sprintf("Failed to build node object for item %s, skipping: %v", item.Id, diags.Errors()))
			continue
		}
		nodeObjects = append(nodeObjects, nodeObj)
	}

	result, diags := types.ListValue(types.ObjectType{AttrTypes: attrTypes}, nodeObjects)
	if diags.HasError() {
		tflog.Warn(ctx, fmt.Sprintf("Failed to build nodes list, returning empty list: %v", diags.Errors()))
		return emptyNodesList()
	}

	return result
}

// Map data from databaseResourceModel to databaseJson
func (r *resourceDatabase) remap(from *databaseResourceModel, to *databaseJson) {
	to.VpcId = from.VpcId.ValueString()
	to.NetworkId = from.NetworkId.ValueString()
	to.VmNetwork = from.VmNetwork.ValueString()
	to.TypeConfig = from.TypeConfig.ValueString()
	to.TypeDb = from.TypeDb.ValueString()
	to.Version = from.Version.ValueString()
	to.VdcName = from.VdcName.ValueString()
	to.IsCluster = from.IsCluster.ValueString()
	to.MasterCount = int(from.MasterCount.ValueInt64())
	to.WorkerCount = int(from.WorkerCount.ValueInt64())
	to.NodeCore = int(from.NodeCore.ValueInt64())
	to.NodeCpu = int(from.NodeCpu.ValueInt64())
	to.NodeRam = int(from.NodeRam.ValueInt64())
	to.DataDiskSize = int(from.DataDiskSize.ValueInt64())
	to.ClusterName = from.ClusterName.ValueString()
	to.DatabaseName = from.DatabaseName.ValueString()
	to.VhostName = from.VhostName.ValueString()
	to.IsPublic = from.IsPublic.ValueString()
	to.AdminPassword = from.AdminPassword.ValueString()
	to.StorageProfile = from.StorageProfile.ValueString()
	to.EdgeId = from.EdgeId.ValueString()
	to.Edition = from.Edition.ValueString()
	to.IsOps = from.IsOps.ValueString()
	to.Flavor = from.Flavor.ValueString()
	to.FlavorId = from.FlavorId.ValueString()
	to.NumberOfNode = int(from.NumberOfNode.ValueInt64())
	to.NumberOfShard = int(from.NumberOfShard.ValueInt64())
	to.DomainName = from.DomainName.ValueString()
	to.MaintenanceEmail = from.MaintenanceEmail.ValueString()
	to.DayOfWeekMaintenance = int(from.DayOfWeekMaintenance.ValueInt64())
	to.TimeMaintenance = from.TimeMaintenance.ValueString()
	to.DataNodeType = dataNodeType{
		DataNode: dataNodeConfig{
			NodeType:     "data_node",
			NodeRam:      int(from.NodeRam.ValueInt64()),
			NodeCpu:      int(from.NodeCpu.ValueInt64()),
			FlavorId:     from.FlavorId.ValueString(),
			Flavor:       from.Flavor.ValueString(),
			DataDiskSize: int(from.DataDiskSize.ValueInt64()),
			NumberOfNode: countNode(
				from.TypeDb.ValueString(),
				int(from.MasterCount.ValueInt64()),
				int(from.WorkerCount.ValueInt64()),
				from.IsCluster.ValueString(),
			),
		},
	}
}

func countNodeClickhouse(workerCount int, isCluster string) int {
	if isCluster != "yes" {
		return workerCount
	}
	if workerCount == 1 {
		return 3
	}
	return workerCount * 2
}

func countNode(typeDb string, masterCount int, workerCount int, isCluster string) int {
	switch typeDb {
	case "clickhouse":
		return countNodeClickhouse(workerCount, isCluster)
	case "cassandra":
		return workerCount
	case "redis_sharding":
		return workerCount * 2
	default:
		return masterCount + workerCount
	}
}

// Check if the response contains an error
func (r *resourceDatabase) checkForError(a []byte) *diag2.ErrorDiagnostic {
	var re map[string]interface{}
	err := json.Unmarshal(a, &re)
	if err != nil {
		res := diag2.NewErrorDiagnostic("Error unmarshalling response", err.Error())
		return &res
	}
	if _, ok := re["error"]; ok {
		res := diag2.NewErrorDiagnostic("Response contained an error field", "Response body was "+string(a))
		return &res
	}
	return nil
}

type dataNodeConfig struct {
	NodeType     string `json:"node_type"`
	NodeRam      int    `json:"node_ram"`
	NodeCpu      int    `json:"node_cpu"`
	FlavorId     string `json:"flavor_id"`
	Flavor       string `json:"flavor"`
	DataDiskSize int    `json:"data_disk_size"`
	NumberOfNode int    `json:"number_of_node"`
}

type dataNodeType struct {
	DataNode dataNodeConfig `json:"data_node"`
}

type databaseJson struct {
	Id                   string       `json:"id,omitempty"`
	VpcId                string       `json:"vpc_id"`
	NetworkId            string       `json:"network_id"`
	VmNetwork            string       `json:"vm_network"`
	TypeConfig           string       `json:"type_config"`
	TypeDb               string       `json:"type_db"`
	Version              string       `json:"version"`
	VdcName              string       `json:"vdc_name"`
	IsCluster            string       `json:"is_cluster"`
	MasterCount          int          `json:"master_count"`
	WorkerCount          int          `json:"worker_count"`
	NodeCpu              int          `json:"node_cpu"`
	NodeCore             int          `json:"node_core"`
	NodeRam              int          `json:"node_ram"`
	DataDiskSize         int          `json:"data_disk_size"`
	ClusterName          string       `json:"cluster_name"`
	DatabaseName         string       `json:"database_name"`
	VhostName            string       `json:"vhost_name"`
	IsPublic             string       `json:"is_public"`
	AdminPassword        string       `json:"admin_password"`
	StorageProfile       string       `json:"storage_profile"`
	EdgeId               string       `json:"edge_id"`
	Edition              string       `json:"edition"`
	FlavorId             string       `json:"flavor_id"`
	IsOps                string       `json:"is_ops"`
	Flavor               string       `json:"flavor"`
	NumberOfNode         int          `json:"number_of_node"`
	NumberOfShard        int          `json:"number_of_shard"`
	DomainName           string       `json:"domain_name"`
	MaintenanceEmail     string       `json:"maintenance_email"`
	DayOfWeekMaintenance int          `json:"day_of_week_maintenance"`
	TimeMaintenance      string       `json:"time_maintenance"`
	DataNodeType         dataNodeType `json:"data_node_type"`
}

type databaseData struct {
	VpcId           string `json:"vpc_id"`
	OrgName         string `json:"org_name"`
	VcdUrl          string `json:"vcd_url"`
	NetworkId       string `json:"network_id"`
	VmNetwork       string `json:"vm_network"`
	StorageProfile  string `json:"storage_profile"`
	EdgeId          string `json:"edge_id"`
	Flavor          string `json:"flavor"`
	FlavorId        string `json:"flavor_id"`
	ClusterId       string `json:"cluster_id"`
	ClusterName     string `json:"cluster_name"`
	Version         string `json:"version"`
	TypeConfig      string `json:"type_config"`
	TypeDb          string `json:"type_db"`
	EngineDb        string `json:"engine_db"`
	PortDb          string `json:"port_db"`
	EndPoint        string `json:"end_point"`
	MasterCount     int    `json:"master_count"`
	WorkerCount     int    `json:"worker_count"`
	IsCluster       string `json:"is_cluster"`
	IsMonitor       bool   `json:"is_monitor"`
	IsBackup        bool   `json:"is_backup"`
	NodeCpu         int    `json:"node_cpu"`
	NodeCore        int    `json:"node_core"`
	NodeRam         int    `json:"node_ram"`
	DataDiskSize    int    `json:"data_disk_size"`
	IpPublic        string `json:"ip_public"`
	Status          string `json:"status"`
	DatabaseName    string `json:"database_name"`
	VhostName       string `json:"vhost_name"`
	IsPublic        string `json:"is_public"`
	IsOps           string `json:"is_ops"`
	AdminPassword   string `json:"admin_password"`
	SourceClusterId string `json:"source_cluster_id"`
	EngineEdition   string `json:"engine_edition"`
	NumberOfShard   int    `json:"number_of_shard"`
	IsNewVersion    bool   `json:"is_new_version"`
	CreatedAt       string `json:"created_at"`
	IsAlert         bool   `json:"is_alert"`
	IsAutoscaling   bool   `json:"is_autoscaling"`
}

type databaseNode struct {
	Total int64              `json:"total"`
	Items []databaseNodeItem `json:"items"`
}

type databaseNodeItem struct {
	Id           string  `json:"id"`
	Name         string  `json:"name"`
	ClusterName  string  `json:"cluster_name"`
	ClusterId    string  `json:"cluster_id"`
	VpcId        string  `json:"vpc_id"`
	VdcName      string  `json:"vdc_name"`
	VmwId        string  `json:"vmw_id"`
	Status       string  `json:"status"`
	Platform     string  `json:"platform"`
	OrgName      string  `json:"org_name"`
	IpAddress    string  `json:"ip_address"`
	IpPrivate    string  `json:"ip_private"`
	NetworkName  string  `json:"network_name"`
	DatabaseRole string  `json:"database_role"`
	GuestOs      *string `json:"guest_os"`
	NumberOfCpus int     `json:"number_of_cpus"`
	MemoryMb     int     `json:"memory_mb"`
	DataDiskSize int     `json:"data_disk_size"`
	IsDeployed   bool    `json:"is_deployed"`
	CreatedAt    string  `json:"created_at"`
	UpdatedAt    string  `json:"updated_at"`
}

// Response from API when requesting a database's detail
type databaseReadResponse struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Data    struct {
		Cluster databaseData `json:"cluster"`
		Node    databaseNode `json:"nodes"`
	} `json:"data,omitempty"`
}

type databaseCreateResponse struct {
	Message   string                     `json:"message"`
	Type      string                     `json:"type"`
	ErrorCode int                        `json:"error_code"`
	Data      databaseCreateResponseData `json:"data"`
}

// Response from API when creating a database
type databaseCreateResponseData struct {
	ClusterId      string `json:"cluster_id"`
	VpcId          string `json:"vpc_id"`
	NetworkId      string `json:"network_id"`
	VmNetwork      string `json:"vm_network"`
	TypeConfig     string `json:"type_config"`
	TypeDb         string `json:"type_db"`
	PortDb         string `json:"port_db"`
	Version        string `json:"version"`
	MasterCount    int    `json:"master_count"`
	WorkerCount    int    `json:"worker_count"`
	IsCluster      string `json:"is_cluster"`
	ClusterName    string `json:"cluster_name"`
	NodeCpu        int    `json:"node_cpu"`
	NodeCore       int    `json:"node_core"`
	NodeRam        int    `json:"node_ram"`
	DataDiskSize   int    `json:"data_disk_size"`
	VdcName        string `json:"vdc_name"`
	StorageProfile string `json:"storage_profile"`
	IsOps          string `json:"is_ops"`
	Flavor         string `json:"flavor"`
	FlavorId       string `json:"flavor_id"`
	NodeCount      int    `json:"node_count"`
	Status         string `json:"status"`
	Zone           string `json:"zone"`
	CreatedAt      string `json:"created_at"`
	UpdatedAt      string `json:"updated_at"`
}

// updateResources resizes compute/disk and changes the storage policy of an
// existing cluster in place, mirroring the portal's "resize_instance" and
// "change_iops" calls.
func (r *resourceDatabase) updateResources(ctx context.Context, plan, state *databaseResourceModel) error {
	// What the portal has now decides what is a change: the resize starts from it, never from the state.
	clusterId := state.Id.ValueString()
	a, err := r.dataBaseClient.sendGet(common.ApiPath.DatabaseGet(clusterId))
	if err != nil {
		return fmt.Errorf("failed reading cluster %s: %v", clusterId, err)
	}
	var d databaseReadResponse
	if err := json.Unmarshal(a, &d); err != nil {
		return fmt.Errorf("failed parsing cluster %s: %v", clusterId, err)
	}
	cluster := d.Data.Cluster
	aFlavorName := r.actualFlavorName(state.VpcId.ValueString(), state.IsOps.ValueString(), cluster.FlavorId, state.FlavorId.ValueString(), state.Flavor.ValueString())
	target := resizeTargetFor(plan, state, int64(cluster.NodeCpu), int64(cluster.NodeRam), int64(cluster.DataDiskSize), cluster.FlavorId, aFlavorName)

	// A resize never lowers cpu, ram or disk, whatever the plan said: the portal may have changed since.
	if target.changed && target.shrinks(int64(cluster.NodeCpu), int64(cluster.NodeRam), int64(cluster.DataDiskSize)) {
		return fmt.Errorf("resizing down is not supported: the cluster has cpu=%d ram=%d disk=%d on the portal, the resize asks for cpu=%d ram=%d disk=%d. "+
			"Set node_cpu, node_ram and data_disk_size to at least the values on the portal", cluster.NodeCpu, cluster.NodeRam, cluster.DataDiskSize, target.cpu, target.ram, target.disk)
	}

	computeChanged := target.changed
	policyChanged := !plan.StorageProfile.Equal(state.StorageProfile)
	if !computeChanged && !policyChanged {
		return nil
	}
	if computeChanged && policyChanged {
		return errors.New(mixedChangeMessage)
	}

	if computeChanged {
		// The portal sends the current policy along with the resize; it is not being changed here,
		// so a failed lookup must not block the resize.
		storageProfileId, err := r.resolveStoragePolicyId(state.VpcId.ValueString(), state.StorageProfile.ValueString())
		if err != nil {
			tflog.Warn(ctx, "Could not resolve current storage policy id, resizing without it: "+err.Error())
			storageProfileId = ""
		}
		body := map[string]interface{}{
			"vpc_id":             cluster.VpcId,
			"vcd_url":            cluster.VcdUrl,
			"vpc_name":           state.VdcName.ValueString(),
			"network_id":         cluster.NetworkId,
			"vm_network":         cluster.VmNetwork,
			"cluster_id":         clusterId,
			"cluster_name":       cluster.ClusterName,
			"version":            cluster.Version,
			"type_db":            cluster.TypeDb,
			"port_db":            cluster.PortDb,
			"flavor_id":          target.flavorId,
			"flavor":             target.flavor,
			"is_cluster":         cluster.IsCluster,
			"storage_profile":    state.StorageProfile.ValueString(),
			"storage_profile_id": storageProfileId,
			"new_disk":           target.disk,
			"new_cpu":            target.cpu,
			"new_ram":            target.ram,
			"current_disk":       int64(cluster.DataDiskSize),
			"current_cpu":        int64(cluster.NodeCpu),
			"current_ram":        int64(cluster.NodeRam),
			"node_type":          "data_node",
		}
		tflog.Info(ctx, fmt.Sprintf("Resize request: current(actual) cpu=%d ram=%d disk=%d -> new cpu=%d ram=%d disk=%d flavor=%s",
			cluster.NodeCpu, cluster.NodeRam, cluster.DataDiskSize, target.cpu, target.ram, target.disk, target.flavorId))
		if err := r.postUpdate(ctx, common.ApiPath.DatabaseResizeInstance(), body); err != nil {
			return err
		}
		if err := r.waitForCluster(ctx, clusterId, func(c databaseData) bool {
			return int64(c.NodeCpu) == target.cpu &&
				int64(c.NodeRam) == target.ram &&
				int64(c.DataDiskSize) == target.disk
		}); err != nil {
			return err
		}
	}

	if policyChanged {
		policyId, err := r.resolveStoragePolicyId(plan.VpcId.ValueString(), plan.StorageProfile.ValueString())
		if err != nil {
			return err
		}
		body := map[string]interface{}{
			"cluster_id":          clusterId,
			"storage_profile_id":  policyId,
			"storage_policy_name": plan.StorageProfile.ValueString(),
		}
		if err := r.postUpdate(ctx, common.ApiPath.DatabaseChangeIops(), body); err != nil {
			return err
		}
		if err := r.waitForCluster(ctx, clusterId, func(c databaseData) bool {
			return c.StorageProfile == plan.StorageProfile.ValueString()
		}); err != nil {
			return err
		}
	}
	return nil
}

func (r *resourceDatabase) postUpdate(ctx context.Context, path string, body map[string]interface{}) error {
	tflog.Info(ctx, "Calling path "+path)
	answer, err := r.dataBaseClient.sendPostForAnswer(path, body)
	if err != nil {
		return fmt.Errorf("failed calling path %s: status_code=%d, body=%s: %v",
			path, answer.StatusCode, truncateBody(answer.Body), err)
	}
	if diagErr := r.checkForError(answer.Body); diagErr != nil {
		return fmt.Errorf("%s: %s", diagErr.Summary(), diagErr.Detail())
	}
	return nil
}

// resolveStoragePolicyId finds the uuid of a storage policy by its name.
func (r *resourceDatabase) resolveStoragePolicyId(vpcId, name string) (string, error) {
	path := common.ApiPath.DatabaseStoragePolicies(vpcId)
	a, err := r.dataBaseClient.sendGet(path)
	if err != nil {
		return "", fmt.Errorf("failed calling path %s: %v", path, err)
	}
	type policy struct {
		Id   string `json:"id"`
		Name string `json:"name"`
	}
	var policies []policy
	var asList []policy
	if err := json.Unmarshal(a, &asList); err == nil {
		policies = asList
	} else {
		// The list may sit under "data" or another key; use the first array of objects found.
		var top map[string]json.RawMessage
		if err := json.Unmarshal(a, &top); err != nil {
			return "", fmt.Errorf("failed parsing storage policies: %v, body=%s", err, truncateBody(a))
		}
		for _, raw := range top {
			var l []policy
			if json.Unmarshal(raw, &l) == nil && len(l) > 0 {
				policies = l
				break
			}
		}
	}
	names := make([]string, 0, len(policies))
	for _, p := range policies {
		if strings.EqualFold(strings.TrimSpace(p.Name), strings.TrimSpace(name)) {
			return p.Id, nil
		}
		names = append(names, p.Name)
	}
	sort.Strings(names)
	return "", fmt.Errorf("storage policy %q not found in VPC %s. Supported policies: %s", name, vpcId, strings.Join(names, ", "))
}

// clusterPollInterval is how long waitForCluster waits between two reads. It is a variable so tests do not wait.
var clusterPollInterval = 10 * time.Second

// clusterSettled says whether a status is one a cluster rests in, as opposed to one it passes through
// (resizing, updating, ...).
func clusterSettled(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "running", "stopped", "warning":
		return true
	}
	return false
}

// waitForCluster polls the cluster until the requested change is visible on a settled cluster
// (running, stopped or warning). It fails on "failed" status, on timeout, and when the cluster went through
// a busy status (resizing...) and came back settled twice in a row without the change being visible:
// the portal finished without applying it.
func (r *resourceDatabase) waitForCluster(ctx context.Context, clusterId string, applied func(databaseData) bool) error {
	start := time.Now()
	sawBusy := false
	settledWithoutChange := 0
	for time.Since(start) < timeout {
		time.Sleep(clusterPollInterval)
		a, err := r.dataBaseClient.sendGet(common.ApiPath.DatabaseGet(clusterId))
		if err != nil {
			tflog.Warn(ctx, "Error polling cluster, retrying: "+err.Error())
			continue
		}
		var d databaseReadResponse
		if err := json.Unmarshal(a, &d); err != nil {
			continue
		}
		c := d.Data.Cluster
		tflog.Info(ctx, fmt.Sprintf("Waiting for cluster %s update: status=%s", clusterId, c.Status))
		if c.Status == "failed" {
			return fmt.Errorf("cluster %s entered failed status while updating", clusterId)
		}
		if !clusterSettled(c.Status) {
			if strings.TrimSpace(c.Status) != "" {
				sawBusy = true
			}
			settledWithoutChange = 0
			continue
		}
		if applied(c) {
			return nil
		}
		if sawBusy {
			settledWithoutChange++
			if settledWithoutChange >= 2 {
				return fmt.Errorf("cluster %s is %s again after the change, but the new values are not on the cluster: the portal did not apply it. "+
					"Check the cluster in the portal, then apply again", clusterId, c.Status)
			}
		}
	}
	return fmt.Errorf("timed out waiting for cluster %s update to finish", clusterId)
}

// ModifyPlan rejects, at plan time, a change to an attribute that is fixed after creation and an update that changes both compute/disk and the storage policy.
func (r *resourceDatabase) ModifyPlan(ctx context.Context, request resource.ModifyPlanRequest, response *resource.ModifyPlanResponse) {
	if request.Plan.Raw.IsNull() {
		return
	}
	var plan, state databaseResourceModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &plan)...)
	if response.Diagnostics.HasError() {
		return
	}
	for _, p := range validateAutoscaleConfig(&plan) {
		response.Diagnostics.AddAttributeError(path.Root(p.attr), p.summary, p.detail)
	}
	if request.State.Raw.IsNull() || response.Diagnostics.HasError() {
		return
	}
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	// The state holds what the portal returned on the refresh: warn about a value changed there that the plan sets back.
	applied, snapshotDiags := loadDriftSnapshot(ctx, request.Private)
	response.Diagnostics.Append(snapshotDiags...)
	addDriftWarnings(&response.Diagnostics, applied, databaseSnapshot(&state), databaseSnapshot(&plan))

	// Nothing here can be changed after creation. The state holds what the portal returned on the last
	// Read, so the message tells the user which value to put in the configuration.
	for _, c := range immutableChecks(&plan, &state) {
		if c.changed() {
			response.Diagnostics.AddAttributeError(path.Root(c.name),
				"Cannot change "+c.name,
				fmt.Sprintf("`%s` cannot be changed after creation; it may have been changed on the portal. Set it to `%s`. To create the cluster again, use `terraform apply -replace=...`.",
					c.name, attrText(c.state)))
		}
	}
	// The portal has no call Terraform uses to change these. The state holds what was set at creation (the portal
	// does not return them), so the message gives that value, except for the password.
	for _, c := range []struct {
		immutableCheck
		secret bool
	}{
		{immutableCheck{name: "maintenance_email", plan: plan.MaintenanceEmail, state: state.MaintenanceEmail}, false},
		{immutableCheck{name: "day_of_week_maintenance", plan: plan.DayOfWeekMaintenance, state: state.DayOfWeekMaintenance}, false},
		{immutableCheck{name: "time_maintenance", plan: plan.TimeMaintenance, state: state.TimeMaintenance}, false},
		{immutableCheck{name: "admin_password", plan: plan.AdminPassword, state: state.AdminPassword}, true},
	} {
		// After an import the state only has the masked password: there is nothing recorded to compare with.
		if !c.changed() || c.secret && state.AdminPassword.ValueString() == maskedPassword {
			continue
		}
		detail := fmt.Sprintf("`%s` cannot be changed by Terraform after the cluster is created: change it on the portal, then set it back to `%s` here, "+
			"which is the value Terraform recorded. To create the cluster again, use `terraform apply -replace=...`.", c.name, attrText(c.state))
		if c.secret {
			detail = "`admin_password` cannot be changed by Terraform after the cluster is created: change the password on the portal, " +
				"then set it back to the value Terraform recorded. To create the cluster again, use `terraform apply -replace=...`."
		}
		response.Diagnostics.AddAttributeError(path.Root(c.name), "Cannot change "+c.name, detail)
	}
	if response.Diagnostics.HasError() {
		return
	}

	// cpu, ram and disk: the configuration against what the portal has (autoscale on or off decides how).
	checkAutoscalePlan(&response.Diagnostics, &plan, &state)
	if response.Diagnostics.HasError() {
		return
	}

	// A state written before the actual_* attributes existed has none: the stored values stand in for them.
	aCpu, aRam, aDisk := actualOr(state.ActualNodeCpu, state.NodeCpu), actualOr(state.ActualNodeRam, state.NodeRam), actualOr(state.ActualDataDiskSize, state.DataDiskSize)
	target := resizeTargetFor(&plan, &state, aCpu, aRam, aDisk, state.ActualFlavorId.ValueString(), state.ActualFlavor.ValueString())
	computeChanged := target.changed
	policyChanged := !plan.StorageProfile.Equal(state.StorageProfile)
	if computeChanged && policyChanged {
		response.Diagnostics.AddError("Unsupported combined change", mixedChangeMessage)
		return
	}

	// actual_* only change when the cluster is resized, and only the ones the resize changes. The others keep their
	// value, so the plan does not list "(known after apply)" lines for every resource that has some other change.
	if !state.ActualNodeCpu.IsNull() && !state.ActualFlavorId.IsNull() {
		for _, k := range []struct {
			name string
			keep bool
			v    attr.Value
		}{
			{"actual_node_cpu", !computeChanged || target.cpu == aCpu, state.ActualNodeCpu},
			{"actual_node_ram", !computeChanged || target.ram == aRam, state.ActualNodeRam},
			{"actual_data_disk_size", !computeChanged || target.disk == aDisk, state.ActualDataDiskSize},
			{"actual_flavor_id", !computeChanged || target.flavorId == state.ActualFlavorId.ValueString(), state.ActualFlavorId},
			{"actual_flavor", !computeChanged || target.flavorId == state.ActualFlavorId.ValueString(), state.ActualFlavor},
		} {
			if k.keep {
				response.Diagnostics.Append(response.Plan.SetAttribute(ctx, path.Root(k.name), k.v)...)
			}
		}
	}

	// Fail at plan time when the requested storage policy does not exist in the VPC.
	if policyChanged && r.dataBaseClient != nil &&
		!plan.StorageProfile.IsUnknown() && !plan.VpcId.IsUnknown() {
		if _, err := r.resolveStoragePolicyId(plan.VpcId.ValueString(), plan.StorageProfile.ValueString()); err != nil {
			response.Diagnostics.AddAttributeError(path.Root("storage_profile"), "Invalid storage policy", err.Error())
		}
	}
}

// keepIfSameText returns the state value when the server value only differs in
// letter case or is empty, so a harmless format difference does not show up as
// a change on every plan.
func keepIfSameText(current types.String, fromServer string) types.String {
	if !current.IsNull() && !current.IsUnknown() &&
		(fromServer == "" || strings.EqualFold(current.ValueString(), fromServer)) {
		return current
	}
	return types.StringValue(fromServer)
}

// databaseSnapshot is the set of in-place values compared against the portal on every plan.
// Attributes that cannot be changed after creation are not tracked here: ModifyPlan fails the plan for them.
func databaseSnapshot(m *databaseResourceModel) driftSnapshot {
	return driftSnapshot{
		"storage_profile": m.StorageProfile.ValueString(),
	}
}

// immutableCheck pairs the planned and the stored value of an attribute that
// cannot be changed after the cluster is created.
type immutableCheck struct {
	name  string
	plan  attr.Value
	state attr.Value
	// ignoreCase is set for values the server may return in another letter case.
	ignoreCase bool
}

// changed reports whether the plan asks for a different value than the state.
// A null or unknown state (after an import) and an unknown plan are not changes.
func (c immutableCheck) changed() bool {
	if c.state.IsNull() || c.state.IsUnknown() || c.plan.IsUnknown() {
		return false
	}
	if c.ignoreCase {
		p, pok := c.plan.(types.String)
		s, sok := c.state.(types.String)
		if pok && sok {
			return !strings.EqualFold(p.ValueString(), s.ValueString())
		}
	}
	return !c.plan.Equal(c.state)
}

// immutableChecks lists the 21 attributes that cannot be changed after creation.
func immutableChecks(plan, state *databaseResourceModel) []immutableCheck {
	return []immutableCheck{
		{name: "vpc_id", plan: plan.VpcId, state: state.VpcId},
		{name: "network_id", plan: plan.NetworkId, state: state.NetworkId},
		{name: "vm_network", plan: plan.VmNetwork, state: state.VmNetwork},
		{name: "type_config", plan: plan.TypeConfig, state: state.TypeConfig},
		{name: "type_db", plan: plan.TypeDb, state: state.TypeDb},
		{name: "version", plan: plan.Version, state: state.Version},
		{name: "vdc_name", plan: plan.VdcName, state: state.VdcName, ignoreCase: true},
		{name: "is_cluster", plan: plan.IsCluster, state: state.IsCluster},
		{name: "master_count", plan: plan.MasterCount, state: state.MasterCount},
		{name: "worker_count", plan: plan.WorkerCount, state: state.WorkerCount},
		{name: "node_core", plan: plan.NodeCore, state: state.NodeCore},
		{name: "cluster_name", plan: plan.ClusterName, state: state.ClusterName},
		{name: "database_name", plan: plan.DatabaseName, state: state.DatabaseName},
		{name: "vhost_name", plan: plan.VhostName, state: state.VhostName},
		{name: "is_public", plan: plan.IsPublic, state: state.IsPublic},
		{name: "edge_id", plan: plan.EdgeId, state: state.EdgeId},
		{name: "edition", plan: plan.Edition, state: state.Edition, ignoreCase: true},
		{name: "is_ops", plan: plan.IsOps, state: state.IsOps},
		{name: "number_of_node", plan: plan.NumberOfNode, state: state.NumberOfNode},
		{name: "number_of_shard", plan: plan.NumberOfShard, state: state.NumberOfShard},
		{name: "domain_name", plan: plan.DomainName, state: state.DomainName},
	}
}

// attrText renders a value for an error message without the quotes types.String adds.
func attrText(v attr.Value) string {
	if s, ok := v.(types.String); ok {
		return s.ValueString()
	}
	return v.String()
}

// yesNoValidator only accepts "yes" or "no" (known values only, so a value set by a variable still plans).
type yesNoValidator struct{}

func (yesNoValidator) Description(context.Context) string {
	return "value must be `yes` or `no`"
}

func (v yesNoValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (yesNoValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if v := req.ConfigValue.ValueString(); v != "yes" && v != "no" {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid is_cluster",
			fmt.Sprintf("is_cluster must be \"yes\" or \"no\", got %q.", v))
	}
}
