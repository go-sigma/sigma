---
title: 配置
---

# 配置

下面是 sigma 的完整配置项示例。生产环境中，数据库、Redis、对象存储和 JWT 私钥等敏感配置应通过 Secret 或环境变量注入。

```yaml
# this is a full config file, just show all available config items.

log:
  level: debug
  proxyLevel: info

database:
  # The database type to use. Supported types are: sqlite3, turso, mysql, postgresql
  type: sqlite3
  connectTimeout: 10s
  sqlite3:
    path: /var/lib/sigma/sigma.db
  turso:
    dsn: /var/lib/sigma/sigma-turso.db
  mysql:
    host: localhost
    port: 3306
    username: sigma
    password: sigma
    database: sigma
  postgresql:
    host: localhost
    port: 5432
    username: sigma
    password: sigma
    database: sigma
    sslMode: disable

redis:
  # redis type available: none, external. Following all of redis config just use reference here.
  # none: means never use redis
  # external: means use the specific redis instance
  type: none
  url: redis://:sigma@localhost:6379/0

cache:
  # the cache type available is: redis, inmemory
  # please attention in multi-node mode, you should use redis
  # when server and distribution run as separate processes, redis is required so token revocations are shared
  type: inmemory
  # cache key prefix
  prefix: sigma-cache
  inmemory:
    size: 10240
  redis:
    ttl: 72h

workqueue:
  # the workqueue type available: redis, database, inmemory
  type: redis
  redis:
    concurrency: 10
    # reject new messages when redis queue backlog reaches this value; 0 means unlimited
    maxBacklog: 0
  database: {}
  inmemory:
    concurrency: 1024
    maxBacklog: 1000

locker:
  # the locker type available: redis, inmemory
  type: redis
  prefix: sigma-locker
  inmemory: {}
  redis: {}

namespace:
  # the default namespace visibility, available: public, private
  visibility: public
  # namespaces created at startup; each entry is created when missing,
  # and each entry may set its own visibility (public or private)
  initialize:
    - name: library
      visibility: public

http:
  # endpoint can be a domain or domain with port, eg: http://sigma.test.io, https://sigma.test.io:30080, http://127.0.0.1:3000
  # this endpoint will be used to generate the token service url in auth middleware,
  # you can leave it blank and it will use http://127.0.0.1:3000 as internal domain by default,
  # because the front page need show this endpoint.
  # it is also the only allowed origin for OAuth2 callback redirects; request Host is never trusted.
  endpoint:
  # in some cases, daemon may pull image and scan it, but we don't want to pull image from public registry domain,
  # so use this internal domain to pull image from registry.
  # you can leave it blank and it will use http://127.0.0.1:3000 as internal domain by default.
  # in k8s cluster, it will be set to the distribution service which is used to pull image from registry, eg: http://registry.default.svc.cluster.local:3000
  # in docker-compose, it will be set to the registry service which is used to pull image from registry, eg: http://registry:3000
  # if http.tls.enabled is true, internalEndpoint should start with https://
  # eg: http://sigma.test.io, http://sigma.test.io:3000, https://sigma.test.io:30080
  internalEndpoint:
  # the endpoint the builder container uses to push the image and call the sigma API; it defaults
  # to internalEndpoint. Set it when the builder resolves the server differently from the daemons
  # on the host, eg. http://sigma-distribution:3000 in docker-compose or
  # http://host.docker.internal:3000 when the server runs on the host and the builder in docker.
  internalDistributionEndpoint:
  # These timeouts cover every request, including the web UI served when
  # http.static is enabled.
  timeout:
    readHeader: 30s
    # read and write cover full push/pull transfers; increase them for very large images or slow links
    read: 1h
    write: 1h
    idle: 2m
  bodyLimit:
    # request body size limits in bytes; 0 disables the limit for that route class
    enabled: true
    # default applies to regular API requests
    default: 10485760
    # manifest applies to PUT /v2/<name>/manifests/<reference>
    manifest: 104857600
    # blob applies to /v2/<name>/blobs/uploads requests; increase for large image pushes
    blob: 10737418240
  # Serve the built web UI from the server itself instead of a separate nginx.
  # The sigma-server image ships the web UI in /app; set dir to ./web/dist when
  # running the server from the repository.
  static:
    enabled: true
    dir: /app
    # Fall back to index.html for unknown routes without a file extension.
    spa: true
    cacheControl: no-cache
    immutablePrefixes:
      - /assets/
    immutableCacheControl: public, max-age=31536000, immutable
  # Control the /robots.txt served by sigma server and sigma web.
  # Crawlers are disallowed by default; set enabled: false to return 404,
  # or override content to allow selected crawlers.
  robots:
    enabled: true
    content: |
      User-agent: *
      Disallow: /
  tls:
    enabled: false
    # TLS 证书和私钥路径。仅当 tls.enabled 为 true 时才会读取，启用前请自行提供证书对。
    certificate: ./conf/server.crt
    key: ./conf/server.key

storage:
  rootdirectory: ./storage
  redirect: false
  # sigma 可使用的存储总量（字节或 4GiB 这类可读大小），管理员首页用它展示存储使用率；0 表示不限制。
  capacity: 0
  type: filesystem
  filesystem:
    path: /var/lib/sigma/oci/
  s3:
    ak: sigma
    sk: sigma-sigma
    endpoint: http://127.0.0.1:9000
    region: cn-north-1
    bucket: sigma
    forcePathStyle: true
  cos:
    ak: sigma
    sk: sigma-sigma
    endpoint: https://hack-1251887554.cos.na-toronto.myqcloud.com
  oss:
    ak: sigma
    sk: sigma-sigma
    endpoint: http://127.0.0.1:9000
    forcePathStyle: true

# Notice: the tag never update after the first pulled from remote registry, unless you delete the image and pull again.
proxy:
  enabled: false
  endpoint: https://registry-1.docker.io
  retryCount: 3
  tlsVerify: true
  username: ""
  password: ""

replication:
  # shared HMAC secret used to sign and verify replication origin headers between sigma instances.
  # leave empty to ignore replication origin headers (unsigned or invalid headers are always ignored).
  # generate a random secret with: openssl rand -base64 32
  originSecret: ""

upload:
  # maximum total size of one blob upload session, in bytes or a human-readable size (for example 10Gi); 0 means unlimited
  maxSize: 10737418240
  # inactive upload sessions are rejected on access and cleaned up in the background after this duration
  sessionTTL: 24h

# daemon task config
daemon:
  builder:
    enabled: false
    image: ghcr.io/go-sigma/sigma-builder:nightly
    type: docker
    tlsVerify: true
    docker:
      sock:
      network: sigma
    kubernetes:
      kubeconfig:
      namespace: sigma-builder
    podman:
      uri: unix:///run/podman/podman.sock
  vulnerability:
    staleTimeout: 6h
    grype:
      dbCacheDir: ""

auth:
  anonymous:
    # anonymous will disabled if auth.anonymous.enabled set false
    enabled: true
  signup:
    # allow public self-registration through POST /api/v1/users/signup
    enabled: false
  admin:
    username: sigma
    # 留空表示首次启动时随机生成密码。生成的密码只会打印一次到服务端日志，例如：
    #   level=WARN msg="admin user created with an auto-generated password, please record it and
    #   change it after login" username=sigma password=62AWdMKiKb
    # 请记录该密码并用它登录，登录后立即修改：仍在使用自动生成密码的账号，登录页会先要求设置
    # 新密码，然后才允许进入系统。
    # 如果在这里显式填写密码，则不会生成随机密码，也不会打印该日志。
    password: ""
    email: sigma@sigma.io
  token:
    realm: ""
    service: ""
  jwt:
    ttl: 6h
    refreshTTL: 72h
    # base64 编码的 Ed25519 私钥，可用以下命令生成：
    # openssl genpkey -algorithm ED25519 | base64
    # 留空则在首次启动时生成并写入 settings 表，后续启动直接复用；
    # 配置了值则始终以配置为准。
    privateKey: ""
  oauth2:
    github:
      # github login will disable if auth.oauth.github.enabled set false
      enabled: false
      clientId: "e5f9fa9e372dfac66aed"
      clientSecret: "49ab83f4d0665f8579516f7a3f2f753a6a57189b"
    gitlab:
      # gitlab login will disable if auth.oauth.gitlab.enabled set false
      enabled: false
      clientId: "4df6efcf8c319efb73e8116c72d881c559ccaf822096220a13cee3047b05ed70"
      clientSecret: "94ceddf22fc1560f33caec6be32c9c61a91719bd2df3b5127ccd43187192f95b"
  # throttle authentication and signup attempts: once maxFailures is reached in
  # the window, login attempts are delayed by delay and signup is rejected with 429
  ratelimit:
    enabled: true
    maxFailures: 5
    # counter window; it resets after this with no failures
    window: 5m
    # fixed delay applied to login authentication attempts after maxFailures
    delay: 1s
  # master key used to encrypt source code credentials (access tokens, ssh keys,
  # passwords) at rest. when empty, sigma generates one on first start and stores it in
  # the settings table. rotating it makes the stored credentials unreadable, so users have
  # to enter them again.
  # generate the key with: openssl rand -base64 32
  credentialKey: ""

scm:
  # source code management providers available for code repository sync and image builds.
  # this section is independent of auth.oauth2, which only decides whether a provider can be
  # used to sign in. when empty, the providers are derived from the enabled oauth2 providers,
  # so an existing configuration keeps working.
  providers:
    - provider: github
      baseUrl: https://github.com
    - provider: gitlab
      baseUrl: https://gitlab.com
    - provider: gitea
      baseUrl: https://gitea.com

audit:
  # record completed authenticated business HTTP requests
  enabled: true
  # record list-style GET requests, such as namespace, tag, and catalog lists
  recordListGet: false
  cleanup:
    # soft delete audit records older than this many months
    softDeleteAfterMonths: 3
    # hard delete audit records older than this many months
    hardDeleteAfterMonths: 6
    # run audit cleanup once per week by default
    interval: 168h
    # maximum audit records changed per cleanup iteration
    batchSize: 1000

analytics:
  # aggregate successful manifest pushes and pulls into hourly and daily activity
  enabled: true
  backend: database
  counterBackend: inmemory
  retentionDays: 400
  flushInterval: 1m
  reconcileCron: "0 10 0 * * *"
```

## 环境变量覆盖

上面每一项都可以用环境变量覆盖，容器化部署时不必再对配置文件做模板化。覆盖发生在
读取 YAML 之后：设置了的变量一定优先于配置文件，没有设置的变量一定保留配置文件里的值。

### 命名规则

变量名是 `SIGMA_` 加上配置在文件中的路径，路径用 `_` 连接并全部大写：

| 配置文件路径                 | 环境变量                           |
| ---------------------------- | ---------------------------------- |
| `daemon.builder.enabled`     | `SIGMA_DAEMON_BUILDER_ENABLED`     |
| `daemon.builder.type`        | `SIGMA_DAEMON_BUILDER_TYPE`        |
| `daemon.builder.image`       | `SIGMA_DAEMON_BUILDER_IMAGE`       |
| `daemon.builder.tlsVerify`   | `SIGMA_DAEMON_BUILDER_TLSVERIFY`   |
| `daemon.builder.extra_hosts` | `SIGMA_DAEMON_BUILDER_EXTRA_HOSTS` |
| `auth.jwt.privateKey`        | `SIGMA_AUTH_JWT_PRIVATEKEY`        |

变量名不区分大小写，同一路径段内部的下划线可以省略，所以
`SIGMA_DAEMON_BUILDER_TLS_VERIFY`、`sigma_daemon_builder_tlsverify` 与
`SIGMA_DAEMON_BUILDER_TLSVERIFY` 是同一个配置项。

### 取值写法

| 类型   | 可用写法                     | 示例                                               |
| ------ | ---------------------------- | -------------------------------------------------- |
| 字符串 | 原样使用                     | `SIGMA_HTTP_ENDPOINT=https://registry.example.com` |
| 布尔   | `true`、`false`、`1`、`0`    | `SIGMA_DAEMON_BUILDER_ENABLED=true`                |
| 整数   | 十进制                       | `SIGMA_DATABASE_MYSQL_PORT=3306`                   |
| 时长   | Go duration 语法             | `SIGMA_DAEMON_GC_RETENTION=48h`                    |
| 枚举   | 文档中列出的取值，启动时校验 | `SIGMA_DAEMON_BUILDER_TYPE=docker`                 |
| 浮点   | 十进制，用 `.` 作小数点      | `SIGMA_TRACE_SAMPLERATIO=0.25`                     |
| 列表   | 逗号分隔，自动去掉首尾空格   | `SIGMA_REDIS_ADDRS=redis-0:6379,redis-1:6379`      |

无法解析的值、未知的枚举值、以及不是 `true/false/1/0` 的布尔值都会让启动直接失败，
报错信息同时包含变量名和配置路径，例如
`SIGMA_DAEMON_GC_BATCHSIZE (daemon.gc.batchSize): ... invalid syntax`。
同一次启动里的其它合法覆盖仍会先生效，然后才返回错误。

### 完整对照表

按字母顺序排列，覆盖配置文件的每一个叶子节点，并给出省略时生效的默认值。
结构化列表（`namespace.initialize`、`scm.providers`）只能写在配置文件里，
无法用环境变量覆盖，因此未列入表中。

#### analytics

| config path                | environment variable             | default |
| -------------------------- | -------------------------------- | ------- |
| `analytics.backend`        | `SIGMA_ANALYTICS_BACKEND`        | `""`    |
| `analytics.counterBackend` | `SIGMA_ANALYTICS_COUNTERBACKEND` | `""`    |
| `analytics.enabled`        | `SIGMA_ANALYTICS_ENABLED`        | `false` |
| `analytics.flushInterval`  | `SIGMA_ANALYTICS_FLUSHINTERVAL`  | `""`    |
| `analytics.reconcileCron`  | `SIGMA_ANALYTICS_RECONCILECRON`  | `""`    |
| `analytics.retentionDays`  | `SIGMA_ANALYTICS_RETENTIONDAYS`  | `0`     |

#### audit

| config path                           | environment variable                        | default |
| ------------------------------------- | ------------------------------------------- | ------- |
| `audit.cleanup.batchSize`             | `SIGMA_AUDIT_CLEANUP_BATCHSIZE`             | `1000`  |
| `audit.cleanup.hardDeleteAfterMonths` | `SIGMA_AUDIT_CLEANUP_HARDDELETEAFTERMONTHS` | `6`     |
| `audit.cleanup.interval`              | `SIGMA_AUDIT_CLEANUP_INTERVAL`              | `168h`  |
| `audit.cleanup.softDeleteAfterMonths` | `SIGMA_AUDIT_CLEANUP_SOFTDELETEAFTERMONTHS` | `3`     |
| `audit.enabled`                       | `SIGMA_AUDIT_ENABLED`                       | `true`  |
| `audit.recordListGet`                 | `SIGMA_AUDIT_RECORDLISTGET`                 | `false` |

#### auth

| config path                       | environment variable                    | default |
| --------------------------------- | --------------------------------------- | ------- |
| `auth.admin.email`                | `SIGMA_AUTH_ADMIN_EMAIL`                | `""`    |
| `auth.admin.password`             | `SIGMA_AUTH_ADMIN_PASSWORD`             | `""`    |
| `auth.admin.username`             | `SIGMA_AUTH_ADMIN_USERNAME`             | `""`    |
| `auth.anonymous.enabled`          | `SIGMA_AUTH_ANONYMOUS_ENABLED`          | `false` |
| `auth.signup.enabled`             | `SIGMA_AUTH_SIGNUP_ENABLED`             | `false` |
| `auth.credentialKey`              | `SIGMA_AUTH_CREDENTIALKEY`              | `""`    |
| `auth.jwt.privateKey`             | `SIGMA_AUTH_JWT_PRIVATEKEY`             | `""`    |
| `auth.jwt.refreshTTL`             | `SIGMA_AUTH_JWT_REFRESHTTL`             | `24h`   |
| `auth.jwt.ttl`                    | `SIGMA_AUTH_JWT_TTL`                    | `1h`    |
| `auth.ratelimit.delay`       | `SIGMA_AUTH_RATELIMIT_DELAY`       | `1s`    |
| `auth.ratelimit.enabled`     | `SIGMA_AUTH_RATELIMIT_ENABLED`     | `true`  |
| `auth.ratelimit.maxFailures` | `SIGMA_AUTH_RATELIMIT_MAXFAILURES` | `5`     |
| `auth.ratelimit.window`      | `SIGMA_AUTH_RATELIMIT_WINDOW`      | `5m`    |
| `auth.oauth2.gitea.clientId`      | `SIGMA_AUTH_OAUTH2_GITEA_CLIENTID`      | `""`    |
| `auth.oauth2.gitea.clientSecret`  | `SIGMA_AUTH_OAUTH2_GITEA_CLIENTSECRET`  | `""`    |
| `auth.oauth2.gitea.enabled`       | `SIGMA_AUTH_OAUTH2_GITEA_ENABLED`       | `false` |
| `auth.oauth2.github.clientId`     | `SIGMA_AUTH_OAUTH2_GITHUB_CLIENTID`     | `""`    |
| `auth.oauth2.github.clientSecret` | `SIGMA_AUTH_OAUTH2_GITHUB_CLIENTSECRET` | `""`    |
| `auth.oauth2.github.enabled`      | `SIGMA_AUTH_OAUTH2_GITHUB_ENABLED`      | `false` |
| `auth.oauth2.gitlab.clientId`     | `SIGMA_AUTH_OAUTH2_GITLAB_CLIENTID`     | `""`    |
| `auth.oauth2.gitlab.clientSecret` | `SIGMA_AUTH_OAUTH2_GITLAB_CLIENTSECRET` | `""`    |
| `auth.oauth2.gitlab.enabled`      | `SIGMA_AUTH_OAUTH2_GITLAB_ENABLED`      | `false` |
| `auth.token.realm`                | `SIGMA_AUTH_TOKEN_REALM`                | `""`    |
| `auth.token.service`              | `SIGMA_AUTH_TOKEN_SERVICE`              | `""`    |

#### cache

| config path             | environment variable          | default       |
| ----------------------- | ----------------------------- | ------------- |
| `cache.inmemory.size`   | `SIGMA_CACHE_INMEMORY_SIZE`   | `10240`       |
| `cache.negativeTtl`     | `SIGMA_CACHE_NEGATIVETTL`     | `5m`          |
| `cache.prefix`          | `SIGMA_CACHE_PREFIX`          | `sigma-cache` |
| `cache.prewarm.enabled` | `SIGMA_CACHE_PREWARM_ENABLED` | `true`        |
| `cache.prewarm.limit`   | `SIGMA_CACHE_PREWARM_LIMIT`   | `1000`        |
| `cache.prewarm.timeout` | `SIGMA_CACHE_PREWARM_TIMEOUT` | `10s`         |
| `cache.redis.ttl`       | `SIGMA_CACHE_REDIS_TTL`       | `72h`         |
| `cache.ttl`             | `SIGMA_CACHE_TTL`             | `72h`         |
| `cache.type`            | `SIGMA_CACHE_TYPE`            | `""`          |

#### daemon

| config path                             | environment variable                          | default                          |
| --------------------------------------- | --------------------------------------------- | -------------------------------- |
| `daemon.builder.docker.network`         | `SIGMA_DAEMON_BUILDER_DOCKER_NETWORK`         | `""`                             |
| `daemon.builder.docker.sock`            | `SIGMA_DAEMON_BUILDER_DOCKER_SOCK`            | `""`                             |
| `daemon.builder.enabled`                | `SIGMA_DAEMON_BUILDER_ENABLED`                | `false`                          |
| `daemon.builder.extra_hosts`            | `SIGMA_DAEMON_BUILDER_EXTRA_HOSTS`            | `[]`                             |
| `daemon.builder.image`                  | `SIGMA_DAEMON_BUILDER_IMAGE`                  | `""`                             |
| `daemon.builder.kubernetes.kubeconfig`  | `SIGMA_DAEMON_BUILDER_KUBERNETES_KUBECONFIG`  | `""`                             |
| `daemon.builder.kubernetes.namespace`   | `SIGMA_DAEMON_BUILDER_KUBERNETES_NAMESPACE`   | `default`                        |
| `daemon.builder.podman.uri`             | `SIGMA_DAEMON_BUILDER_PODMAN_URI`             | `unix:///run/podman/podman.sock` |
| `daemon.builder.tlsVerify`              | `SIGMA_DAEMON_BUILDER_TLSVERIFY`              | `true`                           |
| `daemon.builder.type`                   | `SIGMA_DAEMON_BUILDER_TYPE`                   | `""`                             |
| `daemon.gc.batchSize`                   | `SIGMA_DAEMON_GC_BATCHSIZE`                   | `100`                            |
| `daemon.gc.cleanup.batchSize`           | `SIGMA_DAEMON_GC_CLEANUP_BATCHSIZE`           | `1000`                           |
| `daemon.gc.cleanup.interval`            | `SIGMA_DAEMON_GC_CLEANUP_INTERVAL`            | `6h`                             |
| `daemon.gc.cleanup.retention`           | `SIGMA_DAEMON_GC_CLEANUP_RETENTION`           | `168h`                           |
| `daemon.gc.cron`                        | `SIGMA_DAEMON_GC_CRON`                        | `""`                             |
| `daemon.gc.lockExpire`                  | `SIGMA_DAEMON_GC_LOCKEXPIRE`                  | `30s`                            |
| `daemon.gc.lockWaitTimeout`             | `SIGMA_DAEMON_GC_LOCKWAITTIMEOUT`             | `5s`                             |
| `daemon.gc.recordBatchSize`             | `SIGMA_DAEMON_GC_RECORDBATCHSIZE`             | `100`                            |
| `daemon.gc.retention`                   | `SIGMA_DAEMON_GC_RETENTION`                   | `0s`                             |
| `daemon.gc.workerCount`                 | `SIGMA_DAEMON_GC_WORKERCOUNT`                 | `2`                              |
| `daemon.sizeReconcile.batchSize`        | `SIGMA_DAEMON_SIZERECONCILE_BATCHSIZE`        | `100`                            |
| `daemon.sizeReconcile.interval`         | `SIGMA_DAEMON_SIZERECONCILE_INTERVAL`         | `6h`                             |
| `daemon.sizeReconcile.lockExpire`       | `SIGMA_DAEMON_SIZERECONCILE_LOCKEXPIRE`       | `30s`                            |
| `daemon.sizeReconcile.lockWaitTimeout`  | `SIGMA_DAEMON_SIZERECONCILE_LOCKWAITTIMEOUT`  | `100ms`                          |
| `daemon.vulnerability.grype.dbCacheDir` | `SIGMA_DAEMON_VULNERABILITY_GRYPE_DBCACHEDIR` | `""`                             |
| `daemon.vulnerability.staleTimeout`     | `SIGMA_DAEMON_VULNERABILITY_STALETIMEOUT`     | `6h`                             |

#### database

| config path                    | environment variable                 | default |
| ------------------------------ | ------------------------------------ | ------- |
| `database.connectTimeout`      | `SIGMA_DATABASE_CONNECTTIMEOUT`      | `10s`   |
| `database.connMaxIdleTime`     | `SIGMA_DATABASE_CONNMAXIDLETIME`     | `10m`   |
| `database.connMaxLifetime`     | `SIGMA_DATABASE_CONNMAXLIFETIME`     | `1h`    |
| `database.maxIdleConns`        | `SIGMA_DATABASE_MAXIDLECONNS`        | `10`    |
| `database.maxOpenConns`        | `SIGMA_DATABASE_MAXOPENCONNS`        | `50`    |
| `database.mysql.database`      | `SIGMA_DATABASE_MYSQL_DATABASE`      | `""`    |
| `database.mysql.host`          | `SIGMA_DATABASE_MYSQL_HOST`          | `""`    |
| `database.mysql.password`      | `SIGMA_DATABASE_MYSQL_PASSWORD`      | `""`    |
| `database.mysql.port`          | `SIGMA_DATABASE_MYSQL_PORT`          | `0`     |
| `database.mysql.username`      | `SIGMA_DATABASE_MYSQL_USERNAME`      | `""`    |
| `database.postgresql.database` | `SIGMA_DATABASE_POSTGRESQL_DATABASE` | `""`    |
| `database.postgresql.host`     | `SIGMA_DATABASE_POSTGRESQL_HOST`     | `""`    |
| `database.postgresql.password` | `SIGMA_DATABASE_POSTGRESQL_PASSWORD` | `""`    |
| `database.postgresql.port`     | `SIGMA_DATABASE_POSTGRESQL_PORT`     | `0`     |
| `database.postgresql.sslMode`  | `SIGMA_DATABASE_POSTGRESQL_SSLMODE`  | `""`    |
| `database.postgresql.username` | `SIGMA_DATABASE_POSTGRESQL_USERNAME` | `""`    |
| `database.sqlite3.path`        | `SIGMA_DATABASE_SQLITE3_PATH`        | `""`    |
| `database.turso.dsn`           | `SIGMA_DATABASE_TURSO_DSN`           | `""`    |
| `database.type`                | `SIGMA_DATABASE_TYPE`                | `""`    |

#### http

| config path                         | environment variable                      | default                               |
| ----------------------------------- | ----------------------------------------- | ------------------------------------- |
| `http.bodyLimit.blob`               | `SIGMA_HTTP_BODYLIMIT_BLOB`               | `10737418240`                         |
| `http.bodyLimit.default`            | `SIGMA_HTTP_BODYLIMIT_DEFAULT`            | `10485760`                            |
| `http.bodyLimit.enabled`            | `SIGMA_HTTP_BODYLIMIT_ENABLED`            | `true`                                |
| `http.bodyLimit.manifest`           | `SIGMA_HTTP_BODYLIMIT_MANIFEST`           | `104857600`                           |
| `http.endpoint`                     | `SIGMA_HTTP_ENDPOINT`                     | `http://127.0.0.1:3000`               |
| `http.internalDistributionEndpoint` | `SIGMA_HTTP_INTERNALDISTRIBUTIONENDPOINT` | `""`                                  |
| `http.internalEndpoint`             | `SIGMA_HTTP_INTERNALENDPOINT`             | `http://127.0.0.1:3000`               |
| `http.robots.content`               | `SIGMA_HTTP_ROBOTS_CONTENT`               | `User-agent: *\nDisallow: /`          |
| `http.robots.enabled`               | `SIGMA_HTTP_ROBOTS_ENABLED`               | `true`                                |
| `http.static.cacheControl`          | `SIGMA_HTTP_STATIC_CACHECONTROL`          | `no-cache`                            |
| `http.static.dir`                   | `SIGMA_HTTP_STATIC_DIR`                   | `/app`                                |
| `http.static.enabled`               | `SIGMA_HTTP_STATIC_ENABLED`               | `false`                               |
| `http.static.immutableCacheControl` | `SIGMA_HTTP_STATIC_IMMUTABLECACHECONTROL` | `public, max-age=31536000, immutable` |
| `http.static.immutablePrefixes`     | `SIGMA_HTTP_STATIC_IMMUTABLEPREFIXES`     | `/assets/`                            |
| `http.static.spa`                   | `SIGMA_HTTP_STATIC_SPA`                   | `true`                                |
| `http.timeout.idle`                 | `SIGMA_HTTP_TIMEOUT_IDLE`                 | `2m`                                  |
| `http.timeout.read`                 | `SIGMA_HTTP_TIMEOUT_READ`                 | `1h`                                  |
| `http.timeout.readHeader`           | `SIGMA_HTTP_TIMEOUT_READHEADER`           | `30s`                                 |
| `http.timeout.write`                | `SIGMA_HTTP_TIMEOUT_WRITE`                | `1h`                                  |
| `http.tls.certificate`              | `SIGMA_HTTP_TLS_CERTIFICATE`              | `""`                                  |
| `http.tls.enabled`                  | `SIGMA_HTTP_TLS_ENABLED`                  | `false`                               |
| `http.tls.key`                      | `SIGMA_HTTP_TLS_KEY`                      | `""`                                  |

#### locker

| config path     | environment variable  | default        |
| --------------- | --------------------- | -------------- |
| `locker.prefix` | `SIGMA_LOCKER_PREFIX` | `sigma-locker` |
| `locker.type`   | `SIGMA_LOCKER_TYPE`   | `""`           |

#### log

| config path      | environment variable   | default |
| ---------------- | ---------------------- | ------- |
| `log.level`      | `SIGMA_LOG_LEVEL`      | `""`    |
| `log.proxyLevel` | `SIGMA_LOG_PROXYLEVEL` | `""`    |

#### namespace

| config path            | environment variable         | default   |
| ---------------------- | ---------------------------- | --------- |
| `namespace.visibility` | `SIGMA_NAMESPACE_VISIBILITY` | `private` |

#### proxy

| config path        | environment variable     | default |
| ------------------ | ------------------------ | ------- |
| `proxy.enabled`    | `SIGMA_PROXY_ENABLED`    | `false` |
| `proxy.endpoint`   | `SIGMA_PROXY_ENDPOINT`   | `""`    |
| `proxy.password`   | `SIGMA_PROXY_PASSWORD`   | `""`    |
| `proxy.retryCount` | `SIGMA_PROXY_RETRYCOUNT` | `3`     |
| `proxy.tlsVerify`  | `SIGMA_PROXY_TLSVERIFY`  | `false` |
| `proxy.token`      | `SIGMA_PROXY_TOKEN`      | `""`    |
| `proxy.username`   | `SIGMA_PROXY_USERNAME`   | `""`    |

#### redis

| config path          | environment variable       | default |
| -------------------- | -------------------------- | ------- |
| `redis.addrs`        | `SIGMA_REDIS_ADDRS`        | `[]`    |
| `redis.db`           | `SIGMA_REDIS_DB`           | `0`     |
| `redis.masterName`   | `SIGMA_REDIS_MASTERNAME`   | `""`    |
| `redis.maxRetries`   | `SIGMA_REDIS_MAXRETRIES`   | `0`     |
| `redis.minIdleConns` | `SIGMA_REDIS_MINIDLECONNS` | `0`     |
| `redis.password`     | `SIGMA_REDIS_PASSWORD`     | `""`    |
| `redis.poolSize`     | `SIGMA_REDIS_POOLSIZE`     | `0`     |
| `redis.url`          | `SIGMA_REDIS_URL`          | `""`    |
| `redis.username`     | `SIGMA_REDIS_USERNAME`     | `""`    |

#### replication

| config path                | environment variable             | default |
| -------------------------- | -------------------------------- | ------- |
| `replication.originSecret` | `SIGMA_REPLICATION_ORIGINSECRET` | `""`    |

#### storage

| config path                          | environment variable                       | default |
| ------------------------------------ | ------------------------------------------ | ------- |
| `storage.capacity`                   | `SIGMA_STORAGE_CAPACITY`                   | `0`     |
| `storage.cos.ak`                     | `SIGMA_STORAGE_COS_AK`                     | `""`    |
| `storage.cos.endpoint`               | `SIGMA_STORAGE_COS_ENDPOINT`               | `""`    |
| `storage.cos.forcePathStyle`         | `SIGMA_STORAGE_COS_FORCEPATHSTYLE`         | `false` |
| `storage.cos.sk`                     | `SIGMA_STORAGE_COS_SK`                     | `""`    |
| `storage.filesystem.path`            | `SIGMA_STORAGE_FILESYSTEM_PATH`            | `""`    |
| `storage.oss.ak`                     | `SIGMA_STORAGE_OSS_AK`                     | `""`    |
| `storage.oss.bucket`                 | `SIGMA_STORAGE_OSS_BUCKET`                 | `""`    |
| `storage.oss.endpoint`               | `SIGMA_STORAGE_OSS_ENDPOINT`               | `""`    |
| `storage.oss.forcePathStyle`         | `SIGMA_STORAGE_OSS_FORCEPATHSTYLE`         | `false` |
| `storage.oss.sk`                     | `SIGMA_STORAGE_OSS_SK`                     | `""`    |
| `storage.redirect`                   | `SIGMA_STORAGE_REDIRECT`                   | `false` |
| `storage.rootDirectory`              | `SIGMA_STORAGE_ROOTDIRECTORY`              | `""`    |
| `storage.s3.ak`                      | `SIGMA_STORAGE_S3_AK`                      | `""`    |
| `storage.s3.bucket`                  | `SIGMA_STORAGE_S3_BUCKET`                  | `""`    |
| `storage.s3.checksumValidation`      | `SIGMA_STORAGE_S3_CHECKSUMVALIDATION`      | `""`    |
| `storage.s3.endpoint`                | `SIGMA_STORAGE_S3_ENDPOINT`                | `""`    |
| `storage.s3.forcePathStyle`          | `SIGMA_STORAGE_S3_FORCEPATHSTYLE`          | `false` |
| `storage.s3.operateObjectWithoutMD5` | `SIGMA_STORAGE_S3_OPERATEOBJECTWITHOUTMD5` | `false` |
| `storage.s3.region`                  | `SIGMA_STORAGE_S3_REGION`                  | `""`    |
| `storage.s3.sk`                      | `SIGMA_STORAGE_S3_SK`                      | `""`    |
| `storage.type`                       | `SIGMA_STORAGE_TYPE`                       | `""`    |

#### trace

| config path         | environment variable      | default |
| ------------------- | ------------------------- | ------- |
| `trace.enabled`     | `SIGMA_TRACE_ENABLED`     | `false` |
| `trace.endpoint`    | `SIGMA_TRACE_ENDPOINT`    | `""`    |
| `trace.insecure`    | `SIGMA_TRACE_INSECURE`    | `false` |
| `trace.protocol`    | `SIGMA_TRACE_PROTOCOL`    | `""`    |
| `trace.sampleRatio` | `SIGMA_TRACE_SAMPLERATIO` | `0`     |
| `trace.serviceName` | `SIGMA_TRACE_SERVICENAME` | `""`    |

#### upload

| config path          | environment variable          | default      |
| -------------------- | ----------------------------- | ------------ |
| `upload.maxSize`     | `SIGMA_UPLOAD_MAXSIZE`        | `10737418240` |
| `upload.sessionTTL`  | `SIGMA_UPLOAD_SESSIONTTL`     | `24h`        |

#### workqueue

| config path                      | environment variable                   | default |
| -------------------------------- | -------------------------------------- | ------- |
| `workqueue.inmemory.concurrency` | `SIGMA_WORKQUEUE_INMEMORY_CONCURRENCY` | `1024`  |
| `workqueue.inmemory.maxBacklog`  | `SIGMA_WORKQUEUE_INMEMORY_MAXBACKLOG`  | `1000`  |
| `workqueue.redis.concurrency`    | `SIGMA_WORKQUEUE_REDIS_CONCURRENCY`    | `0`     |
| `workqueue.redis.maxBacklog`     | `SIGMA_WORKQUEUE_REDIS_MAXBACKLOG`     | `0`     |
| `workqueue.type`                 | `SIGMA_WORKQUEUE_TYPE`                 | `""`    |

### 示例

```bash
# 构建 daemon
SIGMA_DAEMON_BUILDER_ENABLED=true
SIGMA_DAEMON_BUILDER_TYPE=docker
SIGMA_DAEMON_BUILDER_IMAGE=ghcr.io/go-sigma/sigma-builder:nightly-alpine
SIGMA_DAEMON_BUILDER_TLSVERIFY=true
SIGMA_DAEMON_BUILDER_EXTRA_HOSTS=host.docker.internal:host-gateway

# 数据库与存储
SIGMA_DATABASE_TYPE=postgresql
SIGMA_DATABASE_POSTGRESQL_PASSWORD=change-me
SIGMA_STORAGE_TYPE=s3
SIGMA_STORAGE_S3_BUCKET=sigma
SIGMA_STORAGE_S3_AK=sigma
SIGMA_STORAGE_S3_SK=change-me

# 列表与时长
SIGMA_REDIS_ADDRS=redis-0:6379,redis-1:6379
SIGMA_DAEMON_GC_RETENTION=48h
```

### 只能用配置文件设置的项

`scm.providers` 与 `namespace.initialize` 是对象列表，单个变量无法表达，只能写在
配置文件里；设置 `SIGMA_SCM_PROVIDERS` 或 `SIGMA_NAMESPACE_INITIALIZE` 会在日志中
输出一条警告并被忽略。

### 与配置无关的 `SIGMA_` 变量

`SIGMA_SERVER`、`SIGMA_USERNAME`、`SIGMA_PASSWORD`、`SIGMA_CREDENTIALS_FILE` 属于
`sigma` CLI（参见 [CLI](./cli.md)），不是服务端配置项，可以和上面的变量同时使用。
