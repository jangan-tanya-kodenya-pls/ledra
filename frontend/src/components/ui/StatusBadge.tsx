"use client";

import {
  faBan,
  faCircleCheck,
  faCircleQuestion,
  faCircleXmark,
  faClock,
  faHourglassHalf,
  faPaperPlane,
  faShieldHalved,
  faSnowflake,
} from "@fortawesome/free-solid-svg-icons";
import { PAYMENT_STATUS_LABEL } from "@/lib/constants";
import { Badge, type Tone } from "./primitives";

const PAYMENT_STYLE: Record<string, { tone: Tone; icon: typeof faClock }> = {
  SUBMITTED: { tone: "amber", icon: faPaperPlane },
  AUTHORIZED: { tone: "amber", icon: faShieldHalved },
  PENDING: { tone: "amber", icon: faHourglassHalf },
  UNKNOWN: { tone: "amber", icon: faCircleQuestion },
  PAID: { tone: "emerald", icon: faCircleCheck },
  FAILED: { tone: "rose", icon: faCircleXmark },
  REJECTED: { tone: "rose", icon: faBan },
};

export function PaymentStatusBadge({ status }: { status: string }) {
  const s = PAYMENT_STYLE[status] ?? { tone: "slate" as Tone, icon: faClock };
  return (
    <Badge tone={s.tone} icon={s.icon}>
      {PAYMENT_STATUS_LABEL[status] ?? status}
    </Badge>
  );
}

export function ReceiptBadge({ status }: { status: string | undefined }) {
  if (status === "ACCEPTED") {
    return (
      <Badge tone="emerald" icon={faCircleCheck}>
        Disetujui Aturan
      </Badge>
    );
  }
  if (status === "REJECTED") {
    return (
      <Badge tone="rose" icon={faBan}>
        Ditolak Aturan
      </Badge>
    );
  }
  return (
    <Badge tone="amber" icon={faClock}>
      Menunggu Pengesahan
    </Badge>
  );
}

export function FrozenBadge() {
  return (
    <Badge tone="rose" icon={faSnowflake}>
      Proyek Dibekukan
    </Badge>
  );
}
