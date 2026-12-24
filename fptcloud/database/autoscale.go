package fptcloud_database

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	common "terraform-provider-fptcloud/commons"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

// Vertical Scaling (autoscale) of a database cluster.
//
// The portal grows a cluster by itself: storage (the disk grows by a percentage) and compute (the cluster moves to a
// bigger flavor, so node_cpu and node_ram change). The attributes below tell Terraform whether autoscale is on and how
// it is set up. An attribute left out of the configuration is not managed by Terraform.
//
//	is_autoscaling                                                  autoscale on (true) or off
//	autoscale_flavor_list, cpu_threshold, ram_threshold, tracing_interval   compute scaling (all four, or none)
//	storage_threshold, storage_scale                                storage scaling (both, or none)
//
// The actual_* attributes always hold what the portal has now.

// ---- rules for cpu, ram and disk ----

// sizeOutcome is how the size on the portal (actual) compares with the size in the configuration.
type sizeOutcome int

const (
	// sizeInSync: equal, nothing to do.
	sizeInSync sizeOutcome = iota
	// sizeBelowConfig: the portal has less than the configuration asks for: Terraform changes it in place.
	sizeBelowConfig
	// sizeAutoscaled: the portal has more and autoscale is on: only a warning, nothing is changed.
	sizeAutoscaled
	// sizeResizedOnPortal: the portal has more and autoscale is off: the plan is blocked until the configuration is updated.
	sizeResizedOnPortal
)

func classifySize(actual, config int64, autoscaleOn bool) sizeOutcome {
	switch {
	case actual == config:
		return sizeInSync
	case actual < config:
		return sizeBelowConfig
	case autoscaleOn:
		return sizeAutoscaled
	default:
		return sizeResizedOnPortal
	}
}

// effectiveSize is the size sent to the portal with a resize: a size autoscale already raised is kept, never
// lowered by a resize of another value.
func effectiveSize(actual, config int64, autoscaleOn bool) int64 {
	if classifySize(actual, config, autoscaleOn) == sizeAutoscaled {
		return actual
	}
	return config
}

// keepAppliedSize says whether Read keeps the size Terraform applied instead of the (bigger) size on the portal,
// so that the plan has no change. Only while autoscale is on, and only for a size that grew.
func keepAppliedSize(applied types.Int64, actual int64, autoscaleOn bool) bool {
	return autoscaleOn && !applied.IsNull() && !applied.IsUnknown() && applied.ValueInt64() > 0 && actual > applied.ValueInt64()
}

// ---- what the configuration says ----

func (m *databaseResourceModel) computeKeys() []types.Int64 {
	return []types.Int64{m.CpuThreshold, m.RamThreshold, m.TracingInterval}
}

func (m *databaseResourceModel) computeKeyCount() int {
	n := 0
	if !m.AutoscaleFlavorList.IsNull() {
		n++
	}
	for _, v := range m.computeKeys() {
		if !v.IsNull() {
			n++
		}
	}
	return n
}

func (m *databaseResourceModel) storageKeyCount() int {
	n := 0
	for _, v := range []types.Int64{m.StorageThreshold, m.StorageScale} {
		if !v.IsNull() {
			n++
		}
	}
	return n
}

// computeConfigured: all four compute keys are set. storageConfigured: both storage keys are set.
func (m *databaseResourceModel) computeConfigured() bool { return m.computeKeyCount() == 4 }
func (m *databaseResourceModel) storageConfigured() bool { return m.storageKeyCount() == 2 }

// autoscaleOn is true only for is_autoscaling = true; null and false are off.
func (m *databaseResourceModel) autoscaleOn() bool { return m.IsAutoscaling.ValueBool() }

// computeScaleOn / storageScaleOn: autoscale is on and that kind of scaling is configured.
func (m *databaseResourceModel) computeScaleOn() bool {
	return m.autoscaleOn() && m.computeConfigured()
}
func (m *databaseResourceModel) storageScaleOn() bool {
	return m.autoscaleOn() && m.storageConfigured()
}

type attrProblem struct {
	attr, summary, detail string
}

var (
	allowedThresholds = []int64{50, 60, 70, 80, 85, 90, 91, 92, 93, 94, 95, 96, 97, 98, 99, 100}
	allowedIntervals  = []int64{5, 10, 15}
)

func inInts(v int64, list []int64) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func intsText(list []int64) string {
	parts := make([]string, len(list))
	for i, v := range list {
		parts[i] = fmt.Sprint(v)
	}
	return strings.Join(parts, ", ")
}

// validateAutoscaleConfig checks the autoscale attributes of a configuration, at plan time.
func validateAutoscaleConfig(m *databaseResourceModel) []attrProblem {
	var out []attrProblem
	add := func(attr, summary, detail string) { out = append(out, attrProblem{attr, summary, detail}) }

	nc, ns := m.computeKeyCount(), m.storageKeyCount()
	if nc != 0 && nc != 4 {
		add("autoscale_flavor_list", "Incomplete compute autoscale",
			"`autoscale_flavor_list`, `cpu_threshold`, `ram_threshold` and `tracing_interval` must all be set, or none of them (a missing one means compute autoscale is off).")
	}
	if ns != 0 && ns != 2 {
		add("storage_threshold", "Incomplete storage autoscale",
			"`storage_threshold` and `storage_scale` must both be set, or neither (a missing one means storage autoscale is off).")
	}
	if (nc != 0 || ns != 0) && !m.IsAutoscaling.IsUnknown() && !m.autoscaleOn() {
		add("is_autoscaling", "Autoscale is not turned on",
			"compute/storage autoscale is set but `is_autoscaling` is not `true`. Set `is_autoscaling = true`, or remove the autoscale settings.")
	}
	if m.autoscaleOn() && nc == 0 && ns == 0 {
		add("is_autoscaling", "Nothing to autoscale",
			"`is_autoscaling = true` needs compute settings (`autoscale_flavor_list`, `cpu_threshold`, `ram_threshold`, `tracing_interval`), storage settings (`storage_threshold`, `storage_scale`), or both.")
	}
	check := func(attr string, v types.Int64, ok bool, allowed string) {
		if !v.IsNull() && !v.IsUnknown() && !ok {
			add(attr, "Invalid "+attr, fmt.Sprintf("`%s` = %d is not allowed. Allowed: %s.", attr, v.ValueInt64(), allowed))
		}
	}
	check("cpu_threshold", m.CpuThreshold, inInts(m.CpuThreshold.ValueInt64(), allowedThresholds), intsText(allowedThresholds))
	check("ram_threshold", m.RamThreshold, inInts(m.RamThreshold.ValueInt64(), allowedThresholds), intsText(allowedThresholds))
	check("tracing_interval", m.TracingInterval, inInts(m.TracingInterval.ValueInt64(), allowedIntervals), intsText(allowedIntervals))
	st := m.StorageThreshold.ValueInt64()
	check("storage_threshold", m.StorageThreshold, st >= 50 && st <= 80 && st%5 == 0, "50 to 80, step 5")
	sc := m.StorageScale.ValueInt64()
	check("storage_scale", m.StorageScale, sc >= 10 && sc <= 100 && sc%10 == 0, "10 to 100, step 10")
	return out
}

// problemsTurningOff returns what blocks turning autoscale (or one kind of it) off: cpu, ram and disk in the
// configuration must first be equal to what the portal has.
func problemsTurningOff(plan, state *databaseResourceModel) []attrProblem {
	var out []attrProblem
	wasOn := state.autoscaleOn()
	cpuRam := func() bool {
		return plan.NodeCpu.ValueInt64() == state.ActualNodeCpu.ValueInt64() && plan.NodeRam.ValueInt64() == state.ActualNodeRam.ValueInt64()
	}
	disk := func() bool { return plan.DataDiskSize.ValueInt64() == state.ActualDataDiskSize.ValueInt64() }
	need := func(what string) attrProblem {
		return attrProblem{"is_autoscaling", "Update the sizes before turning autoscale off",
			fmt.Sprintf("%s the portal has: node_cpu = %d, node_ram = %d, data_disk_size = %d (see the `actual_*` attributes). "+
				"Set them in the configuration to equal values, so that nothing is lost when autoscale stops, then apply again.",
				what, state.ActualNodeCpu.ValueInt64(), state.ActualNodeRam.ValueInt64(), state.ActualDataDiskSize.ValueInt64())}
	}
	if wasOn && !plan.autoscaleOn() {
		if !cpuRam() || !disk() {
			out = append(out, need("To turn autoscale off, node_cpu, node_ram and data_disk_size must equal what"))
		}
		return out
	}
	if wasOn && plan.autoscaleOn() {
		if state.computeConfigured() && !plan.computeConfigured() && !cpuRam() {
			out = append(out, need("To turn compute autoscale off, node_cpu and node_ram must equal what"))
		}
		if state.storageConfigured() && !plan.storageConfigured() && !disk() {
			out = append(out, need("To turn storage autoscale off, data_disk_size must equal what"))
		}
	}
	return out
}

// ---- what the portal says ----

type portalAutoscale struct {
	On bool

	ComputeOn bool
	Flavors   string
	Cpu, Ram  int64
	Interval  int64

	StorageRow   bool // the portal has a storage autoscale record (maybe empty): it is updated, not created
	StorageOn    bool
	StorageThr   int64
	StorageScale int64
}

func intPtr(p *int64) int64 {
	if p == nil {
		return 0
	}
	return *p
}

// flavorSet normalizes a comma separated list of flavor ids, so two lists compare equal in any order.
func flavorSet(list string) []string {
	var out []string
	for _, f := range strings.Split(list, ",") {
		if f = strings.TrimSpace(f); f != "" {
			out = append(out, f)
		}
	}
	sort.Strings(out)
	return out
}

func sameFlavors(a, b string) bool {
	x, y := flavorSet(a), flavorSet(b)
	if len(x) != len(y) {
		return false
	}
	for i := range x {
		if x[i] != y[i] {
			return false
		}
	}
	return true
}

// readPortalAutoscale reads the autoscale state of a cluster from the portal. Compute is on when the portal
// has cpu_threshold, ram_threshold and tracing_interval for it; storage when it has storage_threshold and storage_scale.
func (r *resourceDatabase) readPortalAutoscale(clusterId string) (*portalAutoscale, error) {
	out := &portalAutoscale{}

	a, err := r.dataBaseClient.sendGet(common.ApiPath.DatabaseGet(clusterId))
	if err != nil {
		return nil, fmt.Errorf("failed reading cluster %s: %v", clusterId, err)
	}
	var detail databaseReadResponse
	if err := json.Unmarshal(a, &detail); err != nil {
		return nil, fmt.Errorf("failed parsing cluster %s: %v", clusterId, err)
	}
	out.On = detail.Data.Cluster.IsAutoscaling

	a, err = r.dataBaseClient.sendGet(common.ApiPath.DatabaseComputeScaleGet(clusterId))
	if err != nil {
		return nil, fmt.Errorf("failed reading compute autoscale of %s: %v", clusterId, err)
	}
	var compute struct {
		Data *struct {
			Flavors  string `json:"autoscale_flavor_list"`
			Cpu      *int64 `json:"cpu_threshold"`
			Ram      *int64 `json:"ram_threshold"`
			Interval *int64 `json:"tracing_interval"`
		} `json:"data"`
	}
	if err := json.Unmarshal(a, &compute); err != nil {
		return nil, fmt.Errorf("failed parsing compute autoscale of %s: %v", clusterId, err)
	}
	if d := compute.Data; d != nil && d.Cpu != nil && d.Ram != nil && d.Interval != nil {
		out.ComputeOn = true
		out.Flavors, out.Cpu, out.Ram, out.Interval = d.Flavors, *d.Cpu, *d.Ram, *d.Interval
	}

	a, err = r.dataBaseClient.sendGet(common.ApiPath.DatabaseStorageScaleGet(clusterId))
	if err != nil {
		return nil, fmt.Errorf("failed reading storage autoscale of %s: %v", clusterId, err)
	}
	var storage struct {
		Data *struct {
			Threshold *int64 `json:"storage_threshold"`
			Scale     *int64 `json:"storage_scale"`
		} `json:"data"`
	}
	if err := json.Unmarshal(a, &storage); err != nil {
		return nil, fmt.Errorf("failed parsing storage autoscale of %s: %v", clusterId, err)
	}
	out.StorageRow = storage.Data != nil
	if d := storage.Data; d != nil && d.Threshold != nil && d.Scale != nil {
		out.StorageOn = true
		out.StorageThr, out.StorageScale = *d.Threshold, *d.Scale
	}
	return out, nil
}

// refreshAutoscaleState copies the autoscale settings of the portal into the state, for the attributes the
// state manages (the ones set in the configuration). Attributes left out of the configuration stay null.
func (r *resourceDatabase) refreshAutoscaleState(clusterId string, state *databaseResourceModel) error {
	if state.IsAutoscaling.IsNull() && state.computeKeyCount() == 0 && state.storageKeyCount() == 0 {
		return nil
	}
	p, err := r.readPortalAutoscale(clusterId)
	if err != nil {
		return err
	}
	if !state.IsAutoscaling.IsNull() {
		state.IsAutoscaling = types.BoolValue(p.On)
	}
	if state.computeKeyCount() > 0 {
		if p.ComputeOn {
			if state.AutoscaleFlavorList.IsNull() || !sameFlavors(state.AutoscaleFlavorList.ValueString(), p.Flavors) {
				state.AutoscaleFlavorList = types.StringValue(p.Flavors)
			}
			state.CpuThreshold = types.Int64Value(p.Cpu)
			state.RamThreshold = types.Int64Value(p.Ram)
			state.TracingInterval = types.Int64Value(p.Interval)
		} else {
			state.AutoscaleFlavorList = types.StringNull()
			state.CpuThreshold, state.RamThreshold, state.TracingInterval = types.Int64Null(), types.Int64Null(), types.Int64Null()
		}
	}
	if state.storageKeyCount() > 0 {
		if p.StorageOn {
			state.StorageThreshold, state.StorageScale = types.Int64Value(p.StorageThr), types.Int64Value(p.StorageScale)
		} else {
			state.StorageThreshold, state.StorageScale = types.Int64Null(), types.Int64Null()
		}
	}
	return nil
}

// postAutoscale posts a request of the autoscale APIs. Besides HTTP errors, they answer with an error_code
// and a message (type "warning" or "error") that must fail the apply.
func (r *resourceDatabase) postAutoscale(ctx context.Context, path string, body map[string]interface{}) error {
	tflog.Info(ctx, "Calling path "+path)
	answer, err := r.dataBaseClient.sendPostForAnswer(path, body)
	if err != nil {
		return fmt.Errorf("failed calling path %s: status_code=%d, body=%s: %v", path, answer.StatusCode, truncateBody(answer.Body), err)
	}
	var resp struct {
		ErrorCode json.Number `json:"error_code"`
		Type      string      `json:"type"`
		Message   string      `json:"message"`
	}
	if err := json.Unmarshal(answer.Body, &resp); err == nil {
		if code := resp.ErrorCode.String(); code != "" && code != "0" || strings.EqualFold(resp.Type, "error") {
			return fmt.Errorf("%s failed: %s (error_code %s)", path, resp.Message, resp.ErrorCode.String())
		}
	}
	tflog.Info(ctx, "Autoscale call done: "+path+": "+truncateBody(answer.Body))
	return nil
}

// ensureScalingNotification makes sure the cluster has an enabled email notification for Vertical Scaling:
// the portal refuses to turn autoscale on without one.
func (r *resourceDatabase) ensureScalingNotification(ctx context.Context, clusterId, fallbackEmail string) error {
	a, err := r.dataBaseClient.sendGet(common.ApiPath.DatabaseAlertList(clusterId))
	if err != nil {
		return fmt.Errorf("failed reading notifications of %s: %v", clusterId, err)
	}
	var list struct {
		Data []struct {
			AlertType    string      `json:"alert_type"`
			AlertService string      `json:"alert_service"`
			Receive      string      `json:"alert_receive_list"`
			Status       json.Number `json:"status"`
		} `json:"data"`
	}
	if err := json.Unmarshal(a, &list); err != nil {
		return fmt.Errorf("failed parsing notifications of %s: %v", clusterId, err)
	}
	receive, exists := "", false
	for _, n := range list.Data {
		if n.AlertService == "vertical_scaling" && n.AlertType == "email" {
			if n.Status.String() == "1" {
				return nil
			}
			receive, exists = n.Receive, true
		}
	}
	if strings.TrimSpace(receive) == "" {
		receive = strings.TrimSpace(fallbackEmail)
	}
	if receive == "" {
		return fmt.Errorf("cluster %s has no notification email for Vertical Scaling and maintenance_email is empty: the portal needs one to turn autoscale on", clusterId)
	}
	path := common.ApiPath.DatabaseAlertCreate()
	if exists {
		path = common.ApiPath.DatabaseAlertUpdate()
	}
	return r.postAutoscale(ctx, path, map[string]interface{}{
		"cluster_id": clusterId, "alert_type": "email", "alert_service": "vertical_scaling",
		"alert_receive_list": receive, "current_cpu_threshold": 0, "current_ram_threshold": 0, "current_disk_threshold": 0, "status": 1,
	})
}

// applyAutoscale makes the portal match the autoscale settings of the plan. prior is the state before the
// change, or nil on create. A part that is already on the portal as asked is imported as it is: no call is made.
func (r *resourceDatabase) applyAutoscale(ctx context.Context, clusterId string, plan, prior *databaseResourceModel) error {
	p, err := r.readPortalAutoscale(clusterId)
	if err != nil {
		return err
	}
	wasManaged := prior != nil && (prior.autoscaleOn() || prior.computeConfigured() || prior.storageConfigured())

	if !plan.autoscaleOn() {
		explicitOff := !plan.IsAutoscaling.IsNull() && !plan.IsAutoscaling.IsUnknown()
		if p.On && (explicitOff || wasManaged) {
			tflog.Info(ctx, "Turning autoscale off")
			return r.postAutoscale(ctx, common.ApiPath.DatabaseActiveAutoscaling(), map[string]interface{}{"cluster_id": clusterId, "is_autoscaling": false})
		}
		return nil
	}

	if !p.On {
		if err := r.ensureScalingNotification(ctx, clusterId, plan.MaintenanceEmail.ValueString()); err != nil {
			return err
		}
		tflog.Info(ctx, "Turning autoscale on")
		if err := r.postAutoscale(ctx, common.ApiPath.DatabaseActiveAutoscaling(), map[string]interface{}{"cluster_id": clusterId, "is_autoscaling": true}); err != nil {
			return err
		}
	}

	switch {
	case plan.computeConfigured():
		if p.ComputeOn && sameFlavors(p.Flavors, plan.AutoscaleFlavorList.ValueString()) && p.Cpu == plan.CpuThreshold.ValueInt64() &&
			p.Ram == plan.RamThreshold.ValueInt64() && p.Interval == plan.TracingInterval.ValueInt64() {
			tflog.Info(ctx, "Compute autoscale is already on the portal as configured: imported")
		} else if err := r.postAutoscale(ctx, common.ApiPath.DatabaseComputeScaleSet(), map[string]interface{}{
			"cluster_id": clusterId, "autoscale_flavor_list": plan.AutoscaleFlavorList.ValueString(),
			"cpu_threshold": plan.CpuThreshold.ValueInt64(), "ram_threshold": plan.RamThreshold.ValueInt64(), "tracing_interval": plan.TracingInterval.ValueInt64(),
		}); err != nil {
			return err
		}
	case prior != nil && prior.computeConfigured() && p.ComputeOn:
		if err := r.postAutoscale(ctx, common.ApiPath.DatabaseDisableCompute(), map[string]interface{}{"cluster_id": clusterId}); err != nil {
			return err
		}
	}

	switch {
	case plan.storageConfigured():
		body := map[string]interface{}{
			"cluster_id": clusterId, "cluster_name": plan.ClusterName.ValueString(),
			"storage_threshold": plan.StorageThreshold.ValueInt64(), "storage_scale": plan.StorageScale.ValueInt64(),
		}
		if p.StorageOn && p.StorageThr == plan.StorageThreshold.ValueInt64() && p.StorageScale == plan.StorageScale.ValueInt64() {
			tflog.Info(ctx, "Storage autoscale is already on the portal as configured: imported")
		} else {
			path := common.ApiPath.DatabaseStorageScaleCreate()
			if p.StorageRow {
				path = common.ApiPath.DatabaseStorageScaleUpdate()
			}
			if err := r.postAutoscale(ctx, path, body); err != nil {
				return err
			}
		}
	case prior != nil && prior.storageConfigured() && p.StorageOn:
		if err := r.postAutoscale(ctx, common.ApiPath.DatabaseDisableStorage(), map[string]interface{}{"cluster_id": clusterId}); err != nil {
			return err
		}
	}
	return nil
}

// ---- resize target ----

// resizeTarget is what a resize sends to the portal, and whether a resize is needed at all.
type resizeTarget struct {
	cpu, ram, disk int64
	flavorId       string
	flavor         string
	changed        bool
}

// resizeTargetFor works out the resize for a plan, from what the portal has now (actual*). A size autoscale
// already raised is kept, so a resize of another value does not lower it. When cpu and ram stay as they are on the
// portal, the flavor of the portal stays too.
func resizeTargetFor(plan, state *databaseResourceModel, aCpu, aRam, aDisk int64, aFlavorId, aFlavor string) resizeTarget {
	t := resizeTarget{
		cpu:  effectiveSize(aCpu, plan.NodeCpu.ValueInt64(), plan.computeScaleOn()),
		ram:  effectiveSize(aRam, plan.NodeRam.ValueInt64(), plan.computeScaleOn()),
		disk: effectiveSize(aDisk, plan.DataDiskSize.ValueInt64(), plan.storageScaleOn()),
	}
	keptCompute := plan.computeScaleOn() && (aCpu > plan.NodeCpu.ValueInt64() || aRam > plan.NodeRam.ValueInt64())
	if t.cpu == aCpu && t.ram == aRam && aFlavorId != "" {
		t.flavorId, t.flavor = aFlavorId, aFlavor
	} else {
		t.flavorId, t.flavor = plan.FlavorId.ValueString(), plan.Flavor.ValueString()
	}
	flavorChange := aFlavorId != "" && !plan.FlavorId.IsNull() && !plan.FlavorId.IsUnknown() && plan.FlavorId.ValueString() != aFlavorId && !keptCompute
	t.changed = t.cpu != aCpu || t.ram != aRam || t.disk != aDisk || flavorChange
	return t
}

// ---- flavor name ----

var flavorNames sync.Map // "vpc|flavor id" -> name

// actualFlavorName is the name of the flavor the portal has (actualId). The configuration's flavor is used when it
// is the same flavor; otherwise the name is looked up in the flavor list of the VPC. "" when it is not found.
func (r *resourceDatabase) actualFlavorName(vpcId, isOps, actualId, configId, configName string) string {
	if actualId == "" {
		return ""
	}
	if actualId == configId && configName != "" {
		return configName
	}
	if v, ok := flavorNames.Load(vpcId + "|" + actualId); ok {
		return v.(string)
	}
	if r.dataBaseClient == nil {
		return ""
	}
	modes := []string{"yes", "no"}
	if isOps == "yes" || isOps == "no" {
		modes = []string{isOps}
	}
	for _, mode := range modes {
		a, err := r.dataBaseClient.sendGet(common.ApiPath.DatabaseFlavor(vpcId, mode))
		if err != nil {
			continue
		}
		var list struct {
			Data []struct {
				Id   string `json:"flavor_id"`
				Name string `json:"flavor_name"`
			} `json:"data"`
		}
		if json.Unmarshal(a, &list) != nil {
			continue
		}
		for _, f := range list.Data {
			if f.Id == actualId {
				flavorNames.Store(vpcId+"|"+actualId, f.Name)
				return f.Name
			}
		}
	}
	return ""
}

// ---- plan checks ----

// checkAutoscalePlan adds the plan errors and warnings for the autoscale rules, comparing the configuration
// with what the portal has (the actual_* attributes of the state).
func checkAutoscalePlan(diags *diag.Diagnostics, plan, state *databaseResourceModel) {
	for _, p := range problemsTurningOff(plan, state) {
		diags.AddAttributeError(path.Root(p.attr), p.summary, p.detail)
	}
	if diags.HasError() {
		return
	}
	// The portal needs the flavor the cluster will have among the flavors it may scale to.
	if plan.computeScaleOn() && !plan.AutoscaleFlavorList.IsUnknown() && state.ActualFlavorId.ValueString() != "" {
		target := resizeTargetFor(plan, state, actualOr(state.ActualNodeCpu, state.NodeCpu), actualOr(state.ActualNodeRam, state.NodeRam),
			actualOr(state.ActualDataDiskSize, state.DataDiskSize), state.ActualFlavorId.ValueString(), state.ActualFlavor.ValueString())
		if !inFlavors(plan.AutoscaleFlavorList.ValueString(), target.flavorId) {
			diags.AddAttributeError(path.Root("autoscale_flavor_list"), "autoscale_flavor_list must include the cluster's flavor",
				fmt.Sprintf("The cluster will have flavor %s (%s), which is not in `autoscale_flavor_list`. Add it to the list.", target.flavorId, target.flavor))
			return
		}
	}
	for _, c := range []struct {
		name    string
		config  types.Int64
		actual  types.Int64
		applied types.Int64 // the value of the configuration at the last apply
		on      bool
		what    string
	}{
		{"node_cpu", plan.NodeCpu, state.ActualNodeCpu, state.NodeCpu, plan.computeScaleOn(), "CPU"},
		{"node_ram", plan.NodeRam, state.ActualNodeRam, state.NodeRam, plan.computeScaleOn(), "RAM"},
		{"data_disk_size", plan.DataDiskSize, state.ActualDataDiskSize, state.DataDiskSize, plan.storageScaleOn(), "disk"},
	} {
		if c.config.IsNull() || c.config.IsUnknown() || c.actual.IsNull() || c.actual.IsUnknown() {
			continue
		}
		cfg, act := c.config.ValueInt64(), c.actual.ValueInt64()
		// Lowering a value in the configuration is a resize down: never allowed, with autoscale on or off.
		if !c.applied.IsNull() && !c.applied.IsUnknown() && cfg < c.applied.ValueInt64() {
			diags.AddAttributeError(path.Root(c.name), fmt.Sprintf("Cannot reduce %s", c.name),
				fmt.Sprintf("`%s` was lowered from %d to %d, which would resize the %s down. Reducing resources is not supported (the cluster has %d on the portal). "+
					"Set `%s` to at least %d.", c.name, c.applied.ValueInt64(), cfg, c.what, act, c.name, act))
			continue
		}
		switch classifySize(act, cfg, c.on) {
		case sizeAutoscaled:
			diags.AddAttributeWarning(path.Root(c.name), fmt.Sprintf("%s was raised by autoscale", c.name),
				fmt.Sprintf("The %s was scaled up by autoscale to %d on the portal; `%s` in the configuration is %d. Nothing is changed. "+
					"Update `%s` to %d soon, so the configuration matches the portal.", c.what, act, c.name, cfg, c.name, act))
		case sizeResizedOnPortal:
			diags.AddAttributeError(path.Root(c.name), fmt.Sprintf("%s was resized on the portal", c.name),
				fmt.Sprintf("The %s was resized on the portal to %d, but `%s` in the configuration is %d (autoscale is off, so Terraform would shrink it). "+
					"Update `%s` to %d so the configuration matches the portal, then apply again.", c.what, act, c.name, cfg, c.name, act))
		}
	}
}

// actualOr returns v, or fallback when v has no value.
func actualOr(v, fallback types.Int64) int64 {
	if v.IsNull() || v.IsUnknown() {
		return fallback.ValueInt64()
	}
	return v.ValueInt64()
}

func inFlavors(list, id string) bool {
	for _, f := range flavorSet(list) {
		if f == id {
			return true
		}
	}
	return false
}

// shrinks reports whether a resize would lower cpu, ram or disk below what the portal has now.
func (t resizeTarget) shrinks(aCpu, aRam, aDisk int64) bool {
	return t.cpu < aCpu || t.ram < aRam || t.disk < aDisk
}

// waitClusterReady waits until a new cluster has all its nodes and is running. While the portal is still
// provisioning, reading the cluster fails now and then (for example a 400 from the detail call): that is retried
// until the timeout. A cluster that went to "failed" stops the wait.
func (r *resourceDatabase) waitClusterReady(ctx context.Context, clusterId string, vpcId types.String) error {
	deadline := time.Now().Add(timeout)
	for {
		synced := databaseResourceModel{VpcId: vpcId}
		err := r.internalRead(ctx, clusterId, &synced)
		if err == nil {
			break
		}
		if strings.Contains(err.Error(), "Server error") || time.Now().After(deadline) {
			return err
		}
		tflog.Info(ctx, "Cluster is not readable yet, retrying: "+err.Error())
		time.Sleep(clusterPollInterval)
	}
	return r.waitForCluster(ctx, clusterId, func(c databaseData) bool { return true })
}
