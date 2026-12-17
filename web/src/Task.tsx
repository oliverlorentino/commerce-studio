import React from "react";
import { BriefDetails } from "./ProjectBrief";
import { Message, usd } from "./model";
export function Task({
  msg,
  decide,
  busy,
  stale,
}: {
  msg: Message;
  decide: (apply: boolean) => void;
  busy: boolean;
  stale: boolean;
}) {
  const draft = msg.Draft;
  return (
    <section className="task">
      <p className="question">{msg.Question}</p>
      {msg.Steps?.map((s, i) => (
        <small className="trace" key={i}>
          {s}
        </small>
      ))}
      <p>{msg.Answer}</p>
      {!!msg.Sources?.length && (
        <details>
          <summary>检索来源 · {msg.Sources.length}</summary>
          {msg.Sources.filter((u) => /^https?:\/\//i.test(u)).map((u) => (
            <small key={u}>
              <a href={u} target="_blank" rel="noreferrer">
                {u}
              </a>
            </small>
          ))}
        </details>
      )}
      {draft && msg.Decision === "pending" && (
        <div className="proposal">
          <strong>
            {draft.Brief ? "待确认的项目需求" : "待确认的新增内容"}
          </strong>
          {draft.Brief && <BriefDetails brief={draft.Brief} compact />}
          {draft.Evidence?.map((v, i) => (
            <div key={i}>
              <b>
                {v.Name} · {v.Price ? usd(v.Price) : "价格未知"}
              </b>
              {v.SKU}
              <p>{v.Finding}</p>
              {/^https?:\/\//i.test(v.Source) && (
                <a href={v.Source} target="_blank" rel="noreferrer">
                  核对原始来源 ↗
                </a>
              )}
            </div>
          ))}
          {draft.Plans?.map((v, i) => (
            <div key={i}>
              <b>
                {v.Name} · {v.Height} mm
              </b>
              {[v.Material, v.Process, v.Customization]
                .filter(Boolean)
                .join(" · ")}
              <p>{v.Spec}</p>
            </div>
          ))}
          {draft.Design && (
            <div>
              <b>{draft.Design.Name}</b>主体高度 {draft.Design.Height} mm ·
              底座直径 {draft.Design.Base} mm · 刻字{" "}
              {draft.Design.Label || "无"}
              <p>{draft.Design.Note}</p>
            </div>
          )}
          {stale && (
            <p>草稿依据的项目版本已过期或未知，请核对最新资料后重新生成。</p>
          )}
          <header>
            <button
              className="outline"
              disabled={busy}
              onClick={() => decide(false)}
            >
              放弃
            </button>
            <button
              className="primary"
              disabled={busy || stale}
              onClick={() => decide(true)}
            >
              {draft.Brief ? "确认需求" : "确认写入项目"}
            </button>
          </header>
        </div>
      )}
      {msg.Decision === "superseded" && draft?.Brief && (
        <details>
          <summary>需求已更新，查看旧版</summary>
          <BriefDetails brief={draft.Brief} compact />
        </details>
      )}
      {msg.Decision === "approved" && <small>已写入项目</small>}
      {msg.Decision === "rejected" && <small>已放弃草稿</small>}
    </section>
  );
}
