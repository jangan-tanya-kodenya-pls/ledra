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
  faCommentDots,
  faHammer,
  faPaperPlane,
  faScaleUnbalanced,
  faUserSecret,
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
import { trackTransaction } from "@/lib/txTracker";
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
  const projectId = selectedProject || (list.length === 1 ? list[0].project_id : "");

  const handlePhotoChange = (nextPhoto: File | null) => {
    if (!nextPhoto) {
      setError(null);
      setPhoto(null);
      return;
    }
    if (nextPhoto.size === 0) {
      setError("Berkas foto kosong.");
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
        setError("Berkas foto kosong.");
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
      if (r.tx_hash) {
        trackTransaction(r.tx_hash, {
          type: "CITIZEN_REPORT_FILED",
          label: "Laporan Warga",
        });
      }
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
              "border-b p-8 text-center",
              rejected
                ? "border-[#FECACA] bg-[#FEF2F2] text-[#991B1B]"
                : "border-[#A7F3D0] bg-[#ECFDF5] text-[#065F46]",
            )}
          >
            <span className="mx-auto flex h-14 w-14 items-center justify-center rounded-full bg-white">
              <FontAwesomeIcon icon={rejected ? faBan : faCircleCheck} className="h-7 w-7" />
            </span>
            <h1 className="font-heading mt-4 text-2xl font-bold">
              {rejected ? "Laporan Ditolak Aturan Sistem" : "Laporan Pengawasan Tercatat"}
            </h1>
            <p className="mt-1 text-sm">
              {result.status === "SUBMITTED"
                ? "Bukti laporan sedang menunggu masuk ke blok berikutnya."
                : rejected
                  ? `Transaksi ditolak pada Blok #${result.block_height} dan tetap tercatat sebagai jejak audit.`
                  : `Bukti laporan tercatat permanen di Blok #${result.block_height}.`}
            </p>
          </div>
          <dl className="space-y-4 p-6 text-sm">
            {rejected && result.reasons.length > 0 && (
              <div>
                <dt className="mb-2 text-xs font-semibold tracking-wide text-[#475569] uppercase">Alasan Penolakan</dt>
                <dd>
                  <ReasonList codes={result.reasons} />
                </dd>
              </div>
            )}
            <div>
              <dt className="text-xs font-semibold tracking-wide text-[#475569] uppercase">ID Laporan</dt>
              <dd className="mt-1 font-mono text-[#0F172A]">{result.report_id}</dd>
            </div>
            <div>
              <dt className="text-xs font-semibold tracking-wide text-[#475569] uppercase">Sidik Jari Isi Laporan</dt>
              <dd className="mt-1">
                <Hash value={result.content_hash} full />
              </dd>
            </div>
            <div>
              <dt className="text-xs font-semibold tracking-wide text-[#475569] uppercase">Bukti Transaksi Jaringan</dt>
              <dd className="mt-1">
                <Hash value={result.tx_hash} href={`/explorer/tx/${result.tx_hash}`} full />
              </dd>
            </div>
            <p className="rounded-lg border border-[#CBD5E1] bg-[#F7F6F2] p-3 text-xs text-[#334155]">
              Simpan ID &amp; sidik jari ini sebagai bukti pengawasan bahwa isi laporan tidak pernah diubah.
            </p>
          </dl>
          <div className="flex flex-wrap justify-end gap-2 border-t border-[#CBD5E1] p-4">
            <Button variant="secondary" onClick={reset}>
              Kirim Laporan Lain
            </Button>
            <ButtonLink href={`/projects/${result.project_id}`} iconRight={faArrowRight}>
              Lihat Halaman Proyek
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
        title="Laporan Pengawasan Warga"
        description="Laporkan kondisi proyek di lingkungan Anda. Tanpa login, dan sidik jari laporan dicatat permanen agar tidak dapat dihapus."
      />

      <div className="grid gap-6 lg:grid-cols-[1.6fr_1fr]">
        <Card className="p-6">
          <form onSubmit={submit} className="space-y-5">
            <Field label="Proyek yang Dilaporkan" required htmlFor="project">
              <Select id="project" value={projectId} onChange={(e) => setProjectId(e.target.value)} required>
                <option value="">{projects.loading ? "Memuat daftar proyek…" : "Pilih proyek"}</option>
                {list.map((p) => (
                  <option key={p.project_id} value={p.project_id}>
                    {p.code} · {p.name}
                  </option>
                ))}
              </Select>
            </Field>

            <div>
              <p className="mb-1.5 text-sm font-semibold text-[#0F172A]">
                Kategori Temuan <span className="text-[#991B1B]">*</span>
              </p>
              <div className="grid gap-2.5 sm:grid-cols-2">
                {REPORT_CATEGORIES.map((c) => (
                  <button
                    key={c}
                    type="button"
                    onClick={() => setCategory(c)}
                    className={cn(
                      "flex min-h-[44px] cursor-pointer items-start gap-3 rounded-xl border p-3.5 text-left transition-colors",
                      category === c
                        ? "border-[#0369A1] bg-[#EFF6FF]"
                        : "border-[#CBD5E1] bg-white hover:bg-[#EEF1F4]/60",
                    )}
                  >
                    <span
                      className={cn(
                        "flex h-8 w-8 shrink-0 items-center justify-center rounded-lg",
                        category === c ? "bg-[#0369A1] text-white" : "bg-[#EEF1F4] text-[#475569]",
                      )}
                    >
                      <FontAwesomeIcon icon={CATEGORY_ICON[c]} className="h-3.5 w-3.5" />
                    </span>
                    <span>
                      <span className="block text-sm font-semibold text-[#0F172A]">{REPORT_CATEGORY_LABEL[c]}</span>
                      <span className="block text-xs text-[#475569]">{REPORT_CATEGORY_HINT[c]}</span>
                    </span>
                  </button>
                ))}
              </div>
            </div>

            <Field label="Uraian Kondisi Lapangan" required htmlFor="desc" hint={`${description.length} karakter`}>
              <Textarea
                id="desc"
                rows={5}
                value={description}
                onChange={(e) => setDescription(e.target.value)}
                placeholder="Jelaskan apa yang Anda lihat, kapan, dan di bagian lokasi mana…"
                required
              />
            </Field>

            <Field label="Foto Bukti (Opsional)" hint="Hanya format JPEG atau PNG, maks 10 MB. Sidik jari foto ikut dicatat.">
              <FileDrop
                file={photo}
                onChange={handlePhotoChange}
                accept="image/jpeg,image/png"
                hint="JPEG atau PNG · maks 10 MB"
                compact
              />
            </Field>

            <Field
              label="Kontak Pelapor (Opsional)"
              htmlFor="contact"
              hint="Kontak hanya untuk tindak lanjut petugas, tidak pernah dipublikasikan."
            >
              <Input
                id="contact"
                value={contact}
                onChange={(e) => setContact(e.target.value)}
                placeholder="No. HP atau alamat email"
              />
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
              Kirim Laporan Warga
            </Button>
          </form>
        </Card>

        <div className="space-y-4">
          <Card className="p-6">
            <span className="flex h-10 w-10 items-center justify-center rounded-lg border border-[#BFDBFE] bg-[#EFF6FF] text-[#0369A1]">
              <FontAwesomeIcon icon={faUserSecret} className="h-4 w-4" />
            </span>
            <p className="font-heading mt-4 font-bold text-[#0F172A]">Perlindungan Privasi Pelapor</p>
            <ul className="mt-3 space-y-2 text-sm text-[#334155]">
              <li>• Tidak perlu membuat akun atau masuk ke sistem.</li>
              <li>• Kontak pelapor disimpan terpisah dan tidak pernah dikembalikan API publik.</li>
              <li>• Yang dicatat ke jaringan hanya sidik jari (hash) isi laporan &amp; foto.</li>
              <li>• Dibatasi 5 laporan per menit per alamat IP untuk mencegah spam.</li>
            </ul>
          </Card>
          {projectId && (
            <Link
              href={`/projects/${projectId}`}
              className="flex min-h-[44px] cursor-pointer items-center justify-between rounded-xl border border-[#CBD5E1] bg-white p-4 text-sm font-semibold text-[#0F172A] transition-colors hover:border-[#0369A1] hover:text-[#0369A1]"
            >
              Lihat Laporan Lain untuk Proyek Ini
              <FontAwesomeIcon icon={faArrowRight} className="h-3.5 w-3.5 text-[#0369A1]" />
            </Link>
          )}
        </div>
      </div>
    </div>
  );
}
