// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package translate

import "strings"

// These are the names of plural forms, as in the Unicode CLDR:
// https://www.unicode.org/cldr/charts/latest/supplemental/language_plural_rules.html
const (
	Zero  = "zero"
	One   = "one"
	Two   = "two"
	Few   = "few"
	Many  = "many"
	Other = "other"
)

// RightToLeft returns whether the given
// language is written from right to left.
func RightToLeft(language string) bool {
	switch baseLanguage(language) {
	case "ar", "he", "fa", "ur", "yi", "ps", "sd", "ug", "dv", "ckb":
		return true
	}
	return false
}

// PluralForms returns the names of the plural forms that
// the given language has for whole numbers.
func PluralForms(language string) []string {
	switch baseLanguage(language) {
	case "ja", "ko", "zh", "vi", "th", "id", "ms", "lo", "my":
		return []string{Other}
	case "ru", "uk", "be", "pl":
		return []string{One, Few, Many}
	case "cs", "sk", "hr", "sr", "bs", "lt", "ro":
		return []string{One, Few, Other}
	case "lv":
		return []string{Zero, One, Other}
	case "sl":
		return []string{One, Two, Few, Other}
	case "he":
		return []string{One, Two, Other}
	case "ar":
		return []string{Zero, One, Two, Few, Many, Other}
	}
	return []string{One, Other}
}

// pluralForm returns the name of the plural form
// of the given language for the given number.
func pluralForm(language string, n int) string {
	if n < 0 {
		n = -n
	}
	n10, n100 := n%10, n%100
	teen := n100 >= 11 && n100 <= 19
	few := n10 >= 2 && n10 <= 4 && (n100 < 12 || n100 > 14)

	switch baseLanguage(language) {
	case "ja", "ko", "zh", "vi", "th", "id", "ms", "lo", "my":
		return Other
	case "fr", "pt", "hi", "fa", "bn", "hy":
		if n <= 1 && language != "pt-PT" || n == 1 {
			return One
		}
		return Other
	case "ru", "uk", "be":
		switch {
		case n10 == 1 && n100 != 11:
			return One
		case few:
			return Few
		}
		return Many
	case "pl":
		switch {
		case n == 1:
			return One
		case few:
			return Few
		}
		return Many
	case "hr", "sr", "bs":
		switch {
		case n10 == 1 && n100 != 11:
			return One
		case few:
			return Few
		}
		return Other
	case "cs", "sk":
		switch {
		case n == 1:
			return One
		case n >= 2 && n <= 4:
			return Few
		}
		return Other
	case "lt":
		switch {
		case teen || n10 == 0:
			return Other
		case n10 == 1:
			return One
		}
		return Few
	case "lv":
		switch {
		case teen || n10 == 0:
			return Zero
		case n10 == 1:
			return One
		}
		return Other
	case "ro":
		switch {
		case n == 1:
			return One
		case n == 0 || n100 >= 1 && n100 <= 19:
			return Few
		}
		return Other
	case "sl":
		switch n100 {
		case 1:
			return One
		case 2:
			return Two
		case 3, 4:
			return Few
		}
		return Other
	case "he":
		switch n {
		case 1:
			return One
		case 2:
			return Two
		}
		return Other
	case "ar":
		switch {
		case n == 0:
			return Zero
		case n == 1:
			return One
		case n == 2:
			return Two
		case n100 >= 3 && n100 <= 10:
			return Few
		case n100 >= 11:
			return Many
		}
		return Other
	}
	if n == 1 {
		return One
	}
	return Other
}

// baseLanguage returns the language of the given
// language tag, without its script or region.
func baseLanguage(tag string) string {
	base, _, _ := strings.Cut(tag, "-")
	return strings.ToLower(base)
}
