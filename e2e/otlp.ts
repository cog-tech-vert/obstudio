import { randomBytes } from "node:crypto";
import { expect, type APIRequestContext } from "@playwright/test";
import { baseURL, otlpURL } from "./ports";

const hex = (bytes: number) => randomBytes(bytes).toString("hex");
const nowNanos = () => BigInt(Date.now()) * 1_000_000n;
const attr = (key: string, value: string) => ({ key, value: { stringValue: value } });
const resource = (service: string) => ({ attributes: [attr("service.name", service)] });

export function uniqueSuffix(): string {
  return hex(3);
}

export async function clearTelemetry(request: APIRequestContext): Promise<void> {
  const res = await request.delete(`${baseURL}/api/data`);
  expect(res.ok(), await res.text()).toBeTruthy();
}

async function post(request: APIRequestContext, signal: "traces" | "metrics" | "logs", body: unknown): Promise<void> {
  const res = await request.post(`${otlpURL}/v1/${signal}`, { data: body, headers: { "Content-Type": "application/json" } });
  expect(res.ok(), `${signal}: ${res.status()} ${await res.text()}`).toBeTruthy();
}

export async function sendTrace(
  request: APIRequestContext,
  opts: { service: string; operation: string; childOperation: string; error?: boolean },
): Promise<string> {
  const traceId = hex(16);
  const rootId = hex(8);
  const end = nowNanos();
  const start = end - 120_000_000n;
  await post(request, "traces", {
    resourceSpans: [
      {
        resource: resource(opts.service),
        scopeSpans: [
          {
            scope: { name: "obstudio-e2e" },
            spans: [
              {
                traceId,
                spanId: rootId,
                name: opts.operation,
                kind: 2,
                startTimeUnixNano: start.toString(),
                endTimeUnixNano: end.toString(),
                attributes: [attr("http.request.method", "POST"), attr("http.route", "/checkout")],
                status: opts.error ? { code: 2, message: "payment declined" } : { code: 1 },
              },
              {
                traceId,
                spanId: hex(8),
                parentSpanId: rootId,
                name: opts.childOperation,
                kind: 3,
                startTimeUnixNano: (start + 10_000_000n).toString(),
                endTimeUnixNano: (end - 10_000_000n).toString(),
                attributes: [attr("db.system.name", "postgresql")],
                status: { code: 0 },
              },
            ],
          },
        ],
      },
    ],
  });
  return traceId;
}

export async function sendLog(request: APIRequestContext, opts: { service: string; body: string; severity: "INFO" | "ERROR" }) {
  await post(request, "logs", {
    resourceLogs: [
      {
        resource: resource(opts.service),
        scopeLogs: [
          {
            scope: { name: "obstudio-e2e" },
            logRecords: [
              {
                timeUnixNano: nowNanos().toString(),
                severityNumber: opts.severity === "ERROR" ? 17 : 9,
                severityText: opts.severity,
                body: { stringValue: opts.body },
              },
            ],
          },
        ],
      },
    ],
  });
}

export async function sendCounter(request: APIRequestContext, opts: { service: string; name: string; value: number }) {
  const now = nowNanos();
  await post(request, "metrics", {
    resourceMetrics: [
      {
        resource: resource(opts.service),
        scopeMetrics: [
          {
            scope: { name: "obstudio-e2e" },
            metrics: [
              {
                name: opts.name,
                description: "Orders placed during the e2e run",
                unit: "{order}",
                sum: {
                  aggregationTemporality: 2,
                  isMonotonic: true,
                  dataPoints: [
                    {
                      startTimeUnixNano: (now - 60_000_000_000n).toString(),
                      timeUnixNano: now.toString(),
                      asInt: String(opts.value),
                    },
                  ],
                },
              },
            ],
          },
        ],
      },
    ],
  });
}
