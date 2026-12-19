// Opt-in only. This runs a real, billable DeepSeek workflow against a
// disposable workspace. Never load a browser profile or use a shared project.
import { test } from "node:test";
import assert from "node:assert/strict";
import { once } from "node:events";
import { fileURLToPath } from "node:url";
import { spawn, execFileSync } from "node:child_process";
import { mkdtemp, symlink, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import JSZip from "jszip";
import { readFile, writeFile } from "node:fs/promises";
import { chromium } from "playwright";

const live = process.env.STUDIO_LIVE_E2E === "deepseek";
const cases = [
  [
    "宠物纪念钥匙扣",
    "美国",
    "宠物主人",
    "随身携带的非骨灰类平板纪念牌",
    1280,
    [45, 26, 3],
    "圆角矩形牌，四角 R4，左端距边 5 mm、宽度中线上有一个直径 4 mm 的贯穿挂孔。只建牌体，刻字另做，排除外购挂环",
    2,
  ],
  [
    "桌面理线器",
    "日本",
    "租房办公人群",
    "小书桌整理充电线的免打孔理线块",
    390,
    [60, 22, 14],
    "矩形理线块，顶面有三条沿 Y 方向贯穿前后的直槽。三个槽口从头到尾净宽均为 6 mm、深 8 mm，槽底保留 6 mm 厚底板。三槽沿 X 轴排布，中心分别居中、向左和向右 18 mm。背胶另购",
    4,
  ],
  [
    "旅行首饰托盘",
    "美国",
    "短途旅行者",
    "收纳耳环项链的轻便开放式硬质托盘",
    1280,
    [90, 60, 16],
    "单件圆角矩形开口托盘，外圆角 R8，内部居中挖一个 84×54 mm 圆角矩形空腔，内圆角 R5，留底厚 3 mm。无盖无隔断",
    2,
  ],
];
for (const [
  item,
  market,
  audience,
  goal,
  width,
  dims,
  structure,
  countFeatures,
] of cases) {
  test(
    "live research → approval → plan → quote → CAD → STEP · " + item,
    { skip: !live, timeout: 330000 },
    async (t) => {
      assert.ok(process.env.DEEPSEEK_API_KEY);
      const cwd = await mkdtemp(join(tmpdir(), "commerce-acceptance-"));
      await symlink(resolve("."), join(cwd, "web"));
      const server = spawn(resolve("../studio"), [], {
        cwd,
        env: {
          ...process.env,
          STUDIO_ADDR: "127.0.0.1:0",
          OPENAI_API_KEY: "",
          STUDIO_AI_PROVIDER: "deepseek",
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
          throw Error("test server did not start");
        }),
      ]);
      const addr = String(line).match(/127\.0\.0\.1:\d+/)?.[0];
      assert.ok(addr);
      const base = "http://" + addr;
      const browser = await chromium.launch({
        executablePath: process.env.CHROMIUM_PATH,
        args: ["--enable-unsafe-swiftshader"],
      });
      t.after(() => browser.close());
      const page = await browser.newPage({ viewport: { width, height: 850 } });
      const errors = [];
      page.on("pageerror", (e) => errors.push(e.message));
      page.setDefaultTimeout(18000);
      const click = (name) =>
        page.getByRole("button", { name, exact: true }).last().click();
      const fill = (label, v) =>
        page.getByLabel(label, { exact: true }).fill(v);
      const get = async (path) => {
        const r = await page.request.get(base + "/api/projects" + path);
        assert.ok(r.ok());
        return r.json();
      };
      await page.goto(base);
      await click("新建项目");
      await fill("项目标题", item);
      const created = page.waitForResponse(
        (r) =>
          r.request().method() === "POST" && r.url().endsWith("/api/projects"),
      );
      await click("创建项目");
      const project = await (await created).json(),
        path = "/" + project.ID;
      const reopen = async () => {
        await page.reload();
        await page.locator(".card").filter({ hasText: item }).first().click();
      };
      const count = async () =>
        (await get("")).projects.find((p) => p.ID === project.ID).Reports;
      const send = async (mode) => {
        const posted = page.waitForResponse(
          (r) =>
            r.request().method() === "POST" &&
            r.url().endsWith(path + "/tasks"),
        );
        await click(
          mode === "compare" ? "仅重新分析 · 消耗模型额度，不再搜索" : "发送",
        );
        const response = await posted;
        assert.equal(response.status(), 200);
        let task = await response.json();
        assert.equal(task.Mode, mode);
        const until = Date.now() + 130000;
        while (task.State === "running" && Date.now() < until) {
          await new Promise((resolve) => setTimeout(resolve, 700));
          task = await get(path + "/tasks/" + task.ID);
        }
        const steps = task.Result.Steps || [];
        t.diagnostic(
          [
            mode,
            task.State,
            task.Detail,
            "searches",
            steps.filter((s) => s.startsWith("检索 ")).length,
            "sources",
            task.Result.Sources?.length || 0,
            "plans",
            task.Result.Draft?.Plans?.length || 0,
          ].join(" "),
        );
        if (task.State !== "pending" || task.Mode === "cad")
          t.diagnostic(
            JSON.stringify(steps.filter((s) => s.startsWith("未执行"))),
          );
        if (
          mode === "chat" &&
          !task.Result.Options?.length &&
          ((task.State === "failed" && task.Result.Sources?.length) ||
            (task.State === "done" && task.Result.Retrieved?.length))
        ) {
          assert.ok(steps.some((s) => s.startsWith("检索 ")));
          t.diagnostic("通过仅重新分析复用已有来源");
          const recovered = await send("compare");
          assert.equal(recovered.ReviewOf, task.ID);
          assert.equal(recovered.SearchLimit, 0);
          return recovered;
        }
        assert.equal(
          task.State,
          "pending",
          task.Detail || steps.map((s) => s.split(" · ")[0]).join(","),
        );
        await page.locator("aside .proposal").last().waitFor();
        return task;
      };
      await fill(
        "提问",
        `我打算在${market}卖${item}，面向${audience}，需求是${goal}。请联网调研，比较两种具体商品方向和公开价格，生成带来源的方向调研报告供我确认。`,
      );
      const research = await send("chat");
      assert.ok(
        research.Mode === "compare" ||
          research.Result.Steps.some((s) => s.startsWith("检索 ")),
      );
      assert.ok(research.Result.Options?.length);
      await reopen();
      await page.locator("aside .proposal").waitFor();
      assert.equal(await count(), 0);
      assert.equal((await get(path + "/reports")).length, 0);
      assert.deepEqual(await get(path), project);
      assert.equal(
        await page.getByText("查看调研报告", { exact: true }).count(),
        0,
      );
      await click("确认写入项目");
      await page.locator(".report .option-name").first().waitFor();
      assert.equal(await count(), 1);
      assert.equal((await get(path + "/reports"))[0].ID, research.ID);
      await page
        .getByRole("button", { name: "选此方向", exact: true })
        .first()
        .click();
      await fill("目标市场", market);
      await fill("目标用户", audience);
      await fill("项目目标", goal);
      await click("确认并进入商品方案");
      await page.getByText("商品规格书", { exact: true }).waitFor();
      const selected = await get(path);
      assert.equal(selected.Product.ResearchReport, research.ID);
      await click("生成商品方案");
      await page.getByLabel("切换为普通对话").waitFor();
      const specs =
        "本次只做一个单件产品。外形 XYZ 依次为 " +
        dims.join(" × ") +
        " mm，Height 必须为 " +
        dims[2] +
        " mm。" +
        structure +
        "。";
      const question = page.getByLabel("提问", { exact: true });
      await fill("提问", (await question.inputValue()) + specs);
      const plan = await send("plan");
      assert.ok(plan.Result.Draft.Plans?.length);
      for (const p of plan.Result.Draft.Plans)
        assert.ok(
          p.Spec.trim() &&
            p.Material.trim() &&
            p.Process.trim() &&
            p.Height > 0,
        );
      assert.deepEqual(await get(path), selected);
      assert.equal(await count(), 1);
      await click("确认写入项目");
      const adopt = page
        .getByRole("button", { name: "采用方案", exact: true })
        .first();
      await page
        .getByRole("button", { name: "关闭助手" })
        .waitFor({ state: "hidden" });
      await adopt.waitFor();
      await adopt.click();
      await page.getByText("已选 · 去询价").first().waitFor();
      const saved = await get(path);
      assert.equal(
        saved.Product.Plans[0].Name,
        plan.Result.Draft.Plans[0].Name,
      );
      assert.equal(saved.Product.Choice, 0);
      assert.equal(await count(), 1);
      await reopen();
      await page
        .locator(".stepper [aria-current][aria-label='供应链与成本']")
        .waitFor();
      if (width === 390) {
        await click("项目助手");
        await fill(
          "提问",
          `请重新联网调研${market}的${item}，比较两种方向，提交一份新的带来源的调研报告供确认。`,
        );
        const next = await send("chat");
        assert.ok(next.Result.Draft.Report);
        assert.equal(await count(), 1);
        await click("放弃");
        await page.getByText("已放弃草稿", { exact: true }).waitFor();
        assert.equal((await get(path + "/tasks/" + next.ID)).State, "rejected");
        assert.deepEqual(
          (await get(path + "/reports")).map((t) => t.ID),
          [research.ID],
        );
        assert.deepEqual(await get(path), saved);
        await click("关闭助手");
      }
      assert.deepEqual(
        [
          saved.Product.Plans[0].Width,
          saved.Product.Plans[0].Depth,
          saved.Product.Plans[0].Height,
        ],
        dims,
      );
      assert.equal(
        saved.Product.Plans[0].Floor || 0,
        dims[2] === 3 ? 0 : dims[2] === 14 ? 6 : 3,
      );
      await click("起草询价");
      assert.ok(
        (await page.getByLabel("询价草稿").inputValue()).includes(
          saved.Product.Plans[0].Name,
        ),
      );
      await click("录入报价");
      for (const [k, v] of Object.entries({
        供应商: "验收模拟工厂",
        "生产单价（USD）": "3.20",
        "起订量（件）": "30",
        "交期（天）": "10",
        "来源、有效期和包含项": "自动化测试模拟报价，非真实采购",
      }))
        await fill(k, v);
      await click("保存报价");
      await click("采用报价");
      await page.getByText("已采用", { exact: true }).waitFor();
      await fill("售价", "20");
      await fill("国际运费", "3");
      await fill("包装", "0.8");
      await fill("平台与支付费率 %", "10");
      await page.getByText("$11.00", { exact: true }).waitFor();
      const put = page.waitForResponse(
        (r) => r.request().method() === "PUT" && r.url().endsWith(path),
      );
      await click("保存测算");
      assert.ok((await put).ok());
      await reopen();
      await page
        .locator(".stepper [aria-current][aria-label='设计空间']")
        .waitFor();
      const costed = await get(path);
      assert.equal(costed.Product.Selected, 0);
      assert.equal(costed.Product.Costs.Production, 320);
      assert.equal(costed.Product.Costs.Sale, 2000);
      await click("生成 CAD");
      await page.getByLabel("切换为普通对话").waitFor();
      const cad = await send("cad");
      const d = cad.Result.Draft.Design;
      assert.equal(d.Plan, saved.Product.Plans[0].Name);
      assert.ok(d.CAD.Features.length >= countFeatures);
      d.CAD.Size.forEach((v, i) =>
        assert.ok(Math.abs(v - dims[i]) < 0.001, JSON.stringify(d.CAD.Size)),
      );
      assert.deepEqual(await get(path), costed);
      await page.locator("aside .proposal .viewer canvas").waitFor();
      const files = async (name) => {
        const wait = page.waitForEvent("download");
        await page.getByText(name, { exact: true }).last().click();
        return readFile(await (await wait).path());
      };
      const preview = await files("下载草稿 STEP");
      const check = execFileSync(
        "python3",
        [
          "-I",
          fileURLToPath(new URL("./verify_step.py", import.meta.url)),
          "--stdin",
          item,
        ],
        {
          input: preview,
          timeout: 30000,
          env: {
            PATH: process.env.PATH,
            HOME: tmpdir(),
            XDG_CACHE_HOME: tmpdir(),
          },
        },
      );
      t.diagnostic(check.toString().trim());
      assert.ok(preview.toString("ascii").startsWith("ISO-10303-21;"));
      await click("确认写入项目");
      await page.locator("main .cad-info").waitFor();
      const approved = await get(path);
      assert.deepEqual(approved.Product.Designs, [d]);
      await page.locator("main .viewer canvas").waitFor();
      const step = await files("下载 STEP");
      assert.ok(step.equals(preview));
      await reopen();
      await page
        .locator(".stepper [aria-current][aria-label='打样验证']")
        .waitFor();
      const pack = await files("导出 ZIP");
      const zip = await JSZip.loadAsync(pack);
      assert.ok(step.equals(await zip.file("design.step").async("nodebuffer")));
      assert.deepEqual(
        JSON.parse(await zip.file("features-mm.json").async("string")),
        d.CAD,
      );
      const mesh = JSON.parse(await zip.file("基础检查.json").async("string"));
      assert.equal(mesh.check, "0 条边使用次数异常，0 个退化面");
      assert.equal(mesh.parts, 1);
      assert.ok(zip.file("geometry-mm.stl") && zip.file("design.glb"));
      t.diagnostic(
        "STEP " +
          step.length +
          " bytes, XYZ " +
          d.CAD.Size.join(" × ") +
          ", features " +
          d.CAD.Features.length,
      );
      if (process.env.STUDIO_TEST_EXPORT_DIR)
        await writeFile(
          join(process.env.STUDIO_TEST_EXPORT_DIR, item + ".zip"),
          pack,
        );

      assert.deepEqual(errors, []);
    },
  );
}
