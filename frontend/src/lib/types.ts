// Types mirror the JSON returned by the Go API gateway (blockchain/internal/**).

export type Role = "ADMIN" | "AUDITOR";

export interface ApiErrorBody {
  code: string;
  message: string;
  details?: unknown;
}

export interface Envelope<T> {
  data: T | null;
  error: ApiErrorBody | null;
}

export interface LoginResponse {
  token: string;
  role: Role;
  expires_at: string;
}

export interface Contractor {
  name: string;
  bank_code: string;
  account_number: string;
  account_name: string;
}

export interface Beneficiary {
  bank_code: string;
  account_number: string;
  account_name: string;
}

export interface Milestone {
  milestone_id: string;
  seq: number;
  name: string;
  amount: number;
  required_progress: number;
  required_doc_types: string[];
  progress: number;
  active_payment_id: string;
}

export interface Project {
  project_id: string;
  code: string;
  name: string;
  agency: string;
  location: string;
  fiscal_year: number;
  budget_ceiling: number;
  committed: number;
  paid: number;
  remaining: number;
  contractor: Contractor;
  milestones: Milestone[];
  frozen: boolean;
  freeze_reason: string;
  report_count: Record<string, number>;
  created_at_ms: number;
}

export interface Paged<T> {
  items: T[];
  total?: number;
  limit: number;
  offset: number;
}

export interface ProjectDocument {
  sha256: string;
  project_id: string;
  milestone_id: string;
  doc_type: string;
  file_name: string;
  mime: string;
  size_bytes: number;
  tx_hash: string;
  block_height: number;
  registered_at_ms: number;
}

export type PaymentStatus = "AUTHORIZED" | "PENDING" | "UNKNOWN" | "PAID" | "FAILED";

export interface StatusChange {
  status: string;
  tx_hash: string;
  bank_reference?: string;
  bank_message?: string;
  attempt?: number;
  at_ms: number;
}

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
  history: StatusChange[];
  created_at_ms: number;
  updated_at_ms: number;
}

/** GET /payments/:id when the disbursement tx is still pending or was rejected. */
export interface PaymentPlaceholder {
  payment_id: string;
  tx_hash: string;
  status: "SUBMITTED" | "REJECTED";
  block_height?: number;
  reasons?: string[];
}

export interface CitizenReport {
  report_id?: string;
  id?: string;
  project_id: string;
  category: string;
  description: string;
  photo_sha256?: string | null;
  content_hash: string;
  tx_hash?: string | null;
  created_at: string;
}

export interface PublicSummary {
  project: Project;
  total_reports: number;
  recent_reports: CitizenReport[];
}

/** Result of every endpoint that writes a transaction. */
export interface TxResult {
  tx_hash: string;
  status: "SUBMITTED" | "ACCEPTED" | "REJECTED" | string;
  block_height?: number;
  reasons?: string[] | null;
  event?: string;
  [key: string]: unknown;
}

export interface DisbursementResult {
  payment_id: string;
  tx_hash: string;
  status: "SUBMITTED" | "REJECTED" | "AUTHORIZED";
  receipt_status?: string;
  event?: string;
  block_height?: number;
  reasons?: string[] | null;
}

export interface SimulateResult {
  would_accept: boolean;
  reasons: string[];
}

export interface VerifyDocumentResult {
  sha256: string;
  registered: boolean;
  project_id?: string;
  milestone_id?: string;
  doc_type?: string;
  tx_hash?: string;
  block_height?: number;
}

export interface Transaction {
  hash: string;
  chain_id: string;
  type: string;
  signer: string;
  actor: string;
  actor_role: string;
  nonce: string;
  timestamp_ms: number;
  payload: Record<string, unknown>;
  signature: string;
}

export interface Receipt {
  tx_hash: string;
  status: "ACCEPTED" | "REJECTED";
  codes: string[];
  event?: string;
}

export interface Vote {
  validator_id: string;
  block_hash: string;
  signature: string;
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

export interface TxStatus {
  status: "PENDING" | "COMMITTED";
  block_height?: number;
  tx: Transaction;
  receipt?: Receipt;
}

export interface TxLocation {
  block_height: number;
  tx_index: number;
  tx: Transaction;
  receipt: Receipt;
}

export interface NodeStatus {
  node_id: string;
  online: boolean;
  height: number;
  head_hash: string;
  leader: boolean;
  fork_detected: boolean;
}

export interface VerifyChainResult {
  node: string;
  valid: boolean;
  height: number;
  first_invalid_height: number | null;
  error?: string;
}

export interface ValidatorInfo {
  id: string;
  public_key: string;
  url?: string;
  organization?: string;
}

export interface ValidatorsResponse {
  quorum: number;
  validators: ValidatorInfo[];
  applications: ValidatorInfo[];
  votes: Record<string, string[]>;
  slot_leader: string;
}
