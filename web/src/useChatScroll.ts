import { useLayoutEffect, useRef, useState } from "react";
import type { TaskRecord } from "./useTasks";

export function useChatScroll(open: boolean, latest?: TaskRecord) {
  const viewport = useRef<HTMLDivElement>(null);
  const content = useRef<HTMLDivElement>(null);
  const [away, setAway] = useState(false);
  const sticky = useRef(true);
  function follow() {
    const el = viewport.current;
    if (!el) return;
    sticky.current = true;
    el.scrollTop = el.scrollHeight;
    setAway(false);
  }
  function onScroll() {
    const el = viewport.current;
    if (!el) return;
    sticky.current = el.scrollHeight - el.clientHeight - el.scrollTop < 50;
    setAway(!sticky.current);
  }
  useLayoutEffect(() => {
    if (open) follow();
  }, [open, latest?.ID]);

  // Keep the beginning of a newly delivered long reply in view. A reader
  // browsing older messages stays where they are, even as tool results arrive.
  useLayoutEffect(() => {
    if (!open || !sticky.current || !latest?.Result.Answer) return;
    const el = viewport.current;
    const author = content.current?.querySelector(
      ".task:last-of-type .reply-meta",
    );
    if (!el || !author) return;
    const start =
      author.getBoundingClientRect().top -
      el.getBoundingClientRect().top +
      el.scrollTop -
      14;
    if (el.scrollHeight - start > el.clientHeight + 50) {
      el.scrollTop = start;
      onScroll();
    }
  }, [open, latest?.ID, latest?.Result.Answer]);

  useLayoutEffect(() => {
    if (!open || !viewport.current || !content.current) return;
    const observer = new ResizeObserver(() => {
      if (sticky.current) follow();
      else onScroll();
    });
    observer.observe(viewport.current);
    observer.observe(content.current);
    return () => observer.disconnect();
  }, [open]);
  return { viewport, content, away, follow, onScroll };
}
