"use client";

import { useState } from "react";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import {
  faBan,
  faCircleCheck,
  faCircleExclamation,
  faClock,
  faCommentDots,
  faHammer,
  faPaperPlane,
  faScaleUnbalanced,
} from "@fortawesome/free-solid-svg-icons";
import { ApiError, reportsApi } from "@/lib/api";
import type { CitizenReportCreateResponse } from "@/lib/types";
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
import { Button, Field, Input, Textarea } from "@/components/ui/primitives";
import { Alert, Hash, ReasonList } from "@/components/ui/feedback";
import { FileDrop } from "@/components/ui/FileDrop";

const CATEGORY_ICON = {
  QUALITY: faHammer,
  DELAY: faClock,
  FRAUD: faScaleUnbalanced,
  OTHER: faCommentDots,
} as const;

export function InlineReportForm({
  projectId,
  onSubmitted,
}: {
  projectId: string;
  onSubmitted?: () => void;
}) {
  const [category, setCategory] = useState<string>("QUALITY");
  const [description, setDescription] = useState("");
  const [contact, setContact] = useState("");
  const [photo, setPhoto] = useState<File | null>(null);
  const [loading, setLoading] = useState(false);
  const [result, setResult] = useState<CitizenReportCreateResponse | null>(null);
  const [error, setError] = useState<string | null>(null);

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
    if (!description.trim()) return;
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
      setDescription("");
      setContact("");
      setPhoto(null);
      onSubmitted?.();
    } catch (err) {
      setError(err instanceof ApiError ? describeCode(err.code) : String(err));
    } finally {
      setLoading(false);
    }
  };

  return (
    <form onSubmit={submit} className="space-y-4">
      <div>
        <p className="mb-1.5 text-sm font-semibold text-[#0F172A]">
          Kategori Laporan <span className="text-[#991B1B]">*</span>
        </p>
        <div className="grid gap-2 sm:grid-cols-2">
          {REPORT_CATEGORIES.map((c) => (
            <button
              key={c}
              type="button"
              onClick={() => setCategory(c)}
              className={cn(
                "flex min-h-[44px] cursor-pointer items-start gap-2.5 rounded-lg border p-3 text-left transition-colors",
                category === c
                  ? "border-[#0369A1] bg-[#EFF6FF]"
                  : "border-[#CBD5E1] bg-white hover:bg-[#EEF1F4]/60",
              )}
            >
              <FontAwesomeIcon
                icon={CATEGORY_ICON[c]}
                className={cn("mt-0.5 h-4 w-4 shrink-0", category === c ? "text-[#0369A1]" : "text-[#475569]")}
              />
              <div>
                <span className="block text-sm font-semibold text-[#0F172A]">{REPORT_CATEGORY_LABEL[c]}</span>
                <span className="block text-xs text-[#475569]">{REPORT_CATEGORY_HINT[c]}</span>
              </div>
            </button>
          ))}
        </div>
      </div>

      <Field label="Uraian Temuan Lapangan" required htmlFor={`inline-desc-${projectId}`}>
        <Textarea
          id={`inline-desc-${projectId}`}
          rows={3}
          value={description}
          onChange={(e) => setDescription(e.target.value)}
          placeholder="Jelaskan kondisi lapangan yang Anda lihat…"
          required
        />
      </Field>

      <div className="grid gap-4 sm:grid-cols-2">
        <Field
          label="Kontak Pelapor (Opsional)"
          htmlFor={`inline-contact-${projectId}`}
          hint="Kontak hanya untuk tindak lanjut petugas, tidak pernah dipublikasikan."
        >
          <Input
            id={`inline-contact-${projectId}`}
            value={contact}
            onChange={(e) => setContact(e.target.value)}
            placeholder="No. HP atau email"
          />
        </Field>
        <Field label="Foto Bukti (Opsional)" hint="Hanya JPEG atau PNG, maks 10 MB.">
          <FileDrop
            file={photo}
            onChange={handlePhotoChange}
            accept="image/jpeg,image/png"
            hint="JPEG / PNG · maks 10 MB"
            compact
          />
        </Field>
      </div>

      {error && (
        <Alert tone="danger" icon={faCircleExclamation}>
          {error}
        </Alert>
      )}

      {result && (
        result.status === "REJECTED" ? (
          <Alert tone="danger" icon={faBan} title="Laporan ditolak aturan sistem">
            <ReasonList codes={result.reasons} className="mt-2" />
          </Alert>
        ) : (
          <Alert
            tone="success"
            icon={faCircleCheck}
            title={
              result.status === "SUBMITTED"
                ? "Laporan diterima & menunggu blok berikutnya"
                : `Laporan tercatat permanen di Blok #${result.block_height}`
            }
          >
            {result.tx_hash && (
              <p className="mt-1 text-xs">
                Transaksi: <Hash value={result.tx_hash} href={`/explorer/tx/${result.tx_hash}`} head={8} tail={6} />
              </p>
            )}
          </Alert>
        )
      )}

      <Button type="submit" icon={faPaperPlane} loading={loading} disabled={!description.trim()}>
        Kirim Laporan Warga
      </Button>
    </form>
  );
}
