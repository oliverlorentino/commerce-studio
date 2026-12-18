import React, { useEffect, useLayoutEffect, useRef, useState } from "react";
import {
  ArrowUp,
  Calculator,
  ChartNoAxesCombined,
  ChevronDown,
  CirclePlus,
  Ellipsis,
  Globe,
  ListChecks,
  ScanSearch,
  Square,
  Sparkles,
  X,
  Maximize2,
  Minimize2,
  Lightbulb,
  Users,
  MapPin,
  ArrowUpRight,
  SlidersHorizontal,
} from "lucide-react";
import { Provider, providerNames, pages } from "./model";
import { Balance } from "./Balance";

type ModelSettings = {
  provider: Provider;
  ai: boolean;
  allowKey: boolean;
  setKey: (value: string) => void;
};

function Menu({
  label,
  trigger,
  children,
  position,
}: {
  label: string;
  trigger: React.ReactNode;
  children: (close: () => void) => React.ReactNode;
  position: "above" | "below";
}) {
  const [open, setOpen] = useState(false);
  const root = useRef<HTMLDivElement>(null);
  const button = useRef<HTMLButtonElement>(null);
  useEffect(() => {
    if (!open) return;
    const dismiss = (event: Event) => {
      if (!root.current?.contains(event.target as Node)) setOpen(false);
    };
    document.addEventListener("pointerdown", dismiss);
    document.addEventListener("focusin", dismiss);
    return () => {
      document.removeEventListener("pointerdown", dismiss);
      document.removeEventListener("focusin", dismiss);
    };
  }, [open]);
  function close() {
    setOpen(false);
    button.current?.focus();
  }
  return (
    <div
      ref={root}
      className="chat-menu"
      onKeyDown={(e) => {
        if (open && e.key === "Escape") {
          e.stopPropagation();
          close();
        }
      }}
    >
      <button
        type="button"
        className="chat-icon"
        ref={button}
        title={label}
        aria-label={label}
        aria-expanded={open}
        onClick={() => setOpen(!open)}
      >
        {trigger}
      </button>
      {open && (
        <div className={"chat-popup " + position}>{children(close)}</div>
      )}
    </div>
  );
}

export function ChatHeader({
  stage,
  provider,
  ai,
  allowKey,
  setKey,
  close,
}: ModelSettings & { stage: string; close: () => void }) {
  const [wide, expand] = useState(false);
  return (
    <header className="chat-header" data-wide={wide}>
      <strong>
        <Sparkles />
        项目助手 <span className="chat-stage">{stage}</span>
      </strong>
      <Menu label="助手设置" position="below" trigger={<Ellipsis />}>
        {(dismiss) => (
          <>
            <small>
              {provider === "deepseek"
                ? "DeepSeek Flash"
                : "OpenAI GPT-4.1 mini"}{" "}
              · {ai ? "已启用" : "未启用"}
            </small>
            {ai && provider === "deepseek" && <Balance />}
            {ai && allowKey && (
              <button
                type="button"
                onClick={() => {
                  dismiss();
                  setKey("");
                }}
              >
                清除本页 {providerNames[provider]} 密钥
              </button>
            )}
            <small>
              在输入框下方切换模型。发送消息会使用所选模型的 API 额度。
            </small>
          </>
        )}
      </Menu>
      <button
        className="chat-icon expand-chat"
        aria-label={wide ? "收窄侧栏" : "加宽侧栏"}
        title={wide ? "收窄侧栏" : "加宽侧栏"}
        onClick={() => expand(!wide)}
      >
        {wide ? <Minimize2 /> : <Maximize2 />}
      </button>
      <button
        className="chat-icon"
        aria-label="关闭助手"
        title="关闭助手"
        onClick={close}
      >
        <X />
      </button>
    </header>
  );
}

export function Credential({
  provider,
  setKey,
}: Pick<ModelSettings, "provider" | "setKey">) {
  return (
    <form
      className="credential"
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
  );
}

const starters = [
  [Lightbulb, "从产品想法开始", "我想做一款"],
  [Users, "从用户痛点开始", "我观察到一个问题，"],
  [MapPin, "从目标市场开始", "我想面向这个市场做一款产品，"],
] as const;
const actions = [
  [
    ScanSearch,
    "调研并拟方案",
    "search",
    "联网查找 2 款同类竞品，按规格整理价格和来源，再据此拟定一个差异化方案，提交草稿供我确认。",
  ],
  [Calculator, "算利润", "profit", "按已保存的成本测算利润"],
  [ChartNoAxesCombined, "比报价", "quotes", "比较项目报价"],
  [
    ListChecks,
    "按预算拟案",
    "budget",
    "按目标利润倒推成本，比较报价并起草询价方案",
  ],
] as const;
const stageActions = [
  ["梳理需求", "请总结已有需求，标出目前最影响决策的缺口。"],
  ["比较方向", "请比较已有的市场资料，区分证据和假设，建议优先验证哪个方向。"],
  ["起草商品规格", "结合已选方向，起草一份可以发给供应商询价的商品方案。"],
  ["检查成本", "检查报价和成本，列出尚未计入的费用。"],
  ["检查设计", "对照已采用的商品方案，检查最新设计还缺哪些打样细节。"],
  ["准备验收清单", "根据最新设计和已有反馈，列出这次打样的验收清单。"],
];
type ActionProps = {
  page: number;
  starting: boolean;
  ai: boolean;
  busy: boolean;
  run: (mode: string, text: string) => void;
};

function Actions({ starting, page, ai, busy, run }: ActionProps) {
  return (
    <div className="chat-actions">
      {!starting && ai && (
        <button
          type="button"
          disabled={busy}
          onClick={() => run("chat", stageActions[page][1])}
        >
          <Sparkles />
          {stageActions[page][0]}
          <ArrowUpRight />
        </button>
      )}
      {starting
        ? starters.map(([Icon, label, text]) => (
            <button
              key={label}
              type="button"
              disabled={busy}
              onClick={() => run("chat", text)}
            >
              <Icon />
              {label}
              <ArrowUpRight />
            </button>
          ))
        : actions.map(([Icon, label, mode, text]) =>
            mode !== "search" || ai ? (
              <button
                key={mode}
                type="button"
                disabled={busy}
                onClick={() => run(mode, text)}
              >
                <Icon />
                {label}
                {mode === "search" && <ArrowUpRight />}
              </button>
            ) : null,
          )}
    </div>
  );
}

export function ChatWelcome({
  name,
  ...action
}: ActionProps & { name: string }) {
  return (
    <div className="chat-welcome">
      <div className="assistant-mark">
        <Sparkles />
      </div>
      <h2>{action.starting ? "从哪里开始？" : pages[action.page]}</h2>
      <p>
        {action.starting
          ? `关于「${name}」，先告诉我一点想法，我会帮你梳理成具体的产品需求。`
          : `可以围绕「${name}」的${pages[action.page]}提问，或从下方选一项操作。`}
      </p>
      <Actions {...action} />
    </div>
  );
}

export function Composer({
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
  canStop,
  cancel,
  placeholder,
  ...action
}: ActionProps & {
  input: React.RefObject<HTMLTextAreaElement | null>;
  provider: Provider;
  choose: (p: Provider) => void;
  draft: string;
  write: (value: string) => void;
  web: boolean;
  limit: number;
  setLimit: (v: number) => void;
  toggle: (on: boolean) => void;
  send: () => void;
  canStop: boolean;
  cancel: () => void;
  placeholder: string;
}) {
  useLayoutEffect(() => {
    const element = input.current;
    if (!element) return;
    const grow = () => {
      element.style.height = "auto";
      element.style.height = element.scrollHeight + "px";
    };
    grow();
    let width = element.clientWidth;
    const observer = new ResizeObserver(() => {
      if (width === element.clientWidth) return;
      width = element.clientWidth;
      grow();
    });
    observer.observe(element);
    return () => observer.disconnect();
  }, [draft, input]);
  return (
    <div className="composer-wrap">
      {web && !action.busy && (
        <label className="search-limit">
          本次联网
          <select
            aria-label="检索上限"
            value={limit}
            onChange={(e) => setLimit(Number(e.target.value))}
          >
            <option value={1}>最多 1 次</option>
            <option value={3}>按需检索，最多 3 次</option>
          </select>
        </label>
      )}
      <form
        className="composer"
        onSubmit={(e) => {
          e.preventDefault();
          send();
        }}
      >
        <textarea
          rows={1}
          ref={input}
          aria-label="提问"
          disabled={action.busy}
          placeholder={placeholder}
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
        <div className="composer-tools">
          <Menu
            label="快捷操作"
            position="above"
            trigger={action.starting ? <CirclePlus /> : <SlidersHorizontal />}
          >
            {(dismiss) => (
              <Actions
                {...action}
                run={(mode, q) => {
                  dismiss();
                  action.run(mode, q);
                }}
              />
            )}
          </Menu>
          <button
            type="button"
            title="联网搜索"
            aria-label="联网搜索"
            className="chat-icon search-switch"
            aria-pressed={web}
            disabled={action.busy}
            onClick={() => toggle(!web)}
          >
            <Globe />
            {web && "联网"}
          </button>
          <label className="model-picker">
            <select
              aria-label="模型供应商"
              value={provider}
              disabled={action.busy}
              onChange={(e) => choose(e.target.value as Provider)}
            >
              <option value="deepseek">DeepSeek</option>
              <option value="openai">OpenAI</option>
            </select>
            <ChevronDown />
          </label>
          {canStop ? (
            <button
              type="button"
              className="chat-send"
              title="停止任务"
              aria-label="停止任务"
              onClick={cancel}
            >
              <Square fill="currentColor" />
            </button>
          ) : (
            <button
              className="chat-send"
              type="submit"
              title="发送"
              aria-label="发送"
              disabled={!action.ai || action.busy || !draft.trim()}
            >
              <ArrowUp />
            </button>
          )}
        </div>
      </form>
      <small className="composer-caption">
        {action.ai
          ? web
            ? "搜索与模型分析分别计费"
            : action.starting
              ? "使用 API 额度 · 明确要求调研会联网计费"
              : "发送将使用 API 额度"
          : "启用模型后可发送消息"}
      </small>
    </div>
  );
}
