// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package layout

import "cogentcore.org/core/math32"

// FloatPlace is the place of a child in a column with floats.
type FloatPlace struct {
	// Pos is the position of the child relative to the content of the column.
	Pos math32.Vector2

	// Width is the width allocated to the child.
	Width float32
}

// FloatLayout is the layout of a column that has floats.
type FloatLayout struct {
	// Places has the place of each child, by its index.
	Places map[int]FloatPlace

	// Size is the size of the content of the column,
	// with the floats and the space that clearing them adds.
	Size math32.Vector2

	// FloatsWidth is the width that the floats take, on the left and the
	// right side, which is the width of a column that only has floats.
	FloatsWidth float32
}
