// Copyright (c) 2023, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package types

//core:js-test

import "testing"

func TestFormatDoc(t *testing.T) {
	type test struct {
		doc   string
		name  string
		label string
		want  string
	}
	tests := []test{
		{"UpdateVersion updates the version of the project by one patch version", "UpdateVersion", "Update version", "Update version updates the version of the project by one patch version"},
		{"ToggleSelectionMode toggles the editor between selection mode or not.", "ToggleSelectionMode", "Select element", "Select element toggles the editor between selection mode or not"},
		{"NegativeX is whether to draw. It uses [Plot.NegativeX], not NegativeXAxis or NegativeX.On.", "NegativeX", "Negative X", "Negative X is whether to draw. It uses [Plot.NegativeX], not NegativeXAxis or NegativeX.On."},
		{"cut cuts the text", "cut", "Cut", "Cut cuts the text"},
		{"The Größe", "Größe", "Size", "The Size"},
		{"Unit is the unit of the value", "Unit", "", "Unit is the unit of the value"},
	}
	for _, test := range tests {
		have := FormatDoc(test.doc, test.name, test.label)
		if have != test.want {
			t.Errorf("expected %q but got %q for (%q, %q, %q)", test.want, have, test.doc, test.name, test.label)
		}
	}
}
