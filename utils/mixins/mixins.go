package mixins

import (
	"sync"
	"time"
)

type Pausable struct {
	mu     sync.Mutex
	signal chan struct{}

	paused  bool
	stopped bool
}

func (p *Pausable) getSignalLocked() chan struct{} {
	if p.signal == nil {
		p.signal = make(chan struct{})
	}

	return p.signal
}

func (p *Pausable) notifyLocked() {
	close(p.getSignalLocked())
	p.signal = make(chan struct{})
}

func (p *Pausable) Pause() {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.paused {
		return
	}

	p.paused = true
	p.notifyLocked()
}

func (p *Pausable) PauseWith(f func()) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.paused {
		return
	}

	if f != nil {
		f()
	}

	p.paused = true
	p.notifyLocked()
}

func (p *Pausable) Resume() {
	p.mu.Lock()
	defer p.mu.Unlock()

	if !p.paused {
		return
	}

	p.paused = false
	p.notifyLocked()
}

func (p *Pausable) ResumeWith(f func()) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if !p.paused {
		return
	}

	if f != nil {
		f()
	}

	p.paused = false
	p.notifyLocked()
}

func (p *Pausable) Stop() {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.stopped {
		return
	}

	p.stopped = true
	p.notifyLocked()
}

func (p *Pausable) StopWith(f func()) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.stopped {
		return
	}

	if f != nil {
		f()
	}

	p.stopped = true
	p.notifyLocked()
}

func (p *Pausable) IsPaused() bool {
	p.mu.Lock()
	defer p.mu.Unlock()

	return p.paused
}

func (p *Pausable) IsStopped() bool {
	p.mu.Lock()
	defer p.mu.Unlock()

	return p.stopped
}

func (p *Pausable) WaitWhilePaused() {
	p.mu.Lock()

	for p.paused && !p.stopped {
		stateChangedSignal := p.getSignalLocked()
		p.mu.Unlock()

		<-stateChangedSignal

		p.mu.Lock()
	}

	p.mu.Unlock()
}

// SleepInterruptibly sleeps for duration, but stops early if stopped.
// If paused during the sleep, the pause duration does not count toward
// the requested sleep duration.
func (p *Pausable) SleepInterruptibly(duration time.Duration) {
	remainingTime := duration
	remainingTimeUpdatedAt := time.Now()
	timer := time.NewTimer(remainingTime)

	for remainingTime > 0 {
		p.mu.Lock()
		stateChangedSignal := p.getSignalLocked()
		paused := p.paused
		stopped := p.stopped
		p.mu.Unlock()

		// If we spent longer than remainingTime waiting for the lock,
		// return immediately
		remainingTime -= time.Since(remainingTimeUpdatedAt)
		remainingTimeUpdatedAt = time.Now()
		if remainingTime <= 0 {
			return
		}

		if stopped {
			return
		}

		// "Pause" the sleep - create a new timer after waking with
		// the remaining time so that time spent paused doesn't count
		// toward the sleep
		if paused {
			timer.Stop()
			<-stateChangedSignal
			timer = time.NewTimer(remainingTime)
			remainingTimeUpdatedAt = time.Now()
			continue
		}

		// The part where we actually sleep interruptibly
		select {
		case <-timer.C:
			// timer has lapsed, return
			return
		case <-stateChangedSignal:
			// some state changed, loop around to check what happened
		}
	}
}

// StateChangedSignal returns a channel that is closed when the stoppable state changes.
// Callers can select on this channel.
func (p *Pausable) StateChangedSignal() <-chan struct{} {
	// Note: Return a chan as "<-chan" also prevents callers from
	// closing the channel.
	p.mu.Lock()
	defer p.mu.Unlock()

	return p.getSignalLocked()
}

// WaitOnStateChangedSignal blocks until a state change signal is emitted.
func (p *Pausable) WaitOnStateChangedSignal() struct{} {
	p.mu.Lock()
	stateChangedSignal := p.getSignalLocked()
	p.mu.Unlock()

	return <-stateChangedSignal
}
