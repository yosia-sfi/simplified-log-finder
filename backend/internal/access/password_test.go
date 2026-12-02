package access

import (
	"strings"
	"testing"
)

var fast = ArgonParams{MemoryKiB: 64, Iterations: 1, Parallelism: 1} // test speed only

func TestPasswordRoundTrip(t *testing.T) {
	h, err := HashPassword("correct horse", fast)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(h, "$argon2id$") {
		t.Fatalf("hash = %s", h)
	}
	if ok, err := VerifyPassword("correct horse", h); err != nil || !ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	if ok, _ := VerifyPassword("wrong", h); ok {
		t.Fatal("wrong password accepted")
	}
}

func TestSaltIsPerPassword(t *testing.T) {
	a, _ := HashPassword("same", fast)
	b, _ := HashPassword("same", fast)
	if a == b {
		t.Fatal("two hashes of the same password must differ")
	}
}

func TestMalformedHash(t *testing.T) {
	for _, h := range []string{"", "plain", "$bcrypt$x$y$z$w", "$argon2id$v=19$m=1$a$b"} {
		if _, err := VerifyPassword("x", h); err == nil {
			t.Errorf("hash %q accepted", h)
		}
	}
}
