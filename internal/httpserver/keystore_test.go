package httpserver

import "testing"

func TestKeyStoreValid(t *testing.T) {
	ks := NewKeyStore([]string{"key-one", "key-two", ""})
	if !ks.valid("key-one") {
		t.Fatal("expected key-one to be valid")
	}
	if !ks.valid("key-two") {
		t.Fatal("expected key-two to be valid")
	}
	if ks.valid("key-three") {
		t.Fatal("expected key-three to be invalid")
	}
	if ks.valid("") {
		t.Fatal("expected empty key to be invalid")
	}
}

func TestKeyStoreDeduplicates(t *testing.T) {
	ks := NewKeyStore([]string{"dup", "dup"})
	if len(ks.hashes) != 1 {
		t.Fatalf("expected 1 hash, got %d", len(ks.hashes))
	}
}

func TestKeyStoreEmpty(t *testing.T) {
	ks := NewKeyStore(nil)
	if ks.valid("anything") {
		t.Fatal("expected empty store to reject all keys")
	}
}
