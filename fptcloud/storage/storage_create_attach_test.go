package fptcloud_storage

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	common "terraform-provider-fptcloud/commons"
)

// watchWithClock returns a watch whose clock the test moves, and the number of attaches it sent.
func watchWithClock(wantInstance string, attachErr error) (*createAttachWatch, *time.Time, *int) {
	clock := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	attaches := 0
	w := newCreateAttachWatch("storage-01", wantInstance, func() error {
		attaches++
		return attachErr
	})
	w.after = time.Minute
	w.now = func() time.Time { return clock }
	return w, &clock, &attaches
}

func TestCreateAttachWatch_AttachesOnceAfterTheGracePeriod(t *testing.T) {
	w, clock, attaches := watchWithClock("vm-1", nil)
	unattached := &Storage{Status: "ENABLED"}

	assert.Equal(t, "ATTACHING", w.state(unattached))
	*clock = clock.Add(59 * time.Second)
	assert.Equal(t, "ATTACHING", w.state(unattached))
	assert.Equal(t, 0, *attaches, "no attach before the grace period")

	*clock = clock.Add(time.Second)
	assert.Equal(t, "ATTACHING", w.state(unattached))
	assert.Equal(t, 1, *attaches)

	*clock = clock.Add(10 * time.Minute)
	assert.Equal(t, "ATTACHING", w.state(unattached))
	assert.Equal(t, 1, *attaches, "the attach is sent once")

	assert.Equal(t, "ENABLED", w.state(&Storage{Status: "ENABLED", InstanceId: "vm-1"}))
}

func TestCreateAttachWatch_GracePeriodStartsWhenTheStorageIsEnabled(t *testing.T) {
	w, clock, attaches := watchWithClock("vm-1", nil)

	for i := 0; i < 5; i++ {
		assert.Equal(t, "CREATING", w.state(&Storage{Status: ""}))
		*clock = clock.Add(time.Minute)
	}
	assert.Equal(t, "ATTACHING", w.state(&Storage{Status: "ENABLED"}))
	assert.Equal(t, 0, *attaches, "time spent creating does not count")
}

func TestCreateAttachWatch_NeverAttaches(t *testing.T) {
	cases := map[string]struct {
		wantInstance string
		storage      Storage
	}{
		"no instance_id":                     {"", Storage{Status: "ENABLED"}},
		"already attached to the instance":   {"vm-1", Storage{Status: "ENABLED", InstanceId: "vm-1"}},
		"attached to another instance":       {"vm-1", Storage{Status: "ENABLED", InstanceId: "vm-2"}},
		"another operation runs on the disk": {"vm-1", Storage{Status: "DISABLED"}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			w, clock, attaches := watchWithClock(tc.wantInstance, nil)
			storage := tc.storage
			for i := 0; i < 5; i++ {
				w.state(&storage)
				*clock = clock.Add(time.Minute)
			}
			assert.Equal(t, 0, *attaches)
			assert.Equal(t, "", w.failureDetail())
		})
	}
}

func TestCreateAttachWatch_FailureDetail(t *testing.T) {
	t.Run("before the attach", func(t *testing.T) {
		w, _, _ := watchWithClock("vm-1", nil)
		w.state(&Storage{Status: "ENABLED"})
		assert.Equal(t, "the storage was created but is not attached to instance vm-1", w.failureDetail())
	})
	t.Run("after the attach", func(t *testing.T) {
		w, clock, _ := watchWithClock("vm-1", nil)
		w.state(&Storage{Status: "ENABLED"})
		*clock = clock.Add(time.Minute)
		w.state(&Storage{Status: "ENABLED"})
		assert.Contains(t, w.failureDetail(), "even after the provider attached it again")
	})
	t.Run("attach refused", func(t *testing.T) {
		w, clock, _ := watchWithClock("vm-1", errors.New("Instance not found"))
		w.state(&Storage{Status: "ENABLED"})
		*clock = clock.Add(time.Minute)
		assert.Equal(t, "ATTACHING", w.state(&Storage{Status: "ENABLED"}), "a refused attach keeps the wait going")
		assert.Equal(t, "the storage was created but is not attached to instance vm-1, and attaching it failed: Instance not found", w.failureDetail())
	})
}

func runCreateWithInstance(t *testing.T, api *FakeAttachBackend, ctx context.Context) (string, error) {
	t.Helper()
	return runCreateAttach(t, api, ctx, FakeInstance)
}

func runCreateAttach(t *testing.T, api *FakeAttachBackend, ctx context.Context, instanceId string) (string, error) {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(api.Handler))
	t.Cleanup(server.Close)
	client, err := common.NewClientForTestingWithServer(server)
	require.NoError(t, err)

	d := ResourceStorage().Data(nil)
	for k, v := range map[string]interface{}{
		"vpc_id": FakeVpcId, "name": "data-01", "type": "EXTERNAL", "size_gb": 10,
		"storage_policy_id": "policy-db",
	} {
		require.NoError(t, d.Set(k, v))
	}
	if instanceId != "" {
		require.NoError(t, d.Set("instance_id", instanceId))
	}
	diags := resourceStorageCreate(ctx, d, client)
	if diags.HasError() {
		return d.Get("instance_id").(string), &diagError{summary: diags[0].Summary}
	}
	return d.Get("instance_id").(string), nil
}

func TestResourceStorageCreate_AttachesWhenTheCreateDidNot(t *testing.T) {
	SetFastCreateWait(t, 30*time.Millisecond)
	api := &FakeAttachBackend{NullPolls: 2, SkipAttach: true}

	instance, err := runCreateWithInstance(t, api, context.Background())

	require.NoError(t, err)
	assert.Equal(t, FakeInstance, instance)
	bodies := api.UpdateAttachedBodies()
	require.Len(t, bodies, 1)
	assert.Equal(t, FakeInstance, bodies[0]["instance_id"])
}

func TestResourceStorageCreate_SlowAttachIsNotSentTwice(t *testing.T) {
	SetFastCreateWait(t, time.Hour)
	api := &FakeAttachBackend{NullPolls: 2, AttachAfterPolls: 5}

	instance, err := runCreateWithInstance(t, api, context.Background())

	require.NoError(t, err)
	assert.Equal(t, FakeInstance, instance)
	assert.Empty(t, api.UpdateAttachedBodies(), "an attach that lands within the grace period needs no help")
}

func TestResourceStorageCreate_RefusedAttachExplainsTheTimeout(t *testing.T) {
	SetFastCreateWait(t, 20*time.Millisecond)
	api := &FakeAttachBackend{SkipAttach: true, UpdateAttachedStatus: http.StatusBadRequest}
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()

	_, err := runCreateWithInstance(t, api, ctx)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "the storage was created but is not attached to instance "+FakeInstance)
	assert.Contains(t, err.Error(), "attaching it failed")
	assert.Len(t, api.UpdateAttachedBodies(), 1, "the attach is sent once even when it fails")
}

func TestResourceStorageCreate_WithoutInstanceIsNeverAttached(t *testing.T) {
	SetFastCreateWait(t, time.Millisecond)
	api := &FakeAttachBackend{NullPolls: 3}

	instance, err := runCreateAttach(t, api, context.Background(), "")

	require.NoError(t, err)
	assert.Equal(t, "", instance)
	assert.Equal(t, "", api.CreateVmIdArg())
	assert.Empty(t, api.UpdateAttachedBodies())
}
