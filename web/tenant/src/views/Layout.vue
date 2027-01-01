<script setup lang="ts">
import { ref, computed, onMounted, onBeforeUnmount, provide, watch } from 'vue'
import { useRouter, useRoute } from 'vue-router'
import { useTenantAuthStore } from '@/stores/tenant-auth'
import { useThemeStore, type ThemeMode } from '@/stores/theme'
import { useNotificationCount } from '@/composables/useNotificationCount'
import { useAnnouncementRead } from '@/composables/useAnnouncementRead'
import { usePublicSettings } from '@/composables/usePublicSettings'
import { useWatermark } from '@/composables/useWatermark'
import { createPoller } from '@/composables/usePolling'
import { formatBilling } from '@/composables/useCurrency'
import { tr } from '@/i18n'
import { toast } from '@/utils/toast'
import Icon from '@/components/common/Icon.vue'
import LanguageSwitcher from '@/components/common/LanguageSwitcher.vue'
import MaintenanceBanner from '@/components/common/MaintenanceBanner.vue'
import RouteErrorBoundary from '@/components/common/RouteErrorBoundary.vue'
import { marked } from 'marked'
import { sanitizeHtml } from '@/utils/sanitize'
import request from '@/utils/request'

const router = useRouter()
const route = useRoute()
const authStore = useTenantAuthStore()
const themeStore = useThemeStore()

// --- 主题切换（点击循环：浅色 → 深色 → 跟随系统）---
const themeOptions: Array<{ value: ThemeMode; label: string; icon: string }> = [
	{ value: 'light', label: tr('layout.theme.light'), icon: 'sun' },
	{ value: 'dark', label: tr('layout.theme.dark'), icon: 'moon' },
	{ value: 'auto', label: tr('layout.theme.system'), icon: 'desktop' },
]
const currentThemeOption = computed(
	() => themeOptions.find((o) => o.value === themeStore.mode) ?? themeOptions[0],
)

function cycleTheme() {
	const idx = themeOptions.findIndex((o) => o.value === themeStore.mode)
	themeStore.setMode(themeOptions[(idx + 1) % themeOptions.length].value)
}

const sidebarCollapsed = ref(false)
const mobileOpen = ref(false)
const userMenuOpen = ref(false)
const messagePanelOpen = ref(false)
const messageTab = ref<'notifications' | 'announcements'>('notifications')
const recentNotifications = ref<any[]>([])
const recentNotificationsLoading = ref(false)
const announceDetailItem = ref<any>(null)
const consoleAnnouncements = ref<any[]>([])
const { unreadCount: announceUnreadCount, markAsRead: markAnnouncementRead, markAllRead: markAllAnnouncementsRead, isRead: isAnnouncementRead } = useAnnouncementRead(consoleAnnouncements)
// 公告轮询：页面隐藏时暂停，恢复可见时按剩余时间续排
const announcementPoller = createPoller(fetchAnnouncements, 30 * 60 * 1000)
const walletBalance = ref<string>('')
// 钱包余额轮询：页面隐藏时暂停，恢复可见时按剩余时间续排
const walletPoller = createPoller(fetchWalletBalance, 5 * 60 * 1000)
const memberQuota = ref<{ used: number; limit: number } | null>(null)
const { unreadCount, decrement: decrementNotificationUnread, reset: resetNotificationUnread, startPolling: startNotificationPolling, stopPolling: stopNotificationPolling, setOnNewNotification } = useNotificationCount()
const totalMessageUnread = computed(() => unreadCount.value + announceUnreadCount.value)
setOnNewNotification((newCount: number) => {
	if (newCount > 0) {
		toast.info(tr('layout.notification.receivedNew', { n: newCount }))
	}
})

const { settings: publicSettings, fetchSettings: fetchPublicSettings } = usePublicSettings()
const demoMessage = ref('')
const { mount: mountWatermark, unmount: unmountWatermark } = useWatermark(demoMessage)

const currentUser = computed(() => ({
	username: authStore.user?.username || '',
	role: authStore.user?.role || '',
}))

const tenantInfo = computed(() => ({
	name: authStore.tenant?.name || '',
	code: authStore.tenant?.code || '',
}))

// 从路由配置中读取菜单项，路由 meta 中的 sort 字段决定是否显示在菜单中
interface NavItem {
	label: string
	path: string
	icon: string
	badge?: string
}

const navItems = computed<NavItem[]>(() => {
	const role = authStore.user?.role || 'member'
	return router.getRoutes()
		.filter(r => r.meta.sort !== undefined)
		.filter(r => r.path !== '/tenant/docs')
		.filter(r => {
			const roles = r.meta.roles as string[] | undefined
			return !roles || roles.includes(role)
		})
		.sort((a, b) => (a.meta.sort as number) - (b.meta.sort as number))
		.map(r => ({
			label: r.meta.title as string,
			path: r.path,
			icon: r.meta.icon as string,
			badge: r.meta.badge as string | undefined,
		}))
})

const canViewWallet = computed(() => authStore.isManager)
const activePath = computed(() => route.path)
const pageTitle = computed(() => {
		const matched = route.matched
		const leaf = matched[matched.length - 1]
		return (leaf?.meta?.title as string) || navItems.value.find((i) => isActive(i.path))?.label || tr('route.dashboard.title')
	})

// 返回按钮注册机制（使用 provide/inject）
const backButtonConfig = ref<{
	show: boolean
	title: string
	handler: () => void
} | null>(null)

// 提供给子页面的注册方法
function registerBackButton(config: { title: string; handler: () => void }) {
	backButtonConfig.value = {
		show: true,
		title: config.title,
		handler: config.handler,
	}
}

// 提供给子页面的取消注册方法
function unregisterBackButton() {
	backButtonConfig.value = null
}

// 通过 provide 暴露给子组件
provide('registerBackButton', registerBackButton)
provide('unregisterBackButton', unregisterBackButton)

// 监听路由变化，清空返回按钮配置
watch(() => route.path, () => {
	backButtonConfig.value = null
})

const showBackButton = computed(() => backButtonConfig.value?.show ?? false)
const backButtonTitle = computed(() => backButtonConfig.value?.title ?? tr('layout.common.back'))
// 消息按钮读屏文案：未读数>99 显示 99+
const messagesAria = computed(() =>
	totalMessageUnread.value > 0
		? tr('layout.messages.ariaUnread', { n: totalMessageUnread.value > 99 ? '99+' : totalMessageUnread.value })
		: tr('layout.messages.title'),
)
function handleBack() {
	backButtonConfig.value?.handler()
}

function isActive(path: string): boolean {
	return activePath.value === path || activePath.value.startsWith(path + '/') || route.meta.parentPath === path
}

function toggleSidebar() {
	sidebarCollapsed.value = !sidebarCollapsed.value
}

function toggleMobile() {
	mobileOpen.value = !mobileOpen.value
}

function closeMobile() {
	mobileOpen.value = false
}

// skip-link 不能走 href 锚点跳转：本项目是 hash 路由，改 hash 会触发路由导航
function skipToMain() {
	document.getElementById('main-content')?.focus()
}

function toggleUserMenu() {
	userMenuOpen.value = !userMenuOpen.value
}

function closeUserMenu() {
	userMenuOpen.value = false
}

function toggleMessagePanel() {
	messagePanelOpen.value = !messagePanelOpen.value
	if (messagePanelOpen.value) {
		if (unreadCount.value === 0 && announceUnreadCount.value > 0) {
			messageTab.value = 'announcements'
		} else {
			messageTab.value = 'notifications'
			fetchRecentNotifications()
		}
	}
}

function switchMessageTab(tab: 'notifications' | 'announcements') {
	messageTab.value = tab
	if (tab === 'notifications') {
		fetchRecentNotifications()
	}
}

async function fetchRecentNotifications() {
	recentNotificationsLoading.value = true
	try {
		const res: any = await request.get('/tenant/notifications', {
			params: { page: 1, page_size: 5 },
			_suppressErrorMsg: true,
		} as any)
		const raw = res.data?.data
		recentNotifications.value = Array.isArray(raw) ? raw : (raw?.data || raw?.list || [])
	} catch {
		recentNotifications.value = []
	} finally {
		recentNotificationsLoading.value = false
	}
}

async function handleRecentNotificationClick(item: any) {
	if (!item.is_read) {
		try {
			await request.post(`/tenant/notifications/${item.id}/read`)
			item.is_read = true
			decrementNotificationUnread()
		} catch {
			// silently ignore
		}
	}
	messagePanelOpen.value = false
	router.push('/tenant/notifications')
}

async function markAllNotificationsRead() {
	try {
		await request.post('/tenant/notifications/read-all')
		recentNotifications.value.forEach((n) => { n.is_read = true })
		resetNotificationUnread()
	} catch {
		// silently ignore
	}
}

function openAnnouncementDetail(item: any) {
	markAnnouncementRead(item.id)
	announceDetailItem.value = item
	messagePanelOpen.value = false
}

function closeAnnouncementDetail() {
	announceDetailItem.value = null
}

function renderMarkdown(text: string): string {
	return sanitizeHtml(marked.parse(text) as string)
}

async function handleLogout() {
	stopNotificationPolling()
	announcementPoller.stop()
	await authStore.logout()
	router.push('/tenant/login')
}

function handleNavClick() {
	if (mobileOpen.value) {
		setTimeout(closeMobile, 150)
	}
}

// Close user menu on outside click
function handleClickOutside(e: MouseEvent) {
	const target = e.target as HTMLElement
	if (!target.closest('[data-user-menu]')) {
		userMenuOpen.value = false
	}
	if (!target.closest('[data-message-panel]')) {
		messagePanelOpen.value = false
	}
}

async function fetchAnnouncements() {
	try {
		const res = await request.get('/tenant/announcements')
		const list = res.data?.data?.list || []
		consoleAnnouncements.value = list.filter((a: any) => a.display_position === 'console' || a.display_position === 'both')
	} catch {
		// silently ignore
	}
}

async function fetchWalletBalance() {
	try {
		const res = await request.get('/tenant/wallet')
		const w = res.data?.data
		if (w) {
			const bal = w.available_balance ?? w.balance ?? 0
			walletBalance.value = bal >= 100 ? formatBilling(bal, 0) : formatBilling(bal, 2)
		}
	} catch {
		// silently ignore
	}
}

async function fetchMemberQuota() {
	try {
		const res = await request.get('/tenant/personal-dashboard')
		const q = res.data?.data?.quota
		if (q && q.quota_type !== 'none') {
			memberQuota.value = { used: q.quota_used ?? 0, limit: q.quota_limit ?? 0 }
		} else {
			memberQuota.value = null
		}
	} catch {
		// silently ignore
	}
}

onMounted(async () => {
	authStore.loadFromStorage()
	// 刷新组织信息快照：长会话靠 token 续命不会重新拉租户信息，若期间启用了团队功能，
	// localStorage 旧快照会让成员管理等页面误显「团队功能未启用」（组织页实时 fetch 则显示已启用，自相矛盾）
	authStore.refreshOrgInfo().catch(() => {})
	document.addEventListener('click', handleClickOutside)
	fetchAnnouncements()
	announcementPoller.start()
	startNotificationPolling()
	if (canViewWallet.value) {
		fetchWalletBalance()
		walletPoller.start()
	} else {
		fetchMemberQuota()
	}

	await fetchPublicSettings()
	if (publicSettings.site_name && route.meta.title) {
		document.title = `${pageTitle.value} — ${publicSettings.site_name}`
	}
	if (publicSettings.demo_mode) {
		demoMessage.value = publicSettings.demo_message || tr('layout.demo.defaultMessage')
		mountWatermark(document.body)
	}
})

onBeforeUnmount(() => {
	document.removeEventListener('click', handleClickOutside)
	stopNotificationPolling()
	announcementPoller.stop()
	walletPoller.stop()
	unmountWatermark()
})
</script>

<template>
	<div class="tenant-layout min-h-screen overflow-x-clip">
	<!-- Skip Link：读屏/键盘用户按 Tab 的第一站，跳过侧栏直达主内容 -->
		<a href="#main-content" class="skip-link" @click.prevent="skipToMain">{{ $t('layout.a11y.skipToMain') }}</a>
	<!-- Maintenance Banner -->
		<MaintenanceBanner />

		<!-- Background Decoration -->
		<div class="pointer-events-none fixed inset-0 bg-mesh-gradient"></div>

		<!-- Sidebar -->
		<aside
			class="sidebar"
			:class="[
				sidebarCollapsed ? 'w-[76px]' : 'w-64',
				{ 'sidebar-mobile-hidden': !mobileOpen }
			]"
		>
			<!-- Sidebar Header -->
			<div class="sidebar-header">
				<img src="/logo.svg" alt="Team-API logo" class="h-10 w-10 flex-shrink-0 object-contain" />
				<transition name="fade">
					<div v-if="!sidebarCollapsed" class="flex min-w-0 flex-col overflow-hidden">
						<span class="text-lg font-bold text-ink truncate" :title="tenantInfo.name">{{ tenantInfo.name }}</span>
						<span class="text-xs text-ink-3 font-mono truncate">{{ tenantInfo.code }}</span>
					</div>
				</transition>
			</div>

			<!-- Navigation -->
			<nav class="sidebar-nav scrollbar-hide" :aria-label="$t('layout.nav.mainNavAria')">
				<div class="sidebar-section">
					<router-link
						v-for="item in navItems"
						:key="item.path"
						:to="item.path"
						class="sidebar-link mb-1"
						:class="{ 'sidebar-link-active': isActive(item.path) }"
						:title="sidebarCollapsed ? item.label : undefined"
						@click="handleNavClick"
					>
						<Icon
							:name="item.icon"
							size="md"
							class="h-5 w-5 flex-shrink-0"
						/>
						<transition name="fade">
							<span v-if="!sidebarCollapsed" class="truncate">{{ item.label }}</span>
						</transition>
						<transition name="fade">
							<span
								v-if="!sidebarCollapsed && item.badge"
								class="ml-auto text-base"
								style="filter: drop-shadow(0 0 2px rgba(251, 191, 36, 0.6));"
							>
								{{ item.badge }}
							</span>
						</transition>
					</router-link>
				</div>
			</nav>

			<!-- Sidebar Footer -->
			<div class="mt-auto p-3">
				<button
					@click="toggleSidebar"
					class="sidebar-toggle"
					:class="sidebarCollapsed ? 'justify-center px-0' : 'justify-start gap-3 px-3.5'"
					:title="sidebarCollapsed ? $t('layout.nav.expandMenu') : $t('layout.nav.collapseMenu')"
					:aria-expanded="!sidebarCollapsed"
					:aria-label="sidebarCollapsed ? $t('layout.nav.expandMenu') : $t('layout.nav.collapseMenu')"
				>
					<Icon :name="sidebarCollapsed ? 'chevronDoubleRight' : 'chevronDoubleLeft'" size="md" class="flex-shrink-0" />
					<transition name="fade">
						<span v-if="!sidebarCollapsed">{{ $t('layout.nav.collapseMenu') }}</span>
					</transition>
				</button>
			</div>
		</aside>

		<!-- Mobile Overlay -->
		<transition name="fade">
			<div
				v-if="mobileOpen"
				class="fixed inset-0 z-30 bg-black/25 backdrop-blur-[2px] lg:hidden"
				@click="closeMobile"
			></div>
		</transition>

		<!-- Main Content Area -->
		<div
			class="tenant-shell relative min-h-screen transition-all duration-300"
			:class="[sidebarCollapsed ? 'lg:ml-[116px]' : 'lg:ml-[296px]']"
		>
			<!-- Header -->
			<header class="sticky top-0 z-[25] px-3 pt-3 md:px-5 md:pt-5">
				<div class="glass topbar-glass relative flex h-16 items-center justify-between rounded-2xl border border-line px-3 shadow-glass-sm md:px-5">
					<!-- Left: Mobile Menu + Title -->
					<div class="flex min-w-0 items-center gap-3">
						<!-- Mobile: 返回按钮或菜单按钮 -->
						<button
							v-if="showBackButton"
							@click="handleBack"
							class="btn-ghost btn-icon lg:hidden"
							:title="backButtonTitle"
							:aria-label="backButtonTitle"
						>
							<Icon name="chevronLeft" size="md" />
						</button>
						<button
							v-else
							@click="toggleMobile"
							class="btn-ghost btn-icon lg:hidden"
							:aria-expanded="mobileOpen"
							:aria-label="mobileOpen ? $t('layout.nav.closeMenu') : $t('layout.nav.openMenu')"
						>
							<Icon name="menu" size="md" />
						</button>

						<!-- Desktop: 返回按钮 + 标题 -->
						<div class="hidden min-w-0 lg:flex lg:items-center lg:gap-2">
							<button
								v-if="showBackButton"
								@click="handleBack"
								class="btn-ghost btn-icon flex-shrink-0 text-ink-3 hover:text-ink-2"
								:title="backButtonTitle"
								:aria-label="backButtonTitle"
							>
								<Icon name="chevronLeft" size="md" />
							</button>
							<h1 class="truncate text-base font-semibold text-ink">{{ pageTitle }}</h1>
						</div>
					</div>

					<!-- Right: Actions -->
					<div class="topbar-actions flex items-center gap-2">
						<router-link
							to="/tenant/docs"
							class="docs-nav-entry"
							:class="{ 'docs-nav-entry-active': isActive('/tenant/docs') }"
							:title="$t('route.docs.title')"
						>
							<Icon name="bookOpen" size="md" />
							<span class="hidden lg:inline">{{ $t('route.docs.title') }}</span>
							<span class="docs-nav-badge hidden xl:inline-flex">DOCS</span>
						</router-link>

						<!-- Wallet Capsule -->
						<router-link
							v-if="canViewWallet"
							to="/tenant/wallet"
							class="topbar-wallet flex h-10 items-center gap-1.5 rounded-full px-3"
							:title="$t('route.wallet.title')"
						>
							<Icon name="wallet" size="sm" />
							<span class="text-xs font-semibold tracking-tight">{{ walletBalance || formatBilling(0, 2) }}</span>
						</router-link>
						<!-- Member Quota Capsule -->
						<router-link
							v-if="!canViewWallet && memberQuota"
							to="/tenant/personal-dashboard"
							class="topbar-wallet flex h-9 items-center gap-1.5 rounded-full px-3"
							:title="$t('layout.topbar.quota')"
						>
							<Icon name="chart" size="sm" />
							<span class="text-xs font-semibold tracking-tight">${{ memberQuota.limit > 0 ? (memberQuota.used / memberQuota.limit * 100).toFixed(0) : 0 }}%</span>
						</router-link>

						<!-- Unified Messages: Notifications + Announcements -->
						<div class="sm:relative" data-message-panel>
							<button
								@click="toggleMessagePanel"
								class="topbar-icon-button relative flex h-10 w-10 items-center justify-center rounded-full"
								:title="$t('layout.messages.title')"
								:aria-expanded="messagePanelOpen"
								:aria-label="messagesAria"
							>
								<Icon name="bell" size="md" :class="{ 'motion-safe:animate-swing': totalMessageUnread > 0 }" />
								<span
									v-if="totalMessageUnread > 0"
									class="absolute -top-0.5 -right-0.5 flex h-4 min-w-[1rem] items-center justify-center rounded-full bg-red-500 px-1 text-[10px] font-medium text-white ring-2 ring-white"
								>
									{{ totalMessageUnread > 99 ? '99+' : totalMessageUnread }}
								</span>
							</button>

							<!-- Unified Message Dropdown Panel -->
							<transition name="fade">
								<div
									v-if="messagePanelOpen"
									class="absolute inset-x-0 top-full mt-2 sm:inset-x-auto sm:right-0 sm:w-96 bg-surface rounded-xl border border-line shadow-lg overflow-hidden z-50 animate-scale-in"
								>
									<!-- Panel Header with Tabs -->
									<div class="flex items-center justify-between gap-2 px-3 py-2.5 border-b border-line-soft">
										<div class="inline-flex items-center gap-1 rounded-lg bg-surface-2 p-0.5" role="tablist">
											<button
												type="button"
												role="tab"
												:aria-selected="messageTab === 'notifications'"
												@click="switchMessageTab('notifications')"
												class="inline-flex items-center gap-1.5 rounded-md px-2.5 py-1 text-xs font-medium transition-colors cursor-pointer"
												:class="messageTab === 'notifications' ? 'bg-surface text-ink shadow-xs' : 'text-ink-3 hover:text-ink-2'"
											>
												<span>{{ $t('layout.messages.tabNotifications') }}</span>
												<span
													v-if="unreadCount > 0"
													class="rounded-full bg-red-500/15 px-1.5 py-0.2 text-[10px] font-semibold text-red-600"
												>
													{{ unreadCount > 99 ? '99+' : unreadCount }}
												</span>
											</button>
											<button
												type="button"
												role="tab"
												:aria-selected="messageTab === 'announcements'"
												@click="switchMessageTab('announcements')"
												class="inline-flex items-center gap-1.5 rounded-md px-2.5 py-1 text-xs font-medium transition-colors cursor-pointer"
												:class="messageTab === 'announcements' ? 'bg-surface text-ink shadow-xs' : 'text-ink-3 hover:text-ink-2'"
											>
												<span>{{ $t('layout.messages.tabAnnouncements') }}</span>
												<span
													v-if="announceUnreadCount > 0"
													class="rounded-full bg-red-500/15 px-1.5 py-0.2 text-[10px] font-semibold text-red-600"
												>
													{{ announceUnreadCount > 99 ? '99+' : announceUnreadCount }}
												</span>
											</button>
										</div>

										<button
											v-if="messageTab === 'notifications' && unreadCount > 0"
											type="button"
											@click="markAllNotificationsRead"
											class="text-xs text-primary-600 hover:text-primary-700 font-medium cursor-pointer"
										>
											{{ $t('layout.messages.markAllRead') }}
										</button>
										<button
											v-else-if="messageTab === 'announcements' && announceUnreadCount > 0"
											type="button"
											@click="markAllAnnouncementsRead"
											class="text-xs text-primary-600 hover:text-primary-700 font-medium cursor-pointer"
										>
											{{ $t('layout.messages.markAllRead') }}
										</button>
									</div>

									<!-- Notifications Tab Body -->
									<div v-if="messageTab === 'notifications'" class="max-h-72 overflow-y-auto">
										<div v-if="recentNotificationsLoading && recentNotifications.length === 0" class="px-4 py-8 text-center text-xs text-ink-3">
											{{ $t('layout.common.loading') }}
										</div>
										<div v-else-if="recentNotifications.length === 0" class="px-4 py-8 text-center text-sm text-ink-3">
											{{ $t('layout.messages.emptyNotifications') }}
										</div>
										<button
											v-for="item in recentNotifications"
											:key="item.id"
											type="button"
											@click="handleRecentNotificationClick(item)"
											class="w-full px-4 py-3 flex items-start gap-3 text-left cursor-pointer transition-colors hover:bg-surface-2 border-b border-line-soft last:border-b-0"
										>
											<div
												v-if="!item.is_read"
												class="flex-shrink-0 mt-1.5 h-2 w-2 rounded-full bg-primary-500"
											></div>
											<div v-else class="flex-shrink-0 mt-1.5 h-2 w-2"></div>
											<div class="flex-1 min-w-0">
												<p
													class="text-sm truncate"
													:class="item.is_read ? 'text-ink-3' : 'text-ink font-medium'"
												>
													{{ item.title }}
												</p>
												<p class="text-xs text-ink-3 mt-0.5">{{ item.created_at }}</p>
											</div>
										</button>
									</div>

									<!-- Announcements Tab Body -->
									<div v-else class="max-h-72 overflow-y-auto">
										<div v-if="consoleAnnouncements.length === 0" class="px-4 py-8 text-center text-sm text-ink-3">
											{{ $t('layout.messages.emptyAnnouncements') }}
										</div>
										<button
											v-for="item in consoleAnnouncements"
											:key="item.id"
											type="button"
											@click="openAnnouncementDetail(item)"
											class="w-full px-4 py-3 flex items-start gap-3 text-left cursor-pointer transition-colors hover:bg-surface-2 border-b border-line-soft last:border-b-0"
										>
											<div
												v-if="!isAnnouncementRead(item.id)"
												class="flex-shrink-0 mt-1.5 h-2 w-2 rounded-full bg-primary-500"
											></div>
											<div v-else class="flex-shrink-0 mt-1.5 h-2 w-2"></div>
											<div class="flex-1 min-w-0">
												<p
													class="text-sm truncate"
													:class="isAnnouncementRead(item.id) ? 'text-ink-3' : 'text-ink font-medium'"
												>
													{{ item.title }}
												</p>
												<p class="text-xs text-ink-3 mt-0.5">{{ item.created_at }}</p>
											</div>
										</button>
									</div>

									<!-- Panel Footer -->
									<div class="border-t border-line-soft px-4 py-2.5 text-center bg-surface-2/40">
										<router-link
											to="/tenant/notifications"
											class="inline-flex items-center gap-1 text-xs font-medium text-primary-600 hover:text-primary-700 transition-colors"
											@click="messagePanelOpen = false"
										>
											{{ $t('layout.messages.goToCenter') }}
										</router-link>
									</div>
								</div>
							</transition>
						</div>

						<!-- 语言切换：放在主题切换旁 -->
						<LanguageSwitcher confirm />

						<!-- 皮肤切换：点击循环 浅色 → 深色 → 跟随系统 -->
							<button
								@click="cycleTheme"
								class="topbar-icon-button relative flex h-10 w-10 items-center justify-center rounded-full"
								:title="$t('layout.theme.currentTitle', { label: currentThemeOption.label })"
								:aria-label="$t('layout.theme.switchAria', { label: currentThemeOption.label })"
							>
							<Icon :name="currentThemeOption.icon" size="md" />
						</button>
						<!-- User Menu -->
						<div class="relative" data-user-menu>
						<button
							@click="toggleUserMenu"
							class="topbar-user-button flex items-center gap-2 rounded-xl px-2 py-1.5 transition-colors hover:bg-surface-3"
							aria-haspopup="menu"
							:aria-expanded="userMenuOpen"
						>
							<div class="topbar-user-avatar flex h-8 w-8 items-center justify-center rounded-full bg-gradient-to-br from-primary-500 to-primary-600 text-white text-sm font-medium">
									{{ currentUser.username.charAt(0).toUpperCase() }}
								</div>
								<div class="hidden sm:block text-left">
									<p class="text-sm font-medium text-ink-2">{{ currentUser.username }}</p>
									<p class="text-xs text-ink-3">{{ currentUser.role }}</p>
								</div>
								<Icon name="chevronDown" size="sm" class="text-ink-3" />
							</button>

							<!-- Dropdown -->
							<transition name="fade">
								<div
									v-if="userMenuOpen"
									class="dropdown user-dropdown right-0 mt-2 w-56"
								>
									<div class="border-b border-line-soft px-4 py-3 flex items-center">
										<div class="flex-1 min-w-0">
											<p class="text-sm font-medium text-ink truncate">{{ currentUser.username }}</p>
											<p class="text-xs text-ink-3 truncate">{{ authStore.tenant?.name }}</p>
										</div>
										<router-link
											v-if="authStore.isOwner"
											to="/tenant/organization"
											class="ml-2 rounded-lg border border-line px-2 py-1 text-xs text-ink-3 hover:border-primary-300 hover:text-primary-500 transition-colors"
											@click.stop="closeUserMenu"
										>
											{{ $t('layout.user.settings') }}
										</router-link>
									</div>
									<router-link
										to="/tenant/profile"
										class="dropdown-item"
										@click="closeUserMenu"
									>
										<Icon name="user" size="sm" class="text-ink-3" />
										{{ $t('route.profile.title') }}
									</router-link>
									<button
										@click="handleLogout"
										class="dropdown-item w-full text-red-600 hover:bg-red-50"
									>
										<Icon name="logout" size="sm" class="text-red-400" />
										{{ $t('layout.user.signOut') }}
									</button>
								</div>
							</transition>
						</div>
					</div>
				</div>
			</header>

			<!-- Page Content -->
			<!-- id/tabindex 是读屏与 skip-link 的锚点：路由切换后 router.afterEach 会把焦点移到这里 -->
			<main
				id="main-content"
				tabindex="-1"
				class="tenant-main outline-none px-3 pb-5 pt-4 md:px-5 md:pb-6 lg:pt-5"
				:class="{ 'tenant-table-main': route.meta.viewportTable }"
			>
				<router-view v-slot="{ Component, route: currentRoute }">
					<RouteErrorBoundary :key="currentRoute.fullPath">
						<component :is="Component" />
					</RouteErrorBoundary>
				</router-view>
			</main>
		</div>
	</div>

	<!-- Announcement Detail Modal -->
	<Teleport to="body">
		<Transition name="fade">
			<div v-if="announceDetailItem" class="fixed inset-0 z-50 flex items-center justify-center p-4 bg-black/50 backdrop-blur-sm" @click.self="closeAnnouncementDetail">
				<div class="w-full max-w-3xl flex min-h-[24rem] flex-col rounded-2xl bg-surface shadow-2xl border border-line animate-scale-in" @click.stop>
					<div class="flex items-start gap-3 px-6 py-4 border-b border-line-soft">
						<div class="flex-1 min-w-0">
							<h3 class="text-lg font-semibold text-ink">{{ announceDetailItem.title }}</h3>
							<p class="text-xs text-ink-3 mt-0.5">{{ announceDetailItem.created_at }}</p>
						</div>
						<button @click="closeAnnouncementDetail" class="flex-shrink-0 rounded-lg p-1 text-ink-3 hover:text-ink-2 hover:bg-surface-3 transition-colors" :aria-label="$t('layout.announcement.closeAria')">
								<Icon name="x" size="md" />
							</button>
					</div>
					<!-- 内容区 flex-1 撑满弹窗最小高度，长内容超过 60vh 后内部滚动 -->
					<div class="flex-1 min-h-0 px-6 py-5 max-h-[60vh] overflow-y-auto">
						<div class="announcement-content prose prose-sm max-w-none text-ink-2" v-html="renderMarkdown(announceDetailItem.content)"></div>
					</div>
					<div class="px-6 py-3 border-t border-line-soft flex justify-end">
						<button @click="closeAnnouncementDetail" class="btn btn-secondary btn-sm">{{ $t('layout.common.close') }}</button>
					</div>
				</div>
			</div>
		</Transition>
	</Teleport>

</template>

<style scoped>
.docs-nav-entry {
	display: inline-flex;
	height: 2.5rem;
	flex-shrink: 0;
	align-items: center;
	justify-content: center;
	gap: 0.5rem;
	border: 1px solid rgba(20, 184, 166, 0.28);
	border-radius: 9999px;
	background: rgba(255, 255, 255, 0.82);
	padding: 0 0.65rem;
	box-shadow: 0 8px 22px rgba(13, 148, 136, 0.12), inset 0 1px 0 rgba(255, 255, 255, 0.94);
	color: #0d9488;
	font-size: 0.75rem;
	font-weight: 700;
	transition: transform 180ms ease, border-color 180ms ease, background-color 180ms ease, box-shadow 180ms ease;
}

.docs-nav-entry:hover,
.docs-nav-entry-active {
	transform: translateY(-1px);
	border-color: rgba(20, 184, 166, 0.5);
	background: var(--color-surface);
	box-shadow: 0 10px 26px rgba(13, 148, 136, 0.18), inset 0 1px 0 #fff;
}

.docs-nav-badge {
	height: 1.25rem;
	align-items: center;
	border: 1px solid #fed7aa;
	border-radius: 9999px;
	background: #fff7ed;
	padding: 0 0.4rem;
	color: #ea580c;
	font-size: 0.5625rem;
	font-weight: 800;
}

/* 暗色覆盖已收口到 src/styles/themes/dark.css「页面级补丁」段 */

.user-dropdown {
	background: var(--color-surface);
	backdrop-filter: none;
}

/* ============ 顶栏圆形图标按钮 / 胶囊：液态玻璃底 ============
   原先是模板里的内联工具类（bg-white/65 border-white/80 等），
   收拢成类便于暗色主题统一覆盖 */
/* 顶栏玻璃底升一档：.glass 的 subtle 档在暗色下渲染成近纯黑，
   和靛蓝卡片脱节；这里用标准玻璃档，明暗两态都与内容卡片同族 */
.topbar-glass {
	background: var(--glass-bg);
}
.topbar-icon-button,
.topbar-wallet {
	border: 1px solid rgba(255, 255, 255, 0.8);
	background: rgba(255, 255, 255, 0.65);
	box-shadow: 0 1px 2px rgba(35, 48, 68, 0.06);
	transition: transform 180ms ease, background-color 180ms ease, border-color 180ms ease, color 180ms ease;
}
.topbar-icon-button {
	color: var(--color-ink-3);
}
.topbar-icon-button:hover {
	transform: translateY(-2px);
	background: var(--color-surface);
	color: #0d9488;
}
.topbar-wallet {
	color: #0d9488;
}
.topbar-wallet:hover {
	transform: translateY(-2px);
	background: var(--color-surface);
}

.fade-enter-active,
.fade-leave-active {
	transition: opacity 0.2s ease;
}
.fade-enter-from,
.fade-leave-to {
	opacity: 0;
}

@media (max-width: 639px) {
	.topbar-actions {
		gap: 0.375rem;
	}

	.topbar-actions :deep(svg) {
		height: 1rem;
		width: 1rem;
	}

	.docs-nav-entry,
	.topbar-icon-button {
		height: 2.25rem;
		width: 2.25rem;
	}

	.docs-nav-entry {
		padding: 0;
	}

	.topbar-wallet {
		height: 2.25rem;
		gap: 0.25rem;
		padding-right: 0.55rem;
		padding-left: 0.55rem;
	}

	.topbar-user-button {
		gap: 0.25rem;
		padding: 0.25rem;
	}

	.topbar-user-avatar {
		height: 1.75rem;
		width: 1.75rem;
		font-size: 0.75rem;
	}
}

@media (min-width: 1024px) {
	.docs-nav-entry {
		padding-right: 0.85rem;
		padding-left: 0.85rem;
	}
}

@media (prefers-reduced-motion: reduce) {
	.docs-nav-entry {
		transition: none;
	}
}
</style>
