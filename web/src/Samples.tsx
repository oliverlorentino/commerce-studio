import React, { useState } from "react";
import JSZip from "jszip";
import { View, asset, cadUrl } from "./model";
import { assemble, dispose, exportModel, modelUrl, inspect } from "./geometry";
import { download } from "./download";
import { Field } from "./ui";
export default function Samples({ p, project, save, go }: View) {
  const [index, set] = useState(p.Designs.length - 1);
  const [comment, write] = useState("");
  const [status, choose] = useState("待评估");
  const [busy, wait] = useState(false);
  const [label, personalize] = useState("");
  const [err, fail] = useState("");
  const design = p.Designs[index];
  if (!design)
    return (
      <article>
        <p>保存一个设计版本后，就可以生成供应商打样包并记录反馈。</p>
        <button className="primary" onClick={() => go(4)}>
          前往设计空间
        </button>
      </article>
    );
  const plan = p.Plans.find((v) => v.Name === design.Plan);
  const id = project.ID;
  async function pack() {
    wait(true);
    fail("");
    try {
      const d =
        label && !design.CAD
          ? {
              ...design,
              Base: design.Base || Math.max(40, design.Height),
              Label: label,
            }
          : design;
      const solid = cadUrl(id, index + 1);
      const url = d.CAD ? solid + "/stl" : modelUrl(id, p, d);
      const group = await assemble(url, d);
      try {
        const zip = new JSZip();
        const report = inspect(group);
        if (d.CAD) {
          const step = await fetch(solid + "/step");
          if (!step.ok) throw Error("STEP 读取失败，未生成打样包");
          zip.file("design.step", await step.arrayBuffer());
          zip.file("features-mm.json", JSON.stringify(d.CAD, null, 2));
        }
        zip.file("design.glb", await exportModel(group, "glb"));
        zip.file("geometry-mm.stl", await exportModel(group, "stl"));
        zip.file(
          "打样要求.txt",
          [
            p.Name,
            "V" + (index + 1) + " " + design.Name,
            design.Plan,
            plan?.Material,
            plan?.Process,
            plan?.Customization,
            plan?.Spec,
            design.Note,
            "尺寸 XYZ（Y 向上） " + report.size + " mm",
            "附加底座直径 " + d.Base + " mm",
            "刻字 " + (d.Label || "无"),
            "STL 采用毫米和 Z 向上，颜色以参考图和 GLB 为准。",
            "请评估零件连接、壁厚、最小细节、刻字位置、稳定性和包装。请提供样品报价与交期。",
          ]
            .filter(Boolean)
            .join("\n"),
        );
        zip.file("基础检查.json", JSON.stringify(report, null, 2));
        if (d.Image || p.Sample) {
          const response = await fetch(
            d.Image ? asset(id, d.Image) : "/samples/" + p.Sample + ".jpg",
          );
          if (!response.ok) throw Error("参考图读取失败");
          const image = await response.blob();
          zip.file(
            image.type === "image/png" ? "reference.png" : "reference.jpg",
            image,
          );
        }
        download(
          await zip.generateAsync({ type: "blob" }),
          "sample-V" + (index + 1) + ".zip",
        );
      } finally {
        dispose(group);
      }
    } catch (e) {
      fail(String(e));
    } finally {
      wait(false);
    }
  }
  return (
    <>
      <header>
        <h2>供应商打样包</h2>
        <select
          aria-label="打样版本"
          value={index}
          disabled={busy}
          onChange={(e) => {
            personalize("");
            set(Number(e.target.value));
          }}
        >
          {p.Designs.map((d, i) => (
            <option key={i} value={i}>
              V{i + 1} · {d.Name}
            </option>
          ))}
        </select>
      </header>
      <article>
        <strong>{design.Plan}</strong>
        <p>
          {design.CAD ? "STEP 实体、建模参数、" : ""}打样说明、模型检查记录、GLB
          和 STL 文件。说明会包含当前版本设计备注，请在发送前核对。
        </p>
        {!design.CAD && (
          <label>
            模拟客户刻字（英文或数字，可选）
            <input
              value={label}
              maxLength={16}
              onChange={(e) =>
                personalize(e.target.value.replace(/[^A-Za-z0-9 ]/g, ""))
              }
            />
          </label>
        )}
        {!design.CAD && label && !design.Base && (
          <small>
            模拟订单会附加直径 {Math.max(40, design.Height)} mm 的底座。
          </small>
        )}
        <header className="row">
          <button disabled={busy} className="primary" onClick={pack}>
            {busy ? "打包中…" : "导出 ZIP"}
          </button>
        </header>
        {err && <p role="alert">{err}</p>}
      </article>
      <h2>打样与验收记录</h2>
      <form
        onSubmit={async (e) => {
          e.preventDefault();
          if (
            await save({
              Reviews: [
                ...p.Reviews,
                { Design: "V" + (index + 1), Status: status, Comment: comment },
              ],
            })
          )
            write("");
        }}
      >
        <select
          aria-label="打样状态"
          value={status}
          onChange={(e) => choose(e.target.value)}
        >
          {[
            "待评估",
            "需修改",
            "供应商确认可打样",
            "打样中",
            "验收通过",
            "验收失败",
          ].map((v) => (
            <option key={v}>{v}</option>
          ))}
        </select>
        <Field
          title="反馈、实际费用与交期"
          type="area"
          value={comment}
          set={write}
          required
        />
        <button className="outline">记录反馈</button>
      </form>
      {p.Reviews.slice()
        .reverse()
        .map((r, i) => (
          <article key={i}>
            <strong>
              {r.Design} · {r.Status}
            </strong>
            <p>{r.Comment}</p>
          </article>
        ))}
    </>
  );
}
