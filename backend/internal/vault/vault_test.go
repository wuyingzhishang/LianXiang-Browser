package vault

import (
	"bytes"
	"io"
	"testing"
)

func TestRoundTrip(t *testing.T) {
	for _, n := range []int{0, chunk, chunk + 43} {
		data := bytes.Repeat([]byte{17}, n)
		var out bytes.Buffer
		recovery, err := Seal(&out, bytes.NewReader(data), "long test password")
		if err != nil {
			t.Fatal(err)
		}
		for _, key := range []string{recovery, "long test password"} {
			var plain bytes.Buffer
			if err = Open(&plain, bytes.NewReader(out.Bytes()), key, int64(n)); err != nil || !bytes.Equal(data, plain.Bytes()) {
				t.Fatal(n, err)
			}
		}
		b := out.Bytes()
		for _, bad := range [][]byte{b[:len(b)-1], append(bytes.Clone(b), 0), b[:headerSize]} {
			if Open(io.Discard, bytes.NewReader(bad), recovery, int64(n)) == nil {
				t.Fatal("accepted damaged stream")
			}
		}
		for _, i := range []int{1, 25, headerSize + 5, len(b) - 1} {
			b[i] ^= 1
			if Open(io.Discard, bytes.NewReader(b), recovery, int64(n)) == nil {
				t.Fatal("tamper", i)
			}
			b[i] ^= 1
		}
		if Open(io.Discard, bytes.NewReader(b), "wrong", int64(n)) == nil {
			t.Fatal("wrong password")
		}
		if n > 0 && Open(io.Discard, bytes.NewReader(b), recovery, int64(n-1)) == nil {
			t.Fatal("limit")
		}
	}
}
