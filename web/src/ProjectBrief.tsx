import React from "react";
import {
  ArrowRight,
  MessageSquareText,
  ScanSearch,
  Target,
  Users,
  Globe2,
  Package,
  SlidersHorizontal,
  Sparkles,
} from "lucide-react";
import { Brief, View, researchPrompt, selectDirection } from "./model";
import "./brief.css";

const fields = [
  ["Item", "商品方向", Package],
  ["Market", "目标市场", Globe2],
  ["Channel", "销售渠道", ScanSearch],
  ["Audience", "目标用户", Users],
  ["Goal", "项目目标", Target],
  ["Constraints", "具体要求", SlidersHorizontal],
] as const;
export function BriefDetails({
  brief,
  compact = false,
}: {
  brief: Brief;
  compact?: boolean;
}) {
  return (
    <section
      className={compact ? "brief-details brief-compact" : "brief-details"}
    >
      {!compact && brief.Summary && (
        <p className="brief-summary">{brief.Summary}</p>
      )}
      <dl>
        {fields.map(
          ([key, title, Icon]) =>
            brief[key] && (
              <div key={key}>
                <dt>
                  <Icon />
                  {title}
                </dt>
                <dd>{brief[key]}</dd>
              </div>
            ),
        )}
      </dl>
      {compact && brief.Research && (
        <div className="draft-research">
          <small>下一步调研问题</small>
          <p>{brief.Research}</p>
        </div>
      )}
    </section>
  );
}
export function ProjectBrief({
  p,
  go,
  ask,
  preview,
  chatOpen,
  reportCount,
}: View) {
  const saved = p.Direction && {
    ...p.Direction,
    Market: p.Market,
    Channel: p.Channel,
    Summary: p.Idea,
  };
  const brief = preview?.brief ?? saved;
  const hasInfo = brief && fields.some(([key]) => brief[key]);
  if (!brief || !hasInfo)
    return (
      <section className="brief-welcome">
        <div className="brief-icon">
          <MessageSquareText />
        </div>
        <h2>{chatOpen ? "项目需求" : "先聊聊你的产品想法"}</h2>
        <p>
          {chatOpen
            ? "和助手对话时，这里会同步整理你的产品想法。"
            : "从一个场景、一类买家，或一个想解决的问题开始。助手会边聊边整理，把你确认的需求放在这里。"}
        </p>
        <div className="brief-hints">
          <span>
            <Package />
            想做什么
          </span>
          <span>
            <Globe2 />
            准备卖到哪里
          </span>
          <span>
            <Users />
            帮谁解决什么问题
          </span>
        </div>
        {!chatOpen && (
          <button className="primary" onClick={() => ask("")}>
            <Sparkles />
            和助手聊聊
          </button>
        )}
      </section>
    );
  return (
    <section className="project-brief">
      <header>
        <h2>{preview ? "需求草稿" : "需求摘要"}</h2>
        {preview ? (
          <span className="brief-state">
            {preview.pending
              ? "待确认"
              : preview.options?.length
                ? "待选方向"
                : "梳理中"}
          </span>
        ) : (
          <button className="outline" onClick={() => ask("我想调整项目需求，")}>
            <Sparkles />
            调整需求
          </button>
        )}
      </header>
      <BriefDetails brief={brief} />
      {!!preview?.options?.length && !reportCount && (
        <div className="research-focus">
          <small>
            <ScanSearch />
            调研候选方向
          </small>
          {preview.options.map((name, index) => (
            <button
              className="line"
              key={name}
              onClick={() => ask(selectDirection(name, index))}
            >
              {index + 1}. {name}
              <ArrowRight />
            </button>
          ))}
        </div>
      )}
      {preview ? (
        <div className="brief-note">
          <small>
            {preview.pending
              ? "确认后将更新项目需求，暂不启动联网搜索。"
              : preview.options?.length
                ? "调研报告已收录到市场调研。选定方向后，再确认产品需求。"
                : "可以继续补充，或让助手先调研商品方向。"}
          </small>
          {!chatOpen && (
            <button className="outline" onClick={() => ask("")}>
              继续对话
              <ArrowRight />
            </button>
          )}
        </div>
      ) : (
        <div className="research-focus">
          <small>
            <ScanSearch />
            {reportCount ? "调研问题" : "下一步 · 市场调研"}
          </small>
          <p>{brief.Research}</p>
          {reportCount ? (
            <button className="outline" onClick={() => go(1)}>
              查看调研报告
              <ArrowRight />
            </button>
          ) : (
            <button
              className="primary"
              onClick={() => {
                ask(researchPrompt(p), true, 1);
              }}
            >
              准备联网调研
              <ArrowRight />
            </button>
          )}
        </div>
      )}
    </section>
  );
}
