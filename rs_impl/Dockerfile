# Multi-stage build for the Rust implementation.
# Build from this directory: docker build -t sigma-rs .

FROM rust:1-slim AS build
WORKDIR /src
RUN apt-get update \
    && apt-get install -y --no-install-recommends pkg-config libssl-dev \
    && rm -rf /var/lib/apt/lists/*
COPY Cargo.toml Cargo.lock ./
COPY crates ./crates
COPY migrations ./migrations
RUN cargo build --release --bin sigma --bin sigma-cli

FROM debian:bookworm-slim
RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates \
    && rm -rf /var/lib/apt/lists/* \
    && mkdir -p /var/lib/sigma /app
COPY --from=build /src/target/release/sigma /usr/local/bin/sigma
COPY --from=build /src/target/release/sigma-cli /usr/local/bin/sigma-cli
COPY config /etc/sigma
# Drop the local development config; the image uses /var/lib/sigma paths.
RUN rm -f /etc/sigma/config-dev.yaml
EXPOSE 3000 3001 3002 8080
ENTRYPOINT ["sigma"]
CMD ["server", "-c", "/etc/sigma/config.yaml"]
