import React, { useContext, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Card, Grid, Header } from 'semantic-ui-react';
import {
  Bar,
  BarChart,
  CartesianGrid,
  Legend,
  Line,
  LineChart,
  Area,
  AreaChart,
  Pie,
  PieChart,
  Cell,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from 'recharts';
import { API, showError, showNotice, timestamp2string } from '../../helpers';
import { StatusContext } from '../../context/Status';
import { marked } from 'marked';

const chartColors = {
  requests: '#6366f1',
  quota: '#10b981',
  tokens: '#f59e0b',
  barColors: [
    '#6366f1', '#10b981', '#f59e0b', '#3b82f6',
    '#ef4444', '#8b5cf6', '#06b6d4', '#ec4899',
    '#14b8a6', '#f97316',
  ],
};

const Home = () => {
  const { t, i18n } = useTranslation();
  const [statusState] = useContext(StatusContext);
  const [homePageContentLoaded, setHomePageContentLoaded] = useState(false);
  const [homePageContent, setHomePageContent] = useState('');

  const [data, setData] = useState([]);
  const [summaryData, setSummaryData] = useState({
    todayRequests: 0,
    todayQuota: 0,
    todayTokens: 0,
  });

  const displayNotice = async () => {
    const res = await API.get('/api/notice');
    const { success, message, data } = res.data;
    if (success) {
      let oldNotice = localStorage.getItem('notice');
      if (data !== oldNotice && data !== '') {
        const htmlNotice = marked(data);
        showNotice(htmlNotice, true);
        localStorage.setItem('notice', data);
      }
    } else {
      showError(message);
    }
  };

  const displayHomePageContent = async () => {
    setHomePageContent(localStorage.getItem('home_page_content') || '');
    const res = await API.get('/api/home_page_content');
    const { success, message, data } = res.data;
    if (success) {
      let content = data;
      if (!data.startsWith('https://')) {
        content = marked.parse(data);
      }
      setHomePageContent(content);
      localStorage.setItem('home_page_content', content);
    } else {
      showError(message);
      setHomePageContent(t('home.loading_failed'));
    }
    setHomePageContentLoaded(true);
  };

  const fetchDashboardData = async () => {
    try {
      const response = await API.get('/api/user/dashboard');
      if (response.data && response.data.success) {
        const dashboardData = response.data.data || [];
        setData(dashboardData);
        calculateSummary(dashboardData);
      }
    } catch (error) {
      console.error('Failed to fetch dashboard data:', error);
      setData([]);
      calculateSummary([]);
    }
  };

  const calculateSummary = (dashboardData) => {
    if (!Array.isArray(dashboardData) || dashboardData.length === 0) {
      setSummaryData({ todayRequests: 0, todayQuota: 0, todayTokens: 0 });
      return;
    }
    const today = new Date().toISOString().split('T')[0];
    const todayData = dashboardData.filter((item) => item.Day === today);
    setSummaryData({
      todayRequests: todayData.reduce((sum, item) => sum + item.RequestCount, 0),
      todayQuota: todayData.reduce((sum, item) => sum + item.Quota, 0) / 1000000,
      todayTokens: todayData.reduce(
        (sum, item) => sum + item.PromptTokens + item.CompletionTokens, 0
      ),
    });
  };

  const processTimeSeriesData = () => {
    const dailyData = {};
    const dates = data.map((item) => item.Day);
    const maxDate = new Date();
    let minDate =
      dates.length > 0
        ? new Date(Math.min(...dates.map((d) => new Date(d))))
        : new Date();
    const sevenDaysAgo = new Date();
    sevenDaysAgo.setDate(sevenDaysAgo.getDate() - 6);
    if (minDate > sevenDaysAgo) minDate = sevenDaysAgo;

    for (let d = new Date(minDate); d <= maxDate; d.setDate(d.getDate() + 1)) {
      const dateStr = d.toISOString().split('T')[0];
      dailyData[dateStr] = { date: dateStr, requests: 0, quota: 0, tokens: 0 };
    }
    data.forEach((item) => {
      if (dailyData[item.Day]) {
        dailyData[item.Day].requests += item.RequestCount;
        dailyData[item.Day].quota += item.Quota / 1000000;
        dailyData[item.Day].tokens += item.PromptTokens + item.CompletionTokens;
      }
    });
    return Object.values(dailyData).sort((a, b) => a.date.localeCompare(b.date));
  };

  const processModelData = () => {
    const timeData = {};
    const dates = data.map((item) => item.Day);
    const maxDate = new Date();
    let minDate =
      dates.length > 0
        ? new Date(Math.min(...dates.map((d) => new Date(d))))
        : new Date();
    const sevenDaysAgo = new Date();
    sevenDaysAgo.setDate(sevenDaysAgo.getDate() - 6);
    if (minDate > sevenDaysAgo) minDate = sevenDaysAgo;

    for (let d = new Date(minDate); d <= maxDate; d.setDate(d.getDate() + 1)) {
      const dateStr = d.toISOString().split('T')[0];
      timeData[dateStr] = { date: dateStr };
      const models = [...new Set(data.map((item) => item.ModelName))];
      models.forEach((model) => { timeData[dateStr][model] = 0; });
    }
    data.forEach((item) => {
      if (timeData[item.Day]) {
        timeData[item.Day][item.ModelName] =
          item.PromptTokens + item.CompletionTokens;
      }
    });
    return Object.values(timeData).sort((a, b) => a.date.localeCompare(b.date));
  };

  const processPieData = () => {
    const pieData = {};
    data.forEach((item) => {
      if (!pieData[item.ModelName]) {
        pieData[item.ModelName] = 0;
      }
      pieData[item.ModelName] += item.Quota / 1000000;
    });
    return Object.keys(pieData).map(key => ({
      name: key,
      value: pieData[key]
    })).filter(item => item.value > 0).sort((a, b) => b.value - a.value);
  };

  const getUniqueModels = () =>
    [...new Set(data.map((item) => item.ModelName))];

  const getStartTimeString = () => {
    const timestamp = statusState?.status?.start_time;
    return timestamp2string(timestamp);
  };

  useEffect(() => {
    displayNotice().then();
    displayHomePageContent().then();
    fetchDashboardData().then();
  }, []);

  if (homePageContentLoaded && homePageContent !== '') {
    if (homePageContent.startsWith('https://')) {
      return (
        <iframe
          src={homePageContent}
          style={{ width: '100%', height: '100vh', border: 'none' }}
        />
      );
    }
    return (
      <div
        style={{ fontSize: 'larger' }}
        dangerouslySetInnerHTML={{ __html: homePageContent }}
      />
    );
  }

  const systemName = statusState?.status?.system_name || 'Unique API';
  const version = statusState?.status?.version || 'unknown';

  const timeSeriesData = processTimeSeriesData();
  const modelData = processModelData();
  const pieData = processPieData();
  const models = getUniqueModels();

  const formatDate = (dateStr) => {
    const date = new Date(dateStr);
    return date.toLocaleDateString(
      i18n.language === 'zh' ? 'zh-CN' : 'en-US',
      { month: 'short', day: 'numeric' }
    );
  };

  const xAxisConfig = {
    dataKey: 'date',
    axisLine: false,
    tickLine: false,
    tick: { fontSize: 11, fill: '#94a3b8' },
    tickFormatter: formatDate,
    interval: 'preserveStartEnd',
    padding: { left: 20, right: 20 },
  };

  const RADIAN = Math.PI / 180;
  const renderCustomizedLabel = ({ cx, cy, midAngle, innerRadius, outerRadius, percent, index }) => {
    const radius = innerRadius + (outerRadius - innerRadius) * 0.5;
    const x = cx + radius * Math.cos(-midAngle * RADIAN);
    const y = cy + radius * Math.sin(-midAngle * RADIAN);

    return percent > 0.05 ? (
      <text x={x} y={y} fill="white" textAnchor={x > cx ? 'start' : 'end'} dominantBaseline="central" fontSize="12">
        {`${(percent * 100).toFixed(0)}%`}
      </text>
    ) : null;
  };

  return (
    <div className='dashboard-container'>


      <Grid columns={3} stackable className='charts-grid'>
        <Grid.Column>
          <Card fluid className='chart-card home-stat-card'>
            <Card.Content>
              <Card.Header style={{ fontSize: '0.85em', color: '#64748b', textTransform: 'uppercase', letterSpacing: '0.05em', fontWeight: 600 }}>
                {t('dashboard.charts.requests.title')} ({t('dashboard.today')})
              </Card.Header>
              <div style={{ fontSize: '1.8em', fontWeight: 700, color: '#1e293b', margin: '4px 0' }}>
                {summaryData.todayRequests}
              </div>
              <div className='chart-container' style={{ padding: '8px 0', background: 'transparent' }}>
                <ResponsiveContainer width='100%' height={60}>
                  <AreaChart data={timeSeriesData}>
                    <defs>
                      <linearGradient id="colorReq" x1="0" y1="0" x2="0" y2="1">
                        <stop offset="5%" stopColor={chartColors.requests} stopOpacity={0.3}/>
                        <stop offset="95%" stopColor={chartColors.requests} stopOpacity={0}/>
                      </linearGradient>
                    </defs>
                    <Area type="monotone" dataKey="requests" stroke={chartColors.requests} fillOpacity={1} fill="url(#colorReq)" />
                  </AreaChart>
                </ResponsiveContainer>
              </div>
            </Card.Content>
          </Card>
        </Grid.Column>

        <Grid.Column>
          <Card fluid className='chart-card home-stat-card'>
            <Card.Content>
              <Card.Header style={{ fontSize: '0.85em', color: '#64748b', textTransform: 'uppercase', letterSpacing: '0.05em', fontWeight: 600 }}>
                {t('dashboard.charts.quota.title')} ({t('dashboard.today')})
              </Card.Header>
              <div style={{ fontSize: '1.8em', fontWeight: 700, color: '#1e293b', margin: '4px 0' }}>
                {summaryData.todayQuota.toFixed(3)}
              </div>
              <div className='chart-container' style={{ padding: '8px 0', background: 'transparent' }}>
                <ResponsiveContainer width='100%' height={60}>
                  <AreaChart data={timeSeriesData}>
                    <defs>
                      <linearGradient id="colorQuota" x1="0" y1="0" x2="0" y2="1">
                        <stop offset="5%" stopColor={chartColors.quota} stopOpacity={0.3}/>
                        <stop offset="95%" stopColor={chartColors.quota} stopOpacity={0}/>
                      </linearGradient>
                    </defs>
                    <Area type="monotone" dataKey="quota" stroke={chartColors.quota} fillOpacity={1} fill="url(#colorQuota)" />
                  </AreaChart>
                </ResponsiveContainer>
              </div>
            </Card.Content>
          </Card>
        </Grid.Column>

        <Grid.Column>
          <Card fluid className='chart-card home-stat-card'>
            <Card.Content>
              <Card.Header style={{ fontSize: '0.85em', color: '#64748b', textTransform: 'uppercase', letterSpacing: '0.05em', fontWeight: 600 }}>
                {t('dashboard.charts.tokens.title')} ({t('dashboard.today')})
              </Card.Header>
              <div style={{ fontSize: '1.8em', fontWeight: 700, color: '#1e293b', margin: '4px 0' }}>
                {summaryData.todayTokens.toLocaleString()}
              </div>
              <div className='chart-container' style={{ padding: '8px 0', background: 'transparent' }}>
                <ResponsiveContainer width='100%' height={60}>
                  <AreaChart data={timeSeriesData}>
                    <defs>
                      <linearGradient id="colorTokens" x1="0" y1="0" x2="0" y2="1">
                        <stop offset="5%" stopColor={chartColors.tokens} stopOpacity={0.3}/>
                        <stop offset="95%" stopColor={chartColors.tokens} stopOpacity={0}/>
                      </linearGradient>
                    </defs>
                    <Area type="monotone" dataKey="tokens" stroke={chartColors.tokens} fillOpacity={1} fill="url(#colorTokens)" />
                  </AreaChart>
                </ResponsiveContainer>
              </div>
            </Card.Content>
          </Card>
        </Grid.Column>
      </Grid>

      <Grid columns={2} stackable className='charts-grid' style={{ marginTop: '16px' }}>
        <Grid.Column width={10}>
          <Card fluid className='chart-card'>
            <Card.Content>
              <Card.Header style={{ fontSize: '1em', color: '#1e293b', fontWeight: 600 }}>
                {t('dashboard.statistics.title')}
              </Card.Header>
              <div className='chart-container'>
                <ResponsiveContainer width='100%' height={320}>
                  <BarChart data={modelData}>
                    <CartesianGrid strokeDasharray='3 3' vertical={false} opacity={0.08} />
                    <XAxis {...xAxisConfig} />
                    <YAxis
                      axisLine={false}
                      tickLine={false}
                      tick={{ fontSize: 11, fill: '#94a3b8' }}
                    />
                    <Tooltip
                      contentStyle={{
                        background: '#fff',
                        border: 'none',
                        borderRadius: '8px',
                        boxShadow: '0 4px 16px rgba(0,0,0,0.1)',
                        fontSize: '13px',
                      }}
                      labelFormatter={(label) => `${formatDate(label)}`}
                    />
                    <Legend
                      wrapperStyle={{ paddingTop: '16px', fontSize: '12px' }}
                    />
                    {models.map((model, index) => (
                      <Bar
                        key={model}
                        dataKey={model}
                        stackId='a'
                        fill={chartColors.barColors[index % chartColors.barColors.length]}
                        name={model}
                        radius={[6, 6, 0, 0]}
                      />
                    ))}
                  </BarChart>
                </ResponsiveContainer>
              </div>
            </Card.Content>
          </Card>
        </Grid.Column>
        <Grid.Column width={6}>
          <Card fluid className='chart-card'>
            <Card.Content>
              <Card.Header style={{ fontSize: '1em', color: '#1e293b', fontWeight: 600 }}>
                {t('dashboard.model_quota.title')} ({t('dashboard.last_7_days')})
              </Card.Header>
              <div className='chart-container'>
                {pieData.length > 0 ? (
                  <ResponsiveContainer width='100%' height={320}>
                    <PieChart>
                      <Pie
                        data={pieData}
                        cx="50%"
                        cy="50%"
                        labelLine={false}
                        label={renderCustomizedLabel}
                        outerRadius={110}
                        innerRadius={50}
                        fill="#8884d8"
                        dataKey="value"
                        paddingAngle={2}
                      >
                        {pieData.map((entry, index) => (
                          <Cell key={`cell-${index}`} fill={chartColors.barColors[index % chartColors.barColors.length]} />
                        ))}
                      </Pie>
                      <Tooltip 
                        formatter={(value) => value.toFixed(3)} 
                        contentStyle={{ borderRadius: '8px', border: 'none', boxShadow: '0 4px 16px rgba(0,0,0,0.1)' }}
                      />
                      <Legend />
                    </PieChart>
                  </ResponsiveContainer>
                ) : (
                  <div style={{ height: '320px', display: 'flex', alignItems: 'center', justifyContent: 'center', color: '#94a3b8' }}>
                    暂无数据
                  </div>
                )}
              </div>
            </Card.Content>
          </Card>
        </Grid.Column>
      </Grid>

      <Grid columns={2} stackable className='charts-grid' style={{ marginTop: '0px' }}>
        <Grid.Column width={10}>
          <Card fluid className='chart-card'>
            <Card.Content>
              <Card.Header style={{ fontSize: '1em', color: '#1e293b', fontWeight: 600 }}>
                {t('dashboard.request_trend.title')}
              </Card.Header>
              <div className='chart-container'>
                <ResponsiveContainer width='100%' height={260}>
                  <LineChart data={timeSeriesData}>
                    <CartesianGrid strokeDasharray='3 3' vertical={false} opacity={0.08} />
                    <XAxis {...xAxisConfig} />
                    <YAxis yAxisId="left" axisLine={false} tickLine={false} tick={{ fontSize: 11, fill: '#94a3b8' }} />
                    <YAxis yAxisId="right" orientation="right" axisLine={false} tickLine={false} tick={{ fontSize: 11, fill: '#94a3b8' }} />
                    <Tooltip
                      contentStyle={{
                        background: '#fff',
                        border: 'none',
                        borderRadius: '8px',
                        boxShadow: '0 4px 16px rgba(0,0,0,0.1)',
                        fontSize: '13px',
                      }}
                      labelFormatter={(label) => `${formatDate(label)}`}
                    />
                    <Legend wrapperStyle={{ paddingTop: '16px', fontSize: '12px' }} />
                    <Line yAxisId="left" type="monotone" name={t('dashboard.request_trend.requests')} dataKey="requests" stroke={chartColors.requests} activeDot={{ r: 8 }} strokeWidth={2} />
                    <Line yAxisId="right" type="monotone" name={t('dashboard.request_trend.quota')} dataKey="quota" stroke={chartColors.quota} strokeWidth={2} />
                  </LineChart>
                </ResponsiveContainer>
              </div>
            </Card.Content>
          </Card>
        </Grid.Column>

        <Grid.Column width={6}>
          <Card fluid className='chart-card'>
            <Card.Content>
              <Header as='h3' style={{ marginBottom: '16px', fontSize: '1em', color: '#1e293b' }}>
                {t('home.system_status.title')}
              </Header>
              <div style={{ lineHeight: '2.5', marginTop: '24px' }}>
                <p style={{ display: 'flex', alignItems: 'center', gap: '0.75em', color: '#475569' }}>
                  <i className='info circle icon' style={{ color: '#6366f1', fontSize: '1.2em' }} />
                  <span style={{ fontWeight: 600, minWidth: '80px' }}>{t('home.system_status.info.name')}:</span>
                  <span>{systemName}</span>
                </p>
                <p style={{ display: 'flex', alignItems: 'center', gap: '0.75em', color: '#475569' }}>
                  <i className='code branch icon' style={{ color: '#10b981', fontSize: '1.2em' }} />
                  <span style={{ fontWeight: 600, minWidth: '80px' }}>{t('home.system_status.info.version')}:</span>
                  <span>{version}</span>
                </p>
                <p style={{ display: 'flex', alignItems: 'center', gap: '0.75em', color: '#475569' }}>
                  <i className='clock outline icon' style={{ color: '#3b82f6', fontSize: '1.2em' }} />
                  <span style={{ fontWeight: 600, minWidth: '80px' }}>{t('home.system_status.info.start_time')}:</span>
                  <span>{getStartTimeString()}</span>
                </p>
                <p style={{ display: 'flex', alignItems: 'center', gap: '0.75em', color: '#475569' }}>
                  <i className='github icon' style={{ color: '#f59e0b', fontSize: '1.2em' }} />
                  <span style={{ fontWeight: 600, minWidth: '80px' }}>{t('home.system_status.info.source')}:</span>
                  <a
                    href='https://github.com/Joe-REAL-0/unique-api'
                    target='_blank'
                    rel='noopener noreferrer'
                    style={{ color: '#6366f1' }}
                  >
                    Unique API
                  </a>
                </p>
              </div>
            </Card.Content>
          </Card>
        </Grid.Column>
      </Grid>
    </div>
  );
};

export default Home;
