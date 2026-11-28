// Package pyjson models JSON values the way the Python implementation
// sees them after json.loads: insertion-ordered objects, integers of any
// size, floats, strings, booleans and null. It reproduces json.dumps
// byte for byte and offers the few Python idioms the port relies on
// (truthiness, str(), repr(), dict.get).
//
// A Value is one of:
//
//	nil        JSON null / Python None
//	bool
//	int64      integers that fit
//	*big.Int   larger integers
//	float64
//	string
//	[]Value    lists
//	*Object    dicts (shared by reference, like Python dicts)
package pyjson

import (
	"math/big"
	"slices"
)

// Value is a decoded JSON value (see the package documentation).
type Value = any

// Object is an insertion-ordered string-keyed map, like a Python dict.
type Object struct {
	keys []string
	vals map[string]Value
}

// NewObject returns an empty object.
func NewObject() *Object {
	return &Object{vals: map[string]Value{}}
}

// Obj builds an object from alternating keys and values.
func Obj(kv ...Value) *Object {
	o := NewObject()
	for i := 0; i+1 < len(kv); i += 2 {
		o.Set(kv[i].(string), kv[i+1])
	}
	return o
}

// Len returns the number of keys.
func (o *Object) Len() int {
	if o == nil {
		return 0
	}
	return len(o.keys)
}

// Keys returns the keys in insertion order (a copy).
func (o *Object) Keys() []string {
	if o == nil {
		return nil
	}
	return slices.Clone(o.keys)
}

// Has reports whether key is present ("key in d").
func (o *Object) Has(key string) bool {
	if o == nil {
		return false
	}
	_, ok := o.vals[key]
	return ok
}

// Get returns the value of key, or nil if it is missing (d.get(key)).
func (o *Object) Get(key string) Value {
	if o == nil {
		return nil
	}
	return o.vals[key]
}

// Lookup returns the value and whether the key exists.
func (o *Object) Lookup(key string) (Value, bool) {
	if o == nil {
		return nil, false
	}
	v, ok := o.vals[key]
	return v, ok
}

// Set assigns key; a new key goes to the end, an existing one keeps its place.
func (o *Object) Set(key string, v Value) {
	if _, ok := o.vals[key]; !ok {
		o.keys = append(o.keys, key)
	}
	o.vals[key] = v
}

// Delete removes key if present.
func (o *Object) Delete(key string) {
	if _, ok := o.vals[key]; !ok {
		return
	}
	delete(o.vals, key)
	o.keys = slices.DeleteFunc(o.keys, func(k string) bool { return k == key })
}

// Copy returns a shallow copy (dict(d)).
func (o *Object) Copy() *Object {
	out := &Object{keys: slices.Clone(o.keys), vals: make(map[string]Value, len(o.vals))}
	for k, v := range o.vals {
		out.vals[k] = v
	}
	return out
}

// Update copies all keys of other into o ({**o, **other} / o.update(other)).
func (o *Object) Update(other *Object) {
	if other == nil {
		return
	}
	for _, k := range other.keys {
		o.Set(k, other.vals[k])
	}
}

// DeepCopy copies lists and objects recursively (copy.deepcopy).
func DeepCopy(v Value) Value {
	switch x := v.(type) {
	case []Value:
		out := make([]Value, len(x))
		for i, e := range x {
			out[i] = DeepCopy(e)
		}
		return out
	case *Object:
		if x == nil {
			return x
		}
		out := &Object{keys: slices.Clone(x.keys), vals: make(map[string]Value, len(x.vals))}
		for k, e := range x.vals {
			out.vals[k] = DeepCopy(e)
		}
		return out
	case *big.Int:
		return new(big.Int).Set(x)
	}
	return v
}

// AsObject returns v as an object, or nil if it is not one.
func AsObject(v Value) *Object {
	o, _ := v.(*Object)
	return o
}

// AsList returns v as a list, or nil if it is not one.
func AsList(v Value) []Value {
	l, _ := v.([]Value)
	return l
}

// AsString returns v if it is a string, else "".
func AsString(v Value) string {
	s, _ := v.(string)
	return s
}

// GetObj is AsObject(o.Get(key)): (d.get(key) or {}) for dict values.
func (o *Object) GetObj(key string) *Object { return AsObject(o.Get(key)) }

// GetList is AsList(o.Get(key)): (d.get(key) or []) for list values.
func (o *Object) GetList(key string) []Value { return AsList(o.Get(key)) }

// GetStr returns the value if it is a string, else "" ((d.get(key) or "")
// for string fields).
func (o *Object) GetStr(key string) string { return AsString(o.Get(key)) }

// Or returns v when it is truthy, else the alternative (Python's "v or alt").
func Or(v Value, alt Value) Value {
	if Truthy(v) {
		return v
	}
	return alt
}

// OrStr is Str(Or(v, "")) for values that are strings when set; non-string
// truthy values are converted with str().
func OrStr(v Value) string {
	if !Truthy(v) {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	return Str(v)
}
