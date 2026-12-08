import { describe, expect, it } from 'vitest';
import { messageFor, safeParams } from './errors';

describe('ADDONS_REQUIRED', () => {
  it('names the cluster and the missing add-ons', () => {
    const params = safeParams({ reason: 'ADDONS_REQUIRED', cluster: 'poc112-prd', addons: 'gateway-api,traefik' });
    expect(params).toMatchObject({ cluster: 'poc112-prd', addons: 'gateway-api,traefik' });
    const text = messageFor(422, 'ADDONS_REQUIRED', params);
    expect(text).toContain('poc112-prd');
    expect(text).toContain('gateway-api, traefik');
  });
  it('drops values that are not add-on keys', () => {
    expect(safeParams({ reason: 'ADDONS_REQUIRED', cluster: 'poc112-prd', addons: '<script>' })?.addons).toBeUndefined();
  });
});
