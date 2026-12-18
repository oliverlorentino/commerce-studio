import React, { useState } from "react";
import { Plus, Sparkles, PenLine } from "lucide-react";
import { View, Evidence, usd, amount, researchPrompt } from "./model";
import { Input, values } from "./forms";
import { Reports } from "./Reports";
import { Modal } from "./ui";
export function Research(view: View) {
  const { p, save, ask, reportCount, researchFocus } = view;
  const [reports, showReports] = useState(
    !p.Evidence.length || reportCount > 0,
  );
  React.useEffect(() => {
    if (researchFocus) showReports(!!researchFocus.report);
  }, [researchFocus]);
  const start = () =>
    ask(
      p.Direction || p.Idea
        ? researchPrompt(p)
        : "请按当前需求调研不同商品方向，比较价格、使用场景和风险。",
      true,
    );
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
    if (await save({ Evidence: rows })) {
      set(-1);
      showReports(false);
    }
  }
  return (
    <>
      <header className="research-bar">
        <div className="report-switch">
          <button aria-pressed={reports} onClick={() => showReports(true)}>
            调研报告 <span>{reportCount}</span>
          </button>
          <button aria-pressed={!reports} onClick={() => showReports(false)}>
            竞品库 <span>{p.Evidence.length}</span>
          </button>
        </div>
        <div className="research-tools">
          <button className="outline" onClick={() => set(p.Evidence.length)}>
            <Plus />
            添加竞品
          </button>
          <button className="primary" onClick={start}>
            <Sparkles />
            {reportCount ? "补充调研" : "发起调研"}
          </button>
        </div>
      </header>
      {reports ? (
        <Reports key={researchFocus?.version} view={view} />
      ) : (
        <>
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
            <p>
              这里仅收录已确认的具体商品。调研报告中的候选方向会保留在「调研报告」中。
            </p>
          )}
          <button
            className="outline"
            onClick={() =>
              ask(
                selected.length
                  ? "对比以下竞品的规格、差异和定价，提炼商品机会：" +
                      selected
                        .map(
                          (i) => p.Evidence[i].Name + " " + p.Evidence[i].SKU,
                        )
                        .join("、")
                  : researchPrompt(p),
                selected.length === 0,
              )
            }
          >
            <Sparkles />
            {selected.length ? "分析所选竞品" : "准备调研问题"}
          </button>
        </>
      )}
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
