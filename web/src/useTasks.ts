import { useEffect, useRef, useState } from "react";
import { api, Message, Project, Provider } from "./model";

export interface TaskRecord {
  ID: string;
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
  const submitted = useRef("");
  const alive = useRef(true);
  const running = rows.find((row) => row.State === "running");
  useEffect(() => {
    alive.current = true;
    return () => {
      alive.current = false;
    };
  }, []);
  // A completed task can change the workspace even while chat is closed.
  useEffect(() => {
    if (working) return;
    const ctl = new AbortController();
    let timer: number;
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
        if (active) timer = window.setTimeout(() => sync(active.ID), 850);
      } catch {
        if (ctl.signal.aborted) return;
        disconnect(true);
        timer = window.setTimeout(() => sync(id), 3500);
      }
    }
    sync();
    return () => {
      ctl.abort();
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
  ) {
    if (running || !Question.trim()) return false;
    return action(async () => {
      const ID = crypto.randomUUID().replaceAll("-", "");
      submitted.current = ID;
      const body = {
        ID,
        Mode,
        Provider:
          Mode === "chat" || Mode === "search" || Mode === "explore"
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
    submitted,
    more,
    older,
    busy: working || !!running,
    working,
    offline,
    error,
    start,
    cancel,
    decide,
    retryConnection: () => refresh((n) => n + 1),
  };
}
