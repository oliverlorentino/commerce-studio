import React, { useState, useEffect, useRef } from "react";
import { Sparkles, X, ArrowUp, Globe } from "lucide-react";
import { Task } from "./Task";
import { Message, View, api, pages } from "./model";
export function Chat({
  allowKey,
  setKey,
  p,
  project,
  go,
  save,
  ai,
  on,
  page,
  draft,
  write,
  close,
}: View & {
  allowKey: boolean;
  setKey: (v: string) => void;
  on: boolean;
  page: number;
  draft: string;
  write: (q: string) => void;
  close: () => void;
}) {
  const [busy, setBusy] = useState(false);
  const [web, toggle] = useState(false);
  const [error, fail] = useState("");
  const box = useRef<HTMLDivElement>(null);
  const run = useRef<AbortController | null>(null);
  useEffect(() => () => run.current?.abort(), []);
  const current = useRef({ p, save });
  current.current = { p, save };
  useEffect(() => {
    if (box.current) box.current.scrollTop = box.current.scrollHeight;
  }, [on, p.Messages, busy, error]);
  async function send(mode = web ? "search" : "chat", question = draft) {
    const local = mode === "profit" || mode === "quotes" || mode === "budget";
    if ((!local && !ai) || !question.trim() || busy || run.current) return;
    const controller = new AbortController();
    run.current = controller;
    setBusy(true);
    fail("");
    try {
      const result = await api<Message>(
        "projects/" + project.ID + "/assistant",
        { Question: question.trim(), Stage: pages[page], Mode: mode },
        "POST",
        controller.signal,
      );
      const latest = current.current;
      if (controller.signal.aborted) return;
      if (latest.p !== p) {
        fail("执行期间项目有更新，请根据新资料重新运行。");
        return;
      }
      if (await latest.save({ Messages: [...p.Messages, result] })) {
        if (!local) write("");
      } else fail("执行记录未保存，请检查项目版本。");
    } catch (e) {
      fail(controller.signal.aborted ? "已停止任务。" : String(e));
    } finally {
      setBusy(false);
      run.current = null;
    }
  }
  async function decide(index: number, apply: boolean) {
    const msg = p.Messages[index];
    const draft = msg.Draft;
    if (!draft || busy || msg.Decision !== "pending") return;
    const Messages = p.Messages.map((m, i) =>
      i === index ? { ...m, Decision: apply ? "approved" : "rejected" } : m,
    );
    if (!apply) {
      await save({ Messages });
      return;
    }
    const added = draft.Evidence ?? [];
    const plans = draft.Plans ?? [];
    if (
      added.some((v) =>
        p.Evidence.some((x) => x.Source === v.Source && x.SKU === v.SKU),
      ) ||
      plans.some((v) => p.Plans.some((x) => x.Name.trim() === v.Name.trim()))
    ) {
      fail("已有相同竞品或同名方案，请放弃此草稿后重新生成。");
      return;
    }
    setBusy(true);
    fail("");
    const ok = await save({
      Messages,
      Evidence: [...p.Evidence, ...added],
      Plans: [...p.Plans, ...plans],
      Designs: draft.Design ? [...p.Designs, draft.Design] : p.Designs,
    });
    if (ok) go(draft.Design ? 4 : plans.length ? 2 : 1);
    else fail("保存失败，请刷新并核对当前版本。");
    setBusy(false);
  }
  return (
    <aside hidden={!on}>
      <header>
        <b>
          <Sparkles />
          项目助手
        </b>
        <button aria-label="关闭助手" onClick={close}>
          <X />
        </button>
      </header>
      <div ref={box} className="messages">
        {!ai && (
          <p>
            输入新密钥后，可使用项目问答、联网搜索和概念图生成。密钥仅在此页内存中暂存，刷新后清除。调用时经后端转发至
            OpenAI。
          </p>
        )}
        {allowKey &&
          (!ai ? (
            <form
              onSubmit={(e) => {
                e.preventDefault();
                const form = e.currentTarget;
                setKey(String(new FormData(form).get("credential")).trim());
                form.reset();
              }}
            >
              <label>
                OpenAI API Key
                <input
                  type="password"
                  name="credential"
                  autoComplete="off"
                  required
                  pattern="sk-.+"
                />
              </label>
              <button className="outline">本页启用</button>
            </form>
          ) : (
            <button onClick={() => setKey("")}>清除本页密钥</button>
          ))}
        {p.Messages.map((m, i) => (
          <Task
            msg={m}
            key={i}
            busy={busy}
            decide={(accept) => decide(i, accept)}
          />
        ))}
        {busy && (
          <p>
            正在处理项目资料…
            {run.current && (
              <button onClick={() => run.current?.abort()}>停止任务</button>
            )}
          </p>
        )}
        {error && <p role="alert">{error}</p>}
      </div>
      <div className="shortcuts">
        <button
          disabled={busy}
          onClick={() => send("profit", "按已保存的成本测算利润")}
        >
          算利润
        </button>
        <button disabled={busy} onClick={() => send("quotes", "比较项目报价")}>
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
      <small>
        {pages[page]} ·{" "}
        {ai ? "发送将使用项目资料和 API 额度" : "快捷测算可直接使用"}
      </small>
      <form
        onSubmit={(e) => {
          e.preventDefault();
          send();
        }}
      >
        <textarea
          aria-label="提问"
          disabled={busy}
          placeholder={
            ai ? "让助手调研、测算或修改模型…" : "启用密钥后可使用自然语言"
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
          <button
            type="button"
            aria-pressed={web}
            className={web ? "active" : ""}
            onClick={() => toggle(!web)}
          >
            <Globe />
            联网搜索
          </button>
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
