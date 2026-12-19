import React, { useState, useEffect } from "react";
import { Plus, Sparkles } from "lucide-react";
import { View, Quote, Costs, usd, amount, api, planSize } from "./model";
import { Input, values } from "./forms";
import { Modal } from "./ui";
const fields: Record<keyof Costs, string> = {
  Sale: "售价",
  Production: "生产报价",
  Labor: "设计与人工",
  Shipping: "国际运费",
  Packaging: "包装",
  Risk: "返工和补发",
  Other: "获客及其他税费",
  Rate: "平台与支付费率 %",
  Target: "目标利润率 %",
};
interface Result {
  Total: number;
  Contribution: number;
  Minimum: number;
  Ceiling: number;
}
export function Supply({ p, save, ask }: View) {
  const [open, set] = useState(false);
  const [c, update] = useState(p.Costs);
  const [profit, result] = useState<Result>();
  const [warning, warn] = useState("");
  const [inquiry, write] = useState("");
  const plan = p.Plans[p.Choice];
  const version = p.Designs.length ? "V" + p.Designs.length : "初询";
  useEffect(() => {
    const ctl = new AbortController();
    result(undefined);
    warn("");
    const timer = setTimeout(
      () =>
        api<Result>("profit", c, "POST", ctl.signal)
          .then((v) => {
            if (!ctl.signal.aborted) result(v);
          })
          .catch((e) => {
            if (!ctl.signal.aborted) warn(String(e));
          }),
      150,
    );
    return () => {
      ctl.abort();
      clearTimeout(timer);
    };
  }, [c]);
  async function submit(e: React.FormEvent<HTMLFormElement>) {
    const v = values(e);
    const q: Quote = {
      Supplier: v("name"),
      Process: v("process"),
      MOQ: Number(v("moq")),
      Days: Number(v("days")),
      Price: amount(v("price")),
      Source: v("source"),
      Plan: plan?.Name || p.Name,
      Design: version,
    };
    if (await save({ Quotes: [...p.Quotes, q] })) set(false);
  }
  return (
    <>
      <header>
        <h2>供应商报价</h2>
        <button className="primary" onClick={() => set(true)}>
          <Plus />
          录入报价
        </button>
      </header>
      <p>
        {plan?.Name || p.Name} · {version}
      </p>
      {p.Quotes.map((q, i) => (
        <article key={i} className={i === p.Selected ? "chosen" : ""}>
          <header>
            <strong>
              {q.Supplier} · {usd(q.Price)}
            </strong>
            <button
              className="outline"
              onClick={async () => {
                const costs = { ...c, Production: q.Price };
                if (await save({ Selected: i, Costs: costs })) update(costs);
              }}
            >
              {p.Selected === i ? "已采用" : "采用报价"}
            </button>
          </header>
          <p>
            {q.Plan} · {q.Design} · {q.Process} · 起订 {q.MOQ} 件 · {q.Days} 天
          </p>
          <small>{q.Source}</small>
          {(q.Plan !== (plan?.Name || p.Name) || q.Design !== version) && (
            <p className="warning">与当前方案或版本不符，请复核报价。</p>
          )}
        </article>
      ))}
      <header className="row">
        <button
          className="outline"
          onClick={() =>
            write(
              "您好，请为" +
                (plan?.Name || p.Name) +
                "（" +
                version +
                "）报价。" +
                (plan
                  ? [
                      planSize(plan),
                      plan.Material,
                      plan.Process,
                      plan.Customization,
                      plan.Spec,
                    ].join("，")
                  : p.Idea) +
                "。请分别说明样品与批量单价、起订量、交期、文件要求、最小细节、包装尺寸和毛重。",
            )
          }
        >
          起草询价
        </button>
        <button
          onClick={() =>
            ask("搜索与当前方案匹配的供应商，给出链接、匹配理由和待确认工艺。")
          }
        >
          <Sparkles />
          寻找供应商
        </button>
      </header>
      {inquiry && (
        <textarea
          aria-label="询价草稿"
          rows={5}
          value={inquiry}
          onChange={(e) => write(e.target.value)}
        />
      )}
      <h2>单件利润测算 · USD</h2>
      <form
        onSubmit={(e) => {
          e.preventDefault();
          save({
            Costs: c,
            Selected:
              c.Production === p.Quotes[p.Selected]?.Price ? p.Selected : -1,
          });
        }}
      >
        <div className="numbers" key={p.Selected + ":" + p.Costs.Production}>
          {(Object.keys(fields) as (keyof Costs)[]).map((key) => (
            <label key={key}>
              {fields[key]}
              <input
                type="number"
                min="0"
                step=".01"
                required
                defaultValue={c[key] / 100}
                onChange={(e) =>
                  update({ ...c, [key]: amount(e.target.value) })
                }
              />
            </label>
          ))}
        </div>
        <small>
          按当前输入估算，未计费用按 0 处理。费率与目标利润率之和须小于 100%。
        </small>
        {warning && <p role="alert">{warning}</p>}
        {profit && (
          <article className="numbers">
            {[
              ["变动成本", usd(profit.Total)],
              ["贡献利润", usd(profit.Contribution)],
              [
                "贡献利润率",
                c.Sale
                  ? ((100 * profit.Contribution) / c.Sale).toFixed(1) + "%"
                  : "—",
              ],
              ["生产成本上限", usd(profit.Ceiling)],
              ["最低售价", usd(profit.Minimum)],
            ].map(([k, v]) => (
              <div key={k}>
                <small>{k}</small>
                <h2>{v}</h2>
              </div>
            ))}
          </article>
        )}
        <button
          className="primary"
          disabled={!profit || JSON.stringify(c) === JSON.stringify(p.Costs)}
        >
          保存测算
        </button>
      </form>
      {open && (
        <Modal title="录入报价" close={() => set(false)}>
          <form onSubmit={submit}>
            <Input label="供应商" name="name" required />
            <Input name="process" label="工艺" value={plan?.Process} />
            <Input name="price" label="生产单价（USD）" number required />
            <section className="pair">
              <Input name="moq" label="起订量（件）" number required />
              <Input name="days" label="交期（天）" number required />
            </section>
            <Input name="source" label="来源、有效期和包含项" required />
            <button className="primary">保存报价</button>
          </form>
        </Modal>
      )}
    </>
  );
}
