import { expect, test } from "@playwright/test";
import { clearTelemetry, sendTrace, uniqueSuffix } from "../otlp";

test("Validation tab runs the bundled Weaver validator against live telemetry", async ({ page, request }) => {
  test.setTimeout(180_000);
  await clearTelemetry(request);
  await sendTrace(request, { service: `e2e-validate-${uniqueSuffix()}`, operation: "POST /checkout", childOperation: "SELECT orders" });

  await page.goto("/");
  await page.getByRole("tab", { name: /^Validation/ }).click();
  await expect(page.getByText("Validation has not been run yet.")).toBeVisible();
  await page.getByRole("button", { name: "Validate", exact: true }).click();

  let status: { status: string; message?: string; hasResult?: boolean } = { status: "running" };
  await expect
    .poll(
      async () => {
        status = await (await request.get("/api/query/validation/status")).json();
        return status.status;
      },
      { timeout: 150_000, intervals: [1_000] },
    )
    .not.toBe("running");
  expect(status.status, status.message).toBe("ready");
  expect(status.hasResult).toBe(true);
  await expect(page.getByRole("button", { name: "Re-validate" })).toBeVisible();
});
