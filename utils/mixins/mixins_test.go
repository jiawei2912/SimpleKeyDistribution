package mixins

import (
	"testing"
	"time"
)

func TestPausablePauseAndResume(t *testing.T) {
	var p Pausable
	if p.IsPaused() {
		t.Fatal("a fresh Pausable must not be paused")
	}

	p.Pause()
	if !p.IsPaused() {
		t.Fatal("IsPaused = false after Pause")
	}

	p.Resume()
	if p.IsPaused() {
		t.Fatal("IsPaused = true after Resume")
	}
}

func TestPausableStop(t *testing.T) {
	var p Pausable
	p.Stop()
	if !p.IsStopped() {
		t.Fatal("IsStopped = false after Stop")
	}
}

// Pause, Resume and Stop notify their state change by closing the
// current signal. This test is also the regression test for the
// deadlock: these methods used to lock the mutex twice (once directly,
// once through getSignalLocked) and never return.
func TestPausableStateChangesCloseSignal(t *testing.T) {
	// Each state change must close the signal that existed before it,
	// and a fresh signal must be issued for the next change.
	var p Pausable

	signal := p.StateChangedSignal()
	p.Pause()
	select {
	case <-signal:
	default:
		t.Fatal("the signal must be closed by Pause")
	}

	signal = p.StateChangedSignal()
	p.Resume()
	select {
	case <-signal:
	default:
		t.Fatal("the signal must be closed by Resume")
	}

	signal = p.StateChangedSignal()
	p.Stop()
	select {
	case <-signal:
	default:
		t.Fatal("the signal must be closed by Stop")
	}
}

func TestPausableRepeatedStateChangesDoNotNotify(t *testing.T) {
	var p Pausable

	p.Pause()
	signal := p.StateChangedSignal()

	// A second Pause is a no-op: it must not close the (fresh) signal.
	p.Pause()
	select {
	case <-signal:
		t.Fatal("repeated Pause must not close the signal again")
	default:
	}

	p.Stop()
	signal = p.StateChangedSignal()
	p.Stop()
	select {
	case <-signal:
		t.Fatal("repeated Stop must not close the signal again")
	default:
	}
}

func TestPausableWaitWhilePausedUnblocksOnResume(t *testing.T) {
	var p Pausable
	p.Pause()

	done := make(chan struct{})
	go func() {
		p.WaitWhilePaused()
		close(done)
	}()

	// Still paused: the wait must not return.
	select {
	case <-done:
		t.Fatal("WaitWhilePaused returned while still paused")
	case <-time.After(100 * time.Millisecond):
	}

	p.Resume()
	waitFor(t, "WaitWhilePaused", done)
}

func TestPausableWaitWhilePausedUnblocksOnStop(t *testing.T) {
	var p Pausable
	p.Pause()

	done := make(chan struct{})
	go func() {
		p.WaitWhilePaused()
		close(done)
	}()

	p.Stop()
	waitFor(t, "WaitWhilePaused", done)
}

func TestPausableSleepInterruptiblyCompletes(t *testing.T) {
	var p Pausable

	done := make(chan struct{})
	start := time.Now()
	go func() {
		p.SleepInterruptibly(50 * time.Millisecond)
		close(done)
	}()

	waitFor(t, "SleepInterruptibly", done)
	if elapsed := time.Since(start); elapsed < 50*time.Millisecond {
		t.Errorf("SleepInterruptibly returned after %v, want at least 50ms", elapsed)
	}
}

func TestPausableSleepInterruptiblyStopsEarly(t *testing.T) {
	var p Pausable

	done := make(chan struct{})
	go func() {
		p.SleepInterruptibly(time.Hour)
		close(done)
	}()

	p.Stop()
	waitFor(t, "SleepInterruptibly", done)
}

func TestPausableSleepInterruptiblyIgnoresPausedTime(t *testing.T) {
	var p Pausable

	done := make(chan struct{})
	go func() {
		// The sleep must not complete while it is paused, and the
		// paused duration must not count toward the sleep.
		p.SleepInterruptibly(80 * time.Millisecond)
		close(done)
	}()

	// Hold the sleep paused for well longer than its duration.
	p.Pause()
	time.Sleep(200 * time.Millisecond)

	select {
	case <-done:
		t.Fatal("SleepInterruptibly completed while paused")
	default:
	}

	p.Resume()
	waitFor(t, "SleepInterruptibly after resume", done)
}

func TestPausableWithCallbacks(t *testing.T) {
	var p Pausable

	var calls []string
	p.PauseWith(func() { calls = append(calls, "pause") })
	p.PauseWith(func() { calls = append(calls, "pause-again") }) // no-op: already paused
	p.ResumeWith(func() { calls = append(calls, "resume") })
	p.ResumeWith(func() { calls = append(calls, "resume-again") }) // no-op: not paused
	p.StopWith(func() { calls = append(calls, "stop") })
	p.StopWith(func() { calls = append(calls, "stop-again") }) // no-op: already stopped

	want := []string{"pause", "resume", "stop"}
	if len(calls) != len(want) {
		t.Fatalf("callbacks = %q, want %q", calls, want)
	}
	for i := range want {
		if calls[i] != want[i] {
			t.Fatalf("callbacks = %q, want %q", calls, want)
		}
	}
}

func TestPausableWaitOnStateChangedSignal(t *testing.T) {
	var p Pausable

	done := make(chan struct{})
	go func() {
		p.WaitOnStateChangedSignal()
		close(done)
	}()

	// There is an inherent window between entering the wait and
	// taking the signal: a state change in that window is missed and
	// the wait only observes the NEXT change. Toggling until the
	// waiter returns keeps the test stable while pinning the
	// eventually-woken behaviour.
	p.Pause()
	for i := 0; i < 10; i++ {
		select {
		case <-done:
			return // woke on an earlier change
		case <-time.After(50 * time.Millisecond):
		}

		switch i % 2 {
		case 0:
			p.Resume()
		case 1:
			p.Pause()
		}
	}

	waitFor(t, "WaitOnStateChangedSignal", done)
}
