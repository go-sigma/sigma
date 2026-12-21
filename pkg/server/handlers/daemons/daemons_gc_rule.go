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
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/go-sigma/sigma/pkg/api"
	"github.com/go-sigma/sigma/pkg/consts"
	"github.com/go-sigma/sigma/pkg/server/errcode"
)

// formatMillisecondTimestamp formats a millisecond timestamp as the default time pattern.
func formatMillisecondTimestamp(timestamp int64) string {
	return time.Unix(0, timestamp*int64(time.Millisecond)).UTC().Format(consts.DefaultTimePattern)
}

// formatMillisecondTimestampPtr formats an optional millisecond timestamp as the default time pattern.
func formatMillisecondTimestampPtr(timestamp *int64) *string {
	if timestamp == nil {
		return nil
	}
	formatted := formatMillisecondTimestamp(*timestamp)
	return &formatted
}

// ListGcRules handles the request to list the configured daemon gc rules
//
//	@Summary	List daemon gc rules
//	@security	BasicAuth
//	@Tags		Daemon
//	@Accept		json
//	@Produce	json
//	@Router		/daemons/ [get]
//	@Param		namespace_id	query		string	false	"Namespace id, empty for the global daemons"
//	@Success	200				{object}	api.ListGcRulesResponse
//	@Failure	400				{object}	errcode.ErrCode
//	@Failure	401				{object}	errcode.ErrCode
//	@Failure	500				{object}	errcode.ErrCode
func (h *handler) ListGcRules(c *gin.Context, req *api.ListGcRulesRequest) {
	ctx := c.Request.Context()

	ruleObjs, err := h.DaemonSvc.ListGcRules(ctx, req.NamespaceID)
	if err != nil {
		if e, ok := errcode.AsType[errcode.ErrCode](err); ok {
			errcode.NewHTTPError(c, e)
			return
		}
		errcode.NewHTTPError(c, errcode.HTTPErrCodeInternalError, fmt.Sprintf("List gc rules failed: %v", err))
		return
	}
	items := make([]api.DaemonGcRuleItem, 0, len(ruleObjs))
	for _, ruleObj := range ruleObjs {
		item := api.DaemonGcRuleItem{
			Type:                ruleObj.Rule.Type,
			IsRunning:           ruleObj.Rule.IsRunning,
			RetentionDay:        ruleObj.Rule.RetentionDay,
			CronEnabled:         ruleObj.Rule.CronEnabled,
			CronRule:            ruleObj.Rule.CronRule,
			CronNextTrigger:     formatMillisecondTimestampPtr(ruleObj.Rule.CronNextTrigger),
			RetentionRuleType:   ruleObj.Rule.RetentionRuleType,
			RetentionRuleAmount: ruleObj.Rule.RetentionRuleAmount,
			RetentionPattern:    ruleObj.Rule.RetentionPattern,
			CreatedAt:           formatMillisecondTimestamp(ruleObj.Rule.CreatedAt),
			UpdatedAt:           formatMillisecondTimestamp(ruleObj.Rule.UpdatedAt),
		}
		if ruleObj.Latest != nil {
			item.LatestRunner = &api.DaemonGcLatestRunner{
				ID:           string(ruleObj.Latest.ID),
				Status:       ruleObj.Latest.Status,
				StartedAt:    formatMillisecondTimestampPtr(ruleObj.Latest.StartedAt),
				EndedAt:      formatMillisecondTimestampPtr(ruleObj.Latest.EndedAt),
				SuccessCount: ruleObj.Latest.SuccessCount,
				FailedCount:  ruleObj.Latest.FailedCount,
				CreatedAt:    formatMillisecondTimestamp(ruleObj.Latest.CreatedAt),
			}
		}
		items = append(items, item)
	}
	c.JSON(http.StatusOK, api.ListGcRulesResponse{Items: items})
}
