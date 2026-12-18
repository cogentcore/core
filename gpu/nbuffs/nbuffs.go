// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package nbuffs expands the WGSL template code of multi-buffer
// variables, whose data is split across a number of storage buffers,
// for their numbers of buffers and values per buffer: see [Expand].
// It has no dependencies, for tools such as gosl, and is used by
// the gpu package (see gpu.ExpandNBuffs and gpu.Device.NBuffs).
package nbuffs

import (
	"fmt"
	"strconv"
	"strings"
)

// A multi-buffer variable has its data split across a number of storage
// buffers, of a number of values each, which are decided when the shaders
// are made, as by gosl with //gosl:nbuffs: the values per buffer as many
// as the device allows in one, and the buffers as many as it allows per
// shader (see gpu.Device.NBuffs). Its WGSL code has regions of template code
// for each of its buffers, which [Expand] repeats for each buffer:
//
//	//gpu:nbuffs Name firstBinding
//	@group(3) @binding({{binding}})
//	var<storage, read_write> Name{{bi}}: array<f32>;
//	//gpu:end
//
// where the region is repeated for each buffer index bi from 0, and these
// are replaced in its lines:
//   - {{bi}}: the buffer index.
//   - {{binding}}: the binding number of the buffer: firstBinding + bi.
//     The shader can reserve binding numbers for the most buffers that the
//     variable can have, for the variables after it in its group to have
//     the same binding numbers for any number of buffers: then the last
//     buffer variable has a gpu.Var.BindingSkip of the number not used.
//   - {{offset}}: the index of the first value of the buffer in the data:
//     the values per buffer * bi.
//   - {{case}}: the case of a switch on the buffer index: case u32(bi), or
//     default for the last buffer.
//
// Anywhere in the code, {{Name.size}} is replaced by the number of values
// per buffer, and {{Name.n}} by the number of buffers, as for the switch
// on the buffer index of a value index: switch ix / {{Name.size}}.

// NBuffs is the number of buffers of a multi-buffer variable, and the
// number of values in each (see [Expand]).
type NBuffs struct {
	// N is the number of buffers.
	N int

	// Size is the number of values per buffer.
	Size int
}

// Expand returns the given WGSL code with its regions of template
// code for the buffers of multi-buffer variables (see above) repeated for
// each of their buffers, and their sizes, for the given numbers of buffers
// and values per buffer by variable name. It panics for a variable that
// has no numbers in nbuffs.
func Expand(code string, nbuffs map[string]NBuffs) string {
	const start, end = "//gpu:nbuffs ", "//gpu:end"
	if !strings.Contains(code, start) && !strings.Contains(code, "{{") {
		return code
	}
	get := func(name, tl string) NBuffs {
		nb, ok := nbuffs[name]
		if !ok || nb.N < 1 || nb.Size < 1 {
			panic(fmt.Sprintf("nbuffs.Expand: no number of buffers and size for the multi-buffer variable %q: %q", name, tl))
		}
		return nb
	}
	lines := strings.Split(code, "\n")
	var b strings.Builder
	for i := 0; i < len(lines); i++ {
		ln := lines[i]
		tl := strings.TrimSpace(ln)
		if !strings.HasPrefix(tl, start) {
			b.WriteString(ln)
			b.WriteByte('\n')
			continue
		}
		f := strings.Fields(strings.TrimPrefix(tl, start))
		if len(f) != 2 {
			panic(fmt.Sprintf("nbuffs.Expand: expected Name firstBinding after %q, got: %q", start, tl))
		}
		name := f[0]
		binding, err := strconv.Atoi(f[1])
		if err != nil {
			panic(fmt.Sprintf("nbuffs.Expand: invalid binding: %q", tl))
		}
		nb := get(name, tl)
		var body []string
		for i++; i < len(lines) && strings.TrimSpace(lines[i]) != end; i++ {
			body = append(body, lines[i])
		}
		if i == len(lines) {
			panic(fmt.Sprintf("nbuffs.Expand: no %s for %q", end, tl))
		}
		for bi := range nb.N {
			cs := "case u32(" + strconv.Itoa(bi) + ")"
			if bi == nb.N-1 {
				cs = "default"
			}
			r := strings.NewReplacer("{{bi}}", strconv.Itoa(bi), "{{binding}}", strconv.Itoa(binding+bi),
				"{{offset}}", strconv.Itoa(nb.Size*bi), "{{case}}", cs)
			for _, bl := range body {
				b.WriteString(r.Replace(bl))
				b.WriteByte('\n')
			}
		}
	}
	res := strings.TrimSuffix(b.String(), "\n")
	for name, nb := range nbuffs {
		res = strings.ReplaceAll(res, "{{"+name+".size}}", strconv.Itoa(nb.Size))
		res = strings.ReplaceAll(res, "{{"+name+".n}}", strconv.Itoa(nb.N))
	}
	return res
}
