import { Chat } from "./Chat";
import { configureKey, Provider, providerNames } from "./model";
import React, { useEffect, useState, useRef, lazy, Suspense } from "react";
import { createRoot } from "react-dom/client";
import {
  Box,
  Boxes,
  Search,
  Plus,
  Archive,
  FolderOpen,
  PanelsTopLeft,
  ChevronRight,
  LayoutGrid,
  List,
  PanelLeft,
  PanelRight,
  PenLine,
} from "lucide-react";
import {
  isStarting,
  Preview,
  Product,
  Summary,
  Project,
  View,
  api,
  blank,
  normalize,
  day,
} from "./model";
import { ProjectForm, Modal, Cover, Overview } from "./ui";
import { Research } from "./Research";
import { Plans } from "./Plans";
import { Supply } from "./Supply";
import "./style.css";
import "./chat.css";
import { workflow } from "./workflow";
import { Workflow } from "./Workflow";
import "./workflow.css";
const Studio = lazy(() => import("./Studio"));
const Samples = lazy(() => import("./Samples"));
const screens = [Overview, Research, Plans, Supply, Studio, Samples];
interface Index {
  projects: Summary[];
  defaultProvider: Provider;
  providers: Record<Provider, boolean>;
}
function App() {
  const [index, setIndex] = useState<Index>({
    projects: [],
    defaultProvider: "deepseek",
    providers: { deepseek: false, openai: false },
  });
  const [project, select] = useState<Project>();
  const [page, setPage] = useState(0);
  const [researchFocus, focusResearch] = useState<View["researchFocus"]>();
  function go(i: number) {
    if (i !== page) {
      toggleWeb(false);
      setPage(i);
      window.scrollTo(0, 0);
    }
  }
  const reportCount =
    index.projects.find((s) => s.ID === project?.ID)?.Reports || 0;
  const [archived, archive] = useState(false);
  const [list, setList] = useState(false);
  const [query, search] = useState("");
  const [hideNav, collapse] = useState(false);
  const [modal, edit] = useState<"create" | "edit">();
  const [override, choose] = useState<Provider>();
  const [sessionKeys, enable] = useState<Record<Provider, boolean>>({
    deepseek: false,
    openai: false,
  });
  const provider = override ?? index.defaultProvider;
  const ai = index.providers[provider] || sessionKeys[provider];
  const [chat, openChat] = useState(false);
  const [drafts, setDrafts] = useState<Record<number, string>>({});
  const draft = drafts[page] || "";
  function write(value: string, stage = page) {
    setDrafts((old) => ({ ...old, [stage]: value }));
  }
  const [web, toggleWeb] = useState(false);
  const [preview, showPreview] = useState<Preview>();

  const [error, fail] = useState("");
  const [loading, wait] = useState(true);
  const lock = useRef(false);
  const seq = useRef(0);
  async function reload() {
    setIndex(await api<Index>("projects"));
  }
  useEffect(() => {
    reload()
      .catch((e) => fail(e.message))
      .finally(() => wait(false));
  }, []);
  async function navigate(id?: string, arch = false) {
    if (lock.current) return;
    const ticket = ++seq.current;
    fail("");
    search("");
    archive(arch);
    openChat(false);
    toggleWeb(false);
    showPreview(undefined);
    focusResearch(undefined);
    setDrafts({});
    setPage(0);
    if (!id) {
      select(undefined);
      wait(false);
      return;
    }
    wait(true);
    try {
      const [raw, summary] = await Promise.all([
        api<Project>("projects/" + id),
        api<Index>("projects"),
      ]);
      const next = normalize(raw);
      if (ticket === seq.current) {
        select(next);
        setIndex(summary);
        const count =
          summary.projects.find((s) => s.ID === next.ID)?.Reports || 0;
        setPage(workflow(next.Product, count).current);
        if (isStarting(next.Product) && !count) openChat(true);
        window.scrollTo(0, 0);
      }
    } catch (e) {
      fail(String(e));
    } finally {
      if (ticket === seq.current) wait(false);
    }
  }
  async function save(patch: Partial<Product>, create = false) {
    if (lock.current) return false;
    lock.current = true;
    fail("");
    try {
      const old = create ? undefined : project;
      const Product = { ...(old?.Product || blank()), ...patch };
      if (
        Product.ResearchReport &&
        !patch.ResearchReport &&
        Product.ResearchReport === old?.Product.ResearchReport &&
        (Product.Direction?.Item !== old.Product.Direction?.Item ||
          Product.Market !== old.Product.Market)
      )
        delete Product.ResearchReport;
      const next = normalize(
        await api<Project>(
          "projects" + (old ? "/" + old.ID : ""),
          { Product, Revision: old?.Revision || 0 },
          old ? "PUT" : "POST",
        ),
      );
      ++seq.current;
      wait(false);
      select(next);
      edit(undefined);
      if (create) {
        setPage(0);
        setDrafts({});
        openChat(true);
        toggleWeb(false);
        showPreview(undefined);
        focusResearch(undefined);
        archive(false);
      }
      await reload().catch(() => fail("项目已保存，请刷新列表。"));
      return true;
    } catch (e) {
      fail(String(e));
      return false;
    } finally {
      lock.current = false;
    }
  }
  const recent = index.projects.filter((s) => !s.Archived);
  const shown = index.projects.filter(
    (s) =>
      s.Archived === archived &&
      (s.Name + s.Market).toLowerCase().includes(query.toLowerCase()),
  );
  const view: View | undefined = project && {
    project,
    p: project.Product,
    save,
    go,
    reportCount,
    researchFocus,
    preview:
      preview?.id === project.ID &&
      preview.revision === project.Revision &&
      preview.provider === provider
        ? preview
        : undefined,
    chatOpen: chat,
    ask: (q, search = false, target = page) => {
      go(target);
      toggleWeb(search);
      if (q) write(q, target);
      openChat(true);
    },
    ai,
    imageAI: index.providers.openai || sessionKeys.openai,
  };
  const Screen = screens[page];
  return (
    <div
      className={
        "app " +
        (hideNav ? "compact " : "") +
        (project && chat ? "chatting" : "")
      }
    >
      <nav>
        <div className="logo">
          <Boxes /> Commerce Studio
        </div>
        <button onClick={() => edit("create")}>
          <Plus />
          新建项目
        </button>
        <button
          className={!project && !archived ? "active" : ""}
          onClick={() => navigate()}
        >
          <PanelsTopLeft />
          所有项目
        </button>
        <button
          className={!project && archived ? "active" : ""}
          onClick={() => navigate(undefined, true)}
        >
          <Archive />
          归档
        </button>
        <h4>最近更新</h4>
        {recent.slice(0, 8).map((x) => (
          <button
            className={x.ID === project?.ID ? "active" : ""}
            key={x.ID}
            onClick={() => navigate(x.ID)}
          >
            <FolderOpen />
            {x.Name}
          </button>
        ))}
        <footer>
          <span className="avatar">CS</span>
          <div>
            个人工作区
            <small>
              {ai ? providerNames[provider] + " · 已配置" : "手动模式"}
            </small>
          </div>
        </footer>
      </nav>
      <main>
        <header className="bar">
          <button
            className="collapse"
            aria-label="切换导航"
            onClick={() => collapse(!hideNav)}
          >
            <PanelLeft />
          </button>
          <button onClick={() => navigate()}>工作区</button>
          <ChevronRight />
          {!project && (
            <button
              className="phone"
              onClick={() => navigate(undefined, !archived)}
            >
              {archived ? "所有项目" : "归档"}
            </button>
          )}
          <b>{project?.Product.Name || (archived ? "归档" : "所有项目")}</b>
          {project && (
            <button className="outline" onClick={() => openChat(!chat)}>
              <PanelRight />
              项目助手
            </button>
          )}
        </header>
        <div className={view ? "canvas project-canvas" : "canvas"}>
          {error && !modal && <div role="alert">{error}</div>}
          {loading ? (
            <p>正在加载…</p>
          ) : !view ? (
            <>
              <header className="title">
                <h1>{archived ? "归档项目" : "产品项目"}</h1>
                <button className="primary" onClick={() => edit("create")}>
                  <Plus />
                  新建项目
                </button>
              </header>
              <header className="tools">
                <label className="search">
                  <Search />
                  <input
                    type="search"
                    placeholder="搜索项目"
                    value={query}
                    onChange={(e) => search(e.target.value)}
                  />
                </label>
                <div className="switch">
                  <button
                    aria-label="网格"
                    className={!list ? "active" : ""}
                    onClick={() => setList(false)}
                  >
                    <LayoutGrid />
                  </button>
                  <button
                    aria-label="列表"
                    className={list ? "active" : ""}
                    onClick={() => setList(true)}
                  >
                    <List />
                  </button>
                </div>
              </header>
              <section className={list ? "list" : "cards"}>
                {shown.map((x) => (
                  <button
                    className="card"
                    key={x.ID}
                    onClick={() => navigate(x.ID)}
                  >
                    <Cover sample={x.Sample} />
                    <div>
                      <strong>{x.Name}</strong>
                      <small>
                        {[x.Market, x.Sample ? "示例项目" : "", day(x.Updated)]
                          .filter(Boolean)
                          .join(" · ")}
                      </small>
                    </div>
                    <span className="details">
                      <span>
                        <Search />
                        {x.Reports || 0} 份报告 · {x.Evidence} 个竞品
                      </span>
                      <span>
                        <Box />
                        {x.Designs} 个版本
                      </span>
                    </span>
                  </button>
                ))}
              </section>
              {!shown.length && (
                <p className="empty">
                  {query
                    ? "没有匹配的项目"
                    : archived
                      ? "暂无归档项目"
                      : "新建一个项目，开始设计第一款产品。"}
                </p>
              )}
            </>
          ) : (
            <>
              <header className="title">
                <h1>{view.p.Name}</h1>
                <button className="outline" onClick={() => edit("edit")}>
                  <PenLine />
                  编辑项目
                </button>
              </header>
              <Workflow {...view} page={page} />
              <Suspense fallback={<p>加载设计工具…</p>}>
                <Screen
                  key={
                    view.project.ID +
                    (page === 4 ? ":" + view.p.Designs.length : "")
                  }
                  {...view}
                />
              </Suspense>
            </>
          )}
        </div>
      </main>
      {view && (
        <Chat
          key={view.project.ID}
          {...view}
          accept={(next) => {
            select((old) =>
              old?.ID === next.ID && next.Revision > old.Revision
                ? normalize(next)
                : old,
            );
            reload().catch(() => fail("项目已保存，请刷新列表。"));
          }}
          onReport={(id, move) => {
            focusResearch((old) => ({
              report: id,
              version: (old?.version || 0) + 1,
            }));
            if (move && page === 0) go(1);
            if (!move) window.scrollTo(0, 0);
            if (move)
              reload().catch(() => fail("报告已保存，刷新项目列表失败。"));
          }}
          showPreview={showPreview}
          web={web}
          toggle={toggleWeb}
          provider={provider}
          choose={choose}
          allowKey={!index.providers[provider]}
          setKey={(value) => {
            configureKey(provider, value);
            enable((old) => ({ ...old, [provider]: Boolean(value) }));
          }}
          on={chat}
          page={page}
          draft={draft}
          write={write}
          close={() => openChat(false)}
        />
      )}
      {modal && (
        <Modal
          title={modal === "create" ? "新建项目" : "编辑项目"}
          close={() => edit(undefined)}
        >
          {error && <div role="alert">{error}</div>}
          <ProjectForm
            key={modal === "edit" ? project?.Revision : "new"}
            initial={modal === "edit" && project ? project.Product : blank()}
            submit={(v) => save(v, modal === "create")}
          />
          {modal === "edit" && project && (
            <button
              onClick={() => save({ Archived: !project.Product.Archived })}
            >
              <Archive />
              {project.Product.Archived ? "恢复项目" : "归档项目"}
            </button>
          )}
        </Modal>
      )}
    </div>
  );
}
createRoot(document.getElementById("root")!).render(<App />);
