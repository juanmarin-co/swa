// Package events connects the event APIs without exposing their private state
// to embedders or requiring EventTarget to import AbortSignal.
package events

import (
	"slices"

	"github.com/grafana/sobek"
	"github.com/juanmarin-co/swa/internal/webidl"
)

// Access is embedded privately in a factory. The promoted method belongs to
// this package, so only SWA code can retrieve the hooks with Of.
type Access[T any] struct {
	hooks T
}

// EventHooks lets CustomEvent initialize an Event and EventTarget dispatch it.
type EventHooks struct {
	Binding   *webidl.Binding
	Construct func(sobek.ConstructorCall) *sobek.Object
	State     func(sobek.Value) *Dispatch
}

// TargetHooks lets AbortSignal extend EventTarget and fire trusted events.
type TargetHooks struct {
	Binding *webidl.Binding
	Slots   *webidl.Slots[Target]
	Fire    func(*sobek.Object, string)
}

// SignalHooks gives AbortController authority to abort only its own signal.
type SignalHooks struct {
	Runtime *sobek.Runtime
	Create  func() (*sobek.Object, func(sobek.Value))
}

// Dispatch is the event state read or changed by both Event and EventTarget.
type Dispatch struct {
	Kind, Target                  sobek.Value
	Trusted, Dispatching, Passive bool
	Canceled, Stopped, Immediate  bool
}

// Target stores ordinary listeners and the onabort handler in the same order.
type Target struct {
	Listeners []*Listener
	Signal    *Signal
}

type Listener struct {
	Target                 *Target
	Kind, Callback         sobek.Value
	Capture, Once, Passive bool
	Signal                 *Signal
}

// Signal tracks registrations to detach on abort, separately from listeners
// for the abort event itself.
type Signal struct {
	Reason        sobek.Value
	Handler       *Listener
	Registrations map[*Listener]struct{}
	Observe       func(bool)
}

func Of[T any](factory interface{ shared() *T }) *T {
	return factory.shared()
}

func (t *Target) Add(l *Listener) {
	t.Listeners = append(t.Listeners, l)
	if len(t.Listeners) == 1 && t.Signal != nil && t.Signal.Observe != nil {
		t.Signal.Observe(true)
	}
}

func (l *Listener) Remove() {
	t := l.Target
	i := slices.Index(t.Listeners, l)
	t.Listeners = slices.Delete(t.Listeners, i, i+1)
	l.Target = nil
	if len(t.Listeners) == 0 && t.Signal != nil && t.Signal.Observe != nil {
		t.Signal.Observe(false)
	}

	if l.Signal != nil {
		delete(l.Signal.Registrations, l)
	}
}

func (s *Signal) Aborted() bool {
	return !sobek.IsUndefined(s.Reason)
}

func (a *Access[T]) shared() *T {
	return &a.hooks
}
