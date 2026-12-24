import React, { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button, Form, Message, Modal, Segment } from 'semantic-ui-react';
import { API, showError, showSuccess } from '../../helpers';

const endpoint = '/api/virtual-model/';
const emptyCandidate = () => ({ channel_id: '', model: '' });

function VirtualModels() {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);
  const [routes, setRoutes] = useState([]);
  const [channels, setChannels] = useState([]);

  const load = async () => {
    setLoading(true);
    try {
      const response = await API.get(endpoint);
      const data = response.data?.data;
      if (
        !response.data?.success ||
        !data ||
        !Array.isArray(data.routes) ||
        !Array.isArray(data.channels)
      ) {
        throw new Error(
          response.data?.message || 'Invalid virtual model response'
        );
      }
      setRoutes(
        data.routes.map((route) => ({
          name: route.name || '',
          candidates: (route.candidates || []).map((candidate) => ({
            channel_id: String(candidate.channel_id),
            model: candidate.model,
          })),
        }))
      );
      setChannels(data.channels);
      setOpen(true);
    } catch (error) {
      showError(error);
    } finally {
      setLoading(false);
    }
  };

  const updateRoute = (routeIndex, patch) =>
    setRoutes((current) =>
      current.map((route, index) =>
        index === routeIndex ? { ...route, ...patch } : route
      )
    );
  const updateCandidate = (routeIndex, candidateIndex, patch) => {
    const candidates = routes[routeIndex].candidates.map((candidate, index) =>
      index === candidateIndex ? { ...candidate, ...patch } : candidate
    );
    updateRoute(routeIndex, { candidates });
  };
  const moveCandidate = (routeIndex, candidateIndex, delta) => {
    const candidates = [...routes[routeIndex].candidates];
    const target = candidateIndex + delta;
    if (target < 0 || target >= candidates.length) return;
    [candidates[candidateIndex], candidates[target]] = [
      candidates[target],
      candidates[candidateIndex],
    ];
    updateRoute(routeIndex, { candidates });
  };

  const save = async () => {
    const names = new Set();
    for (const route of routes) {
      const name = route.name.trim();
      if (!name || names.has(name))
        return showError(t('channel.virtual_models.names_required'));
      names.add(name);
      if (
        !route.candidates.length ||
        route.candidates.some(
          (candidate) => !candidate.channel_id || !candidate.model
        )
      ) {
        return showError(
          t('channel.virtual_models.candidate_required', { name })
        );
      }
      const pairs = new Set();
      for (const candidate of route.candidates) {
        const pair = `${candidate.channel_id}\u0000${candidate.model}`;
        if (pairs.has(pair))
          return showError(t('channel.virtual_models.duplicate', { name }));
        pairs.add(pair);
      }
    }
    setSaving(true);
    try {
      const response = await API.put(endpoint, {
        routes: routes.map((route) => ({
          name: route.name.trim(),
          candidates: route.candidates.map((candidate) => ({
            channel_id: Number(candidate.channel_id),
            model: candidate.model,
          })),
        })),
      });
      if (!response.data?.success)
        throw new Error(
          response.data?.message || 'Unable to save virtual models'
        );
      showSuccess(t('channel.virtual_models.saved'));
      setOpen(false);
    } catch (error) {
      showError(error);
    } finally {
      setSaving(false);
    }
  };

  return (
    <>
      <Button size='small' loading={loading} onClick={load}>
        {t('channel.virtual_models.title')}
      </Button>
      <Modal open={open} onClose={() => setOpen(false)} size='large'>
        <Modal.Header>{t('channel.virtual_models.title')}</Modal.Header>
        <Modal.Content scrolling>
          <Message info>
            {t('channel.virtual_models.visibility')}
            <br />
            {t('channel.virtual_models.routing')}
            <br />
            {t('channel.virtual_models.billing')}
          </Message>
          {routes.map((route, routeIndex) => (
            <Segment key={routeIndex}>
              <Form onSubmit={(event) => event.preventDefault()}>
                <Form.Input
                  label={t('channel.virtual_models.name')}
                  value={route.name}
                  onChange={(event, data) =>
                    updateRoute(routeIndex, { name: data.value })
                  }
                />
                {route.candidates.map((candidate, candidateIndex) => {
                  const channel = channels.find(
                    (item) => String(item.id) === String(candidate.channel_id)
                  );
                  const modelOptions = (channel?.models || '')
                    .split(',')
                    .map((model) => model.trim())
                    .filter(Boolean);
                  return (
                    <div className='virtual-candidate' key={candidateIndex}>
                      <Form.Field>
                        <label>
                          {t('channel.virtual_models.channel')} ·{' '}
                          {candidateIndex + 1}
                        </label>
                        <select
                          aria-label={t('channel.virtual_models.channel')}
                          value={candidate.channel_id}
                          onChange={(event) =>
                            updateCandidate(routeIndex, candidateIndex, {
                              channel_id: event.target.value,
                              model: '',
                            })
                          }
                        >
                          <option value=''>
                            {t('channel.virtual_models.channel')}
                          </option>
                          {channels.map((item) => (
                            <option key={item.id} value={item.id}>
                              {item.name || item.id}
                              {item.status === 1
                                ? ''
                                : ` (${t('channel.table.status_disabled')})`}
                            </option>
                          ))}
                        </select>
                      </Form.Field>
                      <Form.Field>
                        <label>{t('channel.virtual_models.model')}</label>
                        <select
                          aria-label={t('channel.virtual_models.model')}
                          disabled={!channel}
                          value={candidate.model}
                          onChange={(event) =>
                            updateCandidate(routeIndex, candidateIndex, {
                              model: event.target.value,
                            })
                          }
                        >
                          <option value=''>
                            {t('channel.virtual_models.model')}
                          </option>
                          {modelOptions.map((model) => (
                            <option key={model} value={model}>
                              {model}
                            </option>
                          ))}
                        </select>
                      </Form.Field>
                      <Button
                        type='button'
                        size='tiny'
                        disabled={candidateIndex === 0}
                        onClick={() =>
                          moveCandidate(routeIndex, candidateIndex, -1)
                        }
                      >
                        {t('channel.virtual_models.up')}
                      </Button>
                      <Button
                        type='button'
                        size='tiny'
                        disabled={
                          candidateIndex === route.candidates.length - 1
                        }
                        onClick={() =>
                          moveCandidate(routeIndex, candidateIndex, 1)
                        }
                      >
                        {t('channel.virtual_models.down')}
                      </Button>
                      <Button
                        type='button'
                        size='tiny'
                        negative
                        onClick={() =>
                          updateRoute(routeIndex, {
                            candidates: route.candidates.filter(
                              (_, index) => index !== candidateIndex
                            ),
                          })
                        }
                      >
                        {t('channel.buttons.delete')}
                      </Button>
                    </div>
                  );
                })}
                <Button
                  type='button'
                  size='tiny'
                  onClick={() =>
                    updateRoute(routeIndex, {
                      candidates: [...route.candidates, emptyCandidate()],
                    })
                  }
                >
                  {t('channel.virtual_models.add_candidate')}
                </Button>
                <Button
                  type='button'
                  size='tiny'
                  negative
                  floated='right'
                  onClick={() =>
                    setRoutes((current) =>
                      current.filter((_, index) => index !== routeIndex)
                    )
                  }
                >
                  {t('channel.virtual_models.delete')}
                </Button>
              </Form>
            </Segment>
          ))}
          <Button
            type='button'
            onClick={() =>
              setRoutes((current) => [
                ...current,
                { name: '', candidates: [emptyCandidate()] },
              ])
            }
          >
            {t('channel.virtual_models.add')}
          </Button>
        </Modal.Content>
        <Modal.Actions>
          <Button onClick={() => setOpen(false)}>
            {t('channel.edit.buttons.cancel')}
          </Button>
          <Button primary loading={saving} disabled={saving} onClick={save}>
            {t('channel.virtual_models.save')}
          </Button>
        </Modal.Actions>
      </Modal>
    </>
  );
}

export default VirtualModels;
