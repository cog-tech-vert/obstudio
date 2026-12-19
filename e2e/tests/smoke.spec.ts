import { expect, test } from "@playwright/test";
import { clearTelemetry, sendCounter, sendLog, sendTrace, uniqueSuffix } from "../otlp";
import { otlpGrpcPort, otlpHttpPort, restPort } from "../ports";

test.beforeEach(async ({ request }) => {
  await clearTelemetry(request);
});

test("health endpoint reports the configured REST, MCP, and OTLP endpoints", async ({ request }) => {
  const res = await request.get("/api/health");
  expect(res.ok()).toBeTruthy();
  const health = await res.json();
  expect(health.kind).toBe("obstudio");
  expect(health.endpoints).toMatchObject({
    rest: `http://127.0.0.1:${restPort}`,
    mcp: `http://127.0.0.1:${restPort}/mcp`,
    otlpHttp: `http://127.0.0.1:${otlpHttpPort}`,
    otlpGrpc: `127.0.0.1:${otlpGrpcPort}`,
  });
});

test("UI renders every top-level section tab", async ({ page }) => {
  await page.goto("/");
  const tabs = page.getByRole("tablist", { name: "Splunk Observability Studio sections" });
  for (const name of ["Overview", "Metrics", "Traces", "Logs", "Services", "Validation", "Instrumentation", "Dashboards", "Splunk", "Config"]) {
    await expect(tabs.getByRole("tab", { name: new RegExp(`^${name}`) })).toBeVisible();
  }
});

test("OTLP traces appear in the Traces tab and open a waterfall", async ({ page, request }) => {
  const service = `e2e-checkout-${uniqueSuffix()}`;
  await sendTrace(request, { service, operation: "POST /checkout", childOperation: "SELECT orders", error: true });

  await page.goto("/");
  await page.getByRole("tab", { name: /^Traces/ }).click();
  const panel = page.getByRole("tabpanel", { name: "Traces" });
  const row = panel.getByRole("button").filter({ hasText: service });
  await expect(row).toBeVisible();
  await expect(row).toContainText("POST /checkout");
  await expect(row).toContainText(/error/i);

  await row.click();
  await expect(page.getByLabel(new RegExp(`^SELECT orders \u2014 ${service}`))).toBeVisible();
});

test("OTLP logs appear in the Logs tab with severity", async ({ page, request }) => {
  const service = `e2e-logs-${uniqueSuffix()}`;
  const body = `payment declined for order ${uniqueSuffix()}`;
  await sendLog(request, { service, body, severity: "ERROR" });

  await page.goto("/");
  await page.getByRole("tab", { name: /^Logs/ }).click();
  const row = page.getByRole("tabpanel", { name: "Logs" }).getByRole("button").filter({ hasText: body });
  await expect(row).toBeVisible();
  await expect(row).toContainText(service);
  await expect(row).toContainText("ERROR");
});

test("OTLP metrics appear in the Metrics tab", async ({ page, request }) => {
  const service = `e2e-metrics-${uniqueSuffix()}`;
  const name = `e2e.orders.placed.${uniqueSuffix()}`;
  await sendCounter(request, { service, name, value: 42 });

  await page.goto("/");
  await page.getByRole("tab", { name: /^Metrics/ }).click();
  const row = page.getByRole("tabpanel", { name: "Metrics" }).getByRole("button").filter({ hasText: name });
  await expect(row).toBeVisible();
  await expect(row).toContainText(service);
});

test("Services tab aggregates trace counts and errors per service", async ({ page, request }) => {
  const service = `e2e-svc-${uniqueSuffix()}`;
  await sendTrace(request, { service, operation: "POST /checkout", childOperation: "SELECT orders", error: true });
  await sendTrace(request, { service, operation: "POST /checkout", childOperation: "SELECT orders" });

  await page.goto("/");
  await expect(page.getByRole("tab", { name: /^Services/ })).toHaveAccessibleName(/1 service/);
  await page.getByRole("tab", { name: /^Services/ }).click();
  const row = page.getByRole("tabpanel", { name: "Services" }).locator(".services-table__row").filter({ hasText: service });
  await expect(row).toBeVisible();
  // Columns: service, traces, spans, errors, error rate (errors / spans).
  await expect(row.locator(":scope > *")).toHaveText([service, "2", "4", "1", "25.0%", /ms$/, /ms$/, /ms$/]);
});
