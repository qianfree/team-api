<script setup lang="ts">
import { ref, reactive, computed, onMounted, nextTick } from 'vue'
import { useRouter, useRoute } from 'vue-router'
import { Message } from '@arco-design/web-vue'
import type { FormInstance } from '@arco-design/web-vue'
import { marked } from 'marked'
import { sanitizeHtml } from '@/utils/sanitize'
import { useAuthStore } from '@/stores/auth'
import type { PendingAgreement } from '@/stores/auth'
import { extractApiError } from '@/utils/request'
import request from '@/utils/request'
import { getDeviceId } from '@/utils/deviceId'
import SlideCaptcha from '@/components/SlideCaptcha.vue'
import OtpInput from '@/components/OtpInput.vue'
import LanguageSwitcher from '@/components/LanguageSwitcher.vue'
import { useSiteName } from '@/composables/useSiteName'
import { useThemeStore } from '@/stores/theme'
import { tr } from '@/i18n'

const router = useRouter()
const route = useRoute()
const authStore = useAuthStore()
const themeStore = useThemeStore()
const formRef = ref<FormInstance | null>(null)
const loading = ref(false)
const { siteName } = useSiteName()

const form = reactive({
  username: '',
  password: '',
  remember: true,
})

// 2FA state
const show2FA = ref(false)
const provisionalToken = ref('')
const totpCode = ref('')
const totpLoading = ref(false)
const totpError = ref('')
const otpRef = ref<InstanceType<typeof OtpInput> | null>(null)

// Captcha state — always required
const captcha = reactive({ captchaKey: '', captchaX: 0 })
const captchaRef = ref<InstanceType<typeof SlideCaptcha> | null>(null)

// Pending agreements state
const showAgreements = ref(false)
const agreements = ref<PendingAgreement[]>([])
const selectedAgreement = ref<PendingAgreement | null>(null)
const agreementContent = ref('')
const agreementLoading = ref(false)
const acceptLoading = ref(false)
const allChecked = ref(false)

const agreementContentHtml = computed(() => {
  if (!agreementContent.value) return ''
  return sanitizeHtml(marked(agreementContent.value) as string)
})

function proceedAfterLogin() {
  const pending = authStore.pendingAgreements
  if (pending.length > 0) {
    agreements.value = pending
    selectedAgreement.value = pending[0]
    loadAgreementContent(pending[0])
    showAgreements.value = true
    return
  }
  Message.success(tr('auth.login.success'))
  const redirect = (route.query.redirect as string) || '/admin'
  router.push(redirect)
}

async function loadAgreementContent(item: PendingAgreement) {
  selectedAgreement.value = item
  agreementContent.value = ''
  agreementLoading.value = true
  try {
    const res = await request.get(`/admin/agreements/${item.id}`)
    agreementContent.value = res.data?.data?.content || ''
  } catch {
    agreementContent.value = tr('auth.login.loadFailed')
  } finally {
    agreementLoading.value = false
  }
}

async function acceptAgreements() {
  if (!allChecked.value) {
    Message.warning(tr('auth.login.agreeFirst'))
    return
  }
  acceptLoading.value = true
  try {
    await request.post('/admin/agreements/accept', {
      agreement_ids: agreements.value.map(a => a.id),
    })
    authStore.clearPendingAgreements()
    showAgreements.value = false
    Message.success(tr('auth.login.success'))
    const redirect = (route.query.redirect as string) || '/admin'
    router.push(redirect)
  } catch {
    // error auto-displayed
  } finally {
    acceptLoading.value = false
  }
}

// Check if already logged in on mount
onMounted(() => {
  // If already logged in, redirect to dashboard
  if (authStore.isLoggedIn) {
    const redirect = (route.query.redirect as string) || '/admin'
    router.replace(redirect)
  }
})
async function handleLogin() {
  try {
    const errors = await formRef.value?.validate()
    if (errors) return
  } catch {
    return
  }

  loading.value = true
  try {
    const res = await authStore.login(form.username, form.password, { captchaKey: captcha.captchaKey, captchaX: captcha.captchaX }, form.remember)
    // Check if 2FA is required
    if (res?.totp_required) {
      provisionalToken.value = res.provisional_token
      totpError.value = ''
      show2FA.value = true
      nextTick(() => otpRef.value?.focusFirst())
      return
    }
    proceedAfterLogin()
  } catch (err: any) {
    const apiErr = extractApiError(err)
    if (apiErr?.code === 10058) {
      Message.error(tr('auth.login.slideFailed'))
    }
    captchaRef.value?.resetCaptcha()
  } finally {
    loading.value = false
  }
}

async function handle2FAVerify() {
  if (totpLoading.value) return
  if (totpCode.value.length !== 6) {
    totpError.value = tr('auth.login.totpIncomplete')
    return
  }
  totpError.value = ''
  totpLoading.value = true
  try {
    // 行内提示错误原因，故抑制全局 toast，避免重复信息
    const res = await request.post(
      '/admin/auth/2fa/verify',
      {
        provisional_token: provisionalToken.value,
        code: totpCode.value,
        device_id: getDeviceId(),
      },
      { _suppressErrorMsg: true } as any,
    )
    authStore.applyTokensFrom2FA(res.data.data)
    proceedAfterLogin()
  } catch (err: any) {
    const apiErr = extractApiError(err)
    totpError.value = apiErr?.message || tr('auth.login.totpWrong')
    totpCode.value = ''
    nextTick(() => otpRef.value?.focusFirst())
  } finally {
    totpLoading.value = false
  }
}

// 输入即清除错误态（错误由 handle2FAVerify 显式写入，避免清空验证码时被误清）
function onTotpInput(v: string) {
  totpCode.value = v.replace(/\D/g, '')
  if (totpError.value) totpError.value = ''
}

// 返回登录：清临时凭据并重置滑块——密码步成功时滑块已被消耗，直接再点登录必然报过期
function backToLogin() {
  show2FA.value = false
  totpCode.value = ''
  totpError.value = ''
  provisionalToken.value = ''
  captchaRef.value?.resetCaptcha()
}
</script>

<template>
  <div class="login-page">
    <!-- Left: Branding Panel -->
    <div class="login-brand">
      <!-- Subtle grid & ambient floating orbs -->
      <div class="login-brand__grid" aria-hidden="true" />
      <div class="login-orb login-orb--1" aria-hidden="true" />
      <div class="login-orb login-orb--2" aria-hidden="true" />
      <div class="login-orb login-orb--3" aria-hidden="true" />

      <div class="login-brand__content">
        <div class="login-brand__header">
          <div class="login-brand__logo-wrap">
            <img src="/logo.svg" :alt="siteName" class="login-brand__logo" />
          </div>
          <span class="login-brand__badge">Admin Console</span>
        </div>

        <h1 class="login-brand__title">{{ siteName }}</h1>
        <p class="login-brand__desc">{{ $t('auth.login.brandDesc') }}</p>

        <div class="login-brand__features">
          <div class="login-brand__feature">
            <div class="login-brand__feature-icon login-brand__feature-icon--teal">
              <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">
                <path d="M12 2L2 7l10 5 10-5-10-5z" />
                <path d="M2 17l10 5 10-5" />
                <path d="M2 12l10 5 10-5" />
              </svg>
            </div>
            <div>
              <div class="login-brand__feature-title">{{ $t('auth.setup.featureUnified') }}</div>
              <div class="login-brand__feature-desc">{{ $t('auth.login.featureUnifiedDesc') }}</div>
            </div>
          </div>
          <div class="login-brand__feature">
            <div class="login-brand__feature-icon login-brand__feature-icon--green">
              <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">
                <path d="M3 3v18h18" />
                <path d="M18 9l-5 5-4-4-3 3" />
              </svg>
            </div>
            <div>
              <div class="login-brand__feature-title">{{ $t('auth.setup.featureBilling') }}</div>
              <div class="login-brand__feature-desc">{{ $t('auth.login.featureBillingDesc') }}</div>
            </div>
          </div>
          <div class="login-brand__feature">
            <div class="login-brand__feature-icon login-brand__feature-icon--amber">
              <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">
                <path d="M12 3l7 3v5.4c0 4.3-2.9 7.8-7 9.1-4.1-1.3-7-4.8-7-9.1V6l7-3z" />
                <path d="M9.4 12.1l1.9 1.9 3.4-3.7" />
              </svg>
            </div>
            <div>
              <div class="login-brand__feature-title">{{ $t('auth.setup.featureSecurity') }}</div>
              <div class="login-brand__feature-desc">{{ $t('auth.login.featureSecurityDesc') }}</div>
            </div>
          </div>
        </div>
      </div>

      <div class="login-brand__footer">
        <a
          href="https://github.com/qianfree/team-api"
          target="_blank"
          rel="noopener noreferrer"
          class="login-brand__footer-link"
        >
          Powered by Team-API
        </a>
        <span class="login-brand__footer-sep" aria-hidden="true">·</span>
        <span>&copy; {{ new Date().getFullYear() }} qianfree. Licensed under AGPL-3.0-or-later.</span>
      </div>
    </div>

    <!-- Right: Login Form -->
    <div class="login-form-wrapper">
      <!-- Language Switcher：与主题切换并排在右上角 -->
      <div class="login-lang-switch">
        <LanguageSwitcher />
      </div>

      <!-- Theme Switcher -->
      <button
        type="button"
        class="login-theme-toggle"
        :title="themeStore.isDark ? $t('auth.login.themeLight') : $t('auth.login.themeDark')"
        :aria-label="themeStore.isDark ? $t('auth.login.themeLight') : $t('auth.login.themeDark')"
        @click="themeStore.toggle()"
      >
        <svg v-if="themeStore.isDark" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">
          <circle cx="12" cy="12" r="4" />
          <path d="M12 2v2M12 20v2M4.93 4.93l1.41 1.41M17.66 17.66l1.41 1.41M2 12h2M20 12h2M6.34 17.66l-1.41 1.41M19.07 4.93l-1.41 1.41" />
        </svg>
        <svg v-else viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">
          <path d="M21 12.79A9 9 0 1 1 11.21 3 7 7 0 0 0 21 12.79z" />
        </svg>
      </button>

      <!-- Mobile Brand (hidden on desktop) -->
      <div class="login-mobile-brand">
        <img src="/logo.svg" :alt="siteName" class="login-brand__logo" />
        <div class="login-mobile-brand__text">
          <span class="login-mobile-brand__name">{{ siteName }}</span>
          <span class="login-mobile-brand__sub">{{ $t('auth.login.mobileBrand') }}</span>
        </div>
      </div>

      <div class="login-form glass animate-slideUp">
        <!-- 2FA Verification：整卡切换为验证码表单（与租户端一致），而非在登录表单下方追加 -->
        <template v-if="show2FA">
          <div class="twofa">
            <div class="twofa__badge">
              <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round">
                <path d="M12 3l7 3v5.4c0 4.3-2.9 7.8-7 9.1-4.1-1.3-7-4.8-7-9.1V6l7-3z" />
                <path d="M9.4 12.1l1.9 1.9 3.4-3.7" />
              </svg>
            </div>

            <h2 class="twofa__title">{{ $t('auth.login.twofaTitle') }}</h2>
            <p class="twofa__subtitle">{{ $t('auth.login.twofaSubtitle') }}</p>

            <OtpInput
              ref="otpRef"
              class="twofa__otp"
              :model-value="totpCode"
              :invalid="!!totpError"
              :disabled="totpLoading"
              described-by="twofa-error"
              autofocus
              @update:model-value="onTotpInput"
              @complete="handle2FAVerify"
            />

            <div class="twofa__message">
              <transition name="twofa-msg">
                <p v-if="totpError" id="twofa-error" role="alert" class="twofa__message-text">
                  <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round">
                    <circle cx="12" cy="12" r="9" />
                    <path d="M12 8v4.5M12 16h.01" />
                  </svg>
                  <span>{{ totpError }}</span>
                </p>
              </transition>
            </div>

            <AButton
              class="twofa__submit"
              type="primary"
              long
              size="large"
              :loading="totpLoading"
              @click="handle2FAVerify"
            >
              {{ $t('auth.login.verify') }}
            </AButton>

            <button type="button" class="twofa__back" @click="backToLogin">
              <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                <path d="M15 18l-6-6 6-6" />
              </svg>
              {{ $t('auth.login.back') }}
            </button>
          </div>
        </template>

        <template v-else>
          <div class="login-form__header">
            <h2 class="login-form__title">{{ $t('auth.login.title') }}</h2>
            <p class="login-form__subtitle">{{ $t('auth.login.subtitle') }}</p>
          </div>

          <AForm
            ref="formRef"
            :model="form"
            layout="vertical"
            size="large"
            class="login-form__body"
          >
            <AFormItem
              field="username"
              :label="$t('auth.login.usernameLabel')"
              :rules="[{ required: true, message: $t('auth.login.usernameRequired') }]"
            >
              <AInput
                v-model="form.username"
                :placeholder="$t('auth.login.usernamePlaceholder')"
                autocomplete="username"
                allow-clear
                @keydown.enter="handleLogin"
              >
                <template #prefix>
                  <svg class="login-input-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">
                    <path d="M20 21v-2a4 4 0 0 0-4-4H8a4 4 0 0 0-4 4v2" />
                    <circle cx="12" cy="7" r="4" />
                  </svg>
                </template>
              </AInput>
            </AFormItem>
            <AFormItem
              field="password"
              :label="$t('auth.login.passwordLabel')"
              :rules="[{ required: true, message: $t('auth.login.passwordRequired') }]"
            >
              <AInputPassword
                v-model="form.password"
                :placeholder="$t('auth.login.passwordPlaceholder')"
                autocomplete="current-password"
                @keydown.enter="handleLogin"
              >
                <template #prefix>
                  <svg class="login-input-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">
                    <rect x="3" y="11" width="18" height="11" rx="2" ry="2" />
                    <path d="M7 11V7a5 5 0 0 1 10 0v4" />
                  </svg>
                </template>
              </AInputPassword>
            </AFormItem>
            <!-- Captcha -->
            <div class="login-form__captcha">
              <SlideCaptcha ref="captchaRef" v-model="captcha" />
            </div>
            <!-- Remember Me -->
            <AFormItem class="login-form__remember-item">
              <ACheckbox v-model="form.remember" class="login-remember-checkbox">
                {{ $t('auth.login.remember') }}
              </ACheckbox>
            </AFormItem>
            <AFormItem class="login-form__submit-item">
              <AButton
                type="primary"
                long
                size="large"
                class="login-submit-btn"
                :loading="loading"
                @click="handleLogin"
              >
                {{ $t('auth.login.submit') }}
              </AButton>
            </AFormItem>
          </AForm>
        </template>
      </div>

      <!-- Mobile Footer (hidden on desktop) -->
      <div class="login-mobile-footer">
        <a href="https://github.com/qianfree/team-api" target="_blank" rel="noopener noreferrer" class="login-mobile-footer__link">Powered by Team-API</a>
        <span>&copy; {{ new Date().getFullYear() }} qianfree. Licensed under AGPL-3.0-or-later.</span>
      </div>
    </div>

    <!-- Pending Agreements Modal -->
    <AModal
      v-model:visible="showAgreements"
      :closable="false"
      :mask-closable="false"
      :footer="false"
      :width="680"
      title-align="start"
    >
      <template #title>
        <div class="flex items-center gap-2">
          <svg class="w-5 h-5 text-amber-500" fill="none" stroke="currentColor" viewBox="0 0 24 24">
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M9 12h6m-6 4h6m2 5H7a2 2 0 01-2-2V5a2 2 0 012-2h5.586a1 1 0 01.707.293l5.414 5.414a1 1 0 01.293.707V19a2 2 0 01-2 2z" />
          </svg>
          <span>{{ $t('auth.login.agreementTitle') }}</span>
        </div>
      </template>

      <!-- Agreement tabs -->
      <div v-if="agreements.length > 1" class="agreement-tabs">
        <div
          v-for="item in agreements"
          :key="item.id"
          class="agreement-tab"
          :class="{ 'agreement-tab--active': selectedAgreement?.id === item.id }"
          @click="loadAgreementContent(item)"
        >
          {{ item.title }} ({{ item.version }})
        </div>
      </div>

      <!-- Agreement content -->
      <div class="agreement-modal-content">
        <ASpin :loading="agreementLoading" style="width: 100%">
          <div class="agreement-body" v-html="agreementContentHtml" />
        </ASpin>
      </div>

      <!-- Accept checkbox + button -->
      <div class="agreement-footer">
        <ACheckbox v-model="allChecked">
          {{ $t('auth.agreement.acceptLine', { all: agreements.length > 1 ? $t('auth.agreement.allWord') : '' }) }}
        </ACheckbox>
        <AButton
          type="primary"
          :loading="acceptLoading"
          :disabled="!allChecked"
          @click="acceptAgreements"
        >
          {{ $t('auth.agreement.accept') }}
        </AButton>
      </div>
    </AModal>
  </div>
</template>

<style scoped>
.login-page {
  display: flex;
  min-height: 100vh;
  width: 100%;
  overflow-x: hidden;
}

/* ===== Branding Panel ===== */
.login-brand {
  flex: 1 1 50%;
  min-width: 0;
  display: flex;
  flex-direction: column;
  padding: 48px 56px;
  background: linear-gradient(135deg, #020617 0%, #0f172a 32%, #042f2e 68%, #0f172a 100%);
  color: #fff;
  position: relative;
  overflow: hidden;
}

.login-brand__grid {
  position: absolute;
  inset: 0;
  background-image: radial-gradient(rgba(255, 255, 255, 0.08) 1px, transparent 1px);
  background-size: 24px 24px;
  mask-image: radial-gradient(ellipse 80% 70% at 35% 45%, #000 30%, transparent 100%);
  -webkit-mask-image: radial-gradient(ellipse 80% 70% at 35% 45%, #000 30%, transparent 100%);
  pointer-events: none;
}

/* Floating orbs */
.login-orb {
  position: absolute;
  border-radius: 50%;
  filter: blur(80px);
  pointer-events: none;
}

.login-orb--1 {
  width: 320px;
  height: 320px;
  background: rgba(13, 148, 136, 0.18);
  top: 8%;
  right: -6%;
  animation: float 8s ease-in-out infinite;
}

.login-orb--2 {
  width: 260px;
  height: 260px;
  background: rgba(6, 182, 212, 0.12);
  bottom: 18%;
  left: -6%;
  animation: float 10s ease-in-out infinite reverse;
}

.login-orb--3 {
  width: 220px;
  height: 220px;
  background: rgba(20, 184, 166, 0.09);
  top: 52%;
  right: 26%;
  animation: float 12s ease-in-out infinite;
}

.login-brand__content {
  position: relative;
  z-index: 1;
  max-width: 440px;
  margin-top: auto;
  margin-bottom: auto;
  padding: 24px 0;
}

.login-brand__header {
  display: flex;
  align-items: center;
  gap: 14px;
  margin-bottom: 24px;
}

.login-brand__logo-wrap {
  display: grid;
  place-items: center;
  width: 52px;
  height: 52px;
  border-radius: 14px;
  background: rgba(255, 255, 255, 0.08);
  border: 1px solid rgba(255, 255, 255, 0.12);
  box-shadow: 0 8px 24px rgba(13, 148, 136, 0.22);
  backdrop-filter: blur(12px);
}

.login-brand__logo {
  width: 34px;
  height: 34px;
  border-radius: 8px;
  object-fit: contain;
}

.login-brand__badge {
  display: inline-flex;
  align-items: center;
  padding: 4px 12px;
  border-radius: 999px;
  font-size: 12px;
  font-weight: 600;
  letter-spacing: 0.04em;
  color: #5eead4;
  background: rgba(20, 184, 166, 0.14);
  border: 1px solid rgba(94, 234, 212, 0.22);
}

.login-brand__title {
  font-size: 34px;
  font-weight: 700;
  letter-spacing: -0.02em;
  line-height: 1.2;
  margin: 0 0 10px;
  color: #f8fafc;
}

.login-brand__desc {
  font-size: 16px;
  line-height: 1.6;
  color: rgba(241, 245, 249, 0.76);
  margin: 0 0 40px;
}

.login-brand__features {
  display: flex;
  flex-direction: column;
  gap: 20px;
}

.login-brand__feature {
  display: flex;
  align-items: flex-start;
  gap: 14px;
  padding: 14px 16px;
  border-radius: 14px;
  background: rgba(255, 255, 255, 0.035);
  border: 1px solid rgba(255, 255, 255, 0.07);
  transition: background 0.2s var(--ta-ease), border-color 0.2s var(--ta-ease), transform 0.2s var(--ta-ease);
}

.login-brand__feature:hover {
  background: rgba(255, 255, 255, 0.06);
  border-color: rgba(94, 234, 212, 0.22);
  transform: translateX(3px);
}

.login-brand__feature-icon {
  flex-shrink: 0;
  width: 36px;
  height: 36px;
  border-radius: 10px;
  display: grid;
  place-items: center;
}

.login-brand__feature-icon svg {
  width: 18px;
  height: 18px;
}

.login-brand__feature-icon--teal {
  color: #5eead4;
  background: rgba(20, 184, 166, 0.16);
}

.login-brand__feature-icon--green {
  color: #6ee7b7;
  background: rgba(16, 185, 129, 0.16);
}

.login-brand__feature-icon--amber {
  color: #fcd34d;
  background: rgba(245, 158, 11, 0.16);
}

.login-brand__feature-title {
  font-size: 15px;
  font-weight: 600;
  color: rgba(248, 250, 252, 0.96);
  margin-bottom: 3px;
}

.login-brand__feature-desc {
  font-size: 13px;
  line-height: 1.5;
  color: rgba(226, 232, 240, 0.68);
}

.login-brand__footer {
  position: relative;
  z-index: 1;
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  padding-top: 24px;
  font-size: 12px;
  color: rgba(226, 232, 240, 0.54);
}

.login-brand__footer-link {
  color: rgba(94, 234, 212, 0.82);
  text-decoration: none;
  transition: color 0.15s;
}

.login-brand__footer-link:hover {
  color: #5eead4;
  text-decoration: underline;
}

.login-brand__footer-sep {
  opacity: 0.45;
}

/* ===== Form Panel ===== */
.login-form-wrapper {
  flex: 1 1 50%;
  min-width: 0;
  position: relative;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  padding: 40px 32px;
  background:
    radial-gradient(at 80% 10%, rgba(13, 148, 136, 0.06) 0px, transparent 52%),
    radial-gradient(at 15% 85%, rgba(6, 182, 212, 0.05) 0px, transparent 48%),
    var(--ta-bg-page);
}

/* 语言切换：与主题按钮并排（主题在 right:24px，宽 38px） */
.login-lang-switch {
  position: absolute;
  top: 24px;
  right: 70px;
  z-index: 10;
}

.login-theme-toggle {
  position: absolute;
  top: 24px;
  right: 24px;
  width: 38px;
  height: 38px;
  border-radius: 10px;
  border: 1px solid var(--ta-border);
  background: var(--ta-bg-card);
  color: var(--ta-text-secondary);
  display: grid;
  place-items: center;
  cursor: pointer;
  box-shadow: var(--ta-shadow-card);
  transition: color 0.15s, border-color 0.15s, background 0.15s, transform 0.15s;
}

.login-theme-toggle svg {
  width: 18px;
  height: 18px;
}

.login-theme-toggle:hover {
  color: var(--ta-primary);
  border-color: rgba(13, 148, 136, 0.4);
  transform: translateY(-1px);
}

.login-form {
  width: 100%;
  max-width: 416px;
  padding: 36px 36px 32px;
  border-radius: var(--ta-radius-xl);
  background: var(--ta-bg-glass);
  border: 1px solid var(--ta-border);
  backdrop-filter: blur(24px);
  -webkit-backdrop-filter: blur(24px);
  box-shadow: 0 12px 40px -12px rgba(15, 23, 42, 0.12), 0 2px 8px rgba(15, 23, 42, 0.04);
}

.login-form__header {
  margin-bottom: 28px;
}

.login-form__title {
  font-size: 26px;
  font-weight: 700;
  letter-spacing: -0.015em;
  color: var(--ta-text-primary);
  margin: 0 0 6px;
}

.login-form__subtitle {
  font-size: 14px;
  color: var(--ta-text-secondary);
  margin: 0;
}

.login-input-icon {
  width: 16px;
  height: 16px;
  color: var(--ta-text-tertiary);
}

.login-form__body :deep(.arco-form-item-label-col) {
  margin-bottom: 6px;
}

.login-form__body :deep(.arco-form-item-label) {
  font-size: 13px;
  font-weight: 500;
  color: var(--ta-text-secondary);
}

.login-form__body :deep(.arco-input-wrapper) {
  border-radius: 10px;
  transition: border-color 0.2s var(--ta-ease), box-shadow 0.2s var(--ta-ease), background 0.2s var(--ta-ease);
}

.login-form__captcha {
  margin-bottom: 16px;
}

.login-form__remember-item {
  margin-bottom: 20px;
}

.login-form__submit-item {
  margin-bottom: 0;
}

/* 统一勾选框为品牌青绿色（覆盖 Arco 亮色默认蓝） */
.login-form__remember-item :deep(.arco-checkbox-icon),
.agreement-footer :deep(.arco-checkbox-icon) {
  border-radius: 4px;
}

.login-form__remember-item :deep(.arco-checkbox-checked .arco-checkbox-icon),
.agreement-footer :deep(.arco-checkbox-checked .arco-checkbox-icon) {
  background-color: var(--ta-primary);
  border-color: var(--ta-primary);
}

.login-form__remember-item :deep(.arco-checkbox:hover .arco-checkbox-icon),
.agreement-footer :deep(.arco-checkbox:hover .arco-checkbox-icon) {
  border-color: var(--ta-primary);
}

.login-form__remember-item :deep(.arco-checkbox-label) {
  font-size: 13px;
  color: var(--ta-text-secondary);
}

.login-submit-btn {
  height: 44px;
  border-radius: 10px;
  font-size: 15px;
  font-weight: 600;
  letter-spacing: 0.08em;
}

/* Mobile brand & footer — hidden on desktop */
.login-mobile-brand {
  display: none;
  justify-content: center;
  align-items: center;
  gap: 12px;
  margin-bottom: 24px;
}

.login-mobile-brand__text {
  display: flex;
  flex-direction: column;
  line-height: 1.2;
}

.login-mobile-brand__name {
  font-size: 22px;
  font-weight: 700;
  color: var(--ta-text-primary);
}

.login-mobile-brand__sub {
  font-size: 12px;
  color: var(--ta-text-tertiary);
  margin-top: 2px;
}

.login-mobile-footer {
  display: none;
  flex-direction: column;
  align-items: center;
  gap: 4px;
  margin-top: 28px;
  font-size: 12px;
  color: var(--ta-text-tertiary);
  text-align: center;
}

.login-mobile-footer__link {
  color: var(--ta-primary);
  text-decoration: none;
  transition: opacity 0.15s;
}

.login-mobile-footer__link:hover {
  opacity: 0.85;
  text-decoration: underline;
}

/* ===== Medium Desktop Adjustment ===== */
@media (max-width: 1120px) {
  .login-brand {
    padding: 40px 36px;
  }

  .login-form-wrapper {
    padding: 32px 24px;
  }
}

/* ===== Responsive: stack on tablet & mobile (<= 960px) ===== */
@media (max-width: 960px) {
  .login-page {
    flex-direction: column;
  }

  .login-brand {
    display: none;
  }

  .login-form-wrapper {
    min-height: 100vh;
    padding: 72px 20px 28px;
    background: linear-gradient(160deg, #f0fdfa 0%, var(--ta-bg-page) 45%, #ecfdf5 100%);
  }

  .login-theme-toggle {
    top: 16px;
    right: 16px;
  }

  .login-lang-switch {
    top: 16px;
    right: 62px;
  }

  .login-form {
    padding: 28px 24px 24px;
  }

  .login-mobile-brand {
    display: flex;
  }

  .login-mobile-brand .login-brand__logo {
    width: 40px;
    height: 40px;
    border-radius: 10px;
  }

  .login-mobile-footer {
    display: flex;
  }
}

/* ===== 2FA 验证码 ===== */
.twofa {
  display: flex;
  flex-direction: column;
  align-items: center;
  text-align: center;
}

.twofa__badge {
  display: grid;
  place-items: center;
  width: 56px;
  height: 56px;
  margin-bottom: 18px;
  border-radius: 18px;
  color: var(--ta-primary);
  background: linear-gradient(135deg, rgba(20, 184, 166, 0.14), rgba(13, 148, 136, 0.05));
  box-shadow: inset 0 0 0 1px rgba(13, 148, 136, 0.14);
}

.twofa__badge svg {
  width: 26px;
  height: 26px;
}

.twofa__title {
  font-size: 24px;
  font-weight: 700;
  letter-spacing: -0.01em;
  color: var(--ta-text-primary);
  margin: 0 0 8px;
}

.twofa__subtitle {
  max-width: 300px;
  margin: 0 0 28px;
  font-size: 14px;
  line-height: 1.6;
  color: var(--ta-text-tertiary);
}

.twofa__otp {
  width: 100%;
}

/* 预留固定高度，避免错误提示出现时按钮跳动 */
.twofa__message {
  display: flex;
  align-items: center;
  justify-content: center;
  min-height: 18px;
  margin-top: 8px;
}

.twofa__message-text {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  margin: 0;
  font-size: 13px;
  line-height: 1.4;
  color: var(--ta-danger);
}

.twofa__message-text svg {
  flex-shrink: 0;
  width: 14px;
  height: 14px;
}

.twofa-msg-enter-active,
.twofa-msg-leave-active {
  transition: opacity 0.18s var(--ta-ease), transform 0.18s var(--ta-ease);
}

.twofa-msg-enter-from,
.twofa-msg-leave-to {
  opacity: 0;
  transform: translateY(-3px);
}

.twofa__submit {
  margin-top: 2px;
}

.twofa__back {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  margin-top: 16px;
  padding: 6px 12px;
  border: none;
  border-radius: 8px;
  background: transparent;
  color: var(--ta-text-tertiary);
  font-family: inherit;
  font-size: 13px;
  cursor: pointer;
  transition: color 0.15s, background 0.15s;
}

.twofa__back svg {
  width: 14px;
  height: 14px;
}

.twofa__back:hover {
  color: var(--ta-primary);
  background: var(--ta-primary-light);
}

/* ===== Agreements Modal ===== */
.agreement-tabs {
  display: flex;
  gap: 8px;
  margin-bottom: 16px;
  border-bottom: 1px solid var(--ta-border);
  padding-bottom: 8px;
}

.agreement-tab {
  padding: 6px 14px;
  border-radius: 6px;
  font-size: 13px;
  color: var(--ta-text-tertiary);
  cursor: pointer;
  transition: all 0.15s;
}

.agreement-tab:hover {
  background: var(--ta-bg-secondary);
  color: var(--ta-text-secondary);
}

.agreement-tab--active {
  background: #0d9488;
  color: #fff;
}

.agreement-tab--active:hover {
  background: #0d9488;
  color: #fff;
}

.agreement-modal-content {
  border: 1px solid var(--ta-border);
  border-radius: 8px;
  padding: 20px;
  max-height: 400px;
  overflow-y: auto;
  background: var(--ta-bg-page);
  line-height: 1.8;
  font-size: 14px;
  color: var(--ta-text-secondary);
}

.agreement-body :deep(h1),
.agreement-body :deep(h2),
.agreement-body :deep(h3) {
  margin-top: 16px;
  margin-bottom: 8px;
  color: var(--ta-text-primary);
}

.agreement-body :deep(h1) { font-size: 20px; }
.agreement-body :deep(h2) { font-size: 17px; }
.agreement-body :deep(h3) { font-size: 15px; }

.agreement-body :deep(ul),
.agreement-body :deep(ol) {
  padding-left: 20px;
}

.agreement-body :deep(p) {
  margin-bottom: 8px;
}

.agreement-footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-top: 20px;
  padding-top: 16px;
  border-top: 1px solid var(--ta-border);
}
</style>
