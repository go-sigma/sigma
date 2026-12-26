// Copyright 2023 sigma
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package token

import (
	"context"
	"crypto"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"go.uber.org/dig"

	"github.com/go-sigma/sigma/pkg/config"
	"github.com/go-sigma/sigma/pkg/consts"
	dalredis "github.com/go-sigma/sigma/pkg/dal/redis"
	"github.com/go-sigma/sigma/pkg/infra/cache"
	"github.com/go-sigma/sigma/pkg/utils/ulid"
)

//go:generate go tool mockgen -destination=mocks/token_mocks.go -package=mocks github.com/go-sigma/sigma/pkg/service/token Service

const (
	expireVal = "1"
)

var (
	// ErrRevoked token has been revoked.
	ErrRevoked = fmt.Errorf("token has been revoked")
)

// JWTClaims is the claims for the JWT token.
type JWTClaims struct {
	jwt.RegisteredClaims

	UID string `json:"uid"`
}

// Valid validates the claims.
func (j JWTClaims) Valid() error {
	return nil
}

// Service is the interface for token service.
type Service interface {
	// New creates a new token.
	New(id string, expire time.Duration) (string, error)
	// Validate validates the token and returns the jti, uid and expiration time.
	Validate(ctx context.Context, token string) (string, string, time.Time, error)
	// Revoke revokes the token until expireAt.
	Revoke(ctx context.Context, id string, expireAt time.Time) error
}

type service struct {
	dig.In `ignore-unexported:"true"`

	Config             *config.Configuration
	RedisClientFactory dalredis.ClientFactory `optional:"true"`

	privateKey crypto.PrivateKey
	publicKey  crypto.PublicKey
	cacheCli   cache.Cacher[string]
}

// ParsePrivateKey decodes the base64 encoded Ed25519 private key used by
// auth.jwt.privateKey. The inner text has to be a PKCS8 PEM block, the format
// produced by `openssl genpkey -algorithm ED25519 | base64`.
func ParsePrivateKey(encoded string) (ed25519.PrivateKey, error) {
	if encoded == "" {
		return nil, fmt.Errorf("private key is empty")
	}
	pemBytes, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, fmt.Errorf("decode private key: %w", err)
	}
	parsed, err := jwt.ParseEdPrivateKeyFromPEM(pemBytes)
	if err != nil {
		return nil, fmt.Errorf("parse private key: %w", err)
	}
	privateKey, ok := parsed.(ed25519.PrivateKey)
	if !ok {
		return nil, fmt.Errorf("invalid private key")
	}
	return privateKey, nil
}

// GeneratePrivateKey creates a new Ed25519 private key encoded the same way as
// auth.jwt.privateKey expects, so it can be persisted and read back unchanged.
func GeneratePrivateKey() (string, error) {
	_, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return "", fmt.Errorf("generate ed25519 key: %w", err)
	}
	privateKeyDER, err := x509.MarshalPKCS8PrivateKey(privateKey)
	if err != nil {
		return "", fmt.Errorf("marshal ed25519 key: %w", err)
	}
	pemBytes := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: privateKeyDER})
	return base64.StdEncoding.EncodeToString(pemBytes), nil
}

// NewService creates the token service.
func NewService(params service) (Service, error) {
	privateKey, err := ParsePrivateKey(params.Config.Auth.Jwt.PrivateKey)
	if err != nil {
		return nil, err
	}
	publicKey, ok := privateKey.Public().(ed25519.PublicKey)
	if !ok {
		return nil, fmt.Errorf("invalid private key")
	}

	cacheCli, err := cache.New[string](cache.Params{
		Config:             params.Config,
		RedisClientFactory: params.RedisClientFactory,
	}, consts.AppName+":expire:jwt", nil)
	if err != nil {
		return nil, fmt.Errorf("new cacher failed: %v", err)
	}
	params.privateKey = privateKey
	params.publicKey = publicKey
	params.cacheCli = cacheCli
	return &params, nil
}

// NewWithConfig creates a token service outside dig.
func NewWithConfig(configuration *config.Configuration, redisClientFactory dalredis.ClientFactory) (Service, error) {
	return NewService(service{
		Config:             configuration,
		RedisClientFactory: redisClientFactory,
	})
}

// New creates a new token.
func (s *service) New(id string, expire time.Duration) (string, error) {
	now := time.Now()
	claims := JWTClaims{
		Subject:   id,
		Issuer:    consts.AppName,
		ExpiresAt: jwt.NewNumericDate(now.Add(expire)),
		NotBefore: jwt.NewNumericDate(now),
		IssuedAt:  jwt.NewNumericDate(now),
		ID:        ulid.NewString().String(),
		UID:       id,
	}
	token, err := jwt.NewWithClaims(jwt.SigningMethodEdDSA, claims).SignedString(s.privateKey)
	if err != nil {
		return "", err
	}
	return token, nil
}

// Validate validates the token and returns the jti, uid and expiration time.
func (s *service) Validate(ctx context.Context, token string) (string, string, time.Time, error) {
	jwtToken, err := jwt.Parse(token, func(token *jwt.Token) (any, error) {
		return s.publicKey, nil
	})
	if err != nil {
		return "", "", time.Time{}, err
	}
	claims, ok := jwtToken.Claims.(jwt.MapClaims)
	if !ok || !jwtToken.Valid {
		return "", "", time.Time{}, fmt.Errorf("invalid token")
	}
	result, ok := claims["uid"].(string)
	if !ok {
		return "", "", time.Time{}, fmt.Errorf("invalid token")
	}
	id, ok := claims["jti"].(string)
	if !ok {
		return "", "", time.Time{}, fmt.Errorf("invalid token")
	}
	expiresAt, err := jwtToken.Claims.GetExpirationTime()
	if err != nil || expiresAt == nil {
		return "", "", time.Time{}, fmt.Errorf("invalid token")
	}

	val, err := s.cacheCli.Get(ctx, id)
	if err != nil && !errors.Is(err, cache.ErrNotFound) {
		return "", "", time.Time{}, err
	}
	if val == expireVal {
		return "", "", time.Time{}, ErrRevoked
	}

	return id, result, expiresAt.Time, nil
}

// Revoke revokes the token until expireAt.
func (s *service) Revoke(ctx context.Context, id string, expireAt time.Time) error {
	ttl := time.Until(expireAt) + time.Minute
	if expireAt.IsZero() {
		ttl = max(s.Config.Auth.Jwt.Ttl, s.Config.Auth.Jwt.RefreshTTL) + time.Minute
	}
	if ttl <= 0 {
		return nil
	}
	return s.cacheCli.Set(ctx, id, expireVal, ttl)
}
