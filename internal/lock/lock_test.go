package lock

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// TestAcquireSerializes proves that concurrent Acquire calls on the same
// session key never overlap — the whole point of the lock (Terraform's
// parallel walk must not interleave steps on one tab).
func TestAcquireSerializes(t *testing.T) {
	const n = 20
	var inside, maxSeen int32
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			release, err := Acquire("session-A")
			if err != nil {
				t.Errorf("Acquire: %v", err)
				return
			}
			defer release()
			cur := atomic.AddInt32(&inside, 1)
			for {
				m := atomic.LoadInt32(&maxSeen)
				if cur <= m || atomic.CompareAndSwapInt32(&maxSeen, m, cur) {
					break
				}
			}
			time.Sleep(time.Millisecond)
			atomic.AddInt32(&inside, -1)
		}()
	}
	wg.Wait()
	if maxSeen != 1 {
		t.Fatalf("max concurrent holders = %d, want 1", maxSeen)
	}
}

// Different keys must not block each other.
func TestAcquireDistinctKeysConcurrent(t *testing.T) {
	relA, err := Acquire("A")
	if err != nil {
		t.Fatal(err)
	}
	defer relA()
	done := make(chan struct{})
	go func() {
		relB, err := Acquire("B")
		if err == nil {
			relB()
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Acquire(B) blocked while A was held")
	}
}

func TestAcquireEmptyKey(t *testing.T) {
	release, err := Acquire("")
	if err != nil {
		t.Fatalf("Acquire(\"\"): %v", err)
	}
	release()
}
