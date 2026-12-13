/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/

import { CircleAlert } from 'lucide-react'
import { useId, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Field, FieldLabel } from '@/components/ui/field'

export function ShopPurchaseNotice(props: {
  onConfirm: (remember: boolean) => void
}) {
  const { t } = useTranslation()
  const rememberId = useId()
  const [remember, setRemember] = useState(false)

  return (
    <div className='space-y-3'>
      <Alert
        role='note'
        className='border-destructive/30 bg-destructive/5 p-3 sm:p-4'
      >
        <CircleAlert aria-hidden className='text-destructive' />
        <AlertDescription className='min-w-0 space-y-2 leading-relaxed text-pretty'>
          <ul className='list-disc space-y-1 ps-4'>
            <li>
              {t(
                'If your subscription is interrupted, compensation is calculated by day. Account bans are not covered.'
              )}
            </li>
            <li>
              {t(
                'Bulk account registration, unusual IP activity, usage beyond limits, and high concurrency can trigger account restrictions.'
              )}
            </li>
            <li>
              {t(
                'Before purchasing, make sure you can access and sign in to the official ChatGPT site.'
              )}
            </li>
          </ul>
          <p>
            {t(
              'Click Console at the top right to use our API gateway directly. You can use it without a personal ChatGPT account, so this usage does not put your personal account at risk of a ban.'
            )}{' '}
            <a
              href='https://coderapi.vip/docs'
              target='_blank'
              rel='noopener noreferrer'
            >
              {t('View the API relay tutorial')}
            </a>
          </p>
        </AlertDescription>
      </Alert>
      <div className='flex flex-wrap items-center justify-end gap-3'>
        <Field orientation='horizontal' className='min-h-10 w-fit'>
          <Checkbox
            id={rememberId}
            checked={remember}
            onCheckedChange={setRemember}
          />
          <FieldLabel
            htmlFor={rememberId}
            className='cursor-pointer font-normal'
          >
            {t("Don't show again")}
          </FieldLabel>
        </Field>
        <Button
          type='button'
          className='min-h-10'
          onClick={() => props.onConfirm(remember)}
        >
          {t('Confirm and continue')}
        </Button>
      </div>
    </div>
  )
}
