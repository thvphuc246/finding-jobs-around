package password

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"golang.org/x/crypto/argon2"
)

const (
	saltLength = 16
	keyLength  = 32
	timeCost   = 2
	memoryCost = 19 * 1024
	threads    = 1
	slotWait   = 2 * time.Second
)

var ErrBusy = errors.New("password hashing busy")

var dummySalt = []byte("finding-jobs-non")

var hashSlots = make(chan struct{}, 4)

type parameters struct {
	memory  uint32
	time    uint32
	threads uint8
}

func Hash(ctx context.Context, plain string) (string, error) {
	salt := make([]byte, saltLength)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("generate salt: %w", err)
	}
	key, err := idKey(ctx, []byte(plain), salt, timeCost, memoryCost, threads, keyLength)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf(
		"$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version,
		memoryCost,
		timeCost,
		threads,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(key),
	), nil
}

func Verify(ctx context.Context, encoded, plain string) (bool, error) {
	params, salt, key, err := parse(encoded)
	if err != nil {
		return false, err
	}
	other, err := idKey(ctx, []byte(plain), salt, params.time, params.memory, params.threads, uint32(len(key)))
	if err != nil {
		return false, err
	}
	return subtle.ConstantTimeCompare(key, other) == 1, nil
}

func MatchNothing(ctx context.Context, plain string) error {
	_, err := idKey(ctx, []byte(plain), dummySalt, timeCost, memoryCost, threads, keyLength)
	return err
}

func idKey(ctx context.Context, plain, salt []byte, iterations, memory uint32, threads uint8, length uint32) ([]byte, error) {
	timer := time.NewTimer(slotWait)
	defer timer.Stop()
	select {
	case hashSlots <- struct{}{}:
	case <-ctx.Done():
		return nil, ErrBusy
	case <-timer.C:
		return nil, ErrBusy
	}
	defer func() { <-hashSlots }()
	return argon2.IDKey(plain, salt, iterations, memory, threads, length), nil
}

func parse(encoded string) (parameters, []byte, []byte, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" {
		return parameters{}, nil, nil, errors.New("parse password hash: unknown format")
	}

	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil {
		return parameters{}, nil, nil, fmt.Errorf("parse password hash version: %w", err)
	}
	if version != argon2.Version {
		return parameters{}, nil, nil, fmt.Errorf("parse password hash: unsupported version %d", version)
	}

	var params parameters
	var threads uint32
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &params.memory, &params.time, &threads); err != nil {
		return parameters{}, nil, nil, fmt.Errorf("parse password hash parameters: %w", err)
	}
	if params.time < 1 || threads < 1 || threads > 255 || params.memory < 8*threads {
		return parameters{}, nil, nil, errors.New("parse password hash: invalid parameters")
	}
	params.threads = uint8(threads)

	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return parameters{}, nil, nil, fmt.Errorf("parse password hash salt: %w", err)
	}
	if len(salt) == 0 {
		return parameters{}, nil, nil, errors.New("parse password hash: empty salt")
	}

	key, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil {
		return parameters{}, nil, nil, fmt.Errorf("parse password hash key: %w", err)
	}
	if len(key) < 4 {
		return parameters{}, nil, nil, errors.New("parse password hash: key too short")
	}

	return params, salt, key, nil
}
