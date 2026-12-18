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
import {
  useTasks,
  TaskRecord,
  defaultSearchLimit,
  publishedReport,
} from "./useTasks";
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
  draftMode,
  write,
  close,
}: View & {
  onReport: (id?: string) => void;
  accept: (v: Project) => void;
  provider: Provider;
  showPreview: (v: Preview | undefined) => void;
  choose: (p: Provider) => void;
  allowKey: boolean;
  setKey: (v: string) => void;
  on: boolean;
  page: number;
  draft: string;
  draftMode: "chat" | "plan" | "cad";
  write: (q: string, mode?: "chat" | "plan" | "cad") => void;
  close: () => void;
}) {
  const input = useRef<HTMLTextAreaElement>(null);
  const starting = isStarting(project.Product) && page === 0;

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
    pause,
    cancel,
    retryConnection,
  } = useTasks(project, on, accept);
  useEffect(() => {
    if (on && ai && !busy && matchMedia("(pointer:fine)").matches)
      input.current?.focus({ preventScroll: true });
  }, [on, ai, page, busy]);
  const latest = rows.at(-1);
  const conversation = [...rows]
    .reverse()
    .find(
      (t) =>
        t.Provider === provider &&
        (t.Revision === project.Revision ||
          (t.State === "approved" &&
            publishedReport(t) &&
            t.Revision + 1 === project.Revision)) &&
        !["rejected", "superseded"].includes(t.State) &&
        (!t.Result.Sources?.length || publishedReport(t)) &&
        (t.Result.Intake || t.Result.Draft?.Brief),
    );
  const workingBrief =
    (conversation?.State === "approved" && project.Product.Direction
      ? undefined
      : conversation?.Result.Intake) ??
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
    if (mode === "chat" || mode === "plan" || mode === "cad") {
      write(text, mode);
      requestAnimationFrame(() => {
        input.current?.focus();
        input.current?.setSelectionRange(text.length, text.length);
      });
    } else send(mode, text);
  }
  async function send(
    mode: string = draftMode,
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
        previousLimit || undefined,
      )) &&
      !local &&
      question === draft
    ) {
      write("", "chat");
    }
  }
  async function review(t: TaskRecord, apply: boolean) {
    const draft = t.Result.Draft;
    if (!(await decide(t, apply)) || !draft) return;
    if (!apply) return;
    if (t.Result.Sources?.length) {
      onReport(t.ID);
      if (!draft.Plans?.length && !draft.Design) {
        go(1);
        close();
        return;
      }
    } else if (draft.Evidence?.length) onReport();
    if (draft.Brief) {
      go(reportCount ? 2 : 1);
      close();
      return;
    }
    go(draft.Design ? 4 : draft.Plans?.length ? 2 : 1);
    if (t.Mode === "plan" || t.Mode === "cad") close();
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
                const stale =
                  t.Revision !== project.Revision &&
                  !(
                    t.State === "approved" &&
                    publishedReport(t) &&
                    t.Revision + 1 === project.Revision
                  );
                const local = ["budget", "profit", "quotes"].includes(t.Mode);
                const retained =
                  t.Mode !== "plan" &&
                  t.Mode !== "cad" &&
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
                      cadUrl={
                        "/api/projects/" +
                        project.ID +
                        "/tasks/" +
                        t.ID +
                        "/cad"
                      }
                      busy={busy}
                      stale={stale}
                      decide={(apply) => review(t, apply)}
                    />
                    {publishedReport(t) && (
                      <button
                        className="report-link"
                        onClick={() => {
                          go(1);
                          onReport(t.ID);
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
                            <small>
                              联网计费 · 最多 {defaultSearchLimit} 次
                            </small>
                          </div>
                        )
                      ))}
                    {(t.Mode === "plan" || t.Mode === "cad") &&
                      t.State === "done" &&
                      !t.Result.Draft &&
                      t.ID === latest?.ID &&
                      !stale && (
                        <button
                          className="outline"
                          onClick={() => run(t.Mode, t.Question + "\n")}
                        >
                          补充信息后继续生成
                        </button>
                      )}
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
                                onReport(t.Previous?.ID);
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
                                "chat",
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
            draftMode,
            send,
            cancel,
          }}
          canStop={busy && !working}
          placeholder={
            !ai
              ? "启用密钥后可使用自然语言"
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
