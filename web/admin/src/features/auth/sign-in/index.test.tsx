import { describe, expect, it, vi } from 'vitest'
import { render } from 'vitest-browser-react'
import { SignIn } from './index'

vi.mock('@tanstack/react-router', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@tanstack/react-router')>()
  return {
    ...actual,
    useSearch: () => ({}),
  }
})

vi.mock('@/components/language-switch', () => ({
  LanguageSwitch: () => null,
}))
vi.mock('@/components/theme-switch', () => ({
  ThemeSwitch: () => null,
}))
vi.mock('./components/user-auth-form', () => ({
  UserAuthForm: () => <form aria-label='mock sign-in form' />,
}))

describe('SignIn layout', () => {
  it('keeps the default shadcn-admin content width and sign-in description', async () => {
    const screen = await render(<SignIn />)

    const appName = screen.getByRole('heading', {
      name: 'Go React Admin',
    })
    const contentColumn = appName.element().parentElement?.parentElement
    expect(contentColumn?.className).toContain('sm:w-[480px]')

    await expect
      .element(screen.getByText('输入用户名和密码登录您的账号'))
      .toBeInTheDocument()
    const cardTitle = screen.getByText('登录平台')
    const card = cardTitle.element().parentElement?.parentElement
    expect(card?.className).toContain('w-full')
    expect(card?.className).not.toContain('max-w-md')
  })
})
