"use client";

import { useMemo, useState } from "react";
import Link from "next/link";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import {
  faArrowLeft,
  faArrowRight,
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
  faRotate,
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
import { useApi, useHashedFile } from "@/hooks/useApi";
import type {
  DisbursementResult,
  Milestone,
  Payment,
  PaymentPlaceholder,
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
  FINAL_PAYMENT_STATUSES,
  MAX_UPLOAD_BYTES,
  MAX_UPLOAD_MB,
  PAYMENT_STATUS_HINT,
  PAYMENT_STATUS_LABEL,
  describeCode,
} from "@/lib/constants";
import { cn, formatBytes, formatDateTime, formatRupiah, shortHash } from "@/lib/format";
import { trackTransaction } from "@/lib/txTracker";
import { useToast } from "@/components/providers/ToastProvider";
import { Modal } from "@/components/ui/Modal";
import { MoneyInput } from "@/components/ui/MoneyInput";
import { FileDrop } from "@/components/ui/FileDrop";
import { Button, Field, Input, Select, Textarea } from "@/components/ui/primitives";
import { Alert, Hash, ReasonList } from "@/components/ui/feedback";
import { PaymentStatusBadge } from "@/components/ui/StatusBadge";

function errText(err: unknown): string {
  if (err instanceof ApiError) return `${describeCode(err.code)}${err.message && err.message !== err.code ? ` (${err.message})` : ""}`;
  return String(err);
}

/** Shared outcome banner for tx-writing endpoints. */
function TxOutcome({ result }: { result: TxResult }) {
  if (result.status === "REJECTED") {
    return (
      <Alert tone="danger" icon={faBan} title="Ditolak Aturan Sistem">
        <p className="mb-2">Pengajuan ini tidak mengubah saldo, namun tetap dicatat permanen sebagai jejak audit.</p>
        <ReasonList codes={result.reasons ?? []} />
      </Alert>
    );
  }
  if (result.status === "SUBMITTED") {
    return (
      <Alert tone="info" icon={faPaperPlane} title="Transaksi Dikirim ke Antrean Blok">
        Belum masuk blok dalam batas waktu tunggu. Bukti:{" "}
        <Hash value={result.tx_hash} href={`/explorer/tx/${result.tx_hash}`} />
      </Alert>
    );
  }
  return (
    <Alert tone="success" icon={faCircleCheck} title={`Tercatat Permanen di Blok #${result.block_height}`}>
      Bukti transaksi: <Hash value={result.tx_hash} href={`/explorer/tx/${result.tx_hash}`} />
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
      if (r.tx_hash) {
        trackTransaction(r.tx_hash, {
          type: "MILESTONE_PROGRESS_UPDATED",
          label: `Progress ${milestone.milestone_id} (${progress}%)`,
        });
      }
      if (r.status !== "REJECTED") {
        toast("success", "Progres fisik diperbarui", `${milestone.name}: ${progress}%`);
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
      title="Perbarui Progres Fisik Lapangan"
      subtitle={`${milestone.milestone_id} · ${milestone.name}`}
      footer={
        <>
          <Button variant="secondary" onClick={onClose}>
            Tutup
          </Button>
          <Button icon={faPaperPlane} loading={loading} onClick={submit} disabled={progress < milestone.progress}>
            Catat ke Jaringan
          </Button>
        </>
      }
    >
      <div className="space-y-5">
        <div>
          <div className="mb-2 flex items-end justify-between">
            <span className="text-sm font-semibold text-[#0A1F3A]">Persentase Progres Fisik</span>
            <span className="font-heading text-3xl font-bold text-[#0A1F3A] tabular-nums">{progress}%</span>
          </div>
          <input
            type="range"
            min={0}
            max={100}
            value={progress}
            onChange={(e) => setProgress(Number(e.target.value))}
            className="w-full cursor-pointer accent-[#0F766E]"
          />
          <div className="mt-1 flex justify-between text-xs font-medium text-[#475569] tabular-nums">
            <span>Tercatat saat ini: {milestone.progress}%</span>
            <span>Syarat minimum pencairan: {milestone.required_progress}%</span>
          </div>
          {progress < milestone.progress && (
            <p className="mt-2 text-xs font-semibold text-[#991B1B]">
              Progres tidak boleh lebih rendah dari progres sebelumnya ({milestone.progress}%).
            </p>
          )}
        </div>
        <Field label="Catatan Kemajuan Lapangan">
          <Textarea value={note} onChange={(e) => setNote(e.target.value)} placeholder="Contoh: Pondasi selesai 30% sesuai gambar kerja…" />
        </Field>
        {msDocs.length > 0 && (
          <Field label="Bukti Pendukung (Opsional)" hint="Tautkan sidik jari dokumen yang sudah terdaftar pada tahapan ini.">
            <div className="space-y-1.5">
              {msDocs.map((d) => (
                <label
                  key={d.sha256}
                  className="flex min-h-[44px] cursor-pointer items-center gap-3 rounded-lg border border-[#CBD5E1] p-2.5 hover:bg-[#EEF1F4]/60"
                >
                  <input
                    type="checkbox"
                    className="h-4 w-4 accent-[#0F766E]"
                    checked={evidence.includes(d.sha256)}
                    onChange={(e) =>
                      setEvidence((ev) => (e.target.checked ? [...ev, d.sha256] : ev.filter((x) => x !== d.sha256)))
                    }
                  />
                  <span className="min-w-0 flex-1 truncate text-sm font-medium text-[#0A1F3A]">{d.file_name}</span>
                  <span className="text-xs text-[#475569]">{DOC_TYPE_LABEL[d.doc_type] ?? d.doc_type}</span>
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
      setError("Berkas kosong tidak dapat diunggah.");
      setFile(null);
      return;
    }
    if (nextFile.size > MAX_UPLOAD_BYTES) {
      setError(`Ukuran berkas melebihi batas maksimal ${MAX_UPLOAD_MB} MB.`);
      setFile(null);
      return;
    }
    if (nextFile.type && !(ALLOWED_DOCUMENT_MIMES as readonly string[]).includes(nextFile.type)) {
      setError("Format berkas tidak didukung (hanya PDF, JPEG, atau PNG).");
      setFile(null);
      return;
    }
    setError(null);
    setFile(nextFile);
  };

  const submit = async () => {
    if (!file) return;
    if (file.size === 0) {
      setError("Berkas kosong tidak dapat diunggah.");
      return;
    }
    if (file.size > MAX_UPLOAD_BYTES) {
      setError(`Ukuran berkas melebihi batas maksimal ${MAX_UPLOAD_MB} MB.`);
      return;
    }
    if (file.type && !(ALLOWED_DOCUMENT_MIMES as readonly string[]).includes(file.type)) {
      setError("Format berkas tidak didukung (hanya PDF, JPEG, atau PNG).");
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
      if (r.tx_hash) {
        trackTransaction(r.tx_hash, {
          type: "DOCUMENT_REGISTERED",
          label: `${DOC_TYPE_LABEL[docType] ?? docType} (${milestoneId})`,
        });
      }
      if (r.status !== "REJECTED") {
        toast("success", "Dokumen terdaftar resmi", `${DOC_TYPE_LABEL[docType] ?? docType} · ${shortHash(r.tx_hash)}`);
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
      title="Unggah & Daftarkan Dokumen Persyaratan"
      subtitle="Berkas disimpan di server dan sidik jari SHA-256 dikunci permanen di jaringan."
      footer={
        <>
          <Button variant="secondary" onClick={onClose}>
            Tutup
          </Button>
          <Button icon={faCloudArrowUp} loading={loading} onClick={submit} disabled={!file || !milestoneId}>
            Unggah &amp; Sahkan Dokumen
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        <div className="grid gap-4 sm:grid-cols-2">
          <Field label="Tahapan (Termin)">
            <Select value={milestoneId} onChange={(e) => setMilestoneId(e.target.value)}>
              {project.milestones.map((m) => (
                <option key={m.milestone_id} value={m.milestone_id}>
                  {m.milestone_id} · {m.name}
                </option>
              ))}
            </Select>
          </Field>
          <Field label="Jenis Dokumen">
            <Select value={docType} onChange={(e) => setDocType(e.target.value)}>
              {DOC_TYPES.map((t) => (
                <option key={t} value={t}>
                  {DOC_TYPE_LABEL[t]}
                  {selected?.required_doc_types.includes(t) ? (haveTypes.has(t) ? " (Sudah ada)" : " (Wajib)") : ""}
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
                  "inline-flex items-center gap-1.5 rounded-md border px-2.5 py-1 text-xs font-semibold",
                  haveTypes.has(t)
                    ? "border-[#A7F3D0] bg-[#ECFDF5] text-[#065F46]"
                    : "border-[#FDE68A] bg-[#FFFBEB] text-[#92400E]",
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
          <div className="rounded-lg border border-[#CBD5E1] bg-[#F7F6F2] p-3 text-xs">
            <p className="font-semibold text-[#475569]">Sidik jari SHA-256 (dihitung di peramban)</p>
            <p className="mt-1 font-mono break-all text-[#0A1F3A]">{hash ?? "menghitung…"}</p>
            {duplicate && (
              <p className="mt-2 font-semibold text-[#92400E]">
                Berkas identik sudah terdaftar ({DOC_TYPE_LABEL[duplicate.doc_type]}, {duplicate.milestone_id}). Sistem akan menolak duplikasi.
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

/* --------------------- 3-Step Disbursement Wizard (Bagian 6.5) --------------------- */

function LivePaymentTracker({ paymentId }: { paymentId: string }) {
  const [settled, setSettled] = useState(false);
  const payment = useApi<Payment | PaymentPlaceholder>(`/payments/${paymentId}`, {
    refreshInterval: settled ? undefined : 2000,
  });
  const data = payment.data;
  if (!settled && data && FINAL_PAYMENT_STATUSES.has(data.status)) {
    setSettled(true);
  }

  if (payment.loading && !data) {
    return (
      <div className="rounded-xl border border-[#CBD5E1] bg-[#F7F6F2] p-4 text-sm text-[#334155]">
        Memulai pemantauan status transfer bank secara langsung…
      </div>
    );
  }

  if (!data) return null;
  const isFull = "history" in data;
  const final = FINAL_PAYMENT_STATUSES.has(data.status);

  return (
    <div className="space-y-3 rounded-xl border border-[#CBD5E1] bg-[#F7F6F2] p-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <span className="font-heading text-sm font-bold text-[#0A1F3A]">Pelacak Status Pembayaran Live</span>
        <div className="flex items-center gap-2">
          {!final && (
            <span className="inline-flex items-center gap-1.5 text-xs font-medium text-[#475569]">
              <FontAwesomeIcon icon={faRotate} spin className="h-3 w-3 text-[#0F766E]" />
              memperbarui otomatis
            </span>
          )}
          <PaymentStatusBadge status={data.status} />
        </div>
      </div>

      <p className="text-sm text-[#334155]">{PAYMENT_STATUS_HINT[data.status] ?? PAYMENT_STATUS_LABEL[data.status]}</p>

      {isFull && (
        <div className="space-y-1.5 border-t border-[#CBD5E1] pt-3 text-xs">
          {data.bank_reference && (
            <p className="text-[#334155]">
              Referensi Bank: <span className="font-mono font-semibold text-[#0A1F3A]">{data.bank_reference}</span>
            </p>
          )}
          {data.bank_message && (
            <p className="text-[#334155]">
              Keterangan Bank: <span className="font-semibold text-[#0A1F3A]">{data.bank_message}</span>
            </p>
          )}
          <div className="pt-1 space-y-1">
            {data.history.map((h, i) => (
              <div key={`${h.tx_hash}-${i}`} className="flex items-center justify-between text-[#475569]">
                <span className="font-semibold text-[#0A1F3A]">{PAYMENT_STATUS_LABEL[h.status] ?? h.status}</span>
                <span className="tabular-nums">{formatDateTime(h.at_ms)}</span>
              </div>
            ))}
          </div>
        </div>
      )}
    </div>
  );
}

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

  const [step, setStep] = useState<1 | 2 | 3>(1);
  const [milestoneId, setMilestoneId] = useState(initial?.milestone_id ?? "");
  const [amount, setAmount] = useState<number | "">(initial?.amount ?? "");
  const [invoice, setInvoice] = useState(() => invoiceFor(project, initial));
  const [beneficiary, setBeneficiary] = useState({
    bank_code: project.contractor.bank_code,
    account_number: project.contractor.account_number,
    account_name: project.contractor.account_name,
  });
  const [hashes, setHashes] = useState<string[]>(() => docsOf(documents, initial?.milestone_id));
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
    setError(null);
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

  const runSimulation = async () => {
    setSimulating(true);
    setError(null);
    try {
      const r = await disbursementsApi.simulate(project.project_id, body());
      setSim(r);
      setStep(2);
    } catch (e) {
      setError(errText(e));
    } finally {
      setSimulating(false);
    }
  };

  const submitDisbursement = async () => {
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
      setStep(3);
      if (r.tx_hash) {
        trackTransaction(r.tx_hash, {
          type: "DISBURSEMENT_REQUESTED",
          label: `Pencairan ${milestoneId} (${formatRupiah(payload.amount)})`,
        });
      }
      if (r.status === "AUTHORIZED") toast("success", "Pencairan lolos pemeriksaan", "Worker mengirim transfer ke bank.");
      else if (r.status === "REJECTED") toast("error", "Pengajuan ditolak aturan sistem", "Penolakan tercatat on-chain.");
      else toast("info", "Pengajuan dikirim", "Menunggu pengesahan blok berikutnya…");
      onDone();
    } catch (e) {
      setError(errText(e));
    } finally {
      setSubmitting(false);
    }
  };

  const violated = new Set(sim?.reasons ?? result?.reasons ?? []);

  return (
    <Modal
      open={open}
      onClose={onClose}
      size="xl"
      icon={faHandHoldingDollar}
      title="Wizard Pengajuan Pencairan Dana (3 Langkah)"
      subtitle="Simulasi prasyarat wajib dijalankan sebelum pengajuan dikirim ke jaringan validator."
      footer={
        step === 1 ? (
          <>
            <Button variant="secondary" onClick={onClose}>
              Batal
            </Button>
            <Button icon={faFlask} iconRight={faArrowRight} loading={simulating} onClick={runSimulation}>
              Lanjut ke Langkah 2: Simulasi Prasyarat
            </Button>
          </>
        ) : step === 2 ? (
          <>
            <Button
              variant={sim && !sim.would_accept ? "primary" : "secondary"}
              icon={faArrowLeft}
              onClick={() => setStep(1)}
            >
              Ubah Data Pengajuan
            </Button>
            <Button variant="secondary" icon={faFlask} loading={simulating} onClick={runSimulation}>
              Simulasi Ulang
            </Button>
            <Button
              variant={sim && !sim.would_accept ? "danger" : "primary"}
              icon={faPaperPlane}
              loading={submitting}
              onClick={submitDisbursement}
            >
              {error
                ? "Coba Lagi (Idempotency-Key Sama)"
                : sim && !sim.would_accept
                  ? "Tetap Ajukan (Akan Ditolak)"
                  : "Langkah 3: Ajukan Pencairan"}
            </Button>
          </>
        ) : (
          <>
            <Button variant="secondary" onClick={onClose}>
              Tutup
            </Button>
            {result && result.status !== "REJECTED" && (
              <Link
                href={`/payments/${result.payment_id}`}
                className="inline-flex min-h-[44px] cursor-pointer items-center gap-2 rounded-lg bg-[#0F766E] px-4 text-sm font-semibold text-white hover:bg-[#115E59]"
              >
                Buka Halaman Pelacakan Penuh
                <FontAwesomeIcon icon={faArrowUpRightFromSquare} className="h-3 w-3" />
              </Link>
            )}
          </>
        )
      }
    >
      {/* 3-Step Indicator */}
      <ol className="mb-6 grid gap-2 sm:grid-cols-3">
        {[
          { num: 1, title: "1. Data & Dokumen" },
          { num: 2, title: "2. Simulasi Aturan R00–R13" },
          { num: 3, title: "3. Pengajuan & Transfer Bank" },
        ].map((s) => {
          const active = step === s.num;
          const done = step > s.num;
          return (
            <li
              key={s.num}
              className={cn(
                "flex items-center gap-2.5 rounded-lg border px-3 py-2.5 text-sm font-semibold",
                active
                  ? "border-[#0F766E] bg-[#F0FDFA] text-[#0F766E]"
                  : done
                    ? "border-[#A7F3D0] bg-[#ECFDF5] text-[#065F46]"
                    : "border-[#CBD5E1] bg-[#F7F6F2] text-[#475569]",
              )}
            >
              <FontAwesomeIcon icon={done ? faCircleCheck : faHandHoldingDollar} className="h-3.5 w-3.5 shrink-0" />
              <span>{s.title}</span>
            </li>
          );
        })}
      </ol>

      {step === 1 && (
        <div className="space-y-4">
          {project.frozen && (
            <Alert tone="danger" icon={faSnowflake} title="Proyek Sedang Dibekukan Auditor">
              Pengajuan pencairan akan ditolak aturan sistem (R02) sampai Auditor membuka pembekuan proyek.
            </Alert>
          )}
          <div className="grid gap-4 sm:grid-cols-2">
            <Field label="Tahapan (Termin)">
              <Select value={milestoneId} onChange={(e) => changeMilestone(e.target.value)}>
                {project.milestones.map((m) => (
                  <option key={m.milestone_id} value={m.milestone_id}>
                    {m.milestone_id} · {m.name}
                  </option>
                ))}
              </Select>
            </Field>
            <Field label="Nominal Pencairan (Rupiah)">
              <MoneyInput value={amount} onChange={(v) => { setAmount(v); setSim(null); }} />
            </Field>
          </div>
          <Field label="Nomor Faktur (Invoice)" hint="Harus unik per proyek (aturan R06).">
            <Input
              value={invoice}
              onChange={(e) => { setInvoice(e.target.value); setSim(null); }}
              className="font-mono"
            />
          </Field>
          <fieldset className="rounded-xl border border-[#CBD5E1] p-4">
            <legend className="px-1 text-sm font-semibold text-[#0A1F3A]">
              Rekening Penerima (otomatis dari data kontraktor, aturan R05)
            </legend>
            <div className="grid gap-3 sm:grid-cols-3">
              <Input
                aria-label="Kode bank"
                value={beneficiary.bank_code}
                onChange={(e) => { setBeneficiary({ ...beneficiary, bank_code: e.target.value }); setSim(null); }}
                placeholder="Kode bank"
              />
              <Input
                aria-label="Nomor rekening"
                value={beneficiary.account_number}
                onChange={(e) => { setBeneficiary({ ...beneficiary, account_number: e.target.value }); setSim(null); }}
                placeholder="No. rekening"
                className="font-mono"
              />
              <Input
                aria-label="Nama rekening"
                value={beneficiary.account_name}
                onChange={(e) => { setBeneficiary({ ...beneficiary, account_name: e.target.value }); setSim(null); }}
                placeholder="Atas nama"
              />
            </div>
          </fieldset>

          <Field
            label={`Dokumen Persyaratan Terpilih (${hashes.length} dari ${msDocs.length} berkas tahapan ${milestoneId})`}
            hint="Pastikan seluruh jenis dokumen wajib tahapan telah dicentang (aturan R11–R12)."
          >
            {msDocs.length === 0 ? (
              <p className="rounded-lg border border-[#FDE68A] bg-[#FFFBEB] p-3 text-sm text-[#92400E]">
                Belum ada dokumen yang diunggah untuk tahapan {milestoneId}.
              </p>
            ) : (
              <div className="space-y-1.5">
                {msDocs.map((d) => (
                  <label
                    key={d.sha256}
                    className="flex min-h-[44px] cursor-pointer items-center gap-3 rounded-lg border border-[#CBD5E1] p-2.5 hover:bg-[#EEF1F4]/60"
                  >
                    <input
                      type="checkbox"
                      className="h-4 w-4 accent-[#0F766E]"
                      checked={hashes.includes(d.sha256)}
                      onChange={(e) => {
                        setHashes((hs) => (e.target.checked ? [...hs, d.sha256] : hs.filter((x) => x !== d.sha256)));
                        setSim(null);
                      }}
                    />
                    <span className="min-w-0 flex-1">
                      <span className="block truncate text-sm font-semibold text-[#0A1F3A]">{d.file_name}</span>
                      <span className="font-mono text-xs text-[#475569]">
                        {shortHash(d.sha256, 10, 6)} · {formatBytes(d.size_bytes)}
                      </span>
                    </span>
                    <span className="rounded border border-[#CBD5E1] bg-[#EEF1F4] px-2 py-0.5 text-xs font-semibold text-[#334155]">
                      {DOC_TYPE_LABEL[d.doc_type] ?? d.doc_type}
                    </span>
                  </label>
                ))}
              </div>
            )}
          </Field>

          <p className="text-xs text-[#475569]">
            Total alokasi setelah pengajuan:{" "}
            <span className="font-mono font-bold text-[#0A1F3A] tabular-nums">
              {formatRupiah(project.committed + Number(amount || 0))}
            </span>{" "}
            dari pagu <span className="font-mono tabular-nums">{formatRupiah(project.budget_ceiling)}</span>.
          </p>
        </div>
      )}

      {step === 2 && (
        <div className="space-y-4">
          {sim && (
            <Alert
              tone={sim.would_accept ? "success" : "danger"}
              icon={sim.would_accept ? faCircleCheck : faCircleXmark}
              title={
                sim.would_accept
                  ? "Simulasi Prasyarat Lolos (14/14 Aturan Terpenuhi)"
                  : `Simulasi Menemukan ${sim.reasons.length} Pelanggaran Aturan`
              }
            >
              {sim.would_accept
                ? "Dry-run berhasil. Anda dapat melanjutkan ke Langkah 3 untuk mengajukan pencairan resmi."
                : "Perbaiki kendala di bawah ini terlebih dahulu di Langkah 1 agar pengajuan tidak ditolak on-chain."}
            </Alert>
          )}

          {violated.size > 0 && <ReasonList codes={[...violated]} />}

          <div className="rounded-xl border border-[#CBD5E1] bg-white">
            <p className="border-b border-[#CBD5E1] bg-[#EEF1F4] px-4 py-2.5 text-xs font-semibold tracking-wide text-[#334155] uppercase">
              Daftar Periksa 14 Aturan Smart Contract (R00–R13)
            </p>
            <ul className="grid divide-y divide-[#CBD5E1] sm:grid-cols-2 sm:divide-x">
              {DISBURSEMENT_RULES.map((r) => {
                const bad = violated.has(r.code);
                return (
                  <li
                    key={r.rule}
                    className={cn(
                      "flex items-center gap-2.5 px-4 py-2.5 text-sm",
                      bad ? "bg-[#FEF2F2]" : "bg-white",
                    )}
                  >
                    <FontAwesomeIcon
                      icon={bad ? faCircleXmark : faCircleCheck}
                      className={cn("h-4 w-4 shrink-0", bad ? "text-[#991B1B]" : "text-[#065F46]")}
                    />
                    <span className="w-8 font-mono text-xs font-bold text-[#475569]">{r.rule}</span>
                    <span className={cn("flex-1 text-xs sm:text-sm", bad ? "font-semibold text-[#991B1B]" : "text-[#0A1F3A]")}>
                      {r.title}
                    </span>
                  </li>
                );
              })}
            </ul>
          </div>

          <p className="text-xs text-[#475569]">
            <span className="font-semibold text-[#0A1F3A]">Idempotency-Key:</span>{" "}
            <span className="font-mono">{idemKey}</span> (menjaga agar pengajuan ulang tidak menggandakan pencairan).
          </p>
        </div>
      )}

      {step === 3 && result && (
        <div className="space-y-4">
          {result.status === "AUTHORIZED" ? (
            <Alert tone="success" icon={faCircleCheck} title={`Pencairan Diotorisasi di Blok #${result.block_height}`}>
              <p>
                Pengajuan lolos aturan sistem. ID Pembayaran:{" "}
                <Hash value={result.payment_id} href={`/payments/${result.payment_id}`} />
              </p>
            </Alert>
          ) : result.status === "REJECTED" ? (
            <Alert tone="danger" icon={faBan} title={`Pengajuan Ditolak Aturan Sistem di Blok #${result.block_height}`}>
              <p className="mb-3">Penolakan tercatat sebagai jejak audit permanen. Tidak ada dana yang dikirim ke bank.</p>
              <ReasonList codes={result.reasons ?? []} />
            </Alert>
          ) : (
            <Alert tone="info" icon={faPaperPlane} title="Pengajuan Masuk Antrean Blok">
              ID Pembayaran: <Hash value={result.payment_id} href={`/payments/${result.payment_id}`} />
            </Alert>
          )}

          {result.status !== "REJECTED" && <LivePaymentTracker paymentId={result.payment_id} />}
        </div>
      )}

      {error && (
        <Alert tone="danger" icon={faCircleExclamation} className="mt-4">
          {error}
        </Alert>
      )}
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
      if (r.tx_hash) {
        trackTransaction(r.tx_hash, {
          type: freezing ? "PROJECT_FROZEN" : "PROJECT_UNFROZEN",
          label: `${freezing ? "Bekukan" : "Buka"} ${project.code}`,
        });
      }
      if (r.status !== "REJECTED") {
        toast("success", freezing ? "Proyek dibekukan" : "Pembekuan proyek dibuka");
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
      title={freezing ? "Bekukan Proyek Sementara" : "Buka Pembekuan Proyek"}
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
            {freezing ? "Bekukan Proyek" : "Buka Pembekuan"}
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        <p className="text-sm text-[#334155]">
          {freezing
            ? "Selama proyek dibekukan, pengajuan pencairan baru dan pembaruan progres akan ditolak, serta transfer bank yang tertunda akan ditahan oleh worker."
            : "Setelah pembekuan dibuka, pengajuan pencairan dan pembaruan progres dapat diproses kembali."}
        </p>
        <Field label="Alasan Resmi Auditor" required hint="Dicatat permanen sebagai jejak audit di jaringan.">
          <Textarea
            value={reason}
            onChange={(e) => setReason(e.target.value)}
            placeholder={freezing ? "Contoh: Investigasi ketidaksesuaian laporan lapangan…" : "Contoh: Hasil pemeriksaan selesai dan dokumen terverifikasi"}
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
  const publicUrl = `${window.location.origin}/p/${project.project_id}`;
  const qrSrc = projectsApi.qrUrl(project.project_id);

  return (
    <Modal
      open={open}
      onClose={onClose}
      size="sm"
      icon={faQrcode}
      title="QR Code Transparansi Proyek"
      subtitle="Tempel pada papan informasi proyek agar masyarakat dapat memantau dan melapor."
    >
      <div className="flex flex-col items-center text-center">
        <div className="rounded-xl border border-[#CBD5E1] bg-white p-4">
          {/* eslint-disable-next-line @next/next/no-img-element */}
          <img src={qrSrc} alt={`QR ${project.code}`} width={224} height={224} className="h-56 w-56" />
        </div>
        <p className="font-heading mt-4 font-bold text-[#0A1F3A]">{project.name}</p>
        <p className="font-mono text-xs text-[#475569]">{project.code}</p>
        <div className="mt-4 w-full rounded-lg border border-[#CBD5E1] bg-[#F7F6F2] p-3 text-left text-xs">
          <p className="font-semibold text-[#334155]">Tautan Halaman Warga</p>
          <Hash value={publicUrl} full className="mt-1" />
        </div>
        <div className="mt-4 flex w-full gap-2">
          <a
            href={qrSrc}
            download={`qr-${project.code}.png`}
            className="inline-flex min-h-[44px] flex-1 cursor-pointer items-center justify-center gap-2 rounded-lg bg-[#0F766E] text-sm font-semibold text-white hover:bg-[#115E59]"
          >
            <FontAwesomeIcon icon={faDownload} className="h-3.5 w-3.5" />
            Unduh PNG
          </a>
          <Link
            href={`/p/${project.project_id}`}
            className="inline-flex min-h-[44px] flex-1 cursor-pointer items-center justify-center gap-2 rounded-lg border border-[#CBD5E1] bg-white text-sm font-semibold text-[#0A1F3A] hover:bg-[#EEF1F4]"
          >
            Buka Halaman
            <FontAwesomeIcon icon={faArrowUpRightFromSquare} className="h-3 w-3" />
          </Link>
        </div>
      </div>
    </Modal>
  );
}
