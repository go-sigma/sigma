//! Logging and metrics initialization.
//!
//! Tracing uses the same JSON-friendly field names as the Go implementation.
//! Metrics are exposed through the Prometheus recorder installed once per
//! process and rendered on `/metrics`.
//!
//! OTLP export is intentionally not linked into this scaffold: the tracing
//! layer is in place, and wiring the exporter only requires the
//! `opentelemetry-otlp` dependency plus the endpoint/protocol keys already
//! present in [`sigma_config::TraceConfig`].

use sigma_config::Config;
use tracing_subscriber::EnvFilter;

/// Handle returned by [`init`]; keeps process-wide telemetry alive.
pub struct Telemetry {
    prometheus: Option<metrics_exporter_prometheus::PrometheusHandle>,
}

impl Telemetry {
    /// Install the tracing subscriber and the Prometheus recorder.
    pub fn init(config: &Config) -> Self {
        init_tracing(&config.log.level);
        if config.trace.enabled {
            tracing::warn!(
                endpoint = %config.trace.endpoint,
                protocol = %config.trace.protocol,
                "OTLP export requested but not linked in this build"
            );
        }
        let prometheus = metrics_exporter_prometheus::PrometheusBuilder::new()
            .install_recorder()
            .map_err(|error| {
                tracing::warn!(%error, "prometheus recorder already installed");
                error
            })
            .ok();
        Self { prometheus }
    }

    /// Render the current Prometheus exposition text.
    pub fn render(&self) -> String {
        self.prometheus
            .as_ref()
            .map(metrics_exporter_prometheus::PrometheusHandle::render)
            .unwrap_or_default()
    }
}

/// Install a text tracing subscriber exactly once.
pub fn init_tracing(level: &str) {
    let filter = EnvFilter::try_new(level).unwrap_or_else(|_| EnvFilter::new("info"));
    let _ = tracing_subscriber::fmt()
        .with_env_filter(filter)
        .with_target(true)
        .with_level(true)
        .try_init();
}
