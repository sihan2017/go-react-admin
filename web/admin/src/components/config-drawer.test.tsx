import { clearCookies } from '@/test-utils/cookies'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { render } from 'vitest-browser-react'
import { page, userEvent } from 'vitest/browser'
import { getCookie, setCookie } from '@/lib/cookies'
import { DirectionProvider } from '@/context/direction-provider'
import { LayoutProvider } from '@/context/layout-provider'
import { ThemeProvider } from '@/context/theme-provider'
import { SidebarProvider } from '@/components/ui/sidebar'
import { ConfigDrawer } from './config-drawer'

const DRAWER_NAME = /^界面语言与主题外观$/

async function renderConfigDrawer({
  sidebarDefaultOpen = true,
}: {
  sidebarDefaultOpen?: boolean
} = {}) {
  return await render(
    <DirectionProvider>
      <ThemeProvider>
        <LayoutProvider>
          <SidebarProvider defaultOpen={sidebarDefaultOpen}>
            <ConfigDrawer />
          </SidebarProvider>
        </LayoutProvider>
      </ThemeProvider>
    </DirectionProvider>
  )
}

async function openDrawer() {
  await userEvent.click(page.getByRole('button', { name: DRAWER_NAME }))
  await expect
    .element(page.getByRole('heading', { name: DRAWER_NAME }))
    .toBeInTheDocument()
}

describe('ConfigDrawer (integration)', () => {
  beforeEach(() => {
    vi.clearAllMocks()

    clearCookies()

    document.documentElement.classList.remove('light', 'dark')
    document.documentElement.removeAttribute('dir')
  })

  it('opens the drawer and renders the sections', async () => {
    await renderConfigDrawer()
    await openDrawer()

    const drawer = page.getByRole('dialog', { name: DRAWER_NAME })
    await expect.element(drawer).toBeInTheDocument()

    await expect
      .element(drawer.getByText(/^深浅主题$/).first())
      .toBeInTheDocument()
    await expect
      .element(drawer.getByText(/^折叠方式$/).first())
      .toBeInTheDocument()
    await expect
      .element(drawer.getByText(/^侧栏外观样式$/).first())
      .toBeInTheDocument()
    await expect
      .element(drawer.getByText(/^LTR \/ RTL$/).first())
      .toBeInTheDocument()
    await expect
      .element(page.getByRole('button', { name: /^恢复默认布局$/ }))
      .toBeInTheDocument()
  })

  describe('theme preference', () => {
    it('applies light theme to <html> and cookie', async () => {
      await renderConfigDrawer()
      await openDrawer()
      await userEvent.click(page.getByRole('radio', { name: /select 浅色/i }))
      await vi.waitFor(() =>
        expect(document.documentElement.classList.contains('light')).toBe(true)
      )
      expect(getCookie('vite-ui-theme')).toBe('light')
    })

    it('applies dark theme to <html> and cookie', async () => {
      await renderConfigDrawer()
      await openDrawer()
      await userEvent.click(page.getByRole('radio', { name: /select 深色/i }))
      await vi.waitFor(() =>
        expect(document.documentElement.classList.contains('dark')).toBe(true)
      )
      expect(getCookie('vite-ui-theme')).toBe('dark')
    })

    it('applies system theme: stores cookie and applies a resolved light or dark class', async () => {
      // Pre-seed light so mounted theme is not system; re-selecting System alone would not fire setTheme.
      setCookie('vite-ui-theme', 'light')

      await renderConfigDrawer()
      await openDrawer()

      await userEvent.click(
        page.getByRole('radio', { name: /select 跟随系统/i })
      )
      await vi.waitFor(() => expect(getCookie('vite-ui-theme')).toBe('system'))
      await vi.waitFor(() => {
        const root = document.documentElement
        const hasLight = root.classList.contains('light')
        const hasDark = root.classList.contains('dark')
        expect(hasLight !== hasDark).toBe(true)
      })
    })
  })

  describe('sidebar variant', () => {
    it('selecting floating updates layout_variant cookie', async () => {
      await renderConfigDrawer()
      await openDrawer()

      await userEvent.click(
        page.getByRole('radio', { name: /select floating/i })
      )
      await vi.waitFor(() =>
        expect(getCookie('layout_variant')).toBe('floating')
      )
    })

    it('selecting sidebar updates layout_variant cookie', async () => {
      await renderConfigDrawer()
      await openDrawer()

      await userEvent.click(
        page.getByRole('radio', { name: /^select sidebar$/i })
      )
      await vi.waitFor(() =>
        expect(getCookie('layout_variant')).toBe('sidebar')
      )
    })

    it('selecting inset updates layout_variant cookie after another variant', async () => {
      await renderConfigDrawer()
      await openDrawer()

      await userEvent.click(
        page.getByRole('radio', { name: /select floating/i })
      )
      await vi.waitFor(() =>
        expect(getCookie('layout_variant')).toBe('floating')
      )

      await userEvent.click(page.getByRole('radio', { name: /select inset/i }))
      await vi.waitFor(() => expect(getCookie('layout_variant')).toBe('inset'))
    })
  })

  it('selecting full layout sets collapsible to offcanvas and closes sidebar', async () => {
    await renderConfigDrawer({ sidebarDefaultOpen: true })
    await openDrawer()

    await userEvent.click(
      page.getByRole('radio', { name: /select 完全抽屉收起/i })
    )
    await vi.waitFor(() =>
      expect(getCookie('layout_collapsible')).toBe('offcanvas')
    )
    await vi.waitFor(() => expect(getCookie('sidebar_state')).toBe('false'))
  })

  describe('section reset buttons', () => {
    it('resets theme via section control after choosing dark', async () => {
      await renderConfigDrawer()
      await openDrawer()

      await userEvent.click(page.getByRole('radio', { name: /select 深色/i }))
      await vi.waitFor(() => expect(getCookie('vite-ui-theme')).toBe('dark'))

      await userEvent.click(
        page.getByRole('button', { name: /^恢复默认主题$/ })
      )
      await vi.waitFor(() => expect(getCookie('vite-ui-theme')).toBe('system'))
    })

    it('resets direction via section control after choosing RTL', async () => {
      await renderConfigDrawer()
      await openDrawer()

      await userEvent.click(page.getByRole('radio', { name: /select rtl/i }))
      await vi.waitFor(() =>
        expect(document.documentElement.getAttribute('dir')).toBe('rtl')
      )

      await userEvent.click(
        page.getByRole('button', { name: /^reset direction to default$/i })
      )
      await vi.waitFor(() =>
        expect(document.documentElement.getAttribute('dir')).toBe('ltr')
      )
      expect(getCookie('dir')).toBe('ltr')
    })

    it('resets sidebar style via section control after choosing floating', async () => {
      await renderConfigDrawer()
      await openDrawer()

      await userEvent.click(
        page.getByRole('radio', { name: /select floating/i })
      )
      await vi.waitFor(() =>
        expect(getCookie('layout_variant')).toBe('floating')
      )

      await userEvent.click(
        page.getByRole('button', { name: /^恢复默认侧边栏样式$/ })
      )
      await vi.waitFor(() => expect(getCookie('layout_variant')).toBe('inset'))
    })

    it('resets layout via section control after choosing compact', async () => {
      await renderConfigDrawer({ sidebarDefaultOpen: true })
      await openDrawer()

      await userEvent.click(
        page.getByRole('radio', { name: /select 折叠为图标栏/i })
      )
      await vi.waitFor(() => expect(getCookie('sidebar_state')).toBe('false'))

      await userEvent.click(
        page.getByRole('button', { name: /^恢复默认折叠方式$/ })
      )
      await vi.waitFor(() => expect(getCookie('sidebar_state')).toBe('true'))
      await vi.waitFor(() =>
        expect(getCookie('layout_collapsible')).toBe('icon')
      )
    })
  })

  it('changes direction and applies it to <html dir>', async () => {
    await renderConfigDrawer()

    await openDrawer()

    await userEvent.click(page.getByRole('radio', { name: /select rtl/i }))
    await vi.waitFor(() =>
      expect(document.documentElement.getAttribute('dir')).toBe('rtl')
    )
    expect(getCookie('dir')).toBe('rtl')
  })

  it('updates layout: selecting a non-default mode closes the sidebar', async () => {
    await renderConfigDrawer({ sidebarDefaultOpen: true })

    await openDrawer()

    await expect
      .element(page.getByRole('radio', { name: /select 默认布局/i }))
      .toHaveAttribute('data-state', 'checked')

    await userEvent.click(
      page.getByRole('radio', { name: /select 折叠为图标栏/i })
    )

    await vi.waitFor(() => expect(getCookie('sidebar_state')).toBe('false'))
    await vi.waitFor(() => expect(getCookie('layout_collapsible')).toBe('icon'))
  })

  it('reset restores defaults across sidebar/theme/layout/direction', async () => {
    await renderConfigDrawer({ sidebarDefaultOpen: true })

    await openDrawer()

    await userEvent.click(page.getByRole('radio', { name: /select 深色/i }))
    await userEvent.click(page.getByRole('radio', { name: /select rtl/i }))
    await userEvent.click(page.getByRole('radio', { name: /select floating/i }))
    await userEvent.click(
      page.getByRole('radio', { name: /select 完全抽屉收起/i })
    )

    await vi.waitFor(() => expect(getCookie('vite-ui-theme')).toBe('dark'))
    await vi.waitFor(() => expect(getCookie('dir')).toBe('rtl'))
    await vi.waitFor(() => expect(getCookie('layout_variant')).toBe('floating'))
    await vi.waitFor(() =>
      expect(getCookie('layout_collapsible')).toBe('offcanvas')
    )

    await userEvent.click(page.getByRole('button', { name: /^恢复默认布局$/ }))

    await vi.waitFor(() => expect(getCookie('sidebar_state')).toBe('true'))
    await vi.waitFor(() => expect(getCookie('dir')).toBeUndefined())
    await vi.waitFor(() => expect(getCookie('vite-ui-theme')).toBeUndefined())
    await vi.waitFor(() => expect(getCookie('layout_variant')).toBe('inset'))
    await vi.waitFor(() => expect(getCookie('layout_collapsible')).toBe('icon'))
    await vi.waitFor(() =>
      expect(document.documentElement.getAttribute('dir')).toBe('ltr')
    )
  })
})
