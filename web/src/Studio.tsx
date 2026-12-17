import React, { useEffect, useState } from "react";
import { Group } from "three";
import { Design, View, api, asset } from "./model";
import { Field } from "./ui";
import Viewer from "./Viewer";
import { assemble, exportModel, dispose, modelUrl } from "./geometry";
import { download } from "./download";
export default function Studio({ project, p, save, ai }: View) {
  const plan = p.Plans[p.Choice];
  const [version, select] = useState(p.Designs.length - 1);
  const [d, set] = useState<Design>(
    () =>
      p.Designs.at(-1) || {
        Name: "初稿",
        Model: "",
        Image: "",
        Height: plan?.Height || 100,
        Base: 80,
        Label: "",
        Note: "",
        Plan: plan?.Name || p.Name,
      },
  );
  const [group, display] = useState<Group>();
  const [busy, wait] = useState(false);
  const [error, fail] = useState("");
  const id = project.ID;
  const url = modelUrl(id, p, d);
  const valid =
    d.Height > 0 &&
    d.Height <= 10000 &&
    d.Base >= 0 &&
    d.Base <= 500 &&
    Boolean(d.Base || url) &&
    (!d.Label || d.Base >= 30);
  useEffect(() => {
    let live = true,
      model: Group | undefined;
    display(undefined);
    if (!valid) return;
    fail("");
    const timer = setTimeout(async () => {
      try {
        model = await assemble(url, d);
        if (live) display(model);
        else dispose(model);
      } catch {
        if (live) fail("模型无法读取，请检查文件及内嵌材质。");
      }
    }, 180);
    return () => {
      live = false;
      clearTimeout(timer);
      if (model) dispose(model);
    };
  }, [url, d.Height, d.Base, d.Label, valid]);
  async function process(task: () => Promise<void>) {
    wait(true);
    fail("");
    try {
      await task();
    } catch (e) {
      fail(String(e));
    } finally {
      wait(false);
    }
  }
  function upload(file: File | undefined, key: "Image" | "Model") {
    if (!file) return;
    process(async () => {
      if (file.size > 24 * 1024 * 1024) throw Error("单个文件最大 24 MB");
      const id = await api<string>("projects/" + project.ID + "/assets", file);
      set((old) => ({ ...old, [key]: id }));
    });
  }
  return (
    <>
      <header>
        <h2>模型与概念图</h2>
        {p.Designs.length > 0 && (
          <select
            aria-label="历史版本"
            disabled={busy}
            value={version}
            onChange={(e) => {
              const i = Number(e.target.value);
              select(i);
              set(p.Designs[i]);
              fail("");
            }}
          >
            {p.Designs.map((v, i) => (
              <option key={i} value={i}>
                V{i + 1} · {v.Name}
              </option>
            ))}
          </select>
        )}
      </header>
      <div className="studio">
        <section>
          {group ? (
            <Viewer group={group} />
          ) : (
            <p>
              {!valid
                ? "请检查尺寸。刻字底座直径至少 30 mm。"
                : "等待有效模型…"}
            </p>
          )}
          <header className="row">
            {(["glb", "stl"] as const).map((fmt) => (
              <button
                key={fmt}
                disabled={busy || !group}
                className="outline"
                onClick={() =>
                  process(async () =>
                    download(await exportModel(group!, fmt), "design." + fmt),
                  )
                }
              >
                下载 {fmt.toUpperCase()}
              </button>
            ))}
          </header>
          {d.Image && (
            <img className="concept" alt="概念图" src={asset(id, d.Image)} />
          )}
        </section>
        <form
          onSubmit={(e) => {
            e.preventDefault();
            process(async () => {
              if (
                await save({
                  Designs: [...p.Designs, { ...d, Plan: plan?.Name || p.Name }],
                })
              )
                select(p.Designs.length);
            });
          }}
        >
          <Field
            title="版本名称"
            value={d.Name}
            required
            set={(Name) => set({ ...d, Name })}
          />
          <label>
            主体模型 · GLB / STL
            <input
              type="file"
              accept=".glb,.stl"
              disabled={busy}
              onChange={(e) => upload(e.target.files?.[0], "Model")}
            />
          </label>
          {url ? (
            <Field
              title="主体高度（mm）"
              type="number"
              min={0.1}
              value={d.Height}
              set={(v) => set({ ...d, Height: Number(v) })}
            />
          ) : (
            <small>可先制作刻字底座，再导入主体模型。</small>
          )}
          <Field
            title="附加底座直径（mm，0 关闭）"
            type="number"
            value={d.Base}
            set={(v) => set({ ...d, Base: Number(v) })}
          />
          <label>
            浮雕文字（英文与数字）
            <input
              maxLength={16}
              pattern="[A-Za-z0-9 ]*"
              value={d.Label}
              onChange={(e) =>
                set({
                  ...d,
                  Label: e.target.value.replace(/[^a-zA-Z0-9 ]/g, ""),
                })
              }
            />
          </label>
          <label>
            参考图 · PNG / JPG
            <input
              type="file"
              accept=".png,.jpg,.jpeg"
              disabled={busy}
              onChange={(e) => upload(e.target.files?.[0], "Image")}
            />
          </label>
          <Field
            title="设计要求与说明"
            type="area"
            value={d.Note}
            set={(Note) => set({ ...d, Note })}
          />
          {ai && (
            <button
              type="button"
              disabled={busy}
              className="outline"
              onClick={() =>
                process(async () => {
                  const Image = await api<string>(
                    "projects/" + id + "/assistant",
                    {
                      Mode: "image",
                      Question: JSON.stringify(plan || p.Idea) + d.Note,
                    },
                  );
                  set((old) => ({ ...old, Image }));
                })
              }
            >
              生成概念图 · 使用 API 额度
            </button>
          )}
          {error && <small role="alert">{error}</small>}
          <button className="primary" disabled={busy || !group}>
            {busy ? "处理中…" : "保存为 V" + (p.Designs.length + 1)}
          </button>
        </form>
      </div>
    </>
  );
}
