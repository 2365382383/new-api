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
import {
  ArrowLeft,
  ArrowRight,
  CircleHelp,
  ExternalLink,
  RotateCcw,
} from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { CopyButton } from '@/components/copy-button'
import { Dialog } from '@/components/dialog'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'

import { ShopSessionGuideDemo } from './session-guide-demo'

export function ShopSessionGuide() {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)
  const [step, setStep] = useState<0 | 1>(0)
  const [replay, setReplay] = useState(0)
  const address =
    step === 0 ? 'https://chatgpt.com' : 'https://chatgpt.com/api/auth/session'

  const handleOpenChange = (next: boolean) => {
    setOpen(next)
    if (!next) {
      setStep(0)
      setReplay(0)
    }
  }

  return (
    <Dialog
      open={open}
      onOpenChange={handleOpenChange}
      title={t('How to get ChatGPT Session')}
      titleClassName='text-lg font-semibold'
      contentClassName='sm:max-w-2xl'
      headerClassName='pr-8'
      trigger={
        <Button
          type='button'
          variant='ghost'
          size='xs'
          className='text-primary'
        >
          <CircleHelp aria-hidden /> {t('How to get Session')}
        </Button>
      }
    >
      <div className='space-y-4'>
        <div className='flex flex-wrap items-center justify-between gap-3'>
          <nav
            aria-label={t('Tutorial steps')}
            className='flex items-center gap-2'
          >
            <Button
              type='button'
              size='sm'
              variant={step === 0 ? 'default' : 'secondary'}
              aria-current={step === 0 ? 'step' : undefined}
              onClick={() => setStep(0)}
            >
              1 &nbsp; {t('Sign in')}
            </Button>
            <span className='bg-border h-px w-4' aria-hidden />
            <Button
              type='button'
              size='sm'
              variant={step === 1 ? 'default' : 'secondary'}
              aria-current={step === 1 ? 'step' : undefined}
              onClick={() => setStep(1)}
            >
              2 &nbsp; {t('Copy JSON')}
            </Button>
          </nav>
          <Badge variant='secondary'>{t('Demonstration')}</Badge>
        </div>
        <p className='text-muted-foreground text-sm leading-relaxed'>
          {step === 0
            ? t(
                'Open ChatGPT in your browser and sign in to the account you want to recharge.'
              )
            : t(
                'In the same browser, open the Session address in a new tab. Select and copy the entire JSON, then return here and paste it.'
              )}
        </p>
        {step === 1 && (
          <p className='text-muted-foreground text-xs leading-relaxed sm:hidden'>
            {t(
              'On a phone, press and hold the page, then choose Select all and Copy.'
            )}
          </p>
        )}
        <div className='bg-muted/40 flex min-w-0 items-center gap-2 rounded-lg border p-2'>
          <code
            className='min-w-0 flex-1 truncate pl-1 text-xs'
            title={address}
          >
            {address}
          </code>
          <CopyButton
            value={address}
            aria-label={t('Copy address')}
            variant='outline'
            size='sm'
          >
            {t('Copy')}
          </CopyButton>
          <Button
            role='link'
            variant='outline'
            size='sm'
            nativeButton={false}
            render={
              <a href={address} target='_blank' rel='noopener noreferrer' />
            }
          >
            {t('Open')} <ExternalLink aria-hidden />
          </Button>
        </div>
        {open && <ShopSessionGuideDemo key={`${step}-${replay}`} step={step} />}
        <div className='flex flex-wrap items-center justify-between gap-2'>
          <div className='flex items-center gap-2'>
            <Button
              type='button'
              variant='outline'
              size='sm'
              disabled={step === 0}
              onClick={() => setStep(0)}
            >
              <ArrowLeft aria-hidden /> {t('Previous')}
            </Button>
            <Button
              type='button'
              variant='outline'
              size='sm'
              onClick={() => setReplay((value) => value + 1)}
            >
              <RotateCcw aria-hidden /> {t('Replay')}
            </Button>
          </div>
          {step === 0 ? (
            <Button type='button' size='sm' onClick={() => setStep(1)}>
              {t('Next')} <ArrowRight aria-hidden />
            </Button>
          ) : (
            <Button
              type='button'
              size='sm'
              onClick={() => handleOpenChange(false)}
            >
              {t('Done')}
            </Button>
          )}
        </div>
      </div>
    </Dialog>
  )
}
