import { expect, test } from "@playwright/test";
import { mockDashboard } from "./fixtures";
import type { HostProcess, ProcessSnapshot } from "../../src/lib/processes";
import type { DiskUsageBranch } from "../../src/lib/storage-usage";

test("sorts, filters and groups Linux processes, and pauses live sampling", async ({
  page,
}) => {
  await mockDashboard(page, "healthy", "operator");
  const defaultProcess: HostProcess = {
    pid: 1,
    parentPid: 0,
    startTicks: "1",
    name: "systemd",
    state: "S",
    user: "root",
    threads: 1,
    cpuPercent: 0,
    memoryPercent: 1,
    memoryBytes: 16 * 1024 ** 2,
  };
  const sample: ProcessSnapshot = {
    timestamp: new Date().toISOString(),
    intervalMillis: 1000,
    cpuPercent: 30,
    memory: null,
    partial: false,
    processes: [
      defaultProcess,
      {
        ...defaultProcess,
        pid: 28,
        parentPid: 1,
        name: "encode",
        state: "R",
        user: "video",
        cpuPercent: 25,
        memoryBytes: 8 * 1024 ** 2,
      },
      {
        ...defaultProcess,
        pid: 92,
        parentPid: 1,
        name: "database",
        cpuPercent: null,
        memoryBytes: 512 * 1024 ** 2,
      },
    ],
  };
  let samples = 0;
  await page.route(/\/api\/v1\/monitoring\/processes$/, (route) => {
    samples++;
    return route.fulfill({ json: sample });
  });
  await page.goto("/");
  await page.getByRole("button", { name: "Monitoring", exact: true }).click();
  await page.getByRole("button", { name: "Processes", exact: true }).click();
  const body = page.getByRole("table").locator("tbody");
  await expect(body.locator(".process-name")).toHaveText([
    "encode",
    "systemd",
    "database",
  ]);
  await page.getByRole("button", { name: "Memory", exact: true }).click();
  await expect(body.locator(".process-name")).toHaveText([
    "database",
    "systemd",
    "encode",
  ]);
  const search = page.getByRole("searchbox", { name: "Filter processes" });
  await search.fill("video");
  await expect(body.locator(".process-name")).toHaveText(["encode"]);
  await page.getByRole("checkbox", { name: "Process tree" }).check();
  await expect(body.locator(".process-name")).toHaveText([
    "systemd",
    "↳ encode",
  ]);
  const beforeResume = samples;
  await page.getByRole("button", { name: "Resume", exact: true }).click();
  await expect.poll(() => samples).toBeGreaterThan(beforeResume);
  const refresh = page.getByRole("button", { name: "Refresh", exact: true });
  await expect(refresh).toBeEnabled();
  await page.getByRole("button", { name: "Pause", exact: true }).click();
  const before = samples;
  await expect(page.getByRole("button", { name: "Resume" })).toBeVisible();
  await refresh.click();
  await expect.poll(() => samples).toBe(before + 1);

  const processes = page.getByRole("region", {
    name: "Processes",
    exact: true,
  });
  const tableRegion = page.getByRole("region", { name: "Process list" });
  for (const [width, height] of [
    [2200, 1000],
    [1366, 768],
    [390, 844],
    [320, 568],
  ]) {
    await page.setViewportSize({ width, height });
    await expect
      .poll(() =>
        processes.evaluate((element) => {
          const screen = element.closest(".coreops-screen")!;
          return Math.abs(
            screen.getBoundingClientRect().width -
              element.getBoundingClientRect().width,
          );
        }),
      )
      .toBeLessThanOrEqual(1);
    await expect
      .poll(() =>
        tableRegion.evaluate(
          (element) => element.scrollWidth - element.clientWidth,
        ),
      )
      .toBeLessThanOrEqual(1);
    await expect(
      page.getByRole("columnheader", { name: "CPU", exact: true }),
    ).toBeVisible();
    await expect(
      page.getByRole("columnheader", { name: "Memory", exact: true }),
    ).toBeVisible();
  }
});

for (const [width, height] of [
  [320, 568],
  [390, 844],
  [1366, 768],
]) {
  test(`scans and expands the largest storage folders at ${width}px`, async ({
    page,
  }) => {
    await mockDashboard(page);
    await page.setViewportSize({ width, height });
    const mib = 1024 ** 2;
    const root = {
      id: 0,
      name: "/media/data",
      bytes: 257 * mib,
      directory: true,
      childCount: 2,
      incomplete: true,
    };
    const movies = {
      ...root,
      id: 1,
      name: "movies",
      bytes: 256 * mib,
      childCount: 1,
      incomplete: false,
    };
    const notes = {
      id: 2,
      name: "notes.txt",
      bytes: mib,
      directory: false,
      childCount: 0,
      incomplete: false,
    };
    const branch: DiskUsageBranch = {
      snapshot: "c".repeat(32),
      path: "/media/data",
      scannedAt: new Date().toISOString(),
      node: root,
      entries: [movies, notes],
      offset: 0,
      visited: 3,
      limited: true,
    };
    let scans = 0;
    await page.route(/\/api\/v1\/storage\/usage(?:\/[a-f0-9]+)?\?/, (route) => {
      const url = new URL(route.request().url());
      if (url.pathname.endsWith("/usage")) {
        expect(url.searchParams.get("path")).toBe("/media/data");
        scans++;
        return route.fulfill({ json: branch });
      }
      expect(url.searchParams.get("node")).toBe("1");
      return route.fulfill({
        json: {
          ...branch,
          node: movies,
          entries: [
            { ...notes, id: 3, name: "movie.mkv", bytes: movies.bytes },
          ],
        } satisfies DiskUsageBranch,
      });
    });
    await page.goto("/");
    if (width < 700)
      await page
        .getByRole("button", { name: "Open navigation", exact: true })
        .click();
    await page.getByRole("button", { name: "Storage", exact: true }).click();
    const card = page.getByRole("region", { name: "Disk usage tree" });
    const path = card.getByLabel("Directory to scan");
    await path.fill("/media/data");
    await expect(path).toBeFocused();
    await expect(path).toHaveCSS("outline-style", "none");
    await expect(path.locator("..")).toHaveCSS("outline-style", "solid");
    expect(scans).toBe(0);
    await card.getByRole("button", { name: "Scan directory" }).click();
    await expect(card.getByText("257 MiB allocated")).toBeVisible();
    await expect(
      card.getByText("Scan reached its limit.", { exact: false }),
    ).toBeVisible();
    const entries = card.getByRole("list", { name: "Contents of /media/data" });
    await expect(entries.locator(":scope > li").first()).toContainText(
      "movies",
    );
    const folder = entries.getByRole("button", { name: "movies" });
    await folder.click();
    await expect(folder).toHaveAttribute("aria-expanded", "true");
    await expect(card.getByText("movie.mkv", { exact: true })).toBeVisible();
    await folder.click();
    await expect(card.getByText("movie.mkv", { exact: true })).toHaveCount(0);
    expect(scans).toBe(1);
    expect(
      await card.evaluate(
        (element) => element.scrollWidth <= element.clientWidth + 1,
      ),
    ).toBe(true);
  });
}

test("viewers keep storage and monitoring summaries without privileged details", async ({
  page,
}) => {
  await mockDashboard(page, "healthy", "viewer");
  await page.goto("/");
  await page.getByRole("button", { name: "Monitoring", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Monitoring" })).toBeVisible();
  await expect(
    page.getByRole("button", { name: "Processes", exact: true }),
  ).toHaveCount(0);
  await page.getByRole("button", { name: "Storage", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Storage" })).toBeVisible();
  await expect(
    page.getByRole("region", { name: "Disk usage tree" }),
  ).toHaveCount(0);
});
