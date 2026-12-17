import React, { useEffect, useRef } from "react";
import { Sparkles, X, ArrowUp, Globe } from "lucide-react";
import { Balance } from "./Balance";
import { Task } from "./Task";
import { useTasks, TaskRecord } from "./useTasks";
import {
  Project,
  View,
  pages,
  Provider,
  providerNames,
  Preview,
  isStarting,
} from "./model";
export function Chat({
  provider,
  web,
  toggle,
  showPreview,
  choose,
  allowKey,
  setKey,
  accept,
  project,
  go,
  ai,
  on,
  page,
  draft,
  write,
  close,
}: View & {
  accept: (v: Project) => void;
  provider: Provider;
  web: boolean;
  toggle: (value: boolean) => void;
  showPreview: (v: Preview | undefined) => void;
  choose: (p: Provider) => void;
  allowKey: boolean;
  setKey: (v: string) => void;
  on: boolean;
  page: number;
  draft: string;
  write: (q: string) => void;
  close: () => void;
}) {
  const input = useRef<HTMLTextAreaElement>(null);
  const starting = isStarting(project.Product) && page === 0;
  const box = useRef<HTMLDivElement>(null);
  const {
    rows,
    more,
    older,
    busy,
    working,
    error,
    offline,
    start,
    decide,
    cancel,
    retryConnection,
  } = useTasks(project, on, accept);
  useEffect(() => {
    if (on && ai && !busy) input.current?.focus({ preventScroll: true });
  }, [on, ai, page, busy]);
  const latest = rows.at(-1);
  const conversation = [...rows]
    .reverse()
    .find(
      (t) =>
        t.Provider === provider &&
        t.Revision === project.Revision &&
        (t.Result.Intake || t.Result.Draft?.Brief),
    );
  const workingBrief =
    conversation?.Result.Intake ??
    (conversation?.State === "pending"
      ? conversation.Result.Draft?.Brief
      : undefined);
  useEffect(() => {
    showPreview(
      workingBrief
        ? {
            id: project.ID,
            revision: project.Revision,
            provider,
            brief: workingBrief,
            pending: conversation?.State === "pending",
          }
        : undefined,
    );
  }, [
    workingBrief,
    conversation?.State,
    project.ID,
    project.Revision,
    provider,
    showPreview,
  ]);
  const guiding = starting || !!workingBrief;

  useEffect(() => {
    if (box.current) box.current.scrollTop = box.current.scrollHeight;
  }, [on, latest?.ID, latest?.State, latest?.Detail, error]);
  async function send(
    mode = web && !starting ? "search" : "chat",
    question = draft,
    stage = pages[page],
  ) {
    const local = ["budget", "profit", "quotes"].includes(mode);
    if (busy || (!local && !ai)) return;
    if (
      (await start(mode, question, stage, provider)) &&
      !local &&
      question === draft
    ) {
      write("");
      if (mode === "search") toggle(false);
    }
  }
  async function review(t: TaskRecord, apply: boolean) {
    const draft = t.Result.Draft;
    if ((await decide(t, apply)) && apply && draft) {
      if (draft.Brief) {
        toggle(false);
        go(0);
        close();
        return;
      }
      go(draft.Design ? 4 : draft.Plans?.length ? 2 : 1);
    }
  }
  return (
    <aside hidden={!on}>
      <header>
        <b>
          <Sparkles />
          项目助手
        </b>
        <select
          aria-label="模型供应商"
          value={provider}
          disabled={busy}
          className="provider"
          onChange={(e) => choose(e.target.value as Provider)}
        >
          <option value="deepseek">DeepSeek</option>
          <option value="openai">OpenAI</option>
        </select>
        <button aria-label="关闭助手" onClick={close}>
          <X />
        </button>
      </header>
      {allowKey &&
        (!ai ? (
          <form
            className="credential"
            key={provider}
            onSubmit={(e) => {
              e.preventDefault();
              const form = e.currentTarget;
              setKey(String(new FormData(form).get("credential")).trim());
              form.reset();
            }}
          >
            <label>
              {providerNames[provider]} API Key
              <input
                type="password"
                name="credential"
                autoComplete="off"
                required
                maxLength={1024}
                pattern="sk-.+"
              />
            </label>
            <small>
              密钥经后端转发至 {providerNames[provider]}
              ，刷新后清除。已提交的任务会继续执行。
            </small>
            <button className="outline">本页启用</button>
          </form>
        ) : (
          <button onClick={() => setKey("")}>
            清除本页 {providerNames[provider]} 密钥
          </button>
        ))}
      {on && ai && provider === "deepseek" && !starting && <Balance />}
      <div ref={box} className="messages">
        {starting && !rows.some((t) => t.Provider === provider) && (
          <p className="aside-intro">
            关于「{project.Product.Name}
            」，你最想做一款什么样的产品？可以先说说你想卖给谁，或者他们遇到了什么麻烦。
          </p>
        )}
        {more && (
          <button disabled={busy} onClick={older}>
            加载更早的对话
          </button>
        )}
        {rows.map((t) => {
          const stale = t.Revision !== project.Revision;
          const local = ["budget", "profit", "quotes"].includes(t.Mode);
          return (
            <React.Fragment key={t.ID}>
              {t.Provider && (
                <small className="providerTag">
                  {providerNames[t.Provider]}
                </small>
              )}
              <Task
                msg={t.Result}
                busy={busy}
                stale={stale}
                decide={(apply) => review(t, apply)}
              />
              {t.State === "running" && (
                <p role="status">
                  {t.Detail || "正在处理项目资料…"}
                  <button disabled={working} onClick={cancel}>
                    停止任务
                  </button>
                </p>
              )}
              {["failed", "cancelled", "interrupted"].includes(t.State) && (
                <p>
                  {t.Detail}
                  <button
                    disabled={busy || (!local && !ai)}
                    onClick={() => send(t.Mode, t.Question, t.Stage)}
                  >
                    {local
                      ? "重新执行"
                      : `使用 ${providerNames[provider]} 重新执行`}
                  </button>
                </p>
              )}
              {t.State === "pending" && stale && t.Mode !== "legacy" && (
                <button
                  disabled={busy || (!local && !ai)}
                  onClick={() => send(t.Mode, t.Question, t.Stage)}
                >
                  {local
                    ? "按当前项目重新生成"
                    : `使用 ${providerNames[provider]} 重新生成`}
                </button>
              )}
            </React.Fragment>
          );
        })}
        {offline && (
          <p role="status">
            暂时无法同步，正在重连。
            <button onClick={retryConnection}>立即重试</button>
          </p>
        )}
        {error && <p role="alert">{error}</p>}
      </div>
      {!guiding && (
        <div className="shortcuts">
          <button
            disabled={busy}
            onClick={() => send("profit", "按已保存的成本测算利润")}
          >
            算利润
          </button>
          <button
            disabled={busy}
            onClick={() => send("quotes", "比较项目报价")}
          >
            比报价
          </button>
          <button
            disabled={busy}
            onClick={() =>
              send("budget", "按目标利润倒推成本，比较报价并起草询价方案")
            }
          >
            按预算拟案
          </button>
          {ai && (
            <button
              disabled={busy}
              onClick={() => {
                toggle(true);
                write(
                  "联网查找 2 款同类竞品，按规格整理价格和来源，再据此拟定一个差异化方案，提交草稿供我确认。",
                );
              }}
            >
              调研并拟方案
            </button>
          )}
        </div>
      )}
      <small>
        {guiding ? "梳理需求" : pages[page]} ·{" "}
        {ai
          ? `发送至 ${providerNames[provider]} · 使用 API 额度`
          : "快捷测算可直接使用"}
      </small>
      <form
        onSubmit={(e) => {
          e.preventDefault();
          send();
        }}
      >
        <textarea
          ref={input}
          rows={guiding ? 3 : 2}
          aria-label="提问"
          disabled={busy}
          placeholder={
            !ai
              ? "启用密钥后可使用自然语言"
              : guiding
                ? workingBrief
                  ? "补充细节，或纠正我的理解…"
                  : "说说你的产品想法…"
                : "让助手调研、测算或修改模型…"
          }
          value={draft}
          onChange={(e) => write(e.target.value)}
          onKeyDown={(e) => {
            if (
              e.key === "Enter" &&
              !e.shiftKey &&
              !e.nativeEvent.isComposing
            ) {
              e.preventDefault();
              send();
            }
          }}
        />
        <header>
          {starting ? (
            <small>Enter 发送</small>
          ) : (
            <button
              type="button"
              aria-pressed={web}
              className={web ? "active" : ""}
              onClick={() => toggle(!web)}
            >
              <Globe />
              联网搜索
            </button>
          )}
          <button
            disabled={!ai || busy || !draft.trim()}
            className="primary"
            aria-label="发送"
          >
            <ArrowUp />
          </button>
        </header>
      </form>
    </aside>
  );
}
