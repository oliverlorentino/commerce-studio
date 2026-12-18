import React, { lazy, Suspense, useEffect, useState } from "react";
import {
  ArrowRight,
  Check,
  ChevronDown,
  ExternalLink,
  FileText,
  Globe2,
  Lightbulb,
} from "lucide-react";
import type { TaskRecord } from "./useTasks";
import { View, api, day } from "./model";
import { Modal, Field } from "./ui";

const Answer = lazy(() => import("./Answer"));

function useReports(project: string, version?: string) {
  const [rows, setRows] = useState<TaskRecord[]>([]);
  const [cursor, setCursor] = useState(0);
  const [pinned, pin] = useState<TaskRecord>();
  const [more, setMore] = useState(false);
  const [error, setError] = useState(false);
  const [loading, setLoading] = useState(true);
  const [retry, setRetry] = useState(0);
  useEffect(() => {
    const ctl = new AbortController();
    setLoading(true);
    setError(false);
    api<TaskRecord[]>(
      "projects/" + project + "/reports?before=" + cursor,
      undefined,
      "GET",
      ctl.signal,
    )
      .then(async (items) => {
        if (!cursor && version && !items.some((t) => t.ID === version)) {
          const target = await api<TaskRecord>(
            "projects/" + project + "/tasks/" + version,
            undefined,
            "GET",
            ctl.signal,
          );
          if (
            !ctl.signal.aborted &&
            target.Result.Answer &&
            target.Result.Sources?.length
          )
            pin(target);
        }
        if (ctl.signal.aborted) return;
        setRows((old) => (cursor ? [...old, ...items] : items));
        setMore(items.length === 10);
      })
      .catch(() => {
        if (!ctl.signal.aborted) setError(true);
      })
      .finally(() => {
        if (!ctl.signal.aborted) setLoading(false);
      });
    return () => ctl.abort();
  }, [project, version, cursor, retry]);
  return {
    rows:
      pinned && !rows.some((t) => t.ID === pinned.ID)
        ? [...rows, pinned]
        : rows,
    loading,
    error,
    more,
    older: () => setCursor(rows.at(-1)?.Seq || 0),
    retry: () => setRetry((i) => i + 1),
  };
}

function title(t: TaskRecord) {
  const b = t.Result.Intake;
  return b?.Item ? [b.Market, b.Item].filter(Boolean).join(" · ") : t.Question;
}

function DirectionForm({
  view,
  report,
  name,
  close,
}: {
  view: View;
  report: TaskRecord;
  name: string;
  close: () => void;
}) {
  const { p, save, go } = view;
  const b = report.Result.Intake;
  const [market, setMarket] = useState(b?.Market || p.Market);
  const [audience, setAudience] = useState(
    b?.Audience || p.Direction?.Audience || "",
  );
  const [goal, setGoal] = useState(b?.Goal || p.Direction?.Goal || "");
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState(false);
  const summary = `「${name}」面向${audience.trim()}，目标是${goal.trim()}。首发市场为${market.trim()}。`;
  const valid = [market, audience, goal].every((s) => s.trim());
  const reselect =
    p.Choice >= 0 && (p.Direction?.Item !== name || p.Market !== market.trim());
  return (
    <Modal
      title="确认商品方向"
      close={() => {
        if (!busy) close();
      }}
    >
      <form
        onSubmit={async (e) => {
          e.preventDefault();
          if (!valid || busy) return;
          setBusy(true);
          const ok = await save({
            ResearchReport: report.ID,
            ...(reselect && {
              Choice: -1,
              Selected: -1,
              Costs: { ...p.Costs, Production: 0 },
            }),
            Idea: summary,
            Market: market.trim(),
            Channel: b?.Channel || p.Channel,
            Direction: {
              Item: name,
              Audience: audience.trim(),
              Goal: goal.trim(),
              Constraints: b?.Constraints || p.Direction?.Constraints || "",
              Research: `${market.trim()}市场上，${name}的主要规格、成交价格和用户反馈如何？`,
            },
          });
          if (ok) {
            close();
            go(2);
          } else {
            setFailed(true);
            setBusy(false);
          }
        }}
      >
        <strong>{name}</strong>
        <Field title="目标市场" required value={market} set={setMarket} />
        <Field title="目标用户" required value={audience} set={setAudience} />
        <Field title="项目目标" required value={goal} set={setGoal} />
        {valid && <div className="direction-summary">{summary}</div>}
        <small>
          确认后会更新项目需求并关联这份报告。已有竞品和方案会保留。
          {reselect && "更换方向后需要重新采用方案和报价，生产单价将重置。"}
        </small>
        {failed && (
          <div role="alert">方向未保存。请检查填写内容和项目版本。</div>
        )}
        <button disabled={busy || !valid} className="primary">
          确认并进入商品方案
          <ArrowRight />
        </button>
      </form>
    </Modal>
  );
}

// Older explorations already contain a complete Markdown report. Only split
// the known heading format. Always keep the full original available.
function sections(t: TaskRecord) {
  const { Answer, Options } = t.Result;
  if (!Options?.length) return;
  const [body, recommendation] = Answer.split("**建议优先验证**");
  if (!recommendation) return;
  const parts = body.trim().split(/^\*\*\d+\. (.+?)\*\*\s*$/gm);
  if (
    parts.length !== Options.length * 2 + 1 ||
    Options.some((name, i) => parts[2 * i + 1] !== name)
  )
    return;
  return {
    recommendation: recommendation.trim(),
    findings: Options.map((_, i) => parts[2 * i + 2].trim()),
  };
}

function Report({ view, t }: { view: View; t: TaskRecord }) {
  const { p, ask } = view;
  const { Options, Sources, Answer: text } = t.Result;
  const parts = sections(t);
  const [confirm, setConfirm] = useState("");
  const [expanded, setExpanded] = useState(-1);
  const linked = p.ResearchReport === t.ID;
  return (
    <section className="report">
      <header className="report-title">
        <div>
          <h2>{title(t)}</h2>
          <small>
            {day(t.Created)} ·{" "}
            {Options?.length ? `${Options.length} 个方向` : "市场检索"} ·{" "}
            {Sources?.length} 个来源
          </small>
        </div>
        {!p.Direction && !!Options?.length && (
          <small className="picked">待选方向</small>
        )}
        {linked && (
          <small className="picked">
            <Check />
            已采用方向
          </small>
        )}
      </header>
      {parts && (
        <div className="finding">
          <strong>
            <Lightbulb />
            调研建议
          </strong>
          <p>{parts.recommendation}</p>
        </div>
      )}
      {Options?.map((name, i) => {
        const picked = linked && p.Direction?.Item === name;
        return (
          <div key={i} className={"option-row" + (picked ? " picked-row" : "")}>
            <div className="option-heading">
              <button
                className="option-name"
                aria-expanded={expanded === i}
                onClick={() => setExpanded(expanded === i ? -1 : i)}
              >
                <span>{String(i + 1).padStart(2, "0")}</span>
                {name}
                <ChevronDown />
              </button>
              {picked ? (
                <span className="picked">
                  <Check />
                  已选定
                </span>
              ) : (
                <button className="outline" onClick={() => setConfirm(name)}>
                  选此方向
                  <ArrowRight />
                </button>
              )}
            </div>
            {expanded === i && (
              <Suspense fallback={<p>载入中…</p>}>
                <Answer text={parts?.findings[i] || text} />
              </Suspense>
            )}
          </div>
        );
      })}
      {parts ? (
        <details className="report-full">
          <summary>
            <FileText />
            阅读完整报告
            <ChevronDown />
          </summary>
          <Suspense fallback={<p>载入中…</p>}>
            <Answer text={text} />
          </Suspense>
        </details>
      ) : (
        <Suspense fallback={<p>载入中…</p>}>
          <Answer text={text} />
        </Suspense>
      )}
      <details className="report-sources">
        <summary>
          <Globe2 />
          检索来源 · {Sources?.length}
          <ChevronDown />
        </summary>
        {Sources?.map((url, i) => {
          if (!/^https?:\/\//i.test(url)) return null;
          const host = URL.canParse(url) ? new URL(url).hostname : url;
          return (
            <a key={i} href={url} target="_blank" rel="noopener noreferrer">
              {i + 1}. {host}
              <ExternalLink />
            </a>
          );
        })}
      </details>
      {t.State === "pending" && (
        <button className="outline" onClick={() => ask("")}>
          {t.Revision === view.project.Revision
            ? "在助手中核对待确认草稿"
            : "查看已过期草稿"}
          <ArrowRight />
        </button>
      )}
      {confirm && (
        <DirectionForm
          view={view}
          report={t}
          name={confirm}
          close={() => setConfirm("")}
        />
      )}
    </section>
  );
}
export function Reports({ view }: { view: View }) {
  const { rows, error, more, loading, older, retry } = useReports(
    view.project.ID,
    view.researchFocus?.report || view.p.ResearchReport,
  );
  const [id, choose] = useState(
    view.researchFocus?.report || view.p.ResearchReport || "",
  );
  const report = rows.find((t) => t.ID === id) || rows[0];
  return (
    <>
      {rows.length > 1 && (
        <label className="report-picker">
          切换报告
          <select value={report.ID} onChange={(e) => choose(e.target.value)}>
            {rows.map((t) => (
              <option value={t.ID} key={t.ID}>
                {day(t.Created)} · {title(t).slice(0, 46)} · #{t.Seq}
              </option>
            ))}
          </select>
        </label>
      )}
      {report && <Report key={report.ID} view={view} t={report} />}
      {loading && <p role="status">正在读取调研报告…</p>}
      {error && (
        <div role="alert">
          报告加载失败。<button onClick={retry}>重试</button>
        </div>
      )}
      {!error && !loading && !report && (
        <div className="no-report">
          <FileText />
          <h2>还没有调研报告</h2>
          <p>用已有的产品想法发起调研，完成后可以在这里比较方向、查看来源。</p>
        </div>
      )}
      {more && !loading && !error && (
        <button className="outline" onClick={older}>
          加载更早的报告
        </button>
      )}
    </>
  );
}
