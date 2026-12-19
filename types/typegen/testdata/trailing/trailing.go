// Package trailing has types with a types:add directive at the end of
// the line of their declaration, for the tests of typegen (#972).
package trailing

// Registers is a map type added with a directive at the end of its line.
type Registers map[string]string //types:add

// Save saves the registers.
func (r Registers) Save(filename string) error { //types:add
	return nil
}

// Num is a number type added with a directive at the end of its line.
type Num int //types:add

// Point is a struct type added with a directive after its brace.
type Point struct { //types:add
	X, Y int
}

// Skipped has no directive, so it is not added.
type Skipped int
