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
  faFolderPlus,
  faPaperPlane,
  faPlus,
  faTrashCan,
  faUserTie,
  faWandMagicSparkles,
} from "@fortawesome/free-solid-svg-icons";
import { ApiError, projectsApi } from "@/lib/api";
import { DOC_TYPES, DOC_TYPE_LABEL, describeCode } from "@/lib/constants";
import { cn, formatRupiah, percent } from "@/lib/format";
import { trackTransaction } from "@/lib/txTracker";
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
    if (Object.values(contractor).some((v) => !v.trim())) list.push("Lengkapi data kontraktor dan rekening.");
    if (milestones.length === 0) list.push("Minimal satu tahapan termin.");
    milestones.forEach((m, i) => {
      if (!m.name.trim()) list.push(`Tahapan ${i + 1}: nama wajib diisi.`);
      if (!m.amount || m.amount <= 0) list.push(`Tahapan ${i + 1}: anggaran harus lebih dari nol.`);
      if (m.required_progress === "" || m.required_progress < 0 || m.required_progress > 100)
        list.push(`Tahapan ${i + 1}: syarat progres 0–100%.`);
      const prev = milestones[i - 1]?.required_progress;
      if (i > 0 && prev !== "" && prev !== undefined && m.required_progress !== "" && m.required_progress < prev)
        list.push(`Tahapan ${i + 1}: syarat progres tidak boleh lebih kecil dari tahapan sebelumnya.`);
    });
    if (budget && sum > budget) list.push("Total anggaran seluruh tahapan melebihi pagu anggaran proyek.");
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
      const res = await projectsApi.create(
        {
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
        { wait: true },
      );
      if (res.tx_hash) {
        trackTransaction(res.tx_hash, {
          type: "PROJECT_CREATED",
          label: `Proyek ${code.trim()}`,
        });
      }
      if (res.status === "REJECTED") {
        setRejected(res.reasons ?? []);
        return;
      }
      toast(
        "success",
        res.status === "ACCEPTED" ? "Proyek tercatat di jaringan" : "Pengajuan dikirim",
        res.status === "ACCEPTED" ? `Masuk Blok #${res.block_height}` : "Menunggu konfirmasi blok…",
      );
      router.push(`/projects/${res.project_id}`);
    } catch (err) {
      setError(err instanceof ApiError ? `${describeCode(err.code)} (${err.message})` : String(err));
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div className="mx-auto max-w-5xl px-4 py-10 sm:px-6 lg:px-8">
      <ButtonLink href="/admin" variant="ghost" size="sm" icon={faArrowLeft} className="-ml-2 mb-4">
        Workspace Admin
      </ButtonLink>
      <PageHeader
        icon={faFolderPlus}
        title="Daftarkan Proyek Anggaran Baru"
        description="Data proyek, rekening kontraktor, dan tahapan pencairan diperiksa aturan sistem sebelum disahkan secara permanen."
        actions={
          <Button variant="secondary" icon={faWandMagicSparkles} onClick={fillSample}>
            Isi Contoh Uji
          </Button>
        }
      />

      <form onSubmit={submit} className="space-y-6">
        <Card>
          <CardHeader icon={faBuildingColumns} title="Identitas Proyek" />
          <div className="grid gap-4 p-5 sm:grid-cols-2">
            <Field label="Kode Proyek" required htmlFor="code">
              <Input id="code" value={code} onChange={(e) => setCode(e.target.value)} placeholder="PRJ-001" />
            </Field>
            <Field label="Tahun Anggaran" required htmlFor="fy">
              <Input
                id="fy"
                type="number"
                min={2000}
                max={2100}
                value={fiscalYear}
                onChange={(e) => setFiscalYear(e.target.value ? Number(e.target.value) : "")}
              />
            </Field>
            <Field label="Nama Proyek" required htmlFor="name" className="sm:col-span-2">
              <Input id="name" value={name} onChange={(e) => setName(e.target.value)} placeholder="Pembangunan Jembatan Desa …" />
            </Field>
            <Field label="Instansi Pelaksana" required htmlFor="agency">
              <Input id="agency" value={agency} onChange={(e) => setAgency(e.target.value)} placeholder="Dinas PUPR Kabupaten …" />
            </Field>
            <Field label="Lokasi Proyek" required htmlFor="loc">
              <Input id="loc" value={location} onChange={(e) => setLocation(e.target.value)} placeholder="Desa / Kecamatan" />
            </Field>
            <Field
              label="Pagu Anggaran (Rupiah)"
              required
              htmlFor="budget"
              hint="Batas maksimum total pencairan proyek (aturan R04)."
              className="sm:col-span-2"
            >
              <MoneyInput id="budget" value={budget} onChange={setBudget} />
            </Field>
          </div>
        </Card>

        <Card>
          <CardHeader
            icon={faUserTie}
            title="Kontraktor Resmi & Rekening Tujuan"
            subtitle="Setiap pengajuan pencairan wajib menuju rekening ini (aturan R05)."
          />
          <div className="grid gap-4 p-5 sm:grid-cols-2">
            <Field label="Nama Kontraktor" required htmlFor="cname">
              <Input id="cname" value={contractor.name} onChange={(e) => setContractor({ ...contractor, name: e.target.value })} placeholder="CV Maju Jaya" />
            </Field>
            <Field label="Kode Bank" required htmlFor="bank" hint="Contoh: 002 (BRI), 008 (Mandiri), 009 (BNI)">
              <Input id="bank" value={contractor.bank_code} onChange={(e) => setContractor({ ...contractor, bank_code: e.target.value })} placeholder="002" />
            </Field>
            <Field label="Nomor Rekening" required htmlFor="acc">
              <Input
                id="acc"
                inputMode="numeric"
                value={contractor.account_number}
                onChange={(e) => setContractor({ ...contractor, account_number: e.target.value.replace(/\s/g, "") })}
                placeholder="1234567000"
                className="font-mono"
              />
            </Field>
            <Field label="Atas Nama Rekening" required htmlFor="accname">
              <Input id="accname" value={contractor.account_name} onChange={(e) => setContractor({ ...contractor, account_name: e.target.value })} placeholder="CV MAJU JAYA" />
            </Field>
          </div>
          <div className="px-5 pb-5">
            <Alert tone="info" icon={faCircleInfo} title="Perilaku Simulator Bank (Dev Only)">
              3 digit terakhir nomor rekening menentukan skenario uji bank: <code className="font-mono font-semibold">...111</code> gagal,{" "}
              <code className="font-mono font-semibold">...222</code> pending lalu dibayar,{" "}
              <code className="font-mono font-semibold">...333</code> timeout lalu rekonsiliasi,{" "}
              <code className="font-mono font-semibold">...444</code> retry 503, lainnya langsung dibayar.
            </Alert>
          </div>
        </Card>

        <Card>
          <CardHeader
            icon={faFlagCheckered}
            title="Tahapan Pencairan (Termin)"
            subtitle="Pencairan harus berurutan (R08) dan syarat progres fisik tidak boleh menurun."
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
                Tambah Tahapan
              </Button>
            }
          />
          <div className="space-y-4 p-5">
            {milestones.map((m, i) => (
              <div key={m.key} className="rounded-xl border border-[#CBD5E1] bg-[#F7F6F2] p-4">
                <div className="mb-3 flex items-center justify-between">
                  <span className="inline-flex items-center gap-2 text-sm font-bold text-[#0A1F3A]">
                    <span className="flex h-6 w-6 items-center justify-center rounded-md bg-[#0F766E] font-mono text-xs text-white">
                      {i + 1}
                    </span>
                    Tahapan M{i + 1}
                  </span>
                  {milestones.length > 1 && (
                    <button
                      type="button"
                      onClick={() => setMilestones((ms) => ms.filter((x) => x.key !== m.key))}
                      className="inline-flex min-h-[36px] min-w-[36px] cursor-pointer items-center justify-center rounded-lg text-[#475569] hover:bg-[#FEF2F2] hover:text-[#991B1B]"
                      aria-label="Hapus tahapan"
                    >
                      <FontAwesomeIcon icon={faTrashCan} className="h-3.5 w-3.5" />
                    </button>
                  )}
                </div>
                <div className="grid gap-3 sm:grid-cols-[2fr_1.5fr_1fr]">
                  <Field label="Nama Tahapan" required>
                    <Input value={m.name} onChange={(e) => updateMilestone(m.key, { name: e.target.value })} placeholder="Pondasi" />
                  </Field>
                  <Field label="Anggaran Tahapan" required>
                    <MoneyInput value={m.amount} onChange={(v) => updateMilestone(m.key, { amount: v })} />
                  </Field>
                  <Field label="Syarat Progres" required>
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
                      <span className="absolute top-1/2 right-3 -translate-y-1/2 text-sm text-[#475569]">%</span>
                    </div>
                  </Field>
                </div>
                <div className="mt-3">
                  <p className="mb-1.5 text-xs font-semibold text-[#334155]">Dokumen Syarat Wajib (R12)</p>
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
                            "min-h-[36px] cursor-pointer rounded-md border px-3 py-1 text-xs font-semibold transition-colors",
                            on
                              ? "border-[#0F766E] bg-[#0F766E] text-white"
                              : "border-[#CBD5E1] bg-white text-[#334155] hover:border-[#0F766E]",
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

            <div className="rounded-xl border border-[#CBD5E1] bg-[#0A1F3A] p-4 text-white">
              <div className="flex flex-wrap items-center justify-between gap-2 text-sm">
                <span className="text-[#CBD5E1]">Total Anggaran Seluruh Tahapan</span>
                <span className="font-mono font-bold tabular-nums">
                  {formatRupiah(sum)} <span className="text-[#CBD5E1]">/ {formatRupiah(budget || 0)}</span>
                </span>
              </div>
              <ProgressBar
                value={percent(sum, budget || 0)}
                tone={budget && sum > budget ? "rose" : "emerald"}
                className="mt-3 bg-white/15"
              />
              {budget !== "" && sum > budget && (
                <p className="mt-2 text-xs font-semibold text-[#FECACA] tabular-nums">
                  Melebihi pagu anggaran sebesar {formatRupiah(sum - budget)}.
                </p>
              )}
            </div>
          </div>
        </Card>

        {touched && issues.length > 0 && (
          <Alert tone="warning" icon={faCircleExclamation} title="Periksa Kembali Isian Formulir">
            <ul className="mt-1 list-disc space-y-0.5 pl-5">
              {issues.map((i) => (
                <li key={i}>{i}</li>
              ))}
            </ul>
          </Alert>
        )}
        {rejected && (
          <Alert tone="danger" icon={faCircleExclamation} title="Ditolak Aturan Sistem (Tercatat On-Chain)">
            <ReasonList codes={rejected} className="mt-2" />
          </Alert>
        )}
        {error && (
          <Alert tone="danger" icon={faCircleExclamation}>
            {error}
          </Alert>
        )}

        <div className="flex justify-end gap-2">
          <ButtonLink href="/admin" variant="secondary">
            Batal
          </ButtonLink>
          <Button type="submit" icon={faPaperPlane} loading={submitting} size="lg">
            Daftarkan Proyek ke Jaringan
          </Button>
        </div>
      </form>
    </div>
  );
}
