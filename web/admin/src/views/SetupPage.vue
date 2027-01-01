<script setup lang="ts">
import { ref, reactive, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { Message } from '@arco-design/web-vue'
import request from '@/utils/request'
import axios from 'axios'
import { markSystemInitialized } from '@/router'
import { IconGithub, IconStar } from '@arco-design/web-vue/es/icon'
import LanguageSwitcher from '@/components/LanguageSwitcher.vue'
import { tr } from '@/i18n'

const router = useRouter()
const repoUrl = 'https://github.com/qianfree/team-api'
const loading = ref(false)
const checking = ref(true)

const form = reactive({
  username: '',
  displayName: '',
  password: '',
  confirmPassword: '',
  currency: 'USD',
})

onMounted(async () => {
  try {
    const res = await axios.get('/api/setup/status', { timeout: 5000 })
    if (res.data?.code === 0 && res.data?.data?.initialized) {
      router.replace('/admin/login')
    }
  } catch {
    // status endpoint might be blocked — if so, system is already initialized
  } finally {
    checking.value = false
  }
})

async function handleSetup() {
  if (!form.username) {
    Message.error(tr('auth.setup.usernameRequired'))
    return
  }
  if (!form.password) {
    Message.error(tr('auth.setup.passwordRequired'))
    return
  }
  if (form.password !== form.confirmPassword) {
    Message.error(tr('auth.setup.passwordMismatch'))
    return
  }

  loading.value = true
  try {
    await request.post('/setup/initialize', {
      username: form.username.trim(),
      displayName: form.displayName.trim(),
      password: form.password,
      confirmPassword: form.confirmPassword,
      currency: form.currency,
    })
    Message.success(tr('auth.setup.success'))
    markSystemInitialized()
    router.replace('/admin/login')
  } catch {
    // error toast already shown by interceptor
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <div class="login-page">
    <!-- Left: Branding Panel -->
    <div class="login-brand">
      <div class="login-orb login-orb--1" />
      <div class="login-orb login-orb--2" />
      <div class="login-orb login-orb--3" />

      <div class="login-brand__content">
        <div class="login-brand__logo">T</div>
        <h1 class="login-brand__title">Team-API</h1>
        <p class="login-brand__desc">{{ $t('auth.setup.brandDesc') }}</p>

        <div class="login-brand__features">
          <div class="login-brand__feature">
            <div class="login-brand__feature-dot" style="background: #0d9488" />
            <div>
              <div class="login-brand__feature-title">{{ $t('auth.setup.featureUnified') }}</div>
              <div class="login-brand__feature-desc">{{ $t('auth.setup.featureUnifiedDesc') }}</div>
            </div>
          </div>
          <div class="login-brand__feature">
            <div class="login-brand__feature-dot" style="background: #10b981" />
            <div>
              <div class="login-brand__feature-title">{{ $t('auth.setup.featureBilling') }}</div>
              <div class="login-brand__feature-desc">{{ $t('auth.setup.featureBillingDesc') }}</div>
            </div>
          </div>
          <div class="login-brand__feature">
            <div class="login-brand__feature-dot" style="background: #f59e0b" />
            <div>
              <div class="login-brand__feature-title">{{ $t('auth.setup.featureSecurity') }}</div>
              <div class="login-brand__feature-desc">{{ $t('auth.setup.featureSecurityDesc') }}</div>
            </div>
          </div>
        </div>
      </div>

      <div class="login-brand__star">
        <div class="setup-star">
          <div class="setup-star__icon">
            <IconGithub />
          </div>
          <div class="setup-star__text">
            <div class="setup-star__title">{{ $t('auth.setup.starTitle') }}</div>
            <div class="setup-star__desc">{{ $t('auth.setup.starDesc') }}</div>
          </div>
          <a
            :href="repoUrl"
            target="_blank"
            rel="noopener noreferrer"
            class="setup-star__btn"
          >
            <IconStar />
            {{ $t('auth.setup.starGo') }}
          </a>
        </div>
      </div>

      <div class="login-brand__footer">
        <span>Team-API &copy; {{ new Date().getFullYear() }}</span>
      </div>
    </div>

    <!-- Right: Setup Form -->
    <div class="login-form-wrapper">
      <!-- Language Switcher：右上角 -->
      <div class="login-lang-switch">
        <LanguageSwitcher />
      </div>

      <div v-if="checking" class="login-form" style="text-align: center; padding: 80px 36px;">
        <ASpin size="32" />
      </div>
      <div v-else class="login-form">
        <div class="login-form__header">
          <h2 class="login-form__title">{{ $t('auth.setup.title') }}</h2>
          <p class="login-form__subtitle">{{ $t('auth.setup.subtitle') }}</p>
        </div>

        <AForm
          :model="form"
          layout="vertical"
          size="large"
          @submit="handleSetup"
        >
          <AFormItem
            field="username"
            :label="$t('auth.setup.usernameLabel')"
            :rules="[
              { required: true, message: $t('auth.setup.usernameRequired') },
              { match: /^[a-zA-Z0-9_]{3,20}$/, message: $t('auth.setup.usernameFormat') },
            ]"
          >
            <AInput
              v-model="form.username"
              :placeholder="$t('auth.setup.usernamePlaceholder')"
              autocomplete="off"
              @keydown.enter="handleSetup"
            />
          </AFormItem>
          <AFormItem
            field="displayName"
            :label="$t('auth.setup.displayNameLabel')"
            :extra="$t('auth.setup.displayNameExtra')"
          >
            <AInput
              v-model="form.displayName"
              :placeholder="$t('auth.setup.displayNamePlaceholder')"
              autocomplete="off"
            />
          </AFormItem>
          <AFormItem
            field="password"
            :label="$t('auth.setup.passwordLabel')"
            :rules="[
              { required: true, message: $t('auth.setup.passwordRequired') },
              { minLength: 8, message: $t('auth.setup.passwordLength') },
            ]"
          >
            <AInputPassword
              v-model="form.password"
              :placeholder="$t('auth.setup.passwordPlaceholder')"
              @keydown.enter="handleSetup"
            />
          </AFormItem>
          <AFormItem
            field="confirmPassword"
            :label="$t('auth.setup.confirmLabel')"
            :rules="[
              { required: true, message: $t('auth.setup.confirmRequired') },
              { validator: (value: string, callback: (err?: string) => void) => {
                if (value !== form.password) callback($t('auth.setup.passwordMismatch'))
                else callback()
              }},
            ]"
          >
            <AInputPassword
              v-model="form.confirmPassword"
              :placeholder="$t('auth.setup.confirmPlaceholder')"
              @keydown.enter="handleSetup"
            />
          </AFormItem>
          <AFormItem
            field="currency"
            :label="$t('auth.setup.currencyLabel')"
            :extra="$t('auth.setup.currencyExtra')"
          >
            <ARadioGroup v-model="form.currency">
              <ARadio value="USD">{{ $t('auth.setup.currencyUsd') }}</ARadio>
              <ARadio value="CNY">{{ $t('auth.setup.currencyCny') }}</ARadio>
            </ARadioGroup>
          </AFormItem>
          <AFormItem>
            <AButton
              type="primary"
              long
              size="large"
              :loading="loading"
              @click="handleSetup"
            >
              {{ $t('auth.setup.submit') }}
            </AButton>
          </AFormItem>
        </AForm>
      </div>
    </div>
  </div>
</template>

<style scoped>
.login-page {
  display: flex;
  min-height: 100vh;
}

.login-brand {
  flex: 1;
  display: flex;
  flex-direction: column;
  justify-content: center;
  padding: 60px;
  background: linear-gradient(135deg, #020617 0%, #0f172a 30%, #042f2e 60%, #0f172a 100%);
  color: #fff;
  position: relative;
  overflow: hidden;
}

.login-orb {
  position: absolute;
  border-radius: 50%;
  filter: blur(80px);
  pointer-events: none;
}

.login-orb--1 {
  width: 300px; height: 300px;
  background: rgba(13, 148, 136, 0.12);
  top: 10%; right: -5%;
  animation: float 8s ease-in-out infinite;
}

.login-orb--2 {
  width: 250px; height: 250px;
  background: rgba(6, 182, 212, 0.08);
  bottom: 20%; left: -5%;
  animation: float 10s ease-in-out infinite reverse;
}

.login-orb--3 {
  width: 200px; height: 200px;
  background: rgba(20, 184, 166, 0.06);
  top: 50%; right: 30%;
  animation: float 12s ease-in-out infinite;
}

@keyframes float {
  0%, 100% { transform: translateY(0); }
  50% { transform: translateY(-20px); }
}

.login-brand__content {
  position: relative;
  z-index: 1;
  max-width: 400px;
}

.login-brand__logo {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 48px; height: 48px;
  background: linear-gradient(135deg, #14b8a6, #0d9488);
  border-radius: 12px;
  font-size: 24px; font-weight: 700;
  margin-bottom: 24px;
  box-shadow: 0 4px 16px rgba(13, 148, 136, 0.4);
}

.login-brand__title {
  font-size: 32px; font-weight: 700;
  letter-spacing: -0.02em; margin-bottom: 8px;
}

.login-brand__desc {
  font-size: 16px; color: rgba(255, 255, 255, 0.6);
  margin-bottom: 48px;
}

.login-brand__features {
  display: flex; flex-direction: column; gap: 24px;
}

.login-brand__feature {
  display: flex; align-items: flex-start; gap: 14px;
}

.login-brand__feature-dot {
  flex-shrink: 0; width: 8px; height: 8px;
  border-radius: 50%; margin-top: 7px;
}

.login-brand__feature-title {
  font-size: 15px; font-weight: 600;
  color: rgba(255, 255, 255, 0.9); margin-bottom: 2px;
}

.login-brand__feature-desc {
  font-size: 13px; color: rgba(255, 255, 255, 0.45);
}

.login-brand__footer {
  position: relative; z-index: 1;
  padding-top: 16px;
  font-size: 13px; color: rgba(255, 255, 255, 0.3);
}

.login-brand__star {
  position: relative;
  z-index: 1;
  margin-top: auto;
  padding-top: 40px;
}

.setup-star {
  display: flex;
  align-items: center;
  gap: 14px;
  padding: 14px 16px;
  background: rgba(255, 255, 255, 0.06);
  border: 1px solid rgba(255, 255, 255, 0.08);
  border-radius: 12px;
  backdrop-filter: blur(8px);
  -webkit-backdrop-filter: blur(8px);
}

.setup-star__icon {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 38px;
  height: 38px;
  border-radius: 50%;
  background: rgba(255, 255, 255, 0.1);
  color: #fff;
  font-size: 18px;
  flex-shrink: 0;
}

.setup-star__text {
  flex: 1;
  min-width: 0;
}

.setup-star__title {
  font-size: 14px;
  font-weight: 600;
  color: rgba(255, 255, 255, 0.9);
  margin-bottom: 2px;
}

.setup-star__desc {
  font-size: 12px;
  color: rgba(255, 255, 255, 0.45);
}

.setup-star__btn {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  flex-shrink: 0;
  padding: 8px 14px;
  border-radius: 8px;
  background: linear-gradient(135deg, #14b8a6, #0d9488);
  color: #fff;
  font-size: 13px;
  font-weight: 500;
  text-decoration: none;
  box-shadow: 0 4px 12px rgba(13, 148, 136, 0.35);
  transition: transform 0.15s ease, box-shadow 0.15s ease;
}

.setup-star__btn:hover {
  transform: translateY(-1px);
  box-shadow: 0 6px 16px rgba(13, 148, 136, 0.45);
}

@media (max-width: 768px) {
  .setup-star {
    flex-direction: column;
    align-items: flex-start;
  }

  .setup-star__btn {
    width: 100%;
    justify-content: center;
  }
}

.login-form-wrapper {
  flex: 1; display: flex; align-items: center;
  justify-content: center; padding: 40px; background: var(--ta-bg-page);
  position: relative;
}

.login-lang-switch {
  position: absolute;
  top: 24px;
  right: 24px;
  z-index: 10;
}

.login-form {
  width: 100%; max-width: 400px;
  padding: 36px; border-radius: var(--ta-radius-xl);
  background: var(--ta-bg-glass);
  backdrop-filter: blur(24px); -webkit-backdrop-filter: blur(24px);
  box-shadow: 0 8px 32px rgba(0, 0, 0, 0.2);
}

.login-form__header {
  margin-bottom: 32px;
}

.login-form__title {
  font-size: 26px; font-weight: 700;
  color: var(--ta-text-primary); margin-bottom: 6px;
}

.login-form__subtitle {
  font-size: 15px; color: var(--ta-text-tertiary);
}

@media (max-width: 768px) {
  .login-page { flex-direction: column; }
  .login-brand { display: none; }
  .login-form-wrapper { min-height: 100vh; }
}
</style>
