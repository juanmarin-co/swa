// Package abortsignal installs the synchronous DOM AbortSignal API in Sobek.
package abortsignal

import (
	"errors"
	"slices"
	"weak"

	"github.com/grafana/sobek"
	"github.com/juanmarin-co/swa/internal/events"
	"github.com/juanmarin-co/swa/internal/webidl"
	"github.com/juanmarin-co/swa/pkg/domexception"
	"github.com/juanmarin-co/swa/pkg/eventtarget"
)

type access = events.Access[events.SignalHooks]

// Factory creates aborted signals and combines signals in one runtime.
type Factory struct {
	access
	rt         *sobek.Runtime
	binding    *webidl.Binding
	targets    *events.TargetHooks
	exceptions *domexception.Factory
	slots      *webidl.Slots[signal]
	anySignal  sobek.Callable
}

type signal struct {
	events.Signal
	obj        *sobek.Object
	sources    []*signal
	link       *dependent
	dependents []*dependent
}

// A long-lived source must not keep every discarded AbortSignal.any result
// alive. A registered listener, however, must still observe a future abort.
type dependent struct {
	ref      weak.Pointer[signal]
	observed *signal
}

// Install defines AbortSignal, including AbortSignal.abort and AbortSignal.any.
func Install(rt *sobek.Runtime, targets *eventtarget.Factory, exceptions *domexception.Factory) (*Factory, error) {
	if exceptions == nil || exceptions.Runtime() != rt {
		return nil, errors.New("abortsignal: expected a DOMException factory from this runtime")
	}

	if targets == nil || !events.Of(targets).Binding.In(rt) {
		return nil, errors.New("abortsignal: expected an EventTarget factory from this runtime")
	}

	parent := events.Of(targets)
	b, err := webidl.NewBinding(rt, "AbortSignal", 0, parent.Binding, func(sobek.ConstructorCall) *sobek.Object {
		panic(rt.NewTypeError("Illegal constructor"))
	})
	if err != nil {
		return nil, err
	}

	slots, err := webidl.NewSlots[signal](rt)
	if err != nil {
		return nil, err
	}

	f := &Factory{rt: rt, binding: b, targets: parent, exceptions: exceptions, slots: slots}
	b.Attribute("aborted", func(call sobek.FunctionCall) sobek.Value {
		return rt.ToValue(f.require(call.This).Aborted())
	}, nil)
	b.Attribute("reason", func(call sobek.FunctionCall) sobek.Value {
		return f.require(call.This).Reason
	}, nil)
	b.Attribute("onabort", func(call sobek.FunctionCall) sobek.Value {
		s := f.require(call.This)
		if s.Handler == nil {
			return sobek.Null()
		}

		return s.Handler.Callback
	}, f.setHandler)
	b.Method(b.Prototype, "throwIfAborted", 0, func(call sobek.FunctionCall) sobek.Value {
		s := f.require(call.This)
		if s.Aborted() {
			panic(s.Reason)
		}

		return sobek.Undefined()
	})
	b.Method(b.Constructor, "abort", 0, func(call sobek.FunctionCall) sobek.Value {
		return f.Abort(call.Argument(0))
	})
	f.anySignal = b.Method(b.Constructor, "any", 1, f.combine)
	if err := b.Publish(); err != nil {
		return nil, err
	}

	hooks := events.Of(f)
	hooks.Runtime = rt
	hooks.Create = f.controlledSignal

	return f, nil
}

// Abort returns an already-aborted signal without firing an event.
func (f *Factory) Abort(reason ...sobek.Value) *sobek.Object {
	s := f.create()
	var value sobek.Value
	if len(reason) > 0 {
		value = reason[0]
	}

	s.Reason = f.abortReason(value)
	return s.obj
}

// Any creates a signal that aborts with the first of its sources.
func (f *Factory) Any(signals ...*sobek.Object) (*sobek.Object, error) {
	items := make([]any, len(signals))
	for i, obj := range signals {
		items[i] = obj
	}

	value, err := f.anySignal(f.binding.Constructor, f.rt.NewArray(items...))
	if err != nil {
		return nil, err
	}

	return value.(*sobek.Object), nil
}

func (f *Factory) controlledSignal() (*sobek.Object, func(sobek.Value)) {
	s := f.create()
	return s.obj, func(reason sobek.Value) { f.abort(s, reason) }
}

func (f *Factory) create() *signal {
	s := &signal{obj: f.rt.CreateObject(f.binding.Prototype)}
	s.Reason = sobek.Undefined()
	s.Registrations = make(map[*events.Listener]struct{})
	f.slots.Set(s.obj, s)
	f.targets.Slots.Set(s.obj, &events.Target{Signal: &s.Signal})

	return s
}

func (f *Factory) require(value sobek.Value) *signal {
	s := f.slots.Get(value)
	if s == nil {
		panic(f.rt.NewTypeError("Expected an AbortSignal"))
	}

	return s
}

func (f *Factory) abortReason(value sobek.Value) sobek.Value {
	if value == nil || sobek.IsUndefined(value) {
		return f.exceptions.New("The operation was aborted.", "AbortError")
	}

	return value
}

func (f *Factory) setHandler(call sobek.FunctionCall) sobek.Value {
	s := f.require(call.This)
	callback := call.Argument(0)
	if _, ok := sobek.AssertFunction(callback); !ok {
		if s.Handler != nil {
			s.Handler.Remove()
			s.Handler = nil
		}

		return sobek.Undefined()
	}

	// Replacing onabort preserves its place relative to other listeners.
	if s.Handler == nil {
		t := f.targets.Slots.Get(s.obj)
		s.Handler = &events.Listener{Target: t, Kind: f.rt.ToValue("abort")}
		t.Add(s.Handler)
	}

	s.Handler.Callback = callback
	return sobek.Undefined()
}

func (f *Factory) combine(call sobek.FunctionCall) sobek.Value {
	var inputs []*signal
	f.rt.ForOf(call.Argument(0), func(value sobek.Value) bool {
		inputs = append(inputs, f.require(value))
		return true
	})

	result := f.create()
	for _, input := range inputs {
		if input.Aborted() {
			result.Reason = input.Reason
			return result.obj
		}
	}

	// Subscribe directly to the original sources, not to intermediate
	// composites. Each source then sees its dependents in creation order.
	result.link = &dependent{ref: weak.Make(result)}
	result.Observe = result.observe
	seen := make(map[*signal]bool)
	for _, input := range inputs {
		sources := input.sources
		if input.link == nil {
			sources = []*signal{input}
		}

		for _, source := range sources {
			if !seen[source] {
				seen[source] = true
				result.sources = append(result.sources, source)
				source.subscribe(result.link)
			}
		}
	}

	return result.obj
}

func (s *signal) observe(active bool) {
	if active {
		s.link.observed = s
	} else {
		s.link.observed = nil
	}
}

func (s *signal) subscribe(link *dependent) {
	// Prune dead links before growing the ordered list.
	if len(s.dependents) == cap(s.dependents) {
		s.dependents = slices.DeleteFunc(s.dependents, func(d *dependent) bool {
			return d.ref.Value() == nil
		})
	}

	s.dependents = append(s.dependents, link)
}

func (f *Factory) abort(s *signal, reason sobek.Value) {
	if s.Aborted() {
		return
	}

	// Mark every affected signal before invoking JS. A listener may abort a
	// different source of the same composite, but the first reason wins.
	s.Reason = f.abortReason(reason)
	var dependents []*signal
	for _, link := range s.dependents {
		d := link.ref.Value()
		if d == nil {
			continue
		}

		d.Reason = s.Reason
		d.sources, d.link, d.Observe = nil, nil, nil
		dependents = append(dependents, d)

		// The link is shared by all sources. Disarm it before reentrant aborts.
		*link = dependent{}
	}

	s.dependents = nil
	f.notify(s)
	for _, dependent := range dependents {
		f.notify(dependent)
	}
}

func (f *Factory) notify(s *signal) {
	// Listener removal is an abort algorithm, not itself an event listener.
	for l := range s.Registrations {
		l.Remove()
	}

	f.targets.Fire(s.obj, "abort")
}
