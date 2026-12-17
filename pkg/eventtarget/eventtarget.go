// Package eventtarget installs the standalone DOM EventTarget interface in Sobek.
package eventtarget

import (
	"errors"
	"fmt"
	"slices"

	"github.com/grafana/sobek"
	"github.com/juanmarin-co/swa/internal/events"
	"github.com/juanmarin-co/swa/internal/webidl"
	"github.com/juanmarin-co/swa/pkg/domexception"
	"github.com/juanmarin-co/swa/pkg/event"
)

// Options controls capture, one-shot and passive listeners and cancellation.
type Options struct {
	Capture, Once, Passive bool
	Signal                 *sobek.Object
}

type access = events.Access[events.TargetHooks]

// Factory creates targets and manages their listeners and dispatch.
type Factory struct {
	access
	rt                         *sobek.Runtime
	prototype                  *sobek.Object
	events                     *event.Factory
	slots                      *webidl.Slots[events.Target]
	add, remove, dispatchEvent sobek.Callable

	// OnListenerException receives exceptions thrown by listeners. They do
	// not cancel the event or propagate to the caller of DispatchEvent.
	OnListenerException func(*sobek.Exception)
}

// Install defines EventTarget using the runtime's Event and DOMException
// factories. Call InstallGlobal separately to make the global object a target.
func Install(rt *sobek.Runtime, base *event.Factory, exceptions *domexception.Factory) (*Factory, error) {
	if base == nil || !events.Of(base).Binding.In(rt) {
		return nil, errors.New("eventtarget: expected an Event factory from this runtime")
	}

	if exceptions == nil || exceptions.Runtime() != rt {
		return nil, errors.New("eventtarget: expected a DOMException factory from this runtime")
	}

	slots, err := webidl.NewSlots[events.Target](rt)
	if err != nil {
		return nil, err
	}

	b, err := webidl.NewBinding(rt, "EventTarget", 0, nil, func(call sobek.ConstructorCall) *sobek.Object {
		slots.Set(call.This, &events.Target{})
		return call.This
	})
	if err != nil {
		return nil, err
	}

	f := &Factory{rt: rt, prototype: b.Prototype, events: base, slots: slots}
	f.add = b.Method(b.Prototype, "addEventListener", 2, f.addEventListener)
	f.remove = b.Method(b.Prototype, "removeEventListener", 2, f.removeEventListener)
	f.dispatchEvent = b.Method(b.Prototype, "dispatchEvent", 1, func(call sobek.FunctionCall) sobek.Value {
		obj, t := f.receiver(call.This)
		e := events.Of(base).State(call.Argument(0))
		if e.Dispatching {
			panic(exceptions.New("Event is already being dispatched", "InvalidStateError"))
		}

		e.Trusted = false
		f.dispatch(obj, t, call.Argument(0), e)

		return rt.ToValue(!e.Canceled)
	})
	if err := b.Publish(); err != nil {
		return nil, err
	}

	hooks := events.Of(f)
	hooks.Binding, hooks.Slots, hooks.Fire = b, slots, f.fire

	return f, nil
}

// New creates a standalone EventTarget.
func (f *Factory) New() *sobek.Object {
	obj := f.rt.CreateObject(f.prototype)
	f.slots.Set(obj, &events.Target{})

	return obj
}

// InstallGlobal makes the runtime's global object a target without changing
// its prototype or replacing existing global functions.
func (f *Factory) InstallGlobal() error {
	global := f.rt.GlobalObject()
	properties := global.GetOwnPropertyNames()
	names := []string{"addEventListener", "removeEventListener", "dispatchEvent"}
	for _, name := range names {
		if slices.Contains(properties, name) {
			return fmt.Errorf("eventtarget: global %s already exists", name)
		}
	}

	for _, name := range names {
		if err := global.DefineDataProperty(name, f.prototype.Get(name), sobek.FLAG_TRUE, sobek.FLAG_TRUE, sobek.FLAG_FALSE); err != nil {
			return err
		}
	}

	f.slots.Set(global, &events.Target{})
	return nil
}

// AddEventListener registers callback once per (target, type, callback, capture).
// Retain the same Sobek value to remove the registration later.
func (f *Factory) AddEventListener(obj *sobek.Object, kind string, callback sobek.Value, options ...Options) error {
	value := sobek.Undefined()
	if len(options) > 0 {
		opts := options[0]
		dict := f.rt.CreateObject(nil)
		for name, flag := range map[string]bool{"capture": opts.Capture, "once": opts.Once, "passive": opts.Passive} {
			if err := dict.Set(name, flag); err != nil {
				return err
			}
		}

		if opts.Signal != nil {
			if err := dict.Set("signal", opts.Signal); err != nil {
				return err
			}
		}

		value = dict
	}

	_, err := f.add(obj, f.rt.ToValue(kind), callback, value)
	return err
}

// RemoveEventListener removes a matching registration, if present.
func (f *Factory) RemoveEventListener(obj *sobek.Object, kind string, callback sobek.Value, capture ...bool) error {
	_, err := f.remove(obj, f.rt.ToValue(kind), callback, f.rt.ToValue(len(capture) > 0 && capture[0]))
	return err
}

// DispatchEvent synchronously invokes listeners. The result is false if the
// event was canceled. Dispatch errors are separate from listener exceptions.
func (f *Factory) DispatchEvent(obj, event *sobek.Object) (bool, error) {
	result, err := f.dispatchEvent(obj, event)
	if err != nil {
		return false, err
	}

	return result.ToBoolean(), nil
}

func (f *Factory) receiver(value sobek.Value) (*sobek.Object, *events.Target) {
	if sobek.IsUndefined(value) || sobek.IsNull(value) {
		value = f.rt.GlobalObject()
	}

	t := f.slots.Get(value)
	if t == nil {
		panic(f.rt.NewTypeError("Expected an EventTarget"))
	}

	return value.(*sobek.Object), t
}

func (f *Factory) registration(call sobek.FunctionCall) *events.Listener {
	_, t := f.receiver(call.This)
	if len(call.Arguments) < 2 {
		panic(f.rt.NewTypeError("Expected an event type and listener"))
	}

	l := &events.Listener{Target: t, Kind: webidl.String(f.rt, call.Argument(0))}
	callback := call.Argument(1)
	if callback != nil && !sobek.IsNull(callback) && !sobek.IsUndefined(callback) {
		obj, ok := callback.(*sobek.Object)
		if !ok || obj == nil {
			panic(f.rt.NewTypeError("Expected a listener object"))
		}

		l.Callback = obj
	}

	if opts, ok := call.Argument(2).(*sobek.Object); ok {
		l.Capture = webidl.Member(opts, "capture").ToBoolean()
	} else {
		l.Capture = call.Argument(2).ToBoolean()
	}

	return l
}

func (f *Factory) addEventListener(call sobek.FunctionCall) sobek.Value {
	l := f.registration(call)
	if opts, ok := call.Argument(2).(*sobek.Object); ok {
		l.Once = webidl.Member(opts, "once").ToBoolean()
		l.Passive = webidl.Member(opts, "passive").ToBoolean()
		if value := webidl.Member(opts, "signal"); !sobek.IsUndefined(value) {
			t := f.slots.Get(value)
			if t == nil || t.Signal == nil {
				panic(f.rt.NewTypeError("Expected an AbortSignal"))
			}

			l.Signal = t.Signal
			if l.Signal.Aborted() {
				return sobek.Undefined()
			}
		}
	}

	if l.Callback != nil && find(l) == nil {
		l.Target.Add(l)
		if l.Signal != nil {
			l.Signal.Registrations[l] = struct{}{}
		}
	}

	return sobek.Undefined()
}

func (f *Factory) removeEventListener(call sobek.FunctionCall) sobek.Value {
	if existing := find(f.registration(call)); existing != nil {
		existing.Remove()
	}

	return sobek.Undefined()
}

func find(key *events.Listener) *events.Listener {
	t := key.Target
	for _, l := range t.Listeners {
		if t.Signal != nil && t.Signal.Handler == l {
			continue
		}

		if l.Capture == key.Capture && l.Callback.StrictEquals(key.Callback) && l.Kind.StrictEquals(key.Kind) {
			return l
		}
	}

	return nil
}

func (f *Factory) fire(obj *sobek.Object, kind string) {
	value := f.events.New(kind)
	e := events.Of(f.events).State(value)
	e.Trusted = true
	f.dispatch(obj, f.slots.Get(obj), value, e)
}

func (f *Factory) dispatch(obj *sobek.Object, t *events.Target, value sobek.Value, e *events.Dispatch) {
	e.Target, e.Dispatching = obj, true
	defer func() {
		e.Dispatching, e.Stopped, e.Immediate, e.Passive = false, false, false, false
	}()

	// Both passes happen at the target, even for non-bubbling events.
	// Each pass sees new registrations since the previous pass, but removal
	// takes effect immediately, including during nested dispatch.
	for _, capture := range []bool{true, false} {
		if e.Stopped {
			break
		}

		for _, l := range slices.Clone(t.Listeners) {
			if l.Target == nil || l.Capture != capture || !l.Kind.StrictEquals(e.Kind) {
				continue
			}

			if l.Once {
				l.Remove()
			}

			e.Passive = l.Passive
			f.invoke(l.Callback, obj, value)
			e.Passive = false
			if e.Immediate {
				break
			}
		}
	}
}

func (f *Factory) invoke(callback, receiver, value sobek.Value) {
	ex := f.rt.Try(func() {
		fn, ok := sobek.AssertFunction(callback)
		if !ok {
			receiver = callback
			fn, ok = sobek.AssertFunction(callback.(*sobek.Object).Get("handleEvent"))
			if !ok {
				panic(f.rt.NewTypeError("Listener has no callable handleEvent"))
			}
		}

		if _, err := fn(receiver, value); err != nil {
			panic(err)
		}
	})
	if ex != nil && f.OnListenerException != nil {
		f.OnListenerException(ex)
	}
}
