import {
  formatDelta,
  formatDurationMs,
  formatPercent,
  formatThroughput,
  heatLevel,
  humanizeBytes,
} from './insights-format';

describe('insights formatting', () => {
  describe('formatPercent', () => {
    it('renders a 0..1 rate and clamps impossible values', () => {
      expect(formatPercent(0)).toBe('0%');
      expect(formatPercent(0.98)).toBe('98%');
      expect(formatPercent(0.984)).toBe('98.4%');
      expect(formatPercent(1)).toBe('100%');
      expect(formatPercent(-0.2)).toBe('0%');
      expect(formatPercent(1.5)).toBe('100%');
    });

    it('never prints NaN for a broken payload', () => {
      expect(formatPercent(Number.NaN)).toBe('—');
      expect(formatPercent(Number.POSITIVE_INFINITY)).toBe('—');
    });
  });

  describe('formatDelta', () => {
    it('signs positive and negative percentage changes', () => {
      expect(formatDelta(12.44)).toEqual({
        direction: 'up',
        amount: '12.4%',
        signed: '+12.4%',
        unit: 'percent',
      });
      expect(formatDelta(-3)).toEqual({
        direction: 'down',
        amount: '3%',
        signed: '-3%',
        unit: 'percent',
      });
      expect(formatDelta(0)).toEqual({
        direction: 'flat',
        amount: '0%',
        signed: '0%',
        unit: 'percent',
      });
    });

    it('renders success-rate changes as points', () => {
      const delta = formatDelta(2.5, 'points');
      expect(delta.direction).toBe('up');
      expect(delta.signed).toBe('+2.5 pts');
      expect(delta.unit).toBe('points');
      expect(formatDelta(-1.25, 'points').signed).toBe('-1.3 pts');
    });

    it('treats a rounded-to-zero value as flat', () => {
      expect(formatDelta(-0.04).direction).toBe('flat');
      expect(formatDelta(-0.04).signed).toBe('0%');
    });

    it('handles huge and non-finite inputs without throwing', () => {
      expect(formatDelta(12345.67).signed).toBe('+12345.7%');
      expect(formatDelta(Number.NaN).direction).toBe('flat');
      expect(formatDelta(Number.NaN).signed).toBe('0%');
    });
  });

  describe('formatDurationMs', () => {
    it('returns an em dash for unknown durations', () => {
      expect(formatDurationMs(0)).toBe('—');
      expect(formatDurationMs(-10)).toBe('—');
      expect(formatDurationMs(Number.NaN)).toBe('—');
    });

    it('scales milliseconds to seconds, minutes and hours', () => {
      expect(formatDurationMs(850)).toBe('850 ms');
      expect(formatDurationMs(1000)).toBe('1 s');
      expect(formatDurationMs(1200)).toBe('1.2 s');
      expect(formatDurationMs(60500)).toBe('1 min');
      expect(formatDurationMs(3_600_000)).toBe('1 h');
      expect(formatDurationMs(5_400_000)).toBe('1.5 h');
    });
  });

  describe('humanizeBytes', () => {
    it('keeps the sign on negative values', () => {
      expect(humanizeBytes(-1024)).toBe('-1 KB');
      expect(humanizeBytes(0)).toBe('0 B');
      expect(humanizeBytes(1536)).toBe('1.5 KB');
      expect(humanizeBytes(Number.NaN)).toBe('—');
    });
  });

  describe('formatThroughput', () => {
    it('renders one decimal below 100 and no duration as an em dash', () => {
      expect(formatThroughput(0)).toBe('—');
      expect(formatThroughput(1.25)).toBe('1.3 MB/s');
      expect(formatThroughput(123.4)).toBe('123 MB/s');
      expect(formatThroughput(Number.NaN)).toBe('—');
    });
  });

  describe('heatLevel', () => {
    it('maps counts onto the five-step scale', () => {
      expect(heatLevel(0, 10)).toBe(0);
      expect(heatLevel(-1, 10)).toBe(0);
      expect(heatLevel(2, 10)).toBe(1);
      expect(heatLevel(5, 10)).toBe(2);
      expect(heatLevel(7, 10)).toBe(3);
      expect(heatLevel(10, 10)).toBe(4);
    });

    it('stays empty when the window has no maximum', () => {
      expect(heatLevel(5, 0)).toBe(0);
      expect(heatLevel(5, Number.NaN)).toBe(0);
    });
  });
});
