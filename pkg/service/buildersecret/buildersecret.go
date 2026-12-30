// Copyright 2026 sigma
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

// Package buildersecret stores the secrets for one builder runner, sealed with the
// credential master key, and exchanges a one-time token for them when the builder starts.
package buildersecret

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"fmt"
	"strings"
	"time"

	"go.uber.org/dig"
	"gorm.io/gorm"

	"github.com/go-sigma/sigma/pkg/api"
	reposetting "github.com/go-sigma/sigma/pkg/dal/repository/setting"
	svccredential "github.com/go-sigma/sigma/pkg/service/credential"
)

const (
	secretKeyPrefix = "builder-runner-secrets:"
	secretTokenSize = 32
	secretTTL       = 5 * time.Minute
)

// ErrInvalidToken is returned when a builder secret token is unknown, already used, or expired.
var ErrInvalidToken = errors.New("builder secret token is invalid or expired")

// Service stores and consumes the secrets of a builder runner.
type Service interface {
	// Store seals the secrets with the credential master key and returns a one-time token
	// that the builder uses to retrieve them.
	Store(ctx context.Context, runnerID string, secrets api.BuilderSecretResponse) (string, error)
	// Consume validates and consumes the one-time token, returning the runner secrets.
	Consume(ctx context.Context, runnerID, token string) (*api.BuilderSecretResponse, error)
}

// Params declares the dependencies of the builder secret service.
type Params struct {
	dig.In

	Credential        svccredential.Service
	SettingRepository reposetting.Setting
}

type service struct {
	credential        svccredential.Service
	settingRepository reposetting.Setting
	now               func() time.Time
}

type secretRecord struct {
	RunnerID  string `json:"runner_id"`
	TokenHash string `json:"token_hash"`
	ExpiresAt int64  `json:"expires_at"`
	Sealed    string `json:"sealed"`
}

// NewService returns a builder secret service.
func NewService(params Params) Service {
	return &service{
		credential:        params.Credential,
		settingRepository: params.SettingRepository,
		now:               time.Now,
	}
}

func secretKey(runnerID string) string {
	return secretKeyPrefix + runnerID
}

// Store seals the secrets and stores them under the runner ID.
func (s *service) Store(ctx context.Context, runnerID string, secrets api.BuilderSecretResponse) (string, error) {
	if strings.TrimSpace(runnerID) == "" {
		return "", fmt.Errorf("runner id is empty")
	}
	rawToken := make([]byte, secretTokenSize)
	if _, err := rand.Read(rawToken); err != nil {
		return "", fmt.Errorf("generate builder secret token: %w", err)
	}
	token := base64.RawURLEncoding.EncodeToString(rawToken)
	tokenHash := sha256.Sum256([]byte(token))

	payload, err := json.Marshal(secrets)
	if err != nil {
		return "", fmt.Errorf("marshal builder secrets: %w", err)
	}
	sealed, err := s.credential.Seal(string(payload))
	if err != nil {
		return "", fmt.Errorf("seal builder secrets: %w", err)
	}
	record, err := json.Marshal(secretRecord{
		RunnerID:  runnerID,
		TokenHash: hex.EncodeToString(tokenHash[:]),
		ExpiresAt: s.now().Add(secretTTL).Unix(),
		Sealed:    sealed,
	})
	if err != nil {
		return "", fmt.Errorf("marshal builder secret record: %w", err)
	}

	key := secretKey(runnerID)
	if err := s.settingRepository.Delete(ctx, key); err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return "", fmt.Errorf("delete stale builder secrets: %w", err)
	}
	if err := s.settingRepository.Create(ctx, key, record); err != nil {
		return "", fmt.Errorf("create builder secrets: %w", err)
	}
	return token, nil
}

// Consume validates the token, removes the stored record, and returns the sealed secrets.
func (s *service) Consume(ctx context.Context, runnerID, token string) (*api.BuilderSecretResponse, error) {
	if strings.TrimSpace(runnerID) == "" || token == "" {
		return nil, ErrInvalidToken
	}
	key := secretKey(runnerID)
	settingObj, err := s.settingRepository.Get(ctx, key)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrInvalidToken
		}
		return nil, err
	}
	var record secretRecord
	if err = json.Unmarshal(settingObj.Val, &record); err != nil {
		return nil, fmt.Errorf("unmarshal builder secret record: %w", err)
	}
	if record.RunnerID != runnerID || s.now().Unix() > record.ExpiresAt {
		return nil, ErrInvalidToken
	}
	expected, err := hex.DecodeString(record.TokenHash)
	if err != nil {
		return nil, fmt.Errorf("decode builder secret token hash: %w", err)
	}
	actual := sha256.Sum256([]byte(token))
	if subtle.ConstantTimeCompare(expected, actual[:]) != 1 {
		return nil, ErrInvalidToken
	}
	plaintext, err := s.credential.Open(record.Sealed)
	if err != nil {
		return nil, fmt.Errorf("open builder secrets: %w", err)
	}
	if err = s.settingRepository.Delete(ctx, key); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrInvalidToken
		}
		return nil, err
	}
	var secrets api.BuilderSecretResponse
	if err = json.Unmarshal([]byte(plaintext), &secrets); err != nil {
		return nil, fmt.Errorf("unmarshal builder secrets: %w", err)
	}
	return &secrets, nil
}
