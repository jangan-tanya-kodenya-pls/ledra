import { api, API_PREFIX, downloadFile } from "./api";
import type {
  Block,
  BlockListResponse,
  CitizenReportCreateResponse,
  CreateProjectRequest,
  DisbursementRequest,
  DisbursementSimulateResponse,
  DisbursementSubmitResponse,
  DocType,
  DocumentRecord,
  DocumentUploadResponse,
  DocumentVerifyResponse,
  ExplorerVerifyResponse,
  FreezeProjectRequest,
  HealthzResponse,
  LoginRequest,
  LoginResponse,
  MilestoneProgressResponse,
  NodeStatus,
  Payment,
  PaymentDetailResponse,
  ProjectCreateResponse,
  ProjectFreezeResponse,
  ProjectListResponse,
  ProjectReportsResponse,
  ProjectResponse,
  PublicProjectSummaryResponse,
  ReadyzResponse,
  ReportCategory,
  TxLocation,
  TxStatusResponse,
  UpdateMilestoneProgressRequest,
  ValidatorsResponse,
} from "./types";

const enc = (value: string) => encodeURIComponent(value);

export interface WaitOption {
  wait?: boolean;
}

export interface PaginationQuery {
  limit?: number;
  offset?: number;
}

// 1. Health & Readiness
export const healthApi = {
  healthz: () => api<HealthzResponse>("/healthz", { rawPath: true, anonymous: true }),
  readyz: () => api<ReadyzResponse>("/readyz", { rawPath: true, anonymous: true }),
};

// 2. Authentication
export const authApi = {
  login: (body: LoginRequest) =>
    api<LoginResponse>("/auth/login", { method: "POST", body, anonymous: true }),
};

// 3. Projects & Milestones
export const projectsApi = {
  create: (body: CreateProjectRequest, opts: WaitOption = { wait: true }) =>
    api<ProjectCreateResponse>("/projects", {
      method: "POST",
      query: opts.wait ? { wait: true } : undefined,
      body,
    }),

  list: (query?: PaginationQuery) =>
    api<ProjectListResponse>("/projects", { query: query ? { ...query } : undefined }),

  get: (id: string) => api<ProjectResponse>(`/projects/${enc(id)}`),

  updateMilestoneProgress: (
    id: string,
    mid: string,
    body: UpdateMilestoneProgressRequest,
    opts: WaitOption = { wait: true },
  ) =>
    api<MilestoneProgressResponse>(`/projects/${enc(id)}/milestones/${enc(mid)}/progress`, {
      method: "POST",
      query: opts.wait ? { wait: true } : undefined,
      body,
    }),

  freeze: (id: string, body: FreezeProjectRequest, opts: WaitOption = { wait: true }) =>
    api<ProjectFreezeResponse>(`/projects/${enc(id)}/freeze`, {
      method: "POST",
      query: opts.wait ? { wait: true } : undefined,
      body,
    }),

  unfreeze: (id: string, body: FreezeProjectRequest, opts: WaitOption = { wait: true }) =>
    api<ProjectFreezeResponse>(`/projects/${enc(id)}/unfreeze`, {
      method: "POST",
      query: opts.wait ? { wait: true } : undefined,
      body,
    }),

  qrUrl: (id: string) => `${API_PREFIX}/projects/${enc(id)}/qr.png`,

  getPublicSummary: (id: string) =>
    api<PublicProjectSummaryResponse>(`/public/projects/${enc(id)}`, { anonymous: true }),
};

// 4. Documents
export const documentsApi = {
  upload: (
    projectId: string,
    input: { milestone_id: string; doc_type: DocType | string; file: File },
    opts: WaitOption = { wait: true },
  ) => {
    const fd = new FormData();
    fd.set("milestone_id", input.milestone_id);
    fd.set("doc_type", input.doc_type);
    fd.set("file", input.file);
    return api<DocumentUploadResponse>(`/projects/${enc(projectId)}/documents`, {
      method: "POST",
      query: opts.wait ? { wait: true } : undefined,
      body: fd,
    });
  },

  list: (projectId: string) =>
    api<DocumentRecord[]>(`/projects/${enc(projectId)}/documents`),

  download: (sha256: string, fallbackName?: string) =>
    downloadFile(`/documents/${enc(sha256)}`, fallbackName ?? `${sha256}.bin`),

  verify: (file: File) => {
    const fd = new FormData();
    fd.set("file", file);
    return api<DocumentVerifyResponse>("/documents/verify", {
      method: "POST",
      body: fd,
    });
  },
};

// 5. Disbursements & Payments
export const disbursementsApi = {
  create: (
    projectId: string,
    body: DisbursementRequest,
    idempotencyKey: string,
    opts: WaitOption = { wait: true },
  ) =>
    api<DisbursementSubmitResponse>(`/projects/${enc(projectId)}/disbursements`, {
      method: "POST",
      query: opts.wait ? { wait: true } : undefined,
      headers: { "Idempotency-Key": idempotencyKey },
      body,
    }),

  simulate: (projectId: string, body: DisbursementRequest) =>
    api<DisbursementSimulateResponse>(`/projects/${enc(projectId)}/disbursements/simulate`, {
      method: "POST",
      body,
    }),

  listPayments: (projectId: string, status?: string) =>
    api<Payment[]>(`/projects/${enc(projectId)}/payments`, {
      query: status ? { status } : undefined,
    }),

  getPayment: (paymentId: string) =>
    api<PaymentDetailResponse>(`/payments/${enc(paymentId)}`),
};

// 6. Citizen Reports
export const reportsApi = {
  create: (
    input: {
      project_id: string;
      category: ReportCategory | string;
      description: string;
      contact?: string;
      photo?: File | null;
    },
    opts: WaitOption = { wait: true },
  ) => {
    const fd = new FormData();
    fd.set("project_id", input.project_id);
    fd.set("category", input.category);
    fd.set("description", input.description);
    if (input.contact) fd.set("contact", input.contact);
    if (input.photo) fd.set("photo", input.photo);
    return api<CitizenReportCreateResponse>("/reports", {
      method: "POST",
      query: opts.wait ? { wait: true } : undefined,
      body: fd,
      anonymous: true,
    });
  },

  list: (projectId: string, query?: PaginationQuery) =>
    api<ProjectReportsResponse>(`/projects/${enc(projectId)}/reports`, {
      query: query ? { ...query } : undefined,
    }),
};

// 7. Blockchain Explorer
export const explorerApi = {
  listBlocks: (query?: PaginationQuery) =>
    api<BlockListResponse>("/explorer/blocks", { query: query ? { ...query } : undefined }),

  getBlock: (height: number | string) =>
    api<Block>(`/explorer/blocks/${enc(String(height))}`),

  getTx: (hash: string) =>
    api<TxStatusResponse>(`/explorer/tx/${enc(hash)}`),

  verify: (node?: string) =>
    api<ExplorerVerifyResponse>("/explorer/verify", {
      query: node ? { node } : undefined,
    }),

  listNodes: () => api<NodeStatus[]>("/explorer/nodes"),

  getValidators: () => api<ValidatorsResponse>("/explorer/validators"),
};

// 8. Audit
export const auditApi = {
  getProjectTrail: (projectId: string) =>
    api<TxLocation[]>(`/audit/projects/${enc(projectId)}/trail`),

  getRejections: (projectId?: string) =>
    api<TxLocation[]>("/audit/rejections", {
      query: projectId ? { project_id: projectId } : undefined,
    }),
};

export const apiClient = {
  health: healthApi,
  auth: authApi,
  projects: projectsApi,
  documents: documentsApi,
  disbursements: disbursementsApi,
  reports: reportsApi,
  explorer: explorerApi,
  audit: auditApi,
};
