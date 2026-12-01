//go:build js && wasm

package main

import "syscall/js"

func main() {
	b := &bridge{}
	fn := js.FuncOf(func(this js.Value, args []js.Value) any {
		if len(args) != 1 {
			return `{"error":"invalid local request"}`
		}
		return b.dispatch(args[0].String())
	})
	js.Global().Set("kyrinLocal", fn)
	select {}
}
