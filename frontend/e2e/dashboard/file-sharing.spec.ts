import { test, expect } from "@playwright/test";
import { mockDashboard } from "./fixtures";
import type { FileShare } from "../../src/lib/shares";

for (const width of [320, 1440]) {
  test(`creates, copies and revokes a confirmed Funnel link at ${width}px`, async ({
    page,
    context,
  }) => {
    await mockDashboard(page);
    await context.grantPermissions(["clipboard-read", "clipboard-write"]);
    await page.setViewportSize({ width, height: 900 });
    const url = "https://node.example.ts.net:10000/download/" + "a".repeat(98);
    const id = "b".repeat(32);
    let links: FileShare[] = [];
    let creates = 0;
    await page.route(/\/api\/v1\/shares(?:\/[a-f0-9]+)?$/, async (route) => {
      switch (route.request().method()) {
        case "GET":
          await route.fulfill({ json: { ready: true, shares: links } });
          break;
        case "POST":
          creates++;
          expect(route.request().postDataJSON()).toEqual({
            path: "/documents/example.txt",
            version: "a".repeat(64),
            expiresIn: 900,
          });
          links = [
            {
              id,
              url,
              name: "example.txt",
              size: 42,
              expiresAt: new Date(Date.now() + 900000).toISOString(),
            },
          ];
          await route.fulfill({ status: 201, json: links[0] });
          break;
        case "DELETE":
          expect(route.request().url()).toMatch(new RegExp(`/shares/${id}$`));
          links = [];
          await route.fulfill({ json: { ok: true } });
          break;
      }
    });
    await page.goto("/");
    if (width === 320) {
      await page
        .getByRole("button", { name: "Open navigation", exact: true })
        .click();
    }
    await page
      .getByRole("button", { name: "File sharing", exact: true })
      .click();
    await page.getByRole("button", { name: "documents", exact: true }).click();
    await page.getByRole("button", { name: /example\.txt/ }).click();
    await page.getByLabel("Expires after").selectOption("900");
    await page
      .getByRole("button", { name: "Create public link", exact: true })
      .click();
    await expect(
      page.getByText("Create a public file link?", { exact: true }),
    ).toBeVisible();
    expect(creates).toBe(0);
    await page.getByRole("button", { name: "Cancel", exact: true }).click();
    expect(creates).toBe(0);
    await page
      .getByRole("button", { name: "Create public link", exact: true })
      .click();
    await page
      .getByRole("alertdialog")
      .getByRole("button", { name: "Create public link", exact: true })
      .click();
    await expect(page.getByLabel("Public link for example.txt")).toHaveValue(
      url,
    );
    await page.getByRole("button", { name: "Copy link", exact: true }).click();
    await expect(page.getByText("Link copied.", { exact: true })).toBeVisible();
    expect(await page.evaluate(() => navigator.clipboard.readText())).toBe(url);
    expect(
      await page
        .locator(".shares-view")
        .evaluate((el) => el.scrollWidth <= el.clientWidth),
    ).toBe(true);
    await page.getByRole("button", { name: "Revoke", exact: true }).click();
    await page
      .getByRole("alertdialog")
      .getByRole("button", { name: "Revoke link", exact: true })
      .click();
    await expect(
      page.getByText("No active links.", { exact: true }),
    ).toBeVisible();
  });
}

test("opens File sharing from a file preview and surfaces unavailable Funnel", async ({
  page,
}) => {
  await mockDashboard(page);
  await page.route("**/api/v1/shares", (route) =>
    route.fulfill({
      json: {
        ready: false,
        reason: "No permitted Funnel port is free.",
        shares: [],
      },
    }),
  );
  await page.goto("/");
  await page.getByRole("button", { name: "Files", exact: true }).click();
  await page
    .getByRole("button", { name: "View file: example.txt", exact: true })
    .click();
  await page
    .getByRole("button", { name: "Share with Funnel", exact: true })
    .click();
  await expect(
    page.getByRole("heading", { name: "File sharing" }),
  ).toBeVisible();
  await expect(
    page.getByText("No permitted Funnel port is free."),
  ).toBeVisible();
  await expect(page.getByText("/example.txt · 42 B")).toBeVisible();
  await expect(
    page.getByRole("button", { name: "Create public link", exact: true }),
  ).toBeDisabled();
});

test("non-admin deep link has no access to the Funnel API", async ({
  page,
}) => {
  const fixtures = await mockDashboard(page, "healthy", "viewer");
  await page.goto("/?view=shares");
  await expect(
    page.getByText(
      "Administrator access is required to manage public file links.",
    ),
  ).toBeVisible();
  await expect(
    page.getByRole("button", { name: "File sharing", exact: true }),
  ).toHaveCount(0);
  expect(fixtures.requests.some((request) => request.includes("/shares"))).toBe(
    false,
  );
});
