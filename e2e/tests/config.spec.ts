import { readFileSync } from "node:fs";
import path from "node:path";
import { expect, test } from "@playwright/test";

const configPath = path.join(__dirname, "..", ".obstudio-home", ".obstudio", "config.yaml");

test("Config tab saves an edited value to ~/.obstudio/config.yaml and keeps it after reload", async ({ page }) => {
  const realm = `us${Date.now() % 10}`;
  await page.goto("/");
  await page.getByRole("tab", { name: "Config" }).click();
  const field = page.getByRole("textbox", { name: "Realm" });
  await field.fill(realm);
  await expect(page.locator(".config-field").filter({ has: field }).getByRole("status")).toHaveText("Saved");
  await expect.poll(() => readFileSync(configPath, "utf8")).toMatch(new RegExp(`realm: "?${realm}"?`));

  await page.reload();
  await page.getByRole("tab", { name: "Config" }).click();
  await expect(page.getByRole("textbox", { name: "Realm" })).toHaveValue(realm);
});

test("Config tab reflects the isolated e2e config (telemetry disabled)", async ({ page }) => {
  await page.goto("/");
  await page.getByRole("tab", { name: "Config" }).click();
  await expect(page.getByRole("switch", { name: "Send pseudonymous usage data" })).not.toBeChecked();
  await expect(page.locator(".config-problems")).toHaveCount(0);

  await page.getByRole("tab", { name: /^Traces/ }).click();
  await expect(page.getByRole("button", { name: "Config problem" })).toHaveCount(0);
});
