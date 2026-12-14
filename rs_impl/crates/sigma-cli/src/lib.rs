//! `sigma` command line entry points and the standalone `sigma-cli` client.

pub mod client;

use std::path::PathBuf;
use std::sync::Arc;

use anyhow::Context;
use axum::Router;
use axum::http::header;
use axum::routing::get;
use clap::{Args, Parser, Subcommand};
use sigma_builder::{BuildRequest, from_config as builder_from_config};
use sigma_config::Config;
use sigma_core::auth::TokenManager;
use sigma_core::consts::{DISTRIBUTION_PORT, SERVER_PORT, WEB_PORT, WORKER_PORT};
use sigma_distribution::DistributionState;
use sigma_telemetry::Telemetry;
use tokio_util::sync::CancellationToken;

/// Multi-command server binary.
#[derive(Debug, Parser)]
#[command(name = "sigma", version, about = "OCI artifact registry")]
pub struct Cli {
    /// Configuration file.
    #[arg(
        short = 'c',
        long,
        global = true,
        default_value = "/etc/sigma/config.yaml",
        env = "SIGMA_CONFIG_FILE"
    )]
    pub config: PathBuf,
    #[command(subcommand)]
    pub command: Command,
}

#[derive(Debug, Subcommand)]
pub enum Command {
    /// Run the API server.
    Server,
    /// Run the background worker.
    Worker,
    /// Serve only the built web UI.
    Web,
    /// Run an image build once.
    Builder(BuilderArgs),
    /// Run the OCI distribution service only.
    Distribution,
    /// Maintenance tools.
    Tools {
        #[command(subcommand)]
        command: ToolsCommand,
    },
}

#[derive(Debug, Args)]
pub struct BuilderArgs {
    #[arg(long)]
    pub image: String,
    #[arg(long, default_value = ".")]
    pub context: PathBuf,
    #[arg(long)]
    pub dockerfile: Option<PathBuf>,
    #[arg(long)]
    pub target: Option<String>,
    #[arg(long)]
    pub platform: Option<String>,
    /// `key=value` build arguments.
    #[arg(long = "build-arg")]
    pub build_args: Vec<String>,
}

#[derive(Debug, Subcommand)]
pub enum ToolsCommand {
    /// Parse and validate the configuration.
    CheckConfig,
    /// Apply the embedded schema to the configured database.
    Migrate,
    /// Print a base64 encoded random JWT secret.
    GenerateSecret,
    /// Print the binary version.
    Version,
}

/// Parse arguments and dispatch.
pub async fn run() -> anyhow::Result<()> {
    let cli = Cli::parse();
    match cli.command {
        Command::Server => run_server(cli.config).await,
        Command::Worker => run_worker(cli.config).await,
        Command::Web => run_web(cli.config).await,
        Command::Builder(args) => run_builder(cli.config, args).await,
        Command::Distribution => run_distribution(cli.config).await,
        Command::Tools { command } => run_tools(cli.config, command).await,
    }
}

fn load_config(path: &PathBuf) -> anyhow::Result<Config> {
    Config::load(path).with_context(|| format!("load configuration {}", path.display()))
}

async fn run_server(path: PathBuf) -> anyhow::Result<()> {
    let config = load_config(&path)?;
    let telemetry = Arc::new(Telemetry::init(&config));
    let state = sigma_api::bootstrap(config.clone()).await?;
    let distribution = DistributionState::new(
        Arc::new(config.clone()),
        state.db.clone(),
        state.storage.clone(),
        state.tokens.clone(),
    );
    let app = sigma_api::router(state).merge(sigma_distribution::router(distribution));
    let app = if sigma_web::enabled(&config) {
        app.merge(sigma_web::router(&config))
    } else {
        app
    };
    let app = with_metrics(app, telemetry);
    if config.http.tls.enabled {
        tracing::warn!(
            "http.tls.enabled is set but this build serves plain HTTP; terminate TLS in the gateway"
        );
    }
    serve(app, SERVER_PORT).await
}

async fn run_worker(path: PathBuf) -> anyhow::Result<()> {
    let config = load_config(&path)?;
    let telemetry = Arc::new(Telemetry::init(&config));
    let state = sigma_api::bootstrap(config.clone()).await?;
    let cancel = CancellationToken::new();
    let scheduler = tokio::spawn(state.gc.clone().scheduler_loop(cancel.clone()));
    let app = with_metrics(
        Router::new().route("/healthz", get(|| async { "ok" })),
        telemetry,
    );
    let result = serve(app, WORKER_PORT).await;
    cancel.cancel();
    let _ = scheduler.await;
    result
}

async fn run_web(path: PathBuf) -> anyhow::Result<()> {
    let config = load_config(&path)?;
    Telemetry::init(&config);
    if !sigma_web::enabled(&config) {
        anyhow::bail!("http.static.enabled is false, nothing to serve");
    }
    serve(sigma_web::router(&config), WEB_PORT).await
}

async fn run_distribution(path: PathBuf) -> anyhow::Result<()> {
    let config = load_config(&path)?;
    let telemetry = Arc::new(Telemetry::init(&config));
    let state = sigma_api::bootstrap(config.clone()).await?;
    let distribution = DistributionState::new(
        Arc::new(config.clone()),
        state.db.clone(),
        state.storage.clone(),
        state.tokens.clone(),
    );
    let app = with_metrics(sigma_distribution::router(distribution), telemetry);
    serve(app, DISTRIBUTION_PORT).await
}

async fn run_builder(path: PathBuf, args: BuilderArgs) -> anyhow::Result<()> {
    let config = load_config(&path)?;
    let backend = builder_from_config(&config).map_err(|error| anyhow::anyhow!(error))?;
    let mut request = BuildRequest::new(args.image, args.context);
    request.dockerfile = args.dockerfile;
    request.target = args.target;
    request.platform = args.platform;
    for argument in args.build_args {
        let (key, value) = argument
            .split_once('=')
            .ok_or_else(|| anyhow::anyhow!("--build-arg expects key=value"))?;
        request
            .build_args
            .insert(key.to_string(), value.to_string());
    }
    let result = backend
        .build(request)
        .await
        .map_err(|error| anyhow::anyhow!(error))?;
    print!("{}", result.log);
    println!("built {}", result.image);
    Ok(())
}

async fn run_tools(path: PathBuf, command: ToolsCommand) -> anyhow::Result<()> {
    match command {
        ToolsCommand::CheckConfig => {
            let config = load_config(&path)?;
            config.validate()?;
            println!("configuration is valid");
        }
        ToolsCommand::Migrate => {
            let config = load_config(&path)?;
            let db = sigma_dal::Db::connect(&config).await?;
            db.migrate().await?;
            println!("database schema applied to {}", db.path().display());
        }
        ToolsCommand::GenerateSecret => {
            use base64::Engine;
            let secret = TokenManager::random_secret();
            println!(
                "{}",
                base64::engine::general_purpose::STANDARD.encode(secret)
            );
        }
        ToolsCommand::Version => {
            println!("{}", sigma_core::consts::VERSION);
        }
    }
    Ok(())
}

fn with_metrics(app: Router, telemetry: Arc<Telemetry>) -> Router {
    app.route(
        "/metrics",
        get(move || {
            let telemetry = telemetry.clone();
            async move {
                (
                    [(header::CONTENT_TYPE, "text/plain; version=0.0.4")],
                    telemetry.render(),
                )
            }
        }),
    )
}

/// Serve until Ctrl-C or SIGTERM.
async fn serve(app: Router, port: u16) -> anyhow::Result<()> {
    let listener = tokio::net::TcpListener::bind(("0.0.0.0", port))
        .await
        .with_context(|| format!("bind port {port}"))?;
    tracing::info!(port, "listening");
    axum::serve(listener, app)
        .with_graceful_shutdown(shutdown_signal())
        .await
        .context("serve")?;
    tracing::info!(port, "stopped");
    Ok(())
}

async fn shutdown_signal() {
    let ctrl_c = async {
        let _ = tokio::signal::ctrl_c().await;
    };
    #[cfg(unix)]
    let terminate = async {
        if let Ok(mut signal) =
            tokio::signal::unix::signal(tokio::signal::unix::SignalKind::terminate())
        {
            signal.recv().await;
        }
    };
    #[cfg(not(unix))]
    let terminate = std::future::pending::<()>();
    tokio::select! {
        _ = ctrl_c => {},
        _ = terminate => {},
    }
}
