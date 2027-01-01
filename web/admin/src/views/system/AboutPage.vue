<script setup lang="ts">
import { h } from 'vue'
import type { Component } from 'vue'
import PageHeader from '@/components/PageHeader.vue'
import { tr } from '@/i18n'
import {
  IconInfoCircle,
  IconGithub,
  IconLink,
  IconStar,
  IconFile,
  IconUserGroup,
  IconApps,
  IconCodeBlock,
  IconBranch,
  IconSafe,
  IconEye,
} from '@arco-design/web-vue/es/icon'

const appVersion = __APP_VERSION__ || 'dev'
const repoUrl = 'https://github.com/qianfree/team-api'
const issuesUrl = `${repoUrl}/issues`
const noticesUrl = `${repoUrl}/blob/main/THIRD_PARTY_NOTICES.md`
const licenseUrl = `${repoUrl}/blob/main/LICENSE`
const readmeUrl = `${repoUrl}#readme`

const projectInfo = [
  { label: tr('system.about.labelProjectName'), value: 'Team-API' },
  { label: tr('system.about.labelVersion'), value: appVersion },
  { label: tr('system.about.labelLicense'), value: tr('system.about.licenseValue'), url: licenseUrl },
  { label: tr('system.about.labelRepo'), value: repoUrl.replace('https://', ''), url: repoUrl },
  { label: tr('system.about.labelIssues'), value: 'GitHub Issues', url: issuesUrl },
]

interface Feature {
  icon: Component
  title: string
  desc: string
}

const features: Feature[] = [
  {
    icon: IconUserGroup,
    title: tr('system.about.f1Title'),
    desc: tr('system.about.f1Desc'),
  },
  {
    icon: IconApps,
    title: tr('system.about.f2Title'),
    desc: tr('system.about.f2Desc'),
  },
  {
    icon: IconCodeBlock,
    title: tr('system.about.f3Title'),
    desc: tr('system.about.f3Desc'),
  },
  {
    icon: IconBranch,
    title: tr('system.about.f4Title'),
    desc: tr('system.about.f4Desc'),
  },
  {
    icon: IconSafe,
    title: tr('system.about.f5Title'),
    desc: tr('system.about.f5Desc'),
  },
  {
    icon: IconEye,
    title: tr('system.about.f6Title'),
    desc: tr('system.about.f6Desc'),
  },
]
</script>

<template>
  <div class="about-page">
    <PageHeader
      :title="$t('route.about')"
      :description="$t('system.about.desc')"
    />

    <div class="about-grid">
      <!-- 项目信息 -->
      <div class="about-card about-card--wide">
        <div class="about-card__header">
          <div class="project-logo">T</div>
          <div>
            <div class="project-name">Team-API</div>
            <div class="project-desc">{{ $t('system.about.projectDesc') }}</div>
          </div>
        </div>
        <div class="about-card__body">
          <div class="info-grid">
            <div
              v-for="item in projectInfo"
              :key="item.label"
              class="info-item"
            >
              <span class="info-item__label">{{ item.label }}</span>
              <a
                v-if="item.url"
                :href="item.url"
                target="_blank"
                rel="noopener noreferrer"
                class="info-item__value info-item__value--link"
              >
                <IconLink />
                {{ item.value }}
              </a>
              <span v-else class="info-item__value">{{ item.value }}</span>
            </div>
          </div>
        </div>
      </div>

      <!-- 项目介绍 -->
      <div class="about-card about-card--wide about-card--intro">
        <div class="about-card__title">
          <IconApps />
          {{ $t('system.about.introTitle') }}
        </div>
        <div class="about-card__body">
          <p class="intro-text">
            {{ $t('system.about.introText') }}
          </p>
          <div class="feature-grid">
            <div
              v-for="feat in features"
              :key="feat.title"
              class="feature"
            >
              <div class="feature__icon">
                <component :is="feat.icon" />
              </div>
              <div class="feature__body">
                <div class="feature__title">{{ feat.title }}</div>
                <div class="feature__desc">{{ feat.desc }}</div>
              </div>
            </div>
          </div>
          <div class="license-actions">
            <a
              :href="readmeUrl"
              target="_blank"
              rel="noopener noreferrer"
              class="license-link"
            >
              <IconFile />
              {{ $t('system.about.viewReadme') }}
            </a>
          </div>
        </div>
      </div>

      <!-- 许可证说明 -->
      <div class="about-card">
        <div class="about-card__title">
          <IconInfoCircle />
          {{ $t('system.about.licenseSection') }}
        </div>
        <div class="about-card__body">
          <p class="license-text">
            {{ $t('system.about.licenseText1') }}
          </p>
          <p class="license-text">
            {{ $t('system.about.licenseText2') }}
          </p>
          <div class="license-actions">
            <a
              :href="licenseUrl"
              target="_blank"
              rel="noopener noreferrer"
              class="license-link"
            >
              <IconFile />
              {{ $t('system.about.viewLicense') }}
            </a>
          </div>
        </div>
      </div>

      <!-- 第三方组件 -->
      <div class="about-card">
        <div class="about-card__title">
          <IconFile />
          {{ $t('system.about.noticesSection') }}
        </div>
        <div class="about-card__body">
          <p class="section-text">
            {{ $t('system.about.noticesText') }}
          </p>
          <div class="license-actions">
            <a
              :href="noticesUrl"
              target="_blank"
              rel="noopener noreferrer"
              class="license-link"
            >
              <IconLink />
              {{ $t('system.about.viewNotices') }}
            </a>
          </div>
        </div>
      </div>
    </div>

    <!-- Star 引导 -->
    <div class="star-card">
      <div class="star-card__content">
        <div class="star-card__icon">
          <IconGithub />
        </div>
        <div class="star-card__text">
          <div class="star-card__title">{{ $t('system.about.starTitle') }}</div>
          <div class="star-card__desc">
            {{ $t('system.about.starDesc') }}
          </div>
        </div>
      </div>
      <a
        :href="repoUrl"
        target="_blank"
        rel="noopener noreferrer"
        class="star-card__btn"
      >
        <IconStar />
        {{ $t('system.about.starBtn') }}
      </a>
    </div>
  </div>
</template>

<style scoped>
.about-page {
  padding-bottom: 24px;
}

.about-grid {
  display: grid;
  grid-template-columns: 2fr 1fr;
  gap: 20px;
  margin-bottom: 20px;
}

.about-card {
  background: var(--ta-bg-card);
  border: 1px solid var(--ta-border);
  border-radius: var(--ta-radius-lg);
  box-shadow: var(--ta-shadow-card);
  overflow: hidden;
}

.about-card--wide {
  grid-column: 1 / -1;
}

.about-card__header {
  display: flex;
  align-items: center;
  gap: 16px;
  padding: 24px;
  border-bottom: 1px solid var(--ta-border);
  background: linear-gradient(135deg, var(--ta-primary-light) 0%, var(--ta-bg-card) 100%);
}

.project-logo {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 56px;
  height: 56px;
  background: var(--ta-primary-gradient);
  border-radius: var(--ta-radius);
  font-size: 26px;
  font-weight: 700;
  color: #fff;
  box-shadow: var(--ta-shadow-button);
  flex-shrink: 0;
}

.project-name {
  font-size: 18px;
  font-weight: 700;
  color: var(--ta-text-primary);
}

.project-desc {
  font-size: 14px;
  color: var(--ta-text-tertiary);
  margin-top: 2px;
}

.about-card__title {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 16px 20px;
  font-size: 15px;
  font-weight: 600;
  color: var(--ta-text-primary);
  border-bottom: 1px solid var(--ta-border);
}

.about-card__body {
  padding: 20px;
}

.info-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(280px, 1fr));
  gap: 16px;
}

.info-item {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.info-item__label {
  font-size: 13px;
  color: var(--ta-text-tertiary);
}

.info-item__value {
  font-size: 14px;
  color: var(--ta-text-primary);
  word-break: break-all;
}

.info-item__value--link {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  color: var(--ta-primary);
  text-decoration: none;
  transition: color var(--ta-duration-fast) var(--ta-ease);
}

.info-item__value--link:hover {
  color: var(--ta-primary-hover);
  text-decoration: underline;
}

.license-text,
.section-text {
  font-size: 14px;
  line-height: 1.7;
  color: var(--ta-text-secondary);
  margin: 0 0 12px;
}

.license-text:last-child,
.section-text:last-child {
  margin-bottom: 0;
}

.license-actions {
  margin-top: 16px;
}

.intro-text {
  font-size: 14px;
  line-height: 1.7;
  color: var(--ta-text-secondary);
  margin: 0 0 20px;
}

.feature-grid {
  display: grid;
  grid-template-columns: repeat(3, 1fr);
  gap: 16px;
}

.feature {
  display: flex;
  align-items: flex-start;
  gap: 12px;
  padding: 14px;
  background: var(--ta-bg-secondary);
  border: 1px solid var(--ta-border-light);
  border-radius: var(--ta-radius);
  transition: transform var(--ta-duration-fast) var(--ta-ease),
              box-shadow var(--ta-duration-fast) var(--ta-ease);
}

.feature:hover {
  transform: translateY(-1px);
  box-shadow: var(--ta-shadow-hover);
}

.feature__icon {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 36px;
  height: 36px;
  flex-shrink: 0;
  border-radius: 8px;
  background: var(--ta-primary-light);
  color: var(--ta-primary);
  font-size: 18px;
}

.feature__body {
  min-width: 0;
}

.feature__title {
  font-size: 14px;
  font-weight: 600;
  color: var(--ta-text-primary);
  margin-bottom: 4px;
}

.feature__desc {
  font-size: 12.5px;
  line-height: 1.6;
  color: var(--ta-text-tertiary);
}

@media (max-width: 900px) {
  .feature-grid {
    grid-template-columns: repeat(2, 1fr);
  }
}

@media (max-width: 600px) {
  .feature-grid {
    grid-template-columns: 1fr;
  }
}

.license-link {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 14px;
  color: var(--ta-primary);
  text-decoration: none;
  font-weight: 500;
}

.license-link:hover {
  text-decoration: underline;
}

.star-card {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  padding: 20px 24px;
  background: linear-gradient(135deg, var(--ta-primary-light) 0%, var(--ta-bg-card) 100%);
  border: 1px solid var(--ta-border);
  border-radius: var(--ta-radius-lg);
  box-shadow: var(--ta-shadow-card);
}

.star-card__content {
  display: flex;
  align-items: center;
  gap: 16px;
  min-width: 0;
}

.star-card__icon {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 44px;
  height: 44px;
  border-radius: 50%;
  background: #0f172a;
  color: #fff;
  font-size: 22px;
  flex-shrink: 0;
}

.star-card__text {
  min-width: 0;
}

.star-card__title {
  font-size: 15px;
  font-weight: 600;
  color: var(--ta-text-primary);
  margin-bottom: 4px;
}

.star-card__desc {
  font-size: 13px;
  color: var(--ta-text-secondary);
}

.star-card__btn {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  flex-shrink: 0;
  padding: 10px 18px;
  border-radius: var(--ta-radius);
  background: var(--ta-primary-gradient);
  color: #fff;
  font-size: 14px;
  font-weight: 500;
  text-decoration: none;
  box-shadow: var(--ta-shadow-button);
  transition: box-shadow var(--ta-duration-fast) var(--ta-ease), transform var(--ta-duration-fast) var(--ta-ease);
}

.star-card__btn:hover {
  box-shadow: var(--ta-shadow-button-hover);
  transform: translateY(-1px);
}

@media (max-width: 768px) {
  .about-grid {
    grid-template-columns: 1fr;
  }

  .about-card--wide {
    grid-column: auto;
  }

  .star-card {
    flex-direction: column;
    align-items: flex-start;
  }

  .star-card__btn {
    width: 100%;
    justify-content: center;
  }
}
</style>
