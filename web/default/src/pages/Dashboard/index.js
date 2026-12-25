import React, { useContext, useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { useTranslation } from 'react-i18next';
import { Icon } from 'semantic-ui-react';
import {
  Bar, BarChart, CartesianGrid, Cell, Legend, Line, LineChart,
  Pie, PieChart, ResponsiveContainer, Tooltip, XAxis, YAxis,
} from 'recharts';
import { API, timestamp2string } from '../../helpers';
import { AuthContext } from '../../context/Auth';
import { StatusContext } from '../../context/Status';
import './Dashboard.css';

const metrics = [
  { key: 'requests', icon: 'exchange', color: 'var(--primary)' },
  { key: 'quota', icon: 'credit card outline', color: 'var(--cyan)' },
  { key: 'tokens', icon: 'cube', color: 'var(--violet)' },
];
const colors = [...metrics.map(({ color }) => color), '#ffb968', '#fc828a', '#71abff', '#87e8b7', '#ea93d6', '#e9d879', '#b9c5d3'];
const axis = { axisLine: false, tickLine: false, tick: { fill: 'var(--muted)', fontSize: 11 } };
const grid = { stroke: 'var(--line)', strokeDasharray: '3 5', vertical: false };
const tooltip = { background: 'var(--panel)', border: '1px solid var(--border)', fontSize: 12 };

function usageByDay(rows) {
  // Dashboard records and the server's seven-day window use UTC dates.
  const now = new Date();
  const days = new Map();
  for (let offset = 6; offset >= 0; offset--) {
    const d = new Date(now);
    d.setUTCDate(d.getUTCDate() - offset);
    const date = d.toISOString().slice(0, 10);
    days.set(date, { date, requests: 0, quota: 0, tokens: 0, models: new Map() });
  }
  const distribution = new Map();
  for (const row of rows) {
    const day = days.get(row.Day);
    if (!day) continue;
    const tokens = row.PromptTokens + row.CompletionTokens;
    const quota = row.Quota / 1000000;
    day.requests += row.RequestCount;
    day.quota += quota;
    day.tokens += tokens;
    day.models.set(row.ModelName, tokens);
    distribution.set(row.ModelName, (distribution.get(row.ModelName) || 0) + quota);
  }
  const models = Array.from(distribution, ([name, value], i) => ({ name, value, color: colors[i % colors.length] }));
  return { days: [...days.values()], models };
}

function Stats({ days, available }) {
  const { t } = useTranslation();
  const today = days[days.length - 1];
  return (
    <section className='metrics' aria-label={t('dashboard.today')}>
      {metrics.map(({ key, icon, color }) => (
        <div className='metric' key={key} style={{ '--series': color }}>
          <div className='metric-name'>
            <Icon name={icon} />{t(`dashboard.charts.${key}.title`)}
            <span>{t('dashboard.today')}</span>
          </div>
          <div className='metric-readout'>
            <strong>{!available ? '—' : key === 'quota' ? today[key].toFixed(3) : today[key].toLocaleString()}</strong>
            <div className='spark' aria-hidden='true'>
              {available && (
                <ResponsiveContainer width='100%' height='100%'>
                  <LineChart data={days}>
                    <Line type='linear' dataKey={key} stroke={color} strokeWidth={2} dot={false} isAnimationActive={false} />
                  </LineChart>
                </ResponsiveContainer>
              )}
            </div>
          </div>
        </div>
      ))}
    </section>
  );
}

function Panel({ title, icon, children }) {
  return (
    <section className='instrument'>
      <h2><Icon name={icon} />{title}</h2>
      {children}
    </section>
  );
}

function QuotaChart({ models }) {
  const { t } = useTranslation();
  const slices = models.filter(({ value }) => value > 0).sort((a, b) => b.value - a.value);
  const total = slices.reduce((sum, item) => sum + item.value, 0);
  if (!slices.length) {
    return <div className='empty-dial'><span>{t('dashboard.empty')}</span></div>;
  }
  return (
    <ResponsiveContainer width='100%' height='100%'>
      <PieChart>
        <Pie data={slices} dataKey='value' innerRadius='60%' outerRadius='92%' stroke='var(--panel)' paddingAngle={1} isAnimationActive={false}>
          {slices.map(({ name, color }) => <Cell key={name} fill={color} />)}
        </Pie>
        <Tooltip contentStyle={tooltip} itemStyle={{ color: 'var(--text)' }} formatter={(v) => v.toFixed(3)} />
        <Legend formatter={(name, { payload }) => `${name}  ${(payload.value / total * 100).toFixed(0)}%`} />
      </PieChart>
    </ResponsiveContainer>
  );
}

function SystemInfo() {
  const { t } = useTranslation();
  const [{ status }] = useContext(StatusContext);
  return (
    <Panel title={t('home.system_status.title')} icon='server'>
      <dl className='system-info'>
        <dt>{t('home.system_status.info.name')}</dt><dd>{status?.system_name || '—'}</dd>
        <dt>{t('home.system_status.info.version')}</dt><dd>{status?.version || '—'}</dd>
        <dt>{t('home.system_status.info.start_time')}</dt><dd>{status?.start_time ? timestamp2string(status.start_time) : '—'}</dd>
        <dt>{t('home.system_status.info.source')}</dt>
        <dd><a href='https://github.com/Joe-REAL-0/unique-api' target='_blank' rel='noopener noreferrer'>Unique API <Icon name='external alternate' /></a></dd>
      </dl>
    </Panel>
  );
}

const Dashboard = ({ expanded = false }) => {
  const { t } = useTranslation();
  const { isAuthenticated } = useContext(AuthContext);
  const [rows, setRows] = useState(null);

  useEffect(() => {
    if (!isAuthenticated) {
      setRows(null);
      return;
    }
    let active = true;
    API.get('/api/user/dashboard').then((response) => {
      if (active && response?.data.success) setRows(response.data.data || []);
    });
    return () => { active = false; };
  }, [isAuthenticated]);

  const { days, models } = usageByDay(isAuthenticated && rows ? rows : []);
  const xAxis = { ...axis, dataKey: 'date', tickFormatter: (date) => date.slice(5).replace('-', '/'), tickMargin: 10 };
  const yAxis = { ...axis, width: 42, tickFormatter: (n) => n >= 1000 ? `${+(n / 1000).toFixed(1)}k` : n };

  return (
    <div className='overview'>
      <div className='overview-heading'>
        <h1>{t('dashboard.title')}</h1>
        <span className='date-range'>
          <Icon name='calendar alternate outline' />{days[0].date} <span>→</span> {days[6].date}
        </span>
      </div>
      <Stats days={days} available={isAuthenticated && rows !== null} />
      <div className={`instruments${expanded ? '' : ' compact'}`}>
        <Panel title={t('dashboard.statistics.title')} icon='chart bar'>
          <div className='plot'>
            <ResponsiveContainer width='100%' height='100%'>
              <BarChart data={days} margin={{ top: 6, right: 8 }}>
                <CartesianGrid {...grid} />
                <XAxis {...xAxis} />
                <YAxis {...yAxis} domain={models.length ? [0, 'auto'] : [0, 4]} />
                <Tooltip contentStyle={tooltip} cursor={{ fill: 'var(--line)' }} />
                {models.map(({ name, color }) => (
                  <Bar key={name} dataKey={(day) => day.models.get(name) || 0} name={name} stackId='models' fill={color} maxBarSize={38} isAnimationActive={false} />
                ))}
                {models.length > 0 && <Legend />}
              </BarChart>
            </ResponsiveContainer>
            {!models.length && (
              <div className='empty-plot'>
                {isAuthenticated ? t('dashboard.empty') : (
                  <Link to='/login'><Icon name='lock' />{t('dashboard.login')}</Link>
                )}
              </div>
            )}
          </div>
        </Panel>
        {expanded && (
          <>
            <Panel title={t('dashboard.model_quota.title')} icon='chart pie'>
              <div className='plot'><QuotaChart models={models} /></div>
            </Panel>
            <Panel title={t('dashboard.request_trend.title')} icon='chart line'>
              <div className='plot trend'>
                <ResponsiveContainer width='100%' height='100%'>
                  <LineChart data={days} margin={{ top: 6 }}>
                    <CartesianGrid {...grid} />
                    <XAxis {...xAxis} />
                    <YAxis {...yAxis} yAxisId='requests' />
                    <YAxis {...yAxis} yAxisId='quota' orientation='right' />
                    <Tooltip contentStyle={tooltip} />
                    <Legend />
                    {models.length > 0 && metrics.slice(0, 2).map(({ key, color }) => (
                      <Line key={key} dataKey={key} yAxisId={key} name={t(`dashboard.request_trend.${key}`)} stroke={color} strokeWidth={2} dot={false} isAnimationActive={false} />
                    ))}
                  </LineChart>
                </ResponsiveContainer>
                {!models.length && <div className='empty-plot'>{t('dashboard.empty')}</div>}
              </div>
            </Panel>
            <SystemInfo />
          </>
        )}
      </div>
    </div>
  );
};

export default Dashboard;
