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

package daemons

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
	"gorm.io/gorm"

	"github.com/go-sigma/sigma/pkg/api"
	"github.com/go-sigma/sigma/pkg/api/enums"
	"github.com/go-sigma/sigma/pkg/dal/models"
	repodaemonmocks "github.com/go-sigma/sigma/pkg/dal/repository/daemon/mocks"
	"github.com/go-sigma/sigma/pkg/server/errcode"
	"github.com/go-sigma/sigma/pkg/utils/ulid"
)

var testNamespace = "namespace-1"

func requireErrCode(t *testing.T, err error, want string) {
	t.Helper()
	code, ok := errcode.AsType[errcode.ErrCode](err)
	require.True(t, ok)
	require.Equal(t, want, code.Code)
}

func TestParseCronNextTrigger(t *testing.T) {
	require.Nil(t, parseCronNextTrigger(nil))

	rule := "* * * * *"
	before := time.Now().UnixMilli()
	next := parseCronNextTrigger(&rule)
	require.NotNil(t, next)
	require.Greater(t, *next, before)
	require.LessOrEqual(t, *next, time.Now().Add(61*time.Second).UnixMilli())
}

func TestListGcRules(t *testing.T) {
	ctx := t.Context()

	t.Run("namespace_with_runners", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		repo := repodaemonmocks.NewMockDaemon(ctrl)
		repo.EXPECT().ListGcRules(gomock.Any(), gomock.Eq(&testNamespace)).Return([]*models.DaemonGcRule{
			{ID: "rule-1", Type: enums.DaemonGcRepository},
			{ID: "rule-2", Type: enums.DaemonGcTag},
		}, nil)
		repo.EXPECT().GetGcLatestRunner(gomock.Any(), "rule-1").Return(&models.DaemonGcRunner{ID: "runner-1"}, nil)
		repo.EXPECT().GetGcLatestRunner(gomock.Any(), "rule-2").Return(nil, gorm.ErrRecordNotFound)

		got, err := (&service{RepoDaemon: repo}).ListGcRules(ctx, testNamespace)
		require.NoError(t, err)
		require.Len(t, got, 2)
		require.Equal(t, "runner-1", string(got[0].Latest.ID))
		require.Nil(t, got[1].Latest)
	})

	t.Run("global_empty", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		repo := repodaemonmocks.NewMockDaemon(ctrl)
		repo.EXPECT().ListGcRules(gomock.Any(), gomock.Nil()).Return(nil, nil)

		got, err := (&service{RepoDaemon: repo}).ListGcRules(ctx, "")
		require.NoError(t, err)
		require.Empty(t, got)
	})

	t.Run("list_error", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		repo := repodaemonmocks.NewMockDaemon(ctrl)
		repo.EXPECT().ListGcRules(gomock.Any(), gomock.Any()).Return(nil, errors.New("db error"))

		_, err := (&service{RepoDaemon: repo}).ListGcRules(ctx, testNamespace)
		requireErrCode(t, err, errcode.HTTPErrCodeInternalError.Code)
	})

	t.Run("latest_runner_error", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		repo := repodaemonmocks.NewMockDaemon(ctrl)
		repo.EXPECT().ListGcRules(gomock.Any(), gomock.Any()).Return([]*models.DaemonGcRule{{ID: "rule-1"}}, nil)
		repo.EXPECT().GetGcLatestRunner(gomock.Any(), "rule-1").Return(nil, errors.New("db error"))

		_, err := (&service{RepoDaemon: repo}).ListGcRules(ctx, testNamespace)
		requireErrCode(t, err, errcode.HTTPErrCodeInternalError.Code)
	})
}

func TestListGcRunners(t *testing.T) {
	ctx := t.Context()
	tests := []struct {
		name   string
		daemon enums.Daemon
		call   func(*service) ([]*models.DaemonGcRunner, int64, error)
	}{
		{"artifact", enums.DaemonGcArtifact, func(s *service) ([]*models.DaemonGcRunner, int64, error) {
			return s.ListGcArtifactRunners(ctx, testNamespace, api.Pagination{}, api.Sortable{})
		}},
		{"repository", enums.DaemonGcRepository, func(s *service) ([]*models.DaemonGcRunner, int64, error) {
			return s.ListGcRepositoryRunners(ctx, testNamespace, api.Pagination{}, api.Sortable{})
		}},
		{"tag", enums.DaemonGcTag, func(s *service) ([]*models.DaemonGcRunner, int64, error) {
			return s.ListGcTagRunners(ctx, testNamespace, api.Pagination{}, api.Sortable{})
		}},
		{"blob", enums.DaemonGcBlob, func(s *service) ([]*models.DaemonGcRunner, int64, error) {
			return s.ListGcBlobRunners(ctx, api.Pagination{}, api.Sortable{})
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name+"_success", func(t *testing.T) {
			ctrl := gomock.NewController(t)
			repo := repodaemonmocks.NewMockDaemon(ctrl)
			repo.EXPECT().GetGcRule(gomock.Any(), tt.daemon, gomock.Any()).Return(&models.DaemonGcRule{ID: "rule-1"}, nil)
			repo.EXPECT().ListGcRunners(gomock.Any(), "rule-1", gomock.Any(), gomock.Any()).Return([]*models.DaemonGcRunner{{ID: "runner-1"}}, int64(1), nil)

			got, total, err := tt.call(&service{RepoDaemon: repo})
			require.NoError(t, err)
			require.Equal(t, int64(1), total)
			require.Len(t, got, 1)
		})
		t.Run(tt.name+"_rule_not_found", func(t *testing.T) {
			ctrl := gomock.NewController(t)
			repo := repodaemonmocks.NewMockDaemon(ctrl)
			repo.EXPECT().GetGcRule(gomock.Any(), tt.daemon, gomock.Any()).Return(nil, gorm.ErrRecordNotFound)

			_, _, err := tt.call(&service{RepoDaemon: repo})
			requireErrCode(t, err, errcode.HTTPErrCodeNotFound.Code)
		})
		t.Run(tt.name+"_rule_internal_error", func(t *testing.T) {
			ctrl := gomock.NewController(t)
			repo := repodaemonmocks.NewMockDaemon(ctrl)
			repo.EXPECT().GetGcRule(gomock.Any(), tt.daemon, gomock.Any()).Return(nil, errors.New("db error"))

			_, _, err := tt.call(&service{RepoDaemon: repo})
			requireErrCode(t, err, errcode.HTTPErrCodeInternalError.Code)
		})
		t.Run(tt.name+"_list_error", func(t *testing.T) {
			ctrl := gomock.NewController(t)
			repo := repodaemonmocks.NewMockDaemon(ctrl)
			repo.EXPECT().GetGcRule(gomock.Any(), tt.daemon, gomock.Any()).Return(&models.DaemonGcRule{ID: "rule-1"}, nil)
			repo.EXPECT().ListGcRunners(gomock.Any(), "rule-1", gomock.Any(), gomock.Any()).Return(nil, int64(0), errors.New("db error"))

			_, _, err := tt.call(&service{RepoDaemon: repo})
			requireErrCode(t, err, errcode.HTTPErrCodeInternalError.Code)
		})
	}
}

func TestListGcRecords(t *testing.T) {
	ctx := t.Context()
	tests := []struct {
		name   string
		daemon enums.Daemon
		scoped bool
		call   func(*service) ([]*models.DaemonGcRecord, int64, error)
	}{
		{"artifact", enums.DaemonGcArtifact, true, func(s *service) ([]*models.DaemonGcRecord, int64, error) {
			return s.ListGcArtifactRecords(ctx, testNamespace, "runner-1", api.Pagination{}, api.Sortable{})
		}},
		{"repository", enums.DaemonGcRepository, true, func(s *service) ([]*models.DaemonGcRecord, int64, error) {
			return s.ListGcRepositoryRecords(ctx, testNamespace, "runner-1", api.Pagination{}, api.Sortable{})
		}},
		{"tag", enums.DaemonGcTag, false, func(s *service) ([]*models.DaemonGcRecord, int64, error) {
			return s.ListGcTagRecords(ctx, "runner-1", api.Pagination{}, api.Sortable{})
		}},
		{"blob", enums.DaemonGcBlob, false, func(s *service) ([]*models.DaemonGcRecord, int64, error) {
			return s.ListGcBlobRecords(ctx, "runner-1", api.Pagination{}, api.Sortable{})
		}},
	}

	for _, tt := range tests {
		expectScope := func(repo *repodaemonmocks.MockDaemon, ruleID string) {
			if !tt.scoped {
				return
			}
			repo.EXPECT().GetGcRule(gomock.Any(), tt.daemon, gomock.Any()).Return(&models.DaemonGcRule{ID: "rule-1"}, nil)
			repo.EXPECT().GetGcRunner(gomock.Any(), "runner-1").Return(&models.DaemonGcRunner{ID: "runner-1", RuleID: ulid.ID(ruleID)}, nil)
		}
		t.Run(tt.name+"_success", func(t *testing.T) {
			ctrl := gomock.NewController(t)
			repo := repodaemonmocks.NewMockDaemon(ctrl)
			expectScope(repo, "rule-1")
			repo.EXPECT().ListGcRecords(gomock.Any(), "runner-1", gomock.Any(), gomock.Any()).Return([]*models.DaemonGcRecord{{ID: "record-1"}}, int64(1), nil)

			got, total, err := tt.call(&service{RepoDaemon: repo})
			require.NoError(t, err)
			require.Equal(t, int64(1), total)
			require.Len(t, got, 1)
		})
		t.Run(tt.name+"_list_error", func(t *testing.T) {
			ctrl := gomock.NewController(t)
			repo := repodaemonmocks.NewMockDaemon(ctrl)
			expectScope(repo, "rule-1")
			repo.EXPECT().ListGcRecords(gomock.Any(), "runner-1", gomock.Any(), gomock.Any()).Return(nil, int64(0), errors.New("db error"))

			_, _, err := tt.call(&service{RepoDaemon: repo})
			requireErrCode(t, err, errcode.HTTPErrCodeInternalError.Code)
		})
		if !tt.scoped {
			continue
		}
		t.Run(tt.name+"_rule_not_found", func(t *testing.T) {
			ctrl := gomock.NewController(t)
			repo := repodaemonmocks.NewMockDaemon(ctrl)
			repo.EXPECT().GetGcRule(gomock.Any(), tt.daemon, gomock.Any()).Return(nil, gorm.ErrRecordNotFound)

			_, _, err := tt.call(&service{RepoDaemon: repo})
			requireErrCode(t, err, errcode.HTTPErrCodeNotFound.Code)
		})
		t.Run(tt.name+"_runner_not_found", func(t *testing.T) {
			ctrl := gomock.NewController(t)
			repo := repodaemonmocks.NewMockDaemon(ctrl)
			repo.EXPECT().GetGcRule(gomock.Any(), tt.daemon, gomock.Any()).Return(&models.DaemonGcRule{ID: "rule-1"}, nil)
			repo.EXPECT().GetGcRunner(gomock.Any(), "runner-1").Return(nil, gorm.ErrRecordNotFound)

			_, _, err := tt.call(&service{RepoDaemon: repo})
			requireErrCode(t, err, errcode.HTTPErrCodeNotFound.Code)
		})
		t.Run(tt.name+"_runner_from_other_rule", func(t *testing.T) {
			ctrl := gomock.NewController(t)
			repo := repodaemonmocks.NewMockDaemon(ctrl)
			repo.EXPECT().GetGcRule(gomock.Any(), tt.daemon, gomock.Any()).Return(&models.DaemonGcRule{ID: "rule-1"}, nil)
			repo.EXPECT().GetGcRunner(gomock.Any(), "runner-1").Return(&models.DaemonGcRunner{ID: "runner-1", RuleID: "rule-2"}, nil)

			_, _, err := tt.call(&service{RepoDaemon: repo})
			requireErrCode(t, err, errcode.HTTPErrCodeNotFound.Code)
		})
	}
}

func TestUpdateGcRuleRejectsRunning(t *testing.T) {
	ctx := t.Context()
	tests := []struct {
		name   string
		daemon enums.Daemon
		call   func(*service) error
	}{
		{"artifact", enums.DaemonGcArtifact, func(s *service) error {
			return s.UpdateGcArtifactRule(ctx, api.UpdateGcArtifactRuleRequest{NamespaceID: testNamespace})
		}},
		{"repository", enums.DaemonGcRepository, func(s *service) error {
			return s.UpdateGcRepositoryRule(ctx, api.UpdateGcRepositoryRuleRequest{NamespaceID: testNamespace})
		}},
		{"tag", enums.DaemonGcTag, func(s *service) error {
			return s.UpdateGcTagRule(ctx, api.UpdateGcTagRuleRequest{NamespaceID: testNamespace})
		}},
		{"blob", enums.DaemonGcBlob, func(s *service) error { return s.UpdateGcBlobRule(ctx, api.UpdateGcBlobRuleRequest{}) }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			repo := repodaemonmocks.NewMockDaemon(ctrl)
			repo.EXPECT().GetGcRule(gomock.Any(), tt.daemon, gomock.Any()).Return(&models.DaemonGcRule{ID: "rule-1", IsRunning: true}, nil)

			err := tt.call(&service{RepoDaemon: repo})
			requireErrCode(t, err, errcode.HTTPErrCodeBadRequest.Code)
		})
	}
}

func TestUpdateGcRuleInternalError(t *testing.T) {
	ctx := t.Context()
	tests := []struct {
		name   string
		daemon enums.Daemon
		call   func(*service) error
	}{
		{"artifact", enums.DaemonGcArtifact, func(s *service) error {
			return s.UpdateGcArtifactRule(ctx, api.UpdateGcArtifactRuleRequest{NamespaceID: testNamespace})
		}},
		{"repository", enums.DaemonGcRepository, func(s *service) error {
			return s.UpdateGcRepositoryRule(ctx, api.UpdateGcRepositoryRuleRequest{NamespaceID: testNamespace})
		}},
		{"tag", enums.DaemonGcTag, func(s *service) error {
			return s.UpdateGcTagRule(ctx, api.UpdateGcTagRuleRequest{NamespaceID: testNamespace})
		}},
		{"blob", enums.DaemonGcBlob, func(s *service) error { return s.UpdateGcBlobRule(ctx, api.UpdateGcBlobRuleRequest{}) }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			repo := repodaemonmocks.NewMockDaemon(ctrl)
			repo.EXPECT().GetGcRule(gomock.Any(), tt.daemon, gomock.Any()).Return(nil, errors.New("db error"))

			err := tt.call(&service{RepoDaemon: repo})
			requireErrCode(t, err, errcode.HTTPErrCodeInternalError.Code)
		})
	}
}

func TestUpdateGcBlobRuleRejectsNamespace(t *testing.T) {
	err := (&service{}).UpdateGcBlobRule(t.Context(), api.UpdateGcBlobRuleRequest{NamespaceID: testNamespace})
	requireErrCode(t, err, errcode.HTTPErrCodeUnauthorized.Code)
}

func TestIsGlobalNamespace(t *testing.T) {
	require.True(t, isGlobalNamespace(""))
	require.True(t, isGlobalNamespace("0"))
	require.False(t, isGlobalNamespace(testNamespace))
}

func TestCreateGcRunnerErrorMapping(t *testing.T) {
	ctx := t.Context()
	tests := []struct {
		name   string
		daemon enums.Daemon
		call   func(*service) error
	}{
		{"artifact", enums.DaemonGcArtifact, func(s *service) error {
			return s.CreateGcArtifactRunner(ctx, api.CreateGcArtifactRunnerRequest{NamespaceID: testNamespace})
		}},
		{"repository", enums.DaemonGcRepository, func(s *service) error {
			return s.CreateGcRepositoryRunner(ctx, api.CreateGcRepositoryRunnerRequest{NamespaceID: testNamespace})
		}},
		{"tag", enums.DaemonGcTag, func(s *service) error {
			return s.CreateGcTagRunner(ctx, api.CreateGcTagRunnerRequest{NamespaceID: testNamespace})
		}},
		{"blob", enums.DaemonGcBlob, func(s *service) error { return s.CreateGcBlobRunner(ctx, "user-1", api.CreateGcBlobRunnerRequest{}) }},
	}

	for _, tt := range tests {
		t.Run(tt.name+"_not_found", func(t *testing.T) {
			ctrl := gomock.NewController(t)
			repo := repodaemonmocks.NewMockDaemon(ctrl)
			repo.EXPECT().GetGcRule(gomock.Any(), tt.daemon, gomock.Any()).Return(nil, gorm.ErrRecordNotFound)

			err := tt.call(&service{RepoDaemon: repo})
			requireErrCode(t, err, errcode.HTTPErrCodeNotFound.Code)
		})
		t.Run(tt.name+"_internal_error", func(t *testing.T) {
			ctrl := gomock.NewController(t)
			repo := repodaemonmocks.NewMockDaemon(ctrl)
			repo.EXPECT().GetGcRule(gomock.Any(), tt.daemon, gomock.Any()).Return(nil, errors.New("db error"))

			err := tt.call(&service{RepoDaemon: repo})
			requireErrCode(t, err, errcode.HTTPErrCodeInternalError.Code)
		})
		t.Run(tt.name+"_running", func(t *testing.T) {
			ctrl := gomock.NewController(t)
			repo := repodaemonmocks.NewMockDaemon(ctrl)
			repo.EXPECT().GetGcRule(gomock.Any(), tt.daemon, gomock.Any()).Return(&models.DaemonGcRule{ID: "rule-1", IsRunning: true}, nil)

			err := tt.call(&service{RepoDaemon: repo})
			requireErrCode(t, err, errcode.HTTPErrCodeBadRequest.Code)
		})
	}
}
