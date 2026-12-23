// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package terminal

import (
	"bufio"
	"fmt"
	"image"
	"os"
	"strings"
	"testing"
	"time"

	"cogentcore.org/core/core"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/units"
	"github.com/stretchr/testify/assert"
	"golang.org/x/term"
)

// sizeTest is a terminal in a window next to a frame whose width changes
// in several layouts in a row, and with that the size of the terminal.
type sizeTest struct {
	b    *core.Body
	tm   *Terminal
	side *core.Frame

	// width is the width of the side frame.
	width float32

	// sizes are the sizes of the terminal after each layout.
	sizes []image.Point

	// resizes are the sizes sent to [Terminal.OnResize].
	resizes []image.Point
}

// newSizeTest makes the test, without showing its window. The program
// writes the size that it has when it starts, and then for each line of
// its input, the line with the size that it has then.
func newSizeTest() *sizeTest {
	st := &sizeTest{width: 5}
	st.b = core.NewBody()
	fr := core.NewFrame(st.b)
	fr.Styler(func(s *styles.Style) {
		s.Grow.Set(1, 1)
		s.Min.Set(units.Dp(800), units.Dp(300))
	})
	st.side = core.NewFrame(fr)
	st.side.Styler(func(s *styles.Style) {
		s.Min.X.Dp(st.width)
		s.Max.X.Dp(st.width)
	})
	st.tm = NewTerminal(fr)
	lastTerminal = st.tm
	st.tm.Func = func(in, out *os.File) error {
		size := func(what string) {
			w, h, _ := term.GetSize(int(out.Fd()))
			fmt.Fprintf(out, "%s at %d %d\n", what, w, h)
		}
		size("start")
		rd := bufio.NewReader(in)
		for {
			ln, err := rd.ReadString('\n')
			if err != nil {
				return err
			}
			size(strings.TrimSpace(ln))
		}
	}
	st.tm.OnResize(func(cols, rows int) {
		st.resizes = append(st.resizes, image.Pt(cols, rows))
	})
	return st
}

// changeSize changes the size of the terminal in each of
// the next n layouts, starting after the next render.
func (st *sizeTest) changeSize(n int) {
	st.side.Defer(func() {
		st.sizes = append(st.sizes, st.tm.size)
		if n == 0 {
			return
		}
		st.width += 40
		st.side.Update()
		st.side.NeedsLayout()
		st.changeSize(n - 1)
	})
}

// show shows the window, which is closed at the end of the test.
func (st *sizeTest) show(t *testing.T) {
	st.b.RunWindow()
	t.Cleanup(func() {
		st.b.AsyncLock()
		st.b.Close()
		st.b.AsyncUnlock()
	})
}

// waitSize waits for the program to write the given
// text with the given size.
func (st *sizeTest) waitSize(t *testing.T, what string, sz image.Point) {
	t.Helper()
	ln := fmt.Sprintf("%s at %d %d", what, sz.X, sz.Y)
	waitFor(t, st.b, ln, func() bool { return hasOutputLine(st.tm, ln) })
}

// TestTerminalStartSize tests that the program is started with the size
// that the terminal has after several layouts with different sizes when
// it is first shown, without any resizes, and that later changes of the
// size in several layouts are one resize, to the last size.
func TestTerminalStartSize(t *testing.T) {
	const n = 5
	st := newSizeTest()
	st.tm.sizeDelay = 200 * time.Millisecond // in case the test runs slowly
	st.changeSize(n)
	st.show(t)
	waitFor(t, st.b, "the start", func() bool {
		return len(st.sizes) == n+1 && strings.Contains(linesText(st.tm), "start at")
	})
	st.b.AsyncLock()
	first, last := st.sizes[0], st.sizes[n]
	assert.Greater(t, first.X, last.X+10, "the layouts have different sizes")
	assert.Empty(t, st.resizes)
	st.b.AsyncUnlock()
	st.waitSize(t, "start", last)

	st.b.AsyncLock()
	st.sizes = nil
	st.changeSize(n)
	st.side.NeedsRender()
	st.b.AsyncUnlock()
	waitFor(t, st.b, "the resize", func() bool {
		return len(st.sizes) == n+1 && len(st.resizes) > 0 && st.resizes[len(st.resizes)-1] == st.sizes[n]
	})
	st.b.AsyncLock()
	now := st.sizes[n]
	assert.Greater(t, last.X, now.X+10)
	assert.Equal(t, []image.Point{now}, st.resizes)
	st.tm.Run("resized")
	st.b.AsyncUnlock()
	st.waitSize(t, "resized", now)
	assert.Equal(t, 1, strings.Count(linesText(st.tm), "start at"), "started once")
}

// TestTerminalEarlyStart tests that calling [Terminal.Start] starts the
// program right away, before the terminal is shown, and that it then gets
// the size of the terminal in one resize.
func TestTerminalEarlyStart(t *testing.T) {
	const n = 3
	st := newSizeTest()
	st.tm.sizeDelay = 200 * time.Millisecond
	assert.NoError(t, st.tm.Start())
	assert.True(t, st.tm.IsRunning())
	st.changeSize(n)
	st.show(t)
	st.waitSize(t, "start", image.Pt(80, 24))
	waitFor(t, st.b, "the resize", func() bool {
		return len(st.sizes) == n+1 && len(st.resizes) > 0 && st.resizes[len(st.resizes)-1] == st.sizes[n]
	})
	st.b.AsyncLock()
	defer st.b.AsyncUnlock()
	assert.Equal(t, 1, len(st.resizes))
}

// TestTerminalEarlyInput tests that input before the program
// has been started is sent to it when it is.
func TestTerminalEarlyInput(t *testing.T) {
	st := newSizeTest()
	st.tm.Run("early")
	st.show(t)
	waitFor(t, st.b, "the output", func() bool {
		return strings.Contains(linesText(st.tm), "early at")
	})
	st.b.AsyncLock()
	defer st.b.AsyncUnlock()
	assert.Empty(t, st.resizes)
}
