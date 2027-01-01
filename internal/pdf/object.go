package pdf

type objectKind uint8

const (
	objNull objectKind = iota
	objBool
	objNumber
	objString
	objName
	objRef
	objDict
	objArray
	objStream
)

// The zero value represents PDF null. The tag selects one payload.
type object struct {
	kind    objectKind
	boolean bool
	num     float64
	text    string
	ref     Ref
	dict    Dict
	array   []object
	stream  *Stream
}

func numberObject(n float64) object {
	return object{kind: objNumber, num: n}
}

func boolObject(b bool) object {
	return object{kind: objBool, boolean: b}
}

func stringObject(s string) object {
	return object{kind: objString, text: s}
}

func nameObject(n Name) object {
	return object{kind: objName, text: string(n)}
}

func refObject(r Ref) object {
	return object{kind: objRef, ref: r}
}

func dictObject(d Dict) object {
	return object{kind: objDict, dict: d}
}

func arrayObject(a []object) object {
	return object{kind: objArray, array: a}
}

func streamObject(s *Stream) object {
	return object{kind: objStream, stream: s}
}

func (o object) asNumber() (float64, bool) {
	if o.kind != objNumber {
		return 0, false
	}
	return o.num, true
}

func (o object) asString() (string, bool) {
	if o.kind != objString {
		return "", false
	}
	return o.text, true
}

func (o object) asName() (Name, bool) {
	if o.kind != objName {
		return "", false
	}
	return Name(o.text), true
}

func (o object) asRef() (Ref, bool) {
	if o.kind != objRef {
		return Ref{}, false
	}
	return o.ref, true
}

func (o object) asDict() (Dict, bool) {
	if o.kind != objDict {
		return nil, false
	}
	return o.dict, true
}

func (o object) asArray() ([]object, bool) {
	if o.kind != objArray {
		return nil, false
	}
	return o.array, true
}

func (o object) asStream() (*Stream, bool) {
	if o.kind != objStream {
		return nil, false
	}
	return o.stream, true
}
