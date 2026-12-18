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
      STUDIO_DATABASE_URL: "",
      STUDIO_TEMPORAL_ADDR: "",
      STUDIO_IMPORT_SQLITE: "",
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
  await click("助手设置");
  await click("查询余额");
  await page.getByText("可用 · CNY 5.00").waitFor();
  assert.deepEqual(balanceRequest, { Credential: "sk-fixture" });
  await picker.selectOption("openai");
  await page.getByLabel("OpenAI API Key").waitFor();
  await picker.selectOption("deepseek");
  await click("助手设置");
  await click("清除本页 DeepSeek 密钥");
  await click("按预算拟案");
  await page.getByText("待确认的商品方案").waitFor();
  await page.reload();
  await open();
  await click("确认写入项目");
  await page.getByText("已写入项目").waitFor();
  await page.locator("main article").filter({ hasText: "成本验证" }).waitFor();
  await click("快捷操作");
  await click("按预算拟案");
  await click("放弃");
  await page.getByText("已放弃草稿").waitFor();
  await page.reload();
  await open();
  await click("商品方案");
  assert.equal(await page.locator("main article").count(), 2);
  await click("快捷操作");
  await click("算利润");
  await page
    .locator(".task:last-of-type .question")
    .filter({ hasText: "按已保存的成本测算利润" })
    .waitFor();
  await page.locator(".task:last-of-type .chat-trace summary").click();
  await page.getByText("计算单件利润", { exact: true }).last().waitFor();
  await click("快捷操作");
  await click("比报价");
  await page
    .locator(".task:last-of-type .question")
    .filter({ hasText: "比较项目报价" })
    .waitFor();
  await page.locator(".task:last-of-type .chat-trace summary").click();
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
  assert.equal(await page.locator("dialog input,dialog textarea").count(), 1);
  await fill("项目标题", "杯垫实验");
  await click("创建项目");
  await page.getByRole("heading", { name: "杯垫实验" }).waitFor();
  await page.getByRole("heading", { name: "项目需求", exact: true }).waitFor();
  await page.getByText(/关于「杯垫实验」/).waitFor();
  await click("关闭助手");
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
  await fill("附加底座直径（mm，0 关闭）", "80");
  await fill("浮雕文字（英文与数字）", "Luna");
  await click("保存为 V1");
  await page.getByLabel("历史版本").waitFor();
  await click("打样验证");
  await fill("反馈、实际费用与交期", "待改进");
  await click("记录反馈");
  await page.getByRole("paragraph").filter({ hasText: "待改进" }).waitFor();
  await page.reload();
  await page.locator(".card").filter({ hasText: "杯垫实验" }).click();
  await click("项目助手");
  await click("供应链与成本");
  await page.getByText("$11.10", { exact: true }).waitFor();
  await click("关闭助手");
  await page.setViewportSize({ width: 390, height: 844 });
  for (const tab of [
    "需求梳理",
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
  await page.setViewportSize({ width: 1280, height: 800 });
  await verifyIntake(page, click, fill);
  assert.deepEqual(errors, []);
});

// Exercise the assistant UI without sending any requests to an AI provider.
async function verifyIntake(page, click, fill) {
  await click("新建项目");
  await fill("项目标题", "小岛计划");
  const saved = page.waitForResponse(
    (r) => r.request().method() === "POST" && r.url().endsWith("/api/projects"),
  );
  await click("创建项目");
  const project = await (await saved).json();
  const path = "**/api/projects/" + project.ID + "/tasks";
  const direction = {
    Item: "桌面收纳架",
    Goal: "在小书桌整理文具",
    Audience: "租客",
    Constraints: "免打孔",
    Research: "日本市场中同类收纳架有哪些尺寸？",
  };
  const brief = {
    ...direction,
    Summary: "面向日本租客，用免打孔的桌面收纳架整理文具。",
    Market: "日本",
    Channel: "",
  };
  const tasks = [];
  const reports = () =>
    tasks.filter(
      (t) =>
        ["done", "approved"].includes(t.State) &&
        t.Result.Answer &&
        t.Result.Sources?.length,
    );
  let retryBody;
  await page.route("**/api/projects", async (route) => {
    const index = await (await route.fetch()).json();
    index.projects.find((p) => p.ID === project.ID).Reports = reports().length;
    await route.fulfill({ json: index });
  });
  await page.route("**/api/projects/" + project.ID + "/reports?*", (route) =>
    route.fulfill({ json: reports() }),
  );
  await page.route(path, async (route) => {
    if (route.request().method() === "GET")
      return route.fulfill({ json: tasks });
    const { ID, Mode, Provider, Question, Revision, SearchLimit } = route
      .request()
      .postDataJSON();
    if (Mode !== "compare") assert.equal(SearchLimit, 3);
    if (
      (Mode === "chat" && Question.includes(direction.Research)) ||
      Mode === "compare"
    ) {
      const failed = Mode === "chat";
      if (!failed) retryBody = route.request().postDataJSON();
      const record = {
        ID,
        Mode,
        Provider,
        Question,
        Revision,
        Stage: "市场调研",
        State: failed ? "failed" : "done",
        Detail: failed ? "方向对比未通过校验。" : "",
        Seq: tasks.length + 1,
        Created: Date.now(),
        Result: {
          Question,
          Answer: failed ? "" : "复用了已保存的检索资料",
          Sources: ["https://example.org/stored"],
        },
      };
      tasks.unshift(record);
      return route.fulfill({ json: record });
    }
    const first = !tasks.length;
    if (Mode === "explore") {
      const record = {
        SearchLimit,
        ID,
        Mode,
        Provider,
        Question,
        Revision,
        State: "pending",
        Seq: 2,
        Created: Date.now(),
        Result: {
          Question,
          Answer: "可以先比较两种收纳方式。",
          Decision: "pending",
          Draft: { Report: true },
          Intake: { Item: "桌面收纳架", Market: "日本" },
          Options: ["分层架", "夹持式收纳架"],
          Sources: ["https://example.org/stand"],
        },
      };
      tasks.unshift(record);
      return route.fulfill({ json: record });
    }
    const record = {
      ID,
      Mode,
      Provider,
      Question,
      Revision,
      State: first ? "done" : "pending",
      Result: first
        ? {
            Question,
            Answer: [
              "### 想先在哪个国家销售？",
              "**备选市场**",
              "| 市场 | 渠道 |\n|---|---|\n| 日本 | 电商 |",
              "![外部图片](https://example.invalid/image.png) [不安全地址](javascript:alert)",
              ...Array(24).fill("补充说明。"),
            ].join("\n\n"),
            Intake: { Item: direction.Item },
          }
        : {
            Question,
            Answer: "请确认。",
            Draft: { Brief: brief },
            Decision: "pending",
          },
    };
    tasks.unshift(record);
    await route.fulfill({ json: record });
  });
  await page.route(path + "/*/decision", async (route) => {
    const { Decision } = route.request().postDataJSON();
    tasks[0].State = tasks[0].Result.Decision = Decision;
    if (tasks[0].Mode === "explore") {
      project.Revision++;
      return route.fulfill({ json: project });
    }
    await route.fulfill({
      json: {
        ...project,
        Revision: project.Revision + 1,
        Product: {
          ...project.Product,
          Market: brief.Market,
          Idea: brief.Summary,
          Direction: direction,
        },
      },
    });
  });
  await fill("DeepSeek API Key", "sk-fixture");
  await click("本页启用");
  const checkAutoSearch = async () => {
    assert.equal(
      await page.getByRole("button", { name: "联网搜索" }).count(),
      0,
    );
    assert.equal(await page.getByLabel("检索上限").count(), 0);
    await page
      .locator(".composer-caption")
      .filter({ hasText: "按需联网，每轮最多 3 次" })
      .waitFor();
  };
  await checkAutoSearch();
  await click("从产品想法开始");
  assert.equal(
    await page.getByLabel("提问", { exact: true }).inputValue(),
    "我想做一款",
  );
  assert.equal(tasks.length, 0);
  await fill("提问", "我想做桌面收纳架");
  await click("发送");
  await page.getByText("梳理中", { exact: true }).waitFor();
  await page.getByText("想先在哪个国家销售？").waitFor();
  const reply = page.locator("aside .answer");
  await reply.locator("table").waitFor();
  assert.equal(await reply.locator("img,a").count(), 0);
  assert.ok(
    await reply
      .locator("h3")
      .evaluate((h) => h.getBoundingClientRect().top >= 0),
  );
  await click("回到最新消息");
  await click("加宽侧栏");
  assert.ok(await page.locator("aside").evaluate((a) => a.clientWidth > 450));
  await click("收窄侧栏");
  assert.equal(await page.getByText("确认需求").count(), 0);
  await click("先调研商品方向");
  await page.getByText("待确认的调研结果").waitFor();
  assert.equal(await page.locator(".chat-stage").innerText(), "需求梳理");
  assert.equal(await page.locator("aside .report-link").count(), 0);
  assert.equal(reports().length, 0);
  await click("确认写入项目");
  await page.locator(".report .option-name").last().waitFor();
  assert.equal(
    await page.locator(".stepper [aria-current]").getAttribute("aria-label"),
    "市场调研",
  );
  assert.equal(reports().length, 1);
  await page.locator(".option-heading .outline").last().click();
  await page.getByText("确认商品方向").waitFor();
  assert.ok(await page.getByText("确认并进入商品方案").isDisabled());
  await page.keyboard.press("Escape");
  assert.equal(tasks[0].Provider, "deepseek");
  assert.equal(tasks[0].Mode, "explore");
  assert.equal(tasks[0].SearchLimit, 3);
  await click("项目助手");
  await page.locator(".refine-direction summary").click();
  await page.locator("aside .direction-choices button").last().click();
  const selected = await page.getByLabel("提问", { exact: true }).inputValue();
  assert.ok(selected.includes("夹持式收纳架"));
  assert.equal(tasks.length, 2);
  await click("商品方案");
  assert.equal(await page.getByLabel("提问", { exact: true }).inputValue(), "");
  await page.locator(".chat-stage").filter({ hasText: "商品方案" }).waitFor();
  await click("市场调研");
  assert.equal(
    await page.getByLabel("提问", { exact: true }).inputValue(),
    selected,
  );
  await fill("提问", selected + "日本，帮租客在小书桌整理文具，要免打孔");
  await click("发送");
  await page.getByText("待确认的项目需求").waitFor();
  await page.setViewportSize({ width: 390, height: 844 });
  await page.getByText("需求详情与调研问题").click();
  await page.locator("aside").getByText("免打孔", { exact: true }).waitFor();
  await click("确认需求");
  await page.getByText("商品规格书").waitFor();
  await page.locator(".plan-context").waitFor();
  await click("需求梳理");
  await page.getByText("需求摘要", { exact: true }).waitFor();
  await page.locator("main").getByText(brief.Summary).waitFor();
  await click("市场调研");
  await click("补充调研");
  assert.ok(
    (await page.getByLabel("提问", { exact: true }).inputValue()).includes(
      direction.Research,
    ),
  );
  assert.deepEqual(
    tasks.map((t) => t.Mode),
    ["chat", "explore", "chat"],
  );
  assert.equal(tasks[0].State, "approved");
  await checkAutoSearch();
  await click("发送");
  const retry = page.getByRole("button", { name: /仅重新分析/ });
  await retry.waitFor();
  const parentID = tasks[0].ID;
  assert.equal(tasks[0].Mode, "chat");
  await retry.click();
  await page
    .locator("aside .answer")
    .filter({ hasText: "复用了已保存的检索资料" })
    .waitFor();
  assert.equal(retryBody.Mode, "compare");
  assert.equal(retryBody.SearchLimit, 0);
  assert.equal(retryBody.ReviewOf, parentID);
  assert.equal(retryBody.Credential, "sk-fixture");
}
