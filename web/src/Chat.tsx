import React, { useState, useEffect, useRef } from "react";
import { Sparkles, X, ArrowUp, Globe } from "lucide-react";
import { View, api, pages } from "./model";
export function Chat({
  allowKey,
  setKey,
  p,
  project,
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
  const current = useRef({ p, save });
  current.current = { p, save };
  useEffect(() => {
    if (box.current) box.current.scrollTop = box.current.scrollHeight;
  }, [on, p.Messages]);
  async function send() {
    if (!ai || !draft.trim() || busy) return;
    const Question = draft.trim();
    setBusy(true);
    fail("");
    try {
      const Answer = await api<string>(
        "projects/" + project.ID + "/assistant",
        { Question, Stage: pages[page], Mode: web ? "search" : "chat" },
      );
      const latest = current.current;
      if (
        box.current &&
        (await latest.save({
          Messages: [...latest.p.Messages, { Question, Answer }],
        }))
      )
        write("");
    } catch (e) {
      fail(String(e));
    } finally {
      setBusy(false);
    }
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
          <div key={i}>
            <p className="question">{m.Question}</p>
            <p>{m.Answer}</p>
          </div>
        ))}
        {busy && <p>正在整理资料…</p>}
        {error && <p role="alert">{error}</p>}
      </div>
      <small>{pages[page]} · 发送会使用项目资料及 API 额度</small>
      <form
        onSubmit={(e) => {
          e.preventDefault();
          send();
        }}
      >
        <textarea
          aria-label="提问"
          placeholder="询问当前项目…"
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
