"use client";

import { useMemo, useState } from "react";
import Link from "next/link";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import {
  faArrowUpRightFromSquare,
  faBan,
  faChartLine,
  faCircleCheck,
  faCircleExclamation,
  faCircleXmark,
  faCloudArrowUp,
  faDownload,
  faFlask,
  faHandHoldingDollar,
  faLockOpen,
  faPaperPlane,
  faQrcode,
  faSnowflake,
  faTriangleExclamation,
} from "@fortawesome/free-solid-svg-icons";
import {
  ApiError,
  disbursementsApi,
  documentsApi,
  newIdempotencyKey,
  projectsApi,
} from "@/lib/api";
import { useHashedFile } from "@/hooks/useApi";
import type {
  DisbursementResult,
  Milestone,
  Project,
  ProjectDocument,
  SimulateResult,
  TxResult,
} from "@/lib/types";
import {
  ALLOWED_DOCUMENT_MIMES,
  DISBURSEMENT_RULES,
  DOC_TYPES,
  DOC_TYPE_LABEL,
  MAX_UPLOAD_BYTES,
  MAX_UPLOAD_MB,
  describeCode,
} from "@/lib/constants";
import { cn, formatBytes, formatRupiah, shortHash } from "@/lib/format";
import { useToast } from "@/components/providers/ToastProvider";
import { Modal } from "@/components/ui/Modal";
import { MoneyInput } from "@/components/ui/MoneyInput";
import { FileDrop } from "@/components/ui/FileDrop";
import { Button, Field, Input, Select, Textarea } from "@/components/ui/primitives";
import { Alert, Hash, ReasonList } from "@/components/ui/feedback";

function errText(err: unknown): string {
  if (err instanceof ApiError) return `${describeCode(err.code)}${err.message && err.message !== err.code ? ` (${err.message})` : ""}`;
  return String(err);
}

/** Shared outcome banner for tx-writing endpoints. */
function TxOutcome({ result }: { result: TxResult }) {
  if (result.status === "REJECTED") {
    return (
      <Alert tone="danger" icon={faBan} title="Ditolak smart contract">
        <p className="mb-2">Transaksi tetap tercatat on-chain sebagai jejak audit.</p>
        <ReasonList codes={result.reasons ?? []} />
      </Alert>
    );
  }
  if (result.status === "SUBMITTED") {
    return (
      <Alert tone="info" icon={faPaperPlane} title="Transaksi dikirim ke mempool">
        Belum masuk block dalam batas waktu tunggu. Tx <Hash value={result.tx_hash} href={`/explorer/tx/${result.tx_hash}`} />
      </Alert>
    );
  }
  return (
    <Alert tone="success" icon={faCircleCheck} title={`Tercatat di block #${result.block_height}`}>
      Tx <Hash value={result.tx_hash} href={`/explorer/tx/${result.tx_hash}`} />
    </Alert>
  );
}

/* ------------------------------ Progress update ----------------------------- */

interface ModalBaseProps {
  open: boolean;
  onClose: () => void;
  project: Project;
  documents: ProjectDocument[];
  onDone: () => void;
}

/* Each modal mounts its body only while open, so form state starts fresh on every open
   (initialised from props) and background data refreshes never reset what the user typed. */

export function ProgressModal(props: ModalBaseProps & { milestone: Milestone | null }) {
  if (!props.open || !props.milestone) return null;
  return <ProgressModalBody {...props} milestone={props.milestone} />;
}

function ProgressModalBody({
  open,
  onClose,
  project,
  milestone,
  documents,
  onDone,
}: ModalBaseProps & { milestone: Milestone }) {
  const { toast } = useToast();
  const [progress, setProgress] = useState(milestone.progress);
  const [note, setNote] = useState("");
  const [evidence, setEvidence] = useState<string[]>([]);
  const [loading, setLoading] = useState(false);
  const [result, setResult] = useState<TxResult | null>(null);
  const [error, setError] = useState<string | null>(null);

  const msDocs = documents.filter((d) => d.milestone_id === milestone.milestone_id);

  const submit = async () => {
    setLoading(true);
    setError(null);
    setResult(null);
    try {
      const r = await projectsApi.updateMilestoneProgress(
        project.project_id,
        milestone.milestone_id,
        { progress, note, evidence_hashes: evidence },
        { wait: true },
      );
      setResult(r);
      if (r.status !== "REJECTED") {
        toast("success", "Progres diperbarui", `${milestone.name}: ${progress}%`);
        onDone();
      }
    } catch (e) {
      setError(errText(e));
    } finally {
      setLoading(false);
    }
  };

  return (
    <Modal
      open={open}
      onClose={onClose}
      icon={faChartLine}
      title="Perbarui progres fisik"
      subtitle={`${milestone.milestone_id} · ${milestone.name}`}
      footer={
        <>
          <Button variant="secondary" onClick={onClose}>
            Tutup
          </Button>
          <Button icon={faPaperPlane} loading={loading} onClick={submit} disabled={progress < milestone.progress}>
            Simpan ke blockchain
          </Button>
        </>
      }
    >
      <div className="space-y-5">
        <div>
          <div className="mb-2 flex items-end justify-between">
            <span className="text-sm font-medium text-slate-700">Progres</span>
            <span className="text-3xl font-bold text-slate-900 tabular-nums">{progress}%</span>
          </div>
          <input
            type="range"
            min={0}
            max={100}
            value={progress}
            onChange={(e) => setProgress(Number(e.target.value))}
            className="w-full accent-emerald-600"
          />
          <div className="mt-1 flex justify-between text-xs text-slate-500">
            <span>Saat ini {milestone.progress}%</span>
            <span>Syarat pencairan {milestone.required_progress}%</span>
          </div>
          {progress < milestone.progress && (
            <p className="mt-2 text-xs font-medium text-rose-600">
              Progres tidak boleh turun (ERR_PROGRESS_REGRESSION).
            </p>
          )}
        </div>
        <Field label="Catatan lapangan">
          <Textarea value={note} onChange={(e) => setNote(e.target.value)} placeholder="Pondasi selesai 30%…" />
        </Field>
        {msDocs.length > 0 && (
          <Field label="Bukti pendukung (opsional)" hint="Hash dokumen yang sudah terdaftar di termin ini.">
            <div className="space-y-1.5">
              {msDocs.map((d) => (
                <label key={d.sha256} className="flex cursor-pointer items-center gap-3 rounded-lg p-2 ring-1 ring-slate-200 hover:bg-slate-50">
                  <input
                    type="checkbox"
                    className="h-4 w-4 accent-emerald-600"
                    checked={evidence.includes(d.sha256)}
                    onChange={(e) =>
                      setEvidence((ev) => (e.target.checked ? [...ev, d.sha256] : ev.filter((x) => x !== d.sha256)))
                    }
                  />
                  <span className="min-w-0 flex-1 truncate text-sm text-slate-700">{d.file_name}</span>
                  <span className="text-xs text-slate-500">{DOC_TYPE_LABEL[d.doc_type] ?? d.doc_type}</span>
                </label>
              ))}
            </div>
          </Field>
        )}
        {result && <TxOutcome result={result} />}
        {error && (
          <Alert tone="danger" icon={faCircleExclamation}>
            {error}
          </Alert>
        )}
      </div>
    </Modal>
  );
}

/* ------------------------------ Document upload ----------------------------- */

/** First required doc type of the milestone that has not been uploaded yet. */
function nextMissingDocType(milestone: Milestone | undefined, documents: ProjectDocument[]): string {
  const have = new Set(documents.filter((d) => d.milestone_id === milestone?.milestone_id).map((d) => d.doc_type));
  return milestone?.required_doc_types.find((t) => !have.has(t)) ?? "INVOICE";
}

export function UploadDocumentModal(props: ModalBaseProps & { milestone: Milestone | null }) {
  if (!props.open) return null;
  return <UploadDocumentModalBody {...props} />;
}

function UploadDocumentModalBody({
  open,
  onClose,
  project,
  milestone,
  documents,
  onDone,
}: ModalBaseProps & { milestone: Milestone | null }) {
  const { toast } = useToast();
  const initial = milestone ?? project.milestones[0];
  const [milestoneId, setMilestoneId] = useState(initial?.milestone_id ?? "");
  const [docType, setDocType] = useState(() => nextMissingDocType(initial, documents));
  const { file, hash, setFile } = useHashedFile();
  const [loading, setLoading] = useState(false);
  const [result, setResult] = useState<TxResult | null>(null);
  const [error, setError] = useState<string | null>(null);

  const selected = project.milestones.find((m) => m.milestone_id === milestoneId);
  const haveTypes = new Set(documents.filter((d) => d.milestone_id === milestoneId).map((d) => d.doc_type));
  const duplicate = hash ? documents.find((d) => d.sha256 === hash) : undefined;

  const handleFileChange = (nextFile: File | null) => {
    setResult(null);
    if (!nextFile) {
      setError(null);
      setFile(null);
      return;
    }
    if (nextFile.size === 0) {
      setError("File kosong tidak dapat diunggah.");
      setFile(null);
      return;
    }
    if (nextFile.size > MAX_UPLOAD_BYTES) {
      setError(`Ukuran file melebihi batas maksimal ${MAX_UPLOAD_MB} MB.`);
      setFile(null);
      return;
    }
    if (nextFile.type && !(ALLOWED_DOCUMENT_MIMES as readonly string[]).includes(nextFile.type)) {
      setError("Format file tidak didukung (hanya PDF, JPEG, PNG).");
      setFile(null);
      return;
    }
    setError(null);
    setFile(nextFile);
  };

  const submit = async () => {
    if (!file) return;
    if (file.size === 0) {
      setError("File kosong tidak dapat diunggah.");
      return;
    }
    if (file.size > MAX_UPLOAD_BYTES) {
      setError(`Ukuran file melebihi batas maksimal ${MAX_UPLOAD_MB} MB.`);
      return;
    }
    if (file.type && !(ALLOWED_DOCUMENT_MIMES as readonly string[]).includes(file.type)) {
      setError("Format file tidak didukung (hanya PDF, JPEG, PNG).");
      return;
    }
    setLoading(true);
    setError(null);
    setResult(null);
    try {
      const r = await documentsApi.upload(
        project.project_id,
        { milestone_id: milestoneId, doc_type: docType, file },
        { wait: true },
      );
      setResult(r);
      if (r.status !== "REJECTED") {
        toast("success", "Dokumen terdaftar", `${DOC_TYPE_LABEL[docType]} · ${shortHash(r.tx_hash)}`);
        onDone();
        setFile(null);
      }
    } catch (e) {
      setError(errText(e));
    } finally {
      setLoading(false);
    }
  };

  return (
    <Modal
      open={open}
      onClose={onClose}
      icon={faCloudArrowUp}
      title="Unggah dokumen persyaratan"
      subtitle="File disimpan off-chain, hash SHA-256 dicatat on-chain (DOCUMENT_REGISTERED)."
      footer={
        <>
          <Button variant="secondary" onClick={onClose}>
            Tutup
          </Button>
          <Button icon={faCloudArrowUp} loading={loading} onClick={submit} disabled={!file || !milestoneId}>
            Unggah & daftarkan
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        <div className="grid gap-4 sm:grid-cols-2">
          <Field label="Termin">
            <Select value={milestoneId} onChange={(e) => setMilestoneId(e.target.value)}>
              {project.milestones.map((m) => (
                <option key={m.milestone_id} value={m.milestone_id}>
                  {m.milestone_id} · {m.name}
                </option>
              ))}
            </Select>
          </Field>
          <Field label="Jenis dokumen">
            <Select value={docType} onChange={(e) => setDocType(e.target.value)}>
              {DOC_TYPES.map((t) => (
                <option key={t} value={t}>
                  {DOC_TYPE_LABEL[t]}
                  {selected?.required_doc_types.includes(t) ? (haveTypes.has(t) ? " ✓" : " (wajib)") : ""}
                </option>
              ))}
            </Select>
          </Field>
        </div>
        {selected && (
          <div className="flex flex-wrap gap-1.5">
            {selected.required_doc_types.map((t) => (
              <span
                key={t}
                className={cn(
                  "inline-flex items-center gap-1.5 rounded-full px-2.5 py-1 text-xs font-medium",
                  haveTypes.has(t) ? "bg-emerald-50 text-emerald-700" : "bg-amber-50 text-amber-800",
                )}
              >
                <FontAwesomeIcon icon={haveTypes.has(t) ? faCircleCheck : faTriangleExclamation} className="h-3 w-3" />
                {DOC_TYPE_LABEL[t]}
              </span>
            ))}
          </div>
        )}
        <FileDrop file={file} onChange={handleFileChange} />
        {file && (
          <div className="rounded-lg bg-slate-50 p-3 text-xs">
            <p className="font-medium text-slate-600">SHA-256 (dihitung di browser)</p>
            <p className="mt-1 font-mono break-all text-slate-800">{hash ?? "menghitung…"}</p>
            {duplicate && (
              <p className="mt-2 font-medium text-amber-700">
                File identik sudah terdaftar ({DOC_TYPE_LABEL[duplicate.doc_type]}, {duplicate.milestone_id}). Smart contract akan menolaknya.
              </p>
            )}
          </div>
        )}
        {result && <TxOutcome result={result} />}
        {error && (
          <Alert tone="danger" icon={faCircleExclamation}>
            {error}
          </Alert>
        )}
      </div>
    </Modal>
  );
}

/* -------------------------------- Disbursement ------------------------------ */

export function DisbursementModal(props: ModalBaseProps & { milestone: Milestone | null }) {
  if (!props.open) return null;
  return <DisbursementModalBody {...props} />;
}

const invoiceFor = (project: Project, ms: Milestone | undefined) =>
  `INV/${project.fiscal_year}/${project.code}/${ms?.milestone_id ?? ""}`;
const docsOf = (documents: ProjectDocument[], milestoneId: string | undefined) =>
  documents.filter((d) => d.milestone_id === milestoneId).map((d) => d.sha256);

function DisbursementModalBody({
  open,
  onClose,
  project,
  milestone,
  documents,
  onDone,
}: ModalBaseProps & { milestone: Milestone | null }) {
  const { toast } = useToast();
  const initial = milestone ?? project.milestones.find((m) => !m.active_payment_id) ?? project.milestones[0];
  const [milestoneId, setMilestoneId] = useState(initial?.milestone_id ?? "");
  const [amount, setAmount] = useState<number | "">(initial?.amount ?? "");
  const [invoice, setInvoice] = useState(() => invoiceFor(project, initial));
  const [beneficiary, setBeneficiary] = useState({
    bank_code: project.contractor.bank_code,
    account_number: project.contractor.account_number,
    account_name: project.contractor.account_name,
  });
  // Preselect every document registered for the milestone.
  const [hashes, setHashes] = useState<string[]>(() => docsOf(documents, initial?.milestone_id));
  // One key per submission intent: identical retries keep the same key, edited payloads rotate it.
  const [idemKey, setIdemKey] = useState(newIdempotencyKey);
  const [submittedPayload, setSubmittedPayload] = useState<string | null>(null);
  const [simulating, setSimulating] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [sim, setSim] = useState<SimulateResult | null>(null);
  const [result, setResult] = useState<DisbursementResult | null>(null);
  const [error, setError] = useState<string | null>(null);

  const msDocs = useMemo(() => documents.filter((d) => d.milestone_id === milestoneId), [documents, milestoneId]);

  const changeMilestone = (id: string) => {
    setMilestoneId(id);
    const ms = project.milestones.find((m) => m.milestone_id === id);
    if (ms) {
      setAmount(ms.amount);
      setInvoice(invoiceFor(project, ms));
    }
    setHashes(docsOf(documents, id));
    setSim(null);
  };

  const body = () => ({
    milestone_id: milestoneId,
    amount: Number(amount || 0),
    invoice_number: invoice.trim(),
    beneficiary: {
      bank_code: beneficiary.bank_code.trim(),
      account_number: beneficiary.account_number.trim(),
      account_name: beneficiary.account_name.trim(),
    },
    document_hashes: hashes,
  });

  const simulate = async () => {
    setSimulating(true);
    setError(null);
    try {
      const r = await disbursementsApi.simulate(project.project_id, body());
      setSim(r);
    } catch (e) {
      setError(errText(e));
    } finally {
      setSimulating(false);
    }
  };

  const submit = async () => {
    const payload = body();
    const serialized = JSON.stringify(payload);
    let activeKey = idemKey;
    if (submittedPayload !== null && submittedPayload !== serialized) {
      activeKey = newIdempotencyKey();
      setIdemKey(activeKey);
    }
    setSubmittedPayload(serialized);

    setSubmitting(true);
    setError(null);
    try {
      const r = await disbursementsApi.create(project.project_id, payload, activeKey, { wait: true });
      setResult(r);
      if (r.status === "AUTHORIZED") toast("success", "Pencairan diotorisasi", "Worker akan mengirim transfer ke bank.");
      else if (r.status === "REJECTED") toast("error", "Pengajuan ditolak smart contract", "Penolakan tercatat on-chain.");
      else toast("info", "Pengajuan dikirim", "Menunggu block berikutnya…");
      onDone();
    } catch (e) {
      setError(errText(e));
    } finally {
      setSubmitting(false);
    }
  };

  const violated = new Set(sim?.reasons ?? result?.reasons ?? []);
  const showChecklist = Boolean(sim) || result?.status === "REJECTED";

  return (
    <Modal
      open={open}
      onClose={onClose}
      size="xl"
      icon={faHandHoldingDollar}
      title="Ajukan pencairan termin"
      subtitle="Divalidasi 14 aturan smart contract oleh setiap validator sebelum diotorisasi."
      footer={
        result ? (
          <>
            <Button variant="secondary" onClick={onClose}>
              Tutup
            </Button>
            {result.status !== "REJECTED" && (
              <Link
                href={`/payments/${result.payment_id}`}
                className="inline-flex h-10 items-center gap-2 rounded-lg bg-emerald-600 px-4 text-sm font-semibold text-white hover:bg-emerald-700"
              >
                Pantau pembayaran
                <FontAwesomeIcon icon={faArrowUpRightFromSquare} className="h-3 w-3" />
              </Link>
            )}
          </>
        ) : (
          <>
            <Button variant="secondary" onClick={onClose}>
              Batal
            </Button>
            <Button variant="secondary" icon={faFlask} loading={simulating} onClick={simulate}>
              Simulasi (dry-run)
            </Button>
            <Button icon={faPaperPlane} loading={submitting} onClick={submit}>
              Ajukan pencairan
            </Button>
          </>
        )
      }
    >
      <div className="grid gap-6 lg:grid-cols-[1.2fr_1fr]">
        <div className="space-y-4">
          {project.frozen && (
            <Alert tone="warning" icon={faSnowflake} title="Proyek sedang dibekukan">
              Pengajuan akan ditolak (R02) sampai auditor membuka pembekuan.
            </Alert>
          )}
          <div className="grid gap-4 sm:grid-cols-2">
            <Field label="Termin">
              <Select value={milestoneId} onChange={(e) => changeMilestone(e.target.value)} disabled={Boolean(result)}>
                {project.milestones.map((m) => (
                  <option key={m.milestone_id} value={m.milestone_id}>
                    {m.milestone_id} · {m.name}
                  </option>
                ))}
              </Select>
            </Field>
            <Field label="Nominal">
              <MoneyInput value={amount} onChange={(v) => { setAmount(v); setSim(null); }} disabled={Boolean(result)} />
            </Field>
          </div>
          <Field label="Nomor invoice" hint="Unik per proyek (R06).">
            <Input value={invoice} onChange={(e) => { setInvoice(e.target.value); setSim(null); }} disabled={Boolean(result)} className="font-mono" />
          </Field>
          <fieldset className="rounded-xl border border-slate-200 p-4">
            <legend className="px-1 text-sm font-medium text-slate-700">Rekening penerima (harus sama dengan kontraktor, R05)</legend>
            <div className="grid gap-3 sm:grid-cols-3">
              <Input
                aria-label="Kode bank"
                value={beneficiary.bank_code}
                onChange={(e) => { setBeneficiary({ ...beneficiary, bank_code: e.target.value }); setSim(null); }}
                disabled={Boolean(result)}
                placeholder="Kode bank"
              />
              <Input
                aria-label="Nomor rekening"
                value={beneficiary.account_number}
                onChange={(e) => { setBeneficiary({ ...beneficiary, account_number: e.target.value }); setSim(null); }}
                disabled={Boolean(result)}
                placeholder="No. rekening"
                className="font-mono"
              />
              <Input
                aria-label="Nama rekening"
                value={beneficiary.account_name}
                onChange={(e) => { setBeneficiary({ ...beneficiary, account_name: e.target.value }); setSim(null); }}
                disabled={Boolean(result)}
                placeholder="Atas nama"
              />
            </div>
          </fieldset>
          <Field label={`Dokumen pendukung (${hashes.length} dipilih)`} hint="Harus mencakup semua jenis dokumen wajib termin (R11–R12).">
            {msDocs.length === 0 ? (
              <p className="rounded-lg bg-amber-50 p-3 text-sm text-amber-800">Belum ada dokumen untuk termin ini.</p>
            ) : (
              <div className="space-y-1.5">
                {msDocs.map((d) => (
                  <label key={d.sha256} className="flex cursor-pointer items-center gap-3 rounded-lg p-2 ring-1 ring-slate-200 hover:bg-slate-50">
                    <input
                      type="checkbox"
                      className="h-4 w-4 accent-emerald-600"
                      disabled={Boolean(result)}
                      checked={hashes.includes(d.sha256)}
                      onChange={(e) => {
                        setHashes((hs) => (e.target.checked ? [...hs, d.sha256] : hs.filter((x) => x !== d.sha256)));
                        setSim(null);
                      }}
                    />
                    <span className="min-w-0 flex-1">
                      <span className="block truncate text-sm text-slate-800">{d.file_name}</span>
                      <span className="font-mono text-[11px] text-slate-500">{shortHash(d.sha256, 10, 6)} · {formatBytes(d.size_bytes)}</span>
                    </span>
                    <span className="rounded bg-slate-100 px-1.5 py-0.5 text-[11px] font-medium text-slate-600">
                      {DOC_TYPE_LABEL[d.doc_type] ?? d.doc_type}
                    </span>
                  </label>
                ))}
              </div>
            )}
          </Field>
          <p className="text-xs text-slate-500">
            Idempotency-Key: <span className="font-mono">{idemKey}</span>. Mengirim ulang dengan key yang sama tidak membuat
            transaksi ganda.
          </p>
        </div>

        <div className="space-y-4">
          {result && (
            result.status === "AUTHORIZED" ? (
              <Alert tone="success" icon={faCircleCheck} title={`Diotorisasi di block #${result.block_height}`}>
                <p>Event <span className="font-mono font-semibold">PAYMENT_AUTHORIZED</span>. Payment ID:</p>
                <Hash value={result.payment_id} href={`/payments/${result.payment_id}`} />
              </Alert>
            ) : result.status === "REJECTED" ? (
              <Alert tone="danger" icon={faBan} title="Ditolak smart contract">
                Tercatat di block #{result.block_height} sebagai jejak audit. Tidak ada panggilan ke bank.
              </Alert>
            ) : (
              <Alert tone="info" icon={faPaperPlane} title="Menunggu block">
                <Hash value={result.payment_id} href={`/payments/${result.payment_id}`} />
              </Alert>
            )
          )}

          {sim && !result && (
            <Alert
              tone={sim.would_accept ? "success" : "danger"}
              icon={sim.would_accept ? faCircleCheck : faCircleXmark}
              title={sim.would_accept ? "Simulasi: akan DITERIMA" : `Simulasi: akan DITOLAK (${sim.reasons.length} pelanggaran)`}
            >
              Dry-run tidak menulis apa pun ke blockchain.
            </Alert>
          )}

          <div className="rounded-xl border border-slate-200">
            <p className="border-b border-slate-100 px-4 py-2.5 text-xs font-semibold tracking-wide text-slate-500 uppercase">
              Aturan smart contract
            </p>
            <ul className="divide-y divide-slate-50">
              {DISBURSEMENT_RULES.map((r) => {
                const bad = violated.has(r.code);
                const state = !showChecklist ? "idle" : bad ? "bad" : "ok";
                return (
                  <li key={r.rule} className={cn("flex items-center gap-3 px-4 py-2 text-sm", bad && "bg-rose-50/70")}>
                    <span
                      className={cn(
                        "flex h-5 w-5 shrink-0 items-center justify-center rounded-full",
                        state === "ok" && "bg-emerald-100 text-emerald-600",
                        state === "bad" && "bg-rose-100 text-rose-600",
                        state === "idle" && "bg-slate-100 text-slate-400",
                      )}
                    >
                      <FontAwesomeIcon
                        icon={state === "bad" ? faCircleXmark : faCircleCheck}
                        className="h-3 w-3"
                      />
                    </span>
                    <span className="w-8 font-mono text-xs font-semibold text-slate-500">{r.rule}</span>
                    <span className={cn("flex-1", bad ? "font-medium text-rose-800" : "text-slate-700")}>{r.title}</span>
                  </li>
                );
              })}
            </ul>
          </div>
          {showChecklist && violated.size > 0 && <ReasonList codes={[...violated]} />}
          {error && (
            <Alert tone="danger" icon={faCircleExclamation}>
              {error}
            </Alert>
          )}
          <p className="text-xs text-slate-500">
            Total komitmen setelah pengajuan:{" "}
            <span className="font-semibold text-slate-700">
              {formatRupiah(project.committed + Number(amount || 0))}
            </span>{" "}
            dari pagu {formatRupiah(project.budget_ceiling)}
          </p>
        </div>
      </div>
    </Modal>
  );
}

/* ------------------------------ Freeze / unfreeze --------------------------- */

export function FreezeModal(props: Omit<ModalBaseProps, "documents">) {
  if (!props.open) return null;
  return <FreezeModalBody {...props} />;
}

function FreezeModalBody({ open, onClose, project, onDone }: Omit<ModalBaseProps, "documents">) {
  const { toast } = useToast();
  const [reason, setReason] = useState("");
  const [loading, setLoading] = useState(false);
  const [result, setResult] = useState<TxResult | null>(null);
  const [error, setError] = useState<string | null>(null);
  // Captured on open so the dialog does not flip if the project refreshes meanwhile.
  const [freezing] = useState(!project.frozen);

  const submit = async () => {
    setLoading(true);
    setError(null);
    try {
      const payload = { reason: reason.trim() };
      const r = freezing
        ? await projectsApi.freeze(project.project_id, payload, { wait: true })
        : await projectsApi.unfreeze(project.project_id, payload, { wait: true });
      setResult(r);
      if (r.status !== "REJECTED") {
        toast("success", freezing ? "Proyek dibekukan" : "Pembekuan dibuka");
        onDone();
        onClose();
      }
    } catch (e) {
      setError(errText(e));
    } finally {
      setLoading(false);
    }
  };

  return (
    <Modal
      open={open}
      onClose={onClose}
      size="sm"
      icon={freezing ? faSnowflake : faLockOpen}
      title={freezing ? "Bekukan proyek" : "Buka pembekuan proyek"}
      subtitle={project.name}
      footer={
        <>
          <Button variant="secondary" onClick={onClose}>
            Batal
          </Button>
          <Button
            variant={freezing ? "danger" : "primary"}
            icon={freezing ? faSnowflake : faLockOpen}
            loading={loading}
            disabled={!reason.trim()}
            onClick={submit}
          >
            {freezing ? "Bekukan" : "Buka pembekuan"}
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        <p className="text-sm text-slate-600">
          {freezing
            ? "Selama dibekukan, semua pengajuan pencairan ditolak (R02) dan worker menahan transfer yang belum dikirim."
            : "Setelah dibuka, pengajuan pencairan dapat diproses kembali."}
        </p>
        <Field label="Alasan" required hint="Dicatat permanen di blockchain.">
          <Textarea
            value={reason}
            onChange={(e) => setReason(e.target.value)}
            placeholder={freezing ? "Investigasi audit lapangan…" : "Hasil audit selesai, tidak ditemukan pelanggaran"}
          />
        </Field>
        {result && <TxOutcome result={result} />}
        {error && (
          <Alert tone="danger" icon={faCircleExclamation}>
            {error}
          </Alert>
        )}
      </div>
    </Modal>
  );
}

/* ------------------------------------ QR ----------------------------------- */

export function QrModal({ open, onClose, project }: { open: boolean; onClose: () => void; project: Project }) {
  if (!open) return null;
  // Only rendered after a click, so window is available.
  const publicUrl = `${window.location.origin}/p/${project.project_id}`;
  const qrSrc = projectsApi.qrUrl(project.project_id);

  return (
    <Modal open={open} onClose={onClose} size="sm" icon={faQrcode} title="QR code proyek" subtitle="Tempel di papan proyek agar warga bisa memantau.">
      <div className="flex flex-col items-center text-center">
        <div className="rounded-2xl border border-slate-200 bg-white p-4 shadow-sm">
          {/* eslint-disable-next-line @next/next/no-img-element */}
          <img src={qrSrc} alt={`QR ${project.code}`} width={224} height={224} className="h-56 w-56" />
        </div>
        <p className="mt-4 font-semibold text-slate-900">{project.name}</p>
        <p className="font-mono text-xs text-slate-500">{project.code}</p>
        <div className="mt-4 w-full rounded-lg bg-slate-50 p-3 text-left text-xs">
          <p className="font-medium text-slate-600">Halaman publik warga</p>
          <Hash value={publicUrl} full className="mt-1" />
        </div>
        <div className="mt-4 flex w-full gap-2">
          <a
            href={qrSrc}
            download={`qr-${project.code}.png`}
            className="inline-flex h-10 flex-1 items-center justify-center gap-2 rounded-lg bg-slate-900 text-sm font-semibold text-white hover:bg-slate-800"
          >
            <FontAwesomeIcon icon={faDownload} className="h-3.5 w-3.5" />
            Unduh PNG
          </a>
          <Link
            href={`/p/${project.project_id}`}
            className="inline-flex h-10 flex-1 items-center justify-center gap-2 rounded-lg bg-white text-sm font-semibold text-slate-700 ring-1 ring-slate-200 hover:bg-slate-50"
          >
            Buka halaman
            <FontAwesomeIcon icon={faArrowUpRightFromSquare} className="h-3 w-3" />
          </Link>
        </div>
      </div>
    </Modal>
  );
}
