export const pages = [
  "需求梳理",
  "市场调研",
  "商品方案",
  "供应链与成本",
  "设计空间",
  "打样验证",
];
export interface Summary {
  Reports: number;
  ID: string;
  Name: string;
  Market: string;
  Sample: string;
  Updated: number;
  Archived: boolean;
  Evidence: number;
  Plans: number;
  Designs: number;
}
export const planSize = (v: Plan) =>
  v.Width && v.Depth
    ? [v.Width, v.Depth, v.Height].join(" × ") +
      " mm" +
      (v.Floor ? " · 底厚 " + v.Floor + " mm" : "")
    : v.Height + " mm";
export interface Plan {
  Width?: number;
  Depth?: number;
  Floor?: number;
  Name: string;
  Height: number;
  Material: string;
  Process: string;
  Customization: string;
  Spec: string;
}
export interface Evidence {
  Name: string;
  Source: string;
  Price: number;
  SKU: string;
  Finding: string;
}
export interface Quote {
  Supplier: string;
  Process: string;
  Source: string;
  Price: number;
  MOQ: number;
  Days: number;
  Plan: string;
  Design: string;
}
export interface Design {
  CAD?: {
    Version: number;
    Features: {
      Op: string;
      X: number;
      Y: number;
      Z: number;
      Width: number;
      Depth: number;
      Height: number;
      Radius: number;
    }[];
    Size: number[];
    Volume: number;
    Floor?: number;
  };
  Name: string;
  Height: number;
  Base: number;
  Model: string;
  Image: string;
  Label: string;
  Plan: string;
  Note: string;
}
export interface Costs {
  Sale: number;
  Production: number;
  Labor: number;
  Shipping: number;
  Packaging: number;
  Risk: number;
  Other: number;
  Rate: number;
  Target: number;
}
export interface Direction {
  Item: string;
  Audience: string;
  Goal: string;
  Constraints: string;
  Research: string;
}
export interface Brief extends Direction {
  Market: string;
  Channel: string;
  Summary: string;
}
export interface Preview {
  id: string;
  revision: number;
  provider: Provider;
  brief: Brief;
  pending: boolean;
  options?: string[];
}
export interface Message {
  NoMatches?: boolean;
  Retrieved?: string[];
  Options?: string[];
  Intake?: Brief;
  Question: string;
  Answer: string;
  Steps?: string[];
  Sources?: string[];
  Decision?: string;
  Draft?: {
    Report?: boolean;
    Brief?: Brief;
    Evidence: Evidence[];
    Plans: Plan[];
    Design?: Design;
  };
}
export interface Product {
  ResearchReport?: string;
  Direction?: Direction;
  Name: string;
  Market: string;
  Channel: string;
  Idea: string;
  Sample: string;
  Evidence: Evidence[];
  Plans: Plan[];
  Choice: number;
  Quotes: Quote[];
  Selected: number;
  Costs: Costs;
  Designs: Design[];
  Reviews: { Design: string; Status: string; Comment: string }[];
  Archived: boolean;
}
export interface Project {
  ID: string;
  Product: Product;
  Revision: number;
  Updated: number;
}
export type Provider = "deepseek" | "openai";
export const providerNames: Record<Provider, string> = {
  deepseek: "DeepSeek",
  openai: "OpenAI",
};
export interface View {
  reportCount: number;
  researchFocus?: { report?: string; version: number };
  project: Project;
  p: Product;
  save: (patch: Partial<Product>) => Promise<boolean>;
  go: (page: number) => void;
  ask: (
    prompt: string,
    target?: number,
    mode?: "chat" | "plan" | "cad",
  ) => void;
  preview?: Preview;
  chatOpen: boolean;
  ai: boolean;
  imageAI: boolean;
}
export function blank(): Product {
  return {
    Name: "",
    Market: "",
    Channel: "",
    Idea: "",
    Sample: "",
    Evidence: [],
    Plans: [],
    Choice: -1,
    Quotes: [],
    Selected: -1,
    Designs: [],
    Reviews: [],
    Archived: false,
    Costs: {
      Sale: 0,
      Production: 0,
      Labor: 0,
      Shipping: 0,
      Packaging: 0,
      Risk: 0,
      Other: 0,
      Rate: 0,
      Target: 3000,
    },
  };
}
export const usd = (c: number) =>
  new Intl.NumberFormat("en-US", { style: "currency", currency: "USD" }).format(
    c / 100,
  );
export const day = (d: number) =>
  new Date(d).toLocaleDateString("zh-CN", { month: "short", day: "numeric" });
const credentials: Record<Provider, string> = { deepseek: "", openai: "" };
export function configureKey(provider: Provider, value: string) {
  credentials[provider] = value;
}
function requestBody(path: string, method: string, data: unknown) {
  if (method !== "POST" || !data || typeof data !== "object") return data;
  if (path === "providers/deepseek/balance" && credentials.deepseek)
    return { Credential: credentials.deepseek };
  const task = data as { Mode?: string; Provider?: Provider };
  const provider =
    path.endsWith("/assistant") && task.Mode === "image"
      ? "openai"
      : path.endsWith("/tasks") &&
          (task.Mode === "chat" ||
            task.Mode === "plan" ||
            task.Mode === "cad" ||
            task.Mode === "search" ||
            task.Mode === "explore" ||
            task.Mode === "compare")
        ? task.Provider
        : undefined;
  return provider && credentials[provider]
    ? { ...data, Credential: credentials[provider] }
    : data;
}
export async function api<T>(
  path: string,
  data?: unknown,
  method = data === undefined ? "GET" : "POST",
  signal?: AbortSignal,
): Promise<T> {
  const file = data instanceof File;
  const r = await fetch("/api/" + path, {
    method,
    signal,
    headers: {
      "X-Studio": "1",
      "Content-Type":
        file && data.name.toLowerCase().endsWith(".stl")
          ? "model/stl"
          : file
            ? data.type
            : "application/json",
    },
    body: file ? data : JSON.stringify(requestBody(path, method, data)),
  });
  if (!r.ok) throw Error((await r.text()).slice(0, 160));
  return r.json();
}
export const asset = (id: string, file: string) =>
  "/api/projects/" + id + "/assets/" + file;
export const amount = (v: string) => Math.round(Number(v) * 100);
export function normalize(row: Project) {
  const p = row.Product;
  for (const k of [
    "Evidence",
    "Plans",
    "Quotes",
    "Designs",
    "Reviews",
  ] as const)
    p[k] ??= [];
  return row;
}
export function isStarting(p: Product) {
  return (
    !p.Direction &&
    !p.Idea &&
    !p.Evidence.length &&
    !p.Plans.length &&
    !p.Designs.length &&
    !p.Quotes.length
  );
}
export function selectDirection(name: string, index: number) {
  return `我选择第 ${index + 1} 个方向「${name}」，请整理成产品需求。`;
}

export function researchPrompt(p: Product) {
  const focus =
    p.Direction?.Research ||
    "调查目标市场同类商品的价格、评论痛点和差异化机会。";
  return (
    focus +
    "\n请联网查找 2 款具体竞品，核对规格、价格与来源，整理为待确认的调研记录。没有可靠证据的内容请标明未知。"
  );
}

export const cadUrl = (id: string, version: number) =>
  "/api/projects/" + id + "/designs/" + version + "/cad";
export const planPrompt =
  "请基于选定的商品方向和调研资料，生成可询价的商品方案草稿，包含尺寸、材质、工艺、定制方式、可验证的卖点和待验证项，交给我确认。";
