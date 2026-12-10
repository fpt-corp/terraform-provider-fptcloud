package fptcloud_storage

import (
	"fmt"
	"log"
	"time"
)

// Vars only so tests can run faster.
var (
	createWaitDelay        = 3 * time.Second
	createWaitMinTimeout   = 3 * time.Second
	createWaitPollInterval time.Duration // 0 keeps the backoff of retry.StateChangeConf
	// An EXTERNAL storage created with instance_id that stays ENABLED and
	// unattached this long is attached to the instance by the provider. A sync
	// started by another resource can show the storage ENABLED while the
	// attach of the create is still running, so this leaves that attach time
	// to finish first.
	createAttachFallbackAfter = 2 * time.Minute
)

// createAttachWatch tracks the create wait of a storage that must end up
// attached to wantInstance, and attaches it once when it stays ENABLED and
// unattached for createAttachFallbackAfter.
type createAttachWatch struct {
	storageId    string
	wantInstance string
	after        time.Duration
	attach       func() error
	now          func() time.Time

	unattachedSince time.Time
	attachSent      bool
	attachErr       error
}

func newCreateAttachWatch(storageId, wantInstance string, attach func() error) *createAttachWatch {
	return &createAttachWatch{
		storageId:    storageId,
		wantInstance: wantInstance,
		after:        createAttachFallbackAfter,
		attach:       attach,
		now:          time.Now,
	}
}

// state returns the wait state of storage, attaching it first when it is time to.
func (w *createAttachWatch) state(storage *Storage) string {
	state := createWaitState(storage, w.wantInstance)
	if w.wantInstance == "" || storage.Status != "ENABLED" || storage.InstanceId != "" {
		return state
	}

	if w.unattachedSince.IsZero() {
		w.unattachedSince = w.now()
	}
	if !w.attachSent && w.now().Sub(w.unattachedSince) >= w.after {
		w.attachSent = true
		log.Printf("[WARN] Storage %s is ENABLED but still not attached to instance %s after %s, attaching it",
			w.storageId, w.wantInstance, w.after)
		if err := w.attach(); err != nil {
			// The attach of the create may still be running and refuse this one: keep waiting.
			w.attachErr = err
			log.Printf("[WARN] Attaching storage %s to instance %s failed: %s", w.storageId, w.wantInstance, err)
		}
	}
	return state
}

// failureDetail explains a failed wait when the storage was seen ENABLED but unattached.
func (w *createAttachWatch) failureDetail() string {
	switch {
	case w.unattachedSince.IsZero():
		return ""
	case w.attachErr != nil:
		return fmt.Sprintf("the storage was created but is not attached to instance %s, and attaching it failed: %s",
			w.wantInstance, w.attachErr)
	case w.attachSent:
		return fmt.Sprintf("the storage was created but is still not attached to instance %s, even after the provider attached it again",
			w.wantInstance)
	default:
		return fmt.Sprintf("the storage was created but is not attached to instance %s", w.wantInstance)
	}
}
