import Link from "next/link";
import { APP_TAGLINE } from "@/lib/constants";
import { LogoFull } from "./Logo";

export function Footer() {
  return (
    <footer className="mt-20 border-t border-[#CBD5E1] bg-white">
      <div className="mx-auto grid max-w-7xl gap-10 px-4 py-12 sm:px-6 md:grid-cols-4 lg:px-8">
        <div className="md:col-span-2">
          <LogoFull />
          <p className="mt-3 max-w-md text-sm text-[#334155]">
            {APP_TAGLINE}. Setiap pengajuan pencairan diperiksa aturan otomatis secara deterministik sebelum bank mentransfer dana.
          </p>
          <p className="mt-3 max-w-md text-xs text-[#475569]">
            Menggunakan konsensus Proof-of-Authority kuorum mayoritas, tanda tangan Ed25519, dan sidik jari berkas SHA-256 pada buku besar append-only.
          </p>
        </div>
        <div>
          <p className="font-heading text-sm font-semibold text-[#0A1F3A]">Layanan Publik</p>
          <ul className="mt-3 space-y-2 text-sm text-[#334155]">
            <li>
              <Link className="inline-block py-1 hover:text-[#0F766E] hover:underline" href="/projects">
                Daftar Proyek Anggaran
              </Link>
            </li>
            <li>
              <Link className="inline-block py-1 hover:text-[#0F766E] hover:underline" href="/verify">
                Cek Keaslian Dokumen
              </Link>
            </li>
            <li>
              <Link className="inline-block py-1 hover:text-[#0F766E] hover:underline" href="/report">
                Kirim Laporan Warga
              </Link>
            </li>
          </ul>
        </div>
        <div>
          <p className="font-heading text-sm font-semibold text-[#0A1F3A]">Jaringan &amp; Pengawasan</p>
          <ul className="mt-3 space-y-2 text-sm text-[#334155]">
            <li>
              <Link className="inline-block py-1 hover:text-[#0F766E] hover:underline" href="/explorer">
                Live Explorer &amp; Verifikasi
              </Link>
            </li>
            <li>
              <Link className="inline-block py-1 hover:text-[#0F766E] hover:underline" href="/audit">
                Daftar Anomali &amp; Penolakan
              </Link>
            </li>
            <li>
              <Link className="inline-block py-1 hover:text-[#0F766E] hover:underline" href="/login">
                Masuk Petugas (Admin / Auditor)
              </Link>
            </li>
          </ul>
        </div>
      </div>
      <div className="border-t border-[#CBD5E1] bg-[#EEF1F4]/60 py-4 text-center text-xs font-medium text-[#475569]">
        Portal Transparansi Anggaran Publik · Transfer perbankan dijalankan melalui simulator mock bank (lingkungan uji)
      </div>
    </footer>
  );
}
