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

const PAYMENT_STYLE: Record<string, { tone: Tone; icon: typeof faClock; pulse?: boolean }> = {
  SUBMITTED: { tone: "slate", icon: faPaperPlane, pulse: true },
  AUTHORIZED: { tone: "sky", icon: faShieldHalved, pulse: true },
  PENDING: { tone: "amber", icon: faHourglassHalf, pulse: true },
  UNKNOWN: { tone: "violet", icon: faCircleQuestion, pulse: true },
  PAID: { tone: "emerald", icon: faCircleCheck },
  FAILED: { tone: "rose", icon: faCircleXmark },
  REJECTED: { tone: "rose", icon: faBan },
};

export function PaymentStatusBadge({ status }: { status: string }) {
  const s = PAYMENT_STYLE[status] ?? { tone: "slate" as Tone, icon: faClock };
  return (
    <Badge tone={s.tone} icon={s.pulse ? undefined : s.icon} pulse={s.pulse}>
      {PAYMENT_STATUS_LABEL[status] ?? status}
    </Badge>
  );
}

export function ReceiptBadge({ status }: { status: string | undefined }) {
  if (status === "ACCEPTED")
    return (
      <Badge tone="emerald" icon={faCircleCheck}>
        Diterima
      </Badge>
    );
  if (status === "REJECTED")
    return (
      <Badge tone="rose" icon={faBan}>
        Ditolak
      </Badge>
    );
  return (
    <Badge tone="slate" pulse>
      Menunggu
    </Badge>
  );
}

export function FrozenBadge() {
  return (
    <Badge tone="sky" icon={faSnowflake}>
      Dibekukan
    </Badge>
  );
}
