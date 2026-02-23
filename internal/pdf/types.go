package pdf

// Object is a parsed PDF object value.
// It is one of:
//   - nil (PDF null)
//   - bool
//   - int64
//   - float64
//   - Name
//   - String
//   - Array
//   - Dict
//   - Ref
//   - Stream
type Object interface{}

type Name string

// String is a decoded PDF literal or hex string (raw bytes).
type String []byte

type Array []Object

type Dict map[string]Object

type Ref struct {
	Obj int
	Gen int
}

type Stream struct {
	Dict Dict
	Data []byte // decoded stream bytes (after filters)
}
