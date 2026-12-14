#[tokio::main]
async fn main() {
    if let Err(error) = sigma_cli::client::run().await {
        eprintln!("error: {error:#}");
        std::process::exit(1);
    }
}
