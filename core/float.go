// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"cogentcore.org/core/styles"
	"cogentcore.org/core/tree"
)

// The layout of widgets with a [styles.Style.Float] in their parent, which
// is a column, is in [layout.Container.LayoutFloats].

// isFloat returns whether the widget floats (see [styles.Style.Float]).
func (wb *WidgetBase) isFloat() bool {
	return wb.Styles.Float != styles.FloatNone && !wb.outOfFlow()
}

// isBlockColumn returns whether the frame is a column that does not wrap,
// in which children can float.
func (fr *Frame) isBlockColumn() bool {
	return fr.Styles.Display == styles.Flex && fr.Styles.Direction == styles.Column && !fr.Styles.Wrap
}

// hasFloats returns whether the frame is a column with floating children.
func (fr *Frame) hasFloats() bool {
	if !fr.isBlockColumn() {
		return false
	}
	has := false
	fr.forVisibleChildren(func(i int, cw Widget, cwb *WidgetBase) bool {
		if cwb.isFloat() {
			has = true
			return tree.Break
		}
		return tree.Continue
	})
	return has
}

// layoutFloats lays out the children of the frame that float, and those
// beside them, from their current sizes, if it has any, and returns whether
// any of their allocations changed.
func (fr *Frame) layoutFloats() bool {
	if !fr.hasFloats() {
		fr.layout.Floats = nil
		return false
	}
	fr.setFloatItems()
	return fr.layout.LayoutFloats()
}
