//! Image build backends.
//!
//! The Docker and Podman backends drive their CLIs, which keeps behaviour
//! identical to `docker build` / `podman build` without re-implementing the
//! build engine. The Kubernetes backend submits a Job manifest through
//! `kubectl`, matching the Go builder's pod-per-build model.
//!
//! The Go implementation talks to the Docker Engine API directly; plugging
//! `bollard` in here only requires a new [`BuildBackend`] implementation.

use std::collections::BTreeMap;
use std::path::PathBuf;
use std::sync::Arc;

use async_trait::async_trait;
use sigma_config::Config;
use tokio::process::Command;
use uuid::Uuid;

/// Builder failures.
#[derive(Debug, thiserror::Error)]
pub enum BuilderError {
    #[error("builder is disabled (daemon.builder.enabled=false)")]
    Disabled,
    #[error("invalid request: {0}")]
    Invalid(String),
    #[error("run {command}: {source}")]
    Spawn {
        command: String,
        #[source]
        source: std::io::Error,
    },
    #[error("{command} failed: {message}")]
    Failed { command: String, message: String },
    #[error("unsupported builder type {0:?}")]
    Unsupported(String),
}

/// Build context passed to a backend.
#[derive(Debug, Clone)]
pub struct BuildRequest {
    pub runner_id: String,
    pub image: String,
    pub context: PathBuf,
    pub dockerfile: Option<PathBuf>,
    pub target: Option<String>,
    pub platform: Option<String>,
    pub build_args: BTreeMap<String, String>,
    pub labels: BTreeMap<String, String>,
}

impl BuildRequest {
    pub fn new(image: impl Into<String>, context: impl Into<PathBuf>) -> Self {
        Self {
            runner_id: Uuid::now_v7().to_string(),
            image: image.into(),
            context: context.into(),
            dockerfile: None,
            target: None,
            platform: None,
            build_args: BTreeMap::new(),
            labels: BTreeMap::new(),
        }
    }

    fn validate(&self) -> Result<(), BuilderError> {
        if self.image.trim().is_empty() {
            return Err(BuilderError::Invalid("image reference is empty".into()));
        }
        if !self.context.exists() {
            return Err(BuilderError::Invalid(format!(
                "build context {} does not exist",
                self.context.display()
            )));
        }
        Ok(())
    }

    /// Arguments shared by `docker build` and `podman build`.
    fn cli_args(&self) -> Vec<String> {
        let mut args = vec!["build".to_string(), "-t".to_string(), self.image.clone()];
        if let Some(dockerfile) = &self.dockerfile {
            args.push("-f".to_string());
            args.push(dockerfile.display().to_string());
        }
        if let Some(target) = &self.target {
            args.push("--target".to_string());
            args.push(target.clone());
        }
        if let Some(platform) = &self.platform {
            args.push("--platform".to_string());
            args.push(platform.clone());
        }
        for (key, value) in &self.build_args {
            args.push("--build-arg".to_string());
            args.push(format!("{key}={value}"));
        }
        for (key, value) in &self.labels {
            args.push("--label".to_string());
            args.push(format!("{key}={value}"));
        }
        args.push(self.context.display().to_string());
        args
    }
}

/// Build execution result.
#[derive(Debug, Clone)]
pub struct BuildResult {
    pub runner_id: String,
    pub image: String,
    pub log: String,
}

/// A build backend.
#[async_trait]
pub trait BuildBackend: Send + Sync {
    async fn build(&self, request: BuildRequest) -> Result<BuildResult, BuilderError>;
    fn kind(&self) -> &'static str;
}

/// Docker CLI backend.
pub struct DockerBackend {
    binary: String,
    tls_verify: bool,
}

impl DockerBackend {
    pub fn new(tls_verify: bool) -> Self {
        Self {
            binary: "docker".to_string(),
            tls_verify,
        }
    }
}

#[async_trait]
impl BuildBackend for DockerBackend {
    async fn build(&self, request: BuildRequest) -> Result<BuildResult, BuilderError> {
        request.validate()?;
        let args = request.cli_args();
        let output = run(&self.binary, &args, self.tls_verify).await?;
        Ok(BuildResult {
            runner_id: request.runner_id,
            image: request.image,
            log: output,
        })
    }

    fn kind(&self) -> &'static str {
        "docker"
    }
}

/// Podman CLI backend.
pub struct PodmanBackend {
    binary: String,
}

impl Default for PodmanBackend {
    fn default() -> Self {
        Self::new()
    }
}

impl PodmanBackend {
    pub fn new() -> Self {
        Self {
            binary: "podman".to_string(),
        }
    }
}

#[async_trait]
impl BuildBackend for PodmanBackend {
    async fn build(&self, request: BuildRequest) -> Result<BuildResult, BuilderError> {
        request.validate()?;
        let args = request.cli_args();
        let output = run(&self.binary, &args, false).await?;
        Ok(BuildResult {
            runner_id: request.runner_id,
            image: request.image,
            log: output,
        })
    }

    fn kind(&self) -> &'static str {
        "podman"
    }
}

/// Kubernetes Job backend. The job runs the configured builder image and
/// mounts the build context from a ConfigMap/PVC referenced by the request.
pub struct KubernetesBackend {
    kubeconfig: Option<PathBuf>,
    namespace: String,
}

impl KubernetesBackend {
    pub fn new(kubeconfig: Option<PathBuf>, namespace: impl Into<String>) -> Self {
        Self {
            kubeconfig,
            namespace: namespace.into(),
        }
    }

    fn job_manifest(&self, request: &BuildRequest, image: &str) -> String {
        let name = format!(
            "sigma-builder-{}",
            &request.runner_id[..8.min(request.runner_id.len())]
        );
        format!(
            r#"apiVersion: batch/v1
kind: Job
metadata:
  name: {name}
  namespace: {namespace}
spec:
  backoffLimit: 0
  template:
    spec:
      restartPolicy: Never
      containers:
        - name: builder
          image: {builder_image}
          args: ["build", "--image", "{target}", "--context", "/workspace"]
          volumeMounts:
            - name: workspace
              mountPath: /workspace
      volumes:
        - name: workspace
          persistentVolumeClaim:
            claimName: sigma-build-{name}
"#,
            namespace = self.namespace,
            builder_image = image,
            target = request.image,
        )
    }
}

#[async_trait]
impl BuildBackend for KubernetesBackend {
    async fn build(&self, request: BuildRequest) -> Result<BuildResult, BuilderError> {
        request.validate()?;
        let manifest = self.job_manifest(&request, &request.image);
        let mut command = Command::new("kubectl");
        command.arg("apply").arg("-f").arg("-");
        if let Some(kubeconfig) = &self.kubeconfig {
            command.arg("--kubeconfig").arg(kubeconfig);
        }
        command.arg("-n").arg(&self.namespace);
        command.stdin(std::process::Stdio::piped());
        let mut child = command.spawn().map_err(|source| BuilderError::Spawn {
            command: "kubectl apply".to_string(),
            source,
        })?;
        if let Some(mut stdin) = child.stdin.take() {
            use tokio::io::AsyncWriteExt;
            stdin
                .write_all(manifest.as_bytes())
                .await
                .map_err(|source| BuilderError::Spawn {
                    command: "kubectl apply".to_string(),
                    source,
                })?;
        }
        let output = child
            .wait_with_output()
            .await
            .map_err(|source| BuilderError::Spawn {
                command: "kubectl apply".to_string(),
                source,
            })?;
        if !output.status.success() {
            return Err(BuilderError::Failed {
                command: "kubectl apply".to_string(),
                message: String::from_utf8_lossy(&output.stderr).to_string(),
            });
        }
        Ok(BuildResult {
            runner_id: request.runner_id,
            image: request.image,
            log: String::from_utf8_lossy(&output.stdout).to_string(),
        })
    }

    fn kind(&self) -> &'static str {
        "kubernetes"
    }
}

async fn run(binary: &str, args: &[String], tls_verify: bool) -> Result<String, BuilderError> {
    let mut command = Command::new(binary);
    command.args(args);
    if !tls_verify {
        command.arg("--tls-verify=false");
    }
    let output = command
        .output()
        .await
        .map_err(|source| BuilderError::Spawn {
            command: format!("{binary} {}", args.join(" ")),
            source,
        })?;
    let stdout = String::from_utf8_lossy(&output.stdout).to_string();
    let stderr = String::from_utf8_lossy(&output.stderr).to_string();
    if !output.status.success() {
        return Err(BuilderError::Failed {
            command: format!("{binary} {}", args.join(" ")),
            message: stderr,
        });
    }
    Ok(stdout)
}

/// Select the configured backend.
pub fn from_config(config: &Config) -> Result<Arc<dyn BuildBackend>, BuilderError> {
    if !config.daemon.builder.enabled {
        return Err(BuilderError::Disabled);
    }
    match config.daemon.builder.kind.as_str() {
        "docker" => Ok(Arc::new(DockerBackend::new(
            config.daemon.builder.tls_verify,
        ))),
        "podman" => Ok(Arc::new(PodmanBackend::new())),
        "kubernetes" => Ok(Arc::new(KubernetesBackend::new(
            config
                .daemon
                .builder
                .kubernetes
                .kubeconfig
                .as_ref()
                .map(PathBuf::from),
            config.daemon.builder.kubernetes.namespace.clone(),
        ))),
        other => Err(BuilderError::Unsupported(other.to_string())),
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn builds_docker_arguments() {
        let mut request = BuildRequest::new("registry.local/library/app:latest", ".");
        request.target = Some("runtime".into());
        request.platform = Some("linux/amd64".into());
        request.build_args.insert("VERSION".into(), "1".into());
        let args = request.cli_args();
        assert_eq!(args[0], "build");
        assert!(args.contains(&"runtime".to_string()));
        assert!(args.contains(&"VERSION=1".to_string()));
        assert_eq!(args.last().unwrap(), ".");
    }

    #[test]
    fn rejects_missing_context() {
        let request = BuildRequest::new("app", "/does/not/exist");
        assert!(matches!(request.validate(), Err(BuilderError::Invalid(_))));
    }

    #[test]
    fn disabled_builder_is_reported() {
        let config = Config::default();
        assert!(matches!(from_config(&config), Err(BuilderError::Disabled)));
    }

    #[test]
    fn renders_kubernetes_job() {
        let backend = KubernetesBackend::new(None, "sigma-builder");
        let request = BuildRequest::new("registry.local/app:1", ".");
        let manifest = backend.job_manifest(&request, "builder:latest");
        assert!(manifest.contains("kind: Job"));
        assert!(manifest.contains("namespace: sigma-builder"));
        assert!(manifest.contains("builder:latest"));
    }
}
