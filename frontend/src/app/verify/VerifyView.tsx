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
      setError("File kosong tidak dapat diverifikasi.");
      return;
    }
    if (f && f.size > MAX_UPLOAD_BYTES) {
      selectFile(null);
      setError(`Ukuran file melebihi batas maksimal ${MAX_UPLOAD_MB} MB.`);
      return;
    }
    selectFile(f);
    setError(null);
  };

  const verify = async () => {
    if (!file) return;
    if (file.size === 0) {
      setError("File kosong tidak dapat diverifikasi.");
      return;
    }
    if (file.size > MAX_UPLOAD_BYTES) {
      setError(`Ukuran file melebihi batas maksimal ${MAX_UPLOAD_MB} MB.`);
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
        description="Unggah salinan invoice, laporan, foto, atau BAST. Sistem menghitung SHA-256 lalu mencocokkannya dengan hash yang terkunci di blockchain."
      />

      <div className="grid gap-6 lg:grid-cols-[1.3fr_1fr]">
        <Card className="p-6">
          <FileDrop file={file} onChange={setFile} />
          {file && (
            <div className="mt-4 rounded-xl bg-slate-50 p-4">
              <p className="flex items-center gap-2 text-xs font-semibold tracking-wide text-slate-500 uppercase">
                <FontAwesomeIcon icon={faFingerprint} className="h-3.5 w-3.5" />
                Sidik jari SHA-256 (dihitung di browser Anda)
              </p>
              <p className="mt-2 font-mono text-sm break-all text-slate-800">{localHash ?? "menghitung…"}</p>
            </div>
          )}
          <div className="mt-5 flex gap-2">
            <Button size="lg" icon={faShieldHalved} loading={loading} disabled={!file} onClick={verify} className="flex-1">
              Verifikasi di blockchain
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
              <p className="font-semibold text-slate-900">Bagaimana cara kerjanya?</p>
              <ol className="mt-4 space-y-4 text-sm text-slate-600">
                {[
                  "Saat admin mengunggah dokumen, hash SHA-256-nya dicatat di blockchain (DOCUMENT_REGISTERED).",
                  "Perubahan 1 byte saja pada file menghasilkan hash yang sama sekali berbeda.",
                  "Jika hash file Anda terdaftar, berarti file identik dengan yang diajukan untuk pencairan.",
                ].map((t, i) => (
                  <li key={i} className="flex gap-3">
                    <span className="flex h-6 w-6 shrink-0 items-center justify-center rounded-full bg-emerald-100 text-xs font-bold text-emerald-700">
                      {i + 1}
                    </span>
                    {t}
                  </li>
                ))}
              </ol>
            </Card>
          )}

          {result?.registered && (
            <Card className="fade-in overflow-hidden border-emerald-200">
              <div className="bg-gradient-to-br from-emerald-500 to-teal-600 p-6 text-white">
                <FontAwesomeIcon icon={faCircleCheck} className="h-10 w-10" />
                <p className="mt-3 text-xl font-bold">Dokumen asli</p>
                <p className="mt-1 text-sm text-emerald-50">Hash cocok dengan catatan di blockchain.</p>
              </div>
              <dl className="grid grid-cols-2 gap-4 p-6">
                <KeyValue label="Jenis">{DOC_TYPE_LABEL[result.doc_type ?? ""] ?? result.doc_type}</KeyValue>
                <KeyValue label="Termin">{result.milestone_id}</KeyValue>
                <KeyValue label="Proyek" className="col-span-2">
                  <Link href={`/projects/${result.project_id}`} className="font-medium text-emerald-700 hover:underline">
                    {project?.name ?? "Buka proyek"} <FontAwesomeIcon icon={faArrowRight} className="ml-1 h-3 w-3" />
                  </Link>
                </KeyValue>
                <KeyValue label="Block">
                  <Link href={`/explorer/blocks/${result.block_height}`} className="font-mono text-emerald-700 hover:underline">
                    #{result.block_height}
                  </Link>
                </KeyValue>
                <KeyValue label="Transaksi">
                  <Hash value={result.tx_hash} href={`/explorer/tx/${result.tx_hash}`} head={6} tail={4} />
                </KeyValue>
              </dl>
            </Card>
          )}

          {result && !result.registered && (
            <Card className="fade-in overflow-hidden border-amber-200">
              <div className="bg-gradient-to-br from-amber-400 to-orange-500 p-6 text-white">
                <FontAwesomeIcon icon={faTriangleExclamation} className="h-10 w-10" />
                <p className="mt-3 text-xl font-bold">Tidak terdaftar</p>
                <p className="mt-1 text-sm text-amber-50">Hash file ini tidak ditemukan di blockchain.</p>
              </div>
              <div className="space-y-3 p-6 text-sm text-slate-600">
                <div>
                  <p className="text-xs font-semibold tracking-wide text-slate-500 uppercase">SHA-256 (server)</p>
                  <div className="mt-1">
                    <Hash value={result.sha256} full />
                  </div>
                </div>
                <p>
                  Kemungkinan file telah diubah, berbeda versi, atau memang belum pernah didaftarkan. Bandingkan dengan
                  dokumen di halaman proyek terkait.
                </p>
              </div>
            </Card>
          )}
        </div>
      </div>
    </div>
  );
}
