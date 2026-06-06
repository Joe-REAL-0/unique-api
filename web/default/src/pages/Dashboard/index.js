import React, { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Card, Grid } from 'semantic-ui-react';
import {
  Bar,
  BarChart,
  CartesianGrid,
  Legend,
  Line,
  LineChart,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from 'recharts';
import { API } from '../../helpers';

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

const Dashboard = () => {
  const { t, i18n } = useTranslation();
  const [data, setData] = useState([]);
  const [summaryData, setSummaryData] = useState({
    todayRequests: 0,
    todayQuota: 0,
    todayTokens: 0,
  });

  useEffect(() => {
    fetchDashboardData();
  }, []);

  const fetchDashboardData = async () => {
    try {
      const response = await API.get('/api/user/dashboard');
      if (response.data.success) {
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

  const getUniqueModels = () =>
    [...new Set(data.map((item) => item.ModelName))];

  const timeSeriesData = processTimeSeriesData();
  const modelData = processModelData();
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

  return (
    <div className='dashboard-container'>
      <Grid columns={3} stackable className='charts-grid'>
        <Grid.Column>
          <Card fluid className='chart-card'>
            <Card.Content>
              <Card.Header style={{ fontSize: '0.85em', color: '#64748b', textTransform: 'uppercase', letterSpacing: '0.05em', fontWeight: 600 }}>
                {t('dashboard.charts.requests.title')}
              </Card.Header>
              <div style={{ fontSize: '1.8em', fontWeight: 700, color: '#1e293b', margin: '4px 0' }}>
                {summaryData.todayRequests}
              </div>
              <div className='chart-container' style={{ padding: '8px 0' }}>
                <ResponsiveContainer width='100%' height={80}>
                  <LineChart data={timeSeriesData}>
                    <Line
                      type='monotone'
                      dataKey='requests'
                      stroke={chartColors.requests}
                      strokeWidth={2}
                      dot={false}
                    />
                  </LineChart>
                </ResponsiveContainer>
              </div>
            </Card.Content>
          </Card>
        </Grid.Column>

        <Grid.Column>
          <Card fluid className='chart-card'>
            <Card.Content>
              <Card.Header style={{ fontSize: '0.85em', color: '#64748b', textTransform: 'uppercase', letterSpacing: '0.05em', fontWeight: 600 }}>
                {t('dashboard.charts.quota.title')}
              </Card.Header>
              <div style={{ fontSize: '1.8em', fontWeight: 700, color: '#1e293b', margin: '4px 0' }}>
                {summaryData.todayQuota.toFixed(3)}
              </div>
              <div className='chart-container' style={{ padding: '8px 0' }}>
                <ResponsiveContainer width='100%' height={80}>
                  <LineChart data={timeSeriesData}>
                    <Line
                      type='monotone'
                      dataKey='quota'
                      stroke={chartColors.quota}
                      strokeWidth={2}
                      dot={false}
                    />
                  </LineChart>
                </ResponsiveContainer>
              </div>
            </Card.Content>
          </Card>
        </Grid.Column>

        <Grid.Column>
          <Card fluid className='chart-card'>
            <Card.Content>
              <Card.Header style={{ fontSize: '0.85em', color: '#64748b', textTransform: 'uppercase', letterSpacing: '0.05em', fontWeight: 600 }}>
                {t('dashboard.charts.tokens.title')}
              </Card.Header>
              <div style={{ fontSize: '1.8em', fontWeight: 700, color: '#1e293b', margin: '4px 0' }}>
                {summaryData.todayTokens.toLocaleString()}
              </div>
              <div className='chart-container' style={{ padding: '8px 0' }}>
                <ResponsiveContainer width='100%' height={80}>
                  <LineChart data={timeSeriesData}>
                    <Line
                      type='monotone'
                      dataKey='tokens'
                      stroke={chartColors.tokens}
                      strokeWidth={2}
                      dot={false}
                    />
                  </LineChart>
                </ResponsiveContainer>
              </div>
            </Card.Content>
          </Card>
        </Grid.Column>
      </Grid>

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
    </div>
  );
};

export default Dashboard;
