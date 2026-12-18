// Copyright (c) 2023, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package reflectx

import (
	"fmt"
	"log/slog"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"cogentcore.org/core/base/errors"
	"cogentcore.org/core/base/iox/jsonx"
)

// WalkFields calls the given walk function on all the exported primary fields of the
// given parent struct value, including those on anonymous embedded
// structs that this struct has. It effectively flattens all of the embedded fields
// of the struct.
//
// It passes the current parent struct, current [reflect.StructField],
// and current field value to the given should and walk functions.
// The walk function also gets the embedded struct field that has the field,
// if any, whose Index is the full index path from the given parent struct.
//
// The given should function is called on every struct field (including
// on embedded structs themselves) to determine whether that field and any fields
// it has embedded should be handled (a return value of true indicates to continue
// down and a value of false indicates to not).
func WalkFields(parent reflect.Value, should func(parent reflect.Value, field reflect.StructField, value reflect.Value) bool, walk func(parent reflect.Value, parentField *reflect.StructField, field reflect.StructField, value reflect.Value)) {
	walkFields(parent, nil, should, walk)
}

func walkFields(parent reflect.Value, parentField *reflect.StructField, should func(parent reflect.Value, field reflect.StructField, value reflect.Value) bool, walk func(parent reflect.Value, parentField *reflect.StructField, field reflect.StructField, value reflect.Value)) {
	typ := parent.Type()
	for i := 0; i < typ.NumField(); i++ {
		field := typ.Field(i)
		if !field.IsExported() {
			continue
		}
		value := parent.Field(i)
		if !should(parent, field, value) {
			continue
		}
		if field.Type.Kind() == reflect.Struct && field.Anonymous {
			// the index of the embedded field is the full index path
			// from the root struct, for multiply embedded fields (#1338)
			if parentField != nil {
				field.Index = slices.Concat(parentField.Index, field.Index)
			}
			walkFields(value, &field, should, walk)
		} else {
			walk(parent, parentField, field, value)
		}
	}
}

// NumAllFields returns the number of elemental fields in the given struct type
// using [WalkFields].
func NumAllFields(parent reflect.Value) int {
	n := 0
	WalkFields(parent,
		func(parent reflect.Value, field reflect.StructField, value reflect.Value) bool {
			return true
		}, func(parent reflect.Value, parentField *reflect.StructField, field reflect.StructField, value reflect.Value) {
			n++
		})
	return n
}

// ValueIsDefault returns whether the given value is equivalent to the
// given string representation used in a field default tag.
func ValueIsDefault(fv reflect.Value, def string) bool {
	kind := fv.Kind()
	if kind >= reflect.Int && kind <= reflect.Complex128 && strings.Contains(def, ":") {
		dtags := strings.Split(def, ":")
		lo, _ := strconv.ParseFloat(dtags[0], 64)
		hi, _ := strconv.ParseFloat(dtags[1], 64)
		vf, err := ToFloat(fv.Interface())
		if err != nil {
			slog.Error("reflectx.ValueIsDefault: error parsing struct field numerical range def tag", "def", def, "err", err)
			return true
		}
		return lo <= vf && vf <= hi
	}
	dtags := strings.Split(def, ",")
	if strings.ContainsAny(def, "{[") { // complex type, so don't split on commas
		dtags = []string{def}
	}
	for _, df := range dtags {
		df = FormatDefault(df)
		if df == "" {
			return fv.IsZero()
		}
		dv := reflect.New(fv.Type())
		err := SetRobust(dv.Interface(), df)
		if err != nil {
			slog.Error("reflectx.ValueIsDefault: error getting value from default struct tag", "defaultStructTag", df, "value", fv, "err", err)
			return false
		}
		if reflect.DeepEqual(fv.Interface(), dv.Elem().Interface()) {
			return true
		}
	}
	return false
}

// SetFromDefaultTags sets the values of fields in the given struct based on
// `default:` default value struct field tags.
func SetFromDefaultTags(v any) error {
	ov := reflect.ValueOf(v)
	if IsNil(ov) {
		return nil
	}
	val := NonPointerValue(ov)
	typ := val.Type()
	for i := 0; i < typ.NumField(); i++ {
		f := typ.Field(i)
		if !f.IsExported() {
			continue
		}
		fv := val.Field(i)
		def := f.Tag.Get("default")
		if NonPointerType(f.Type).Kind() == reflect.Struct && def == "" {
			SetFromDefaultTags(PointerValue(fv).Interface())
			continue
		}
		err := SetFromDefaultTag(fv, def)
		if err != nil {
			return fmt.Errorf("reflectx.SetFromDefaultTags: error setting field %q in object of type %q from val %q: %w", f.Name, typ.Name(), def, err)
		}
	}
	return nil
}

// SetFromDefaultTag sets the given value from the given default tag.
func SetFromDefaultTag(v reflect.Value, def string) error {
	def = FormatDefault(def)
	if def == "" {
		return nil
	}
	return SetRobust(UnderlyingPointer(v).Interface(), def)
}

// ShouldSaver is an interface that types can implement to specify
// whether a value should be included in the result of [NonDefaultFields].
type ShouldSaver interface {

	// ShouldSave returns whether this value should be included in the
	// result of [NonDefaultFields].
	ShouldSave() bool
}

// TODO: it would be good to return a keylist or struct of the fields for
// ordered output, but that may be difficult.

// NonDefaultFields returns a map representing all of the fields of the given
// struct (or pointer to a struct) that have values different than their default
// values as specified by the `default:` struct tag. The resulting map is then typically
// saved using something like JSON or TOML. If a value has no default value, it
// checks whether its value is non-zero. If a field has a `save:"-"` tag, it wil
// not be included in the resulting map. If a field implements [ShouldSaver] and
// returns false, it will not be included in the resulting map.
func NonDefaultFields(v any) map[string]any {
	res := map[string]any{}

	rv := Underlying(reflect.ValueOf(v))
	if IsNil(rv) {
		return nil
	}
	rt := rv.Type()
	nf := rt.NumField()
	for i := range nf {
		fv := rv.Field(i)
		ft := rt.Field(i)
		if !ft.IsExported() || ft.Tag.Get("save") == "-" { // (unexported fields cannot be saved)
			continue
		}
		if ss, ok := reflect.TypeAssert[ShouldSaver](UnderlyingPointer(fv)); ok {
			if !ss.ShouldSave() {
				continue
			}
		}
		def := ft.Tag.Get("default")
		if NonPointerType(ft.Type).Kind() == reflect.Struct && def == "" {
			sfm := NonDefaultFields(fv.Interface())
			if len(sfm) > 0 {
				res[ft.Name] = sfm
			}
			continue
		}
		if !ValueIsDefault(fv, def) {
			res[ft.Name] = fv.Interface()
		}
	}
	return res
}

// FormatDefault converts the given `default:` struct tag string into a format suitable
// for being used as a value in [SetRobust]. If it returns "", the default value
// should not be used.
func FormatDefault(def string) string {
	if def == "" {
		return ""
	}
	if strings.ContainsAny(def, "{[") { // complex type, so don't split on commas and colons
		return strings.ReplaceAll(def, `'`, `"`) // allow single quote to work as double quote for JSON format
	}
	// we split on commas and colons so we get the first item of lists and ranges
	def = strings.Split(def, ",")[0]
	def = strings.Split(def, ":")[0]
	return def
}

// StructTags returns a map[string]string of the tag string from a [reflect.StructTag] value.
func StructTags(tags reflect.StructTag) map[string]string {
	if len(tags) == 0 {
		return nil
	}
	flds := strings.Fields(string(tags))
	smap := make(map[string]string, len(flds))
	for _, fld := range flds {
		cli := strings.Index(fld, ":")
		if cli < 0 || len(fld) < cli+3 {
			continue
		}
		vl := strings.TrimSuffix(fld[cli+2:], `"`)
		smap[fld[:cli]] = vl
	}
	return smap
}

// StringJSON returns an indented JSON string representation
// of the given value for printing/debugging.
func StringJSON(v any) string {
	return string(errors.Log1(jsonx.WriteBytesIndent(v)))
}

// FieldByPath returns the [reflect.Value] of given field within given struct value,
// where the field can be a path with . separators, for fields within struct fields.
func FieldByPath(s reflect.Value, fieldPath string) (reflect.Value, error) {
	sv := Underlying(s)
	if sv.Kind() != reflect.Struct {
		return reflect.Value{}, errors.New("reflectx.FieldByPath: kind is not struct")
	}
	fps := strings.SplitSeq(fieldPath, ".")
	for fp := range fps {
		fv := sv.FieldByName(fp)
		if !fv.IsValid() {
			return reflect.Value{}, errors.New("reflectx.FieldByPath: field name not found: " + fp)
		}
		sv = fv
	}
	return sv, nil
}

// CopyFields copies the named fields from src struct into dest struct.
// Fields can be paths with . separators for sub-fields of fields.
func CopyFields(dest, src any, fields ...string) error {
	dsv := Underlying(reflect.ValueOf(dest))
	if dsv.Kind() != reflect.Struct {
		return errors.New("reflectx.CopyFields: destination kind is not struct")
	}
	ssv := Underlying(reflect.ValueOf(src))
	if ssv.Kind() != reflect.Struct {
		return errors.New("reflectx.CopyFields: source kind is not struct")
	}
	var errs []error
	for _, f := range fields {
		dfv, err := FieldByPath(dsv, f)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		sfv, err := FieldByPath(ssv, f)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		err = SetRobust(PointerValue(dfv).Interface(), sfv.Interface())
		if err != nil {
			errs = append(errs, err)
			continue
		}
	}
	return errors.Join(errs...)
}

// SetFieldsFromMap sets given map[string]any values to fields of given object,
// where the map keys are field paths (with . delimiters for sub-field paths).
// The value can be any appropriate type that applies to the given field.
// A value that is itself a map[string]any, for a field of struct type
// (or pointer to struct, which is allocated if nil), is applied recursively
// to the fields of that struct, so nested tables as decoded from TOML or JSON
// (e.g., PartialRange = {Min = 0.2, Max = 1}) work the same as
// dotted paths ("PartialRange.Min" = 0.2).
// It logs a message for each value that fails to be set, including
// field names that are not found, and returns an error joining all of them.
func SetFieldsFromMap(obj any, vals map[string]any) error {
	objv := reflect.ValueOf(obj)
	npv := NonPointerValue(objv)
	if npv.Kind() == reflect.Map {
		return errors.Log(CopyMapRobust(obj, vals))
	}
	return setFieldsFromMap(objv, vals, "")
}

// setFieldsFromMap is the recursive implementation of [SetFieldsFromMap],
// where prefix is the path of objv within the top-level object, for messages.
// It logs each error at the point of failure.
func setFieldsFromMap(objv reflect.Value, vals map[string]any, prefix string) error {
	var errs []error
	for k, v := range vals {
		path := prefix + k
		fld, err := FieldByPath(objv, k)
		if err != nil {
			errs = append(errs, errors.Log(fmt.Errorf("SetFieldsFromMap: field: %s: %w", path, err)))
			continue
		}
		if sub, ok := v.(map[string]any); ok && NonPointerType(fld.Type()).Kind() == reflect.Struct {
			if fld.Kind() == reflect.Pointer && fld.IsNil() {
				fld.Set(reflect.New(fld.Type().Elem()))
			}
			if err := setFieldsFromMap(fld, sub, path+"."); err != nil {
				errs = append(errs, err)
			}
			continue
		}
		err = SetRobust(PointerValue(fld).Interface(), v)
		if err != nil {
			errs = append(errs, errors.Log(fmt.Errorf("SetFieldsFromMap: was not able to apply value: %v to field: %s: %w", v, path, err)))
		}
	}
	return errors.Join(errs...)
}
