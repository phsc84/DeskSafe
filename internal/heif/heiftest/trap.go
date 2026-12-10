package heiftest

// TrapModule returns a tiny WebAssembly module that stands in for libde265:
// it speaks the shim's ABI version 2 and allocates, but ds_decode executes
// `unreachable`, which is how a crash inside the C code shows up in wazero.
// Tests use it to check that a trap ends as an error for that picture,
// never as a crash of the exe (SPEC-thirdparty TP-8, SPEC-images section 9).
func TrapModule() []byte {
	const (
		i32         = 0x7f
		funcType    = 0x60
		exportFunc  = 0x00
		exportMem   = 0x02
		opI32Const  = 0x41
		opEnd       = 0x0b
		opUnreachab = 0x00
	)
	vec := func(items ...[]byte) []byte {
		out := uleb(uint32(len(items)))
		for _, it := range items {
			out = append(out, it...)
		}
		return out
	}
	name := func(s string) []byte { return append(uleb(uint32(len(s))), s...) }
	section := func(id byte, content []byte) []byte {
		return append(append([]byte{id}, uleb(uint32(len(content)))...), content...)
	}
	body := func(code ...byte) []byte {
		b := append([]byte{0}, code...) // no locals
		return append(uleb(uint32(len(b))), b...)
	}
	export := func(n string, kind, idx byte) []byte { return append(name(n), kind, idx) }

	m := []byte{0x00, 'a', 's', 'm', 0x01, 0x00, 0x00, 0x00}
	m = append(m, section(1, vec( // types
		[]byte{funcType, 0, 1, i32},                // () -> i32
		[]byte{funcType, 1, i32, 1, i32},           // (i32) -> i32
		[]byte{funcType, 1, i32, 0},                // (i32) -> ()
		[]byte{funcType, 3, i32, i32, i32, 1, i32}, // (i32, i32, i32) -> i32
	))...)
	m = append(m, section(3, vec([]byte{0}, []byte{1}, []byte{2}, []byte{3}))...) // functions
	m = append(m, section(5, vec([]byte{0x00, 2}))...)                            // memory: 2 pages
	m = append(m, section(7, vec(                                                 // exports
		export("memory", exportMem, 0),
		export("ds_abi_version", exportFunc, 0),
		export("ds_alloc", exportFunc, 1),
		export("ds_free", exportFunc, 2),
		export("ds_decode", exportFunc, 3),
	))...)
	m = append(m, section(10, vec( // code
		body(opI32Const, 2, opEnd),          // ds_abi_version: 2
		body(opI32Const, 0x80, 0x08, opEnd), // ds_alloc: 1024
		body(opEnd),                         // ds_free
		body(opUnreachab, opEnd),            // ds_decode: trap
	))...)
	return m
}

func uleb(v uint32) []byte {
	var out []byte
	for {
		b := byte(v & 0x7f)
		v >>= 7
		if v != 0 {
			out = append(out, b|0x80)
			continue
		}
		return append(out, b)
	}
}
