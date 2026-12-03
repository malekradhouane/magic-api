package secret

import "testing"

func TestSigningKeyValidation(t *testing.T) {
	for _, s := range []string{"", "short", "change-me-to-a-strong-random-secret", "CHANGE_ME_012345678901234567890123456789"} {
		if ValidSigningKey(s) {
			t.Errorf("accepted example or short key")
		}
	}
	if !ValidSigningKey("test-fixture-unique-long-key-123456789") {
		t.Fatal("valid key rejected")
	}
}
