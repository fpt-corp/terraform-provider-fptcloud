package fptcloud_database

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/stretchr/testify/require"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/assert"
)

func n(v int64) types.Int64 { return types.Int64Value(v) }

func TestClassifySize(t *testing.T) {
	cases := []struct {
		name            string
		actual, config  int64
		autoscale       bool
		want            sizeOutcome
		wantEffectiveTo int64
	}{
		{"equal", 100, 100, true, sizeInSync, 100},
		{"equal, autoscale off", 100, 100, false, sizeInSync, 100},
		{"portal below config: update in place", 90, 100, true, sizeBelowConfig, 100},
		{"portal below config, autoscale off", 90, 100, false, sizeBelowConfig, 100},
		{"portal above config, autoscale on: warning", 110, 100, true, sizeAutoscaled, 110},
		{"portal above config, autoscale off: blocked", 110, 100, false, sizeResizedOnPortal, 100},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			assert.Equal(t, c.want, classifySize(c.actual, c.config, c.autoscale))
			assert.Equal(t, c.wantEffectiveTo, effectiveSize(c.actual, c.config, c.autoscale))
		})
	}
}

func TestKeepAppliedSize(t *testing.T) {
	assert.True(t, keepAppliedSize(n(100), 110, true))
	assert.False(t, keepAppliedSize(n(100), 110, false), "autoscale off: the portal size is what it is")
	assert.False(t, keepAppliedSize(n(100), 100, true))
	assert.False(t, keepAppliedSize(n(100), 90, true), "smaller on the portal: Terraform updates it in place")
	assert.False(t, keepAppliedSize(types.Int64Null(), 110, true), "nothing applied yet (import)")
}

func autoscaleModel() databaseResourceModel {
	m := testDatabaseModel()
	m.IsAutoscaling = types.BoolValue(true)
	m.AutoscaleFlavorList = types.StringValue("f1,flavor-1")
	m.CpuThreshold, m.RamThreshold, m.TracingInterval = n(85), n(85), n(5)
	m.StorageThreshold, m.StorageScale = n(80), n(20)
	m.ActualNodeCpu, m.ActualNodeRam, m.ActualDataDiskSize = m.NodeCpu, m.NodeRam, m.DataDiskSize
	m.ActualFlavorId, m.ActualFlavor = m.FlavorId, m.Flavor
	return m
}

func TestComputeAndStorageScaleOn(t *testing.T) {
	m := autoscaleModel()
	assert.True(t, m.computeScaleOn())
	assert.True(t, m.storageScaleOn())

	m.CpuThreshold = types.Int64Null() // one compute key missing: compute is not on
	assert.False(t, m.computeScaleOn())
	assert.True(t, m.storageScaleOn())

	m = autoscaleModel()
	m.IsAutoscaling = types.BoolValue(false)
	assert.False(t, m.computeScaleOn())
	m.IsAutoscaling = types.BoolNull()
	assert.False(t, m.storageScaleOn(), "no is_autoscaling means off")
}

func TestValidateAutoscaleConfig(t *testing.T) {
	m := autoscaleModel()
	assert.Empty(t, validateAutoscaleConfig(&m))

	// No autoscale keys at all: fine, autoscale is not managed.
	plain := testDatabaseModel()
	assert.Empty(t, validateAutoscaleConfig(&plain))

	m = autoscaleModel()
	m.RamThreshold = types.Int64Null()
	assert.Equal(t, "autoscale_flavor_list", validateAutoscaleConfig(&m)[0].attr, "compute keys are all or none")

	m = autoscaleModel()
	m.StorageScale = types.Int64Null()
	assert.Equal(t, "storage_threshold", validateAutoscaleConfig(&m)[0].attr, "storage keys are both or none")

	m = autoscaleModel()
	m.IsAutoscaling = types.BoolNull()
	assert.Equal(t, "is_autoscaling", validateAutoscaleConfig(&m)[0].attr, "settings without is_autoscaling = true")

	m = testDatabaseModel()
	m.IsAutoscaling = types.BoolValue(true)
	assert.Equal(t, "is_autoscaling", validateAutoscaleConfig(&m)[0].attr, "on, but nothing to scale")

	m = autoscaleModel()
	m.CpuThreshold, m.TracingInterval, m.StorageThreshold, m.StorageScale = n(75), n(7), n(85), n(25)
	assert.Len(t, validateAutoscaleConfig(&m), 4, "values the portal does not allow")
}

func TestProblemsTurningOff(t *testing.T) {
	state := autoscaleModel()
	state.ActualNodeCpu, state.ActualNodeRam, state.ActualDataDiskSize = n(4), n(8), n(110)

	// Turning off while the configuration is below what the portal has: not allowed.
	plan := autoscaleModel()
	plan.IsAutoscaling = types.BoolValue(false)
	assert.NotEmpty(t, problemsTurningOff(&plan, &state))
	plan.IsAutoscaling = types.BoolNull() // removing the key turns it off too
	assert.NotEmpty(t, problemsTurningOff(&plan, &state))

	// Once cpu, ram and disk equal the portal's, it is allowed.
	plan.NodeCpu, plan.NodeRam, plan.DataDiskSize = n(4), n(8), n(110)
	assert.Empty(t, problemsTurningOff(&plan, &state))

	// A configuration that is above the portal's is not "equal" either.
	plan.DataDiskSize = n(200)
	assert.NotEmpty(t, problemsTurningOff(&plan, &state))

	// Turning only storage autoscale off needs the disk to equal; cpu and ram do not matter.
	plan = autoscaleModel()
	plan.StorageThreshold, plan.StorageScale = types.Int64Null(), types.Int64Null()
	assert.NotEmpty(t, problemsTurningOff(&plan, &state))
	plan.DataDiskSize = n(110)
	assert.Empty(t, problemsTurningOff(&plan, &state))

	// Autoscale stays on and nothing is turned off: nothing to check.
	assert.Empty(t, problemsTurningOff(autoscaleModelPtr(), autoscaleModelPtr()))
}

func autoscaleModelPtr() *databaseResourceModel { m := autoscaleModel(); return &m }

func TestResizeTargetFor(t *testing.T) {
	// autoscale on; the portal has 4 cpu, 8 ram, 110 disk, flavor "big"; the configuration has 2, 4, 100 with "small".
	plan := autoscaleModel()
	plan.NodeCpu, plan.NodeRam, plan.DataDiskSize = n(2), n(4), n(100)
	plan.FlavorId, plan.Flavor = types.StringValue("small-id"), types.StringValue("small")
	state := plan

	// Nothing changed in the configuration: autoscaled sizes are kept, no resize.
	tg := resizeTargetFor(&plan, &state, 4, 8, 110, "big-id", "big")
	assert.False(t, tg.changed)

	// Only the disk is raised on purpose (200 > the portal's 110): cpu, ram and the flavor of the portal are kept.
	plan.DataDiskSize = n(200)
	tg = resizeTargetFor(&plan, &state, 4, 8, 110, "big-id", "big")
	assert.True(t, tg.changed)
	assert.EqualValues(t, 4, tg.cpu)
	assert.EqualValues(t, 8, tg.ram)
	assert.EqualValues(t, 200, tg.disk)
	assert.Equal(t, "big-id", tg.flavorId)
	assert.Equal(t, "big", tg.flavor)

	// cpu/ram raised above the portal's: the configuration's flavor is sent, the autoscaled disk is kept.
	plan = autoscaleModel()
	plan.NodeCpu, plan.NodeRam, plan.DataDiskSize = n(8), n(16), n(100)
	plan.FlavorId, plan.Flavor = types.StringValue("huge-id"), types.StringValue("huge")
	tg = resizeTargetFor(&plan, &state, 4, 8, 110, "big-id", "big")
	assert.True(t, tg.changed)
	assert.EqualValues(t, 8, tg.cpu)
	assert.EqualValues(t, 110, tg.disk, "the disk autoscale raised is not lowered by a cpu/ram resize")
	assert.Equal(t, "huge-id", tg.flavorId)

	// Autoscale off: the portal being below the configuration is a resize; nothing is "kept".
	plan = autoscaleModel()
	plan.IsAutoscaling = types.BoolValue(false)
	plan.NodeCpu, plan.NodeRam, plan.DataDiskSize = n(8), n(16), n(120)
	plan.FlavorId = types.StringValue("huge-id")
	tg = resizeTargetFor(&plan, &state, 4, 8, 110, "big-id", "big")
	assert.True(t, tg.changed)
	assert.EqualValues(t, 120, tg.disk)
}

func TestSameFlavors(t *testing.T) {
	assert.True(t, sameFlavors("a,b", "b, a"))
	assert.False(t, sameFlavors("a,b", "a"))
	assert.True(t, sameFlavors("", ""))
}

func warningsAndErrors(d diag.Diagnostics) (warnings, errs int) {
	return d.WarningsCount(), d.ErrorsCount()
}

// The behaviour table of the plan: configuration (tfvars) against what the portal has (actual_*).
func TestModifyPlanAutoscaleRules(t *testing.T) {
	type tc struct {
		name              string
		autoscale         bool
		actualDisk        int64
		configDisk        int64
		wantWarn, wantErr int
	}
	for _, c := range []tc{
		{"on, portal above tfvars: warning only", true, 110, 100, 1, 0},
		{"on, portal below tfvars: update in place, no message", true, 90, 100, 0, 0},
		{"on, equal: nothing", true, 100, 100, 0, 0},
		{"off, portal above tfvars: blocked", false, 110, 100, 0, 1},
		{"off, portal below tfvars: update in place", false, 90, 100, 0, 0},
		{"off, equal: nothing", false, 100, 100, 0, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			state := autoscaleModel()
			if !c.autoscale {
				state = testDatabaseModel()
				state.ActualNodeCpu, state.ActualNodeRam = state.NodeCpu, state.NodeRam
				state.ActualFlavorId, state.ActualFlavor = state.FlavorId, state.Flavor
			}
			state.ActualDataDiskSize = n(c.actualDisk)
			plan := state
			plan.DataDiskSize = n(c.configDisk)
			w, e := warningsAndErrors(runModifyPlan(t, plan, state))
			assert.Equal(t, c.wantWarn, w, "warnings")
			assert.Equal(t, c.wantErr, e, "errors")
		})
	}
}

func TestModifyPlanBlocksTurningOffUntilSynced(t *testing.T) {
	state := autoscaleModel()
	state.ActualDataDiskSize = n(110)
	plan := state
	plan.IsAutoscaling = types.BoolValue(false)
	plan.AutoscaleFlavorList = types.StringNull()
	plan.CpuThreshold, plan.RamThreshold, plan.TracingInterval = types.Int64Null(), types.Int64Null(), types.Int64Null()
	plan.StorageThreshold, plan.StorageScale = types.Int64Null(), types.Int64Null()

	_, e := warningsAndErrors(runModifyPlan(t, plan, state))
	assert.Equal(t, 1, e, "disk in tfvars is below the portal's")

	plan.DataDiskSize = n(110)
	_, e = warningsAndErrors(runModifyPlan(t, plan, state))
	assert.Equal(t, 0, e)
}

func TestModifyPlanValidatesAutoscaleOnCreate(t *testing.T) {
	plan := autoscaleModel()
	plan.CpuThreshold = types.Int64Null()
	diags := runCreatePlan(t, plan)
	assert.True(t, diags.HasError())
}

// runCreatePlan runs ModifyPlan for a resource that does not exist yet (no state).
func runCreatePlan(t *testing.T, plan databaseResourceModel) diag.Diagnostics {
	t.Helper()
	return runModifyPlanNoState(t, plan)
}

func TestModifyPlanRequiresCurrentFlavorInList(t *testing.T) {
	state := autoscaleModel() // flavor-1 is the flavor of the portal
	plan := state
	plan.AutoscaleFlavorList = types.StringValue("f1,f2")
	assert.Equal(t, 1, runModifyPlan(t, plan, state).ErrorsCount(), "flavor-1 is not in the list f1,f2")

	plan.AutoscaleFlavorList = types.StringValue("f1,flavor-1")
	assert.Equal(t, 0, runModifyPlan(t, plan, state).ErrorsCount())

	// A bigger flavor autoscale moved the cluster to is the one that must be in the list.
	state.ActualFlavorId, state.ActualFlavor = types.StringValue("flavor-big"), types.StringValue("big")
	plan = state
	plan.AutoscaleFlavorList = types.StringValue("flavor-1,f2")
	assert.Equal(t, 1, runModifyPlan(t, plan, state).ErrorsCount())
	plan.AutoscaleFlavorList = types.StringValue("flavor-1,flavor-big")
	assert.Equal(t, 0, runModifyPlan(t, plan, state).ErrorsCount())
}

func TestShrinks(t *testing.T) {
	assert.False(t, resizeTarget{cpu: 4, ram: 8, disk: 100}.shrinks(4, 8, 100))
	assert.False(t, resizeTarget{cpu: 8, ram: 16, disk: 200}.shrinks(4, 8, 100))
	assert.True(t, resizeTarget{cpu: 2, ram: 8, disk: 100}.shrinks(4, 8, 100))
	assert.True(t, resizeTarget{cpu: 4, ram: 4, disk: 100}.shrinks(4, 8, 100))
	assert.True(t, resizeTarget{cpu: 4, ram: 8, disk: 90}.shrinks(4, 8, 100))
}

// Lowering a value in the configuration is refused with autoscale on and off.
func TestModifyPlanRefusesLoweringTheConfiguration(t *testing.T) {
	for _, on := range []bool{true, false} {
		state := autoscaleModel()
		if !on {
			state = testDatabaseModel()
			state.ActualNodeCpu, state.ActualNodeRam, state.ActualDataDiskSize = state.NodeCpu, state.NodeRam, state.DataDiskSize
			state.ActualFlavorId, state.ActualFlavor = state.FlavorId, state.Flavor
		}
		plan := state
		plan.DataDiskSize = n(state.DataDiskSize.ValueInt64() - 5)
		d := runModifyPlan(t, plan, state)
		assert.Equal(t, 1, d.ErrorsCount(), "autoscale on=%v", on)
		assert.Contains(t, d.Errors()[0].Summary(), "Cannot reduce data_disk_size")

		plan = state
		plan.NodeRam = n(state.NodeRam.ValueInt64() - 1)
		assert.Equal(t, 1, runModifyPlan(t, plan, state).ErrorsCount(), "ram, autoscale on=%v", on)
	}
}

// With autoscale on, a configuration that stays as applied while the portal is higher is only a warning.
func TestModifyPlanAutoscaledStaysAWarning(t *testing.T) {
	state := autoscaleModel()
	state.ActualDataDiskSize = n(state.DataDiskSize.ValueInt64() + 20) // state keeps the applied size
	d := runModifyPlan(t, state, state)
	assert.Equal(t, 0, d.ErrorsCount())
	assert.Equal(t, 1, d.WarningsCount())
}

// Without a resize in the plan the actual_* attributes keep their value (no "known after apply" noise);
// with a resize they are left unknown, to be filled after the apply.
func TestModifyPlanActualAttributesNoise(t *testing.T) {
	ctx := context.Background()
	run := func(plan, state databaseResourceModel) databaseResourceModel {
		r := &resourceDatabase{}
		var sr resource.SchemaResponse
		r.Schema(ctx, resource.SchemaRequest{}, &sr)
		p := tfsdk.Plan{Schema: sr.Schema}
		st := tfsdk.State{Schema: sr.Schema}
		require.False(t, p.Set(ctx, &plan).HasError())
		require.False(t, st.Set(ctx, &state).HasError())
		resp := resource.ModifyPlanResponse{Plan: p}
		r.ModifyPlan(ctx, resource.ModifyPlanRequest{Plan: p, State: st}, &resp)
		require.False(t, resp.Diagnostics.HasError())
		var out databaseResourceModel
		require.False(t, resp.Plan.Get(ctx, &out).HasError())
		return out
	}

	state := autoscaleModel()
	state.ActualNodeCpu, state.ActualDataDiskSize = n(4), n(120)

	// Only the storage scale changes: nothing is resized, actual_* keep the state's values.
	plan := state
	plan.StorageScale = n(30)
	plan.ActualNodeCpu, plan.ActualNodeRam, plan.ActualDataDiskSize = n(0), n(0), n(0) // whatever the framework had planned
	plan.ActualFlavorId, plan.ActualFlavor = types.StringUnknown(), types.StringUnknown()
	out := run(plan, state)
	assert.EqualValues(t, 4, out.ActualNodeCpu.ValueInt64())
	assert.EqualValues(t, 120, out.ActualDataDiskSize.ValueInt64())
	assert.False(t, out.ActualFlavorId.IsUnknown())

	// A resize is planned (disk above what the portal has): actual_* stay unknown.
	plan = state
	plan.DataDiskSize = n(300)
	plan.ActualNodeCpu, plan.ActualDataDiskSize = types.Int64Unknown(), types.Int64Unknown()
	plan.ActualNodeRam, plan.ActualFlavorId = types.Int64Unknown(), types.StringUnknown()
	out = run(plan, state)
	assert.True(t, out.ActualDataDiskSize.IsUnknown(), "the disk is resized: its actual value is not known yet")
	assert.EqualValues(t, 4, out.ActualNodeCpu.ValueInt64(), "cpu is not resized: unchanged")
	assert.False(t, out.ActualFlavorId.IsUnknown(), "the flavor is not resized: unchanged")
}
