import React, { useEffect, useState } from "react";
import { Group, Object3D } from "three";
import { Design, View, api, asset, cadUrl } from "./model";
import { Field } from "./ui";
import Viewer from "./Viewer";
import { source, compose, exportModel, dispose, modelUrl } from "./geometry";
import { download } from "./download";
export default function Studio({ project, p, save, imageAI, ask, go }: View) {
  const plan = p.Plans[p.Choice];
  const [version, select] = useState(p.Designs.length - 1);
  const [d, set] = useState<Design>(
    () =>
      p.Designs.at(-1) || {
        Name: "初稿",
        Model: "",
        Image: "",
        Height: plan?.Height || 100,
        Base: p.Sample ? 80 : 0,
        Label: "",
        Note: "",
        Plan: plan?.Name || p.Name,
      },
  );
  const [group, display] = useState<Group>();
  const [busy, wait] = useState(false);
  const [error, fail] = useState("");
  const id = project.ID;
  const solid = cadUrl(id, version + 1);
  const url = d.CAD ? solid + "/stl" : modelUrl(id, p, d);
  const valid =
    d.Height > 0 &&
    d.Height <= 10000 &&
    d.Base >= 0 &&
    d.Base <= 500 &&
    Boolean(d.Base || url) &&
    (!d.Label || d.Base >= 30);
  const [loaded, setLoaded] = useState<{ url: string; body: Object3D }>();
  // The source owns geometry and textures. Parameter changes only rebuild
  // the stand and transform. A URL change disposes the source exactly once.
  useEffect(() => {
    setLoaded(undefined);
    if (!url) return;
    const controller = new AbortController();
    let body: Object3D | undefined;
    fail("");
    source(url, controller.signal)
      .then((item) => {
        if (controller.signal.aborted) {
          dispose(item);
          return;
        }
        body = item;
        setLoaded({ url, body });
      })
      .catch(() => {
        if (!controller.signal.aborted)
          fail("模型无法读取，请检查文件及内嵌材质。");
      });
    return () => {
      controller.abort();
      if (body) dispose(body);
    };
  }, [url]);
  useEffect(() => {
    display(undefined);
    if (!valid || (url && loaded?.url !== url)) return;
    const body = url ? loaded?.body : undefined;
    let model: Group | undefined;
    const timer = setTimeout(() => {
      try {
        model = compose(body, d);
        display(model);
      } catch {
        fail("模型无法读取，请检查文件及尺寸。");
      }
    }, 180);
    return () => {
      clearTimeout(timer);
      body?.removeFromParent();
      if (model) dispose(model);
    };
  }, [url, loaded, d.Height, d.Base, d.Label, valid]);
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
        <h2>设计空间</h2>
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
            {version < 0 && <option value={-1}>导入版本</option>}
            {p.Designs.map((v, i) => (
              <option key={i} value={i}>
                V{i + 1} · {v.Name}
              </option>
            ))}
          </select>
        )}
      </header>
      <article className="cad-action">
        <div>
          <strong>{plan?.Name || "从商品方案开始"}</strong>
          <small>
            {plan
              ? "按已采用方案生成单件实体，确认前可预览并核对 STEP。"
              : "采用一份规格方案后，可以让助手建立实体模型。"}
          </small>
        </div>
        {plan ? (
          <button
            className="primary"
            onClick={() =>
              ask(
                "按已采用的「" +
                  plan.Name +
                  "」生成主体 CAD，保留关键尺寸与功能结构。请注明打样前仍要核对的细节。",
                4,
                "cad",
              )
            }
          >
            生成 CAD
          </button>
        ) : (
          <button className="outline" onClick={() => go(2)}>
            选择方案
          </button>
        )}
      </article>
      <div className="studio">
        <section>
          {group ? (
            <Viewer group={group} />
          ) : (
            <p>
              {!valid
                ? !url && !d.Base
                  ? "等待生成 CAD 或导入模型。也可以输入直径，单独设计底座。"
                  : "请检查尺寸。刻字底座直径至少 30 mm。"
                : "等待有效模型…"}
            </p>
          )}
          <header className="row">
            {d.CAD && (
              <a className="cad-link" href={solid + "/step"} download>
                下载 STEP
              </a>
            )}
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
        {d.CAD ? (
          <section className="cad-info">
            <small>V{version + 1} · STEP 实体</small>
            <h2>{d.Name}</h2>
            <p>{d.Plan}</p>
            <strong>
              {d.CAD.Size.map((v) => +v.toFixed(3)).join(" × ")} mm
            </strong>
            <small>
              长 × 宽 × 高 · 体积 {(d.CAD.Volume / 1000).toFixed(2)} cm³
            </small>
            <p>{d.Note}</p>
            <details>
              <summary>建模特征 · {d.CAD.Features.length}</summary>
              {d.CAD.Features.map((f, i) => (
                <p key={i}>
                  {i + 1}. {f.Op === "add" ? "添加" : "切除"} {f.Width} ×{" "}
                  {f.Depth} × {f.Height} mm · R{f.Radius}
                  <br />
                  中心 ({f.X}, {f.Y}) · Z {f.Z}
                </p>
              ))}
            </details>
            <button className="outline" onClick={() => go(5)}>
              查看打样包
            </button>
            <button
              className="outline"
              onClick={() => {
                select(-1);
                set({
                  Name: "导入版本",
                  Height: plan?.Height || 100,
                  Plan: plan?.Name || p.Name,
                  Model: "",
                  Image: "",
                  Note: "",
                  Base: 0,
                  Label: "",
                });
              }}
            >
              导入其他模型
            </button>
            {error && <small role="alert">{error}</small>}
          </section>
        ) : (
          <form
            onSubmit={(e) => {
              e.preventDefault();
              process(async () => {
                if (
                  await save({
                    Designs: [
                      ...p.Designs,
                      { ...d, Plan: plan?.Name || p.Name },
                    ],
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
            {imageAI && (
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
                生成概念图 · 使用 OpenAI 额度
              </button>
            )}
            {error && <small role="alert">{error}</small>}
            <button className="primary" disabled={busy || !group}>
              {busy ? "处理中…" : "保存为 V" + (p.Designs.length + 1)}
            </button>
          </form>
        )}
      </div>
    </>
  );
}
