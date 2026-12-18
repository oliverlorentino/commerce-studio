import React from "react";
import { ArrowRight, Check, CircleCheck, CornerUpLeft } from "lucide-react";
import { pages, View } from "./model";
import { workflow } from "./workflow";

export function Workflow({
  p,
  reportCount,
  go,
  page,
}: View & { page: number }) {
  const { done, current, finished, goals } = workflow(p, reportCount);
  const browsing = page !== current;
  const advance = browsing && !finished;
  return (
    <section aria-label="产品孵化进度" className="workflow">
      <ol className="stepper">
        {pages.map((label, i) => (
          <li
            key={label}
            className={
              (done[i] ? "complete " : "") +
              (page === i ? "viewing " : "") +
              (current === i && !finished ? "current" : "")
            }
          >
            <button
              aria-label={label}
              data-short={["需求", "调研", "方案", "成本", "设计", "打样"][i]}
              aria-current={page === i ? "step" : undefined}
              title={
                label +
                " · " +
                (done[i] ? "已完成" : current === i ? "进行中" : "待完成")
              }
              onClick={() => go(i)}
            >
              <span>{done[i] ? <Check /> : i + 1}</span>
              {label}
            </button>
          </li>
        ))}
      </ol>
      <div className="step-guide">
        {finished ? (
          <strong>
            <CircleCheck />
            打样验收已通过
          </strong>
        ) : (
          <>
            <strong>
              {browsing
                ? done[page]
                  ? "已完成"
                  : "预览"
                : "第 " + (page + 1) + " 步"}{" "}
              · {pages[page]}
            </strong>
            <span>{done[page] ? goals[current] : goals[page]}</span>
          </>
        )}
        {advance && (
          <button
            className={page < current ? "primary" : "outline"}
            onClick={() => go(current)}
          >
            {page > current && <CornerUpLeft />}
            {page < current ? "下一步 · " : "返回"}
            {pages[current]}
            {page < current && <ArrowRight />}
          </button>
        )}
      </div>
    </section>
  );
}
