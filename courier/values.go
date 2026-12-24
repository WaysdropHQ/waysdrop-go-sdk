package courier

import (
	"encoding/json"
	"net/url"
	"strconv"
)

// Ptr gives a pointer to value, for the optional fields that need one:
// courier.Ptr(12.5).
func Ptr[T any](value T) *T { return &value }

// OptionalID is an id you can set or clear. In a request, a nil *OptionalID
// leaves things as they are.
type OptionalID struct{ id *string }

// SetID sets the field to id.
func SetID(id string) *OptionalID { return &OptionalID{&id} }

// ClearID sends null: it empties the field, for example to take a vehicle
// back from its rider.
func ClearID() *OptionalID { return &OptionalID{} }

// MarshalJSON writes the id, or null.
func (o OptionalID) MarshalJSON() ([]byte, error) { return json.Marshal(o.id) }

// UnmarshalJSON reads the id, or null.
func (o *OptionalID) UnmarshalJSON(data []byte) error { return json.Unmarshal(data, &o.id) }

func setText(v url.Values, name, value string) {
	if value != "" {
		v.Set(name, value)
	}
}

func setInt(v url.Values, name string, value int) {
	if value != 0 {
		v.Set(name, strconv.Itoa(value))
	}
}
