import React, { useEffect, useRef } from "react";
import { taskPage } from "./workflow";
import { useChatScroll } from "./useChatScroll";
import {
  ArrowDown,
  LoaderCircle,
  ScanSearch,
  ArrowUpRight,
} from "lucide-react";
import { ChatHeader, Composer, ChatWelcome, Credential } from "./ChatControls";
import { Task } from "./Task";
import { useTasks, TaskRecord, defaultSearchLimit } from "./useTasks";
import {
  Project,
  View,
  pages,
  Provider,
  providerNames,
  Preview,
  isStarting,
  selectDirection,
} from "./model";
export function Chat({
  provider,
  reportCount,
  onReport,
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
  onReport: (id: string | undefined, move: boolean) => void;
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
  const [limit, setLimit] = React.useState(defaultSearchLimit);
  useEffect(() => {
    setLimit(defaultSearchLimit);
  }, [web, provider, page, on]);
  const starting = isStarting(project.Product) && page === 0;

  const {
    rows,
    submitted,
    more,
    older,
    busy,
    working,
    error,
    offline,
    start,
    decide,
    pause,
    cancel,
    retryConnection,
  } = useTasks(project, on, accept);
  useEffect(() => {
    if (on && ai && !busy && matchMedia("(pointer:fine)").matches)
      input.current?.focus({ preventScroll: true });
  }, [on, ai, page, busy]);
  const latest = rows.at(-1);
  const announced = useRef("");
  const running = useRef("");
  useEffect(() => {
    if (!latest) return;
    if (latest.State === "running") running.current = latest.ID;
    if (
      !latest.Result.Sources?.length ||
      !latest.Result.Answer ||
      latest.State === "running" ||
      latest.ID === announced.current
    )
      return;
    announced.current = latest.ID;
    if (running.current === latest.ID || submitted.current === latest.ID)
      onReport(latest.ID, true);
  }, [latest, onReport, submitted]);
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
            options: conversation?.Result.Options,
            pending: conversation?.State === "pending",
          }
        : undefined,
    );
  }, [
    workingBrief,
    conversation?.State,
    conversation?.Result.Options,
    project.ID,
    project.Revision,
    provider,
    showPreview,
  ]);
  const guiding = starting || (!!workingBrief && page <= 1);

  const { viewport, content, away, follow, onScroll } = useChatScroll(
    on,
    latest,
  );
  function run(mode: string, text: string) {
    if (mode === "chat" || mode === "search") {
      toggle(mode === "search");
      write(text);
      requestAnimationFrame(() => {
        input.current?.focus();
        input.current?.setSelectionRange(text.length, text.length);
      });
    } else send(mode, text);
  }
  async function send(
    mode = web
      ? isStarting(project.Product) && page <= 1
        ? "explore"
        : "search"
      : "chat",
    question = draft,
    stage = mode === "explore" ? pages[1] : pages[page],
    previousLimit?: number,
  ) {
    const local = ["budget", "profit", "quotes"].includes(mode);
    if (busy || (!local && !ai) || !question.trim()) return;
    if (
      (await start(
        mode,
        question,
        stage,
        provider,
        ["search", "explore"].includes(mode) ? previousLimit || limit : 0,
      )) &&
      !local &&
      question === draft
    ) {
      setLimit(defaultSearchLimit);
      write("");
      if (mode === "search" || mode === "explore") toggle(false);
    }
  }
  async function review(t: TaskRecord, apply: boolean) {
    const draft = t.Result.Draft;
    if (!(await decide(t, apply)) || !draft) return;
    if (!apply) {
      if (t.Result.Sources?.length && page === 1) onReport(t.ID, false);
      return;
    }
    if (draft.Evidence?.length) onReport(undefined, false);

    if (draft.Brief) {
      toggle(false);
      go(reportCount ? 2 : 1);
      close();
      return;
    }
    go(draft.Design ? 4 : draft.Plans?.length ? 2 : 1);
  }
  const actions = { starting, page, ai, busy, run };
  return (
    <aside
      className="chat-panel"
      aria-label="项目助手"
      hidden={!on}
      onKeyDown={(e) => {
        if (e.key === "Escape" && !e.nativeEvent.isComposing) close();
      }}
    >
      {on && (
        <ChatHeader
          stage={pages[page]}
          {...{ provider, ai, allowKey, setKey, close }}
        />
      )}
      <div className="chat-viewport">
        <div
          ref={viewport}
          className="messages"
          tabIndex={0}
          aria-label="项目对话"
          onScroll={onScroll}
        >
          <div className="conversation" ref={content}>
            {!rows.length && !offline && (
              <ChatWelcome name={project.Product.Name} {...actions} />
            )}
            {more && (
              <button className="chat-older" disabled={busy} onClick={older}>
                加载更早的对话
              </button>
            )}
            {on &&
              rows.map((t, i) => {
                const stale = t.Revision !== project.Revision;
                const local = ["budget", "profit", "quotes"].includes(t.Mode);
                const retained =
                  !!t.Result.Retrieved?.length &&
                  ["done", "pending", "rejected"].includes(t.State);
                const reviewOf =
                  t.Mode === "compare"
                    ? t.ReviewOf
                    : retained ||
                        (t.State === "failed" && t.Result.Sources?.length)
                      ? t.ID
                      : undefined;
                return (
                  <React.Fragment key={t.ID}>
                    {(i === 0 || taskPage(rows[i - 1]) !== taskPage(t)) && (
                      <div className="chat-phase">{pages[taskPage(t)]}</div>
                    )}
                    <Task
                      author={
                        t.Provider ? providerNames[t.Provider] : "本地工具"
                      }
                      msg={t.Result}
                      busy={busy}
                      stale={stale}
                      decide={(apply) => review(t, apply)}
                    />
                    {!!t.Result.Answer && !!t.Result.Sources?.length && (
                      <button
                        className="report-link"
                        onClick={() => {
                          go(1);
                          onReport(t.ID, false);
                          close();
                        }}
                      >
                        <ScanSearch />
                        查看调研报告
                        <ArrowUpRight />
                      </button>
                    )}
                    {page <= 1 &&
                      t.ID === conversation?.ID &&
                      t.State !== "failed" &&
                      (!!t.Result.Options?.length || t.ID === latest?.ID) &&
                      t.Result.Intake &&
                      !stale &&
                      (t.Result.Options?.length ? (
                        <details className="refine-direction">
                          <summary>和助手继续细化方向</summary>
                          <div className="direction-choices">
                            <small>
                              选择方向填入对话框，发送后继续完善需求
                            </small>
                            {t.Result.Options.map((name, index) => (
                              <button
                                key={name}
                                className="outline"
                                disabled={busy}
                                onClick={() =>
                                  run("chat", selectDirection(name, index))
                                }
                              >
                                <span>
                                  {index + 1}. {name}
                                </span>
                                <ArrowUpRight />
                              </button>
                            ))}
                          </div>
                        </details>
                      ) : (
                        (t.Result.Intake.Item ||
                          t.Result.Intake.Audience ||
                          t.Result.Intake.Goal) && (
                          <div className="explore-cta">
                            <button
                              className="outline"
                              disabled={busy || !ai}
                              onClick={() =>
                                send(
                                  "explore",
                                  "请按现有信息联网调研，比较可行的商品方向并给出建议。",
                                )
                              }
                            >
                              <ScanSearch />
                              {reportCount > 0
                                ? "补查其他方向"
                                : "先调研商品方向"}
                            </button>
                            <small>联网计费 · 最多 {limit} 次</small>
                          </div>
                        )
                      ))}
                    {t.State === "running" && (
                      <p role="status" className="chat-progress">
                        {!t.Paused && <LoaderCircle />}
                        <span>
                          {t.Paused
                            ? "已暂停 · 已发出的请求仍会保存结果"
                            : t.Detail || "正在处理项目资料…"}
                        </span>
                        {t.Durable && (
                          <button
                            type="button"
                            disabled={working}
                            onClick={() => pause(t)}
                          >
                            {t.Paused ? "继续" : "暂停"}
                          </button>
                        )}
                      </p>
                    )}
                    {t.Result.NoMatches && (
                      <div className="research-recovery">
                        <p>{t.Detail}</p>
                        {t.Previous && (
                          <>
                            <strong>之前调研过的其他方向</strong>
                            <ul>
                              {t.Previous.Options.map((name) => (
                                <li key={name}>{name}</li>
                              ))}
                            </ul>
                            <button
                              className="report-link"
                              onClick={() => {
                                go(1);
                                onReport(t.Previous?.ID, false);
                                close();
                              }}
                            >
                              查看原报告 #{t.Previous.Seq}
                              <ArrowUpRight />
                            </button>
                          </>
                        )}
                        {!stale && t.ID === latest?.ID && (
                          <button
                            className="outline"
                            disabled={busy}
                            onClick={() =>
                              run(
                                "search",
                                "请沿用已有排除条件，换一批不同的商品形式，比较适用场景和价格。",
                              )
                            }
                          >
                            编辑补查要求
                          </button>
                        )}
                      </div>
                    )}
                    {!t.Result.NoMatches &&
                      (retained ||
                        ["failed", "cancelled", "interrupted"].includes(
                          t.State,
                        )) && (
                        <p>
                          {retained
                            ? "已保留检索来源，尚未形成报告。"
                            : t.Detail}
                          {reviewOf ? (
                            stale ? (
                              <small>项目已更新，原来源仍可查看。</small>
                            ) : provider !== t.Provider ? (
                              <small>切换回原模型平台后可重新分析。</small>
                            ) : (
                              <button
                                disabled={busy || !ai}
                                onClick={() =>
                                  start(
                                    "compare",
                                    "仅重新分析已保存的调研来源",
                                    t.Stage,
                                    provider,
                                    0,
                                    reviewOf,
                                  )
                                }
                              >
                                仅重新分析 · 消耗模型额度，不再搜索
                              </button>
                            )
                          ) : (
                            <button
                              disabled={busy || (!local && !ai)}
                              onClick={() =>
                                send(t.Mode, t.Question, t.Stage, t.SearchLimit)
                              }
                            >
                              {local
                                ? "重新执行"
                                : `使用 ${providerNames[provider]} 重新执行`}
                            </button>
                          )}
                        </p>
                      )}
                    {t.State === "pending" && stale && t.Mode !== "legacy" && (
                      <button
                        disabled={busy || (!local && !ai)}
                        onClick={() =>
                          send(t.Mode, t.Question, t.Stage, t.SearchLimit)
                        }
                      >
                        {local
                          ? "按当前项目重新生成"
                          : `使用 ${providerNames[provider]} 重新生成`}
                      </button>
                    )}
                  </React.Fragment>
                );
              })}
            {on && latest && taskPage(latest) !== page && !busy && (
              <div className="chat-phase">当前 · {pages[page]}</div>
            )}
            {offline && (
              <p role="status">
                暂时无法同步，正在重连。
                <button onClick={retryConnection}>立即重试</button>
              </p>
            )}
            {error && <p role="alert">{error}</p>}
            {allowKey && !ai && (
              <Credential key={provider} provider={provider} setKey={setKey} />
            )}
          </div>
        </div>
        {away && (
          <button
            className="jump-chat"
            title="回到最新消息"
            aria-label="回到最新消息"
            onClick={follow}
          >
            <ArrowDown />
          </button>
        )}
      </div>
      {on && (
        <Composer
          {...actions}
          {...{
            input,
            provider,
            choose,
            draft,
            write,
            web,
            limit,
            setLimit,
            toggle,
            send,
            cancel,
          }}
          canStop={busy && !working}
          placeholder={
            !ai
              ? "启用密钥后可使用自然语言"
              : web
                ? "输入要搜索的问题…"
                : page <= 1 && conversation?.Result.Options?.length
                  ? "选一个方向，或继续提问…"
                  : guiding
                    ? workingBrief
                      ? "补充细节，或纠正我的理解…"
                      : "说说你的产品想法…"
                    : `询问${pages[page]}相关问题…`
          }
        />
      )}
    </aside>
  );
}
