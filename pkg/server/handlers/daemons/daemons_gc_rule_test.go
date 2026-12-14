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
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/go-sigma/sigma/pkg/api"
	"github.com/go-sigma/sigma/pkg/api/enums"
	"github.com/go-sigma/sigma/pkg/dal/models"
	svcdaemons "github.com/go-sigma/sigma/pkg/service/daemons"
	daemonsmocks "github.com/go-sigma/sigma/pkg/service/daemons/mocks"
)

func TestListGcRules(t *testing.T) {
	ctrl := gomock.NewController(t)
	serviceObj := daemonsmocks.NewMockDaemonService(ctrl)
	startedAt := int64(0)
	serviceObj.EXPECT().
		ListGcRules(gomock.Any(), "1").
		Return([]*svcdaemons.GcRuleWithLatestRunner{
			{
				Rule: &models.DaemonGcRule{
					ID:              "rule-1",
					Type:            enums.DaemonGcRepository,
					RetentionDay:    7,
					CronEnabled:     true,
					CronRule:        new("0 0 * * 6"),
					CronNextTrigger: nil,
				},
				Latest: &models.DaemonGcRunner{
					ID:        "runner-1",
					Status:    enums.TaskCommonStatusSuccess,
					StartedAt: &startedAt,
				},
			},
		}, nil)

	recorder, c := newDaemonsContext(t)
	(&handler{DaemonSvc: serviceObj}).ListGcRules(c, &api.ListGcRulesRequest{NamespaceID: "1"})
	c.Writer.WriteHeaderNow()

	require.Equal(t, http.StatusOK, recorder.Code)
	require.Contains(t, recorder.Body.String(), `"type":"GcRepository"`)
	require.Contains(t, recorder.Body.String(), `"retention_day":7`)
	require.Contains(t, recorder.Body.String(), `"latest_runner":`)
	require.Contains(t, recorder.Body.String(), `"started_at":"1970-01-01 00:00:00"`)
}

func TestListGcRulesEmpty(t *testing.T) {
	ctrl := gomock.NewController(t)
	serviceObj := daemonsmocks.NewMockDaemonService(ctrl)
	serviceObj.EXPECT().
		ListGcRules(gomock.Any(), "").
		Return(nil, nil)

	recorder, c := newDaemonsContext(t)
	(&handler{DaemonSvc: serviceObj}).ListGcRules(c, &api.ListGcRulesRequest{})
	c.Writer.WriteHeaderNow()

	require.Equal(t, http.StatusOK, recorder.Code)
	require.Contains(t, recorder.Body.String(), `"items":[]`)
}

func TestListGcRulesReturnsInternalError(t *testing.T) {
	ctrl := gomock.NewController(t)
	serviceObj := daemonsmocks.NewMockDaemonService(ctrl)
	serviceObj.EXPECT().
		ListGcRules(gomock.Any(), "1").
		Return(nil, errors.New("list failed"))

	recorder, c := newDaemonsContext(t)
	(&handler{DaemonSvc: serviceObj}).ListGcRules(c, &api.ListGcRulesRequest{NamespaceID: "1"})
	c.Writer.WriteHeaderNow()

	require.Equal(t, http.StatusInternalServerError, recorder.Code)
}
