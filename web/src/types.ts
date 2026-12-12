export type Severity = "critical" | "high" | "medium" | "low" | "info";
export const SEVERITIES: Severity[] = ["critical", "high", "medium", "low", "info"];

export type Status = "queued" | "running" | "done" | "failed" | "cancelled";

export type InputKind = "upload" | "git" | "path" | "text" | "question" | "pr" | "networks" | "scope" | "none";

export interface EngineOption {
  name: string;
  type: "bool" | "string" | "choice";
  default: unknown;
  choices?: string[];
  label: string;
}

export interface Engine {
  id: string;
  area: string;
  tool: string;
  project: string;
  inputs: InputKind[];
  options: EngineOption[];
  uses_llm: boolean;
  dangerous: boolean;
  title: string;
  description: string;
  area_title: string;
  enabled: boolean;
  reason?: string;
}

export interface Area {
  id: string;
  title: string;
  description: string;
}

export interface EnginesResponse {
  engines: Engine[];
  areas: Area[];
  pentest_enabled: boolean;
  paths_enabled: boolean;
}

export interface Finding {
  rule: string;
  severity: Severity;
  title?: string;
  message: string;
  file?: string;
  line?: number;
  source?: string;
  category?: string;
  suggestion?: string;
}

export interface PlanStep {
  title: string;
  why: string;
  priority: string;
  files: string[];
  actions: string[];
  commands: string[];
  patch: string;
  verify: string[];
}

export interface Result {
  ok: boolean;
  summary: string;
  counts: Record<Severity, number>;
  findings: Finding[];
  plan?: { title: string; generator: string; steps: PlanStep[]; notes: string[] };
  answer?: string;
  sources?: unknown[];
  metrics?: Record<string, unknown>;
  artifacts: string[];
  error?: string;
}

export interface JobInput {
  kind: InputKind;
  filename?: string;
  url?: string;
  ref?: string;
  path?: string;
  text?: string;
  forge?: string;
  repo?: string;
  number?: number;
  networks?: string[];
}

export interface Job {
  id: string;
  engine: string;
  status: Status;
  input: JobInput;
  options: Record<string, unknown>;
  lang: string;
  server?: string;
  created_at: string;
  started_at?: string;
  finished_at?: string;
  error?: string;
  result?: Result;
}

export interface Info {
  name: string;
  version: string;
  auth: boolean;
  /** single sign-on through a trusted reverse proxy is configured */
  sso?: boolean;
  /** user the proxy signed in; "" or missing = use the token */
  user?: string;
  languages: { code: string; name: string }[];
  default_lang: string;
  max_upload_mb: number;
}

export interface ServerStatus {
  name: string;
  url: string;
  up: boolean;
  models: string[];
  error?: string;
}

export interface Stats {
  jobs: Partial<Record<Status, number>>;
  queue: { waiting: number; running: number; workers: number };
  version: string;
}
