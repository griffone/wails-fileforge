import { Injectable, NgZone, inject } from '@angular/core';
import { Router } from '@angular/router';
import { Events } from '@wailsio/runtime';

import {
  OPEN_FILES_EVENT,
  OPEN_FILES_READY_EVENT,
  routeForOpenFile,
} from '../config/open-files';
import { DropIntakeService } from './drop-intake.service';

interface OpenFilesPayload {
  paths?: unknown;
  route?: unknown;
}

/** Minimal native-event surface so the spec can drive the listener. */
export interface OpenFilesEventBridge {
  On(name: string, callback: (event: unknown) => void): () => void;
  Emit(name: string, data?: unknown): Promise<unknown> | void;
}

const NATIVE_EVENTS = Events as unknown as OpenFilesEventBridge;

/**
 * Receives files the OS asked FileForge to open, queues every path for the
 * matching tool and navigates once. The backend holds files captured before
 * the window existed until `start()` signals that this listener is attached.
 */
@Injectable({ providedIn: 'root' })
export class OpenFilesService {
  private readonly router = inject(Router);
  private readonly zone = inject(NgZone);
  private readonly intake = inject(DropIntakeService);

  private unsubscribe: (() => void) | null = null;
  private started = false;

  /** Attaches the single native listener and tells Go the window is ready. */
  start(events: OpenFilesEventBridge = NATIVE_EVENTS): void {
    if (this.started) {
      return;
    }
    this.started = true;

    try {
      this.unsubscribe = events.On(OPEN_FILES_EVENT, (event: unknown) =>
        this.zone.run(() => this.handle(event)),
      );
    } catch {
      this.unsubscribe = null;
    }

    try {
      void events.Emit(OPEN_FILES_READY_EVENT);
    } catch {
      // Headless runs have no backend; the pending files stay in Go.
    }
  }

  stop(): void {
    try {
      this.unsubscribe?.();
    } catch {
      // The runtime may already be gone during teardown.
    }
    this.unsubscribe = null;
    this.started = false;
  }

  /**
   * Queues the payload paths before navigating. Exposed so the spec can drive
   * the same path the native listener uses without a live Wails runtime.
   */
  handle(event: unknown): string | null {
    const eventData = (event as { data?: unknown } | null)?.data ?? event;
    if (!eventData || typeof eventData !== 'object') {
      return null;
    }

    const data = eventData as OpenFilesPayload;
    const rawPaths = Array.isArray(data.paths) ? data.paths : [];
    const paths = rawPaths
      .filter((path): path is string => typeof path === 'string')
      .map((path) => path.trim())
      .filter((path) => path.length > 0);
    if (paths.length === 0) {
      return null;
    }

    const claimed =
      typeof data.route === 'string' && data.route.startsWith('/')
        ? data.route
        : '';
    const route = claimed || routeForOpenFile(paths[0]);

    this.intake.queue(route, paths);
    void this.router.navigateByUrl(route);
    return route;
  }
}
