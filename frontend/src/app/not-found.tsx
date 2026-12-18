import Link from "next/link";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import { faCompass, faHouse } from "@fortawesome/free-solid-svg-icons";

export default function NotFound() {
  return (
    <div className="mx-auto flex max-w-lg flex-col items-center px-4 py-24 text-center">
      <span className="flex h-16 w-16 items-center justify-center rounded-xl border border-[#CBD5E1] bg-white text-[#475569]">
        <FontAwesomeIcon icon={faCompass} className="h-7 w-7" />
      </span>
      <p className="mt-6 font-mono text-sm font-semibold text-[#0F766E]">404</p>
      <h1 className="font-heading mt-2 text-2xl font-bold text-[#0A1F3A]">Halaman Tidak Ditemukan</h1>
      <p className="mt-2 text-base text-[#334155]">Alamat yang Anda buka tidak tersedia atau telah dipindahkan.</p>
      <Link
        href="/"
        className="mt-8 inline-flex min-h-[44px] cursor-pointer items-center gap-2 rounded-lg bg-[#0F766E] px-5 py-2.5 text-sm font-semibold text-white transition-colors hover:bg-[#115E59] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[#0F766E] focus-visible:ring-offset-2"
      >
        <FontAwesomeIcon icon={faHouse} className="h-3.5 w-3.5" />
        Kembali ke Beranda
      </Link>
    </div>
  );
}
