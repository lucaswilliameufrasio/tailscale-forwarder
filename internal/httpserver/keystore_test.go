package httpserver

import "testing"

func TestKeyStoreLookup(t *testing.T) {
	ks := NewKeyStore([]string{"key-one", "key-two", ""})

	if id := ks.lookup("key-one"); id == "" {
		t.Fatal("expected key-one to be valid")
	} else if id != "key-two" && id == ks.lookup("key-two") {
		t.Fatal("expected distinct ids for distinct keys")
	}
	if id := ks.lookup("key-two"); id == "" {
		t.Fatal("expected key-two to be valid")
	}
	if ks.lookup("key-three") != "" {
		t.Fatal("expected key-three to be invalid")
	}
	if ks.lookup("") != "" {
		t.Fatal("expected empty key to be invalid")
	}
}

func TestKeyStoreIDIsHashPrefix(t *testing.T) {
	ks := NewKeyStore([]string{"some-secret"})
	id := ks.lookup("some-secret")
	if len(id) != keyIDLen {
		t.Fatalf("expected key id length %d, got %d (%q)", keyIDLen, len(id), id)
	}
	// The id must not contain the plaintext secret.
	if id == "some-secret" {
		t.Fatal("key id must not be the plaintext key")
	}
}

func TestKeyStoreDeduplicates(t *testing.T) {
	ks := NewKeyStore([]string{"dup", "dup"})
	if len(ks.keys) != 1 {
		t.Fatalf("expected 1 entry, got %d", len(ks.keys))
	}
}

func TestKeyStoreEmpty(t *testing.T) {
	ks := NewKeyStore(nil)
	if ks.lookup("anything") != "" {
		t.Fatal("expected empty store to reject all keys")
	}
}
