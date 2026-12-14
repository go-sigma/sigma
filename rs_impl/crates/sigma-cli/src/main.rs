#[tokio::main]
async fn main() {
    if let Err(error) = sigma_cli::run().await {
        eprintln!("error: {error:#}");
        std::process::exit(1);
    }
}
