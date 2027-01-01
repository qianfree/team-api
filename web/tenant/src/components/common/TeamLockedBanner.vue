<script setup lang="ts">
import Icon from '@/components/common/Icon.vue'
</script>

<template>
	<div class="card p-10 flex flex-col items-center justify-center text-center animate-slide-up">
		<div class="h-16 w-16 rounded-2xl bg-surface-3 flex items-center justify-center mb-4">
			<Icon name="lock" size="lg" class="text-ink-3" />
		</div>
		<h3 class="text-lg font-semibold text-ink mb-2">{{ $t('layout.teamLocked.title') }}</h3>
		<p class="text-sm text-ink-3 max-w-sm mb-6 leading-relaxed">
			{{ $t('layout.teamLocked.desc') }}
		</p>
		<router-link to="/tenant/organization" class="btn btn-primary">
			<Icon name="cog" size="sm" />
			{{ $t('layout.teamLocked.cta') }}
		</router-link>
	</div>
</template>
