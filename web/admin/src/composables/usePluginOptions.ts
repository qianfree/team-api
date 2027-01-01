import { ref } from 'vue'
import request from '@/utils/request'
import { tr } from '@/i18n'

/**
 * JS 任务插件渠道（type=43）绑定插件的下拉选项。
 * 懒加载 + 进程内去重：仅在渠道表单需要时拉取一次。
 * 未启用（in_service=false）插件置灰不可选——绑定未启用插件的渠道会被调度
 * 目录静默剔除，调用侧只能看到「没有可用渠道」而不知原因，故配置期直接禁止；
 * in_service 与后端调度目录剔除用的 PluginActive 同口径（已启用 + 有激活
 * 版本 + 编译通过）。置灰而非隐藏：管理员能看到插件存在及不可选的原因。
 */
export function usePluginOptions() {
  const pluginOptions = ref<{ label: string; value: string; disabled?: boolean }[]>([])
  const pluginOptionsLoaded = ref(false)

  async function loadPluginOptions(force = false) {
    if (pluginOptionsLoaded.value && !force) return
    try {
      const res: any = await request.get('/admin/js-plugins')
      const list = res.data?.data?.list || res.data?.list || []
      pluginOptions.value = list.map((p: any) => ({
        label: tr('layout.plugin.optionLabel', {
          name: p.name,
          key: p.key,
          suffix: p.in_service ? '' : tr('layout.plugin.disabledSuffix'),
        }),
        value: p.key,
        disabled: !p.in_service,
      }))
      pluginOptionsLoaded.value = true
    } catch {
      // 拦截器已提示；选项保持为空，表单校验会拦截提交
    }
  }

  return { pluginOptions, loadPluginOptions }
}
