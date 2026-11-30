package mjml

import "fmt"

// Opt is Rust's Option<T>.
type Opt[T any] struct {
	V  T
	OK bool
}

// Some returns a present value.
func Some[T any](v T) Opt[T] { return Opt[T]{V: v, OK: true} }

// None returns an absent value.
func None[T any]() Opt[T] { return Opt[T]{} }

// Or returns V if OK, else def.
func (o Opt[T]) Or(def T) T {
	if o.OK {
		return o.V
	}
	return def
}

// optString maps a present value to its String form.
func optString[T fmt.Stringer](o Opt[T]) Opt[string] {
	if !o.OK {
		return Opt[string]{}
	}
	return Some(o.V.String())
}
