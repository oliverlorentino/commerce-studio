import React, { useEffect, useRef } from "react";
import { useChatScroll } from "./useChatScroll";
import {
  ArrowDown,
  LoaderCircle,
  ScanSearch,
  ArrowUpRight,
} from "lucide-react";
import { ChatHeader, Composer, ChatWelcome, Credential } from "./ChatControls";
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
  selectDirection,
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
    if (on && ai && !busy && matchMedia("(pointer:fine)").matches)
      input.current?.focus({ preventScroll: true });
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
  const guiding = starting || !!workingBrief;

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
    mode = web ? (starting ? "explore" : "search") : "chat",
    question = draft,
    stage = pages[page],
  ) {
    const local = ["budget", "profit", "quotes"].includes(mode);
    if (busy || (!local && !ai) || !question.trim()) return;
    if (
      (await start(mode, question, stage, provider)) &&
      !local &&
      question === draft
    ) {
      write("");
      if (mode === "search" || mode === "explore") toggle(false);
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
  const actions = { starting, ai, busy, run };
  return (
    <aside
      className="chat-panel"
      aria-label="项目助手"
      hidden={!on}
      onKeyDown={(e) => {
        if (e.key === "Escape" && !e.nativeEvent.isComposing) close();
      }}
    >
      {on && <ChatHeader {...{ provider, ai, allowKey, setKey, close }} />}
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
            {rows.map((t) => {
              const stale = t.Revision !== project.Revision;
              const local = ["budget", "profit", "quotes"].includes(t.Mode);
              return (
                <React.Fragment key={t.ID}>
                  <Task
                    author={t.Provider ? providerNames[t.Provider] : "本地工具"}
                    msg={t.Result}
                    busy={busy}
                    stale={stale}
                    decide={(apply) => review(t, apply)}
                  />
                  {t.ID === conversation?.ID &&
                    t.Result.Intake &&
                    !stale &&
                    (t.Result.Options?.length ? (
                      <div className="direction-choices">
                        <small>选择方向填入对话框，发送后继续完善需求</small>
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
                            先调研商品方向
                          </button>
                          <small>联网计费</small>
                        </div>
                      )
                    ))}
                  {t.State === "running" && (
                    <p role="status" className="chat-progress">
                      <LoaderCircle />
                      {t.Detail || "正在处理项目资料…"}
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
                : conversation?.Result.Options?.length
                  ? "选一个方向，或继续提问…"
                  : guiding
                    ? workingBrief
                      ? "补充细节，或纠正我的理解…"
                      : "说说你的产品想法…"
                    : "询问项目助手…"
          }
        />
      )}
    </aside>
  );
}
