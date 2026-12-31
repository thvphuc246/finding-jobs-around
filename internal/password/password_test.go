package password

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestHashAndVerify(t *testing.T) {
	encoded, err := Hash(t.Context(), "correct horse battery staple")
	if err != nil {
		t.Fatalf("hash: %v", err)
	}

	tests := []struct {
		name    string
		plain   string
		want    bool
		wantErr bool
	}{
		{name: "correct password", plain: "correct horse battery staple", want: true},
		{name: "wrong password", plain: "wrong horse battery staple", want: false},
		{name: "empty password", plain: "", want: false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ok, err := Verify(t.Context(), encoded, test.plain)
			if err != nil {
				t.Fatalf("verify: %v", err)
			}
			if ok != test.want {
				t.Errorf("verify = %v, want %v", ok, test.want)
			}
		})
	}
}

func TestHashUsesRandomSalt(t *testing.T) {
	first, err := Hash(t.Context(), "same password")
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	second, err := Hash(t.Context(), "same password")
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	if first == second {
		t.Error("two hashes of the same password are equal")
	}
}

func TestVerifyRejectsMalformedHash(t *testing.T) {
	valid, err := Hash(t.Context(), "password")
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	parts := strings.Split(valid, "$")
	salt := parts[4]
	key := parts[5]

	tests := []struct {
		name    string
		encoded string
	}{
		{name: "empty", encoded: ""},
		{name: "wrong prefix", encoded: "$argon2i$v=19$m=19456,t=2,p=1$" + salt + "$" + key},
		{name: "missing parts", encoded: "$argon2id$v=19$m=19456,t=2,p=1$" + salt},
		{name: "wrong version", encoded: "$argon2id$v=16$m=19456,t=2,p=1$" + salt + "$" + key},
		{name: "invalid parameters", encoded: "$argon2id$v=19$m=1,t=0,p=0$" + salt + "$" + key},
		{name: "bad salt", encoded: "$argon2id$v=19$m=19456,t=2,p=1$not base64!$" + key},
		{name: "bad key", encoded: "$argon2id$v=19$m=19456,t=2,p=1$" + salt + "$" + base64.RawStdEncoding.EncodeToString([]byte{1})},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := Verify(t.Context(), test.encoded, "password"); err == nil {
				t.Error("verify accepted a malformed hash")
			}
		})
	}
}

func TestMatchNothingDoesNotPanic(t *testing.T) {
	if err := MatchNothing(t.Context(), "password"); err != nil {
		t.Fatalf("match nothing: %v", err)
	}
}

func TestHashWaitsForAFreeSlot(t *testing.T) {
	for i := 0; i < cap(hashSlots); i++ {
		hashSlots <- struct{}{}
	}
	t.Cleanup(func() {
		for len(hashSlots) > 0 {
			<-hashSlots
		}
	})

	done := make(chan struct{})
	go func() {
		defer close(done)
		if _, err := Hash(t.Context(), "password"); err != nil {
			t.Errorf("hash: %v", err)
		}
	}()

	select {
	case <-done:
		t.Fatal("Hash finished while every slot was taken")
	case <-time.After(100 * time.Millisecond):
	}

	<-hashSlots
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Hash did not finish after a slot was freed")
	}
}

func TestPasswordChecksGiveUpWhenBusy(t *testing.T) {
	encoded, err := Hash(t.Context(), "password")
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	for i := 0; i < cap(hashSlots); i++ {
		hashSlots <- struct{}{}
	}
	t.Cleanup(func() {
		for len(hashSlots) > 0 {
			<-hashSlots
		}
	})
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()

	if _, err := Hash(ctx, "password"); !errors.Is(err, ErrBusy) {
		t.Errorf("Hash error = %v, want ErrBusy", err)
	}
	if _, err := Verify(ctx, encoded, "password"); !errors.Is(err, ErrBusy) {
		t.Errorf("Verify error = %v, want ErrBusy", err)
	}
	if err := MatchNothing(ctx, "password"); !errors.Is(err, ErrBusy) {
		t.Errorf("MatchNothing error = %v, want ErrBusy", err)
	}
}

func TestEncodedShape(t *testing.T) {
	encoded, err := Hash(t.Context(), "password")
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	if !strings.HasPrefix(encoded, fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$", 19, 19456, 2, 1)) {
		t.Errorf("encoded hash = %q", encoded)
	}
}
