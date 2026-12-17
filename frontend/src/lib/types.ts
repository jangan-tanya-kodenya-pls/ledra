// Types mirror the JSON returned by the Go API gateway (blockchain/internal/**)
// and docs-api/types.ts.

// ============================================================================
// 1. Global Envelope & Pagination
// ============================================================================

export interface ApiErrorBody<TDetails = unknown> {
  code: HttpErrorCode | string;
  message: string;
  details?: TDetails;
}

export type ApiError<TDetails = unknown> = ApiErrorBody<TDetails>;

export interface ApiSuccessEnvelope<T> {
  data: T;
  error: null;
}

export interface ApiErrorEnvelope<TDetails = unknown> {
  data: null;
  error: ApiErrorBody<TDetails>;
}

export type ApiEnvelope<T, TDetails = unknown> =
  | ApiSuccessEnvelope<T>
  | ApiErrorEnvelope<TDetails>;

export interface Envelope<T, TDetails = unknown> {
  data: T | null;
  error: ApiErrorBody<TDetails> | null;
}

export interface PaginatedResponse<T> {
  items: T[];
  total: number;
  limit: number;
  offset: number;
}

export interface OffsetListResponse<T> {
  items: T[];
  limit: number;
  offset: number;
}

export interface Paged<T> {
  items: T[];
  total?: number;
  limit: number;
  offset: number;
}

// ============================================================================
// 2. Enums & Code Unions
// ============================================================================

export type UserRole = "ADMIN" | "AUDITOR";
export type Role = UserRole;

export type ActorRole = "ADMIN" | "AUDITOR" | "PUBLIC" | "SYSTEM";

export type DocType =
  | "CONTRACT"
  | "INVOICE"
  | "PROGRESS_REPORT"
  | "PROGRESS_PHOTO"
  | "BAST"
  | "OTHER";

export type ReportCategory = "QUALITY" | "DELAY" | "FRAUD" | "OTHER";

export type PaymentStatus =
  | "AUTHORIZED"
  | "PENDING"
  | "UNKNOWN"
  | "PAID"
  | "FAILED";

export type ReceiptStatus = "ACCEPTED" | "REJECTED";

export type ReceiptEvent =
  | "PAYMENT_AUTHORIZED"
  | "VALIDATOR_APPLIED"
  | "VALIDATOR_ADDED"
  | "VALIDATOR_REMOVED"
  | "VALIDATOR_APPLICATION_REJECTED";

export type TxType =
  | "GENESIS"
  | "PROJECT_CREATED"
  | "MILESTONE_PROGRESS_UPDATED"
  | "DOCUMENT_REGISTERED"
  | "DISBURSEMENT_REQUESTED"
  | "PAYMENT_STATUS_RECORDED"
  | "PROJECT_FROZEN"
  | "PROJECT_UNFROZEN"
  | "CITIZEN_REPORT_FILED"
  | "VALIDATOR_JOIN_REQUESTED"
  | "VALIDATOR_VOTE";

export type ValidatorVoteAction = "ADD" | "REJECT" | "REMOVE";

export type HttpErrorCode =
  | "ERR_VALIDATION"
  | "ERR_UNAUTHORIZED"
  | "ERR_FORBIDDEN"
  | "ERR_NOT_FOUND"
  | "ERR_IDEMPOTENCY_CONFLICT"
  | "ERR_DUPLICATE_TX"
  | "ERR_DUPLICATE_NONCE"
  | "ERR_FILE_TOO_LARGE"
  | "ERR_UNSUPPORTED_MEDIA"
  | "ERR_RATE_LIMITED"
  | "ERR_LEADER_UNAVAILABLE"
  | "ERR_NODE_UNAVAILABLE"
  | "ERR_MEMPOOL_FULL"
  | "ERR_INTERNAL"
  | "ERR_CHAIN_ID_MISMATCH"
  | "ERR_UNKNOWN_SIGNER"
  | "ERR_SIGNER_NOT_ALLOWED"
  | "ERR_HASH_MISMATCH"
  | "ERR_BAD_SIGNATURE"
  | "ERR_NON_CANONICAL_PAYLOAD"
  | "ERR_TX_EXPIRED"
  | "ERR_TX_FUTURE"
  | "ERR_INVALID_PAYLOAD"
  | "ERR_CONFLICT";

export type SmartContractRejectionCode =
  | "ERR_INVALID_PAYLOAD"
  | "ERR_PROJECT_NOT_FOUND"
  | "ERR_PROJECT_EXISTS"
  | "ERR_PROJECT_FROZEN"
  | "ERR_INVALID_BUDGET"
  | "ERR_MILESTONES_EXCEED_BUDGET"
  | "ERR_INVALID_MILESTONE"
  | "ERR_INVALID_CONTRACTOR"
  | "ERR_INVALID_AMOUNT"
  | "ERR_BUDGET_EXCEEDED"
  | "ERR_BENEFICIARY_MISMATCH"
  | "ERR_DUPLICATE_INVOICE"
  | "ERR_MILESTONE_NOT_FOUND"
  | "ERR_MILESTONE_ORDER"
  | "ERR_MILESTONE_AMOUNT_EXCEEDED"
  | "ERR_PROGRESS_NOT_REACHED"
  | "ERR_DOCUMENT_UNKNOWN"
  | "ERR_DOCUMENT_MISSING"
  | "ERR_MILESTONE_ALREADY_DISBURSED"
  | "ERR_INVALID_PROGRESS"
  | "ERR_PROGRESS_REGRESSION"
  | "ERR_INVALID_DOC_TYPE"
  | "ERR_INVALID_HASH"
  | "ERR_DUPLICATE_DOCUMENT"
  | "ERR_FORBIDDEN_ROLE"
  | "ERR_ALREADY_FROZEN"
  | "ERR_NOT_FROZEN"
  | "ERR_PAYMENT_NOT_FOUND"
  | "ERR_INVALID_STATUS"
  | "ERR_INVALID_TRANSITION"
  | "ERR_INVALID_CATEGORY"
  | "ERR_DUPLICATE_REPORT";

export type GovernanceRejectionCode =
  | "GOV_INVALID_PAYLOAD"
  | "GOV_ALREADY_MEMBER"
  | "GOV_ALREADY_APPLIED"
  | "GOV_ID_TAKEN"
  | "GOV_SIGNER_NOT_VALIDATOR"
  | "GOV_NO_APPLICATION"
  | "GOV_NOT_MEMBER"
  | "GOV_LAST_VALIDATOR"
  | "GOV_DUPLICATE_VOTE";

export type RejectionCode = SmartContractRejectionCode | GovernanceRejectionCode;

// ============================================================================
// 3. Health & Auth
// ============================================================================

export interface HealthzResponse {
  status: "ok";
}

export interface ReadyzResponse {
  status: "ready";
}

export interface LoginRequest {
  username: string;
  password: string;
}

export interface LoginResponse {
  token: string;
  role: UserRole;
  expires_at: string; // RFC3339 UTC timestamp
}

export interface JwtClaims {
  username: string;
  role: UserRole;
  sub?: string;
  iat?: number;
  exp?: number;
}

// ============================================================================
// 4. Projects & Milestones
// ============================================================================

export interface Contractor {
  name: string;
  bank_code: string;
  account_number: string; // Masked as "******7000" when unauthenticated
  account_name: string;
}

export interface Beneficiary {
  bank_code: string;
  account_number: string; // Masked as "******7000" when unauthenticated
  account_name: string;
}

export interface MilestoneInput {
  milestone_id: string;
  seq: number;
  name: string;
  amount: number; // int64 Rupiah
  required_progress: number; // 0..100
  required_doc_types?: Array<DocType | string>;
}

export interface Milestone {
  milestone_id: string;
  seq: number;
  name: string;
  amount: number; // int64 Rupiah
  required_progress: number; // 0..100
  required_doc_types: Array<DocType | string>;
  progress: number; // 0..100
  active_payment_id: string;
}

export interface CreateProjectRequest {
  code: string;
  name: string;
  agency: string;
  location: string;
  fiscal_year: number;
  budget_ceiling: number; // int64 Rupiah
  contractor: Contractor;
  milestones: MilestoneInput[];
}

export interface ProjectResponse {
  project_id: string;
  code: string;
  name: string;
  agency: string;
  location: string;
  fiscal_year: number;
  budget_ceiling: number;
  committed: number;
  paid: number;
  remaining: number; // budget_ceiling - committed
  contractor: Contractor;
  milestones: Milestone[];
  frozen: boolean;
  freeze_reason: string;
  report_count: Partial<Record<ReportCategory, number>> & Record<string, number>;
  created_at_ms: number;
}

export type Project = ProjectResponse;
export type ProjectListResponse = PaginatedResponse<ProjectResponse>;

export interface UpdateMilestoneProgressRequest {
  progress: number; // 0..100
  note?: string;
  evidence_hashes?: string[];
}

export interface FreezeProjectRequest {
  reason: string;
}

export interface TxSubmitAcceptedResponse {
  tx_hash: string;
  status: "SUBMITTED";
}

export interface TxSubmitCommittedResponse {
  tx_hash: string;
  status: ReceiptStatus;
  block_height: number;
  reasons: RejectionCode[];
  event?: ReceiptEvent | string;
}

/** Generic shape for endpoints that write a transaction. */
export interface TxResult {
  tx_hash: string;
  status: "SUBMITTED" | "ACCEPTED" | "REJECTED" | string;
  block_height?: number;
  reasons?: string[] | null;
  event?: string;
}

export type ProjectCreateResponse = { project_id: string } & (
  | TxSubmitAcceptedResponse
  | TxSubmitCommittedResponse
);

export type MilestoneProgressResponse = {
  project_id: string;
  milestone_id: string;
} & (TxSubmitAcceptedResponse | TxSubmitCommittedResponse);

export type ProjectFreezeResponse = { project_id: string } & (
  | TxSubmitAcceptedResponse
  | TxSubmitCommittedResponse
);

// Matches items in GET /api/v1/public/projects/:id -> recent_reports
export interface PublicRecentReport {
  id: string;
  project_id: string;
  category: ReportCategory;
  description: string;
  photo_sha256: string | null;
  content_hash: string;
  tx_hash: string | null;
  created_at: string; // RFC3339
}

export interface PublicProjectSummaryResponse {
  project: ProjectResponse; // contractor.account_number always masked
  total_reports: number;
  recent_reports: PublicRecentReport[];
}

export type PublicSummary = PublicProjectSummaryResponse;

// ============================================================================
// 5. Documents
// ============================================================================

export interface DocumentRecord {
  sha256: string;
  project_id: string;
  milestone_id: string;
  doc_type: DocType | string;
  file_name: string;
  mime: string;
  size_bytes: number;
  tx_hash: string;
  block_height: number;
  registered_at_ms: number;
}

export type ProjectDocument = DocumentRecord;

export interface DocumentUploadBase {
  sha256: string;
  file_name: string;
  mime: string;
  size_bytes: number;
  project_id: string;
  milestone_id: string;
  doc_type: DocType | string;
  tx_hash: string;
}

export type DocumentUploadResponse = DocumentUploadBase &
  (
    | { status: "SUBMITTED" }
    | {
        status: ReceiptStatus;
        block_height: number;
        reasons: RejectionCode[];
      }
  );

export interface DocumentVerifyNotFoundResponse {
  sha256: string;
  registered: false;
}

export interface DocumentVerifyFoundResponse {
  sha256: string;
  registered: true;
  project_id: string;
  milestone_id: string;
  doc_type: DocType | string;
  tx_hash: string;
  block_height: number;
}

export type DocumentVerifyResponse =
  | DocumentVerifyNotFoundResponse
  | DocumentVerifyFoundResponse;

export interface VerifyDocumentResult {
  sha256: string;
  registered: boolean;
  project_id?: string;
  milestone_id?: string;
  doc_type?: string;
  tx_hash?: string;
  block_height?: number;
}

// ============================================================================
// 6. Disbursements & Payments
// ============================================================================

export interface DisbursementRequest {
  milestone_id: string;
  amount: number; // int64 Rupiah
  invoice_number: string;
  beneficiary: Beneficiary;
  document_hashes?: string[];
}

export interface DisbursementSubmittedResponse {
  payment_id: string;
  tx_hash: string;
  status: "SUBMITTED";
}

export interface DisbursementRejectedResponse {
  payment_id: string;
  tx_hash: string;
  status: "REJECTED";
  block_height: number;
  reasons: SmartContractRejectionCode[];
}

export interface DisbursementAuthorizedResponse {
  payment_id: string;
  tx_hash: string;
  status: "AUTHORIZED";
  receipt_status: ReceiptStatus;
  event: ReceiptEvent | string;
  block_height: number;
  reasons: string[];
}

export type DisbursementSubmitResponse =
  | DisbursementSubmittedResponse
  | DisbursementRejectedResponse
  | DisbursementAuthorizedResponse;

export interface DisbursementResult {
  payment_id: string;
  tx_hash: string;
  status: "SUBMITTED" | "REJECTED" | "AUTHORIZED";
  receipt_status?: string;
  event?: string;
  block_height?: number;
  reasons?: string[] | null;
}

export interface DisbursementSimulateResponse {
  would_accept: boolean;
  reasons: SmartContractRejectionCode[];
}

export type SimulateResult = DisbursementSimulateResponse;

export interface PaymentStatusChange {
  status: PaymentStatus | string;
  tx_hash: string;
  bank_reference?: string;
  bank_message?: string;
  attempt?: number;
  at_ms: number;
}

export type StatusChange = PaymentStatusChange;

export interface Payment {
  payment_id: string;
  project_id: string;
  milestone_id: string;
  invoice_number: string;
  amount: number;
  beneficiary: Beneficiary;
  status: PaymentStatus;
  bank_reference: string;
  bank_message?: string;
  authorized_height: number;
  history: PaymentStatusChange[];
  created_at_ms: number;
  updated_at_ms: number;
}

export interface PaymentPendingDetail {
  payment_id: string;
  tx_hash: string;
  status: "SUBMITTED";
}

export interface PaymentRejectedDetail {
  payment_id: string;
  tx_hash: string;
  status: "REJECTED";
  block_height: number;
  reasons: SmartContractRejectionCode[];
}

export type PaymentDetailResponse =
  | Payment
  | PaymentPendingDetail
  | PaymentRejectedDetail;

/** GET /payments/:id when the disbursement tx is still pending or was rejected. */
export interface PaymentPlaceholder {
  payment_id: string;
  tx_hash: string;
  status: "SUBMITTED" | "REJECTED";
  block_height?: number;
  reasons?: string[];
}

// ============================================================================
// 7. Citizen Reports
// ============================================================================

export interface CitizenReportCreateBase {
  report_id: string;
  project_id: string;
  category: ReportCategory | string;
  description: string;
  content_hash: string;
  photo_sha256?: string;
  tx_hash: string;
}

export type CitizenReportCreateResponse = CitizenReportCreateBase &
  (
    | { status: "SUBMITTED" }
    | {
        status: ReceiptStatus;
        block_height: number;
        reasons: SmartContractRejectionCode[];
      }
  );

// Matches PublicReport in GET /api/v1/projects/:id/reports
export interface PublicReport {
  report_id: string;
  project_id: string;
  category: ReportCategory;
  description: string;
  photo_sha256?: string;
  content_hash: string;
  tx_hash?: string;
  created_at: string; // RFC3339
}

export type ProjectReportsResponse = OffsetListResponse<PublicReport>;

export interface CitizenReport {
  report_id?: string;
  id?: string;
  project_id: string;
  category: ReportCategory | string;
  description: string;
  photo_sha256?: string | null;
  content_hash: string;
  tx_hash?: string | null;
  created_at: string;
}

// ============================================================================
// 8. Blockchain, Explorer & Audit
// ============================================================================

export interface Vote {
  validator_id: string;
  block_hash: string;
  signature: string; // base64 Ed25519
}

export interface Receipt {
  tx_hash: string;
  status: ReceiptStatus;
  codes: string[];
  event?: ReceiptEvent | string;
}

export interface Transaction<TPayload = Record<string, unknown>> {
  hash: string;
  chain_id: string;
  type: TxType | string;
  signer: string;
  actor: string;
  actor_role: ActorRole | string;
  nonce: string;
  timestamp_ms: number;
  payload: TPayload;
  signature: string; // base64 Ed25519
}

export interface Block {
  chain_id: string;
  height: number;
  prev_hash: string;
  timestamp_ms: number;
  tx_root: string;
  receipt_root: string;
  proposer: string;
  hash: string;
  transactions: Transaction[];
  receipts: Receipt[];
  signatures: Vote[];
}

export interface TxLocation {
  block_height: number;
  tx_index: number;
  tx: Transaction;
  receipt: Receipt;
}

export type BlockListResponse = PaginatedResponse<Block>;

export interface TxStatusResponse {
  status: "PENDING" | "COMMITTED";
  block_height?: number;
  tx: Transaction;
  receipt?: Receipt;
}

export type TxStatus = TxStatusResponse;

export interface ExplorerVerifyResponse {
  node: string;
  valid: boolean;
  height: number;
  first_invalid_height: number | null;
  error?: string;
}

export type VerifyChainResult = ExplorerVerifyResponse;

export interface NodeStatus {
  node_id: string;
  online: boolean;
  height: number;
  head_hash: string;
  leader: boolean;
  fork_detected: boolean;
}

export interface ValidatorInfo {
  id: string;
  public_key: string; // base64 Ed25519
  url?: string;
  organization?: string;
}

export interface ValidatorsResponse {
  quorum: number;
  validators: ValidatorInfo[];
  applications: ValidatorInfo[];
  votes: Record<string, string[]>; // key format: "ACTION:candidate_id"
  slot_leader: string;
}

// ============================================================================
// 9. On-Chain Transaction Payloads
// ============================================================================

export interface GenesisCoinbasePayload {
  coinbase: string;
}

export interface ProjectCreatedPayload {
  project_id: string;
  code: string;
  name: string;
  agency: string;
  location: string;
  fiscal_year: number;
  budget_ceiling: number;
  contractor: Contractor;
  milestones: Array<{
    milestone_id: string;
    seq: number;
    name: string;
    amount: number;
    required_progress: number;
    required_doc_types: DocType[];
  }>;
}

export interface MilestoneProgressUpdatedPayload {
  project_id: string;
  milestone_id: string;
  progress: number;
  note: string;
  evidence_hashes: string[];
}

export interface DocumentRegisteredPayload {
  project_id: string;
  milestone_id: string;
  doc_type: DocType;
  sha256: string;
  file_name: string;
  mime: string;
  size_bytes: number;
}

export interface DisbursementRequestedPayload {
  project_id: string;
  milestone_id: string;
  amount: number;
  invoice_number: string;
  beneficiary: Beneficiary;
  document_hashes: string[];
}

export interface PaymentStatusRecordedPayload {
  payment_id: string;
  status: PaymentStatus;
  bank_reference: string;
  bank_message: string;
  attempt: number;
}

export interface ProjectFreezePayload {
  project_id: string;
  reason: string;
}

export interface CitizenReportFiledPayload {
  report_id: string;
  project_id: string;
  category: ReportCategory;
  content_hash: string;
  photo_hash: string;
}

export interface ValidatorJoinPayload {
  validator_id: string;
  public_key: string;
  url: string;
  organization: string;
}

export interface ValidatorVotePayload {
  candidate_id: string;
  action: ValidatorVoteAction;
}

export type OnChainTxPayload =
  | GenesisCoinbasePayload
  | ProjectCreatedPayload
  | MilestoneProgressUpdatedPayload
  | DocumentRegisteredPayload
  | DisbursementRequestedPayload
  | PaymentStatusRecordedPayload
  | ProjectFreezePayload
  | CitizenReportFiledPayload
  | ValidatorJoinPayload
  | ValidatorVotePayload;
