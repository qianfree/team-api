import { ref, watch, nextTick, onBeforeUnmount, type Ref } from 'vue'

export interface StickyScrollOptions {
  /** 距底部多少 px 以内视为「贴底」（默认 36） */
  threshold?: number
}

/**
 * 贴底滚动跟随（对话流 / 代码流共用）。
 *
 * 默认贴底（pinned=true）：新内容到达时调用 follow() 会自动滚到最底部；
 * 用户一旦上滑查看历史，立即解除跟随（pinned=false），后续内容追加不再抢滚动；
 * 用户自己滑回底部、或调用 jumpToBottom()（「回到底部」按钮 / 发送新消息）时恢复跟随。
 *
 * 注意：只负责「是否跟随」与滚动落点，何时触发由调用方在流式更新里调 follow()。
 */
export function useStickyScroll(elRef: Ref<HTMLElement | null>, options: StickyScrollOptions = {}) {
  const threshold = options.threshold ?? 36
  /** true = 跟随最新输出（贴底）；false = 用户正在查看历史内容 */
  const pinned = ref(true)

  let bound: HTMLElement | null = null

  function distanceToBottom(el: HTMLElement): number {
    return el.scrollHeight - el.scrollTop - el.clientHeight
  }

  function onScroll() {
    const el = bound
    if (!el) return
    // 程序化落底（distance≈0）仍算贴底；用户上滑超过阈值即解除跟随
    pinned.value = distanceToBottom(el) <= threshold
  }

  function onWheel(ev: WheelEvent) {
    const el = bound
    if (!el || ev.deltaY >= 0) return
    // 上滑立即解除跟随：避免下一帧流式追加把用户拽回底部（scroll 事件略晚于 wheel）
    // 内容不足一屏（没有可滚动距离）时不解锁，避免出现无意义的「回到底部」
    if (el.scrollHeight > el.clientHeight) pinned.value = false
  }

  function bind(el: HTMLElement | null) {
    if (bound === el) return
    if (bound) {
      bound.removeEventListener('scroll', onScroll)
      bound.removeEventListener('wheel', onWheel)
    }
    bound = el
    if (bound) {
      bound.addEventListener('scroll', onScroll, { passive: true })
      bound.addEventListener('wheel', onWheel, { passive: true })
    }
  }

  // 模板 ref 可能随 v-if 切换重建（如右栏流式草稿 ↔ 已提交版本），跟随重建重新绑定
  watch(elRef, (el) => bind(el || null), { immediate: true, flush: 'post' })
  onBeforeUnmount(() => bind(null))

  /** 贴底时跟随到底部；用户已上滑查看历史则不打扰 */
  async function follow() {
    await nextTick()
    if (!pinned.value) return
    const el = elRef.value
    if (el) el.scrollTop = el.scrollHeight
  }

  /** 强制回到底部并恢复跟随（发送消息 / 点击「回到底部」） */
  async function jumpToBottom() {
    pinned.value = true
    await nextTick()
    const el = elRef.value
    if (el) el.scrollTop = el.scrollHeight
  }

  /** 仅恢复跟随状态、不滚动（新一轮输出开始前重置） */
  function pin() {
    pinned.value = true
  }

  return { pinned, follow, jumpToBottom, pin }
}
