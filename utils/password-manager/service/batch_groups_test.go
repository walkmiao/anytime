package service

import (
	"errors"
	"sync/atomic"
	"testing"
)

func TestDeviceGroupsBoundedAndBarrier(t *testing.T) {
	var active, peak, finished atomic.Int32
	started := make(chan uint, 12)
	release := make(chan struct{})
	done := make(chan struct{})
	go func() {
		runDeviceGroups([]uint{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12}, func(id uint) error {
			n := active.Add(1)
			for old := peak.Load(); n > old && !peak.CompareAndSwap(old, n); old = peak.Load() {
			}
			if id > 5 && finished.Load() < 5 {
				t.Error("next group started before barrier")
			}
			if id > 10 && finished.Load() < 10 {
				t.Error("third group started before barrier")
			}
			started <- id
			<-release
			active.Add(-1)
			finished.Add(1)
			return nil
		}, func(uint, error) bool { return false })
		close(done)
	}()
	for _, size := range []int{5, 5, 2} {
		for i := 0; i < size; i++ {
			<-started
		}
		if active.Load() != int32(size) {
			t.Fatal("group not concurrent")
		}
		for i := 0; i < size; i++ {
			release <- struct{}{}
		}
	}
	<-done
	if peak.Load() != 5 || finished.Load() != 12 {
		t.Fatal("invalid bound or completion")
	}
}

func TestDeviceGroupsPauseDrainsStartedGroup(t *testing.T) {
	var executed, completed atomic.Int32
	runDeviceGroups([]uint{1, 2, 3, 4, 5, 6}, func(uint) error { executed.Add(1); return errors.New("fixture") }, func(uint, error) bool { completed.Add(1); return true })
	if executed.Load() != 5 || completed.Load() != 5 {
		t.Fatal("must finish exactly the started group")
	}
}
