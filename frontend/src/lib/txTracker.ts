export interface TrackedTransaction {
  hash: string;
  type?: string;
  label?: string;
  addedAt: number;
}

const TRACKED_TX_KEY = "ja.tracked-txs";
export const TRACKED_TX_EVENT = "ja-tracked-tx-change";
const MAX_TRACKED = 15;

export function readTrackedTransactions(): TrackedTransaction[] {
  if (typeof window === "undefined") return [];
  try {
    const raw = window.sessionStorage.getItem(TRACKED_TX_KEY);
    if (!raw) return [];
    const parsed = JSON.parse(raw);
    if (!Array.isArray(parsed)) return [];
    return parsed.filter((item): item is TrackedTransaction => Boolean(item && typeof item.hash === "string"));
  } catch {
    return [];
  }
}

function writeTracked(items: TrackedTransaction[]): void {
  if (typeof window === "undefined") return;
  try {
    window.sessionStorage.setItem(TRACKED_TX_KEY, JSON.stringify(items.slice(0, MAX_TRACKED)));
    window.dispatchEvent(new Event(TRACKED_TX_EVENT));
  } catch {
    // Ignore storage quota / private mode issues.
  }
}

/** Records a transaction hash in sessionStorage so the Live Explorer Conveyor Belt can watch it. */
export function trackTransaction(hash: string, meta?: { type?: string; label?: string }): void {
  const clean = hash.trim().toLowerCase();
  if (!clean) return;
  const existing = readTrackedTransactions().filter((t) => t.hash !== clean);
  writeTracked([{ hash: clean, type: meta?.type, label: meta?.label, addedAt: Date.now() }, ...existing]);
}

export function untrackTransaction(hash: string): void {
  const clean = hash.trim().toLowerCase();
  writeTracked(readTrackedTransactions().filter((t) => t.hash !== clean));
}
