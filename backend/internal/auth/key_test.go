package auth

import "testing"

func TestGenerateAndVerify(t *testing.T) {
	plain, prefix, hash, err := GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	if !LooksLikeKey(plain) {
		t.Fatalf("unexpected key shape: %s", plain)
	}
	if len(prefix) == 0 || len(prefix) > 10 {
		t.Fatalf("bad prefix: %q", prefix)
	}
	if !Verify(plain, hash) {
		t.Fatal("verify failed for correct key")
	}
	if Verify(plain+"x", hash) {
		t.Fatal("verify should fail for wrong key")
	}
}
