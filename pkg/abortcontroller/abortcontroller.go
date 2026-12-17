// Package abortcontroller installs the DOM AbortController interface in Sobek.
package abortcontroller

import (
	"errors"

	"github.com/grafana/sobek"
	"github.com/juanmarin-co/swa/internal/events"
	"github.com/juanmarin-co/swa/internal/webidl"
	"github.com/juanmarin-co/swa/pkg/abortsignal"
)

// Factory creates controllers and aborts their associated signals.
type Factory struct {
	rt        *sobek.Runtime
	prototype *sobek.Object
	signals   *events.SignalHooks
	slots     *webidl.Slots[controller]
	abort     sobek.Callable
}

type controller struct {
	signal *sobek.Object
	abort  func(sobek.Value)
}

// Install defines AbortController using the supplied AbortSignal installation.
func Install(rt *sobek.Runtime, signals *abortsignal.Factory) (*Factory, error) {
	if signals == nil || events.Of(signals).Runtime != rt {
		return nil, errors.New("abortcontroller: expected an AbortSignal factory from this runtime")
	}

	slots, err := webidl.NewSlots[controller](rt)
	if err != nil {
		return nil, err
	}

	f := &Factory{rt: rt, slots: slots, signals: events.Of(signals)}
	b, err := webidl.NewBinding(rt, "AbortController", 0, nil, func(call sobek.ConstructorCall) *sobek.Object {
		return f.create(call.This)
	})
	if err != nil {
		return nil, err
	}

	f.prototype = b.Prototype
	b.Attribute("signal", func(call sobek.FunctionCall) sobek.Value {
		return f.require(call.This).signal
	}, nil)
	f.abort = b.Method(b.Prototype, "abort", 0, func(call sobek.FunctionCall) sobek.Value {
		f.require(call.This).abort(call.Argument(0))
		return sobek.Undefined()
	})
	if err := b.Publish(); err != nil {
		return nil, err
	}

	return f, nil
}

// New creates a controller with a fresh, non-aborted signal.
func (f *Factory) New() *sobek.Object {
	return f.create(f.rt.CreateObject(f.prototype))
}

// Signal returns the original signal associated with a controller.
func (f *Factory) Signal(controller *sobek.Object) *sobek.Object {
	return f.require(controller).signal
}

// Abort synchronously aborts the controller's signal, unless already aborted.
func (f *Factory) Abort(controller *sobek.Object, reason ...sobek.Value) error {
	_, err := f.abort(controller, reason...)
	return err
}

func (f *Factory) create(obj *sobek.Object) *sobek.Object {
	signal, abort := f.signals.Create()
	f.slots.Set(obj, &controller{signal: signal, abort: abort})

	return obj
}

func (f *Factory) require(value sobek.Value) *controller {
	c := f.slots.Get(value)
	if c == nil {
		panic(f.rt.NewTypeError("Expected an AbortController"))
	}

	return c
}
