// Package client provides types and functions for interacting with Warpgate API
package client

import "encoding/json"

// Provider is the owner Warpgate reports for an object a GitOps sync created.
// Such objects are read-only in the admin API until an admin releases them.
type Provider struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// ProviderLabel names the provider that owns an object, or returns "" for one
// created by hand.
func ProviderLabel(p *Provider) string {
	if p == nil {
		return ""
	}
	return p.Label
}

// Nullable is a request field with three states: left out (the zero value,
// with the omitzero tag), sent as null, or sent with a value.
type Nullable[T any] struct {
	Set   bool
	Value *T
}

// Null returns a field sent as an explicit null.
func Null[T any]() Nullable[T] {
	return Nullable[T]{Set: true}
}

// Value returns a field sent with v.
func Value[T any](v T) Nullable[T] {
	return Nullable[T]{Set: true, Value: &v}
}

// IsZero makes the omitzero tag leave out a field that was never set.
func (n Nullable[T]) IsZero() bool {
	return !n.Set
}

// MarshalJSON writes null or the value.
func (n Nullable[T]) MarshalJSON() ([]byte, error) {
	if n.Value == nil {
		return []byte("null"), nil
	}
	return json.Marshal(*n.Value)
}
