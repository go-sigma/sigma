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

package daemons

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/go-sigma/sigma/pkg/api"
	"github.com/go-sigma/sigma/pkg/api/enums"
	"github.com/go-sigma/sigma/pkg/dal/models"
	daemonsmocks "github.com/go-sigma/sigma/pkg/service/daemons/mocks"
)

func TestUpdateGcArtifactRule(t *testing.T) {
	ctrl := gomock.NewController(t)
	serviceObj := daemonsmocks.NewMockDaemonService(ctrl)
	serviceObj.EXPECT().
		UpdateGcArtifactRule(gomock.Any(), gomock.Any()).
		Return(nil)

	recorder, c := newDaemonsContext(t)
	(&handler{DaemonSvc: serviceObj}).UpdateGcArtifactRule(c, &api.UpdateGcArtifactRuleRequest{NamespaceID: "1", RetentionDay: 7})
	c.Writer.WriteHeaderNow()

	require.Equal(t, http.StatusNoContent, recorder.Code)
}

func TestUpdateGcArtifactRuleReturnsInternalError(t *testing.T) {
	ctrl := gomock.NewController(t)
	serviceObj := daemonsmocks.NewMockDaemonService(ctrl)
	serviceObj.EXPECT().
		UpdateGcArtifactRule(gomock.Any(), gomock.Any()).
		Return(errors.New("update failed"))

	recorder, c := newDaemonsContext(t)
	(&handler{DaemonSvc: serviceObj}).UpdateGcArtifactRule(c, &api.UpdateGcArtifactRuleRequest{NamespaceID: "1"})
	c.Writer.WriteHeaderNow()

	require.Equal(t, http.StatusInternalServerError, recorder.Code)
}

func TestCreateGcArtifactRunner(t *testing.T) {
	ctrl := gomock.NewController(t)
	serviceObj := daemonsmocks.NewMockDaemonService(ctrl)
	serviceObj.EXPECT().
		CreateGcArtifactRunner(gomock.Any(), gomock.Any()).
		Return(nil)

	recorder, c := newDaemonsContext(t)
	(&handler{DaemonSvc: serviceObj}).CreateGcArtifactRunner(c, &api.CreateGcArtifactRunnerRequest{NamespaceID: "1"})
	c.Writer.WriteHeaderNow()

	require.Equal(t, http.StatusCreated, recorder.Code)
}

func TestCreateGcArtifactRunnerReturnsInternalError(t *testing.T) {
	ctrl := gomock.NewController(t)
	serviceObj := daemonsmocks.NewMockDaemonService(ctrl)
	serviceObj.EXPECT().
		CreateGcArtifactRunner(gomock.Any(), gomock.Any()).
		Return(errors.New("create failed"))

	recorder, c := newDaemonsContext(t)
	(&handler{DaemonSvc: serviceObj}).CreateGcArtifactRunner(c, &api.CreateGcArtifactRunnerRequest{NamespaceID: "1"})
	c.Writer.WriteHeaderNow()

	require.Equal(t, http.StatusInternalServerError, recorder.Code)
}

func TestListGcArtifactRunners(t *testing.T) {
	ctrl := gomock.NewController(t)
	serviceObj := daemonsmocks.NewMockDaemonService(ctrl)
	serviceObj.EXPECT().
		ListGcArtifactRunners(gomock.Any(), "1", gomock.Any(), gomock.Any()).
		DoAndReturn(func(_ context.Context, namespaceID string, pagination api.Pagination, sort api.Sortable) ([]*models.DaemonGcRunner, int64, error) {
			require.Equal(t, "1", namespaceID)
			return []*models.DaemonGcRunner{{
				ID:           "2",
				Status:       enums.TaskCommonStatusSuccess,
				Message:      []byte("log"),
				SuccessCount: new(int64(10)),
				FailedCount:  new(int64(1)),
				CreatedAt:    1,
				UpdatedAt:    1,
			}}, 1, nil
		})

	recorder, c := newDaemonsContext(t)
	(&handler{DaemonSvc: serviceObj}).ListGcArtifactRunners(c, &api.ListGcArtifactRunnersRequest{NamespaceID: "1"})
	c.Writer.WriteHeaderNow()

	require.Equal(t, http.StatusOK, recorder.Code)
	require.Contains(t, recorder.Body.String(), `"total":1`)
	require.Contains(t, recorder.Body.String(), `"id":"2"`)
}

func TestListGcArtifactRunnersReturnsInternalError(t *testing.T) {
	ctrl := gomock.NewController(t)
	serviceObj := daemonsmocks.NewMockDaemonService(ctrl)
	serviceObj.EXPECT().
		ListGcArtifactRunners(gomock.Any(), "1", gomock.Any(), gomock.Any()).
		Return(nil, int64(0), errors.New("list failed"))

	recorder, c := newDaemonsContext(t)
	(&handler{DaemonSvc: serviceObj}).ListGcArtifactRunners(c, &api.ListGcArtifactRunnersRequest{NamespaceID: "1"})
	c.Writer.WriteHeaderNow()

	require.Equal(t, http.StatusInternalServerError, recorder.Code)
}

func TestListGcArtifactRecords(t *testing.T) {
	ctrl := gomock.NewController(t)
	serviceObj := daemonsmocks.NewMockDaemonService(ctrl)
	serviceObj.EXPECT().
		ListGcArtifactRecords(gomock.Any(), "1", "2", gomock.Any(), gomock.Any()).
		DoAndReturn(func(_ context.Context, namespaceID, runnerID string, pagination api.Pagination, sort api.Sortable) ([]*models.DaemonGcRecord, int64, error) {
			require.Equal(t, "1", namespaceID)
			require.Equal(t, "2", runnerID)
			return []*models.DaemonGcRecord{{
				ID:        "3",
				RunnerID:  "2",
				Resource:  "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
				Status:    enums.GcRecordStatusSuccess,
				Message:   []byte("log"),
				CreatedAt: 1,
				UpdatedAt: 1,
			}}, 1, nil
		})

	recorder, c := newDaemonsContext(t)
	(&handler{DaemonSvc: serviceObj}).ListGcArtifactRecords(c, &api.ListGcArtifactRecordsRequest{NamespaceID: "1", RunnerID: "2"})
	c.Writer.WriteHeaderNow()

	require.Equal(t, http.StatusOK, recorder.Code)
	require.Contains(t, recorder.Body.String(), `"total":1`)
	require.Contains(t, recorder.Body.String(), `"digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"`)
}

func TestListGcArtifactRecordsReturnsInternalError(t *testing.T) {
	ctrl := gomock.NewController(t)
	serviceObj := daemonsmocks.NewMockDaemonService(ctrl)
	serviceObj.EXPECT().
		ListGcArtifactRecords(gomock.Any(), "1", "2", gomock.Any(), gomock.Any()).
		Return(nil, int64(0), errors.New("list failed"))

	recorder, c := newDaemonsContext(t)
	(&handler{DaemonSvc: serviceObj}).ListGcArtifactRecords(c, &api.ListGcArtifactRecordsRequest{NamespaceID: "1", RunnerID: "2"})
	c.Writer.WriteHeaderNow()

	require.Equal(t, http.StatusInternalServerError, recorder.Code)
}
