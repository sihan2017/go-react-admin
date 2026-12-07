import { useI18n } from '@/i18n'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { OrgTreeMultiSelect } from '@/components/pickers/org-tree-select'
import { scopes, type Scope } from './types'

export function ScopeSelect({
  scope,
  orgs,
  options = scopes,
  disabled,
  onChange,
}: {
  scope?: Scope
  orgs: string[]
  options?: readonly Scope[]
  disabled?: boolean
  onChange: (scope: Scope, orgs: string[]) => void
}) {
  const { t } = useI18n()
  // Show the saved value even if it came from an older version of the catalog.
  const currentOutsideOptions = scope && !options.includes(scope)
  return (
    <div className='space-y-1'>
      <Select
        value={scope ?? ''}
        onValueChange={(value: Scope) =>
          onChange(value, value === 'CUSTOM_ORGS' ? orgs : [])
        }
        disabled={disabled}
      >
        <SelectTrigger className='w-full' aria-label={t('roles.dataScope')}>
          <SelectValue placeholder={t('access.chooseScope')} />
        </SelectTrigger>
        <SelectContent>
          {currentOutsideOptions && (
            <SelectItem value={scope} disabled>
              {t(`access.scopes.${scope}`)}
            </SelectItem>
          )}
          {options.map((value) => (
            <SelectItem key={value} value={value}>
              {t(`access.scopes.${value}`)}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
      {scope === 'CUSTOM_ORGS' &&
        (disabled ? (
          <p className='text-xs break-words text-muted-foreground'>
            {orgs.join(' · ')}
          </p>
        ) : (
          <OrgTreeMultiSelect
            value={orgs}
            onChange={(ids) => onChange(scope, ids)}
          />
        ))}
    </div>
  )
}
