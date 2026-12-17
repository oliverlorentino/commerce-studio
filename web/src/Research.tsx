import React, { useState } from "react";
import { Plus, Sparkles, PenLine } from "lucide-react";
import { View, Evidence, usd, amount, researchPrompt } from "./model";
import { Input, values } from "./forms";
import { Modal } from "./ui";
export function Research({ p, save, ask }: View) {
  const [index, set] = useState(-1);
  const item = p.Evidence[index];
  const [selected, choose] = useState<number[]>([]);
  async function submit(e: React.FormEvent<HTMLFormElement>) {
    const v = values(e);
    const rows = [...p.Evidence];
    const entry: Evidence = {
      Name: v("name"),
      Source: v("source"),
      SKU: v("sku"),
      Finding: v("finding"),
      Price: amount(v("price")),
    };
    rows[index] = entry;
    if (await save({ Evidence: rows })) set(-1);
  }
  return (
    <>
      <header>
        <h2>竞品与证据</h2>
        <button className="primary" onClick={() => set(p.Evidence.length)}>
          <Plus />
          添加竞品
        </button>
      </header>
      {p.Direction && (
        <div className="research-focus">
          <small>本轮调研问题</small>
          <p>{p.Direction.Research}</p>
        </div>
      )}
      <div className="table">
        <table>
          <thead>
            <tr>
              <th></th>
              <th>商品与规格</th>
              <th>价格 / USD</th>
              <th>发现与来源</th>
              <th />
            </tr>
          </thead>
          <tbody>
            {p.Evidence.map((x, i) => (
              <tr key={i}>
                <td>
                  <input
                    type="checkbox"
                    aria-label={"选择" + x.Name}
                    checked={selected.includes(i)}
                    onChange={(e) =>
                      choose(
                        e.target.checked
                          ? [...selected, i]
                          : selected.filter((j) => i !== j),
                      )
                    }
                  />
                </td>
                <td>
                  {x.Name}
                  <small>{x.SKU}</small>
                </td>
                <td>{x.Price ? usd(x.Price) : "待核实"}</td>
                <td>
                  {x.Finding}
                  {/^https?:\/\//i.test(x.Source) ? (
                    <small>
                      <a href={x.Source} target="_blank" rel="noreferrer">
                        查看来源 ↗
                      </a>
                    </small>
                  ) : (
                    <small>{x.Source}</small>
                  )}
                </td>
                <td>
                  <button aria-label="编辑竞品" onClick={() => set(i)}>
                    <PenLine />
                  </button>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      {!p.Evidence.length && (
        <p>添加具体规格、成交条件和来源，或用助手发起联网调研。</p>
      )}
      <button
        className="outline"
        onClick={() =>
          ask(
            selected.length
              ? "对比以下竞品的规格、差异和定价，提炼商品机会：" +
                  selected
                    .map((i) => p.Evidence[i].Name + " " + p.Evidence[i].SKU)
                    .join("、")
              : researchPrompt(p),
            selected.length === 0,
          )
        }
      >
        <Sparkles />
        {selected.length ? "分析所选竞品" : "准备调研问题"}
      </button>
      {index >= 0 && (
        <Modal title={item ? "编辑竞品" : "添加竞品"} close={() => set(-1)}>
          <form onSubmit={submit}>
            <Input label="商品名称" name="name" value={item?.Name} required />
            <Input label="规格 / 包含内容" name="sku" value={item?.SKU} />
            <Input
              label="售价（USD，未知可留空）"
              number
              name="price"
              value={item?.Price ? item.Price / 100 : ""}
            />
            <Input
              label="来源链接或记录"
              name="source"
              value={item?.Source}
              required
            />
            <Input
              label="消费者反馈与发现"
              name="finding"
              value={item?.Finding}
            />
            <button className="primary">保存竞品</button>
          </form>
        </Modal>
      )}
    </>
  );
}
