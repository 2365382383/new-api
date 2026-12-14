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

import { useTranslation } from 'react-i18next'

import { CopyButton } from '@/components/copy-button'
import { Badge } from '@/components/ui/badge'

const telegramUsername = 'QLHazyCoder'
const contactEmail = '2825305047@qq.com'

export function ShopContactInfo() {
  const { t } = useTranslation()
  const contacts = [
    { label: t('QQ / WeChat'), value: '2825305047' },
    {
      label: t('Telegram'),
      value: `@${telegramUsername}`,
      link: {
        href: `https://t.me/${telegramUsername}`,
        target: '_blank',
        rel: 'noopener noreferrer',
      },
    },
    {
      label: t('Email'),
      value: contactEmail,
      link: { href: `mailto:${contactEmail}` },
    },
  ]

  return (
    <div className='text-muted-foreground flex min-w-0 flex-wrap items-center gap-2 text-xs sm:text-sm'>
      <span className='text-foreground/80 shrink-0 font-medium'>
        {t('Contact details:')}
      </span>
      {contacts.map(({ label, value, link }) => (
        <Badge
          key={value}
          variant='outline'
          className='h-auto min-h-8 max-w-full min-w-0 shrink gap-1.5 overflow-visible rounded-lg py-px ps-2.5 pe-0.5 wrap-anywhere whitespace-normal sm:text-sm'
        >
          <span className='min-w-0'>
            {label}:{' '}
            {link ? (
              <a
                className='hover:text-primary underline underline-offset-4'
                {...link}
              >
                {value}
              </a>
            ) : (
              value
            )}
          </span>
          <CopyButton
            value={value}
            className='size-7 rounded-md'
            iconClassName='size-3.5'
            aria-label={t('Copy {{field}}', { field: label })}
          />
        </Badge>
      ))}
    </div>
  )
}
