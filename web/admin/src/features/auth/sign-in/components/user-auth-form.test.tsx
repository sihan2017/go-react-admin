import { beforeEach, describe, expect, it, vi } from 'vitest'
import { render } from 'vitest-browser-react'
import { userEvent } from 'vitest/browser'
import { UserAuthForm } from './user-auth-form'

const FORM_MESSAGES = {
  usernameRequired: '请输入用户名',
  passwordRequired: '请输入密码',
} as const

const mocks = vi.hoisted(() => ({
  navigate: vi.fn(),
  setAuthenticated: vi.fn(),
  setUser: vi.fn(),
  restoreSession: vi.fn(() => Promise.resolve()),
  hydrate: vi.fn(() => Promise.resolve()),
  apiGet: vi.fn(() => Promise.resolve([])),
  apiPost: vi.fn(),
  getState: vi.fn(() => ({
    auth: {
      pageAccess: ['dashboard', 'roles'],
      applications: [{ id: 'admin', href: '/' }],
    },
  })),
}))

vi.mock('@/stores/auth-store', () => ({
  useAuthStore: Object.assign(
    () => ({
      auth: {
        setAuthenticated: mocks.setAuthenticated,
        restoreSession: mocks.restoreSession,
        setUser: mocks.setUser,
        hydrate: mocks.hydrate,
      },
    }),
    { getState: mocks.getState }
  ),
}))

vi.mock('@/lib/api-client', () => ({
  apiGet: mocks.apiGet,
  apiPost: mocks.apiPost,
}))

vi.mock('@tanstack/react-router', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@tanstack/react-router')>()
  return {
    ...actual,
    useNavigate: () => mocks.navigate,
    Link: ({
      children,
      to,
      className,
      ...rest
    }: {
      children?: React.ReactNode
      to: string
      className?: string
    }) => (
      <a href={to} className={className} {...rest}>
        {children}
      </a>
    ),
  }
})

describe('UserAuthForm', () => {
  beforeEach(() => {
    vi.clearAllMocks()
  })

  async function renderForm(redirectTo?: string) {
    const screen = await render(<UserAuthForm redirectTo={redirectTo} />)
    return {
      screen,
      usernameInput: screen.getByRole('textbox', { name: /^用户名$/i }),
      passwordInput: screen.getByLabelText(/^密码$/i),
      signInButton: screen.getByRole('button', {
        name: /账号密码登录/i,
      }),
    }
  }

  it('renders username, password and the password sign-in action', async () => {
    const { usernameInput, passwordInput, signInButton } = await renderForm()

    await expect.element(usernameInput).toBeInTheDocument()
    await expect.element(passwordInput).toBeInTheDocument()
    await expect.element(signInButton).toBeInTheDocument()
  })

  it('shows validation messages when submitting an empty form', async () => {
    const { screen, signInButton } = await renderForm()

    await userEvent.click(signInButton)

    await expect
      .element(screen.getByText(FORM_MESSAGES.usernameRequired))
      .toBeInTheDocument()
    await expect
      .element(screen.getByText(FORM_MESSAGES.passwordRequired))
      .toBeInTheDocument()
    expect(mocks.apiPost).not.toHaveBeenCalled()
  })

  it('uses the HttpOnly session, hydrates capabilities and redirects to the default route', async () => {
    mocks.apiPost.mockResolvedValueOnce({
      expires_in: 900,
      user: {
        id: 'u1',
        code: 'EMP001',
        username: 'admin',
        display_name: 'Admin',
        email: 'admin@example.com',
      },
    })

    const { usernameInput, passwordInput, signInButton } = await renderForm()

    await userEvent.fill(usernameInput, 'admin')
    await userEvent.fill(passwordInput, 'Admin@123456')
    await userEvent.click(signInButton)

    await vi.waitFor(() => expect(mocks.setAuthenticated).toHaveBeenCalledWith(true))
    expect(mocks.apiPost).toHaveBeenCalledWith('/api/v1/auth/login', {
      username: 'admin',
      password: 'Admin@123456',
      client_id: 'admin-web',
    })
    expect(mocks.setAuthenticated).toHaveBeenCalledTimes(1)
    expect(mocks.setUser).toHaveBeenCalledWith(
      expect.objectContaining({ id: 'u1', username: 'admin' })
    )
    await vi.waitFor(() => expect(mocks.hydrate).toHaveBeenCalled())
    await vi.waitFor(() =>
      expect(mocks.navigate).toHaveBeenCalledWith({ to: '/', replace: true })
    )
  })

  it('honours redirectTo after a successful sign-in', async () => {
    mocks.getState.mockReturnValueOnce({
      auth: {
        pageAccess: ['dashboard', 'settings'],
        applications: [{ id: 'admin', href: '/' }],
      },
    })
    mocks.apiPost.mockResolvedValueOnce({
      tokens: { access_token: 'access-1', refresh_token: 'refresh-1' },
      user: {
        id: 'u1',
        username: 'admin',
        display_name: 'Admin',
        email: 'admin@example.com',
      },
    })

    const { usernameInput, passwordInput, signInButton } =
      await renderForm('/admin/settings')

    await userEvent.fill(usernameInput, 'admin')
    await userEvent.fill(passwordInput, 'Admin@123456')
    await userEvent.click(signInButton)

    await vi.waitFor(() =>
      expect(mocks.navigate).toHaveBeenCalledWith({
        to: '/settings',
        replace: true,
      })
    )
  })

  it('returns to the homepage when the original page is no longer authorized', async () => {
    mocks.getState.mockReturnValueOnce({
      auth: {
        pageAccess: ['dashboard'],
        applications: [{ id: 'admin', href: '/' }],
      },
    })
    mocks.apiPost.mockResolvedValueOnce({
      tokens: { access_token: 'access-1', refresh_token: 'refresh-1' },
      user: { id: 'u1', username: 'admin', display_name: 'Admin' },
    })
    const { usernameInput, passwordInput, signInButton } =
      await renderForm('/admin/roles')
    await userEvent.fill(usernameInput, 'admin')
    await userEvent.fill(passwordInput, 'example-password')
    await userEvent.click(signInButton)
    await vi.waitFor(() =>
      expect(mocks.navigate).toHaveBeenCalledWith({ to: '/', replace: true })
    )
  })
})
