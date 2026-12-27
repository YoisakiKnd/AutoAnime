package ui

import "syscall/js"

// Browser storage is optional (e.g. in a sandboxed web view).
func readDark() bool {
	defer func() { recover() }()
	return js.Global().Get("localStorage").Call("getItem", "autoanime.appearance").String() == "dark"
}
func rememberDark(dark bool) {
	defer func() { recover() }()
	value := "light"
	if dark {
		value = "dark"
	}
	js.Global().Get("localStorage").Call("setItem", "autoanime.appearance", value)
}
