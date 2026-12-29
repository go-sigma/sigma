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

package replication

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/distribution/distribution/v3"
	"github.com/opencontainers/go-digest"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/go-sigma/sigma/pkg/api"
	"github.com/go-sigma/sigma/pkg/api/enums"
	"github.com/go-sigma/sigma/pkg/config"
	"github.com/go-sigma/sigma/pkg/consts"
	"github.com/go-sigma/sigma/pkg/dal/models"
	repoendpoint "github.com/go-sigma/sigma/pkg/dal/repository/endpoint"
	reponamespace "github.com/go-sigma/sigma/pkg/dal/repository/namespace"
	reporegistry "github.com/go-sigma/sigma/pkg/dal/repository/registry"
	replicationrepo "github.com/go-sigma/sigma/pkg/dal/repository/replication"
	workqmocks "github.com/go-sigma/sigma/pkg/infra/workq/mocks"
	"github.com/go-sigma/sigma/pkg/server/errcode"
	svcendpointmocks "github.com/go-sigma/sigma/pkg/service/endpoint/mocks"
	storagemocks "github.com/go-sigma/sigma/pkg/storage/mocks"
	"github.com/go-sigma/sigma/pkg/testkit"
	"github.com/go-sigma/sigma/pkg/utils/ulid"
)

type testEnv struct {
	t           *testing.T
	svc         Service
	ctrl        *gomock.Controller
	producer    *workqmocks.MockProducer
	storage     *storagemocks.MockStorageDriver
	endpointSvc *svcendpointmocks.MockEndpointService
	ns          *models.Namespace
	repo        *models.Repository
	endpoint    *models.RegistryEndpoint
	artifact    *models.Artifact
	tag         *models.Tag
	manifestRaw []byte
	blobs       map[string][]byte
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	testkit.InitRepository(t)
	ctrl := gomock.NewController(t)
	producer := workqmocks.NewMockProducer(ctrl)
	storage := storagemocks.NewMockStorageDriver(ctrl)
	endpointSvc := svcendpointmocks.NewMockEndpointService(ctrl)
	svc := &service{
		Config: &config.Configuration{
			HTTP:        config.ConfigurationHTTP{Endpoint: "https://sigma.local"},
			Replication: config.ConfigurationReplication{OriginSecret: "test-origin-secret"},
		},
		RepoReplication: replicationrepo.NewReplication(),
		RepoEndpoint:    repoendpoint.NewEndpoint(),
		RepoNs:          reponamespace.NewNamespace(),
		RepoRegistry:    reporegistry.NewRepository(),
		RepoArtifact:    reporegistry.NewArtifact(),
		EndpointSvc:     endpointSvc,
		Storage:         storage,
		Producer:        producer,
	}
	ctx := t.Context()
	ns := &models.Namespace{ID: ulid.NewString(), Name: "mirror", Visibility: enums.VisibilityPrivate}
	require.NoError(t, reponamespace.NewNamespace().Create(ctx, ns))
	repo := &models.Repository{ID: ulid.NewString(), NamespaceID: ns.ID, Name: "mirror/app"}
	require.NoError(t, reporegistry.NewRepository().Create(ctx, repo))

	configData := []byte("config-data")
	layerData := []byte("layer-data")
	blobs := map[string][]byte{
		digest.FromBytes(configData).String(): configData,
		digest.FromBytes(layerData).String():  layerData,
	}
	manifest := map[string]any{
		"schemaVersion": 2,
		"mediaType":     "application/vnd.oci.image.manifest.v1+json",
		"config": map[string]any{
			"mediaType": "application/vnd.oci.image.config.v1+json",
			"digest":    digest.FromBytes(configData).String(),
			"size":      len(configData),
		},
		"layers": []map[string]any{{
			"mediaType": "application/vnd.oci.image.layer.v1.tar",
			"digest":    digest.FromBytes(layerData).String(),
			"size":      len(layerData),
		}},
	}
	manifestRaw, err := json.Marshal(manifest)
	require.NoError(t, err)
	manifestDigest := digest.FromBytes(manifestRaw)
	artifact := &models.Artifact{
		ID:           ulid.NewString(),
		NamespaceID:  ns.ID,
		RepositoryID: repo.ID,
		Digest:       manifestDigest.String(),
		Size:         int64(len(manifestRaw)),
		ContentType:  "application/vnd.oci.image.manifest.v1+json",
	}
	require.NoError(t, reporegistry.NewArtifact().Create(ctx, artifact))
	tag := &models.Tag{ID: ulid.NewString(), RepositoryID: repo.ID, ArtifactID: artifact.ID, Name: "latest"}
	require.NoError(t, reporegistry.NewTag().Create(ctx, tag))

	endpoint := &models.RegistryEndpoint{
		ID:         ulid.NewString(),
		Name:       "dest",
		Endpoint:   "https://dest.example.com",
		TLSVerify:  true,
		RetryCount: 1,
	}
	require.NoError(t, repoendpoint.NewEndpoint().Create(ctx, endpoint))

	env := &testEnv{
		t: t, svc: svc, ctrl: ctrl, producer: producer, storage: storage, endpointSvc: endpointSvc,
		ns: ns, repo: repo, endpoint: endpoint, artifact: artifact, tag: tag,
		manifestRaw: manifestRaw, blobs: blobs,
	}
	env.storage.EXPECT().Reader(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, path string) (io.ReadCloser, error) {
		if strings.Contains(path, "/manifests/") {
			return io.NopCloser(bytes.NewReader(manifestRaw)), nil
		}
		for d, data := range blobs {
			dgst, _ := digest.Parse(d)
			if strings.Contains(strings.ReplaceAll(path, "/", ""), dgst.Encoded()) {
				return io.NopCloser(bytes.NewReader(data)), nil
			}
		}
		return nil, fmt.Errorf("unexpected storage path %s", path)
	}).AnyTimes()
	return env
}

func (e *testEnv) endpointConfig() {
	e.endpointSvc.EXPECT().ToConfig(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, ep *models.RegistryEndpoint) (*config.ConfigurationProxy, error) {
		return &config.ConfigurationProxy{Enabled: true, Endpoint: ep.Endpoint, TlsVerify: ep.TLSVerify, RetryCount: ep.RetryCount}, nil
	}).AnyTimes()
}

type fakeRegistry struct {
	mu            sync.Mutex
	t             *testing.T
	manifests     map[string][]byte
	tags          map[string]bool
	blobs         map[string][]byte
	referrers     map[string][]distribution.Descriptor
	putHeaders    http.Header
	deleteHeaders http.Header
	deleted       []string
}

func newFakeRegistry(t *testing.T) (*fakeRegistry, *httptest.Server) {
	f := &fakeRegistry{t: t, manifests: map[string][]byte{}, tags: map[string]bool{}, blobs: map[string][]byte{}, referrers: map[string][]distribution.Descriptor{}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if r.URL.Path == "/v2/" {
			w.WriteHeader(http.StatusOK)
			return
		}
		if strings.Contains(r.URL.Path, "/blobs/uploads") {
			switch r.Method {
			case http.MethodPost:
				w.Header().Set(consts.HeaderLocation, "/v2/test/repo/blobs/uploads/1")
				w.WriteHeader(http.StatusAccepted)
			case http.MethodPut:
				body, _ := io.ReadAll(r.Body)
				f.blobs[r.URL.Query().Get("digest")] = body
				w.WriteHeader(http.StatusCreated)
			default:
				w.WriteHeader(http.StatusNotFound)
			}
			return
		}
		if strings.Contains(r.URL.Path, "/referrers/") {
			subject := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
			if r.Method != http.MethodGet {
				w.WriteHeader(http.StatusMethodNotAllowed)
				return
			}
			body, err := json.Marshal(map[string]any{
				"schemaVersion": 2,
				"mediaType":     "application/vnd.oci.image.index.v1+json",
				"manifests":     f.referrers[subject],
			})
			if err != nil {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			w.Header().Set(consts.HeaderContentType, "application/vnd.oci.image.index.v1+json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(body)
			return
		}
		if strings.Contains(r.URL.Path, "/blobs/") {
			dgst := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
			body, ok := f.blobs[dgst]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			w.Header().Set(consts.HeaderContentLength, fmt.Sprintf("%d", len(body)))
			w.Header().Set(consts.ContentDigest, dgst)
			w.Header().Set(consts.HeaderContentType, "application/octet-stream")
			if r.Method == http.MethodGet {
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write(body)
				return
			}
			w.WriteHeader(http.StatusOK)
			return
		}
		if strings.Contains(r.URL.Path, "/manifests/") {
			ref := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
			switch r.Method {
			case http.MethodHead:
				if _, ok := f.manifests[ref]; !ok && !f.tags[ref] {
					w.WriteHeader(http.StatusNotFound)
					return
				}
				w.WriteHeader(http.StatusOK)
			case http.MethodGet:
				body, ok := f.manifests[ref]
				if !ok {
					if f.tags[ref] {
						body = f.manifests["latest"]
					} else {
						w.WriteHeader(http.StatusNotFound)
						return
					}
				}
				w.Header().Set(consts.HeaderContentType, "application/vnd.oci.image.manifest.v1+json")
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write(body)
			case http.MethodPut:
				body, _ := io.ReadAll(r.Body)
				f.putHeaders = r.Header.Clone()
				f.manifests[ref] = body
				if _, err := digest.Parse(ref); err != nil {
					f.tags[ref] = true
				}
				w.WriteHeader(http.StatusCreated)
			case http.MethodDelete:
				f.deleteHeaders = r.Header.Clone()
				f.deleted = append(f.deleted, ref)
				delete(f.tags, ref)
				w.WriteHeader(http.StatusAccepted)
			}
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	u, _ := url.Parse(srv.URL)
	f.t = t
	f.manifests["repo"] = nil
	_ = u
	return f, srv
}

func (e *testEnv) createRule(trigger enums.ReplicationTriggerMode, sourceID *ulid.ID, destID ulid.ID) *models.ReplicationRule {
	rule := &models.ReplicationRule{
		ID:               ulid.NewString(),
		Name:             "rule-" + string(ulid.NewString()),
		NamespaceID:      e.ns.ID,
		SourceEndpointID: sourceID,
		DestEndpointID:   destID,
		TriggerMode:      trigger,
		Enabled:          true,
		Override:         true,
	}
	require.NoError(e.t, replicationrepo.NewReplication().CreateRule(e.t.Context(), rule))
	return rule
}

func TestRuleCRUDValidation(t *testing.T) {
	env := newTestEnv(t)
	ctx := t.Context()
	rule, err := env.svc.CreateRule(ctx, api.PostReplicationRuleRequest{
		Name:           "manual-rule",
		NamespaceID:    string(env.ns.ID),
		DestEndpointID: string(env.endpoint.ID),
		TriggerMode:    enums.ReplicationTriggerModeManual,
	})
	require.NoError(t, err)
	require.Equal(t, "manual-rule", rule.Name)

	_, err = env.svc.CreateRule(ctx, api.PostReplicationRuleRequest{
		Name:             "bad-event",
		NamespaceID:      string(env.ns.ID),
		SourceEndpointID: new(string(env.endpoint.ID)),
		DestEndpointID:   string(env.endpoint.ID),
		TriggerMode:      enums.ReplicationTriggerModeEvent,
	})
	require.Error(t, err)

	_, err = env.svc.CreateRule(ctx, api.PostReplicationRuleRequest{
		Name:             "same-endpoint",
		NamespaceID:      string(env.ns.ID),
		SourceEndpointID: new(string(env.endpoint.ID)),
		DestEndpointID:   string(env.endpoint.ID),
		TriggerMode:      enums.ReplicationTriggerModeManual,
	})
	require.Error(t, err)

	_, err = env.svc.CreateRule(ctx, api.PostReplicationRuleRequest{
		Name:           "bad-cron",
		NamespaceID:    string(env.ns.ID),
		DestEndpointID: string(env.endpoint.ID),
		TriggerMode:    enums.ReplicationTriggerModeScheduled,
		Cron:           new("not a cron"),
	})
	require.Error(t, err)

	_, err = env.svc.CreateRule(ctx, api.PostReplicationRuleRequest{
		Name:           "bad-regex",
		NamespaceID:    string(env.ns.ID),
		DestEndpointID: string(env.endpoint.ID),
		TriggerMode:    enums.ReplicationTriggerModeManual,
		FilterRepo:     new("["),
	})
	require.Error(t, err)

	// Local source with destination pointing to local sigma is rejected.
	localEndpoint := &models.RegistryEndpoint{ID: ulid.NewString(), Name: "local", Endpoint: "https://sigma.local", TLSVerify: true, RetryCount: 1}
	require.NoError(t, repoendpoint.NewEndpoint().Create(ctx, localEndpoint))
	_, err = env.svc.CreateRule(ctx, api.PostReplicationRuleRequest{
		Name:           "self",
		NamespaceID:    string(env.ns.ID),
		DestEndpointID: string(localEndpoint.ID),
		TriggerMode:    enums.ReplicationTriggerModeManual,
	})
	require.Error(t, err)
	code, ok := errcode.AsType[errcode.ErrCode](err)
	require.True(t, ok)
	require.Equal(t, errcode.HTTPErrCodeBadRequest.Code, code.Code)
}

func TestManualTriggerAndFilter(t *testing.T) {
	env := newTestEnv(t)
	ctx := t.Context()
	env.producer.EXPECT().Produce(gomock.Any(), enums.DaemonReplicationTask, gomock.Any()).Return(nil).Times(1)
	rule, err := env.svc.CreateRule(ctx, api.PostReplicationRuleRequest{
		Name: "manual", NamespaceID: string(env.ns.ID), DestEndpointID: string(env.endpoint.ID),
		TriggerMode: enums.ReplicationTriggerModeManual, FilterRepo: new("mirror/app"), FilterTag: new("^latest$"),
	})
	require.NoError(t, err)
	run, err := env.svc.TriggerRule(ctx, string(rule.ID), "")
	require.NoError(t, err)
	require.Equal(t, enums.ReplicationRunStatusDoing, run.Status)
	tasks, total, err := env.svc.ListTasks(ctx, string(run.ID), api.Pagination{Page: new(1), Limit: new(10)}, api.Sortable{})
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Len(t, tasks, 1)
	require.Equal(t, env.tag.Name, tasks[0].Tag)
	require.Equal(t, env.artifact.Digest, tasks[0].Digest)
}

func TestHandleEventSkipsOriginAndCreatesTask(t *testing.T) {
	env := newTestEnv(t)
	ctx := t.Context()
	rule := env.createRule(enums.ReplicationTriggerModeEvent, nil, env.endpoint.ID)
	env.producer.EXPECT().Produce(gomock.Any(), enums.DaemonReplicationTask, gomock.Any()).Return(nil).Times(1)
	err := env.svc.HandleEvent(ctx, api.DaemonReplicationEventPayload{
		Action:       enums.ReplicationActionPush,
		RepositoryID: string(env.repo.ID),
		Tag:          "latest",
		Digest:       env.artifact.Digest,
	})
	require.NoError(t, err)
	runs, total, err := env.svc.ListRuns(ctx, new(string(rule.ID)), api.Pagination{Page: new(1), Limit: new(10)}, api.Sortable{})
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Len(t, runs, 1)
	require.Equal(t, enums.ReplicationTriggerModeEvent, runs[0].Trigger)

	// Event originating from the destination host must not bounce back.
	err = env.svc.HandleEvent(ctx, api.DaemonReplicationEventPayload{
		Action:       enums.ReplicationActionPush,
		RepositoryID: string(env.repo.ID),
		Tag:          "latest",
		Digest:       env.artifact.Digest,
		OriginHost:   "dest.example.com",
	})
	require.NoError(t, err)
	_, total, err = env.svc.ListRuns(ctx, new(string(rule.ID)), api.Pagination{Page: new(1), Limit: new(10)}, api.Sortable{})
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
}

func TestExecutePushAndDeleteTask(t *testing.T) {
	env := newTestEnv(t)
	ctx := t.Context()
	registry, srv := newFakeRegistry(t)
	defer srv.Close()
	parsed, _ := url.Parse(srv.URL)
	endpoint := &models.RegistryEndpoint{ID: ulid.NewString(), Name: "local-dest", Endpoint: srv.URL, TLSVerify: true, RetryCount: 1}
	require.NoError(t, repoendpoint.NewEndpoint().Create(ctx, endpoint))
	env.endpointConfig()

	rule := env.createRule(enums.ReplicationTriggerModeManual, nil, endpoint.ID)
	run := &models.ReplicationRun{ID: ulid.NewString(), RuleID: rule.ID, Trigger: enums.ReplicationTriggerModeManual, Status: enums.ReplicationRunStatusDoing}
	require.NoError(t, replicationrepo.NewReplication().CreateRun(ctx, run))
	task := &models.ReplicationTask{ID: ulid.NewString(), RunID: run.ID, Action: enums.ReplicationActionPush, Repository: env.repo.Name, Digest: env.artifact.Digest, Tag: env.tag.Name, Status: enums.TaskCommonStatusPending}
	require.NoError(t, replicationrepo.NewReplication().CreateTask(ctx, task))
	require.NoError(t, env.svc.ExecuteTask(ctx, string(task.ID)))

	gotTask, err := replicationrepo.NewReplication().GetTask(ctx, string(task.ID))
	require.NoError(t, err)
	msg := ""
	if gotTask.Message != nil {
		msg = *gotTask.Message
	}
	require.Equal(t, enums.TaskCommonStatusSuccess, gotTask.Status, msg)
	gotRun, err := env.svc.GetRun(ctx, string(run.ID))
	require.NoError(t, err)
	require.Equal(t, enums.ReplicationRunStatusSuccess, gotRun.Status)
	_ = parsed
	require.Equal(t, "sigma.local", registry.putHeaders.Get(consts.HeaderReplicationOrigin))
	require.NotEmpty(t, registry.putHeaders.Get(consts.HeaderReplicationTimestamp))
	require.NotEmpty(t, registry.putHeaders.Get(consts.HeaderReplicationSignature))
	require.Contains(t, registry.tags, env.tag.Name)
	require.Len(t, registry.blobs, len(env.blobs))

	deleteTask := &models.ReplicationTask{ID: ulid.NewString(), RunID: run.ID, Action: enums.ReplicationActionDelete, Repository: env.repo.Name, Tag: env.tag.Name, Status: enums.TaskCommonStatusPending}
	require.NoError(t, replicationrepo.NewReplication().CreateTask(ctx, deleteTask))
	require.NoError(t, env.svc.ExecuteTask(ctx, string(deleteTask.ID)))
	gotTask, err = replicationrepo.NewReplication().GetTask(ctx, string(deleteTask.ID))
	require.NoError(t, err)
	msg = ""
	if gotTask.Message != nil {
		msg = *gotTask.Message
	}
	require.Equal(t, enums.TaskCommonStatusSuccess, gotTask.Status, msg)
	require.Contains(t, registry.deleted, env.tag.Name)
	require.Equal(t, "sigma.local", registry.deleteHeaders.Get(consts.HeaderReplicationOrigin))
	require.NotEmpty(t, registry.deleteHeaders.Get(consts.HeaderReplicationTimestamp))
	require.NotEmpty(t, registry.deleteHeaders.Get(consts.HeaderReplicationSignature))
}

func TestExecuteRemoteSourceCopiesReferrers(t *testing.T) {
	env := newTestEnv(t)
	ctx := t.Context()
	source, sourceSrv := newFakeRegistry(t)
	defer sourceSrv.Close()
	dest, destSrv := newFakeRegistry(t)
	defer destSrv.Close()

	sourceEndpoint := &models.RegistryEndpoint{ID: ulid.NewString(), Name: "source-remote", Endpoint: sourceSrv.URL, TLSVerify: true, RetryCount: 1}
	destEndpoint := &models.RegistryEndpoint{ID: ulid.NewString(), Name: "dest-remote", Endpoint: destSrv.URL, TLSVerify: true, RetryCount: 1}
	require.NoError(t, repoendpoint.NewEndpoint().Create(ctx, sourceEndpoint))
	require.NoError(t, repoendpoint.NewEndpoint().Create(ctx, destEndpoint))
	env.endpointConfig()

	// Seed the remote source with the main manifest and its blobs.
	source.manifests[env.artifact.Digest] = env.manifestRaw
	maps.Copy(source.blobs, env.blobs)
	// Build a referrer manifest (e.g. SBOM/signature) without a tag.
	referrerRaw := env.manifestRaw
	referrerDigest := digest.FromBytes(referrerRaw).String()
	source.manifests[referrerDigest] = referrerRaw
	source.referrers[env.artifact.Digest] = []distribution.Descriptor{{
		MediaType: "application/vnd.oci.image.manifest.v1+json",
		Digest:    digest.Digest(referrerDigest),
		Size:      int64(len(referrerRaw)),
	}}

	rule := env.createRule(enums.ReplicationTriggerModeManual, &sourceEndpoint.ID, destEndpoint.ID)
	run := &models.ReplicationRun{ID: ulid.NewString(), RuleID: rule.ID, Trigger: enums.ReplicationTriggerModeManual, Status: enums.ReplicationRunStatusDoing}
	require.NoError(t, replicationrepo.NewReplication().CreateRun(ctx, run))
	task := &models.ReplicationTask{ID: ulid.NewString(), RunID: run.ID, Action: enums.ReplicationActionPush, Repository: env.repo.Name, Digest: env.artifact.Digest, Tag: env.tag.Name, Status: enums.TaskCommonStatusPending}
	require.NoError(t, replicationrepo.NewReplication().CreateTask(ctx, task))
	require.NoError(t, env.svc.ExecuteTask(ctx, string(task.ID)))

	gotTask, err := replicationrepo.NewReplication().GetTask(ctx, string(task.ID))
	require.NoError(t, err)
	msg := ""
	if gotTask.Message != nil {
		msg = *gotTask.Message
	}
	require.Equal(t, enums.TaskCommonStatusSuccess, gotTask.Status, msg)
	require.Contains(t, dest.manifests, env.artifact.Digest)
	require.Contains(t, dest.manifests, referrerDigest)
	require.Contains(t, dest.tags, env.tag.Name)
	require.Equal(t, "sigma.local", dest.putHeaders.Get(consts.HeaderReplicationOrigin))
}

func TestRuleListGetUpdateDelete(t *testing.T) {
	require.NotNil(t, NewService(service{}))
	env := newTestEnv(t)
	ctx := t.Context()
	env.endpointConfig()
	r1, err := env.svc.CreateRule(ctx, api.PostReplicationRuleRequest{
		Name: "alpha", NamespaceID: string(env.ns.ID), DestEndpointID: string(env.endpoint.ID), TriggerMode: enums.ReplicationTriggerModeManual,
	})
	require.NoError(t, err)
	r2, err := env.svc.CreateRule(ctx, api.PostReplicationRuleRequest{
		Name: "beta", NamespaceID: string(env.ns.ID), DestEndpointID: string(env.endpoint.ID), TriggerMode: enums.ReplicationTriggerModeManual,
	})
	require.NoError(t, err)
	// Duplicate name is rejected.
	_, err = env.svc.CreateRule(ctx, api.PostReplicationRuleRequest{Name: "alpha", NamespaceID: string(env.ns.ID), DestEndpointID: string(env.endpoint.ID), TriggerMode: enums.ReplicationTriggerModeManual})
	require.Error(t, err)
	// Unknown namespace and endpoint are rejected.
	_, err = env.svc.CreateRule(ctx, api.PostReplicationRuleRequest{Name: "missing-ns", NamespaceID: string(ulid.NewString()), DestEndpointID: string(env.endpoint.ID), TriggerMode: enums.ReplicationTriggerModeManual})
	require.Error(t, err)
	_, err = env.svc.CreateRule(ctx, api.PostReplicationRuleRequest{Name: "missing-ep", NamespaceID: string(env.ns.ID), DestEndpointID: string(ulid.NewString()), TriggerMode: enums.ReplicationTriggerModeManual})
	require.Error(t, err)

	rules, total, err := env.svc.ListRules(ctx, new("alp"), api.Pagination{Page: new(1), Limit: new(10)}, api.Sortable{})
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Len(t, rules, 1)
	got, err := env.svc.GetRule(ctx, string(r1.ID))
	require.NoError(t, err)
	require.Equal(t, r1.Name, got.Name)
	_, err = env.svc.GetRule(ctx, string(ulid.NewString()))
	require.Error(t, err)

	otherEndpoint := &models.RegistryEndpoint{ID: ulid.NewString(), Name: "other", Endpoint: "https://other.example.com", TLSVerify: true, RetryCount: 1}
	require.NoError(t, repoendpoint.NewEndpoint().Create(ctx, otherEndpoint))
	// Rename to an existing rule name is rejected.
	err = env.svc.UpdateRule(ctx, string(r1.ID), api.PutReplicationRuleRequest{Name: new("beta")})
	require.Error(t, err)
	// Invalid source equal to destination is rejected.
	err = env.svc.UpdateRule(ctx, string(r1.ID), api.PutReplicationRuleRequest{SourceEndpointID: new(string(env.endpoint.ID))})
	require.Error(t, err)
	// Invalid trigger mode and filters are rejected.
	err = env.svc.UpdateRule(ctx, string(r1.ID), api.PutReplicationRuleRequest{TriggerMode: new(enums.ReplicationTriggerMode("bad"))})
	require.Error(t, err)
	err = env.svc.UpdateRule(ctx, string(r1.ID), api.PutReplicationRuleRequest{FilterTag: new("[")})
	require.Error(t, err)
	err = env.svc.UpdateRule(ctx, string(ulid.NewString()), api.PutReplicationRuleRequest{Name: new("x")})
	require.Error(t, err)

	require.NoError(t, env.svc.UpdateRule(ctx, string(r1.ID), api.PutReplicationRuleRequest{
		Name: new("alpha-renamed"), NamespaceID: new(string(env.ns.ID)),
		SourceEndpointID: new(string(otherEndpoint.ID)), DestEndpointID: new(string(env.endpoint.ID)),
		TriggerMode: new(enums.ReplicationTriggerModeScheduled), Cron: new("*/5 * * * *"),
		FilterRepo: new("^mirror/"), FilterTag: new("^v"), FilterLabels: new("k=v"),
		Override: new(false), Prune: new(true), Enabled: new(false),
	}))
	updated, err := env.svc.GetRule(ctx, string(r1.ID))
	require.NoError(t, err)
	require.Equal(t, "alpha-renamed", updated.Name)
	require.NotNil(t, updated.SourceEndpointID)
	require.Equal(t, otherEndpoint.ID, *updated.SourceEndpointID)
	require.Equal(t, enums.ReplicationTriggerModeScheduled, updated.TriggerMode)
	require.Equal(t, "*/5 * * * *", *updated.Cron)
	require.Equal(t, "^mirror/", *updated.FilterRepo)
	require.Equal(t, "^v", *updated.FilterTag)
	require.Equal(t, "k=v", *updated.FilterLabels)
	require.False(t, updated.Override)
	require.True(t, updated.Prune)
	require.False(t, updated.Enabled)

	// Switching back to the local source accepts event triggers.
	require.NoError(t, env.svc.UpdateRule(ctx, string(r1.ID), api.PutReplicationRuleRequest{
		SourceEndpointID: new(""), TriggerMode: new(enums.ReplicationTriggerModeEvent),
	}))
	updated, err = env.svc.GetRule(ctx, string(r1.ID))
	require.NoError(t, err)
	require.Nil(t, updated.SourceEndpointID)
	require.Equal(t, enums.ReplicationTriggerModeEvent, updated.TriggerMode)

	require.NoError(t, env.svc.DeleteRule(ctx, string(r2.ID)))
	_, err = env.svc.GetRule(ctx, string(r2.ID))
	require.Error(t, err)
	require.Error(t, env.svc.DeleteRule(ctx, string(r2.ID)))
}

func TestTriggerScheduledRemoteAndErrors(t *testing.T) {
	env := newTestEnv(t)
	ctx := t.Context()
	// Scheduled rule with no matching tags succeeds without tasks.
	rule, err := env.svc.CreateRule(ctx, api.PostReplicationRuleRequest{
		Name: "empty-scheduled", NamespaceID: string(env.ns.ID), DestEndpointID: string(env.endpoint.ID),
		TriggerMode: enums.ReplicationTriggerModeScheduled, Cron: new("* * * * *"), FilterRepo: new("^nomatch$"),
	})
	require.NoError(t, err)
	require.NoError(t, env.svc.TriggerScheduledRule(ctx, string(rule.ID)))
	runs, total, err := env.svc.ListRuns(ctx, new(string(rule.ID)), api.Pagination{Page: new(1), Limit: new(10)}, api.Sortable{})
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Equal(t, enums.ReplicationRunStatusSuccess, runs[0].Status)
	require.Error(t, env.svc.TriggerScheduledRule(ctx, string(ulid.NewString())))

	// Event rules cannot be triggered manually.
	eventRule := env.createRule(enums.ReplicationTriggerModeEvent, nil, env.endpoint.ID)
	_, err = env.svc.TriggerRule(ctx, string(eventRule.ID), "")
	require.Error(t, err)
	_, err = env.svc.TriggerRule(ctx, string(ulid.NewString()), "")
	require.Error(t, err)

	// Manual trigger records operator and rejects producer failures into failed tasks.
	env.producer.EXPECT().Produce(gomock.Any(), enums.DaemonReplicationTask, gomock.Any()).Return(errors.New("queue down"))
	manualRule, err := env.svc.CreateRule(ctx, api.PostReplicationRuleRequest{
		Name: "manual-producer-fail", NamespaceID: string(env.ns.ID), DestEndpointID: string(env.endpoint.ID),
		TriggerMode: enums.ReplicationTriggerModeManual,
	})
	require.NoError(t, err)
	operatorID := string(ulid.NewString())
	run, err := env.svc.TriggerRule(ctx, string(manualRule.ID), operatorID)
	require.NoError(t, err)
	require.NotNil(t, run.Operator)
	require.Equal(t, ulid.ID(operatorID), *run.Operator)
	tasks, _, err := env.svc.ListTasks(ctx, string(run.ID), api.Pagination{Page: new(1), Limit: new(10)}, api.Sortable{})
	require.NoError(t, err)
	require.Len(t, tasks, 1)
	require.Equal(t, enums.TaskCommonStatusFailed, tasks[0].Status)
	require.NotNil(t, tasks[0].Message)
	require.Contains(t, *tasks[0].Message, "enqueue task failed")

	// Remote sources cannot enumerate manually/scheduled yet.
	remoteEndpoint := &models.RegistryEndpoint{ID: ulid.NewString(), Name: "remote-src", Endpoint: "https://remote.example.com", TLSVerify: true, RetryCount: 1}
	require.NoError(t, repoendpoint.NewEndpoint().Create(ctx, remoteEndpoint))
	remoteRule, err := env.svc.CreateRule(ctx, api.PostReplicationRuleRequest{
		Name: "remote", NamespaceID: string(env.ns.ID), SourceEndpointID: new(string(remoteEndpoint.ID)),
		DestEndpointID: string(env.endpoint.ID), TriggerMode: enums.ReplicationTriggerModeManual,
	})
	require.NoError(t, err)
	_, err = env.svc.TriggerRule(ctx, string(remoteRule.ID), "")
	require.Error(t, err)
	remoteRuns, total, err := env.svc.ListRuns(ctx, new(string(remoteRule.ID)), api.Pagination{Page: new(1), Limit: new(10)}, api.Sortable{})
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	gotRemoteRun, err := env.svc.GetRun(ctx, string(remoteRuns[0].ID))
	require.NoError(t, err)
	require.Equal(t, enums.ReplicationRunStatusFailed, gotRemoteRun.Status)
	require.NotNil(t, gotRemoteRun.Message)
}

func TestRetryTaskAndMissingTask(t *testing.T) {
	env := newTestEnv(t)
	ctx := t.Context()
	rule := env.createRule(enums.ReplicationTriggerModeManual, nil, env.endpoint.ID)
	run := &models.ReplicationRun{ID: ulid.NewString(), RuleID: rule.ID, Trigger: enums.ReplicationTriggerModeManual, Status: enums.ReplicationRunStatusFailed}
	require.NoError(t, replicationrepo.NewReplication().CreateRun(ctx, run))
	task := &models.ReplicationTask{ID: ulid.NewString(), RunID: run.ID, Action: enums.ReplicationActionPush, Repository: env.repo.Name, Tag: env.tag.Name, Status: enums.TaskCommonStatusFailed, Message: new("failed")}
	require.NoError(t, replicationrepo.NewReplication().CreateTask(ctx, task))
	env.producer.EXPECT().Produce(gomock.Any(), enums.DaemonReplicationTask, api.DaemonReplicationTaskPayload{TaskID: string(task.ID)}).Return(nil)
	require.NoError(t, env.svc.RetryTask(ctx, string(task.ID)))
	got, err := env.svc.(*service).RepoReplication.GetTask(ctx, string(task.ID))
	require.NoError(t, err)
	require.Equal(t, enums.TaskCommonStatusPending, got.Status)
	require.Nil(t, got.Message)
	require.Error(t, env.svc.RetryTask(ctx, string(ulid.NewString())))
	_, err = env.svc.GetRun(ctx, string(ulid.NewString()))
	require.Error(t, err)
}

func TestHandleEventVariants(t *testing.T) {
	env := newTestEnv(t)
	ctx := t.Context()
	// No rules for the namespace is a no-op.
	require.NoError(t, env.svc.HandleEvent(ctx, api.DaemonReplicationEventPayload{Action: enums.ReplicationActionPush, RepositoryID: string(env.repo.ID), Tag: "latest"}))
	require.Error(t, env.svc.HandleEvent(ctx, api.DaemonReplicationEventPayload{RepositoryID: string(ulid.NewString())}))

	// Filters and delete events.
	rule, err := env.svc.CreateRule(ctx, api.PostReplicationRuleRequest{
		Name: "event-filtered", NamespaceID: string(env.ns.ID), DestEndpointID: string(env.endpoint.ID),
		TriggerMode: enums.ReplicationTriggerModeEvent, FilterRepo: new("^mirror/app$"), FilterTag: new("^latest$"),
	})
	require.NoError(t, err)
	// Non-matching repo/tag are ignored.
	require.NoError(t, env.svc.HandleEvent(ctx, api.DaemonReplicationEventPayload{Action: enums.ReplicationActionPush, RepositoryID: string(env.repo.ID), Tag: "other"}))
	// Different origin host triggers replication.
	env.producer.EXPECT().Produce(gomock.Any(), enums.DaemonReplicationTask, gomock.Any()).Return(nil)
	require.NoError(t, env.svc.HandleEvent(ctx, api.DaemonReplicationEventPayload{Action: enums.ReplicationActionDelete, RepositoryID: string(env.repo.ID), Tag: "latest", OriginHost: "other.example.com"}))
	runs, total, err := env.svc.ListRuns(ctx, new(string(rule.ID)), api.Pagination{Page: new(1), Limit: new(10)}, api.Sortable{})
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	tasks, _, err := env.svc.ListTasks(ctx, string(runs[0].ID), api.Pagination{Page: new(1), Limit: new(10)}, api.Sortable{})
	require.NoError(t, err)
	require.Len(t, tasks, 1)
	require.Equal(t, enums.ReplicationActionDelete, tasks[0].Action)
	require.Equal(t, env.artifact.Digest, tasks[0].Digest)

	// Producer failure marks the task failed.
	env.producer.EXPECT().Produce(gomock.Any(), enums.DaemonReplicationTask, gomock.Any()).Return(errors.New("queue down"))
	require.NoError(t, env.svc.HandleEvent(ctx, api.DaemonReplicationEventPayload{Action: enums.ReplicationActionPush, RepositoryID: string(env.repo.ID), Tag: "latest", Digest: env.artifact.Digest}))
	_, total, err = env.svc.ListRuns(ctx, new(string(rule.ID)), api.Pagination{Page: new(1), Limit: new(10)}, api.Sortable{})
	require.NoError(t, err)
	require.EqualValues(t, 2, total)
}

func TestExecuteTaskFailureAndStatusAggregation(t *testing.T) {
	env := newTestEnv(t)
	ctx := t.Context()
	registry, srv := newFakeRegistry(t)
	defer srv.Close()
	endpoint := &models.RegistryEndpoint{ID: ulid.NewString(), Name: "dest-local-2", Endpoint: srv.URL, TLSVerify: true, RetryCount: 1}
	require.NoError(t, repoendpoint.NewEndpoint().Create(ctx, endpoint))
	env.endpointConfig()
	rule := env.createRule(enums.ReplicationTriggerModeManual, nil, endpoint.ID)
	run := &models.ReplicationRun{ID: ulid.NewString(), RuleID: rule.ID, Trigger: enums.ReplicationTriggerModeManual, Status: enums.ReplicationRunStatusDoing}
	require.NoError(t, replicationrepo.NewReplication().CreateRun(ctx, run))

	// Override disabled fails when destination already has the tag with another digest.
	registry.tags[env.tag.Name] = true
	registry.manifests[env.tag.Name] = []byte("other")
	taskOverride := &models.ReplicationTask{ID: ulid.NewString(), RunID: run.ID, Action: enums.ReplicationActionPush, Repository: env.repo.Name, Digest: env.artifact.Digest, Tag: env.tag.Name, Status: enums.TaskCommonStatusPending}
	require.NoError(t, replicationrepo.NewReplication().CreateTask(ctx, taskOverride))
	rule.Override = false
	require.NoError(t, replicationrepo.NewReplication().UpdateRule(ctx, string(rule.ID), map[string]any{"override": false}))
	require.NoError(t, env.svc.ExecuteTask(ctx, string(taskOverride.ID)))
	gotTask, err := replicationrepo.NewReplication().GetTask(ctx, string(taskOverride.ID))
	require.NoError(t, err)
	require.Equal(t, enums.TaskCommonStatusFailed, gotTask.Status)
	require.Contains(t, *gotTask.Message, "exists with a different digest")
	gotRun, err := env.svc.GetRun(ctx, string(run.ID))
	require.NoError(t, err)
	require.Equal(t, enums.ReplicationRunStatusFailed, gotRun.Status)

	// Override enabled overwrites destination tag; partial failure aggregation.
	require.NoError(t, replicationrepo.NewReplication().UpdateRule(ctx, string(rule.ID), map[string]any{"override": true}))
	taskOK := &models.ReplicationTask{ID: ulid.NewString(), RunID: run.ID, Action: enums.ReplicationActionPush, Repository: env.repo.Name, Digest: env.artifact.Digest, Tag: env.tag.Name, Status: enums.TaskCommonStatusPending}
	require.NoError(t, replicationrepo.NewReplication().CreateTask(ctx, taskOK))
	require.NoError(t, env.svc.ExecuteTask(ctx, string(taskOK.ID)))
	gotTask, err = replicationrepo.NewReplication().GetTask(ctx, string(taskOK.ID))
	require.NoError(t, err)
	require.Equal(t, enums.TaskCommonStatusSuccess, gotTask.Status)
	gotRun, err = env.svc.GetRun(ctx, string(run.ID))
	require.NoError(t, err)
	require.Equal(t, enums.ReplicationRunStatusPartialFailed, gotRun.Status)

	// Executing an already successful task is a no-op.
	require.NoError(t, env.svc.ExecuteTask(ctx, string(taskOK.ID)))

	// Missing task/run errors.
	require.Error(t, env.svc.ExecuteTask(ctx, string(ulid.NewString())))
	missingRunTask := &models.ReplicationTask{ID: ulid.NewString(), RunID: ulid.NewString(), Action: enums.ReplicationActionPush, Repository: env.repo.Name, Tag: "v1", Status: enums.TaskCommonStatusPending}
	require.NoError(t, replicationrepo.NewReplication().CreateTask(ctx, missingRunTask))
	require.Error(t, env.svc.ExecuteTask(ctx, string(missingRunTask.ID)))

	// Unknown repository fails during manifest read.
	taskBadRepo := &models.ReplicationTask{ID: ulid.NewString(), RunID: run.ID, Action: enums.ReplicationActionPush, Repository: "missing/repo", Digest: env.artifact.Digest, Tag: "v2", Status: enums.TaskCommonStatusPending}
	require.NoError(t, replicationrepo.NewReplication().CreateTask(ctx, taskBadRepo))
	require.NoError(t, env.svc.ExecuteTask(ctx, string(taskBadRepo.ID)))
	gotTask, err = replicationrepo.NewReplication().GetTask(ctx, string(taskBadRepo.ID))
	require.NoError(t, err)
	require.Equal(t, enums.TaskCommonStatusFailed, gotTask.Status)

	// Pending sibling keeps run in Doing state.
	run2 := &models.ReplicationRun{ID: ulid.NewString(), RuleID: rule.ID, Trigger: enums.ReplicationTriggerModeManual, Status: enums.ReplicationRunStatusDoing}
	require.NoError(t, replicationrepo.NewReplication().CreateRun(ctx, run2))
	taskA := &models.ReplicationTask{ID: ulid.NewString(), RunID: run2.ID, Action: enums.ReplicationActionPush, Repository: env.repo.Name, Digest: env.artifact.Digest, Tag: env.tag.Name, Status: enums.TaskCommonStatusPending}
	taskB := &models.ReplicationTask{ID: ulid.NewString(), RunID: run2.ID, Action: enums.ReplicationActionPush, Repository: env.repo.Name, Digest: env.artifact.Digest, Tag: env.tag.Name, Status: enums.TaskCommonStatusPending}
	require.NoError(t, replicationrepo.NewReplication().CreateTask(ctx, taskA))
	require.NoError(t, replicationrepo.NewReplication().CreateTask(ctx, taskB))
	require.NoError(t, env.svc.ExecuteTask(ctx, string(taskA.ID)))
	gotRun, err = env.svc.GetRun(ctx, string(run2.ID))
	require.NoError(t, err)
	require.Equal(t, enums.ReplicationRunStatusDoing, gotRun.Status)
}
