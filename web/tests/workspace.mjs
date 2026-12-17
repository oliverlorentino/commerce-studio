import { test } from "node:test";
import assert from "node:assert/strict";
import { once } from "node:events";
import { spawn } from "node:child_process";
import { mkdtemp, symlink, rm, readFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { chromium } from "playwright";
import JSZip from "jszip";

test("isolated project workflow", { timeout: 60000 }, async (t) => {
  const cwd = await mkdtemp(join(tmpdir(), "studio-"));
  await symlink(resolve(process.env.STUDIO_WEB || "."), join(cwd, "web"));
  const server = spawn(resolve("../studio"), [], {
    cwd,
    env: {
      ...process.env,
      STUDIO_ADDR: "127.0.0.1:0",
      OPENAI_API_KEY: "",
      DEEPSEEK_API_KEY: "",
      STUDIO_AI_PROVIDER: "",
    },
  });
  const stopped = once(server, "exit");
  t.after(async () => {
    server.kill();
    await stopped;
    await rm(cwd, { recursive: true, force: true });
  });
  const [line] = await Promise.race([
    once(server.stderr, "data"),
    stopped.then(() => {
      throw Error("studio exited during startup");
    }),
  ]);
  const addr = String(line).match(/127\.0\.0\.1:\d+/)?.[0];
  assert.ok(addr, String(line));
  const browser = await chromium.launch({
    executablePath: process.env.CHROMIUM_PATH,
    args: ["--enable-unsafe-swiftshader"],
  });
  t.after(() => browser.close());
  const page = await browser.newPage();
  page.setDefaultTimeout(10000);
  const errors = [];
  page.on("pageerror", (e) => errors.push(e.message));
  const click = (name) =>
    page.getByRole("button", { name, exact: true }).last().click();
  const fill = (label, value) =>
    page.getByLabel(label, { exact: true }).fill(value);
  const open = async () => {
    await page.locator(".card").filter({ hasText: "宠物" }).click();
    await click("项目助手");
  };
  await page.goto("http://" + addr);
  await open();
  const picker = page.getByLabel("模型供应商");
  assert.equal(await picker.inputValue(), "deepseek");
  await page.getByLabel("DeepSeek API Key").fill("sk-fixture");
  await click("本页启用");
  let balanceRequest;
  await page.route("**/api/providers/deepseek/balance", async (route) => {
    balanceRequest = route.request().postDataJSON();
    await route.fulfill({
      json: {
        is_available: true,
        balance_infos: [{ currency: "CNY", total_balance: "5.00" }],
      },
    });
  });
  await click("查询余额");
  await page.getByText("可用 · CNY 5.00").waitFor();
  assert.deepEqual(balanceRequest, { Credential: "sk-fixture" });
  await picker.selectOption("openai");
  await page.getByLabel("OpenAI API Key").waitFor();
  await picker.selectOption("deepseek");
  await click("清除本页 DeepSeek 密钥");
  await click("按预算拟案");
  await page.getByText("待确认的新增内容").waitFor();
  await page.reload();
  await open();
  await click("确认写入项目");
  await page.getByText("已写入项目").waitFor();
  await page.locator("main article").filter({ hasText: "成本验证" }).waitFor();
  await click("按预算拟案");
  await click("放弃");
  await page.getByText("已放弃草稿").waitFor();
  await page.reload();
  await open();
  await click("商品方案");
  assert.equal(await page.locator("main article").count(), 2);
  await click("算利润");
  await page.getByText("计算单件利润", { exact: true }).last().waitFor();
  await click("比报价");
  await page.getByText("逐笔比较报价", { exact: true }).last().waitFor();
  await click("关闭助手");
  let downloads = 0;
  page.on("request", (r) => {
    if (r.url().endsWith("/puppy.glb")) downloads++;
  });
  await click("设计空间");
  await page.getByText(/个网格 ·/).waitFor();
  await fill("主体高度（mm）", "105");
  await page.getByText(/× 105.0 ×/).waitFor();
  await fill("主体高度（mm）", "106");
  await page.getByText(/× 106.0 ×/).waitFor();
  assert.equal(downloads, 1);
  await click("打样验证");
  await fill("模拟客户刻字（英文或数字，可选）", "Luna");
  const pack = page.waitForEvent("download");
  await click("导出 ZIP");
  const zip = await JSZip.loadAsync(await readFile(await (await pack).path()));
  for (const ext of ["glb", "stl"])
    assert.ok(zip.file(new RegExp("\\." + ext + "$", "i")).length);
  await click("新建项目");
  await fill("产品名称", "杯垫实验");
  await click("创建项目");
  await page.getByRole("heading", { name: "杯垫实验" }).waitFor();
  await click("市场调研");
  await click("添加竞品");
  await fill("商品名称", "石质杯垫");
  await fill("来源链接或记录", "实体店");
  await click("保存竞品");
  await page.getByText("石质杯垫").waitFor();
  await click("商品方案");
  await click("新建方案");
  await fill("方案名称 / SKU", "基础版");
  await click("保存方案");
  await click("采用方案");
  await click("供应链与成本");
  await click("录入报价");
  for (const [key, value] of Object.entries({
    供应商: "测试",
    "生产单价（USD）": "8.90",
    "起订量（件）": "10",
    "交期（天）": "12",
    "来源、有效期和包含项": "测试",
  }))
    await fill(key, value);
  await click("保存报价");
  await click("采用报价");
  await page.getByText("已采用").waitFor();
  await fill("售价", "20");
  await click("保存测算");
  await page.getByText("$11.10", { exact: true }).waitFor();
  await click("设计空间");
  await page
    .locator("input[type=file]")
    .first()
    .setInputFiles("public/samples/puppy.glb");
  await page.getByLabel("主体高度（mm）").waitFor();
  await page
    .locator("input[type=file]")
    .last()
    .setInputFiles("public/samples/puppy.jpg");
  await page.locator("img.concept").waitFor();
  await fill("浮雕文字（英文与数字）", "Luna");
  await click("保存为 V1");
  await page.getByLabel("历史版本").waitFor();
  await click("打样验证");
  await fill("反馈、实际费用与交期", "待改进");
  await click("记录反馈");
  await page.getByText("待改进").waitFor();
  await page.reload();
  await page.locator(".card").filter({ hasText: "杯垫实验" }).click();
  await click("项目助手");
  await click("供应链与成本");
  await page.getByText("$11.10", { exact: true }).waitFor();
  await click("关闭助手");
  await page.setViewportSize({ width: 390, height: 844 });
  for (const tab of [
    "概览",
    "市场调研",
    "商品方案",
    "供应链与成本",
    "设计空间",
    "打样验证",
  ]) {
    await click(tab);
    if (
      await page.evaluate(
        () => document.documentElement.scrollWidth > innerWidth,
      )
    )
      throw Error("overflow " + tab);
  }
  assert.deepEqual(errors, []);
});
