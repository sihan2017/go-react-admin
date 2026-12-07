import { beforeEach, describe, expect, it, vi } from 'vitest'
import { render } from 'vitest-browser-react'
import { page, userEvent } from 'vitest/browser'
import { SignOutDialog } from './sign-out-dialog'

const mocks = vi.hoisted(() => ({
  navigate: vi.fn(),
  logout: vi.fn(() => Promise.resolve()),
}))

const MOCK_HREF = 'https://app.test/dashboard?tab=1'

vi.mock('@/stores/auth-store', () => ({
  useAuthStore: () => ({
    auth: { logout: mocks.logout },
  }),
}))

vi.mock('@tanstack/react-router', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@tanstack/react-router')>()
  return {
    ...actual,
    useNavigate: () => mocks.navigate,
    useLocation: () => ({ href: MOCK_HREF }),
  }
})

describe('SignOutDialog', () => {
  beforeEach(() => {
    vi.clearAllMocks()
  })

  it('revokes the session and navigates to sign-in with the current location', async () => {
    await render(<SignOutDialog open onOpenChange={vi.fn()} />)

    await userEvent.click(page.getByRole('button', { name: /^退出登录$/i }))

    await vi.waitFor(() => expect(mocks.logout).toHaveBeenCalledOnce())
    expect(mocks.navigate).toHaveBeenCalledWith({
      to: '/sign-in',
      search: { redirect: MOCK_HREF },
      replace: true,
    })
  })

  it('does not touch the session when Cancel is clicked', async () => {
    await render(<SignOutDialog open onOpenChange={vi.fn()} />)

    await userEvent.click(page.getByRole('button', { name: /^取消$/i }))

    expect(mocks.logout).not.toHaveBeenCalled()
    expect(mocks.navigate).not.toHaveBeenCalled()
  })
})
