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

package builders

import (
	"context"

	"go.uber.org/mock/gomock"

	"github.com/go-sigma/sigma/pkg/api/enums"
	"github.com/go-sigma/sigma/pkg/authz"
	"github.com/go-sigma/sigma/pkg/dal/models"
	buildersmocks "github.com/go-sigma/sigma/pkg/service/builders/mocks"
)

type fakeAuthorizer struct {
	allow bool
}

var _ authz.Authorizer = fakeAuthorizer{}

func (f fakeAuthorizer) Authorize(context.Context, string, bool, string, string) (bool, error) {
	return false, nil
}

func (f fakeAuthorizer) Namespace(context.Context, models.User, string, enums.Auth) (bool, error) {
	return false, nil
}

func (f fakeAuthorizer) NamespaceRole(context.Context, models.User, string) (*enums.NamespaceRole, error) {
	return nil, nil
}

func (f fakeAuthorizer) NamespacesRole(context.Context, models.User, []string) (map[string]*enums.NamespaceRole, error) {
	return nil, nil
}

func (f fakeAuthorizer) Repository(context.Context, models.User, string, enums.Auth) (bool, error) {
	return f.allow, nil
}

func (f fakeAuthorizer) Tag(context.Context, models.User, string, enums.Auth) (bool, error) {
	return false, nil
}

func (f fakeAuthorizer) Artifact(context.Context, models.User, string, enums.Auth) (bool, error) {
	return false, nil
}

// newBuilderHandler builds a handler whose repository ownership and permission
// checks pass, so tests can focus on the action under test.
func newBuilderHandler(serviceObj *buildersmocks.MockBuilderService) *handler {
	serviceObj.EXPECT().
		ResolveRepository(gomock.Any(), gomock.Any(), gomock.Any()).
		Return(&models.Repository{ID: "repository-1"}, nil).
		AnyTimes()
	return &handler{BuilderSvc: serviceObj, Authorizer: fakeAuthorizer{allow: true}}
}
