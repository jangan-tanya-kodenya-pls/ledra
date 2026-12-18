"use client";

import { useState } from "react";
import Link from "next/link";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import {
  faArrowRight,
  faCircleCheck,
  faCircleExclamation,
  faFileCircleCheck,
  faFingerprint,
  faRotateLeft,
  faShieldHalved,
  faTriangleExclamation,
} from "@fortawesome/free-solid-svg-icons";
import { ApiError, documentsApi, projectsApi } from "@/lib/api";
import { useHashedFile } from "@/hooks/useApi";
import type { Project, VerifyDocumentResult } from "@/lib/types";
import { DOC_TYPE_LABEL, MAX_UPLOAD_BYTES, MAX_UPLOAD_MB, describeCode } from "@/lib/constants";
import { Button, Card, KeyValue, PageHeader } from "@/components/ui/primitives";
import { Alert, Hash } from "@/components/ui/feedback";
import { FileDrop } from "@/components/ui/FileDrop";

export function VerifyView() {
  const { file, hash: localHash, setFile: selectFile } = useHashedFile();
  const [loading, setLoading] = useState(false);
  const [result, setResult] = useState<VerifyDocumentResult | null>(null);
  const [project, setProject] = useState<Project | null>(null);
  const [error, setError] = useState<string | null>(null);

  const setFile = (f: File | null) => {
    setResult(null);
    setProject(null);
    if (f && f.size === 0) {
      selectFile(null);
      setError("Berkas kosong tidak dapat diverifikasi.");
      return;
    }
    if (f && f.size > MAX_UPLOAD_BYTES) {
      selectFile(null);
      setError(`Ukuran berkas melebihi batas maksimal ${MAX_UPLOAD_MB} MB.`);
      return;
    }
    selectFile(f);
    setError(null);
  };

  const verify = async () => {
    if (!file) return;
    if (file.size === 0) {
      setError("Berkas kosong tidak dapat diverifikasi.");
      return;
    }
    if (file.size > MAX_UPLOAD_BYTES) {
      setError(`Ukuran berkas melebihi batas maksimal ${MAX_UPLOAD_MB} MB.`);
      return;
    }
    setLoading(true);
    setError(null);
    try {
      const r = await documentsApi.verify(file);
      setResult(r);
      if (r.registered && r.project_id) {
        projectsApi.get(r.project_id).then(setProject).catch(() => {});
      }
    } catch (e) {
      setError(e instanceof ApiError ? describeCode(e.code) : String(e));
    } finally {
      setLoading(false);
    }
  };

  return (
    <div className="mx-auto max-w-4xl px-4 py-10 sm:px-6 lg:px-8">
      <PageHeader
        icon={faFileCircleCheck}
        title="Verifikasi Keaslian Dokumen"
        description="Unggah salinan berkas proyek. Sistem menghitung sidik jari SHA-256 berkas dan mencocokkannya dengan catatan resmi di jaringan."
      />

      <div className="grid gap-6 lg:grid-cols-[1.3fr_1fr]">
        <Card className="p-6">
          <FileDrop
            file={file}
            onChange={setFile}
            hint="Seret berkas PDF, JPG, atau PNG ke sini untuk mencocokkan sidik jari digitalnya dengan catatan resmi (maks 10 MB)"
          />
          {file && (
            <div className="mt-4 rounded-xl border border-[#CBD5E1] bg-[#F7F6F2] p-4">
              <p className="flex items-center gap-2 text-xs font-semibold tracking-wide text-[#475569] uppercase">
                <FontAwesomeIcon icon={faFingerprint} className="h-3.5 w-3.5 text-[#0F766E]" />
                Sidik Jari SHA-256 (dihitung di peramban Anda)
              </p>
              <p className="mt-2 font-mono text-sm break-all text-[#0A1F3A]">{localHash ?? "menghitung…"}</p>
            </div>
          )}
          <div className="mt-5 flex gap-2">
            <Button size="lg" icon={faShieldHalved} loading={loading} disabled={!file} onClick={verify} className="flex-1">
              Periksa Keaslian Berkas
            </Button>
            {file && (
              <Button size="lg" variant="secondary" icon={faRotateLeft} onClick={() => setFile(null)}>
                Ulang
              </Button>
            )}
          </div>
          {error && (
            <Alert tone="danger" icon={faCircleExclamation} className="mt-4">
              {error}
            </Alert>
          )}
        </Card>

        <div className="space-y-4">
          {!result && (
            <Card className="p-6">
              <p className="font-heading font-bold text-[#0A1F3A]">Cara Kerja Pemeriksaan</p>
              <ol className="mt-3 divide-y divide-[#CBD5E1] text-sm text-[#334155]">
                {[
                  "Saat petugas mendaftarkan dokumen resmi, sidik jari SHA-256 berkas dikunci permanen di jaringan node.",
                  "Perubahan 1 byte saja pada berkas akan menghasilkan sidik jari yang sama sekali berbeda.",
                  "Berkas tidak disimpan oleh fitur pemeriksaan ini; hanya sidik jari yang dicocokkan.",
                ].map((t, i) => (
                  <li key={i} className="flex gap-3 py-3.5 first:pt-1 last:pb-0">
                    <span className="font-mono text-xs font-bold text-[#0F766E] tabular-nums pt-0.5">
                      0{i + 1}
                    </span>
                    <span>{t}</span>
                  </li>
                ))}
              </ol>
            </Card>
          )}

          {result?.registered && (
            <Card className="fade-in overflow-hidden border-[#A7F3D0]">
              <div className="border-b border-[#A7F3D0] bg-[#ECFDF5] p-6 text-[#065F46]">
                <FontAwesomeIcon icon={faCircleCheck} className="h-9 w-9" />
                <p className="font-heading mt-3 text-xl font-bold">Dokumen Terverifikasi Asli</p>
                <p className="mt-1 text-sm">Sidik jari berkas cocok persis dengan catatan resmi di jaringan.</p>
              </div>
              <dl className="grid grid-cols-2 gap-4 p-6">
                <KeyValue label="Jenis Dokumen">{DOC_TYPE_LABEL[result.doc_type ?? ""] ?? result.doc_type}</KeyValue>
                <KeyValue label="Tahapan">{result.milestone_id}</KeyValue>
                <KeyValue label="SHA-256" className="col-span-2">
                  <Hash value={result.sha256} full />
                </KeyValue>
                <KeyValue label="Proyek Terkait" className="col-span-2">
                  <Link href={`/projects/${result.project_id}`} className="font-semibold text-[#0F766E] hover:underline">
                    {project?.name ?? result.project_id} <FontAwesomeIcon icon={faArrowRight} className="ml-1 h-3 w-3" />
                  </Link>
                </KeyValue>
                <KeyValue label="Tercatat di Blok">
                  <Link href={`/explorer/blocks/${result.block_height}`} className="font-mono font-semibold text-[#0F766E] hover:underline">
                    #{result.block_height}
                  </Link>
                </KeyValue>
                <KeyValue label="Transaksi Explorer">
                  <Hash value={result.tx_hash} href={`/explorer/tx/${result.tx_hash}`} head={6} tail={4} />
                </KeyValue>
              </dl>
            </Card>
          )}

          {result && !result.registered && (
            <Card className="fade-in overflow-hidden border-[#FDE68A]">
              <div className="border-b border-[#FDE68A] bg-[#FFFBEB] p-6 text-[#92400E]">
                <FontAwesomeIcon icon={faTriangleExclamation} className="h-9 w-9" />
                <p className="font-heading mt-3 text-xl font-bold">Tidak Terdaftar</p>
                <p className="mt-1 text-sm">Berkas ini tidak cocok dengan dokumen resmi yang pernah didaftarkan.</p>
              </div>
              <div className="space-y-3 p-6 text-sm text-[#334155]">
                <div>
                  <p className="text-xs font-semibold tracking-wide text-[#475569] uppercase">
                    SHA-256 (dihitung server)
                  </p>
                  <div className="mt-1">
                    <Hash value={result.sha256} full />
                  </div>
                </div>
                <p>
                  Kemungkinan berkas telah dimodifikasi, berbeda versi, atau belum pernah didaftarkan oleh petugas instansi.
                </p>
              </div>
            </Card>
          )}
        </div>
      </div>
    </div>
  );
}
