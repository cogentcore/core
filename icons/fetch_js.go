// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build js

package icons

import (
	"errors"
	"syscall/js"
)

func init() {
	Fetch = fetchJS
}

// fetchJS returns the text at the given URL, with the fetch of the
// browser, which keeps it in its HTTP cache.
func fetchJS(url string) ([]byte, error) {
	type result struct {
		text string
		err  error
	}
	done := make(chan result, 1)
	var then, text, fail js.Func
	fail = js.FuncOf(func(this js.Value, args []js.Value) any {
		msg := "fetch failed"
		if len(args) > 0 {
			msg = args[0].Call("toString").String()
		}
		done <- result{err: errors.New("icons: fetching " + url + ": " + msg)}
		return nil
	})
	text = js.FuncOf(func(this js.Value, args []js.Value) any {
		done <- result{text: args[0].String()}
		return nil
	})
	then = js.FuncOf(func(this js.Value, args []js.Value) any {
		resp := args[0]
		if !resp.Get("ok").Bool() {
			done <- result{err: errors.New("icons: fetching " + url + ": " + resp.Get("status").Call("toString").String())}
			return nil
		}
		resp.Call("text").Call("then", text, fail)
		return nil
	})
	defer then.Release()
	defer text.Release()
	defer fail.Release()
	js.Global().Call("fetch", url).Call("then", then, fail)
	r := <-done
	return []byte(r.text), r.err
}
