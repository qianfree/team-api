<script setup lang="ts">
/**
 * 看板卡片：标题 + 范围说明（scope）+ 右侧操作区。
 * scope 用来写明时间窗（如「近 30 天」），避免切换某个区块的范围后其它卡片悄悄跟着变却无提示。
 */
defineProps<{
  title: string
  scope?: string
  /** body 不加内边距（表格/列表贴边时用） */
  flush?: boolean
}>()
</script>

<template>
  <section class="dash-card">
    <header class="dash-card__head">
      <h3 class="dash-card__title">{{ title }}</h3>
      <slot name="badge" />
      <span v-if="scope" class="dash-card__scope">{{ scope }}</span>
      <div class="dash-card__extra"><slot name="extra" /></div>
    </header>
    <div class="dash-card__body" :class="{ 'is-flush': flush }">
      <slot />
    </div>
  </section>
</template>

<style scoped>
.dash-card {
  min-width: 0;
  display: flex;
  flex-direction: column;
  background: var(--ta-bg-card);
  border: 1px solid var(--ta-border-light);
  border-radius: var(--ta-radius);
  box-shadow: var(--ta-shadow-default);
}

.dash-card__head {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: 48px;
  padding: 10px 16px;
  border-bottom: 1px solid var(--ta-border-light);
}

.dash-card__title {
  font-size: 14px;
  font-weight: 600;
  color: var(--ta-text-primary);
  white-space: nowrap;
}

.dash-card__scope {
  font-size: 12px;
  color: var(--ta-text-tertiary);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.dash-card__extra {
  margin-left: auto;
  display: flex;
  align-items: center;
  gap: 8px;
  flex-shrink: 0;
}

.dash-card__body {
  flex: 1;
  min-height: 0;
  padding: 14px 16px;
}

.dash-card__body.is-flush {
  padding: 0;
}

@media (max-width: 767px) {
  .dash-card__head {
    flex-wrap: wrap;
  }
}
</style>
