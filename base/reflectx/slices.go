// Copyright (c) 2023, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package reflectx

import (
	"fmt"
	"reflect"
	"sort"
	"strings"
	"time"

	"cogentcore.org/core/base/errors"
)

// This file contains helpful functions for dealing with slices
// in the reflect system

// SliceElementType returns the type of the elements of the given slice (which can be
// a pointer to a slice or a direct slice); just [reflect.Type.Elem] of slice type, but
// using this function bypasses any pointer issues and makes it more explicit what is going on.
func SliceElementType(sl any) reflect.Type {
	return Underlying(reflect.ValueOf(sl)).Type().Elem()
}

// SliceElementValue returns a new [reflect.Value] of the [SliceElementType].
func SliceElementValue(sl any) reflect.Value {
	return NonNilNew(SliceElementType(sl)).Elem()
}

// SliceNewAt inserts a new blank element at the given index in the given slice.
// -1 means the end.
func SliceNewAt(sl any, idx int) {
	up := UnderlyingPointer(reflect.ValueOf(sl))
	np := up.Elem()
	val := SliceElementValue(sl)
	sz := np.Len()
	np = reflect.Append(np, val)
	if idx >= 0 && idx < sz {
		reflect.Copy(np.Slice(idx+1, sz+1), np.Slice(idx, sz))
		np.Index(idx).Set(val)
	}
	up.Elem().Set(np)
}

// SliceDeleteAt deletes the element at the given index in the given slice.
func SliceDeleteAt(sl any, idx int) {
	svl := OnePointerValue(reflect.ValueOf(sl))
	svnp := NonPointerValue(svl)
	svtyp := svnp.Type()
	nval := reflect.New(svtyp.Elem())
	sz := svnp.Len()
	reflect.Copy(svnp.Slice(idx, sz-1), svnp.Slice(idx+1, sz))
	svnp.Index(sz - 1).Set(nval.Elem())
	svl.Elem().Set(svnp.Slice(0, sz-1))
}

// SliceSort sorts a slice of basic values (see [StructSliceSort] for sorting a
// slice-of-struct using a specific field), using float, int, string, and [time.Time]
// conversions.
func SliceSort(sl any, ascending SortOrder) error {
	sv := reflect.ValueOf(sl)
	svnp := NonPointerValue(sv)
	if svnp.Len() == 0 {
		return nil
	}
	eltyp := SliceElementType(sl)
	elnptyp := NonPointerType(eltyp)
	vk := elnptyp.Kind()
	elval := OnePointerValue(svnp.Index(0))
	elif := elval.Interface()

	// try all the numeric types first!
	switch {
	case vk >= reflect.Int && vk <= reflect.Int64:
		sort.Slice(svnp.Interface(), func(i, j int) bool {
			iv := NonPointerValue(svnp.Index(i)).Int()
			jv := NonPointerValue(svnp.Index(j)).Int()
			if ascending {
				return iv < jv
			}
			return iv > jv
		})
		return nil
	case vk >= reflect.Uint && vk <= reflect.Uint64:
		sort.Slice(svnp.Interface(), func(i, j int) bool {
			iv := NonPointerValue(svnp.Index(i)).Uint()
			jv := NonPointerValue(svnp.Index(j)).Uint()
			if ascending {
				return iv < jv
			}
			return iv > jv
		})
		return nil
	case vk >= reflect.Float32 && vk <= reflect.Float64:
		sort.Slice(svnp.Interface(), func(i, j int) bool {
			iv := NonPointerValue(svnp.Index(i)).Float()
			jv := NonPointerValue(svnp.Index(j)).Float()
			if ascending {
				return iv < jv
			}
			return iv > jv
		})
		return nil
	case vk == reflect.Struct && ShortTypeName(elnptyp) == "time.Time":
		sort.Slice(svnp.Interface(), func(i, j int) bool {
			iv := NonPointerValue(svnp.Index(i)).Interface().(time.Time)
			jv := NonPointerValue(svnp.Index(j)).Interface().(time.Time)
			if ascending {
				return iv.Before(jv)
			}
			return jv.Before(iv)
		})
	}

	// this stringer case will likely pick up most of the rest
	switch elif.(type) {
	case fmt.Stringer:
		sort.Slice(svnp.Interface(), func(i, j int) bool {
			iv := NonPointerValue(svnp.Index(i)).Interface().(fmt.Stringer).String()
			jv := NonPointerValue(svnp.Index(j)).Interface().(fmt.Stringer).String()
			if ascending {
				return iv < jv
			}
			return iv > jv
		})
		return nil
	}

	// last resort!
	switch vk {
	case reflect.String:
		sort.Slice(svnp.Interface(), func(i, j int) bool {
			iv := NonPointerValue(svnp.Index(i)).String()
			jv := NonPointerValue(svnp.Index(j)).String()
			if ascending {
				return strings.ToLower(iv) < strings.ToLower(jv)
			}
			return strings.ToLower(iv) > strings.ToLower(jv)
		})
		return nil
	}

	err := fmt.Errorf("SortSlice: unable to sort elements of type: %v", eltyp.String())
	return errors.Log(err)
}

// StructSliceSort sorts the given slice of structs according to the given field
// indexes and sort direction, using bool (false first), float, int, string,
// and [time.Time] conversions. The sort is stable, so that the order of the
// structs with equal values stays the same, as for sorting again.
// It will panic if the field indexes are invalid.
func StructSliceSort(structSlice any, fieldIndex []int, ascending SortOrder) error {
	svnp := NonPointerValue(reflect.ValueOf(structSlice))
	if svnp.Len() == 0 {
		return nil
	}
	less, err := structFieldLess(structSlice, svnp, fieldIndex, ascending)
	if err != nil {
		return err
	}
	sort.SliceStable(svnp.Interface(), less)
	return nil
}

// StructSliceSortIndexes sorts the given indexes of the elements of the given
// slice of structs, as [StructSliceSort] sorts the slice itself, leaving the
// slice as it is: the indexes are then the order of the elements in the
// sorted order. The sort is stable, so that sorting the indexes by one field
// and then another sorts them by the second field and then the first.
func StructSliceSortIndexes(structSlice any, indexes []int, fieldIndex []int, ascending SortOrder) error {
	svnp := NonPointerValue(reflect.ValueOf(structSlice))
	if svnp.Len() == 0 || len(indexes) == 0 {
		return nil
	}
	less, err := structFieldLess(structSlice, svnp, fieldIndex, ascending)
	if err != nil {
		return err
	}
	sort.SliceStable(indexes, func(i, j int) bool {
		return less(indexes[i], indexes[j])
	})
	return nil
}

// structFieldLess returns the function that compares the elements with the
// given indexes of the given slice of structs (its non-pointer value) by
// the field with the given indexes, for [StructSliceSort].
func structFieldLess(structSlice any, svnp reflect.Value, fieldIndex []int, ascending SortOrder) (func(i, j int) bool, error) {
	structNptyp := NonPointerType(SliceElementType(structSlice))
	fld := structNptyp.FieldByIndex(fieldIndex) // not easy to check.
	vk := fld.Type.Kind()
	field := func(i int) reflect.Value {
		return OnePointerValue(svnp.Index(i)).Elem().FieldByIndex(fieldIndex)
	}
	fieldIf := field(0).Interface()

	// try all the numeric types first!
	switch {
	case vk == reflect.Bool:
		return func(i, j int) bool {
			iv, jv := field(i).Bool(), field(j).Bool()
			if ascending {
				return !iv && jv
			}
			return iv && !jv
		}, nil
	case vk >= reflect.Int && vk <= reflect.Int64:
		return func(i, j int) bool {
			iv, jv := field(i).Int(), field(j).Int()
			if ascending {
				return iv < jv
			}
			return iv > jv
		}, nil
	case vk >= reflect.Uint && vk <= reflect.Uint64:
		return func(i, j int) bool {
			iv, jv := field(i).Uint(), field(j).Uint()
			if ascending {
				return iv < jv
			}
			return iv > jv
		}, nil
	case vk >= reflect.Float32 && vk <= reflect.Float64:
		return func(i, j int) bool {
			iv, jv := field(i).Float(), field(j).Float()
			if ascending {
				return iv < jv
			}
			return iv > jv
		}, nil
	case vk == reflect.Struct && ShortTypeName(fld.Type) == "time.Time":
		return func(i, j int) bool {
			iv, jv := field(i).Interface().(time.Time), field(j).Interface().(time.Time)
			if ascending {
				return iv.Before(jv)
			}
			return jv.Before(iv)
		}, nil
	}

	// this stringer case will likely pick up most of the rest
	if _, ok := fieldIf.(fmt.Stringer); ok {
		return func(i, j int) bool {
			iv := field(i).Interface().(fmt.Stringer).String()
			jv := field(j).Interface().(fmt.Stringer).String()
			if ascending {
				return iv < jv
			}
			return iv > jv
		}, nil
	}

	// last resort!
	if vk == reflect.String {
		return func(i, j int) bool {
			iv, jv := strings.ToLower(field(i).String()), strings.ToLower(field(j).String())
			if ascending {
				return iv < jv
			}
			return iv > jv
		}, nil
	}

	err := fmt.Errorf("SortStructSlice: unable to sort on field of type: %v", fld.Type.String())
	return nil, errors.Log(err)
}

// ValueSliceSort sorts a slice of [reflect.Value]s using basic types where possible.
func ValueSliceSort(sl []reflect.Value, ascending SortOrder) error {
	if len(sl) == 0 {
		return nil
	}
	felval := sl[0] // reflect.Value
	eltyp := felval.Type()
	elnptyp := NonPointerType(eltyp)
	vk := elnptyp.Kind()
	elval := OnePointerValue(felval)
	elif := elval.Interface()

	// try all the numeric types first!
	switch {
	case vk >= reflect.Int && vk <= reflect.Int64:
		sort.Slice(sl, func(i, j int) bool {
			iv := NonPointerValue(sl[i]).Int()
			jv := NonPointerValue(sl[j]).Int()
			if ascending {
				return iv < jv
			}
			return iv > jv
		})
		return nil
	case vk >= reflect.Uint && vk <= reflect.Uint64:
		sort.Slice(sl, func(i, j int) bool {
			iv := NonPointerValue(sl[i]).Uint()
			jv := NonPointerValue(sl[j]).Uint()
			if ascending {
				return iv < jv
			}
			return iv > jv
		})
		return nil
	case vk >= reflect.Float32 && vk <= reflect.Float64:
		sort.Slice(sl, func(i, j int) bool {
			iv := NonPointerValue(sl[i]).Float()
			jv := NonPointerValue(sl[j]).Float()
			if ascending {
				return iv < jv
			}
			return iv > jv
		})
		return nil
	case vk == reflect.Struct && ShortTypeName(elnptyp) == "time.Time":
		sort.Slice(sl, func(i, j int) bool {
			iv := NonPointerValue(sl[i]).Interface().(time.Time)
			jv := NonPointerValue(sl[j]).Interface().(time.Time)
			if ascending {
				return iv.Before(jv)
			}
			return jv.Before(iv)
		})
	}

	// this stringer case will likely pick up most of the rest
	switch elif.(type) {
	case fmt.Stringer:
		sort.Slice(sl, func(i, j int) bool {
			iv := NonPointerValue(sl[i]).Interface().(fmt.Stringer).String()
			jv := NonPointerValue(sl[j]).Interface().(fmt.Stringer).String()
			if ascending {
				return iv < jv
			}
			return iv > jv
		})
		return nil
	}

	// last resort!
	switch vk {
	case reflect.String:
		sort.Slice(sl, func(i, j int) bool {
			iv := NonPointerValue(sl[i]).String()
			jv := NonPointerValue(sl[j]).String()
			if ascending {
				return strings.ToLower(iv) < strings.ToLower(jv)
			}
			return strings.ToLower(iv) > strings.ToLower(jv)
		})
		return nil
	}

	err := fmt.Errorf("ValueSliceSort: unable to sort elements of type: %v", eltyp.String())
	return errors.Log(err)
}

// CopySliceRobust robustly copies slices.
func CopySliceRobust(to, from any) error {
	tov := reflect.ValueOf(to)
	fmv := reflect.ValueOf(from)
	tonp := Underlying(tov)
	fmnp := Underlying(fmv)
	totyp := tonp.Type()
	if totyp.Kind() != reflect.Slice {
		err := fmt.Errorf("reflectx.CopySliceRobust: 'to' is not slice, is: %v", totyp.String())
		return errors.Log(err)
	}
	fmtyp := fmnp.Type()
	if fmtyp.Kind() != reflect.Slice {
		err := fmt.Errorf("reflectx.CopySliceRobust: 'from' is not slice, is: %v", fmtyp.String())
		return errors.Log(err)
	}
	fmlen := fmnp.Len()
	if tonp.IsNil() {
		tonp.Set(reflect.MakeSlice(totyp, fmlen, fmlen))
	} else {
		if tonp.Len() > fmlen {
			tonp.SetLen(fmlen)
		}
	}
	for i := range fmlen {
		tolen := tonp.Len()
		if i >= tolen {
			SliceNewAt(to, i)
		}
		SetRobust(PointerValue(tonp.Index(i)).Interface(), fmnp.Index(i).Interface())
	}
	return nil
}
