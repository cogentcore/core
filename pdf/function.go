// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package pdf

import (
	"math"
)

// function is a PDF function, mapping inputs to outputs.
type function interface {
	eval(in []float64) []float64
}

// floats returns the numbers of an array object.
func (f *File) floats(o Object) []float64 {
	a, ok := f.Resolve(o).(Array)
	if !ok {
		return nil
	}
	out := make([]float64, len(a))
	for i, v := range a {
		out[i], _ = Float(f.Resolve(v))
	}
	return out
}

// function returns the function of the given object (a dictionary,
// a stream, or an array of functions with one output each).
func (f *File) function(o Object) function {
	o = f.Resolve(o)
	if a, ok := o.(Array); ok {
		var fs multiFunc
		for _, v := range a {
			if fn := f.function(v); fn != nil {
				fs = append(fs, fn)
			}
		}
		if len(fs) == 0 {
			return nil
		}
		return fs
	}
	var d Dict
	var st *Stream
	switch x := o.(type) {
	case Dict:
		d = x
	case *Stream:
		d, st = x.Dict, x
	default:
		return nil
	}
	dom := f.floats(d["Domain"])
	rng := f.floats(d["Range"])
	t, _ := Int(f.Resolve(d["FunctionType"]))
	switch t {
	case 0:
		if st == nil {
			return nil
		}
		data, err := f.Decode(st)
		if err != nil {
			return nil
		}
		fn := &sampledFunc{domain: dom, rng: rng, data: data}
		for _, s := range f.floats(d["Size"]) {
			fn.size = append(fn.size, int(s))
		}
		fn.bps, _ = Int(f.Resolve(d["BitsPerSample"]))
		fn.encode = f.floats(d["Encode"])
		fn.decode = f.floats(d["Decode"])
		if len(fn.size) == 0 || fn.bps == 0 || len(dom) < 2*len(fn.size) || len(rng) < 2 {
			return nil
		}
		if fn.encode == nil {
			for _, s := range fn.size {
				fn.encode = append(fn.encode, 0, float64(s-1))
			}
		}
		if fn.decode == nil {
			fn.decode = rng
		}
		return fn
	case 2:
		fn := &expFunc{domain: dom, rng: rng, c0: f.floats(d["C0"]), c1: f.floats(d["C1"])}
		fn.n, _ = Float(f.Resolve(d["N"]))
		if fn.c0 == nil {
			fn.c0 = []float64{0}
		}
		if fn.c1 == nil {
			fn.c1 = []float64{1}
		}
		return fn
	case 3:
		fn := &stitchFunc{domain: dom, bounds: f.floats(d["Bounds"]), encode: f.floats(d["Encode"])}
		fa, _ := f.Resolve(d["Functions"]).(Array)
		for _, v := range fa {
			fn.funcs = append(fn.funcs, f.function(v))
		}
		if len(fn.funcs) == 0 || len(dom) < 2 {
			return nil
		}
		return fn
	case 4:
		if st == nil {
			return nil
		}
		data, err := f.Decode(st)
		if err != nil {
			return nil
		}
		return &psFunc{domain: dom, rng: rng, code: parsePS(data)}
	}
	return nil
}

func clip(v, lo, hi float64) float64 {
	return max(lo, min(hi, v))
}

// clipDomain clips the inputs to the domain.
func clipDomain(in, domain []float64) []float64 {
	out := make([]float64, len(in))
	for i, v := range in {
		if 2*i+1 < len(domain) {
			v = clip(v, domain[2*i], domain[2*i+1])
		}
		out[i] = v
	}
	return out
}

// clipRange clips the outputs to the range.
func clipRange(out, rng []float64) []float64 {
	for i := range out {
		if 2*i+1 < len(rng) {
			out[i] = clip(out[i], rng[2*i], rng[2*i+1])
		}
	}
	return out
}

func interp(x, x0, x1, y0, y1 float64) float64 {
	if x1 == x0 {
		return y0
	}
	return y0 + (x-x0)*(y1-y0)/(x1-x0)
}

// multiFunc is an array of functions with one output each.
type multiFunc []function

func (m multiFunc) eval(in []float64) []float64 {
	var out []float64
	for _, f := range m {
		o := f.eval(in)
		if len(o) > 0 {
			out = append(out, o[0])
		}
	}
	return out
}

// sampledFunc is a type 0 function (samples), with multilinear
// interpolation of up to 1 input dimension and nearest samples for more.
type sampledFunc struct {
	domain, rng, encode, decode []float64
	size                        []int
	bps                         int
	data                        []byte
}

// sample returns the j'th output of the sample at index i.
func (s *sampledFunc) sample(i int) []float64 {
	n := len(s.rng) / 2
	out := make([]float64, n)
	maxv := float64(uint64(1)<<s.bps - 1)
	for j := range n {
		bit := (i*n + j) * s.bps
		var v uint64
		for b := 0; b < s.bps; b += 8 {
			byteI := (bit + b) / 8
			if byteI >= len(s.data) {
				break
			}
			if s.bps < 8 {
				shift := 8 - s.bps - (bit % 8)
				v = uint64(s.data[byteI]>>shift) & (1<<s.bps - 1)
				break
			}
			v = v<<8 | uint64(s.data[byteI])
		}
		out[j] = interp(float64(v), 0, maxv, s.decode[2*j], s.decode[2*j+1])
	}
	return out
}

func (s *sampledFunc) eval(in []float64) []float64 {
	in = clipDomain(in, s.domain)
	idx := make([]float64, len(s.size))
	for i := range s.size {
		var x float64
		if i < len(in) {
			x = in[i]
		}
		e := interp(x, s.domain[2*i], s.domain[2*i+1], s.encode[2*i], s.encode[2*i+1])
		idx[i] = clip(e, 0, float64(s.size[i]-1))
	}
	// the linear index of a sample
	index := func(fl []int) int {
		k, stride := 0, 1
		for i, v := range fl {
			k += v * stride
			stride *= s.size[i]
		}
		return k
	}
	base := make([]int, len(idx))
	for i, v := range idx {
		base[i] = int(math.Floor(v))
	}
	out := s.sample(index(base))
	if len(idx) == 1 && base[0] < s.size[0]-1 {
		t := idx[0] - float64(base[0])
		if t > 0 {
			nx := s.sample(base[0] + 1)
			for j := range out {
				out[j] = out[j]*(1-t) + nx[j]*t
			}
		}
	}
	return clipRange(out, s.rng)
}

// expFunc is a type 2 function (exponential interpolation).
type expFunc struct {
	domain, rng, c0, c1 []float64
	n                   float64
}

func (e *expFunc) eval(in []float64) []float64 {
	in = clipDomain(in, e.domain)
	x := 0.0
	if len(in) > 0 {
		x = in[0]
	}
	xn := math.Pow(x, e.n)
	out := make([]float64, min(len(e.c0), len(e.c1)))
	for i := range out {
		out[i] = e.c0[i] + xn*(e.c1[i]-e.c0[i])
	}
	return clipRange(out, e.rng)
}

// stitchFunc is a type 3 function (stitching of functions).
type stitchFunc struct {
	domain, bounds, encode []float64
	funcs                  []function
}

func (s *stitchFunc) eval(in []float64) []float64 {
	in = clipDomain(in, s.domain)
	x := 0.0
	if len(in) > 0 {
		x = in[0]
	}
	k := 0
	for k < len(s.bounds) && x >= s.bounds[k] {
		k++
	}
	k = min(k, len(s.funcs)-1)
	lo, hi := s.domain[0], s.domain[1]
	if k > 0 && k-1 < len(s.bounds) {
		lo = s.bounds[k-1]
	}
	if k < len(s.bounds) {
		hi = s.bounds[k]
	}
	e0, e1 := 0.0, 1.0
	if 2*k+1 < len(s.encode) {
		e0, e1 = s.encode[2*k], s.encode[2*k+1]
	}
	fn := s.funcs[k]
	if fn == nil {
		return []float64{0}
	}
	return fn.eval([]float64{interp(x, lo, hi, e0, e1)})
}

// psFunc is a type 4 function (PostScript calculator).
type psFunc struct {
	domain, rng []float64
	code        []psOp
}

// psOp is an operation of a PostScript calculator function:
// a number, an operator, or a conditional with its procedures.
type psOp struct {
	num        float64
	op         string
	then, els  []psOp
	isNum, ifs bool
}

// parsePS parses the code of a PostScript calculator function.
func parsePS(data []byte) []psOp {
	lx := newLexer(data, 0)
	lx.refs = false
	lx.skipSpace()
	if lx.pos < len(lx.buf) && lx.buf[lx.pos] == '{' {
		lx.pos++
	}
	ops, _ := parsePSProc(lx)
	return ops
}

// parsePSProc parses a procedure, up to its closing brace.
func parsePSProc(lx *lexer) ([]psOp, bool) {
	var ops []psOp
	var procs [][]psOp
	for {
		t, err := lx.next()
		if err != nil {
			return ops, false
		}
		switch x := t.(type) {
		case delim:
			if x == delimProc {
				p, _ := parsePSProc(lx)
				procs = append(procs, p)
			} else if x == delimProcEnd {
				return ops, true
			}
		case Keyword:
			switch x {
			case "if":
				if len(procs) > 0 {
					ops = append(ops, psOp{ifs: true, then: procs[len(procs)-1]})
				}
				procs = nil
			case "ifelse":
				if len(procs) > 1 {
					ops = append(ops, psOp{ifs: true, then: procs[len(procs)-2], els: procs[len(procs)-1], op: "ifelse"})
				}
				procs = nil
			default:
				ops = append(ops, psOp{op: string(x)})
			}
		case bool:
			v := 0.0
			if x {
				v = 1
			}
			ops = append(ops, psOp{num: v, isNum: true, op: "bool"})
		default:
			if v, ok := Float(t); ok {
				ops = append(ops, psOp{num: v, isNum: true})
			}
		}
	}
}

func (p *psFunc) eval(in []float64) []float64 {
	stack := append([]float64{}, clipDomain(in, p.domain)...)
	stack = runPS(p.code, stack)
	n := len(p.rng) / 2
	if len(stack) < n {
		return clipRange(make([]float64, n), p.rng)
	}
	return clipRange(append([]float64{}, stack[len(stack)-n:]...), p.rng)
}

func b2f(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

// runPS runs PostScript calculator code on the given stack.
func runPS(code []psOp, s []float64) []float64 {
	pop := func() float64 {
		if len(s) == 0 {
			return 0
		}
		v := s[len(s)-1]
		s = s[:len(s)-1]
		return v
	}
	push := func(v float64) { s = append(s, v) }
	for _, o := range code {
		if o.isNum {
			push(o.num)
			continue
		}
		if o.ifs {
			c := pop()
			if c != 0 {
				s = runPS(o.then, s)
			} else if o.op == "ifelse" {
				s = runPS(o.els, s)
			}
			continue
		}
		switch o.op {
		case "add":
			b, a := pop(), pop()
			push(a + b)
		case "sub":
			b, a := pop(), pop()
			push(a - b)
		case "mul":
			b, a := pop(), pop()
			push(a * b)
		case "div":
			b, a := pop(), pop()
			if b != 0 {
				push(a / b)
			} else {
				push(0)
			}
		case "idiv":
			b, a := int(pop()), int(pop())
			if b != 0 {
				push(float64(a / b))
			} else {
				push(0)
			}
		case "mod":
			b, a := int(pop()), int(pop())
			if b != 0 {
				push(float64(a % b))
			} else {
				push(0)
			}
		case "neg":
			push(-pop())
		case "abs":
			push(math.Abs(pop()))
		case "ceiling":
			push(math.Ceil(pop()))
		case "floor":
			push(math.Floor(pop()))
		case "round":
			push(math.Floor(pop() + 0.5))
		case "truncate":
			push(math.Trunc(pop()))
		case "sqrt":
			push(math.Sqrt(math.Max(0, pop())))
		case "sin":
			push(math.Sin(pop() * math.Pi / 180))
		case "cos":
			push(math.Cos(pop() * math.Pi / 180))
		case "atan":
			b, a := pop(), pop()
			d := math.Atan2(a, b) * 180 / math.Pi
			if d < 0 {
				d += 360
			}
			push(d)
		case "exp":
			b, a := pop(), pop()
			push(math.Pow(a, b))
		case "ln":
			push(math.Log(pop()))
		case "log":
			push(math.Log10(pop()))
		case "cvi":
			push(math.Trunc(pop()))
		case "cvr":
		case "eq":
			push(b2f(pop() == pop()))
		case "ne":
			push(b2f(pop() != pop()))
		case "gt":
			b, a := pop(), pop()
			push(b2f(a > b))
		case "ge":
			b, a := pop(), pop()
			push(b2f(a >= b))
		case "lt":
			b, a := pop(), pop()
			push(b2f(a < b))
		case "le":
			b, a := pop(), pop()
			push(b2f(a <= b))
		case "and":
			b, a := int(pop()), int(pop())
			push(float64(a & b))
		case "or":
			b, a := int(pop()), int(pop())
			push(float64(a | b))
		case "xor":
			b, a := int(pop()), int(pop())
			push(float64(a ^ b))
		case "not":
			push(b2f(pop() == 0))
		case "bitshift":
			sh, a := int(pop()), int(pop())
			if sh >= 0 {
				push(float64(a << sh))
			} else {
				push(float64(a >> -sh))
			}
		case "true":
			push(1)
		case "false":
			push(0)
		case "pop":
			pop()
		case "exch":
			b, a := pop(), pop()
			push(b)
			push(a)
		case "dup":
			v := pop()
			push(v)
			push(v)
		case "copy":
			n := int(pop())
			if n > 0 && n <= len(s) {
				s = append(s, s[len(s)-n:]...)
			}
		case "index":
			n := int(pop())
			if n >= 0 && n < len(s) {
				push(s[len(s)-1-n])
			} else {
				push(0)
			}
		case "roll":
			j, n := int(pop()), int(pop())
			if n > 0 && n <= len(s) {
				part := s[len(s)-n:]
				j = ((j % n) + n) % n
				rot := append(append([]float64{}, part[n-j:]...), part[:n-j]...)
				copy(part, rot)
			}
		}
	}
	return s
}
