package recruit

import "encoding/json"

// Opt is an optional JSON field that tells "absent" from "null": a partial update changes only the fields
// that were sent, and a field sent as null clears it. Set is true when the key was present; Value is nil
// for null.
type Opt[T any] struct {
	Set   bool
	Value *T
}

// UnmarshalJSON records that the key was present.
func (o *Opt[T]) UnmarshalJSON(b []byte) error {
	o.Set = true
	if string(b) == "null" {
		o.Value = nil
		return nil
	}
	var v T
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	o.Value = &v
	return nil
}

// Or returns the value, or def when the field was sent as null (or not sent).
func (o Opt[T]) Or(def T) T {
	if o.Value == nil {
		return def
	}
	return *o.Value
}
