import { describe, expect, it, vi } from 'vitest'
import { render } from 'vitest-browser-react'
import { userEvent } from 'vitest/browser'
import { DatePicker } from './date-picker'

/**
 * Guards the react-day-picker v10 upgrade: the calendar must still open, render a
 * day grid, and report the picked day through `onSelect`.
 */
describe('DatePicker', () => {
  it('opens the calendar and reports the selected day', async () => {
    const onSelect = vi.fn()
    const { getByRole } = await render(
      <DatePicker
        selected={undefined}
        onSelect={onSelect}
        placeholder='开始日期'
      />
    )

    await userEvent.click(getByRole('button', { name: '开始日期' }))

    await expect.element(getByRole('grid')).toBeInTheDocument()

    const grid = getByRole('grid').element()
    const dayButton = Array.from(
      grid.querySelectorAll<HTMLButtonElement>('button[data-day]')
    ).find((btn) => !btn.disabled)

    expect(dayButton).toBeDefined()
    await userEvent.click(dayButton!)

    expect(onSelect).toHaveBeenCalledOnce()
    expect(onSelect.mock.calls[0][0]).toBeInstanceOf(Date)
  })

  it('shows the formatted date once a value is selected', async () => {
    const { getByRole } = await render(
      <DatePicker selected={new Date(2026, 11, 3)} onSelect={vi.fn()} />
    )

    await expect
      .element(getByRole('button', { name: /2026-12-03/ }))
      .toBeInTheDocument()
  })
})
