package mixins

import "sync"

type Notifier struct {
	mu sync.Mutex
	ch chan struct{}
}

func (n *Notifier) Subscribe() <-chan struct{} {
	n.mu.Lock()
	defer n.mu.Unlock()

	if n.ch == nil {
		n.ch = make(chan struct{})
	}

	return n.ch
}

func (n *Notifier) Notify() {
	n.mu.Lock()
	defer n.mu.Unlock()

	if n.ch == nil {
		return
	}

	close(n.ch)
	n.ch = make(chan struct{})
}
