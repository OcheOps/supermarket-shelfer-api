package auth

import "testing"

func TestHashToken(t *testing.T) {
	token := "some-refresh-token-value"
	hash1 := HashToken(token)
	hash2 := HashToken(token)

	if hash1 == "" {
		t.Fatal("hash should not be empty")
	}
	if hash1 != hash2 {
		t.Error("same input should produce same hash (SHA-256 is deterministic)")
	}
	if hash1 == token {
		t.Error("hash should not equal plaintext")
	}

	different := HashToken("different-token")
	if hash1 == different {
		t.Error("different inputs should produce different hashes")
	}
}
