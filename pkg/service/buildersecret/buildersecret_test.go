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

package buildersecret

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/go-sigma/sigma/pkg/api"
	"github.com/go-sigma/sigma/pkg/config"
	"github.com/go-sigma/sigma/pkg/dal/models"
	reposetting "github.com/go-sigma/sigma/pkg/dal/repository/setting"
	svccredential "github.com/go-sigma/sigma/pkg/service/credential"
)

type fakeSettingRepository struct {
	values map[string][]byte
}

func (f *fakeSettingRepository) Create(_ context.Context, key string, val []byte) error {
	f.values[key] = val
	return nil
}

func (f *fakeSettingRepository) Update(_ context.Context, key string, val []byte) error {
	f.values[key] = val
	return nil
}

func (f *fakeSettingRepository) Delete(_ context.Context, key string) error {
	if _, ok := f.values[key]; !ok {
		return gorm.ErrRecordNotFound
	}
	delete(f.values, key)
	return nil
}

func (f *fakeSettingRepository) Get(_ context.Context, key string) (*models.Setting, error) {
	val, ok := f.values[key]
	if !ok {
		return nil, gorm.ErrRecordNotFound
	}
	return &models.Setting{Key: key, Val: val}, nil
}

var _ reposetting.Setting = &fakeSettingRepository{}

func newTestService(t *testing.T) (*service, *fakeSettingRepository) {
	t.Helper()
	repo := &fakeSettingRepository{values: map[string][]byte{}}
	credentialSvc, err := svccredential.New(svccredential.Params{
		Config:            &config.Configuration{Auth: config.ConfigurationAuth{CredentialKey: strings.Repeat("k", svccredential.MinMasterKeyLength)}},
		SettingRepository: repo,
	})
	require.NoError(t, err)
	return &service{
		credential:        credentialSvc,
		settingRepository: repo,
		now:               time.Now,
	}, repo
}

func TestStoreAndConsume(t *testing.T) {
	svc, repo := newTestService(t)
	secrets := api.BuilderSecretResponse{
		Authorization:       "root-token",
		SigningPrivateKey:   "signing-key",
		ScmToken:            new("scm-token"),
		OciRegistryPassword: []string{"registry-password"},
	}

	token, err := svc.Store(t.Context(), "runner-1", secrets)
	require.NoError(t, err)
	require.NotEmpty(t, token)
	require.Contains(t, repo.values, secretKey("runner-1"))
	require.NotContains(t, string(repo.values[secretKey("runner-1")]), "root-token")
	require.NotContains(t, string(repo.values[secretKey("runner-1")]), "scm-token")

	_, err = svc.Consume(t.Context(), "runner-1", "wrong-token")
	require.ErrorIs(t, err, ErrInvalidToken)
	_, err = svc.Consume(t.Context(), "runner-2", token)
	require.ErrorIs(t, err, ErrInvalidToken)

	got, err := svc.Consume(t.Context(), "runner-1", token)
	require.NoError(t, err)
	require.Equal(t, secrets, *got)

	_, err = svc.Consume(t.Context(), "runner-1", token)
	require.ErrorIs(t, err, ErrInvalidToken)
}

func TestConsumeRejectsExpiredToken(t *testing.T) {
	svc, _ := newTestService(t)
	base := time.Now()
	svc.now = func() time.Time { return base }
	token, err := svc.Store(t.Context(), "runner-1", api.BuilderSecretResponse{Authorization: "root-token"})
	require.NoError(t, err)

	svc.now = func() time.Time { return base.Add(secretTTL + time.Second) }
	_, err = svc.Consume(t.Context(), "runner-1", token)
	require.ErrorIs(t, err, ErrInvalidToken)
}

func TestStoreEmptyRunnerID(t *testing.T) {
	svc, _ := newTestService(t)
	_, err := svc.Store(t.Context(), "", api.BuilderSecretResponse{})
	require.Error(t, err)
}
