import { pages, Product } from "./model";
import { type TaskRecord, publishedReport } from "./useTasks";

// Derive progress from durable outputs. Opening a stage never completes it.
export function workflow(p: Product, reports: number) {
  const plan = p.Plans[p.Choice];
  const quote = p.Quotes[p.Selected];
  const design = p.Designs.at(-1);
  const sample = p.Reviews.filter(
    (r) => r.Design === "V" + p.Designs.length,
  ).at(-1);
  const brief = !!(p.Direction || p.Idea.trim());
  const evidence = !!p.Evidence.length;
  const done = [
    brief || reports > 0 || evidence,
    evidence || (reports > 0 && !!p.Direction),
    !!plan,
    !!quote && p.Costs.Sale > 0 && quote.Plan === plan?.Name,
    !!design && design.Plan === plan?.Name,
    !!design && design.Plan === plan?.Name && sample?.Status === "验收通过",
  ];
  const next = done.indexOf(false);
  const goals = [
    "说说要做什么、卖给谁。形式没定也可以先调研。",
    reports && !p.Direction
      ? "比较候选方向，选定要开发的商品。"
      : "核对市场资料，确定值得验证的方向。",
    "把产品方向细化成可询价的规格，采用一个方案。",
    "采用供应商报价，保存售价与成本测算。",
    "为选定方案保存一个设计版本，用于打样。",
    sample?.Status === "需修改" || sample?.Status === "验收失败"
      ? "根据反馈修改设计，再提交新版本。"
      : "导出打样包，记录最新版本的验收结果。",
  ];
  return { done, current: next < 0 ? 5 : next, finished: next < 0, goals };
}

export function taskPage(t: TaskRecord) {
  if (t.Mode === "cad") return 4;
  if (t.Mode === "plan") return 2;
  if (publishedReport(t) || t.Mode === "explore" || t.Mode === "compare")
    return 1;
  if (t.Mode === "profit" || t.Mode === "quotes") return 3;
  if (t.Mode === "budget") return 2;
  if (t.Stage === "概览") return 0;
  return Math.max(0, pages.indexOf(t.Stage));
}
