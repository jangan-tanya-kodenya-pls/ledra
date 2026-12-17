"use client";

import { useState } from "react";
import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import {
  faArrowRight,
  faBan,
  faBullhorn,
  faCircleCheck,
  faCircleExclamation,
  faClock,
  faHammer,
  faPaperPlane,
  faCommentDots,
  faUserSecret,
  faScaleUnbalanced,
} from "@fortawesome/free-solid-svg-icons";
import { ApiError, reportsApi } from "@/lib/api";
import type { CitizenReportCreateResponse, Paged, Project } from "@/lib/types";
import {
  ALLOWED_REPORT_PHOTO_MIMES,
  MAX_UPLOAD_BYTES,
  MAX_UPLOAD_MB,
  REPORT_CATEGORIES,
  REPORT_CATEGORY_HINT,
  REPORT_CATEGORY_LABEL,
  describeCode,
} from "@/lib/constants";
import { cn } from "@/lib/format";
import { useApi } from "@/hooks/useApi";
import { Button, ButtonLink, Card, Field, Input, PageHeader, Select, Textarea } from "@/components/ui/primitives";
import { Alert, Hash, ReasonList } from "@/components/ui/feedback";
import { FileDrop } from "@/components/ui/FileDrop";

const CATEGORY_ICON = { QUALITY: faHammer, DELAY: faClock, FRAUD: faScaleUnbalanced, OTHER: faCommentDots } as const;

export function ReportForm() {
  const search = useSearchParams();
  const projects = useApi<Paged<Project>>("/projects", { query: { limit: 100 } });
  const [selectedProject, setProjectId] = useState(search.get("project") ?? "");
  const [category, setCategory] = useState<string>("QUALITY");
  const [description, setDescription] = useState("");
  const [contact, setContact] = useState("");
  const [photo, setPhoto] = useState<File | null>(null);
  const [loading, setLoading] = useState(false);
  const [result, setResult] = useState<CitizenReportCreateResponse | null>(null);
  const [error, setError] = useState<string | null>(null);

  const list = projects.data?.items ?? [];
  // Preselect when there is only one project to choose from.
  const projectId = selectedProject || (list.length === 1 ? list[0].project_id : "");

  const handlePhotoChange = (nextPhoto: File | null) => {
    if (!nextPhoto) {
      setError(null);
      setPhoto(null);
      return;
    }
    if (nextPhoto.size === 0) {
      setError("File foto kosong.");
      setPhoto(null);
      return;
    }
    if (nextPhoto.size > MAX_UPLOAD_BYTES) {
      setError(`Ukuran foto melebihi batas maksimal ${MAX_UPLOAD_MB} MB.`);
      setPhoto(null);
      return;
    }
    if (nextPhoto.type && !(ALLOWED_REPORT_PHOTO_MIMES as readonly string[]).includes(nextPhoto.type)) {
      setError("Format foto harus JPEG atau PNG.");
      setPhoto(null);
      return;
    }
    setError(null);
    setPhoto(nextPhoto);
  };

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (photo) {
      if (photo.size === 0) {
        setError("File foto kosong.");
        return;
      }
      if (photo.size > MAX_UPLOAD_BYTES) {
        setError(`Ukuran foto melebihi batas maksimal ${MAX_UPLOAD_MB} MB.`);
        return;
      }
      if (photo.type && !(ALLOWED_REPORT_PHOTO_MIMES as readonly string[]).includes(photo.type)) {
        setError("Format foto harus JPEG atau PNG.");
        return;
      }
    }
    setLoading(true);
    setError(null);
    try {
      const r = await reportsApi.create(
        {
          project_id: projectId,
          category,
          description: description.trim(),
          contact: contact.trim() || undefined,
          photo,
        },
        { wait: true },
      );
      setResult(r);
    } catch (err) {
      setError(err instanceof ApiError ? describeCode(err.code) : String(err));
    } finally {
      setLoading(false);
    }
  };

  const reset = () => {
    setResult(null);
    setDescription("");
    setContact("");
    setPhoto(null);
  };

  if (result) {
    const rejected = result.status === "REJECTED";
    return (
      <div className="mx-auto max-w-2xl px-4 py-16 sm:px-6">
        <Card className="overflow-hidden">
          <div
            className={cn(
              "p-8 text-center text-white",
              rejected ? "bg-gradient-to-br from-rose-500 to-red-600" : "bg-gradient-to-br from-emerald-500 to-teal-600",
            )}
          >
            <span className="mx-auto flex h-16 w-16 items-center justify-center rounded-full bg-white/20">
              <FontAwesomeIcon icon={rejected ? faBan : faCircleCheck} className="h-8 w-8" />
            </span>
            <h1 className="mt-4 text-2xl font-bold">{rejected ? "Laporan ditolak smart contract" : "Laporan terkirim"}</h1>
            <p className={cn("mt-1", rejected ? "text-rose-50" : "text-emerald-50")}>
              {result.status === "SUBMITTED"
                ? "Bukti laporan sedang dimasukkan ke block berikutnya."
                : rejected
                  ? `Transaksi ditolak pada block #${result.block_height} dan tetap tercatat sebagai jejak audit.`
                  : `Bukti laporan tercatat di block #${result.block_height}.`}
            </p>
          </div>
          <dl className="space-y-4 p-6 text-sm">
            {rejected && result.reasons.length > 0 && (
              <div>
                <dt className="mb-2 text-xs font-medium tracking-wide text-slate-500 uppercase">Alasan penolakan</dt>
                <dd>
                  <ReasonList codes={result.reasons} />
                </dd>
              </div>
            )}
            <div>
              <dt className="text-xs font-medium tracking-wide text-slate-500 uppercase">ID laporan</dt>
              <dd className="mt-1 font-mono text-slate-900">{result.report_id}</dd>
            </div>
            <div>
              <dt className="text-xs font-medium tracking-wide text-slate-500 uppercase">Content hash</dt>
              <dd className="mt-1">
                <Hash value={result.content_hash} full />
              </dd>
            </div>
            <div>
              <dt className="text-xs font-medium tracking-wide text-slate-500 uppercase">Transaksi</dt>
              <dd className="mt-1">
                <Hash value={result.tx_hash} href={`/explorer/tx/${result.tx_hash}`} full />
              </dd>
            </div>
            <p className="rounded-lg bg-slate-50 p-3 text-xs text-slate-600">
              Simpan ID & hash ini. Isi laporan bisa dibuktikan tidak pernah diubah dengan menghitung ulang{" "}
              <span className="font-mono">sha256(project_id|category|description|photo_sha256)</span>.
            </p>
          </dl>
          <div className="flex flex-wrap justify-end gap-2 border-t border-slate-100 p-4">
            <Button variant="secondary" onClick={reset}>
              Kirim laporan lain
            </Button>
            <ButtonLink href={`/projects/${result.project_id}`} iconRight={faArrowRight}>
              Lihat proyek
            </ButtonLink>
          </div>
        </Card>
      </div>
    );
  }

  return (
    <div className="mx-auto max-w-5xl px-4 py-10 sm:px-6 lg:px-8">
      <PageHeader
        icon={faBullhorn}
        title="Laporan Warga"
        description="Laporkan kondisi proyek di lingkungan Anda. Tanpa login, dan bukti laporan dicatat permanen di blockchain."
      />

      <div className="grid gap-6 lg:grid-cols-[1.6fr_1fr]">
        <Card className="p-6">
          <form onSubmit={submit} className="space-y-5">
            <Field label="Proyek" required htmlFor="project">
              <Select id="project" value={projectId} onChange={(e) => setProjectId(e.target.value)} required>
                <option value="">{projects.loading ? "Memuat…" : "Pilih proyek"}</option>
                {list.map((p) => (
                  <option key={p.project_id} value={p.project_id}>
                    {p.code} · {p.name}
                  </option>
                ))}
              </Select>
            </Field>

            <div>
              <p className="mb-1.5 text-sm font-medium text-slate-700">
                Kategori <span className="text-rose-500">*</span>
              </p>
              <div className="grid gap-2 sm:grid-cols-2">
                {REPORT_CATEGORIES.map((c) => (
                  <button
                    key={c}
                    type="button"
                    onClick={() => setCategory(c)}
                    className={cn(
                      "flex items-start gap-3 rounded-xl p-3 text-left ring-1 transition ring-inset",
                      category === c
                        ? "bg-emerald-50 ring-2 ring-emerald-500"
                        : "bg-white ring-slate-200 hover:ring-emerald-300",
                    )}
                  >
                    <span
                      className={cn(
                        "flex h-8 w-8 shrink-0 items-center justify-center rounded-lg",
                        category === c ? "bg-emerald-600 text-white" : "bg-slate-100 text-slate-500",
                      )}
                    >
                      <FontAwesomeIcon icon={CATEGORY_ICON[c]} className="h-3.5 w-3.5" />
                    </span>
                    <span>
                      <span className="block text-sm font-semibold text-slate-900">{REPORT_CATEGORY_LABEL[c]}</span>
                      <span className="block text-xs text-slate-500">{REPORT_CATEGORY_HINT[c]}</span>
                    </span>
                  </button>
                ))}
              </div>
            </div>

            <Field label="Uraian" required htmlFor="desc" hint={`${description.length} karakter`}>
              <Textarea
                id="desc"
                rows={5}
                value={description}
                onChange={(e) => setDescription(e.target.value)}
                placeholder="Jelaskan apa yang Anda lihat, kapan, dan di bagian mana…"
                required
              />
            </Field>

            <Field label="Foto (opsional)" hint="JPEG atau PNG. Hash foto ikut dicatat di blockchain.">
              <FileDrop file={photo} onChange={handlePhotoChange} accept="image/jpeg,image/png" hint="JPEG atau PNG · maks 10 MB" compact />
            </Field>

            <Field
              label="Kontak (opsional)"
              htmlFor="contact"
              hint="Hanya untuk tindak lanjut petugas. Tidak pernah masuk blockchain maupun respons API publik."
            >
              <Input id="contact" value={contact} onChange={(e) => setContact(e.target.value)} placeholder="No. HP atau email" />
            </Field>

            {error && (
              <Alert tone="danger" icon={faCircleExclamation}>
                {error}
              </Alert>
            )}

            <Button
              type="submit"
              size="lg"
              icon={faPaperPlane}
              loading={loading}
              disabled={!projectId || !description.trim()}
              className="w-full"
            >
              Kirim laporan
            </Button>
          </form>
        </Card>

        <div className="space-y-4">
          <Card className="p-6">
            <span className="flex h-10 w-10 items-center justify-center rounded-xl bg-slate-900 text-white">
              <FontAwesomeIcon icon={faUserSecret} className="h-4 w-4" />
            </span>
            <p className="mt-4 font-semibold text-slate-900">Privasi pelapor</p>
            <ul className="mt-3 space-y-2 text-sm text-slate-600">
              <li>• Tidak perlu akun atau login.</li>
              <li>• Kontak disimpan terpisah dan tidak dipublikasikan.</li>
              <li>• Yang dicatat on-chain hanya hash isi laporan & foto.</li>
              <li>• Dibatasi 5 laporan per menit per alamat IP untuk mencegah spam.</li>
            </ul>
          </Card>
          {projectId && (
            <Link
              href={`/projects/${projectId}`}
              className="flex items-center justify-between rounded-2xl border border-slate-200 bg-white p-4 text-sm font-medium text-slate-700 transition hover:border-emerald-300"
            >
              Lihat laporan lain untuk proyek ini
              <FontAwesomeIcon icon={faArrowRight} className="h-3 w-3 text-emerald-600" />
            </Link>
          )}
        </div>
      </div>
    </div>
  );
}
