import Link from "next/link";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import { faCubes, faFileShield, faLock, faScaleBalanced } from "@fortawesome/free-solid-svg-icons";
import { APP_NAME, APP_TAGLINE } from "@/lib/constants";
import { Logo } from "./Logo";

export function Footer() {
  return (
    <footer className="mt-20 border-t border-slate-200 bg-white">
      <div className="mx-auto grid max-w-7xl gap-10 px-4 py-12 sm:px-6 md:grid-cols-4 lg:px-8">
        <div className="md:col-span-2">
          <div className="flex items-center gap-2.5">
            <Logo />
            <span className="text-base font-bold text-slate-900">{APP_NAME}</span>
          </div>
          <p className="mt-3 max-w-md text-sm text-slate-600">{APP_TAGLINE}. Setiap pengajuan pencairan divalidasi smart contract secara deterministik dan tercatat permanen di ledger append-only.</p>
          <div className="mt-5 flex flex-wrap gap-2 text-xs text-slate-600">
            {[
              { icon: faLock, label: "Ed25519 + SHA-256" },
              { icon: faCubes, label: "PoA multi-validator" },
              { icon: faScaleBalanced, label: "14 aturan smart contract" },
              { icon: faFileShield, label: "Ledger append-only" },
            ].map((b) => (
              <span key={b.label} className="inline-flex items-center gap-1.5 rounded-full bg-slate-100 px-2.5 py-1">
                <FontAwesomeIcon icon={b.icon} className="h-3 w-3 text-emerald-600" />
                {b.label}
              </span>
            ))}
          </div>
        </div>
        <div>
          <p className="text-sm font-semibold text-slate-900">Publik</p>
          <ul className="mt-3 space-y-2 text-sm text-slate-600">
            <li><Link className="hover:text-emerald-700" href="/projects">Daftar Proyek</Link></li>
            <li><Link className="hover:text-emerald-700" href="/verify">Verifikasi Dokumen</Link></li>
            <li><Link className="hover:text-emerald-700" href="/report">Laporan Warga</Link></li>
          </ul>
        </div>
        <div>
          <p className="text-sm font-semibold text-slate-900">Blockchain</p>
          <ul className="mt-3 space-y-2 text-sm text-slate-600">
            <li><Link className="hover:text-emerald-700" href="/explorer">Block Explorer</Link></li>
            <li><Link className="hover:text-emerald-700" href="/explorer#nodes">Status Node</Link></li>
            <li><Link className="hover:text-emerald-700" href="/audit">Audit Trail</Link></li>
          </ul>
        </div>
      </div>
      <div className="border-t border-slate-100 py-5 text-center text-xs text-slate-500">
        Prototype hackathon · Data bank menggunakan simulator (mock bank)
      </div>
    </footer>
  );
}
