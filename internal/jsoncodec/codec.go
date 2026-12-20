package jsoncodec

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/mailru/easyjson"
	"github.com/mailru/easyjson/jlexer"
	"github.com/mailru/easyjson/jwriter"
	"io"
	"math"
	"reflect"
	"strings"
)

func Decode(r io.Reader, dst any) error {
	data, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		return errors.New("null JSON body")
	}
	return Unmarshal(data, dst)
}
func Unmarshal(data []byte, dst any) error {
	if !json.Valid(data) {
		return errors.New("invalid JSON")
	}
	if u, ok := dst.(easyjson.Unmarshaler); ok {
		return easyjson.Unmarshal(data, u)
	}
	l := jlexer.Lexer{Data: data}
	v := reflect.ValueOf(dst)
	if v.Kind() != reflect.Pointer || v.IsNil() {
		return errors.New("invalid JSON destination")
	}
	scalar(&l, v.Elem())
	l.Consumed()
	return l.Error()
}
func Marshal(value any) ([]byte, error) {
	w := jwriter.Writer{}
	write(&w, reflect.ValueOf(value), 0)
	data, err := w.BuildBytes()
	if err == nil && !json.Valid(data) {
		err = errors.New("invalid encoded JSON")
	}
	return data, err
}
func write(w *jwriter.Writer, v reflect.Value, depth int) {
	if depth > 1000 {
		w.Error = errors.New("JSON nesting too deep or cyclic value")
		return
	}
	if !v.IsValid() {
		w.RawString("null")
		return
	}
	if (v.Kind() == reflect.Pointer || v.Kind() == reflect.Interface || v.Kind() == reflect.Slice || v.Kind() == reflect.Map) && v.IsNil() {
		w.RawString("null")
		return
	}
	if v.CanInterface() {
		if m, ok := v.Interface().(easyjson.Marshaler); ok {
			m.MarshalEasyJSON(w)
			return
		}
		if m, ok := v.Interface().(json.Marshaler); ok {
			w.Raw(m.MarshalJSON())
			return
		}
		if v.Kind() != reflect.Pointer {
			p := reflect.New(v.Type())
			p.Elem().Set(v)
			if m, ok := p.Interface().(easyjson.Marshaler); ok {
				m.MarshalEasyJSON(w)
				return
			}
		}
	}
	switch v.Kind() {
	case reflect.Pointer, reflect.Interface:
		write(w, v.Elem(), depth+1)
	case reflect.String:
		w.String(v.String())
	case reflect.Bool:
		w.Bool(v.Bool())
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		w.Int64(v.Int())
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		w.Uint64(v.Uint())
	case reflect.Float32, reflect.Float64:
		if math.IsNaN(v.Float()) || math.IsInf(v.Float(), 0) {
			w.Error = errors.New("invalid JSON float")
			return
		}
		w.Float64(v.Float())
	case reflect.Slice, reflect.Array:
		if v.Type().Elem().Kind() == reflect.Uint8 {
			w.Base64Bytes(v.Bytes())
			return
		}
		w.RawByte('[')
		for i := 0; i < v.Len(); i++ {
			if i > 0 {
				w.RawByte(',')
			}
			write(w, v.Index(i), depth+1)
		}
		w.RawByte(']')
	case reflect.Map:
		if v.Type().Key().Kind() != reflect.String {
			w.Error = fmt.Errorf("unsupported JSON map %s", v.Type())
			return
		}
		w.RawByte('{')
		for i, k := range v.MapKeys() {
			if i > 0 {
				w.RawByte(',')
			}
			w.String(k.String())
			w.RawByte(':')
			write(w, v.MapIndex(k), depth+1)
		}
		w.RawByte('}')
	case reflect.Struct:
		w.RawByte('{')
		n := 0
		for i := 0; i < v.NumField(); i++ {
			f := v.Type().Field(i)
			if f.PkgPath != "" {
				continue
			}
			tag := strings.Split(f.Tag.Get("json"), ",")
			if tag[0] == "-" {
				continue
			}
			fv := v.Field(i)
			if len(tag) > 1 && tag[1] == "omitempty" && empty(fv) {
				continue
			}
			name := tag[0]
			if name == "" {
				name = f.Name
			}
			if n > 0 {
				w.RawByte(',')
			}
			n++
			w.String(name)
			w.RawByte(':')
			write(w, fv, depth+1)
		}
		w.RawByte('}')
	default:
		w.Error = fmt.Errorf("unsupported JSON type %s", v.Type())
	}
}
func empty(v reflect.Value) bool {
	switch v.Kind() {
	case reflect.Array, reflect.Map, reflect.Slice, reflect.String:
		return v.Len() == 0
	case reflect.Bool, reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64, reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Float32, reflect.Float64, reflect.Interface, reflect.Pointer:
		return v.IsZero()
	}
	return false
}

func scalar(l *jlexer.Lexer, v reflect.Value) {
	if l.IsNull() {
		l.Skip()
		v.SetZero()
		return
	}
	if v.Kind() == reflect.Pointer {
		v.Set(reflect.New(v.Type().Elem()))
		scalar(l, v.Elem())
		return
	}
	switch v.Kind() {
	case reflect.String:
		v.SetString(l.String())
	case reflect.Bool:
		v.SetBool(l.Bool())
	case reflect.Int, reflect.Int64:
		n := l.Int64()
		if v.OverflowInt(n) {
			l.AddError(errors.New("integer overflow"))
		} else {
			v.SetInt(n)
		}
	case reflect.Float64:
		v.SetFloat(l.Float64())
	default:
		l.AddError(fmt.Errorf("unsupported JSON destination %s", v.Type()))
	}
}
