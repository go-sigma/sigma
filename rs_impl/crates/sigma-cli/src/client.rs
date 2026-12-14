//! Standalone `sigma-cli` client for the JSON API.

use anyhow::Context;
use clap::{Parser, Subcommand};
use reqwest::Method;
use serde_json::{Value, json};

/// sigma API client.
#[derive(Debug, Parser)]
#[command(name = "sigma-cli", version, about = "sigma registry API client")]
pub struct ClientCli {
    #[arg(
        long,
        env = "SIGMA_ENDPOINT",
        default_value = "http://127.0.0.1:3000",
        global = true
    )]
    pub endpoint: String,
    #[arg(long, env = "SIGMA_USERNAME", global = true)]
    pub username: Option<String>,
    #[arg(long, env = "SIGMA_PASSWORD", global = true)]
    pub password: Option<String>,
    #[arg(long, env = "SIGMA_TOKEN", global = true)]
    pub token: Option<String>,
    #[command(subcommand)]
    pub command: ClientCommand,
}

#[derive(Debug, Subcommand, Clone)]
pub enum ClientCommand {
    /// Print the server version.
    Version,
    /// Exchange credentials for a token.
    Login { username: String, password: String },
    /// Namespace operations.
    Namespace {
        #[command(subcommand)]
        command: NamespaceCommand,
    },
    /// Repository operations.
    Repository {
        #[command(subcommand)]
        command: RepositoryCommand,
    },
    /// Tag operations.
    Tag {
        #[command(subcommand)]
        command: TagCommand,
    },
    /// List daemon GC tasks.
    Daemon {
        #[arg(long)]
        namespace_id: Option<String>,
    },
}

#[derive(Debug, Subcommand, Clone)]
pub enum NamespaceCommand {
    List,
    Create { name: String },
    Get { namespace_id: String },
    Delete { namespace_id: String },
}

#[derive(Debug, Subcommand, Clone)]
pub enum RepositoryCommand {
    List {
        namespace_id: String,
        #[arg(long)]
        name: Option<String>,
    },
}

#[derive(Debug, Subcommand, Clone)]
pub enum TagCommand {
    List {
        namespace_id: String,
        repository_id: String,
    },
}

struct Client {
    cli: ClientCli,
    http: reqwest::Client,
}

impl Client {
    fn new(cli: ClientCli) -> Self {
        Self {
            cli,
            http: reqwest::Client::new(),
        }
    }

    fn url(&self, path: &str) -> String {
        format!("{}{}", self.cli.endpoint.trim_end_matches('/'), path)
    }

    fn request(&self, method: Method, path: &str) -> reqwest::RequestBuilder {
        let request = self.http.request(method, self.url(path));
        if let Some(token) = &self.cli.token {
            return request.bearer_auth(token);
        }
        if let (Some(username), Some(password)) = (&self.cli.username, &self.cli.password) {
            return request.basic_auth(username, Some(password));
        }
        request
    }

    async fn send(&self, method: Method, path: &str, body: Option<Value>) -> anyhow::Result<Value> {
        let mut request = self.request(method, path);
        if let Some(body) = body {
            request = request.json(&body);
        }
        let response = request
            .send()
            .await
            .with_context(|| format!("request {}", self.url(path)))?;
        let status = response.status();
        let text = response.text().await.unwrap_or_default();
        if !status.is_success() {
            anyhow::bail!("HTTP {status}: {text}");
        }
        if text.trim().is_empty() {
            return Ok(Value::Null);
        }
        serde_json::from_str(&text).or_else(|_| Ok(Value::String(text)))
    }

    async fn dispatch(self, command: ClientCommand) -> anyhow::Result<()> {
        let value = match command {
            ClientCommand::Version => {
                self.send(Method::GET, "/api/v1/systems/version", None)
                    .await?
            }
            ClientCommand::Login { username, password } => {
                self.send(
                    Method::POST,
                    "/api/v1/users/login",
                    Some(json!({"username": username, "password": password})),
                )
                .await?
            }
            ClientCommand::Namespace { command } => match command {
                NamespaceCommand::List => {
                    self.send(Method::GET, "/api/v1/namespaces/", None).await?
                }
                NamespaceCommand::Create { name } => {
                    self.send(
                        Method::POST,
                        "/api/v1/namespaces/",
                        Some(json!({ "name": name })),
                    )
                    .await?
                }
                NamespaceCommand::Get { namespace_id } => {
                    self.send(
                        Method::GET,
                        &format!("/api/v1/namespaces/{namespace_id}"),
                        None,
                    )
                    .await?
                }
                NamespaceCommand::Delete { namespace_id } => {
                    self.send(
                        Method::DELETE,
                        &format!("/api/v1/namespaces/{namespace_id}"),
                        None,
                    )
                    .await?
                }
            },
            ClientCommand::Repository { command } => match command {
                RepositoryCommand::List { namespace_id, name } => {
                    let query = name
                        .map(|name| format!("?name={}", urlencode(&name)))
                        .unwrap_or_default();
                    self.send(
                        Method::GET,
                        &format!("/api/v1/namespaces/{namespace_id}/repositories/{query}"),
                        None,
                    )
                    .await?
                }
            },
            ClientCommand::Tag { command } => match command {
                TagCommand::List {
                    namespace_id,
                    repository_id,
                } => {
                    self.send(
                        Method::GET,
                        &format!(
                            "/api/v1/namespaces/{namespace_id}/repositories/{repository_id}/tags/"
                        ),
                        None,
                    )
                    .await?
                }
            },
            ClientCommand::Daemon { namespace_id } => {
                let query = namespace_id
                    .map(|id| format!("?namespace_id={}", urlencode(&id)))
                    .unwrap_or_default();
                self.send(Method::GET, &format!("/api/v1/daemons/{query}"), None)
                    .await?
            }
        };
        println!("{}", serde_json::to_string_pretty(&value)?);
        Ok(())
    }
}

fn urlencode(value: &str) -> String {
    value
        .bytes()
        .map(|byte| {
            if byte.is_ascii_alphanumeric() || matches!(byte, b'-' | b'_' | b'.' | b'~') {
                (byte as char).to_string()
            } else {
                format!("%{byte:02X}")
            }
        })
        .collect()
}

/// Parse arguments and run one API call.
pub async fn run() -> anyhow::Result<()> {
    let cli = ClientCli::parse();
    let command = cli.command.clone();
    Client::new(cli).dispatch(command).await
}
