import { TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';

import {
  OPEN_FILES_EVENT,
  OPEN_FILES_READY_EVENT,
} from '../config/open-files';
import { DropIntakeService } from './drop-intake.service';
import {
  OpenFilesEventBridge,
  OpenFilesService,
} from './open-files.service';

describe('OpenFilesService', () => {
  let service: OpenFilesService;
  let intake: DropIntakeService;
  let router: Router;
  let bridge: OpenFilesEventBridge;
  let handler: ((event: unknown) => void) | null;
  let onSpy: jasmine.Spy;
  let emitSpy: jasmine.Spy;
  let navigateSpy: jasmine.Spy;

  beforeEach(() => {
    handler = null;
    onSpy = jasmine.createSpy('On').and.callFake(
      (name: string, callback: (event: unknown) => void) => {
        expect(name).toBe(OPEN_FILES_EVENT);
        handler = callback;
        return () => {};
      },
    );
    emitSpy = jasmine.createSpy('Emit').and.resolveTo(undefined);
    bridge = { On: onSpy, Emit: emitSpy } as unknown as OpenFilesEventBridge;

    TestBed.configureTestingModule({ providers: [provideRouter([])] });
    service = TestBed.inject(OpenFilesService);
    intake = TestBed.inject(DropIntakeService);
    router = TestBed.inject(Router);
    navigateSpy = spyOn(router, 'navigateByUrl').and.resolveTo(true);
  });

  afterEach(() => {
    service.stop();
  });

  it('listens once, announces readiness and queues before navigating', () => {
    service.start(bridge);
    service.start(bridge);

    expect(onSpy).toHaveBeenCalledTimes(1);
    expect(emitSpy).toHaveBeenCalledOnceWith(OPEN_FILES_READY_EVENT);

    handler?.({ data: { paths: ['/tmp/report.pdf', '/tmp/second.pdf'], route: '/pdf-optimize' } });

    expect(intake.take('/pdf-optimize')).toEqual(['/tmp/report.pdf', '/tmp/second.pdf']);
    expect(navigateSpy).toHaveBeenCalledTimes(1);
    expect(navigateSpy).toHaveBeenCalledWith('/pdf-optimize');
  });

  it('routes the first file itself when the payload has no route', () => {
    service.start(bridge);

    handler?.({ data: { paths: ['/tmp/photo.PNG'] } });

    expect(intake.take('/image-converter')).toEqual(['/tmp/photo.PNG']);
    expect(navigateSpy).toHaveBeenCalledOnceWith('/image-converter');
  });

  it('ignores payloads without usable paths', () => {
    service.start(bridge);

    handler?.({ data: { paths: ['  ', 42, null] } });
    handler?.({ data: {} });
    handler?.(null);

    expect(navigateSpy).not.toHaveBeenCalled();
  });

  it('keeps the last event when two arrive in a row', () => {
    service.start(bridge);

    handler?.({ data: { paths: ['/tmp/first.pdf'] } });
    handler?.({ data: { paths: ['/tmp/second.zip'] } });

    expect(intake.take('/pdf-optimize')).toEqual([]);
    expect(intake.take('/archive-extract')).toEqual(['/tmp/second.zip']);
    expect(navigateSpy).toHaveBeenCalledTimes(2);
  });
});
