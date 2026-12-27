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
  const [version, setVersion] = useState('');
  const [channels, setChannels] = useState([]);

  const load = async () => {
    setLoading(true);
    try {
      const response = await API.get(endpoint);
      const data = response.data?.data;
      if (
        !response.data?.success ||
        !data ||
        !data.version ||
        !Array.isArray(data.routes) ||
        !Array.isArray(data.channels)
      ) {
        throw new Error(
          response.data?.message || 'Invalid virtual model response'
        );
      }
      setVersion(data.version);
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
      const payload = {
        routes: routes.map((route) => ({
          name: route.name.trim(),
          candidates: route.candidates.map((candidate) => ({
            channel_id: Number(candidate.channel_id),
            model: candidate.model,
          })),
        })),
      };
      const response = await API.put(endpoint, payload, {
        headers: { 'If-Match': `"${version}"` },
        validateStatus: (status) => status < 300 || status === 409 || status === 412,
      });
      if (!response) return;
      if (response.status === 409 || response.status === 412)
        throw new Error(t('channel.virtual_models.conflict'));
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
      <Button size='small' loading={loading} disabled={loading} onClick={load}>
        {t('channel.virtual_models.title')}
      </Button>
      <Modal
        className='virtual-models-modal'
        open={open}
        onClose={() => !saving && setOpen(false)}
        closeOnDimmerClick={!saving}
        closeOnEscape={!saving}
        size='large'
      >
        <Modal.Header>{t('channel.virtual_models.title')}</Modal.Header>
        <Modal.Content scrolling>
          <Message info>
            {t('channel.virtual_models.visibility')}
            <br />
            {t('channel.virtual_models.routing')}
            <br />
            {t('channel.virtual_models.billing')}
          </Message>
          {routes.length === 0 && (
            <Message>{t('channel.virtual_models.empty')}</Message>
          )}
          {routes.map((route, routeIndex) => (
            <Segment key={routeIndex}>
              <Form onSubmit={(event) => event.preventDefault()}>
                <fieldset disabled={saving}>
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
                        <Form.Select
                          label={t('channel.virtual_models.priority', {
                            number: candidateIndex + 1,
                          })}
                          aria-label={t('channel.virtual_models.channel')}
                          placeholder={t('channel.virtual_models.channel')}
                          fluid
                          search
                          selection
                          disabled={saving}
                          value={candidate.channel_id}
                          options={channels.map((item) => ({
                            key: String(item.id),
                            value: String(item.id),
                            text: `${item.name || item.id}${
                              item.status === 1
                                ? ''
                                : ` (${t('channel.table.status_disabled')})`
                            }`,
                          }))}
                          onChange={(event, data) =>
                            updateCandidate(routeIndex, candidateIndex, {
                              channel_id: data.value,
                              model: '',
                            })
                          }
                        />
                        <Form.Select
                          label={t('channel.virtual_models.model')}
                          aria-label={t('channel.virtual_models.model')}
                          placeholder={t('channel.virtual_models.model')}
                          fluid
                          search
                          selection
                          disabled={!channel || saving}
                          value={candidate.model}
                          options={[...new Set(modelOptions)].map((model) => ({
                            key: model,
                            value: model,
                            text: model,
                          }))}
                          onChange={(event, data) =>
                            updateCandidate(routeIndex, candidateIndex, {
                              model: data.value,
                            })
                          }
                        />
                        <div className='virtual-candidate-actions'>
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
                      </div>
                    );
                  })}
                  <div className='virtual-route-actions'>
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
                      onClick={() =>
                        setRoutes((current) =>
                          current.filter((_, index) => index !== routeIndex)
                        )
                      }
                    >
                      {t('channel.virtual_models.delete')}
                    </Button>
                  </div>
                </fieldset>
              </Form>
            </Segment>
          ))}
          <Button
            type='button'
            disabled={saving}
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
          <Button disabled={saving} onClick={() => setOpen(false)}>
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
