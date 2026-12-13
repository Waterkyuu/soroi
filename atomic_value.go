package soroi

import (
	"reflect"
	"sync/atomic"
	"time"
)

// slotMode selects how a valueSlot publishes its current result.
type slotMode uint8

const (
	// slotRecordMode publishes immutable records for interface-typed or nil results.
	slotRecordMode slotMode = iota
	// slotValueMode updates a concrete result in place without allocating a record.
	slotValueMode
)

// valueSlot connects the existing lifecycle entry to its publicly readable result.
type valueSlot struct {
	// typ preserves the key's static result type while this slot is reachable.
	typ reflect.Type
	// value stores the current concrete result for lock-free reads.
	value atomic.Value
	// installedAt is the result installation offset from Client.publicationStart.
	installedAt atomic.Int64
	// version advances after a value-mode result replacement.
	version atomic.Uint64
	// task identifies the current idle interval while the key is unowned.
	task atomic.Pointer[gcTask]
	// ready reports whether value contains a concrete result.
	ready atomic.Bool
	// mode selects the in-place value path or the immutable record path.
	mode slotMode
	// result publishes an immutable record for fallback bindings.
	result atomic.Pointer[publishedValue]
}

// publishedValue contains the result fields needed by the record fallback.
type publishedValue struct {
	// typ preserves the key's static result type.
	typ reflect.Type
	// value is the same immutable reference kept in the lifecycle entry.
	value any
	// updatedAt is the local installation time for calculating MaxAge.
	updatedAt time.Time
}

// publishesValues limits atomic reads to policies without serialized clock or capacity maintenance.
func (c *Client) publishesValues() bool {
	return c.concurrentClock && c.options.MaxEntries <= 0
}

// publicationOffset returns the client clock's position relative to publicationStart.
// The same offset form is stored in value slots and read by MaxAge checks.
func (c *Client) publicationOffset() time.Duration {
	return c.options.Clock().Sub(c.publicationStart)
}

// canPublishValueLocked reports whether the entry can use the in-place concrete path.
// Interface-typed bindings and nil interface results keep the immutable record path.
func (c *clientBucket) canPublishValueLocked(cached *entry) bool {
	return cached.typ != nil && cached.typ.Kind() != reflect.Interface && cached.value != nil
}

// storeValueLocked publishes one concrete result through its existing value slot.
// The value write precedes the installation time so a reader that observes a new
// installation time must also observe the value installed with it.
func (c *clientBucket) storeValueLocked(slot *valueSlot, cached *entry) {
	slot.value.Store(cached.value)
	if c.owner.options.MaxAge > 0 {
		slot.installedAt.Store(int64(cached.updatedAt.Sub(c.owner.publicationStart)))
	}
	slot.ready.Store(true)
	if c.owner.options.GCTime > 0 {
		slot.version.Add(1)
	}
}

// publishValueSlotLocked creates and publishes a concrete value slot.
// The slot is fully initialized before the bucket index exposes it to readers.
func (c *clientBucket) publishValueSlotLocked(key any, cached *entry) {
	if previous := cached.published; previous != nil && previous.mode == slotValueMode {
		previous.ready.Store(false)
	}
	slot := &valueSlot{typ: cached.typ, mode: slotValueMode}
	if c.owner.options.GCTime > 0 {
		slot.task.Store(cached.gcTask)
	}
	c.storeValueLocked(slot, cached)
	cached.published = slot
	c.published.Store(key, slot)
}

// publishRecordSlotLocked creates or updates the immutable record fallback.
// A new slot is fully initialized before the bucket index exposes it to readers.
func (c *clientBucket) publishRecordSlotLocked(key any, cached *entry) {
	slot := cached.published
	reused := slot != nil && slot.mode == slotRecordMode
	if !reused {
		if slot != nil && slot.mode == slotValueMode {
			slot.ready.Store(false)
		}
		slot = &valueSlot{typ: cached.typ, mode: slotRecordMode}
		cached.published = slot
	}
	if cached.hasData {
		slot.result.Store(&publishedValue{typ: cached.typ, value: cached.value, updatedAt: cached.updatedAt})
	} else {
		slot.result.Store(nil)
	}
	if c.owner.options.GCTime > 0 {
		slot.task.Store(cached.gcTask)
	}
	if !reused {
		c.published.Store(key, slot)
	}
}

// publishValueLocked updates only this key after changing its lifecycle entry under the bucket lock.
// Concrete bindings reuse one stable slot; interface and nil results retain immutable records.
func (c *clientBucket) publishValueLocked(key any, cached *entry) {
	if !c.owner.publishesValues() {
		return
	}
	if cached.hasData && c.canPublishValueLocked(cached) {
		if slot := cached.published; slot != nil && slot.mode == slotValueMode && slot.typ == cached.typ {
			c.storeValueLocked(slot, cached)
			return
		}
		c.publishValueSlotLocked(key, cached)
		return
	}
	c.publishRecordSlotLocked(key, cached)
}

// getPublishedValue looks up a result without registering a bucket reader.
// done is false when age or idle retention needs the authoritative locked path.
func (c *clientBucket) getPublishedValue(key any, typ reflect.Type) (value any, ok, done bool) {
	if _, text := key.(string); !text && !reflect.ValueOf(key).Comparable() {
		return nil, false, true
	}
	indexed, found := c.published.Load(key)
	if !found {
		return nil, false, true
	}
	slot := indexed.(*valueSlot)
	if slot.mode == slotValueMode {
		return c.getPublishedValueSlot(slot, typ)
	}
	return c.getPublishedRecord(slot, typ)
}

// getPublishedValueSlot reads one stable concrete slot without allocation.
// A GCTime version guards the value and installation time while the idle task renews.
func (c *clientBucket) getPublishedValueSlot(slot *valueSlot, typ reflect.Type) (any, bool, bool) {
	gc := c.owner.options.GCTime > 0
	if !slot.ready.Load() {
		// An error-only or empty binding may still have an idle window to renew.
		return nil, false, !gc
	}
	if typ != nil && typ != slot.typ {
		return nil, false, true
	}
	var version uint64
	if gc {
		version = slot.version.Load()
	}
	if age := c.owner.options.MaxAge; age > 0 {
		installed := slot.installedAt.Load()
		now := int64(c.owner.publicationOffset())
		if now >= installed && now-installed >= int64(age) {
			return nil, false, false
		}
	}
	value := slot.value.Load()
	if gc {
		task := slot.task.Load()
		if task == nil || !task.recordAccess(c.owner.gcElapsed(task.startedAt)) {
			return nil, false, false
		}
		// A replacement shares this idle task. Recheck the value version and task after renewing.
		if slot.version.Load() != version || slot.task.Load() != task {
			return nil, false, false
		}
	}
	return value, true, true
}

// getPublishedRecord reads the immutable fallback used by interface and nil bindings.
func (c *clientBucket) getPublishedRecord(slot *valueSlot, typ reflect.Type) (any, bool, bool) {
	result := slot.result.Load()
	gc := c.owner.options.GCTime > 0
	if result == nil {
		// An error-only or empty binding may still have an idle window to renew.
		return nil, false, !gc
	}
	if typ != nil && result.typ != nil && result.typ != typ {
		return nil, false, true
	}
	if age := c.owner.options.MaxAge; age > 0 && !c.owner.options.Clock().Before(result.updatedAt.Add(age)) {
		return nil, false, false
	}
	if gc {
		task := slot.task.Load()
		if task == nil || !task.recordAccess(c.owner.gcElapsed(task.startedAt)) {
			return nil, false, false
		}
		// A replacement may share this idle task. Recheck the value after renewing it.
		if slot.result.Load() != result {
			return nil, false, false
		}
	}
	return result.value, true, true
}
