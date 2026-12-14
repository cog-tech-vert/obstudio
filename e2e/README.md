# Browser e2e tests

Playwright tests that start the built `build/obstudio` binary on isolated ports
with an isolated `HOME`, send OTLP telemetry to it, and drive the Telemetry
Explorer UI in Chromium.

```sh
make test-e2e        # builds the binary, installs deps and Chromium, runs the suite
```

Or, after `make build`:

```sh
cd e2e
npm ci
npx playwright install chromium
npx playwright test
```

Ports default to UI `27900`, OTLP HTTP `24318`, and OTLP gRPC `24317`; override
them with `E2E_OBSTUDIO_PORT`, `E2E_OTLP_HTTP_PORT`, and `E2E_OTLP_GRPC_PORT`.
Set `OBSTUDIO_BINARY` to test a different binary.

The Validation test runs the bundled Weaver binary, which needs glibc 2.38 or
newer on Linux (for example Ubuntu 24.04).
