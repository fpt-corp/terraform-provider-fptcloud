package fptcloud_storage

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync"
	"testing"
	"time"
)

// FakeAttachBackend plays the API for the create of an EXTERNAL storage with
// instance_id, and for its update-attached, read and legacy delete. It is
// exported for the end-to-end tests of package fptcloud_storage_test.
//
// The created storage answers a null status for NullPolls reads, then ENABLED.
// It is attached to the instance after AttachAfterPolls ENABLED reads, or
// never when SkipAttach is set. A PUT update-attached attaches it, unless
// UpdateAttachedStatus is set to an error status.
type FakeAttachBackend struct {
	NullPolls            int
	AttachAfterPolls     int
	SkipAttach           bool
	UpdateAttachedStatus int

	mu            sync.Mutex
	created       bool
	deleted       bool
	reads         int
	instanceId    string
	attached      bool
	updateBodies  []map[string]interface{}
	deleteCalls   int
	createVmIdArg interface{}
}

const (
	FakeVpcId     = "vpc_id"
	FakeStorageId = "storage-01"
	FakeInstance  = "instance-01"
)

func (f *FakeAttachBackend) Handler(rw http.ResponseWriter, req *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()

	var body map[string]interface{}
	if raw, _ := io.ReadAll(req.Body); len(raw) > 0 {
		_ = json.Unmarshal(raw, &body)
	}
	storagePath := "/v2/vpc/" + FakeVpcId + "/storage"

	switch {
	case req.Method == http.MethodGet && req.URL.Path == "/v2/vpc/"+FakeVpcId+"/storage-policies":
		_, _ = rw.Write([]byte(`{"data":[{"id":"policy-db","infra_id":"policy-infra"}]}`))

	case req.Method == http.MethodGet && req.URL.Path == storagePath && req.URL.Query().Get("name") != "":
		rw.WriteHeader(http.StatusInternalServerError)
		_, _ = rw.Write([]byte(storageNotFoundBody))

	case req.Method == http.MethodPost && req.URL.Path == "/v1/vmware/vpc/"+FakeVpcId+"/create-storage":
		f.created = true
		f.createVmIdArg = body["vm_id"]
		if vmId, _ := body["vm_id"].(string); vmId != "" {
			f.instanceId = vmId
		}
		rw.WriteHeader(http.StatusCreated)
		_, _ = rw.Write([]byte(`{"status":true,"data":{"id":"` + FakeStorageId + `"},"message":"Successfully"}`))

	case req.Method == http.MethodGet && req.URL.Path == storagePath && req.URL.Query().Get("id") == FakeStorageId:
		if !f.created || f.deleted {
			rw.WriteHeader(http.StatusInternalServerError)
			_, _ = rw.Write([]byte(storageNotFoundBody))
			return
		}
		f.reads++
		status := `"ENABLED"`
		if f.reads <= f.NullPolls {
			status = "null"
		} else if !f.SkipAttach && f.instanceId != "" && f.reads > f.NullPolls+f.AttachAfterPolls {
			f.attached = true
		}
		instance := ""
		if f.attached {
			instance = f.instanceId
		}
		_, _ = fmt.Fprintf(rw, `{"id":%q,"name":"data-01","type":"EXTERNAL","size_gb":10,"status":%s,`+
			`"storage_policy_id":"policy-db","vpc_id":%q,"instance_id":%q,"created_at":"2026-12-10T00:00:00"}`,
			FakeStorageId, status, FakeVpcId, instance)

	case req.Method == http.MethodPut && req.URL.Path == storagePath+"/"+FakeStorageId+"/update-attached":
		f.updateBodies = append(f.updateBodies, body)
		if f.UpdateAttachedStatus != 0 {
			rw.WriteHeader(f.UpdateAttachedStatus)
			_, _ = rw.Write([]byte(`{"status":false,"message":"Instance not found"}`))
			return
		}
		if instance, _ := body["instance_id"].(string); instance != "" {
			f.instanceId = instance
			f.attached = true
		} else {
			f.attached = false
		}
		_, _ = rw.Write([]byte(`{"status":true,"message":"Successfully"}`))

	case req.Method == http.MethodDelete && req.URL.Path == storagePath+"/"+FakeStorageId:
		f.deleteCalls++
		f.deleted = true
		_, _ = rw.Write([]byte(`{"status":true,"message":"Successfully"}`))

	default:
		// The VPC platform lookup lands here: a 404 sends the delete to the legacy endpoint.
		rw.WriteHeader(http.StatusNotFound)
	}
}

// UpdateAttachedBodies returns the bodies of the PUT update-attached calls received.
func (f *FakeAttachBackend) UpdateAttachedBodies() []map[string]interface{} {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]map[string]interface{}(nil), f.updateBodies...)
}

// DeleteCalls returns how many times the storage was deleted.
func (f *FakeAttachBackend) DeleteCalls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.deleteCalls
}

// CreateVmIdArg returns the vm_id the create request carried.
func (f *FakeAttachBackend) CreateVmIdArg() interface{} {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.createVmIdArg
}

// SetFastCreateWait makes the create wait poll every few milliseconds and
// attach after fallbackAfter, for the duration of the test.
func SetFastCreateWait(t *testing.T, fallbackAfter time.Duration) {
	t.Helper()
	delay, minTimeout, poll, after := createWaitDelay, createWaitMinTimeout, createWaitPollInterval, createAttachFallbackAfter
	createWaitDelay, createWaitMinTimeout, createWaitPollInterval = time.Millisecond, time.Millisecond, 5*time.Millisecond
	createAttachFallbackAfter = fallbackAfter
	t.Cleanup(func() {
		createWaitDelay, createWaitMinTimeout, createWaitPollInterval, createAttachFallbackAfter = delay, minTimeout, poll, after
	})
}
