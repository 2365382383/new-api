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

import type { ComponentProps } from 'react'
import { useTranslation } from 'react-i18next'

import {
  Field,
  FieldDescription,
  FieldError,
  FieldLabel,
} from '@/components/ui/field'
import { Input } from '@/components/ui/input'

type ShopContactEmailFieldProps = Omit<
  ComponentProps<typeof Input>,
  'type' | 'maxLength'
> & {
  id: string
  label: string
  description: string
  invalid?: boolean
}

export function ShopContactEmailField({
  label,
  description,
  invalid,
  ...input
}: ShopContactEmailFieldProps) {
  const { t } = useTranslation()
  const helpId = `${input.id}-help`
  const errorId = `${input.id}-error`
  return (
    <Field>
      <FieldLabel htmlFor={input.id}>{label}</FieldLabel>
      <Input
        {...input}
        type='email'
        maxLength={254}
        className='min-h-10'
        aria-invalid={invalid}
        aria-describedby={invalid ? `${helpId} ${errorId}` : helpId}
      />
      <FieldDescription id={helpId}>{description}</FieldDescription>
      {invalid && (
        <FieldError id={errorId}>{t('Enter a valid email address')}</FieldError>
      )}
    </Field>
  )
}
