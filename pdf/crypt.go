// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package pdf

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/md5"
	"crypto/rc4"
	"crypto/sha256"
	"crypto/sha512"
	"errors"
	"hash"
)

// ErrPassword is returned for an encrypted file that needs a
// password to be opened, which is not supported.
var ErrPassword = errors.New("pdf: the file is encrypted with a password")

// padding is the password padding of the standard security handler.
var padding = []byte{
	0x28, 0xBF, 0x4E, 0x5E, 0x4E, 0x75, 0x8A, 0x41, 0x64, 0x00, 0x4E, 0x56, 0xFF, 0xFA, 0x01, 0x08,
	0x2E, 0x2E, 0x00, 0xB6, 0xD0, 0x68, 0x3E, 0x80, 0x2F, 0x0C, 0xA9, 0xFE, 0x64, 0x53, 0x69, 0x7A,
}

// crypt decrypts the strings and streams of a file encrypted with the
// standard security handler and an empty user password, which is
// common for files that only restrict permissions.
type crypt struct {
	key []byte

	// v5 is whether it is AES-256, which uses the key for all objects.
	v5 bool

	// stm and str are the methods for streams and strings:
	// "V2" (RC4), "AESV2", "AESV3", or "None".
	stm, str Name
}

// newCrypt returns the decryption of a file with the given Encrypt
// dictionary and file ID.
func newCrypt(f *File, eo Object, ido Object) (*crypt, error) {
	enc, ok := eo.(Dict)
	if !ok {
		return nil, errors.New("pdf: invalid Encrypt dictionary")
	}
	if enc["Filter"] != Name("Standard") {
		return nil, errors.New("pdf: unsupported security handler")
	}
	v, _ := Int(enc["V"])
	r, _ := Int(enc["R"])
	c := &crypt{stm: "V2", str: "V2"}
	if v >= 4 {
		cf, _ := f.Resolve(enc["CF"]).(Dict)
		method := func(name Object) Name {
			n, _ := name.(Name)
			if n == "Identity" || n == "" {
				return "None"
			}
			d, _ := f.Resolve(cf[n]).(Dict)
			m, _ := d["CFM"].(Name)
			if m == "" || m == "None" {
				return "None"
			}
			return m
		}
		c.stm = method(enc["StmF"])
		c.str = method(enc["StrF"])
	}
	o := []byte(asString(f.Resolve(enc["O"])))
	u := []byte(asString(f.Resolve(enc["U"])))
	if r >= 5 {
		c.v5 = true
		if len(u) < 48 {
			return nil, errors.New("pdf: invalid encryption")
		}
		ue := []byte(asString(f.Resolve(enc["UE"])))
		var hash []byte
		if r == 5 {
			if h := sha256.Sum256(u[32:40]); string(h[:]) != string(u[:32]) {
				return nil, ErrPassword
			}
			h := sha256.Sum256(u[40:48])
			hash = h[:]
		} else {
			if string(hash6(nil, u[32:40], nil)) != string(u[:32]) {
				return nil, ErrPassword
			}
			hash = hash6(nil, u[40:48], nil)
		}
		if len(ue) < 32 {
			return nil, errors.New("pdf: invalid encryption")
		}
		block, err := aes.NewCipher(hash)
		if err != nil {
			return nil, err
		}
		c.key = make([]byte, 32)
		cipher.NewCBCDecrypter(block, make([]byte, 16)).CryptBlocks(c.key, ue[:32])
		return c, nil
	}
	n := 5
	if r >= 3 {
		if l, ok := Int(enc["Length"]); ok && l >= 40 {
			n = l / 8
		} else if v >= 2 {
			n = 16
		}
	}
	p, _ := Int(enc["P"])
	var id0 []byte
	if ids, ok := f.Resolve(ido).(Array); ok && len(ids) > 0 {
		id0 = []byte(asString(f.Resolve(ids[0])))
	}
	h := md5.New()
	h.Write(padding)
	h.Write(o)
	h.Write([]byte{byte(p), byte(p >> 8), byte(p >> 16), byte(p >> 24)})
	h.Write(id0)
	if r >= 4 {
		if em, ok := enc["EncryptMetadata"].(bool); ok && !em {
			h.Write([]byte{0xff, 0xff, 0xff, 0xff})
		}
	}
	key := h.Sum(nil)
	if r >= 3 {
		for range 50 {
			s := md5.Sum(key[:n])
			key = s[:]
		}
	}
	c.key = key[:n]
	// check the user password (empty)
	var check []byte
	if r == 2 {
		check = rc4Crypt(c.key, padding)
		if len(u) >= 32 && string(check) != string(u[:32]) {
			return nil, ErrPassword
		}
	} else {
		h := md5.New()
		h.Write(padding)
		h.Write(id0)
		check = rc4Crypt(c.key, h.Sum(nil))
		for i := 1; i <= 19; i++ {
			k := make([]byte, len(c.key))
			for j := range k {
				k[j] = c.key[j] ^ byte(i)
			}
			check = rc4Crypt(k, check)
		}
		if len(u) >= 16 && string(check) != string(u[:16]) {
			return nil, ErrPassword
		}
	}
	return c, nil
}

// hash6 is the hash of algorithm 2.B (revision 6), of the given
// password, salt, and user key data.
func hash6(pw, salt, udata []byte) []byte {
	h0 := sha256.New()
	h0.Write(pw)
	h0.Write(salt)
	h0.Write(udata)
	k := h0.Sum(nil)
	for round := 0; ; round++ {
		var k1 []byte
		for range 64 {
			k1 = append(k1, pw...)
			k1 = append(k1, k...)
			k1 = append(k1, udata...)
		}
		block, _ := aes.NewCipher(k[:16])
		e := make([]byte, len(k1))
		cipher.NewCBCEncrypter(block, k[16:32]).CryptBlocks(e, k1)
		sum := 0
		for _, b := range e[:16] {
			sum += int(b)
		}
		var h hash.Hash
		switch sum % 3 {
		case 0:
			h = sha256.New()
		case 1:
			h = sha512.New384()
		default:
			h = sha512.New()
		}
		h.Write(e)
		k = h.Sum(nil)
		if round >= 63 && int(e[len(e)-1]) <= round+1-32 {
			break
		}
	}
	return k[:32]
}

func rc4Crypt(key, data []byte) []byte {
	c, err := rc4.NewCipher(key)
	if err != nil {
		return data
	}
	out := make([]byte, len(data))
	c.XORKeyStream(out, data)
	return out
}

// objectKey returns the key of the given object.
func (c *crypt) objectKey(r Ref, aes bool) []byte {
	if c.v5 {
		return c.key
	}
	h := md5.New()
	h.Write(c.key)
	h.Write([]byte{byte(r.Num), byte(r.Num >> 8), byte(r.Num >> 16), byte(r.Gen), byte(r.Gen >> 8)})
	if aes {
		h.Write([]byte("sAlT"))
	}
	return h.Sum(nil)[:min(len(c.key)+5, 16)]
}

// decrypt decrypts the given data of the given object with the given
// method.
func (c *crypt) decrypt(method Name, r Ref, data []byte) []byte {
	switch method {
	case "None":
		return data
	case "AESV2", "AESV3":
		key := c.objectKey(r, true)
		if len(data) < 32 || len(data)%16 != 0 {
			return nil
		}
		block, err := aes.NewCipher(key)
		if err != nil {
			return data
		}
		out := make([]byte, len(data)-16)
		cipher.NewCBCDecrypter(block, data[:16]).CryptBlocks(out, data[16:])
		if p := int(out[len(out)-1]); p >= 1 && p <= 16 && p <= len(out) {
			out = out[:len(out)-p]
		}
		return out
	}
	return rc4Crypt(c.objectKey(r, false), data)
}

// decryptStream decrypts the data of a stream.
func (c *crypt) decryptStream(s *Stream, data []byte) []byte {
	if f, ok := s.Dict["Filter"].(Array); ok && len(f) > 0 && f[0] == Name("Crypt") {
		return data // only Identity is supported
	}
	return c.decrypt(c.stm, s.ref, data)
}

// decryptObject decrypts the strings of an object.
func (c *crypt) decryptObject(o Object, r Ref) Object {
	switch x := o.(type) {
	case String:
		return String(c.decrypt(c.str, r, []byte(x)))
	case Array:
		for i, v := range x {
			x[i] = c.decryptObject(v, r)
		}
	case Dict:
		for k, v := range x {
			x[k] = c.decryptObject(v, r)
		}
	case *Stream:
		for k, v := range x.Dict {
			x.Dict[k] = c.decryptObject(v, r)
		}
	}
	return o
}

// asString returns the string of a [String] object.
func asString(o Object) string {
	s, _ := o.(String)
	return string(s)
}
