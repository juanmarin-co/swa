// Package webidl provides Sobek bindings shared by SWA interfaces.
package webidl

import (
	"errors"

	"github.com/grafana/sobek"
)

// Slots associates private Go state with an object without keeping it alive.
// Capture the WeakMap methods before user code can replace them.
type Slots[T any] struct {
	rt       *sobek.Runtime
	values   *sobek.Object
	get, set sobek.Callable
}

// String performs DOMString conversion, preserving lone UTF-16 surrogates.
func String(rt *sobek.Runtime, value sobek.Value) sobek.Value {
	// Sobek's ToString can return a non-string primitive.
	switch v := value.ToString().(type) {
	case sobek.String:
		return v
	case *sobek.Symbol:
		panic(rt.NewTypeError("Cannot convert a Symbol value to a string"))
	default:
		return rt.ToValue(v.String())
	}
}

func Dictionary(rt *sobek.Runtime, value sobek.Value) *sobek.Object {
	if sobek.IsUndefined(value) || sobek.IsNull(value) {
		return nil
	}

	obj, ok := value.(*sobek.Object)
	if !ok {
		panic(rt.NewTypeError("Expected an options object"))
	}

	return obj
}

func Member(obj *sobek.Object, key string) sobek.Value {
	if obj != nil {
		if value := obj.Get(key); value != nil {
			return value
		}
	}

	return sobek.Undefined()
}

func NewSlots[T any](rt *sobek.Runtime) (*Slots[T], error) {
	values, err := rt.New(rt.GlobalObject().Get("WeakMap"))
	if err != nil {
		return nil, err
	}

	get, getOK := sobek.AssertFunction(values.Get("get"))
	set, setOK := sobek.AssertFunction(values.Get("set"))
	if !getOK || !setOK {
		return nil, errors.New("missing WeakMap methods")
	}

	return &Slots[T]{rt: rt, values: values, get: get, set: set}, nil
}

func (s *Slots[T]) Get(obj sobek.Value) *T {
	// Go callers can pass a typed nil, which Sobek would treat as an object.
	key, ok := obj.(*sobek.Object)
	if !ok || key == nil {
		return nil
	}

	value, err := s.get(s.values, key)
	if err != nil {
		panic(err)
	}

	data, _ := value.Export().(*T)
	return data
}

func (s *Slots[T]) Set(obj *sobek.Object, data *T) {
	if _, err := s.set(s.values, obj, s.rt.ToValue(data)); err != nil {
		panic(err)
	}
}
