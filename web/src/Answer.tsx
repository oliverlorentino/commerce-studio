import React from "react";
import Markdown from "react-markdown";
import gfm from "remark-gfm";

// Assistant responses may quote third-party pages. Never fetch embedded
// media, render raw HTML, or follow a non-web URI from the transcript.
function Answer({ text }: { text: string }) {
  return (
    <div className="answer">
      <Markdown
        skipHtml
        remarkPlugins={[gfm]}
        components={{
          a: ({ href, children }) =>
            href && /^https?:\/\//i.test(href) ? (
              <a href={href} rel="noopener noreferrer" target="_blank">
                {children}
              </a>
            ) : (
              <>{children}</>
            ),
          img: ({ alt }) => <>{alt}</>,
          table: ({ children }) => (
            <div className="answer-table">
              <table>{children}</table>
            </div>
          ),
          input: ({ checked }) => (
            <input type="checkbox" disabled checked={checked ?? false} />
          ),
        }}
      >
        {text}
      </Markdown>
    </div>
  );
}

export default React.memo(Answer);
