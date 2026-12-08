package mixins

import (
	"testing"
	"time"
)

func TestNotifierSubscribeAndNotify(t *testing.T) {
	var n Notifier

	ch := n.Subscribe()
	select {
	case <-ch:
		t.Fatal("a fresh subscription must not be closed")
	default:
	}

	n.Notify()
	select {
	case <-ch:
	default:
		t.Fatal("the subscription must be closed by Notify")
	}

	// A subscription taken after the notification is a fresh channel:
	// it must not be closed.
	ch = n.Subscribe()
	select {
	case <-ch:
		t.Fatal("a subscription taken after Notify must not be closed")
	default:
	}
}

func TestNotifierNotifyWithoutSubscriber(t *testing.T) {
	// A notification with no subscriber must not panic.
	var n Notifier
	n.Notify()

	// Late subscribers must not observe the old notification.
	select {
	case <-n.Subscribe():
		t.Fatal("a subscription after an unobserved Notify must not be closed")
	default:
	}
}

func TestNotifierMultipleSubscribers(t *testing.T) {
	var n Notifier
	first := n.Subscribe()
	second := n.Subscribe()

	n.Notify()

	for _, ch := range [](<-chan struct{}){first, second} {
		select {
		case <-ch:
		default:
			t.Fatal("every subscription must be closed by Notify")
		}
	}
}

// The notifier is shared between the monitor coroutine and the update
// loop; subscribe and notify must be safe to call concurrently.
func TestNotifierConcurrentUse(t *testing.T) {
	var n Notifier

	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < 200; i++ {
			n.Notify()
			n.Subscribe()
		}
	}()

	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("concurrent Notify/Subscribe did not terminate")
	}
}

// waitFor reports whether fn's goroutine finished before the timeout,
// turning a deadlock into a fast, readable test failure.
func waitFor(t *testing.T, label string, done <-chan struct{}) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatalf("%s deadlocked", label)
	}
}
