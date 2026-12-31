import React from 'react';
import { createRoot } from 'react-dom/client';
import { act } from 'react-dom/test-utils';
import VirtualModels from './VirtualModels';
import { API, showError, showSuccess } from '../../helpers';

jest.mock('../../helpers', () => ({
  API: { get: jest.fn(), put: jest.fn() },
  showError: jest.fn(),
  showSuccess: jest.fn(),
}));
jest.mock('react-i18next', () => ({
  useTranslation: () => ({ t: (key) => key }),
}));

let container;
let root;
const click = async (element) => {
  await act(async () => element.click());
};
const button = (text) =>
  [...document.querySelectorAll('button')].find(
    (element) => element.textContent === text
  );

beforeEach(() => {
  jest.clearAllMocks();
  global.IS_REACT_ACT_ENVIRONMENT = true;
  container = document.createElement('div');
  document.body.appendChild(container);
  root = createRoot(container);
  API.get.mockResolvedValue({
    data: {
      success: true,
      data: {
        version: 'original',
        routes: [
          {
            name: 'auto',
            candidates: [
              { channel_id: 1, model: 'model-a' },
              { channel_id: 2, model: 'model-b' },
            ],
          },
        ],
        channels: [
          { id: 1, name: 'First', status: 1, models: 'model-a' },
          { id: 2, name: 'Second', status: 1, models: 'model-b' },
        ],
      },
    },
  });
});
afterEach(async () => {
  await act(async () => root.unmount());
  container.remove();
  delete global.IS_REACT_ACT_ENVIRONMENT;
});

const open = async () => {
  const mount = () => root.render(<VirtualModels />);
  await act(async () => mount());
  await click(button('channel.virtual_models.title'));
};

test('the themed selectors display saved candidates and preserve priority when saving', async () => {
  API.put.mockResolvedValue({ data: { success: true } });
  await open();
  expect(
    document.querySelectorAll('.virtual-candidate .ui.selection.dropdown')
  ).toHaveLength(4);
  expect(document.querySelector('.virtual-candidate').textContent).toContain(
    'First'
  );
  await click(button('channel.virtual_models.down'));
  expect(document.querySelector('.virtual-candidate').textContent).toContain(
    'Second'
  );
  await click(button('channel.virtual_models.save'));
  expect(API.put).toHaveBeenCalledWith('/api/virtual-model/', {
    routes: [
      {
        name: 'auto',
        candidates: [
          { channel_id: 2, model: 'model-b' },
          { channel_id: 1, model: 'model-a' },
        ],
      },
    ],
  }, expect.objectContaining({ headers: { 'If-Match': '"original"' } }));
  expect(showSuccess).toHaveBeenCalled();
});

test('changing a channel clears its old model selection', async () => {
  await open();
  const dropdown = document.querySelector('.virtual-candidate .ui.dropdown');
  await click(dropdown);
  await click(
    [...dropdown.querySelectorAll('.menu .item')].find(
      (item) => item.textContent === 'Second'
    )
  );
  await click(button('channel.virtual_models.save'));
  expect(showError).toHaveBeenCalledWith(
    'channel.virtual_models.candidate_required'
  );
  expect(API.put).not.toHaveBeenCalled();
});

test('an empty configuration can be saved to restore the original model list', async () => {
  API.put.mockResolvedValue({ data: { success: true } });
  await open();
  await click(button('channel.virtual_models.delete'));
  expect(document.body.textContent).toContain('channel.virtual_models.empty');
  await click(button('channel.virtual_models.save'));
  expect(API.put).toHaveBeenCalledWith('/api/virtual-model/', { routes: [] },
    expect.objectContaining({ headers: { 'If-Match': '"original"' } })
  );
});

test('failed saves keep the editor open and allow retry', async () => {
  API.put.mockResolvedValue({
    data: { success: false, message: 'Save failed' },
  });
  await open();
  await click(button('channel.virtual_models.save'));
  expect(showError).toHaveBeenCalled();
  expect(document.querySelector('.virtual-models-modal')).not.toBeNull();
  expect(button('channel.virtual_models.save').disabled).toBe(false);
});
