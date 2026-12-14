//! Webhook delivery with bounded retries.

use serde_json::Value;

use crate::DaemonError;

/// Deliver a JSON payload to a webhook endpoint.
///
/// Retries use exponential backoff starting at 200 ms. Delivery is best
/// effort; callers persist the outcome in `webhook_logs`.
pub async fn deliver(
    client: &reqwest::Client,
    url: &str,
    payload: &Value,
    headers: &[(String, String)],
    attempts: u32,
) -> Result<(), DaemonError> {
    let mut delay = std::time::Duration::from_millis(200);
    let attempts = attempts.max(1);
    let mut last_error = String::new();
    for attempt in 0..attempts {
        let mut request = client.post(url).json(payload);
        for (name, value) in headers {
            request = request.header(name, value);
        }
        match request.send().await {
            Ok(response) if response.status().is_success() => return Ok(()),
            Ok(response) => {
                last_error = format!("upstream returned {}", response.status());
            }
            Err(error) => {
                last_error = error.to_string();
            }
        }
        if attempt + 1 < attempts {
            tokio::time::sleep(delay).await;
            delay = (delay * 2).min(std::time::Duration::from_secs(30));
        }
    }
    Err(DaemonError::Invalid(format!(
        "webhook {url} failed after {attempts} attempts: {last_error}"
    )))
}
