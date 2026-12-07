import { describe, expect, it } from 'vitest'
import { render } from 'vitest-browser-react'
import { OrgDepthChart } from './org-depth-chart'
import { UserSourceChart } from './user-source-chart'

/**
 * These charts render real SVG via recharts instead of CSS bars, so the tests
 * assert on the rendered labels rather than on the wrapper having data.
 */
describe('dashboard charts', () => {
  it('renders a labelled bar for every org depth bucket', async () => {
    const { getByText } = await render(
      <div style={{ width: 480 }}>
        <OrgDepthChart
          data={[
            { key: '1', count: 12 },
            { key: '2', count: 5 },
          ]}
        />
      </div>
    )

    // recharts renders a hidden measurement <span> per label, so match the first hit.
    await expect.element(getByText('L1').first()).toBeInTheDocument()
    await expect.element(getByText('L2').first()).toBeInTheDocument()
    await expect.element(getByText('12').first()).toBeInTheDocument()
    await expect.element(getByText('5').first()).toBeInTheDocument()
  })

  it('shows the total and per-source percentages', async () => {
    const { getByText, getByLabelText } = await render(
      <div style={{ width: 480 }}>
        <UserSourceChart
          data={[
            { key: 'local', count: 30 },
            { key: 'ldap', count: 10 },
          ]}
        />
      </div>
    )

    await expect.element(getByText('40')).toBeInTheDocument()
    await expect.element(getByText('75%')).toBeInTheDocument()
    await expect.element(getByText('25%')).toBeInTheDocument()
    await expect
      .element(getByLabelText('user source distribution'))
      .toBeInTheDocument()
  })
})
