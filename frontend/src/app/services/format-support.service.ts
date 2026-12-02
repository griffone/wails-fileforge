import { Injectable, inject, signal } from '@angular/core';

import { Wails } from './wails';

const HEIF_READ = 'heif-read';
const AVIF_READ = 'avif-read';
const AVIF_WRITE = 'avif-write';

/**
 * Cached HEIF/AVIF capability state for the image pages. The backend manifest
 * always declares the full static format set; this probe says which chips can
 * actually be used on this libvips build.
 *
 * The capabilities call is best-effort: a browser preview or a failed read
 * leaves every format unavailable instead of rejecting the page.
 */
@Injectable({ providedIn: 'root' })
export class FormatSupportService {
  private readonly wails = inject(Wails);

  readonly loading = signal(true);
  readonly readHEIF = signal(false);
  readonly readAVIF = signal(false);
  readonly writeAVIF = signal(false);

  private loaded = false;
  private inFlight: Promise<void> | null = null;

  /** Loads the capability rows once; later calls are no-ops. */
  ensureLoaded(): Promise<void> {
    if (this.loaded) {
      return Promise.resolve();
    }
    if (this.inFlight) {
      return this.inFlight;
    }

    this.inFlight = this.load();
    return this.inFlight;
  }

  private async load(): Promise<void> {
    try {
      const capabilities = await this.wails.getLocalCapabilities();
      this.readHEIF.set(this.isAvailable(capabilities, HEIF_READ));
      this.readAVIF.set(this.isAvailable(capabilities, AVIF_READ));
      this.writeAVIF.set(this.isAvailable(capabilities, AVIF_WRITE));
    } catch {
      // Keep every format unavailable; the server plan still gives a typed
      // reason if a request reaches it.
    }
    this.loading.set(false);
    this.loaded = true;
    this.inFlight = null;
  }

  private isAvailable(
    capabilities: Awaited<ReturnType<Wails['getLocalCapabilities']>>,
    id: string,
  ): boolean {
    const checks = capabilities?.checks ?? [];
    return checks.some((check) => check.id === id && check.available === true);
  }
}
