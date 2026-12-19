import { useEffect, useRef, useState } from "react";
import { api, Message, Project, Provider } from "./model";

export const defaultSearchLimit = 3;

export interface TaskRecord {
  SearchLimit?: number;
  ID: string;
  ReviewOf?: string;
  Previous?: { ID: string; Seq: number; Options: string[] };
  Revision: number;
  Seq: number;
  Created: number;
  Mode: string;
  Provider: Provider | "";
  Stage: string;
  Question: string;
  State:
    | "running"
    | "failed"
    | "interrupted"
    | "cancelled"
    | "done"
    | "pending"
    | "approved"
    | "rejected"
    | "superseded";
  Durable: boolean;
  ControlVersion: number;
  Paused: boolean;
  Detail: string;
  Result: Message;
}

export function useTasks(
  project: Project,
  open: boolean,
  accept: (v: Project) => void,
) {
  const path = "projects/" + project.ID + "/tasks";
  const [rows, setRows] = useState<TaskRecord[]>([]);
  const [more, setMore] = useState(false);
  const [working, setWorking] = useState(false);
  const [error, fail] = useState("");
  const [reload, refresh] = useState(0);
  const [offline, disconnect] = useState(false);
  const pending = useRef(false);
  const alive = useRef(true);
  const running = rows.find((row) => row.State === "running");
  useEffect(() => {
    alive.current = true;
    return () => {
      alive.current = false;
    };
  }, []);
  // Keep following background tasks even while the assistant is closed.
  useEffect(() => {
    if (working) return;
    const ctl = new AbortController();
    let timer: number;
    let stream: EventSource | undefined;
    function subscribe(task: TaskRecord) {
      if (!task.Durable || !window.EventSource) {
        timer = window.setTimeout(() => sync(task.ID), 850);
        return;
      }
      const events = new EventSource(
        "/api/" + path + "/" + task.ID + "/events",
      );
      stream = events;
      // If an intermediary buffers SSE, fall back to a task read.
      const fallback = () => {
        events.close();
        clearTimeout(timer);
        if (!ctl.signal.aborted)
          timer = window.setTimeout(() => sync(task.ID), 850);
      };
      const watch = () => {
        clearTimeout(timer);
        timer = window.setTimeout(fallback, 22000);
      };
      watch();
      events.addEventListener("heartbeat", watch);
      // EventSource reconnects using Last-Event-ID on transient failures.
      events.onerror = () => {
        if (events.readyState === EventSource.CLOSED) fallback();
      };
      events.onmessage = ({ data }) => {
        if (ctl.signal.aborted) return;
        watch();
        const event = JSON.parse(data);
        if (event.State !== "running") {
          events.close();
          clearTimeout(timer);
          void sync(task.ID);
          return;
        }
        setRows((old) =>
          old.map((t) =>
            t.ID === task.ID && t.ControlVersion <= event.ControlVersion
              ? {
                  ...t,
                  Detail: event.Detail,
                  Paused: event.Paused,
                  ControlVersion: event.ControlVersion,
                }
              : t,
          ),
        );
      };
    }
    async function sync(id?: string) {
      try {
        if (id) {
          const task = await api<TaskRecord>(
            path + "/" + id,
            undefined,
            "GET",
            ctl.signal,
          );
          if (ctl.signal.aborted) return;
          disconnect(false);
          setRows((old) => old.map((t) => (t.ID === id ? task : t)));
          if (task.State === "running")
            timer = window.setTimeout(() => sync(id), 850);
          // Revising the brief can also retire an earlier pending task.
          else if (task.Result.Intake || task.Result.Draft?.Brief) await sync();
          return;
        }
        const latest = await api<TaskRecord[]>(
          path,
          undefined,
          "GET",
          ctl.signal,
        );
        if (ctl.signal.aborted) return;
        disconnect(false);
        setMore(latest.length === 20);
        setRows(latest.reverse());
        const active = latest.find((t) => t.State === "running");
        if (active) subscribe(active);
      } catch {
        if (ctl.signal.aborted) return;
        disconnect(true);
        timer = window.setTimeout(() => sync(id), 3500);
      }
    }
    sync();
    return () => {
      ctl.abort();
      stream?.close();
      clearTimeout(timer);
    };
  }, [path, open, working, reload]);
  async function action(fn: () => Promise<void>) {
    if (pending.current) return false;
    pending.current = true;
    setWorking(true);
    fail("");
    try {
      await fn();
      return alive.current;
    } catch (e) {
      fail(String(e));
      return false;
    } finally {
      pending.current = false;
      setWorking(false);
    }
  }
  async function start(
    Mode: string,
    Question: string,
    Stage: string,
    provider: Provider,
    SearchLimit = ["chat", "plan", "cad", "search", "explore"].includes(Mode)
      ? defaultSearchLimit
      : 0,
    ReviewOf?: string,
  ) {
    if (running || !Question.trim()) return false;
    return action(async () => {
      const ID = crypto.randomUUID().replaceAll("-", "");
      const body = {
        ID,
        Mode,
        SearchLimit,
        ReviewOf,
        Provider: [
          "chat",
          "plan",
          "cad",
          "search",
          "explore",
          "compare",
        ].includes(Mode)
          ? provider
          : undefined,
        Question: Question.trim(),
        Stage,
        Revision: project.Revision,
      };
      // On an ambiguous network failure, check for the original task. Never
      // automatically replay a potentially billable operation.
      const result = await api<TaskRecord>(path, body).catch(async (e) => {
        if (!(e instanceof TypeError)) throw e;
        return api<TaskRecord>(path + "/" + ID).catch(() => {
          throw e;
        });
      });
      setRows((old) => [...old.filter((x) => x.ID !== result.ID), result]);
    });
  }
  function pause(t: TaskRecord) {
    return action(async () => {
      const result = await api<TaskRecord>(path + "/" + t.ID + "/control", {
        Paused: !t.Paused,
        ControlVersion: t.ControlVersion,
      });
      setRows((old) => old.map((row) => (row.ID === t.ID ? result : row)));
    });
  }
  function cancel() {
    if (!running) return;
    return action(async () => {
      const result = await api<TaskRecord>(
        path + "/" + running.ID + "/cancel",
        {},
      );
      setRows((old) => old.map((t) => (t.ID === result.ID ? result : t)));
    });
  }
  function decide(t: TaskRecord, apply: boolean) {
    return action(async () => {
      const Decision = apply ? "approved" : ("rejected" as const);
      const next = await api<Project>(path + "/" + t.ID + "/decision", {
        Decision,
      });
      if (!alive.current) return;
      accept(next);
      setRows((old) =>
        old.map((row) =>
          row.ID === t.ID
            ? { ...row, State: Decision, Result: { ...row.Result, Decision } }
            : row,
        ),
      );
    });
  }
  const paging = useRef(false);
  async function older() {
    if (!rows.length || pending.current || paging.current) return;
    paging.current = true;
    try {
      const items = await api<TaskRecord[]>(path + "?before=" + rows[0].Seq);
      setRows((old) =>
        old[0]?.ID === rows[0].ID ? [...items.reverse(), ...old] : old,
      );
      setMore(items.length === 20);
    } catch (e) {
      fail(String(e));
    } finally {
      paging.current = false;
    }
  }
  return {
    rows,
    more,
    older,
    busy: working || !!running,
    working,
    offline,
    error,
    start,
    cancel,
    pause,
    decide,
    retryConnection: () => refresh((n) => n + 1),
  };
}

export function publishedReport(t: TaskRecord) {
  return (
    (t.State === "approved" || t.State === "done") &&
    !!t.Result.Answer &&
    !!t.Result.Sources?.length
  );
}
