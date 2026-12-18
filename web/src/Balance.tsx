import React, { useState, useEffect, useRef } from "react";
import { api } from "./model";
interface Account {
  is_available: boolean;
  balance_infos: { currency: string; total_balance: string }[];
}
export function Balance() {
  const [message, setMessage] = useState("");
  const [busy, setBusy] = useState(false);
  const run = useRef<AbortController | null>(null);
  useEffect(() => () => run.current?.abort(), []);
  async function check() {
    if (run.current) return;
    const ctl = new AbortController();
    run.current = ctl;
    setBusy(true);
    setMessage("");
    try {
      const result = await api<Account>(
        "providers/deepseek/balance",
        {},
        "POST",
        ctl.signal,
      );
      const credits = result.balance_infos
        .map((c) => c.currency + " " + c.total_balance)
        .join(" · ");
      setMessage((result.is_available ? "可用" : "不可用") + " · " + credits);
    } catch (e) {
      if (!ctl.signal.aborted)
        setMessage(e instanceof Error ? e.message : "余额查询失败");
    } finally {
      run.current = null;
      setBusy(false);
    }
  }
  return (
    <header>
      <small role="status">{message || "DeepSeek Flash"}</small>
      <button disabled={busy} onClick={message ? () => setMessage("") : check}>
        {busy ? "查询中…" : message ? "收起" : "查询余额"}
      </button>
    </header>
  );
}
