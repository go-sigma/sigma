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

package config

import (
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/go-sigma/sigma/pkg/api/enums"
)

const (
	defaultRobotsTxt = "User-agent: *\nDisallow: /\n"

	defaultHTTPBodyLimitDefault  int64 = 10 << 20  // 10Mi
	defaultHTTPBodyLimitManifest int64 = 100 << 20 // 100Mi
	defaultHTTPBodyLimitBlob     int64 = 10 << 30  // 10Gi

	defaultHTTPTimeoutReadHeader = 30 * time.Second
	defaultHTTPTimeoutRead       = time.Hour
	defaultHTTPTimeoutWrite      = time.Hour
	defaultHTTPTimeoutIdle       = 2 * time.Minute

	defaultAuthRateLimitMaxFailures = 5
	defaultAuthRateLimitWindow      = 5 * time.Minute
	defaultAuthRateLimitDelay       = time.Second

	defaultProxyRetryCount        = 3
	defaultDatabaseConnectTimeout = 10 * time.Second

	defaultUploadMaxSize    int64 = 10 << 30 // 10Gi
	defaultUploadSessionTTL       = 24 * time.Hour
)

var configuration = &Configuration{}

var configOnce sync.Once

// GetConfig returns the singleton configuration after applying defaults.
func GetConfig() *Configuration {
	configOnce.Do(func() {
		configuration.WithDefaults()
	})
	return configuration
}

// Configuration is the root configuration object; it aggregates every YAML section and is exposed as a singleton by GetConfig.
type Configuration struct {
	Log         ConfigurationLog         `yaml:"log"`
	Database    ConfigurationDatabase    `yaml:"database" mapstructure:"DATABASE"`
	Redis       ConfigurationRedis       `yaml:"redis"`
	Cache       ConfigurationCache       `yaml:"cache"`
	WorkQueue   ConfigurationWorkQueue   `yaml:"workqueue"`
	Locker      ConfigurationLocker      `yaml:"locker"`
	Namespace   ConfigurationNamespace   `yaml:"namespace"`
	HTTP        ConfigurationHTTP        `yaml:"http"`
	Storage     ConfigurationStorage     `yaml:"storage"`
	Proxy       ConfigurationProxy       `yaml:"proxy"`
	Replication ConfigurationReplication `yaml:"replication"`
	Upload      ConfigurationUpload      `yaml:"upload"`
	Daemon      ConfigurationDaemon      `yaml:"daemon"`
	Auth        ConfigurationAuth        `yaml:"auth"`
	Scm         ConfigurationScm         `yaml:"scm"`
	Audit       ConfigurationAudit       `yaml:"audit"`
	Trace       ConfigurationTrace       `yaml:"trace"`
	Analytics   ConfigurationAnalytics   `yaml:"analytics"`
}

// WithDefaults applies defaults to all top-level configuration sections.
func (c *Configuration) WithDefaults() {
	c.HTTP.WithDefaults()
	c.Auth.Jwt.WithDefaults()
	c.Auth.RateLimit.WithDefaults()
	c.Namespace.WithDefaults()
	c.Daemon.WithDefaults()
	c.Audit.Cleanup.WithDefaults()
	c.WorkQueue.Inmemory.WithDefaults()
	c.Cache.WithDefaults()
	c.Locker.WithDefaults()
	c.Database.WithDefaults()
	c.Scm.WithDefaults()
	c.Proxy.WithDefaults()
	c.Upload.WithDefaults()
}

// ConfigurationAudit configures HTTP audit recording.
type ConfigurationAudit struct {
	Enabled       *bool                     `yaml:"enabled"`
	RecordListGet bool                      `yaml:"recordListGet"`
	Cleanup       ConfigurationAuditCleanup `yaml:"cleanup"`
}

// ConfigurationAuditCleanup configures audit retention cleanup.
type ConfigurationAuditCleanup struct {
	SoftDeleteAfterMonths int           `yaml:"softDeleteAfterMonths"`
	HardDeleteAfterMonths int           `yaml:"hardDeleteAfterMonths"`
	Interval              time.Duration `yaml:"interval"`
	BatchSize             int           `yaml:"batchSize"`
}

// WithDefaults applies default values for audit cleanup.
func (c *ConfigurationAuditCleanup) WithDefaults() {
	if c.SoftDeleteAfterMonths == 0 {
		c.SoftDeleteAfterMonths = 3
	}
	if c.HardDeleteAfterMonths == 0 {
		c.HardDeleteAfterMonths = 6
	}
	if c.Interval == 0 {
		c.Interval = 7 * 24 * time.Hour
	}
	if c.BatchSize == 0 {
		c.BatchSize = 1000
	}
}

// IsEnabled reports whether HTTP audit recording is enabled.
func (c ConfigurationAudit) IsEnabled() bool {
	if c.Enabled == nil {
		return true
	}
	return *c.Enabled
}

// ConfigurationAnalytics configures backend analytics aggregation.
type ConfigurationAnalytics struct {
	Enabled        bool   `yaml:"enabled"`
	Backend        string `yaml:"backend"`
	CounterBackend string `yaml:"counterBackend"`
	RetentionDays  int    `yaml:"retentionDays"`
	FlushInterval  string `yaml:"flushInterval"`
	ReconcileCron  string `yaml:"reconcileCron"`
}

// ConfigurationTrace configures OpenTelemetry tracing.
type ConfigurationTrace struct {
	Enabled     bool    `yaml:"enabled"`
	Endpoint    string  `yaml:"endpoint"`
	Protocol    string  `yaml:"protocol"`
	Insecure    bool    `yaml:"insecure"`
	SampleRatio float64 `yaml:"sampleRatio"`
	ServiceName string  `yaml:"serviceName"`
}

type ConfigurationBuilderK8s struct {
	Kubeconfig string `yaml:"kubeconfig"`
	Namespace  string `yaml:"namespace"`
}

type ConfigurationBuilderDocker struct {
}

// ConfigurationLog sets the application log level and the separate level used for the registry proxy.
type ConfigurationLog struct {
	Level      enums.LogLevel `yaml:"level"`
	ProxyLevel enums.LogLevel `yaml:"proxyLevel"`
}

// ConfigurationDatabaseSqlite3 configures the embedded SQLite3 backend by its database file path.
type ConfigurationDatabaseSqlite3 struct {
	Path string `yaml:"path"`
}

// ConfigurationDatabaseTurso configures the Turso/libSQL backend via its DSN.
type ConfigurationDatabaseTurso struct {
	DSN string `yaml:"dsn"`
}

// ConfigurationDatabaseMysql configures connection parameters for the MySQL backend.
type ConfigurationDatabaseMysql struct {
	Host     string `yaml:"host"`
	Port     int    `yaml:"port"`
	Username string `yaml:"username"`
	Password string `yaml:"password"`
	Database string `yaml:"database"`
}

// ConfigurationDatabasePostgresql configures connection parameters for the PostgreSQL backend, including the SSL mode.
type ConfigurationDatabasePostgresql struct {
	Host     string `yaml:"host"`
	Port     int    `yaml:"port"`
	Username string `yaml:"username"`
	Password string `yaml:"password"`
	Database string `yaml:"database"`
	SslMode  string `yaml:"sslMode"`
}

// ConfigurationDatabase selects the database backend and configures the shared connection pool and per-backend settings.
type ConfigurationDatabase struct {
	Type            enums.Database                  `yaml:"type" mapstructure:"TYPE"`
	ConnectTimeout  time.Duration                   `yaml:"connectTimeout"`
	MaxOpenConns    int                             `yaml:"maxOpenConns"`
	MaxIdleConns    int                             `yaml:"maxIdleConns"`
	ConnMaxLifetime time.Duration                   `yaml:"connMaxLifetime"`
	ConnMaxIdleTime time.Duration                   `yaml:"connMaxIdleTime"`
	Sqlite3         ConfigurationDatabaseSqlite3    `yaml:"sqlite3"`
	Turso           ConfigurationDatabaseTurso      `yaml:"turso"`
	Mysql           ConfigurationDatabaseMysql      `yaml:"mysql"`
	Postgresql      ConfigurationDatabasePostgresql `yaml:"postgresql"`
}

// ConnectTimeoutOrDefault returns the configured connect timeout, falling
// back to 10s when unset.
func (c ConfigurationDatabase) ConnectTimeoutOrDefault() time.Duration {
	if c.ConnectTimeout <= 0 {
		return defaultDatabaseConnectTimeout
	}
	return c.ConnectTimeout
}

// WithDefaults applies default values for database connection pool.
func (c *ConfigurationDatabase) WithDefaults() {
	if c.ConnectTimeout <= 0 {
		c.ConnectTimeout = defaultDatabaseConnectTimeout
	}
	if c.MaxOpenConns == 0 {
		c.MaxOpenConns = 50
	}
	if c.MaxIdleConns == 0 {
		c.MaxIdleConns = 10
	}
	if c.ConnMaxLifetime == 0 {
		c.ConnMaxLifetime = time.Hour
	}
	if c.ConnMaxIdleTime == 0 {
		c.ConnMaxIdleTime = 10 * time.Minute
	}
}

// ConfigurationRedis configures the shared Redis client used by the cache, locker and work queue.
//
// 启用条件：URL 或 Addrs 任一非空，即视为启用 Redis；两者皆空则视为未启用。
type ConfigurationRedis struct {
	URL          string   `yaml:"url"`          // URL 形式的连接字符串；非空时优先使用，覆盖以下字段
	Addrs        []string `yaml:"addrs"`        // Redis 节点地址列表（host:port）。单节点写一个；集群写多个；哨兵写所有 Sentinel 地址
	Username     string   `yaml:"username"`     // Redis 6+ ACL 用户名
	Password     string   `yaml:"password"`     // 密码
	DB           int      `yaml:"db"`           // 单节点模式下使用的数据库编号
	MasterName   string   `yaml:"masterName"`   // 哨兵模式下的 master 名；非空时 Addrs 视为 Sentinel 列表，走 failover 客户端
	PoolSize     int      `yaml:"poolSize"`     // 连接池大小；0 表示使用 go-redis 默认值（每 CPU 10 个）
	MinIdleConns int      `yaml:"minIdleConns"` // 最小空闲连接数
	MaxRetries   int      `yaml:"maxRetries"`   // 命令重试次数
}

// Enabled reports whether Redis is configured. Returns true when either URL
// or Addrs is non-empty (or MasterName is set for sentinel mode).
func (r ConfigurationRedis) Enabled() bool {
	return r.URL != "" || len(r.Addrs) > 0 || r.MasterName != ""
}

// ConfigurationCacheRedis holds the TTL applied when the Redis cache backend is selected.
type ConfigurationCacheRedis struct {
	Ttl time.Duration `yaml:"ttl"`
}

// ConfigurationCachePrewarm configures metadata cache prewarming.
type ConfigurationCachePrewarm struct {
	Enabled *bool         `yaml:"enabled"`
	Limit   int           `yaml:"limit"`
	Timeout time.Duration `yaml:"timeout"`
}

// IsEnabled reports whether metadata cache prewarming is enabled.
func (c ConfigurationCachePrewarm) IsEnabled() bool {
	return c.Enabled == nil || *c.Enabled
}

// ConfigurationCacheInmemory configures the in-memory cache backend, where size is the maximum number of cached entries.
type ConfigurationCacheInmemory struct {
	Size int `yaml:"size"`
}

// ConfigurationCache selects the cache backend (redis or inmemory) and configures the key prefix, TTLs and prewarming.
type ConfigurationCache struct {
	Type        enums.CacherType           `yaml:"type"`
	Prefix      string                     `yaml:"prefix"`
	TTL         time.Duration              `yaml:"ttl"`
	NegativeTTL time.Duration              `yaml:"negativeTtl"`
	Redis       ConfigurationCacheRedis    `yaml:"redis"`
	Inmemory    ConfigurationCacheInmemory `yaml:"inmemory"`
	Prewarm     ConfigurationCachePrewarm  `yaml:"prewarm"`
}

// WithDefaults applies default values for cache.
func (c *ConfigurationCache) WithDefaults() {
	if c.Inmemory.Size == 0 {
		c.Inmemory.Size = 10240
	}
	if strings.TrimSpace(c.Prefix) == "" {
		c.Prefix = "sigma-cache"
	}
	if c.TTL == 0 {
		c.TTL = 72 * time.Hour
	}
	if c.NegativeTTL == 0 {
		c.NegativeTTL = 5 * time.Minute
	}
	if c.Redis.Ttl == 0 {
		c.Redis.Ttl = c.TTL
	}
	if c.Prewarm.Limit == 0 {
		c.Prewarm.Limit = 1000
	}
	if c.Prewarm.Timeout == 0 {
		c.Prewarm.Timeout = 10 * time.Second
	}
}

type ConfigurationWorkQueueRedis struct {
	Concurrency int `yaml:"concurrency"`
	MaxBacklog  int `yaml:"maxBacklog"`
}

type ConfigurationWorkQueueDatabase struct {
}

type ConfigurationWorkQueueKafka struct {
}

type ConfigurationWorkQueueInmemmory struct {
	Concurrency int `yaml:"concurrency"`
	MaxBacklog  int `yaml:"maxBacklog"`
}

// WithDefaults applies default values for inmemory workqueue.
func (c *ConfigurationWorkQueueInmemmory) WithDefaults() {
	if c.Concurrency == 0 {
		c.Concurrency = 1024
	}
	if c.MaxBacklog == 0 {
		c.MaxBacklog = 1000
	}
}

// ConfigurationWorkQueue selects the work queue backend (redis, database or inmemory) and its per-backend settings.
type ConfigurationWorkQueue struct {
	Type     enums.WorkQueueType             `yaml:"type"`
	Redis    ConfigurationWorkQueueRedis     `yaml:"redis"`
	Database ConfigurationWorkQueueDatabase  `yaml:"database"`
	Kafka    ConfigurationWorkQueueKafka     `yaml:"kafka"`
	Inmemory ConfigurationWorkQueueInmemmory `yaml:"inmemory"`
}

// ConfigurationLockerRedis is the option-less configuration for the Redis locker backend.
type ConfigurationLockerRedis struct{}

// ConfigurationLocker selects the distributed locker backend (redis or inmemory) and the shared key prefix.
type ConfigurationLocker struct {
	Type   enums.LockerType         `yaml:"type"`
	Redis  ConfigurationLockerRedis `yaml:"redis"`
	Prefix string                   `yaml:"prefix"`
}

// WithDefaults applies default values for locker.
func (c *ConfigurationLocker) WithDefaults() {
	if strings.TrimSpace(c.Prefix) == "" {
		c.Prefix = "sigma-locker"
	}
}

// ConfigurationNamespaceInit declares a namespace created at startup. Users can
// declare any number of namespaces, each with its own visibility.
type ConfigurationNamespaceInit struct {
	Name       string           `yaml:"name"`
	Visibility enums.Visibility `yaml:"visibility"`
}

// ConfigurationNamespace controls the default namespace visibility and the namespaces created at startup.
type ConfigurationNamespace struct {
	Visibility enums.Visibility             `yaml:"visibility"`
	Initialize []ConfigurationNamespaceInit `yaml:"initialize"`
}

// WithDefaults applies default values for namespace.
func (c *ConfigurationNamespace) WithDefaults() {
	if c.Visibility.String() == "" {
		c.Visibility = enums.VisibilityPrivate
	}
	for i := range c.Initialize {
		if c.Initialize[i].Visibility.String() == "" {
			c.Initialize[i].Visibility = c.Visibility
		}
	}
}

// ConfigurationHttpTLS enables TLS termination for the HTTP server and points at the certificate and private key files.
type ConfigurationHttpTLS struct {
	Enabled     bool   `yaml:"enabled"`
	Certificate string `yaml:"certificate"`
	Key         string `yaml:"key"`
}

// ConfigurationHTTPBodyLimit configures request body size limits in bytes.
type ConfigurationHTTPBodyLimit struct {
	Enabled  *bool  `yaml:"enabled"`
	Default  *int64 `yaml:"default"`
	Manifest *int64 `yaml:"manifest"`
	Blob     *int64 `yaml:"blob"`
}

// IsEnabled reports whether request body size limiting is enabled.
func (c ConfigurationHTTPBodyLimit) IsEnabled() bool {
	return c.Enabled == nil || *c.Enabled
}

// DefaultLimit returns the default request body size limit in bytes.
func (c ConfigurationHTTPBodyLimit) DefaultLimit() int64 {
	return valueOrZero(c.Default)
}

// ManifestLimit returns the distribution manifest request body size limit in bytes.
func (c ConfigurationHTTPBodyLimit) ManifestLimit() int64 {
	return valueOrZero(c.Manifest)
}

// BlobLimit returns the distribution blob upload request body size limit in bytes.
func (c ConfigurationHTTPBodyLimit) BlobLimit() int64 {
	return valueOrZero(c.Blob)
}

// WithDefaults applies default values for HTTP body size limits.
func (c *ConfigurationHTTPBodyLimit) WithDefaults() {
	if c.Default == nil {
		limit := defaultHTTPBodyLimitDefault
		c.Default = &limit
	}
	if c.Manifest == nil {
		limit := defaultHTTPBodyLimitManifest
		c.Manifest = &limit
	}
	if c.Blob == nil {
		limit := defaultHTTPBodyLimitBlob
		c.Blob = &limit
	}
}

// ConfigurationHTTPTimeout configures HTTP server timeouts.
type ConfigurationHTTPTimeout struct {
	ReadHeader *time.Duration `yaml:"readHeader"`
	Read       *time.Duration `yaml:"read"`
	Write      *time.Duration `yaml:"write"`
	Idle       *time.Duration `yaml:"idle"`
}

// ReadHeaderTimeout returns the maximum duration for reading request headers.
func (c ConfigurationHTTPTimeout) ReadHeaderTimeout() time.Duration {
	return durationOrZero(c.ReadHeader)
}

// ReadTimeout returns the maximum duration for reading the full request.
func (c ConfigurationHTTPTimeout) ReadTimeout() time.Duration {
	return durationOrZero(c.Read)
}

// WriteTimeout returns the maximum duration before timing out response writes.
func (c ConfigurationHTTPTimeout) WriteTimeout() time.Duration {
	return durationOrZero(c.Write)
}

// IdleTimeout returns the maximum duration to wait for the next request.
func (c ConfigurationHTTPTimeout) IdleTimeout() time.Duration {
	return durationOrZero(c.Idle)
}

// WithDefaults applies default values for HTTP server timeouts.
func (c *ConfigurationHTTPTimeout) WithDefaults() {
	if c.ReadHeader == nil {
		timeout := defaultHTTPTimeoutReadHeader
		c.ReadHeader = &timeout
	}
	if c.Read == nil {
		timeout := defaultHTTPTimeoutRead
		c.Read = &timeout
	}
	if c.Write == nil {
		timeout := defaultHTTPTimeoutWrite
		c.Write = &timeout
	}
	if c.Idle == nil {
		timeout := defaultHTTPTimeoutIdle
		c.Idle = &timeout
	}
}

// ConfigurationHTTPStatic configures serving the built web UI from the HTTP
// server itself, which removes the need for a separate nginx front end.
type ConfigurationHTTPStatic struct {
	Enabled      *bool  `yaml:"enabled"`
	Dir          string `yaml:"dir"`
	Spa          *bool  `yaml:"spa"`
	CacheControl string `yaml:"cacheControl"`
	// ImmutablePrefixes lists the URL prefixes that hold content-addressed files,
	// such as Vite's /assets output, which can be cached forever because their
	// name changes whenever their content does.
	ImmutablePrefixes     []string `yaml:"immutablePrefixes"`
	ImmutableCacheControl string   `yaml:"immutableCacheControl"`
}

// IsEnabled reports whether the HTTP server serves the web UI. Static file
// serving stays off unless it is enabled explicitly.
func (c ConfigurationHTTPStatic) IsEnabled() bool {
	return c.Enabled != nil && *c.Enabled
}

// SpaEnabled reports whether an unknown route without a file extension falls
// back to index.html, as a single-page application needs.
func (c ConfigurationHTTPStatic) SpaEnabled() bool {
	return c.Spa == nil || *c.Spa
}

// CacheControlFor returns the Cache-Control header value for a file below the
// web root, given its root-relative path (for example /assets/app-123.js).
func (c ConfigurationHTTPStatic) CacheControlFor(webPath string) string {
	for _, prefix := range c.ImmutablePrefixes {
		if prefix != "" && strings.HasPrefix(webPath, prefix) {
			return c.ImmutableCacheControl
		}
	}
	return c.CacheControl
}

// WithDefaults applies default values for static file serving.
func (c *ConfigurationHTTPStatic) WithDefaults() {
	if c.Dir == "" {
		c.Dir = "/app"
	}
	if c.CacheControl == "" {
		c.CacheControl = "no-cache"
	}
	if len(c.ImmutablePrefixes) == 0 {
		c.ImmutablePrefixes = []string{"/assets/"}
	}
	if c.ImmutableCacheControl == "" {
		c.ImmutableCacheControl = "public, max-age=31536000, immutable"
	}
}

// ConfigurationHTTPRobots configures the /robots.txt response. It is enabled
// by default and disallows all crawlers unless custom content is configured.
type ConfigurationHTTPRobots struct {
	Enabled *bool  `yaml:"enabled"`
	Content string `yaml:"content"`
}

// IsEnabled reports whether /robots.txt should be served. It defaults to true.
func (c ConfigurationHTTPRobots) IsEnabled() bool {
	return c.Enabled == nil || *c.Enabled
}

// Body returns the robots.txt content, ensuring it ends with a newline.
func (c ConfigurationHTTPRobots) Body() string {
	content := c.Content
	if strings.TrimSpace(content) == "" {
		content = defaultRobotsTxt
	}
	if !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	return content
}

// WithDefaults applies default values for robots.txt handling.
func (c *ConfigurationHTTPRobots) WithDefaults() {
	if strings.TrimSpace(c.Content) == "" {
		c.Content = defaultRobotsTxt
	}
}

// ConfigurationHTTP configures the HTTP server endpoints, TLS, request body-size limits and timeouts.
type ConfigurationHTTP struct {
	Endpoint                     string                     `yaml:"endpoint"`
	InternalEndpoint             string                     `yaml:"internalEndpoint"`
	InternalDistributionEndpoint string                     `yaml:"internalDistributionEndpoint"`
	TLS                          ConfigurationHttpTLS       `yaml:"tls"`
	BodyLimit                    ConfigurationHTTPBodyLimit `yaml:"bodyLimit"`
	Timeout                      ConfigurationHTTPTimeout   `yaml:"timeout"`
	Static                       ConfigurationHTTPStatic    `yaml:"static"`
	Robots                       ConfigurationHTTPRobots    `yaml:"robots"`
}

// WithDefaults applies default values for HTTP.
func (c *ConfigurationHTTP) WithDefaults() {
	if c.Endpoint == "" {
		c.Endpoint = "http://127.0.0.1:3000"
	}
	if c.InternalEndpoint == "" {
		c.InternalEndpoint = "http://127.0.0.1:3000"
	}
	c.BodyLimit.WithDefaults()
	c.Timeout.WithDefaults()
	c.Static.WithDefaults()
	c.Robots.WithDefaults()
}

// BuilderEndpoint returns the endpoint the builder container must use to push the image and call
// the sigma API. The distribution endpoint wins when it is configured, because the builder talks to
// the registry there, and it falls back to the internal endpoint otherwise.
func (c ConfigurationHTTP) BuilderEndpoint() string {
	if c.InternalDistributionEndpoint != "" {
		return c.InternalDistributionEndpoint
	}
	return c.InternalEndpoint
}

func valueOrZero(v *int64) int64 {
	if v == nil {
		return 0
	}
	return *v
}

func durationOrZero(v *time.Duration) time.Duration {
	if v == nil {
		return 0
	}
	return *v
}

// ConfigurationStorageFilesystem configures the local filesystem storage backend by its root path.
type ConfigurationStorageFilesystem struct {
	Path string `yaml:"path"`
}

// ConfigurationStorageS3 configures the S3-compatible object storage backend, including credentials, endpoint and path-style access.
type ConfigurationStorageS3 struct {
	Ak                      string `yaml:"ak"`
	Sk                      string `yaml:"sk"`
	Endpoint                string `yaml:"endpoint"`
	Region                  string `yaml:"region"`
	Bucket                  string `yaml:"bucket"`
	ForcePathStyle          bool   `yaml:"forcePathStyle"`
	OperateObjectWithoutMD5 bool   `yaml:"operateObjectWithoutMD5"`
	ChecksumValidation      string `yaml:"checksumValidation"`
}

// ConfigurationStorageCos configures the Tencent Cloud COS storage backend.
type ConfigurationStorageCos struct {
	Ak             string `yaml:"ak"`
	Sk             string `yaml:"sk"`
	Endpoint       string `yaml:"endpoint"`
	ForcePathStyle bool   `yaml:"forcePathStyle"`
}

// ConfigurationStorageQiniu configures the Qiniu object storage backend.
type ConfigurationStorageQiniu struct {
	Ak       string `yaml:"ak"`
	Sk       string `yaml:"sk"`
	Bucket   string `yaml:"bucket"`
	Region   string `yaml:"region"`
	UseHTTPS bool   `yaml:"useHttps"`
}

// ConfigurationStorageOss configures the Alibaba Cloud OSS storage backend.
type ConfigurationStorageOss struct {
	Ak             string `yaml:"ak"`
	Sk             string `yaml:"sk"`
	Bucket         string `yaml:"bucket"`
	Endpoint       string `yaml:"endpoint"`
	ForcePathStyle bool   `yaml:"forcePathStyle"`
}

// ConfigurationStorage selects the blob storage backend (filesystem, s3, cos, oss or qiniu) and shared options such as redirects.
type ConfigurationStorage struct {
	RootDirectory string `yaml:"rootDirectory"`
	Redirect      bool   `yaml:"redirect"`
	// Capacity is the total storage this sigma instance may use, in bytes. It is only used to
	// render the storage usage ratio of the home dashboard for administrators; 0 means unlimited.
	Capacity   ByteSize                       `yaml:"capacity"`
	Type       enums.StorageType              `yaml:"type"`
	Filesystem ConfigurationStorageFilesystem `yaml:"filesystem"`
	S3         ConfigurationStorageS3         `yaml:"s3"`
	Cos        ConfigurationStorageCos        `yaml:"cos"`
	Oss        ConfigurationStorageOss        `yaml:"oss"`
}

// ConfigurationProxy configures the upstream registry proxy used to pull and cache images from a remote registry.
type ConfigurationProxy struct {
	Enabled    bool   `yaml:"enabled"`
	Endpoint   string `yaml:"endpoint"`
	RetryCount int    `yaml:"retryCount"`
	TlsVerify  bool   `yaml:"tlsVerify"`
	Username   string `yaml:"username"`
	Password   string `yaml:"password"`
	Token      string `yaml:"token"`
}

// WithDefaults applies default values for the upstream registry proxy.
func (c *ConfigurationProxy) WithDefaults() {
	if c.RetryCount == 0 {
		c.RetryCount = defaultProxyRetryCount
	}
}

// ConfigurationReplication configures replication peer trust.
type ConfigurationReplication struct {
	// OriginSecret is the shared HMAC secret used to sign and verify replication origin headers.
	// When empty, replication origin headers are ignored.
	OriginSecret string `yaml:"originSecret"`
}

// ConfigurationUpload configures blob upload session limits.
type ConfigurationUpload struct {
	// MaxSize is the maximum total size of one blob upload session. 0 means unlimited.
	MaxSize ByteSize `yaml:"maxSize"`
	// SessionTTL is how long an inactive upload session is kept before it is rejected and cleaned up.
	SessionTTL time.Duration `yaml:"sessionTTL"`
}

// WithDefaults applies default upload session limits.
func (c *ConfigurationUpload) WithDefaults() {
	if c.MaxSize == 0 {
		c.MaxSize = ByteSize(defaultUploadMaxSize)
	}
	if c.SessionTTL == 0 {
		c.SessionTTL = defaultUploadSessionTTL
	}
}

// ConfigurationDaemonGc configures the garbage collection daemon, including retention, schedule, batch sizes and lock behaviour.
type ConfigurationDaemonGc struct {
	Retention       time.Duration                `yaml:"retention"`
	Cron            string                       `yaml:"cron"`
	BatchSize       int                          `yaml:"batchSize"`
	WorkerCount     int                          `yaml:"workerCount"`
	RecordBatchSize int                          `yaml:"recordBatchSize"`
	LockExpire      time.Duration                `yaml:"lockExpire"`
	LockWaitTimeout time.Duration                `yaml:"lockWaitTimeout"`
	Cleanup         ConfigurationDaemonGcCleanup `yaml:"cleanup"`
}

// ConfigurationDaemonGcCleanup configures cleanup of terminal GC storage deletion tasks.
type ConfigurationDaemonGcCleanup struct {
	Interval  time.Duration `yaml:"interval"`
	Retention time.Duration `yaml:"retention"`
	BatchSize int           `yaml:"batchSize"`
}

// WithDefaults applies default values for GC storage deletion task cleanup.
func (c *ConfigurationDaemonGcCleanup) WithDefaults() {
	if c.Interval == 0 {
		c.Interval = 6 * time.Hour
	}
	if c.Retention == 0 {
		c.Retention = 7 * 24 * time.Hour
	}
	if c.BatchSize == 0 {
		c.BatchSize = 1000
	}
}

// WithDefaults applies default values for GC daemon.
func (c *ConfigurationDaemonGc) WithDefaults() {
	if c.BatchSize == 0 {
		c.BatchSize = 100
	}
	if c.WorkerCount == 0 {
		c.WorkerCount = 2
	}
	if c.RecordBatchSize == 0 {
		c.RecordBatchSize = 100
	}
	if c.LockExpire == 0 {
		c.LockExpire = 30 * time.Second
	}
	if c.LockWaitTimeout == 0 {
		c.LockWaitTimeout = 5 * time.Second
	}
	c.Cleanup.WithDefaults()
}

// ConfigurationDaemonDocker configures the docker builder backend, pointing at the daemon socket and container network.
type ConfigurationDaemonDocker struct {
	Sock    *string `yaml:"sock"`
	Network string  `yaml:"network"`
}

// ConfigurationDaemonKubernetes configures the kubernetes builder backend by kubeconfig and target namespace.
type ConfigurationDaemonKubernetes struct {
	Kubeconfig *string `yaml:"kubeconfig"`
	Namespace  string  `yaml:"namespace"`
}

// WithDefaults applies default values for kubernetes daemon config.
func (c *ConfigurationDaemonKubernetes) WithDefaults() {
	if c.Namespace == "" {
		c.Namespace = "default"
	}
}

// ConfigurationDaemonPodman configures the podman builder backend by its service URI.
type ConfigurationDaemonPodman struct {
	URI string `yaml:"uri"`
}

// WithDefaults applies default values for podman daemon.
func (c *ConfigurationDaemonPodman) WithDefaults() {
	if c.URI == "" {
		c.URI = "unix:///run/podman/podman.sock"
	}
}

// ConfigurationDaemonBuilder selects the image builder backend (docker, kubernetes or podman) and holds its shared options.
type ConfigurationDaemonBuilder struct {
	Enabled    bool                          `yaml:"enabled"`
	Type       enums.BuilderType             `yaml:"type"`
	Image      string                        `yaml:"image"`
	TlsVerify  *bool                         `yaml:"tlsVerify"`
	Docker     ConfigurationDaemonDocker     `yaml:"docker"`
	Kubernetes ConfigurationDaemonKubernetes `yaml:"kubernetes"`
	Podman     ConfigurationDaemonPodman     `yaml:"podman"`
	ExtraHosts []string                      `yaml:"extra_hosts"` // 构建容器的额外 hosts，格式: "hostname:ip"
}

// TLSVerifyEnabled reports whether builder cache API TLS certificates should be verified.
func (c ConfigurationDaemonBuilder) TLSVerifyEnabled() bool {
	return c.TlsVerify == nil || *c.TlsVerify
}

// ConfigurationDaemonVulnerabilityGrype configures grype vulnerability scanning.
type ConfigurationDaemonVulnerabilityGrype struct {
	DBCacheDir string `yaml:"dbCacheDir"`
}

// ConfigurationDaemonVulnerability configures vulnerability scanning.
type ConfigurationDaemonVulnerability struct {
	StaleTimeout time.Duration                         `yaml:"staleTimeout"`
	Grype        ConfigurationDaemonVulnerabilityGrype `yaml:"grype"`
}

// WithDefaults applies default values for vulnerability scanning.
func (c *ConfigurationDaemonVulnerability) WithDefaults() {
	if c.StaleTimeout <= 0 {
		c.StaleTimeout = 6 * time.Hour
	}
}

// ConfigurationDaemonSizeReconcile configures size reconciliation for namespaces and repositories.
type ConfigurationDaemonSizeReconcile struct {
	Interval        time.Duration `yaml:"interval"`
	BatchSize       int           `yaml:"batchSize"`
	LockExpire      time.Duration `yaml:"lockExpire"`
	LockWaitTimeout time.Duration `yaml:"lockWaitTimeout"`
}

// WithDefaults applies default values for size reconcile daemon.
func (c *ConfigurationDaemonSizeReconcile) WithDefaults() {
	if c.Interval == 0 {
		c.Interval = 6 * time.Hour
	}
	if c.BatchSize == 0 {
		c.BatchSize = 100
	}
	if c.LockExpire == 0 {
		c.LockExpire = 30 * time.Second
	}
	if c.LockWaitTimeout == 0 {
		c.LockWaitTimeout = 100 * time.Millisecond
	}
}

// ConfigurationDaemon groups the background daemons: builder, garbage collection, vulnerability scanning and size reconciliation.
type ConfigurationDaemon struct {
	Builder       ConfigurationDaemonBuilder       `yaml:"builder"`
	GC            ConfigurationDaemonGc            `yaml:"gc"`
	Vulnerability ConfigurationDaemonVulnerability `yaml:"vulnerability"`
	SizeReconcile ConfigurationDaemonSizeReconcile `yaml:"sizeReconcile"`
}

// WithDefaults applies default values for daemon.
func (c *ConfigurationDaemon) WithDefaults() {
	c.Builder.Kubernetes.WithDefaults()
	c.Builder.Podman.WithDefaults()
	c.GC.WithDefaults()
	c.Vulnerability.WithDefaults()
	c.SizeReconcile.WithDefaults()
}

// Default base URLs of the hosted source-code management providers. Gitea has no
// default because self-hosted instances are the only sensible target.
const (
	defaultScmBaseURLGithub = "https://github.com"
	defaultScmBaseURLGitlab = "https://gitlab.com"
)

// ConfigurationScmProvider configures one source-code management provider: which
// provider is available for code repository sync and image builds, and where it lives.
//
// It is intentionally separate from auth.oauth2, which only decides whether a provider
// can be used to sign in.
type ConfigurationScmProvider struct {
	Provider enums.ScmProvider `yaml:"provider"`
	BaseURL  string            `yaml:"baseUrl"`
}

// ConfigurationScm configures the source-code management providers available to users.
type ConfigurationScm struct {
	Providers []ConfigurationScmProvider `yaml:"providers"`
}

// WithDefaults normalizes the configured providers: it trims trailing slashes, fills the
// hosted default base URLs and drops entries that are not usable.
func (c *ConfigurationScm) WithDefaults() {
	providers := make([]ConfigurationScmProvider, 0, len(c.Providers))
	for _, provider := range c.Providers {
		provider.BaseURL = strings.TrimSuffix(strings.TrimSpace(provider.BaseURL), "/")
		switch provider.Provider {
		case enums.ScmProviderGithub:
			if provider.BaseURL == "" {
				provider.BaseURL = defaultScmBaseURLGithub
			}
		case enums.ScmProviderGitlab:
			if provider.BaseURL == "" {
				provider.BaseURL = defaultScmBaseURLGitlab
			}
		case enums.ScmProviderGitea:
			if provider.BaseURL == "" {
				slog.Warn("scm provider gitea is ignored because baseUrl is empty", "provider", provider.Provider.String())
				continue
			}
		default:
			slog.Warn("scm provider is ignored because it is unknown", "provider", provider.Provider.String())
			continue
		}
		if slices.ContainsFunc(providers, func(item ConfigurationScmProvider) bool { return item.Provider == provider.Provider }) {
			slog.Warn("duplicated scm provider is ignored", "provider", provider.Provider.String())
			continue
		}
		providers = append(providers, provider)
	}
	c.Providers = providers
}

// ResolveScmProviders returns the effective provider list.
//
// When scm.providers is empty it is derived from the enabled OAuth2 login providers, so
// existing configurations keep working: a deployment that could sign in with GitHub or
// GitLab could already list and clone code repositories.
func (c *Configuration) ResolveScmProviders() []ConfigurationScmProvider {
	if len(c.Scm.Providers) > 0 {
		return c.Scm.Providers
	}
	var providers []ConfigurationScmProvider
	if c.Auth.Oauth2.Github.Enabled {
		providers = append(providers, ConfigurationScmProvider{
			Provider: enums.ScmProviderGithub,
			BaseURL:  defaultScmBaseURLGithub,
		})
	}
	if c.Auth.Oauth2.Gitlab.Enabled {
		providers = append(providers, ConfigurationScmProvider{
			Provider: enums.ScmProviderGitlab,
			BaseURL:  defaultScmBaseURLGitlab,
		})
	}
	return providers
}

// ScmProvider returns the configuration of one provider and whether it is enabled.
func (c *Configuration) ScmProvider(provider enums.Provider) (ConfigurationScmProvider, bool) {
	scmProvider := enums.ScmProvider(provider.String())
	for _, item := range c.ResolveScmProviders() {
		if item.Provider == scmProvider {
			return item, true
		}
	}
	return ConfigurationScmProvider{}, false
}

// ConfigurationAuthInternalUser configures the built-in internal user account used by system components.
type ConfigurationAuthInternalUser struct {
	Username string `yaml:"username"`
}

// ConfigurationAuthAdmin configures the initial administrator account created on first startup.
type ConfigurationAuthAdmin struct {
	Username string `yaml:"username"`
	Password string `yaml:"password"`
	Email    string `yaml:"email"`
}

// ConfigurationAuthToken configures the realm and service name advertised by the Docker token authentication flow.
type ConfigurationAuthToken struct {
	Realm   string `yaml:"realm"`
	Service string `yaml:"service"`
}

// ConfigurationAuthJwt configures the JWT signing key and the access and refresh token lifetimes.
type ConfigurationAuthJwt struct {
	Ttl        time.Duration `yaml:"ttl"`
	RefreshTTL time.Duration `yaml:"refreshTTL"`
	PrivateKey string        `yaml:"privateKey"`
}

// WithDefaults applies default values for JWT auth.
func (c *ConfigurationAuthJwt) WithDefaults() {
	if c.Ttl == 0 {
		c.Ttl = time.Hour
	}
	if c.RefreshTTL == 0 {
		c.RefreshTTL = time.Hour * 24
	}
}

// ConfigurationAuthOauth2Github configures GitHub as an OAuth2 login provider.
type ConfigurationAuthOauth2Github struct {
	Enabled      bool   `yaml:"enabled"`
	ClientID     string `yaml:"clientId"`
	ClientSecret string `yaml:"clientSecret"`
}

// ConfigurationAuthOauth2Gitlab configures GitLab as an OAuth2 login provider.
type ConfigurationAuthOauth2Gitlab struct {
	Enabled      bool   `yaml:"enabled"`
	ClientID     string `yaml:"clientId"`
	ClientSecret string `yaml:"clientSecret"`
}

// ConfigurationAuthOauth2Gitea configures Gitea as an OAuth2 login provider.
type ConfigurationAuthOauth2Gitea struct {
	Enabled      bool   `yaml:"enabled"`
	ClientID     string `yaml:"clientId"`
	ClientSecret string `yaml:"clientSecret"`
}

// ConfigurationAuthOauth2 groups the supported external OAuth2 login providers.
type ConfigurationAuthOauth2 struct {
	Github ConfigurationAuthOauth2Github `yaml:"github"`
	Gitlab ConfigurationAuthOauth2Gitlab `yaml:"gitlab"`
	Gitea  ConfigurationAuthOauth2Gitea  `yaml:"gitea"`
}

// ConfigurationAuthAnonymous controls whether unauthenticated access to public resources is allowed.
type ConfigurationAuthAnonymous struct {
	Enabled bool `yaml:"enabled"`
}

// ConfigurationAuthSignup controls whether public self-registration is enabled.
type ConfigurationAuthSignup struct {
	Enabled bool `yaml:"enabled"`
}

// ConfigurationAuth configures authentication: the admin account, token service, JWT, OAuth2 providers and anonymous access.
type ConfigurationAuth struct {
	Anonymous ConfigurationAuthAnonymous `yaml:"anonymous"`
	Signup    ConfigurationAuthSignup    `yaml:"signup"`
	Admin     ConfigurationAuthAdmin     `yaml:"admin"`
	Token     ConfigurationAuthToken     `yaml:"token"`
	Oauth2    ConfigurationAuthOauth2    `yaml:"oauth2"`
	Jwt       ConfigurationAuthJwt       `yaml:"jwt"`
	RateLimit ConfigurationAuthRateLimit `yaml:"ratelimit"`
	// CredentialKey is the master key used to encrypt SCM credentials at rest
	// (AES-256-GCM). When empty, sigma generates a random key on first start and
	// stores it in the settings table. Rotating it makes all stored SCM
	// credentials unreadable, so they must be re-entered afterwards.
	CredentialKey string `yaml:"credentialKey"`
}

// ConfigurationAuthRateLimit configures authentication and signup throttling.
type ConfigurationAuthRateLimit struct {
	Enabled     *bool         `yaml:"enabled"`
	MaxFailures int           `yaml:"maxFailures"`
	Window      time.Duration `yaml:"window"`
	Delay       time.Duration `yaml:"delay"`
}

// IsEnabled reports whether failed-login throttling is enabled.
func (c ConfigurationAuthRateLimit) IsEnabled() bool {
	return c.Enabled == nil || *c.Enabled
}

// WithDefaults applies default values for auth login rate limiting.
func (c *ConfigurationAuthRateLimit) WithDefaults() {
	if c.MaxFailures == 0 {
		c.MaxFailures = defaultAuthRateLimitMaxFailures
	}
	if c.Window == 0 {
		c.Window = defaultAuthRateLimitWindow
	}
	if c.Delay == 0 {
		c.Delay = defaultAuthRateLimitDelay
	}
}
