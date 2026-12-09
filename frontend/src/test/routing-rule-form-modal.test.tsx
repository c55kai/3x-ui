import { fireEvent, screen } from '@testing-library/react';
import { expect, it, vi } from 'vitest';

import RuleFormModal from '@/pages/xray/routing/RuleFormModal';
import { renderWithProviders } from './test-utils';

vi.mock('@/api/queries/useInboundOptions', () => ({
  useInboundOptions: () => ({}),
}));

it('adds the location GeoSite to the existing rule and keeps its outbound', () => {
  const onConfirm = vi.fn();
  renderWithProviders(
    <RuleFormModal
      open
      rule={{ domain: ['full:example.com'], outboundTag: 'existing-outbound' }}
      inboundTags={[]}
      outboundTags={['existing-outbound']}
      balancerTags={[]}
      onClose={() => {}}
      onConfirm={onConfirm}
    />,
  );

  const preset = screen.getByRole('combobox', { name: 'GeoSite' });
  const selectLocation = () => {
    fireEvent.mouseDown(preset.closest('.ant-select-selector') ?? preset);
    fireEvent.click(screen.getByTitle('Device location'));
  };
  selectLocation();
  selectLocation();
  fireEvent.click(screen.getByRole('button', { name: 'Save Changes' }));

  expect(onConfirm).toHaveBeenCalledExactlyOnceWith({
    type: 'field',
    domain: ['full:example.com', 'ext:geosite_location.dat:device-location'],
    outboundTag: 'existing-outbound',
  });
});
