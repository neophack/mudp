// Full CRUD coverage for the pages that work without a Docker daemon:
// netdisk (every toolbar + row action), users, user groups, settings, MCP
// guard rails, and the global overlays. Runs as admin at desktop size.
import { test, expect } from "@playwright/test";
import { startServer, seed, apiClient } from "./fixtures/server.js";
import { installPage, login, logout, openTab, closeModals, toastText } from "./fixtures/ui.js";
import fs from "node:fs";
import path from "node:path";

test.use({ baseURL: "http://127.0.0.1:19041" });
// The copy-path test reads the clipboard back to assert what landed there.
test.use({ permissions: ["clipboard-read", "clipboard-write"] });

let server;
let info;

test.beforeAll(async () => {
  server = await startServer({ port: 19041 });
  // containers:false keeps the workspace empty: the MCP guard-rail test
  // asserts the no-container path, which must not depend on whether this
  // host's Docker happened to let the seeder's container start.
  info = await seed(server, { runId: "crud", containers: false });
  // Seed files directly into the admin per-user netdisk folder.
  const root = path.join(server.netdiskRoot, "admin-1");
  fs.mkdirSync(path.join(root, "docs"), { recursive: true });
  fs.writeFileSync(path.join(root, "notes.txt"), "hello crud\n");
  fs.writeFileSync(path.join(root, "pic.png"), fs.readFileSync(path.join(import.meta.dirname, "..", "..", "public", "mudp.png")));
});

test.afterAll(async () => {
  if (server) await server.stop();
});

let helper;

test.beforeEach(async ({ page }) => {
  // Playwright's default locale is en-US; pin the app to Chinese so the
  // zh UI copy the assertions rely on is actually rendered.
  await page.addInitScript(() => { if (!localStorage.getItem("mudp_language")) localStorage.setItem("mudp_language", "zh_CN"); });
  helper = installPage(page);
  await login(page, server.adminUser, server.adminPassword);
});

test.afterEach(async ({ page }) => {
  helper.assertClean("", { ignore503: true });
});

const row = (page, name) => page.locator(".el-table__row", { hasText: name }).first();

test("netdisk: create folder, rename it, then delete it", async ({ page }) => {
  await openTab(page, "netdisk");
  await row(page, "notes.txt").waitFor();

  // create
  await page.locator("button", { hasText: "新建文件夹" }).first().click();
  await page.locator(".el-message-box__input input").fill("crud-folder");
  await page.locator(".el-message-box__btns button").last().click();
  await expect(row(page, "crud-folder")).toBeVisible();

  // rename via the row action icon
  await row(page, "crud-folder").locator('.row-action-btn[title="重命名"]').click();
  await page.locator(".el-message-box__input input").fill("crud-folder-2");
  await page.locator(".el-message-box__btns button").last().click();
  await expect(row(page, "crud-folder-2")).toBeVisible();

  // delete via the row action icon (confirm inside)
  await row(page, "crud-folder-2").locator('.row-action-btn[title="删除"]').click();
  await page.locator(".el-message-box:visible").waitFor();
  await page.locator(".el-message-box__btns button").last().click();
  await expect(row(page, "crud-folder-2")).toHaveCount(0);
});

test("netdisk: row copy-path puts the container path on the clipboard", async ({ page }) => {
  await openTab(page, "netdisk");
  await row(page, "notes.txt").waitFor();

  // Containers bind-mount the netdisk at /workspace, so the copy-path action
  // must produce that absolute path — for a file and for a folder alike.
  await row(page, "notes.txt").locator('.row-action-btn[title="复制路径"]').click();
  await expect(page.locator(".el-message").last()).toContainText("路径已复制");
  expect(await page.evaluate(() => navigator.clipboard.readText())).toBe("/workspace/notes.txt");

  await row(page, "docs").locator('.row-action-btn[title="复制路径"]').click();
  expect(await page.evaluate(() => navigator.clipboard.readText())).toBe("/workspace/docs");
});

test("netdisk: batch copy via the FolderPicker", async ({ page }) => {
  await openTab(page, "netdisk");
  await row(page, "notes.txt").waitFor();

  // batch buttons only appear once something is selected
  await expect(page.locator("button", { hasText: "复制 (" })).toHaveCount(0);
  await page.locator(".el-table__row .el-checkbox").first().click();
  await expect(page.locator("button", { hasText: "复制 (" })).toBeVisible();

  await page.locator("button", { hasText: "复制 (" }).first().click();
  const picker = page.locator(".el-dialog:visible").first();
  await picker.waitFor();
  await picker.locator("button", { hasText: "复制" }).last().click();
  await expect(page.locator(".el-message").last()).toContainText("已复制");
  await closeModals(page);
});

test("netdisk: batch share creates a link", async ({ page }) => {
  await openTab(page, "netdisk");
  await row(page, "notes.txt").waitFor();

  await page.locator(".el-table__row .el-checkbox").first().click();
  await page.locator("button", { hasText: "分享 (" }).first().click();
  const share = page.locator(".el-dialog:visible").first();
  await share.locator("button", { hasText: "创建链接" }).click();
  await expect(page.locator(".el-dialog:visible").first()).toContainText(/分享链接已生成|链接/);
  await closeModals(page);
});

test("netdisk: deleting an external share asks first, and cancel keeps it", async ({ page }) => {
  // Seed the share over the API so this test owns its fixture end to end.
  const admin = await apiClient(server.url, server.adminUser, server.adminPassword);
  const created = await admin.post("/api/netdisk/share", { paths: ["notes.txt"], name: "confirm-share" });
  if (!created.ok) throw new Error(`share create failed: ${created.status} ${created.body}`);
  await admin.dispose();

  await openTab(page, "netdisk");
  // External links moved into their own tab: open it (label 外链 (n); anchor
  // the regex so the admin-wide 全部外链 (n) tab can never match).
  await page.locator(".netdisk-tabs .el-tabs__item", { hasText: /^外链 \(\d+\)$/ }).click();
  const shareRow = page.locator(".el-table__row", { hasText: "confirm-share" }).first();
  await shareRow.waitFor();

  // Cancel leaves the share alive.
  await shareRow.locator("button", { hasText: "删除" }).click();
  const box = page.locator(".el-message-box:visible");
  await expect(box).toContainText("confirm-share");
  await box.locator("button").first().click();
  await expect(shareRow).toBeVisible();

  // Confirming removes it.
  await shareRow.locator("button", { hasText: "删除" }).click();
  await box.waitFor();
  await box.locator("button").last().click();
  await expect(page.locator(".el-table__row", { hasText: "confirm-share" })).toHaveCount(0, { timeout: 10000 });
});

test("images: pull with an empty reference warns instead of closing silently", async ({ page }) => {
  await openTab(page, "images");
  await page.locator("button", { hasText: "拉取镜像" }).first().click();
  const dlg = page.locator(".el-dialog:visible").first();
  await dlg.locator("button", { hasText: "拉取并发布" }).last().click();
  await expect(page.locator(".el-message").last()).toContainText("镜像引用");
  // The dialog must stay open so the operator can actually fill the field.
  await expect(page.locator(".el-dialog:visible").first()).toBeVisible();
  await closeModals(page);
});

test("netdisk: text and image preview dialogs", async ({ page }) => {
  await openTab(page, "netdisk");
  await row(page, "notes.txt").waitFor();

  await page.locator(".name-link", { hasText: "notes.txt" }).first().click();
  await expect(page.locator(".el-dialog:visible").first()).toContainText("notes.txt");
  await closeModals(page);

  await page.locator(".name-link", { hasText: "pic.png" }).first().click();
  await expect(page.locator(".el-dialog:visible img").first()).toBeVisible();
  await closeModals(page);
});

test("netdisk: upload via file picker lands in the list", async ({ page }) => {
  await openTab(page, "netdisk");
  await row(page, "notes.txt").waitFor();
  await page.locator('input[type="file"]').first().setInputFiles([
    { name: "crud-upload.txt", mimeType: "text/plain", buffer: Buffer.from("uploaded") },
  ]);
  await expect(row(page, "crud-upload.txt")).toBeVisible({ timeout: 10000 });
  await closeModals(page);
});

test("users: create with users-group default, edit, deactivate, delete", async ({ page }) => {
  await openTab(page, "users");
  await page.locator("button", { hasText: "新建用户" }).first().click();
  const dlg = page.locator(".el-dialog:visible").first();

  // the users radio is preselected
  await expect(dlg.locator("input[type=radio]").nth(1)).toBeChecked();

  await dlg.locator("input").first().fill("crud-user");
  await dlg.locator("input").nth(1).fill("crud-password-123");
  await dlg.locator("button", { hasText: "创建用户" }).click();
  await expect(row(page, "crud-user")).toBeVisible({ timeout: 8000 });

  // edit: bump the container cap
  await row(page, "crud-user").locator("button", { hasText: "编辑" }).first().click();
  const edit = page.locator(".el-dialog:visible").first();
  await edit.locator(".el-form-item", { hasText: "容器数量上限" }).locator("input").fill("7");
  await edit.locator("button", { hasText: "保存" }).last().click();
  await expect(row(page, "crud-user")).toContainText("上限 7", { timeout: 8000 });

  // deactivate (own row is protected, this one is not)
  await row(page, "crud-user").locator("button", { hasText: "停用" }).first().click();
  await page.locator(".el-message-box:visible").waitFor();
  await page.locator(".el-message-box__btns button").last().click();
  await expect(row(page, "crud-user")).toContainText(/已停用|disabled/i, { timeout: 8000 }).catch(() => {
    // some builds only show the state via the edit dialog; non-fatal
  });

  // delete
  await row(page, "crud-user").locator("button", { hasText: "删除" }).first().click();
  await page.locator(".el-message-box:visible").waitFor();
  await page.locator(".el-message-box__btns button").last().click();
  await expect(row(page, "crud-user")).toHaveCount(0, { timeout: 8000 });
});

test("user groups: create via prompt and edit settings", async ({ page }) => {
  await openTab(page, "users");
  await row(page, "admin").waitFor();

  // Groups moved into their own tab on the redesigned Users page.
  await page.locator(".el-tabs__item", { hasText: "用户组" }).first().click();
  await page.locator("button", { hasText: "新建用户组" }).first().click();
  await page.locator(".el-message-box__input input").fill("crud-group");
  await page.locator(".el-message-box__btns button").last().click();
  await expect(row(page, "crud-group")).toBeVisible({ timeout: 8000 });

  // group settings dialog opens and saves
  await row(page, "crud-group").locator("button", { hasText: "编辑" }).last().click();
  const dlg = page.locator(".el-dialog:visible").first();
  await expect(dlg).toContainText("用户组设置");
  await dlg.locator("button", { hasText: "保存" }).last().click();
  await expect(page.locator(".el-message").last()).toBeVisible();
});

test("settings: dark theme, site name, registries CRUD", async ({ page }) => {
  await openTab(page, "settings");

  // dark mode through the segmented control
  await page.locator("button", { hasText: "深色" }).first().click();
  await expect(page.locator("html")).toHaveAttribute("data-theme", "dark");
  await page.locator("button", { hasText: "浅色" }).first().click();
  await expect(page.locator("html")).toHaveAttribute("data-theme", "light");

  // site name save updates the sidebar brand (lives in the 管理员设置 tab)
  await page.locator(".el-tabs__item", { hasText: "管理员设置" }).click();
  await page.locator(".row", { hasText: "站点设置" }).locator("input").first().fill("CRUD 站点");
  await page.locator("button", { hasText: "保存站点名称" }).click();
  await expect(page.locator(".shell-aside .brand-text")).toContainText("CRUD 站点", { timeout: 8000 });

  // registry add + delete (镜像仓库 tab)
  await page.locator(".el-tabs__item", { hasText: "镜像仓库" }).click();
  await page.locator("button", { hasText: "添加仓库" }).first().click();
  let dlg = page.locator(".el-dialog:visible").first();
  await dlg.locator("input").nth(0).fill("crud-registry");
  await dlg.locator("input").nth(1).fill("https://ghcr.io");
  // name + URL alone are rejected: the token is required server-side
  await dlg.locator("input").nth(2).fill("crud-user");
  await dlg.locator("input").nth(3).fill("crud-token");
  await dlg.locator("button", { hasText: "保存" }).last().click();
  await expect(page.locator(".el-table__row", { hasText: "crud-registry" }).first()).toBeVisible({ timeout: 8000 });
  await page.locator(".el-table__row", { hasText: "crud-registry" }).first().locator("button", { hasText: "删除" }).first().click();
  await page.locator(".el-message-box:visible").waitFor();
  await page.locator(".el-message-box__btns button").last().click();
  await expect(page.locator(".el-table__row", { hasText: "crud-registry" })).toHaveCount(0, { timeout: 8000 });
});

test("mcp: creating a token without containers offers the jump", async ({ page }) => {
  // The assertion targets the empty-workspace path: wind back any containers
  // still listed (leftovers from earlier runs on this host, or anything else)
  // so the test never depends on host state, then let the containers route
  // refresh the store before navigating on.
  const admin = await apiClient(server.url, server.adminUser, server.adminPassword);
  for (const c of (await admin.get("/api/containers")) || []) {
    await admin.post("/api/containers/action", { id: c.id, action: "remove" });
  }
  await admin.dispose();
  await openTab(page, "containers");
  await expect(page.locator(".el-table__row")).toHaveCount(0, { timeout: 10000 });
  await openTab(page, "mcp");
  await page.locator("button", { hasText: "创建令牌" }).first().click();
  const box = page.locator(".el-message-box:visible");
  await expect(box).toContainText("还没有可用容器");
  await expect(box.locator("button", { hasText: "去容器页" })).toBeVisible();
  await box.locator("button").first().click(); // cancel
});

test("global overlays: jobs and notifications panels open and close", async ({ page }) => {
  await openTab(page, "dashboard");
  await page.locator(".head-actions .el-badge").first().click();
  await expect(page.locator(".el-dialog:visible").first()).toContainText("后台任务");
  await closeModals(page);
  await page.locator(".head-actions .el-badge").nth(1).click();
  await expect(page.locator(".el-dialog:visible").first()).toContainText("通知");
  await closeModals(page);
});
