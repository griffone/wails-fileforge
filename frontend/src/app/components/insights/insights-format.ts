import { formatBytes } from '../../utils/format';

/** Direction of a period-over-period delta. */
export type DeltaDirection = 'up' | 'down' | 'flat';

/** Percent changes are relative; success-rate changes are percentage points. */
export type DeltaUnit = 'percent' | 'points';

export interface FormattedDelta {
  direction: DeltaDirection;
  /** Unsigned magnitude with its unit, e.g. `12.4%` or `2.5 pts`. */
  amount: string;
  /** Signed magnitude for display, e.g. `+12.4%` or `-2.5 pts`. */
  signed: string;
  unit: DeltaUnit;
}

function stripTrailingZero(value: string): string {
  return value.endsWith('.0') ? value.slice(0, -2) : value;
}

/**
 * Renders a 0..1 rate as a percentage. Out-of-range and non-finite inputs are
 * clamped or replaced so a broken payload never prints `NaN%`.
 */
export function formatPercent(rate: number, decimals = 1): string {
  if (!Number.isFinite(rate)) {
    return '—';
  }

  const clamped = Math.min(1, Math.max(0, rate));
  return `${stripTrailingZero((clamped * 100).toFixed(decimals))}%`;
}

/**
 * Renders a signed relative change. Percent values are already scaled to 100
 * by the backend; points are the difference between two success rates.
 */
export function formatDelta(
  value: number,
  unit: DeltaUnit = 'percent',
): FormattedDelta {
  const suffix = unit === 'points' ? ' pts' : '%';
  if (!Number.isFinite(value)) {
    return {
      direction: 'flat',
      amount: `0${suffix}`,
      signed: `0${suffix}`,
      unit,
    };
  }

  const rounded = Math.round(Math.abs(value) * 10) / 10;
  const direction: DeltaDirection =
    rounded === 0 ? 'flat' : value > 0 ? 'up' : 'down';
  const magnitude = stripTrailingZero(rounded.toFixed(1));
  const amount = `${magnitude}${suffix}`;
  const signed =
    direction === 'up' ? `+${amount}` : direction === 'down' ? `-${amount}` : amount;

  return { direction, amount, signed, unit };
}

/** Human duration for percentiles and saved time; `—` for unknown values. */
export function formatDurationMs(milliseconds: number): string {
  if (!Number.isFinite(milliseconds) || milliseconds <= 0) {
    return '—';
  }

  if (milliseconds < 1000) {
    return `${Math.round(milliseconds)} ms`;
  }

  const seconds = milliseconds / 1000;
  if (seconds < 60) {
    return `${stripTrailingZero(seconds < 10 ? seconds.toFixed(1) : String(Math.round(seconds)))} s`;
  }

  const minutes = seconds / 60;
  if (minutes < 60) {
    return `${stripTrailingZero(minutes < 10 ? minutes.toFixed(1) : String(Math.round(minutes)))} min`;
  }

  const hours = minutes / 60;
  return `${stripTrailingZero(hours < 10 ? hours.toFixed(1) : String(Math.round(hours)))} h`;
}

/** Byte size with a sign, reusing the shared binary formatter for the value. */
export function humanizeBytes(bytes: number): string {
  if (!Number.isFinite(bytes)) {
    return '—';
  }
  if (bytes < 0) {
    return `-${formatBytes(Math.abs(bytes))}`;
  }
  return formatBytes(bytes);
}

/** Output throughput; zero means the backend recorded no job duration. */
export function formatThroughput(megabytesPerSecond: number): string {
  if (!Number.isFinite(megabytesPerSecond) || megabytesPerSecond <= 0) {
    return '—';
  }

  const rounded =
    megabytesPerSecond >= 100
      ? String(Math.round(megabytesPerSecond))
      : stripTrailingZero(megabytesPerSecond.toFixed(1));

  return `${rounded} MB/s`;
}

/**
 * Maps one day onto the five-step heat scale: 0 is empty, 4 is the busiest day
 * of the window. Splitting by quarters keeps a single outlier from flattening
 * every other day.
 */
export function heatLevel(value: number, maximum: number): number {
  if (
    !Number.isFinite(value) ||
    value <= 0 ||
    !Number.isFinite(maximum) ||
    maximum <= 0
  ) {
    return 0;
  }

  const ratio = value / maximum;
  if (ratio <= 0.25) {
    return 1;
  }
  if (ratio <= 0.5) {
    return 2;
  }
  if (ratio <= 0.75) {
    return 3;
  }
  return 4;
}
