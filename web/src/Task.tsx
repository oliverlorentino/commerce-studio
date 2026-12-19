import React, { lazy, Suspense, useState, useEffect } from "react";
import {
  Copy,
  Check,
  Sparkles,
  FileText,
  ChevronRight,
  Link2,
  CircleCheck,
  ListChecks,
} from "lucide-react";
import { BriefDetails } from "./ProjectBrief";
import { Message, usd, planSize } from "./model";
const CADPreview = lazy(() => import("./CADPreview"));
const Answer = lazy(() => import("./Answer"));

function CopyReply({ value }: { value: string }) {
  const [state, change] = useState<"idle" | "copied" | "error">("idle");
  useEffect(() => {
    if (state === "idle") return;
    const timer = setTimeout(() => change("idle"), 2000);
    return () => clearTimeout(timer);
  }, [state]);
  return (
    <button
      className="chat-icon copy-reply"
      aria-label={state === "copied" ? "已复制" : "复制回复"}
      title="复制回复"
      onClick={async () => {
        try {
          await navigator.clipboard.writeText(value);
          change("copied");
        } catch {
          change("error");
        }
      }}
    >
      {state === "copied" ? (
        <Check />
      ) : state === "error" ? (
        "请手动复制"
      ) : (
        <Copy />
      )}
    </button>
  );
}
export function Task({
  author,
  cadUrl,
  msg,
  decide,
  busy,
  stale,
}: {
  author: string;
  cadUrl: string;
  msg: Message;
  decide: (apply: boolean) => void;
  busy: boolean;
  stale: boolean;
}) {
  const draft = msg.Draft;
  const report = !!msg.Sources?.length && !!msg.Answer;
  const links = msg.Sources?.length ? msg.Sources : msg.Retrieved;
  const answer = msg.Answer && (
    <Suspense fallback={<p>{msg.Answer}</p>}>
      <Answer text={msg.Answer} />
    </Suspense>
  );
  return (
    <section className="task">
      <p className="question">{msg.Question}</p>
      <div className="reply-meta">
        <Sparkles />
        {author}
        {msg.Answer && <CopyReply value={msg.Answer} />}
      </div>
      {!!msg.Steps?.length && (
        <details className="chat-trace">
          <summary>
            <ListChecks />
            已执行 {msg.Steps.length} 步<ChevronRight />
          </summary>
          {msg.Steps.map((s, i) => (
            <small key={i}>{s}</small>
          ))}
        </details>
      )}
      {msg.Options?.length && msg.Sources?.length ? (
        <details>
          <summary>
            <FileText />
            {msg.Decision === "pending"
              ? "调研草稿"
              : msg.Decision === "rejected" || msg.Decision === "superseded"
                ? "历史草稿"
                : "调研报告"}{" "}
            · {msg.Options.length} 个方向
            <ChevronRight />
          </summary>
          {answer}
        </details>
      ) : (
        answer
      )}
      {!!links?.length && (
        <details>
          <summary>
            <Link2 />
            检索来源 · {links.length}
            <ChevronRight />
          </summary>
          {links
            .filter((u) => /^https?:\/\//i.test(u))
            .map((u) => (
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
            <FileText />
            {draft.Design?.CAD
              ? "待确认的 CAD 实体"
              : draft.Brief
                ? "待确认的项目需求"
                : report
                  ? "待确认的调研结果"
                  : draft.Plans?.length && !draft.Evidence?.length
                    ? "待确认的商品方案"
                    : "待确认的新增内容"}
          </strong>
          {report && (
            <p>
              确认后将收录这份报告
              {draft.Evidence?.length
                ? `，并写入 ${draft.Evidence.length} 条竞品`
                : ""}
              。
            </p>
          )}
          {draft.Brief && (
            <>
              <p className="draft-summary">{draft.Brief.Summary}</p>
              <details>
                <summary>
                  需求详情与调研问题
                  <ChevronRight />
                </summary>
                <BriefDetails brief={draft.Brief} compact />
              </details>
            </>
          )}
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
                {v.Name} · {planSize(v)}
              </b>
              {[v.Material, v.Process, v.Customization]
                .filter(Boolean)
                .join(" · ")}
              <p>{v.Spec}</p>
            </div>
          ))}
          {draft.Design && (
            <div>
              <b>{draft.Design.Name}</b>
              {draft.Design.CAD?.Floor ? (
                <p>实测最低台面高度 {+draft.Design.CAD.Floor.toFixed(3)} mm</p>
              ) : null}
              {draft.Design.CAD ? (
                <Suspense fallback={<small>加载 CAD 预览…</small>}>
                  <CADPreview url={cadUrl} design={draft.Design} />
                </Suspense>
              ) : (
                <>
                  主体高度 {draft.Design.Height} mm · 底座直径{" "}
                  {draft.Design.Base} mm · 刻字 {draft.Design.Label || "无"}
                </>
              )}
              <p>{draft.Design.Note}</p>
            </div>
          )}
          {stale && (
            <p>草稿依据的项目版本已过期或未知，请核对最新资料后重新生成。</p>
          )}
          <header className="decision-actions">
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
              {draft.Brief && !report ? "确认需求" : "确认写入项目"}
            </button>
          </header>
        </div>
      )}
      {msg.Decision === "superseded" && draft?.Brief && (
        <details>
          <summary>
            需求已更新，查看旧版
            <ChevronRight />
          </summary>
          <p>{draft.Brief.Summary}</p>
          <BriefDetails brief={draft.Brief} compact />
        </details>
      )}
      {msg.Decision === "approved" && (
        <small className="chat-approved">
          <CircleCheck />
          已写入项目
        </small>
      )}
      {msg.Decision === "rejected" && <small>已放弃草稿</small>}
    </section>
  );
}
