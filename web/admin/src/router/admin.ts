import type { RouteRecordRaw } from 'vue-router'
import { tr } from '@/i18n'

// meta.title 在模块加载时求值（main.ts 已先加载词典）；切换语言整页刷新，无需响应式
const adminRoutes: RouteRecordRaw[] = [
  {
    path: '/admin/setup',
    name: 'AdminSetup',
    component: () => import('@/views/SetupPage.vue'),
    meta: { requiresAuth: false, title: tr('route.setup') },
  },
  {
    path: '/admin/login',
    name: 'AdminLogin',
    component: () => import('@/views/LoginPage.vue'),
    meta: { requiresAuth: false, title: tr('route.login') },
  },
  {
    path: '/admin',
    component: () => import('@/views/AdminLayout.vue'),
    meta: { requiresAuth: true },
    children: [
      {
        path: '',
        name: 'AdminDashboard',
        // 总览 = 原「工作台」+「仪表盘」合并；路由名沿用 AdminDashboard（登录落地 / 403 / 错误边界都跳这里）
        component: () => import('@/views/OverviewPage.vue'),
        meta: { title: tr('route.dashboard'), perm: 'dashboard:view' },
      },
      {
        // 旧「工作台」独立页已并入总览，URL 保留重定向兼容（书签 / 通知里的历史链接）
        path: 'workbench',
        redirect: { name: 'AdminDashboard' },
      },
      {
        // 权限不足的落地页：路由守卫拦截越权访问后跳到这里。
        // 接口层本就会 403，但直接给一个空白页加一片报错的体验很差。
        path: '403',
        name: 'AdminForbidden',
        component: () => import('@/views/ForbiddenPage.vue'),
        meta: { title: tr('route.forbidden') },
      },
      {
        path: 'profile',
        name: 'AdminProfile',
        component: () => import('@/views/system/ProfilePage.vue'),
        meta: { title: tr('route.profile') },
      },
      {
        path: 'users',
        name: 'AdminUsers',
        component: () => import('@/views/system/UsersPage.vue'),
        meta: { title: tr('route.users'), perm: 'user:view', keepAlive: true },
      },
      {
        path: 'plugins',
        name: 'AdminPlugins',
        component: () => import('@/views/system/PluginsPage.vue'),
        meta: { title: tr('route.plugins'), perm: 'system:plugin' },
      },
      {
        // JS 任务插件（运行时上传的 plugin.js）：上传/版本/启停/配置/路由预览。
        // 页面入口收敛在 plugin:upload（只读预览也归上传者）；启停/激活由后端 plugin:manage 校验
        path: 'js-plugins',
        name: 'AdminJSPlugins',
        component: () => import('@/views/system/JSPluginsPage.vue'),
        meta: { title: tr('route.jsPlugins'), perm: 'plugin:upload', keepAlive: true },
      },
      {
        path: 'models',
        name: 'AdminModels',
        component: () => import('@/views/ai/ModelsPage.vue'),
        meta: { title: tr('route.models'), perm: 'model:view', keepAlive: true },
      },
      {
        // 工具调用价格表（全局配置页）：入口在模型列表页右上角，不进侧边菜单
        path: 'models/tool-pricing',
        name: 'AdminModelToolPricing',
        component: () => import('@/views/ai/ToolPricingPage.vue'),
        meta: { title: tr('route.toolPricing'), perm: 'model:view', keepAlive: true, keepAliveParents: ['AdminModels'] },
      },
      {
        path: 'model-groups',
        name: 'AdminModelGroups',
        component: () => import('@/views/ai/ModelGroupsPage.vue'),
        meta: { title: tr('route.modelGroups'), perm: 'model:view', keepAlive: true },
      },
      {
        path: 'channels',
        name: 'AdminChannels',
        component: () => import('@/views/ai/ChannelsPage.vue'),
        meta: { title: tr('route.channels'), perm: 'channel:view', keepAlive: true },
      },
      {
        path: 'channels/:id',
        name: 'AdminChannelDetail',
        component: () => import('@/views/ai/ChannelDetailPage.vue'),
        // keepAliveParents：停留在本页期间，这些列表页的 keep-alive 缓存继续保留（返回时恢复筛选/分页）
        meta: { title: tr('route.channelDetail'), perm: 'channel:view', keepAliveParents: ['AdminChannels'] },
      },
      {
        path: 'usage-logs',
        name: 'AdminUsageLogs',
        component: () => import('@/views/tenant/UsageLogsPage.vue'),
        meta: { title: tr('route.usageLogs'), perm: 'billing:view', keepAlive: true },
      },
      {
        path: 'transactions',
        name: 'AdminTransactions',
        component: () => import('@/views/finance/TransactionsPage.vue'),
        meta: { title: tr('route.transactions'), perm: 'billing:view', keepAlive: true },
      },
      {
        path: 'orders',
        name: 'AdminOrders',
        component: () => import('@/views/finance/OrdersPage.vue'),
        meta: { title: tr('route.orders'), perm: 'order:view', keepAlive: true },
      },
      {
        // 旧"支付设置"独立页已并入系统设置（payment 分类），URL 保留重定向兼容
        path: 'payment-settings',
        redirect: { name: 'AdminSettings' },
      },
      {
        path: 'payment-channels',
        name: 'AdminPaymentChannels',
        component: () => import('@/views/finance/PaymentChannelsPage.vue'),
        meta: { title: tr('route.paymentChannels'), perm: 'payment:view' },
      },
      {
        path: 'redemptions',
        name: 'AdminRedemptions',
        component: () => import('@/views/finance/RedemptionsPage.vue'),
        meta: { title: tr('route.redemptions'), perm: 'redemption:view', keepAlive: true },
      },
      {
        path: 'promo-codes',
        name: 'AdminPromoCodes',
        component: () => import('@/views/finance/PromoCodesPage.vue'),
        meta: { title: tr('route.promoCodes'), perm: 'promo:view', keepAlive: true },
      },
      {
        path: 'sessions',
        name: 'AdminSessions',
        component: () => import('@/views/security/SessionsPage.vue'),
        meta: { title: tr('route.sessions'), perm: 'user:edit', keepAlive: true },
      },
      {
        path: 'permissions',
        name: 'AdminPermissions',
        component: () => import('@/views/security/PermissionsPage.vue'),
        meta: { title: tr('route.permissions'), superOnly: true },
      },
      {
        path: 'login-history',
        name: 'AdminLoginHistory',
        component: () => import('@/views/security/LoginHistoryPage.vue'),
        meta: { title: tr('route.loginHistory'), perm: 'audit:view', keepAlive: true },
      },
      {
        path: 'tenant-login-history',
        name: 'AdminTenantLoginHistory',
        component: () => import('@/views/security/TenantLoginHistoryPage.vue'),
        meta: { title: tr('route.tenantLoginHistory'), perm: 'audit:view', keepAlive: true },
      },
      {
        path: 'task-logs',
        name: 'AdminTaskLogs',
        component: () => import('@/views/ai/TaskLogsPage.vue'),
        meta: { title: tr('route.taskLogs'), perm: 'task:view', keepAlive: true },
      },
      {
        path: 'tenants',
        name: 'AdminTenants',
        component: () => import('@/views/tenant/TenantsPage.vue'),
        meta: { title: tr('route.tenants'), perm: 'tenant:view', keepAlive: true },
      },
      {
        path: 'tenants/:id',
        name: 'AdminTenantDetail',
        component: () => import('@/views/tenant/TenantDetailPage.vue'),
        meta: { title: tr('route.tenantDetail'), perm: 'tenant:view', keepAliveParents: ['AdminTenants'] },
      },
      {
        path: 'tenant-levels',
        name: 'AdminTenantLevels',
        component: () => import('@/views/tenant/TenantLevelsPage.vue'),
        meta: { title: tr('route.tenantLevels'), perm: 'tenant:view', keepAlive: true },
      },
      {
        path: 'members',
        name: 'AdminMembers',
        component: () => import('@/views/tenant/MembersPage.vue'),
        meta: { title: tr('route.members'), perm: 'member:view', keepAlive: true },
      },
      {
        path: 'members/:id',
        name: 'AdminMemberDetail',
        component: () => import('@/views/tenant/MemberDetailPage.vue'),
        // 成员详情也能从租户详情进入（租户列表 → 租户详情 → 成员详情），两条来路的列表都保留
        meta: { title: tr('route.memberDetail'), perm: 'member:view', keepAliveParents: ['AdminMembers', 'AdminTenants'] },
      },
      {
        path: 'audit',
        name: 'AdminAudit',
        component: () => import('@/views/security/AuditPage.vue'),
        meta: { title: tr('route.audit'), perm: 'audit:view', keepAlive: true },
      },
      {
        path: 'request-audit-logs',
        name: 'AdminRequestAuditLogs',
        component: () => import('@/views/security/RequestAuditLogsPage.vue'),
        meta: { title: tr('route.requestAuditLogs'), perm: 'audit:view', keepAlive: true },
      },
      {
        path: 'ai-analysis',
        name: 'AdminAiAnalysis',
        component: () => import('@/views/security/ai-analysis/index.vue'),
        meta: { title: tr('route.aiAnalysis'), perm: 'ai_analysis:view' },
      },
      {
        path: 'notification-templates',
        name: 'AdminNotificationTemplates',
        component: () => import('@/views/operation/NotificationTemplatesPage.vue'),
        meta: { title: tr('route.notificationTemplates'), perm: 'operation:view', keepAlive: true },
      },
      {
        path: 'messages',
        name: 'AdminMessages',
        component: () => import('@/views/operation/MessagesPage.vue'),
        meta: { title: tr('route.messages'), perm: 'operation:view', keepAlive: true },
      },
      {
        path: 'email-logs',
        name: 'AdminEmailLogs',
        component: () => import('@/views/operation/EmailLogsPage.vue'),
        meta: { title: tr('route.emailLogs'), perm: 'operation:view', keepAlive: true },
      },
      {
        path: 'announcements',
        name: 'AdminAnnouncements',
        component: () => import('@/views/operation/AnnouncementsPage.vue'),
        meta: { title: tr('route.announcements'), perm: 'operation:view', keepAlive: true },
      },
      {
        path: 'tickets',
        name: 'AdminTickets',
        component: () => import('@/views/operation/TicketsPage.vue'),
        meta: { title: tr('route.tickets'), perm: 'support:view', keepAlive: true },
      },
      {
        path: 'feedback',
        name: 'AdminFeedback',
        component: () => import('@/views/operation/FeedbackPage.vue'),
        meta: { title: tr('route.feedback'), perm: 'support:view', keepAlive: true },
      },
      {
        path: 'settings',
        name: 'AdminSettings',
        component: () => import('@/views/system/SettingsPage.vue'),
        meta: { title: tr('route.settings'), perm: 'system:view' },
      },
      {
        path: 'about',
        name: 'AdminAbout',
        component: () => import('@/views/system/AboutPage.vue'),
        meta: { title: tr('route.about') },
      },
      {
        path: 'files',
        name: 'AdminFiles',
        component: () => import('@/views/system/FilesPage.vue'),
        meta: { title: tr('route.files'), perm: 'file:view', keepAlive: true },
      },
      {
        path: 'help-categories',
        name: 'AdminHelpCategories',
        component: () => import('@/views/system/HelpCategoriesPage.vue'),
        meta: { title: tr('route.helpCategories'), perm: 'support:view', keepAlive: true },
      },
      {
        path: 'help-articles',
        name: 'AdminHelpArticles',
        component: () => import('@/views/system/HelpArticlesPage.vue'),
        meta: { title: tr('route.helpArticles'), perm: 'support:view', keepAlive: true },
      },
      {
        path: 'changelogs',
        name: 'AdminChangelogs',
        component: () => import('@/views/operation/ChangelogsPage.vue'),
        meta: { title: tr('route.changelogs'), perm: 'operation:view', keepAlive: true },
      },
      {
        path: 'agreements',
        name: 'AdminAgreements',
        component: () => import('@/views/operation/AgreementsPage.vue'),
        meta: { title: tr('route.agreements'), perm: 'system:view', keepAlive: true },
      },
      {
        path: 'realtime',
        name: 'AdminRealtimeMonitor',
        component: () => import('@/views/monitor/RealtimeMonitorPage.vue'),
        meta: { title: tr('route.realtime'), perm: 'monitor:view' },
      },
      {
        path: 'monitor',
        name: 'AdminMonitor',
        component: () => import('@/views/monitor/MonitorPage.vue'),
        meta: { title: tr('route.monitor'), perm: 'monitor:view' },
      },
      {
        path: 'traffic-flow',
        name: 'AdminTrafficFlow',
        component: () => import('@/views/monitor/TrafficFlowPage.vue'),
        meta: { title: tr('route.trafficFlow'), perm: 'monitor:view' },
      },
      {
        path: 'model-performance',
        name: 'AdminModelPerformance',
        component: () => import('@/views/monitor/ModelPerformancePage.vue'),
        meta: { title: tr('route.modelPerformance'), perm: 'monitor:view' },
      },
      {
        path: 'alert-rules',
        name: 'AdminAlertRules',
        component: () => import('@/views/monitor/AlertRulesPage.vue'),
        meta: { title: tr('route.alertRules'), perm: 'monitor:view', keepAlive: true },
      },
      {
        path: 'alert-events',
        name: 'AdminAlertEvents',
        component: () => import('@/views/monitor/AlertEventsPage.vue'),
        meta: { title: tr('route.alertEvents'), perm: 'monitor:view', keepAlive: true },
      },
      {
        path: 'error-logs',
        name: 'AdminErrorLogs',
        component: () => import('@/views/monitor/ErrorLogsPage.vue'),
        meta: { title: tr('route.errorLogs'), perm: 'monitor:view', keepAlive: true },
      },
      {
        path: 'channel-errors',
        name: 'AdminChannelErrors',
        component: () => import('@/views/monitor/ChannelErrorsPage.vue'),
        meta: { title: tr('route.channelErrors'), perm: 'monitor:view', keepAlive: true },
      },
      {
        path: 'content-filter-logs',
        name: 'AdminContentFilterLogs',
        component: () => import('@/views/monitor/ContentFilterLogsPage.vue'),
        meta: { title: tr('route.contentFilterLogs'), perm: 'audit:view', keepAlive: true },
      },
      {
        path: 'cron-jobs',
        name: 'AdminCronJobs',
        component: () => import('@/views/monitor/CronJobsPage.vue'),
        meta: { title: tr('route.cronJobs'), perm: 'system:view', keepAlive: true },
      },
    ],
  },
]

export default adminRoutes
