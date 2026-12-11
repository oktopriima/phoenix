package encryption

import (
	"errors"
	"strings"
	"testing"
)

const testKey = "golden-test-key-0123456789abcdef0123456789"

func newTest(t *testing.T, key string) *Encryptor {
	t.Helper()
	e, err := New(key)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func TestRoundTrip(t *testing.T) {
	e := newTest(t, testKey)

	for _, plaintext := range []string{"", "+6591234567", "Jl. Merdeka No. 1, 新加坡 🚚", strings.Repeat("x", 10_000)} {
		value, err := e.Encrypt(plaintext)
		if err != nil {
			t.Fatal(err)
		}
		got, err := e.Decrypt(value)
		if err != nil {
			t.Fatalf("decrypt %q: %v", plaintext, err)
		}
		if got != plaintext {
			t.Fatalf("got %q, want %q", got, plaintext)
		}
	}
}

// TestFixedValueDecrypts pins the format: a value encrypted once must decrypt forever and in
// every project that has the same key. If this fails, values already stored are unreadable.
func TestFixedValueDecrypts(t *testing.T) {
	got, err := newTest(t, testKey).Decrypt("ATL73Z37hxDgY7SZ4tJ_vnKsv0h9TCA-A-LZNNIZXCkPxriRmHncqA")
	if err != nil {
		t.Fatal(err)
	}
	if got != "+6591234567" {
		t.Fatalf("got %q", got)
	}
}

func TestAnotherInstanceWithTheSameKeyDecrypts(t *testing.T) {
	value, err := newTest(t, testKey).Encrypt("hello")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := newTest(t, testKey).Decrypt(value); err != nil || got != "hello" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestSamePlaintextGivesDifferentValues(t *testing.T) {
	e := newTest(t, testKey)
	a, _ := e.Encrypt("hello")
	b, _ := e.Encrypt("hello")
	if a == b {
		t.Fatal("two encryptions of the same text are equal; the nonce is not random")
	}
}

func TestValueIsURLSafe(t *testing.T) {
	e := newTest(t, testKey)
	for i := 0; i < 200; i++ {
		value, _ := e.Encrypt("some text?&=/")
		if strings.ContainsAny(value, "+/=") {
			t.Fatalf("value %q is not URL safe", value)
		}
	}
}

func TestLength(t *testing.T) {
	value, _ := newTest(t, testKey).Encrypt("123456789012345")
	if len(value) != 59 {
		t.Fatalf("15 bytes encrypted to %d characters, the doc comment says 59", len(value))
	}
}

func TestWrongKeyFails(t *testing.T) {
	value, _ := newTest(t, testKey).Encrypt("hello")
	_, err := newTest(t, testKey+"-other").Decrypt(value)
	if !errors.Is(err, ErrInvalidValue) {
		t.Fatalf("got %v, want ErrInvalidValue", err)
	}
}

func TestTamperedValueFails(t *testing.T) {
	e := newTest(t, testKey)
	value, _ := e.Encrypt("hello")
	raw, _ := encoding.DecodeString(value)

	for i := range raw {
		changed := append([]byte(nil), raw...)
		changed[i] ^= 0x01
		if _, err := e.Decrypt(encoding.EncodeToString(changed)); !errors.Is(err, ErrInvalidValue) {
			t.Fatalf("flipping byte %d: got %v, want ErrInvalidValue", i, err)
		}
	}
}

func TestMalformedValuesFail(t *testing.T) {
	e := newTest(t, testKey)
	for _, value := range []string{"", "not base64!", "AQ", strings.Repeat("A", 38)} {
		if _, err := e.Decrypt(value); !errors.Is(err, ErrInvalidValue) {
			t.Fatalf("%q: got %v, want ErrInvalidValue", value, err)
		}
	}
}

func TestShortKeyIsRejected(t *testing.T) {
	for _, key := range []string{"", "short", strings.Repeat("k", MinKeyLength-1)} {
		if _, err := New(key); !errors.Is(err, ErrKeyTooShort) {
			t.Fatalf("key of %d bytes: got %v, want ErrKeyTooShort", len(key), err)
		}
	}
	if _, err := New(strings.Repeat("k", MinKeyLength)); err != nil {
		t.Fatal(err)
	}
}
