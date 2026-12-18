import React, { useRef, useEffect } from "react";
import { X, Box, ArrowRight } from "lucide-react";
import { workflow } from "./workflow";
import { ProjectBrief } from "./ProjectBrief";
import { isStarting, Product, View, pages, usd } from "./model";
export function Modal({
  title,
  close,
  children,
}: {
  title: string;
  close: () => void;
  children: React.ReactNode;
}) {
  const dialog = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    dialog.current?.showModal();
  }, []);
  return (
    <dialog ref={dialog} onCancel={close}>
      <header>
        <h2>{title}</h2>
        <button aria-label="关闭" onClick={close}>
          <X />
        </button>
      </header>
      {children}
    </dialog>
  );
}
export function Field({
  title,
  value,
  set,
  type = "text",
  required = false,
  placeholder = "",
  min = 0,
  step = "any",
}: {
  title: string;
  value: string | number;
  set: (v: string) => void;
  type?: string;
  required?: boolean;
  placeholder?: string;
  min?: number;
  step?: string;
}) {
  return (
    <label>
      {title}
      {type === "area" ? (
        <textarea
          rows={3}
          value={value}
          required={required}
          placeholder={placeholder}
          onChange={(e) => set(e.target.value)}
        />
      ) : (
        <input
          type={type}
          min={min}
          step={step}
          required={required}
          maxLength={300}
          value={value}
          placeholder={placeholder}
          onChange={(e) => set(e.target.value)}
        />
      )}
    </label>
  );
}
export function Cover({ sample }: { sample: string }) {
  return sample ? (
    <img className="cover" src={"/samples/" + sample + ".jpg"} alt="" />
  ) : (
    <div className="cover placeholder">
      <Box size={44} strokeWidth={1.2} />
    </div>
  );
}
export function ProjectForm({
  initial,
  submit,
}: {
  initial: Product;
  submit: (p: Product) => void;
}) {
  const [v, set] = React.useState(initial);
  const creating = !initial.Name;
  return (
    <form
      onSubmit={(e) => {
        e.preventDefault();
        if (v.Name.trim()) submit({ ...v, Name: v.Name.trim() });
      }}
    >
      <Field
        title="项目标题"
        required
        placeholder="例如，定制宠物雕像"
        value={v.Name}
        set={(Name) => set({ ...v, Name })}
      />
      {!creating && (
        <>
          <section className="pair">
            <Field
              title="目标市场"
              required={!!v.Direction}
              value={v.Market}
              set={(Market) => set({ ...v, Market })}
            />
            <Field
              title="销售渠道"
              value={v.Channel}
              set={(Channel) => set({ ...v, Channel })}
            />
          </section>
          <Field
            title={v.Direction ? "需求摘要" : "产品想法"}
            required={!!v.Direction}
            type="area"
            placeholder="给谁使用？希望解决什么问题？"
            value={v.Idea}
            set={(Idea) => set({ ...v, Idea })}
          />
          {v.Direction && (
            <>
              {(
                [
                  ["Item", "商品方向"],
                  ["Audience", "目标用户"],
                  ["Goal", "项目目标"],
                  ["Constraints", "具体要求"],
                  ["Research", "调研问题"],
                ] as const
              ).map(([field, label]) => (
                <Field
                  key={field}
                  title={label}
                  type={
                    field === "Research" || field === "Constraints"
                      ? "area"
                      : "text"
                  }
                  required={field !== "Constraints"}
                  value={v.Direction![field]}
                  set={(value) =>
                    set({
                      ...v,
                      Direction: { ...v.Direction!, [field]: value },
                    })
                  }
                />
              ))}
            </>
          )}
        </>
      )}
      <button className="primary" disabled={!v.Name.trim()}>
        {initial.Name ? "保存项目" : "创建项目"}
        <ArrowRight />
      </button>
    </form>
  );
}
export function Overview(view: View) {
  const { p, go, preview } = view;
  const next = workflow(p, view.reportCount).current;
  const items = [
    view.reportCount + " 份报告 · " + p.Evidence.length + " 个竞品",
    p.Plans[p.Choice]?.Name || "待选定",
    p.Selected >= 0 ? usd(p.Quotes[p.Selected].Price) + " / 件" : "待询价",
    p.Designs.length + " 个版本",
    p.Reviews.at(-1)?.Status || "待评估",
  ];
  return (
    <>
      {isStarting(p) || p.Direction || preview ? (
        <ProjectBrief {...view} />
      ) : (
        <article className="intro">
          <Cover sample={p.Sample} />
          <div>
            <small>
              {[p.Market, p.Channel, p.Sample ? "示例项目" : ""]
                .filter(Boolean)
                .join(" · ") || "产品简介"}
            </small>
            <p>
              {p.Idea || "可以在「编辑项目」中补充目标人群与预计交付条件。"}
            </p>
            {next === 0 && (
              <button className="primary" onClick={() => view.ask("")}>
                和助手梳理需求 <ArrowRight />
              </button>
            )}
          </div>
        </article>
      )}
      {!isStarting(p) && (
        <>
          <h2>项目资料</h2>
          {items.map((v, i) => (
            <button key={i} className="line" onClick={() => go(i + 1)}>
              {pages[i + 1]}
              <small>{v}</small>
              <ArrowRight />
            </button>
          ))}
        </>
      )}
    </>
  );
}
