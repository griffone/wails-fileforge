import { WritableSignal, signal } from '@angular/core';

/** Test double for FormatSupportService with mutable capability signals. */
export interface FakeFormatSupport {
  loading: WritableSignal<boolean>;
  readHEIF: WritableSignal<boolean>;
  readAVIF: WritableSignal<boolean>;
  writeAVIF: WritableSignal<boolean>;
  ensureLoaded(): Promise<void>;
}

export function createFakeFormatSupport(
  overrides: Partial<{
    loading: boolean;
    readHEIF: boolean;
    readAVIF: boolean;
    writeAVIF: boolean;
  }> = {},
): FakeFormatSupport {
  return {
    loading: signal(overrides.loading ?? false),
    readHEIF: signal(overrides.readHEIF ?? false),
    readAVIF: signal(overrides.readAVIF ?? false),
    writeAVIF: signal(overrides.writeAVIF ?? false),
    ensureLoaded: () => Promise.resolve(),
  };
}
