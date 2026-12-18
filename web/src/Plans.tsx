import React, { useState } from "react";
import { Plus, Sparkles, Check } from "lucide-react";
import { View, Plan } from "./model";
import { Input, values } from "./forms";
import { Modal } from "./ui";
export function Plans({ p, save, ask, go }: View) {
  const [open, set] = useState(false);
  const current = p.Plans[p.Choice];
  async function submit(e: React.FormEvent<HTMLFormElement>) {
    const v = values(e);
    const plan: Plan = {
      Name: v("name"),
      Material: v("material"),
      Process: v("process"),
      Customization: v("custom"),
      Spec: v("spec"),
      Height: Number(v("height")),
    };
    if (await save({ Plans: [...p.Plans, plan] })) set(false);
  }
  return (
    <>
      {p.Direction && (
        <section className="plan-context">
          <small>已确认的商品方向</small>
          <h2>{p.Direction.Item}</h2>
          <p>
            {[p.Market, p.Direction.Audience, p.Direction.Goal]
              .filter(Boolean)
              .join(" · ")}
          </p>
          {p.Direction.Constraints && <small>{p.Direction.Constraints}</small>}
        </section>
      )}
      <header>
        <h2>商品规格书</h2>
        <button className="primary" onClick={() => set(true)}>
          <Plus />
          新建方案
        </button>
      </header>
      {!p.Plans.length && (
        <p>把一个商品方向写成可询价的规格。每个尺寸或工艺可以单独创建方案。</p>
      )}
      {p.Plans.map((v, i) => (
        <article className={p.Choice === i ? "chosen" : ""} key={i}>
          <header>
            <strong>{v.Name}</strong>
            <button
              className="outline"
              onClick={() =>
                p.Choice === i
                  ? go(3)
                  : save({
                      Choice: i,
                      Selected: -1,
                      Costs: { ...p.Costs, Production: 0 },
                    })
              }
            >
              {p.Choice === i ? (
                <>
                  <Check />
                  已选 · 去询价
                </>
              ) : (
                "采用方案"
              )}
            </button>
          </header>
          <p>
            {[v.Height + " mm", v.Material, v.Process, v.Customization]
              .filter(Boolean)
              .join(" · ")}
          </p>
          {v.Spec}
        </article>
      ))}
      <button
        className="outline"
        onClick={() =>
          ask("结合调研资料提出具体的商品规格与可验证的卖点，列出尚缺的证据。")
        }
      >
        <Sparkles />
        讨论商品机会
      </button>
      {open && (
        <Modal title="新建方案" close={() => set(false)}>
          <form onSubmit={submit}>
            <Input name="name" label="方案名称 / SKU" required />
            <section className="pair">
              <Input
                name="height"
                number
                label="目标高度（mm）"
                required
                value={current?.Height || 100}
              />
              <Input name="material" label="材质" value={current?.Material} />
            </section>
            <Input name="process" label="生产工艺" value={current?.Process} />
            <Input
              name="custom"
              label="可定制内容及限制"
              value={current?.Customization}
            />
            <label>
              结构、卖点和待验证项
              <textarea name="spec" defaultValue={current?.Spec || p.Idea} />
            </label>
            <button className="primary">保存方案</button>
          </form>
        </Modal>
      )}
    </>
  );
}
