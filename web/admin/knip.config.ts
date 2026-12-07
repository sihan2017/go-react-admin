import type { KnipConfig } from 'knip'

const config: KnipConfig = {
  ignore: [
    'src/components/ui/**',
    'src/components/layout/app-title.tsx',
    'src/tanstack-table.d.ts',
  ],
  // `input-otp` backs src/components/ui/input-otp.tsx. That file is part of the
  // ignored UI kit, so knip cannot trace the dependency. It is kept on purpose for
  // the upcoming MFA / verification-code screens rather than reinstalled later.
  ignoreDependencies: ['input-otp'],
}

export default config