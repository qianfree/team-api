import { describe, it, expect, afterEach } from 'vitest'
import { defineComponent, createApp, ref, nextTick, type App } from 'vue'
import { useStickyScroll } from './useStickyScroll'

/** 最小滚动容器替身：只需 scrollTop / scrollHeight / clientHeight 与事件派发 */
class FakeScrollEl extends EventTarget {
  scrollHeight = 1000
  clientHeight = 300
  scrollTop = 700

  emit(type: string, init: Record<string, unknown> = {}) {
    const ev = new Event(type)
    Object.assign(ev, init)
    this.dispatchEvent(ev)
  }
}

let app: App | null = null

afterEach(() => {
  app?.unmount()
  app = null
})

function setup(initial: FakeScrollEl | null = new FakeScrollEl()) {
  const elRef = ref<FakeScrollEl | null>(initial)
  let api!: ReturnType<typeof useStickyScroll>
  app = createApp(
    defineComponent({
      setup() {
        api = useStickyScroll(elRef as never)
        return () => null
      },
    }),
  )
  app.mount(document.createElement('div'))
  return { elRef, api }
}

describe('useStickyScroll', () => {
  it('默认贴底：follow 跟随到最底部', async () => {
    const { elRef, api } = setup()
    const el = elRef.value!
    el.scrollHeight = 1200
    await api.follow()
    expect(api.pinned.value).toBe(true)
    expect(el.scrollTop).toBe(1200)
  })

  it('用户上滑后解除跟随，内容继续增长也不拽回底部', async () => {
    const { elRef, api } = setup()
    const el = elRef.value!

    // 用户向上滚到历史位置
    el.scrollTop = 200
    el.emit('scroll')
    expect(api.pinned.value).toBe(false)

    // 流式内容增长：follow 不生效，滚动位置保持
    el.scrollHeight = 1600
    await api.follow()
    expect(el.scrollTop).toBe(200)
  })

  it('用户滑回底部自动恢复跟随并跟随新内容', async () => {
    const { elRef, api } = setup()
    const el = elRef.value!

    el.scrollTop = 200
    el.emit('scroll')
    expect(api.pinned.value).toBe(false)

    el.scrollTop = 700
    el.emit('scroll')
    expect(api.pinned.value).toBe(true)

    el.scrollHeight = 1800
    await api.follow()
    expect(el.scrollTop).toBe(1800)
  })

  it('wheel 上滑立即解除跟随（早于 scroll 事件）', () => {
    const { elRef, api } = setup()
    elRef.value!.emit('wheel', { deltaY: -120 })
    expect(api.pinned.value).toBe(false)
  })

  it('内容不足一屏时 wheel 上滑不误解锁', () => {
    const small = new FakeScrollEl()
    small.scrollHeight = 240
    small.clientHeight = 300
    small.scrollTop = 0
    const { api } = setup(small)
    small.emit('wheel', { deltaY: -120 })
    expect(api.pinned.value).toBe(true)
  })

  it('jumpToBottom 强制回到底部并恢复跟随', async () => {
    const { elRef, api } = setup()
    const el = elRef.value!

    el.scrollTop = 100
    el.emit('scroll')
    expect(api.pinned.value).toBe(false)

    el.scrollHeight = 1500
    await api.jumpToBottom()
    expect(el.scrollTop).toBe(1500)
    expect(api.pinned.value).toBe(true)
  })

  it('滚动容器被重建后重新绑定监听', async () => {
    const { elRef, api } = setup()
    const next = new FakeScrollEl()
    elRef.value = next
    await nextTick()

    next.scrollTop = 100
    next.emit('scroll')
    expect(api.pinned.value).toBe(false)
    await api.follow()
    expect(next.scrollTop).toBe(100)
  })
})
