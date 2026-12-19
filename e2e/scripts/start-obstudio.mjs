// Starts the locally built obstudio binary with an isolated HOME so e2e runs
// never read or write the developer's ~/.obstudio state.
import { spawn } from "node:child_process";
import { existsSync, mkdirSync, rmSync, writeFileSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const here = path.dirname(fileURLToPath(import.meta.url));
const e2eDir = path.dirname(here);
const binary = process.env.OBSTUDIO_BINARY ?? path.resolve(e2eDir, "..", "build", process.platform === "win32" ? "obstudio.exe" : "obstudio");
const home = path.join(e2eDir, ".obstudio-home");

if (!existsSync(binary)) {
  console.error(`obstudio binary not found at ${binary}; run \`make build\` first or set OBSTUDIO_BINARY`);
  process.exit(1);
}

rmSync(home, { recursive: true, force: true });
mkdirSync(path.join(home, ".obstudio"), { recursive: true });
writeFileSync(path.join(home, ".obstudio", "config.yaml"), "telemetry:\n  enabled: false\n");

const child = spawn(binary, [], {
  stdio: "inherit",
  env: {
    ...process.env,
    HOME: home,
    USERPROFILE: home,
    XDG_CONFIG_HOME: path.join(home, ".config"),
    XDG_DATA_HOME: path.join(home, ".local", "share"),
    HOST: "127.0.0.1",
    OBSTUDIO_PORT: process.env.E2E_OBSTUDIO_PORT ?? "27900",
    OTLP_HTTP_PORT: process.env.E2E_OTLP_HTTP_PORT ?? "24318",
    OTLP_GRPC_PORT: process.env.E2E_OTLP_GRPC_PORT ?? "24317",
  },
});

for (const signal of ["SIGINT", "SIGTERM"]) {
  process.on(signal, () => child.kill(signal));
}
child.on("exit", (code, signal) => process.exit(code ?? (signal ? 1 : 0)));
