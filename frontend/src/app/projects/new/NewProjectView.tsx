"use client";

import { useMemo, useState } from "react";
import { useRouter } from "next/navigation";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import {
  faArrowLeft,
  faBuildingColumns,
  faCircleExclamation,
  faCircleInfo,
  faFlagCheckered,
  faPlus,
  faTrashCan,
  faUserTie,
  faWandMagicSparkles,
  faPaperPlane,
  faFolderPlus,
} from "@fortawesome/free-solid-svg-icons";
import { api, ApiError } from "@/lib/api";
import type { TxResult } from "@/lib/types";
import { DOC_TYPES, DOC_TYPE_LABEL, describeCode } from "@/lib/constants";
import { cn, formatRupiah, percent } from "@/lib/format";
import { useToast } from "@/components/providers/ToastProvider";
import { RequireRole } from "@/components/ui/RequireRole";
import { MoneyInput } from "@/components/ui/MoneyInput";
import { Button, ButtonLink, Card, CardHeader, Field, Input, PageHeader, ProgressBar } from "@/components/ui/primitives";
import { Alert, ReasonList } from "@/components/ui/feedback";

interface MilestoneDraft {
  key: number;
  name: string;
  amount: number | "";
  required_progress: number | "";
  required_doc_types: string[];
}

let keySeq = 1;
const defaultDocs = (isLast: boolean) =>
  isLast ? ["INVOICE", "PROGRESS_REPORT", "PROGRESS_PHOTO", "BAST"] : ["INVOICE", "PROGRESS_REPORT", "PROGRESS_PHOTO"];

function newMilestone(name = "", progress: number | "" = "", isLast = false): MilestoneDraft {
  return { key: keySeq++, name, amount: "", required_progress: progress, required_doc_types: defaultDocs(isLast) };
}

const SAMPLE = {
  code: "PRJ-001",
  name: "Pembangunan Jembatan Desa Sukamaju",
  agency: "Dinas PUPR Kabupaten Contoh",
  location: "Desa Sukamaju",
  fiscal_year: 2026,
  budget_ceiling: 1_500_000_000,
  contractor: { name: "CV Maju Jaya", bank_code: "002", account_number: "1234567000", account_name: "CV MAJU JAYA" },
  milestones: [
    { name: "Pondasi", amount: 450_000_000, required_progress: 30 },
    { name: "Struktur", amount: 600_000_000, required_progress: 70 },
    { name: "Finishing & serah terima", amount: 450_000_000, required_progress: 100 },
  ],
};

export function NewProjectView() {
  return (
    <RequireRole roles={["ADMIN"]}>
      <NewProjectForm />
    </RequireRole>
  );
}

function NewProjectForm() {
  const router = useRouter();
  const { toast } = useToast();

  const [code, setCode] = useState("");
  const [name, setName] = useState("");
  const [agency, setAgency] = useState("");
  const [location, setLocation] = useState("");
  const [fiscalYear, setFiscalYear] = useState<number | "">(2026);
  const [budget, setBudget] = useState<number | "">("");
  const [contractor, setContractor] = useState({ name: "", bank_code: "", account_number: "", account_name: "" });
  const [milestones, setMilestones] = useState<MilestoneDraft[]>([
    newMilestone("", 30),
    newMilestone("", 70),
    newMilestone("", 100, true),
  ]);
  const [submitting, setSubmitting] = useState(false);
  const [rejected, setRejected] = useState<string[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [touched, setTouched] = useState(false);

  const fillSample = () => {
    setCode(`PRJ-${String(Date.now()).slice(-5)}`);
    setName(SAMPLE.name);
    setAgency(SAMPLE.agency);
    setLocation(SAMPLE.location);
    setFiscalYear(SAMPLE.fiscal_year);
    setBudget(SAMPLE.budget_ceiling);
    setContractor(SAMPLE.contractor);
    setMilestones(
      SAMPLE.milestones.map((m, i, arr) => ({
        ...newMilestone(m.name, m.required_progress, i === arr.length - 1),
        amount: m.amount,
      })),
    );
  };

  const sum = milestones.reduce((s, m) => s + (m.amount || 0), 0);

  const issues = useMemo(() => {
    const list: string[] = [];
    if (!code.trim() || !name.trim() || !agency.trim() || !location.trim()) list.push("Lengkapi identitas proyek.");
    if (!fiscalYear || fiscalYear <= 0) list.push("Tahun anggaran tidak valid.");
    if (!budget || budget <= 0) list.push("Pagu anggaran harus lebih dari nol.");
    if (Object.values(contractor).some((v) => !v.trim())) list.push("Lengkapi data kontraktor & rekening.");
    if (milestones.length === 0) list.push("Minimal satu termin.");
    milestones.forEach((m, i) => {
      if (!m.name.trim()) list.push(`Termin ${i + 1}: nama wajib diisi.`);
      if (!m.amount || m.amount <= 0) list.push(`Termin ${i + 1}: nilai harus lebih dari nol.`);
      if (m.required_progress === "" || m.required_progress < 0 || m.required_progress > 100)
        list.push(`Termin ${i + 1}: syarat progres 0–100%.`);
      const prev = milestones[i - 1]?.required_progress;
      if (i > 0 && prev !== "" && prev !== undefined && m.required_progress !== "" && m.required_progress < prev)
        list.push(`Termin ${i + 1}: syarat progres tidak boleh lebih kecil dari termin sebelumnya.`);
    });
    if (budget && sum > budget) list.push("Total nilai termin melebihi pagu anggaran.");
    return list;
  }, [code, name, agency, location, fiscalYear, budget, contractor, milestones, sum]);

  const updateMilestone = (key: number, patch: Partial<MilestoneDraft>) =>
    setMilestones((ms) => ms.map((m) => (m.key === key ? { ...m, ...patch } : m)));

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setTouched(true);
    setRejected(null);
    setError(null);
    if (issues.length) return;
    setSubmitting(true);
    try {
      const res = await api<TxResult & { project_id: string }>("/projects", {
        method: "POST",
        query: { wait: true },
        body: {
          code: code.trim(),
          name: name.trim(),
          agency: agency.trim(),
          location: location.trim(),
          fiscal_year: Number(fiscalYear),
          budget_ceiling: Number(budget),
          contractor: {
            name: contractor.name.trim(),
            bank_code: contractor.bank_code.trim(),
            account_number: contractor.account_number.trim(),
            account_name: contractor.account_name.trim(),
          },
          milestones: milestones.map((m, i) => ({
            milestone_id: `M${i + 1}`,
            seq: i + 1,
            name: m.name.trim(),
            amount: Number(m.amount),
            required_progress: Number(m.required_progress),
            required_doc_types: m.required_doc_types,
          })),
        },
      });
      if (res.status === "REJECTED") {
        setRejected(res.reasons ?? []);
        return;
      }
      toast(
        "success",
        res.status === "ACCEPTED" ? "Proyek tercatat di blockchain" : "Transaksi dikirim",
        res.status === "ACCEPTED" ? `Masuk block #${res.block_height}` : "Menunggu konfirmasi block…",
      );
      router.push(`/projects/${res.project_id}`);
    } catch (err) {
      setError(err instanceof ApiError ? `${describeCode(err.code)} ${err.message}` : String(err));
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div className="mx-auto max-w-5xl px-4 py-10 sm:px-6 lg:px-8">
      <ButtonLink href="/projects" variant="ghost" size="sm" icon={faArrowLeft} className="mb-4 -ml-2">
        Daftar proyek
      </ButtonLink>
      <PageHeader
        icon={faFolderPlus}
        title="Proyek Baru"
        description="Data proyek dicatat sebagai transaksi PROJECT_CREATED dan divalidasi smart contract sebelum masuk block."
        actions={
          <Button variant="secondary" icon={faWandMagicSparkles} onClick={fillSample}>
            Isi contoh
          </Button>
        }
      />

      <form onSubmit={submit} className="space-y-6">
        <Card>
          <CardHeader icon={faBuildingColumns} title="Identitas proyek" />
          <div className="grid gap-4 p-5 sm:grid-cols-2">
            <Field label="Kode proyek" required htmlFor="code">
              <Input id="code" value={code} onChange={(e) => setCode(e.target.value)} placeholder="PRJ-001" />
            </Field>
            <Field label="Tahun anggaran" required htmlFor="fy">
              <Input
                id="fy"
                type="number"
                min={2000}
                max={2100}
                value={fiscalYear}
                onChange={(e) => setFiscalYear(e.target.value ? Number(e.target.value) : "")}
              />
            </Field>
            <Field label="Nama proyek" required htmlFor="name" className="sm:col-span-2">
              <Input id="name" value={name} onChange={(e) => setName(e.target.value)} placeholder="Pembangunan Jembatan Desa …" />
            </Field>
            <Field label="Instansi pelaksana" required htmlFor="agency">
              <Input id="agency" value={agency} onChange={(e) => setAgency(e.target.value)} placeholder="Dinas PUPR Kabupaten …" />
            </Field>
            <Field label="Lokasi" required htmlFor="loc">
              <Input id="loc" value={location} onChange={(e) => setLocation(e.target.value)} placeholder="Desa / Kecamatan" />
            </Field>
            <Field
              label="Pagu anggaran"
              required
              htmlFor="budget"
              hint="Batas atas total pencairan (R04). Dalam Rupiah utuh."
              className="sm:col-span-2"
            >
              <MoneyInput id="budget" value={budget} onChange={setBudget} />
            </Field>
          </div>
        </Card>

        <Card>
          <CardHeader
            icon={faUserTie}
            title="Kontraktor & rekening"
            subtitle="Setiap pencairan wajib menuju rekening ini (aturan R05)."
          />
          <div className="grid gap-4 p-5 sm:grid-cols-2">
            <Field label="Nama kontraktor" required htmlFor="cname">
              <Input id="cname" value={contractor.name} onChange={(e) => setContractor({ ...contractor, name: e.target.value })} placeholder="CV Maju Jaya" />
            </Field>
            <Field label="Kode bank" required htmlFor="bank" hint="Contoh: 002 (BRI), 008 (Mandiri), 009 (BNI)">
              <Input id="bank" value={contractor.bank_code} onChange={(e) => setContractor({ ...contractor, bank_code: e.target.value })} placeholder="002" />
            </Field>
            <Field label="Nomor rekening" required htmlFor="acc">
              <Input
                id="acc"
                inputMode="numeric"
                value={contractor.account_number}
                onChange={(e) => setContractor({ ...contractor, account_number: e.target.value.replace(/\s/g, "") })}
                placeholder="1234567000"
                className="font-mono"
              />
            </Field>
            <Field label="Nama pemilik rekening" required htmlFor="accname">
              <Input id="accname" value={contractor.account_name} onChange={(e) => setContractor({ ...contractor, account_name: e.target.value })} placeholder="CV MAJU JAYA" />
            </Field>
          </div>
          <div className="px-5 pb-5">
            <Alert tone="info" icon={faCircleInfo} title="Simulasi mock bank (dev)">
              Tiga digit terakhir rekening menentukan perilaku bank: <code className="font-mono">111</code> gagal,{" "}
              <code className="font-mono">222</code> pending lalu dibayar, <code className="font-mono">333</code> timeout →
              rekonsiliasi, <code className="font-mono">444</code> retry 503, lainnya langsung dibayar.
            </Alert>
          </div>
        </Card>

        <Card>
          <CardHeader
            icon={faFlagCheckered}
            title="Termin pembayaran"
            subtitle="Dicairkan berurutan (R08). Syarat progres tidak boleh menurun antar termin."
            action={
              <Button
                size="sm"
                variant="secondary"
                icon={faPlus}
                onClick={() =>
                  setMilestones((ms) => [
                    ...ms.map((m, i) =>
                      i === ms.length - 1 ? { ...m, required_doc_types: m.required_doc_types.filter((d) => d !== "BAST") } : m,
                    ),
                    newMilestone("", 100, true),
                  ])
                }
              >
                Tambah termin
              </Button>
            }
          />
          <div className="space-y-4 p-5">
            {milestones.map((m, i) => (
              <div key={m.key} className="rounded-xl border border-slate-200 bg-slate-50/40 p-4">
                <div className="mb-3 flex items-center justify-between">
                  <span className="inline-flex items-center gap-2 text-sm font-semibold text-slate-900">
                    <span className="flex h-6 w-6 items-center justify-center rounded-full bg-emerald-600 text-xs text-white">
                      {i + 1}
                    </span>
                    Termin M{i + 1}
                  </span>
                  {milestones.length > 1 && (
                    <button
                      type="button"
                      onClick={() => setMilestones((ms) => ms.filter((x) => x.key !== m.key))}
                      className="rounded-lg p-1.5 text-slate-400 transition hover:bg-rose-50 hover:text-rose-600"
                      aria-label="Hapus termin"
                    >
                      <FontAwesomeIcon icon={faTrashCan} className="h-3.5 w-3.5" />
                    </button>
                  )}
                </div>
                <div className="grid gap-3 sm:grid-cols-[2fr_1.5fr_1fr]">
                  <Field label="Nama termin" required>
                    <Input value={m.name} onChange={(e) => updateMilestone(m.key, { name: e.target.value })} placeholder="Pondasi" />
                  </Field>
                  <Field label="Nilai termin" required>
                    <MoneyInput value={m.amount} onChange={(v) => updateMilestone(m.key, { amount: v })} />
                  </Field>
                  <Field label="Syarat progres" required>
                    <div className="relative">
                      <Input
                        type="number"
                        min={0}
                        max={100}
                        value={m.required_progress}
                        onChange={(e) =>
                          updateMilestone(m.key, {
                            required_progress: e.target.value === "" ? "" : Number(e.target.value),
                          })
                        }
                        className="pr-8"
                      />
                      <span className="absolute top-1/2 right-3 -translate-y-1/2 text-sm text-slate-400">%</span>
                    </div>
                  </Field>
                </div>
                <div className="mt-3">
                  <p className="mb-1.5 text-xs font-medium text-slate-600">Dokumen wajib (R12)</p>
                  <div className="flex flex-wrap gap-1.5">
                    {DOC_TYPES.map((dt) => {
                      const on = m.required_doc_types.includes(dt);
                      return (
                        <button
                          key={dt}
                          type="button"
                          onClick={() =>
                            updateMilestone(m.key, {
                              required_doc_types: on
                                ? m.required_doc_types.filter((d) => d !== dt)
                                : [...m.required_doc_types, dt],
                            })
                          }
                          className={cn(
                            "rounded-full px-2.5 py-1 text-xs font-medium ring-1 transition ring-inset",
                            on
                              ? "bg-emerald-600 text-white ring-emerald-600"
                              : "bg-white text-slate-600 ring-slate-200 hover:ring-emerald-300",
                          )}
                        >
                          {DOC_TYPE_LABEL[dt]}
                        </button>
                      );
                    })}
                  </div>
                </div>
              </div>
            ))}

            <div className="rounded-xl bg-slate-900 p-4 text-white">
              <div className="flex flex-wrap items-center justify-between gap-2 text-sm">
                <span className="text-slate-300">Total termin</span>
                <span className="font-semibold tabular-nums">
                  {formatRupiah(sum)} <span className="text-slate-400">/ {formatRupiah(budget || 0)}</span>
                </span>
              </div>
              <ProgressBar
                value={percent(sum, budget || 0)}
                tone={budget && sum > budget ? "rose" : "emerald"}
                className="mt-3 bg-white/10"
              />
              {budget !== "" && sum > budget && (
                <p className="mt-2 text-xs text-rose-300">Melebihi pagu sebesar {formatRupiah(sum - budget)}</p>
              )}
            </div>
          </div>
        </Card>

        {touched && issues.length > 0 && (
          <Alert tone="warning" icon={faCircleExclamation} title="Periksa kembali isian">
            <ul className="mt-1 list-disc space-y-0.5 pl-5">
              {issues.map((i) => (
                <li key={i}>{i}</li>
              ))}
            </ul>
          </Alert>
        )}
        {rejected && (
          <Alert tone="danger" icon={faCircleExclamation} title="Ditolak smart contract (tetap tercatat on-chain)">
            <ReasonList codes={rejected} className="mt-2" />
          </Alert>
        )}
        {error && (
          <Alert tone="danger" icon={faCircleExclamation}>
            {error}
          </Alert>
        )}

        <div className="flex justify-end gap-2">
          <ButtonLink href="/projects" variant="secondary">
            Batal
          </ButtonLink>
          <Button type="submit" icon={faPaperPlane} loading={submitting} size="lg">
            Catat ke blockchain
          </Button>
        </div>
      </form>
    </div>
  );
}
