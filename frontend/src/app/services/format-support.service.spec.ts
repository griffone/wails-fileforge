import { TestBed } from '@angular/core/testing';

import { FormatSupportService } from './format-support.service';
import { Wails } from './wails';

describe('FormatSupportService', () => {
  let wailsSpy: jasmine.SpyObj<Wails>;
  let service: FormatSupportService;

  function capability(id: string, available: boolean) {
    return {
      id,
      label: id,
      available,
      required: false,
      detail: '',
    };
  }

  function response(checks: ReturnType<typeof capability>[]) {
    return {
      success: true,
      message: '',
      checks,
      ocrLanguages: [],
    };
  }

  beforeEach(() => {
    wailsSpy = jasmine.createSpyObj<Wails>('Wails', ['getLocalCapabilities']);
    TestBed.configureTestingModule({
      providers: [{ provide: Wails, useValue: wailsSpy }],
    });
    service = TestBed.inject(FormatSupportService);
  });

  it('maps the capability rows to the three format signals', async () => {
    wailsSpy.getLocalCapabilities.and.resolveTo(
      response([
        capability('heif-read', true),
        capability('avif-read', true),
        capability('avif-write', false),
      ]),
    );

    await service.ensureLoaded();

    expect(service.readHEIF()).toBeTrue();
    expect(service.readAVIF()).toBeTrue();
    expect(service.writeAVIF()).toBeFalse();
    expect(service.loading()).toBeFalse();
  });

  it('probes the backend only once', async () => {
    wailsSpy.getLocalCapabilities.and.resolveTo(
      response([capability('avif-write', true)]),
    );

    await Promise.all([service.ensureLoaded(), service.ensureLoaded()]);
    await service.ensureLoaded();

    expect(wailsSpy.getLocalCapabilities).toHaveBeenCalledTimes(1);
  });

  it('leaves every format unavailable when the capability read fails', async () => {
    wailsSpy.getLocalCapabilities.and.rejectWith(new Error('ipc down'));

    await service.ensureLoaded();

    expect(service.readHEIF()).toBeFalse();
    expect(service.readAVIF()).toBeFalse();
    expect(service.writeAVIF()).toBeFalse();
    expect(service.loading()).toBeFalse();
  });
});
