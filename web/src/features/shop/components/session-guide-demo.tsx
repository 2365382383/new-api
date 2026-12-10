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
import { Check, LockKeyhole, Plus, Sparkles } from 'lucide-react'
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/badge'
import { Kbd } from '@/components/ui/kbd'
import { useMediaQuery } from '@/hooks/use-media-query'
import { cn } from '@/lib/utils'

export function ShopSessionGuideDemo(props: { step: 0 | 1 }) {
  const { t } = useTranslation()
  const reduced = useMediaQuery('(prefers-reduced-motion: reduce)')
  const [frame, setFrame] = useState(0)

  useEffect(() => {
    if (reduced) return
    const timers = [700, 1700, 2900].map((delay, index) =>
      window.setTimeout(() => setFrame(index + 1), delay)
    )
    return () => timers.forEach(window.clearTimeout)
  }, [reduced])

  const current = reduced ? 3 : frame
  const showJSON = props.step === 1 && current >= 2
  const signedIn = props.step === 0 && current >= 2

  return (
    <div className='overflow-hidden rounded-xl border shadow-sm' aria-hidden>
      <div className='bg-muted/80 flex h-10 items-center gap-3 border-b px-3'>
        <div className='flex shrink-0 gap-1.5'>
          <span className='size-2.5 rounded-full bg-red-400' />
          <span className='size-2.5 rounded-full bg-amber-400' />
          <span className='size-2.5 rounded-full bg-emerald-500' />
        </div>
        <div className='bg-background flex h-8 min-w-0 items-center gap-1.5 self-end rounded-t-md px-3 text-xs'>
          <Sparkles className='size-3' /> ChatGPT
        </div>
        {props.step === 1 && (
          <div className='bg-background/70 flex h-8 min-w-0 items-center gap-1 self-end rounded-t-md px-3 text-xs'>
            <span>{'{}'}</span>
            <span className='truncate'>Session</span>
          </div>
        )}
        <Plus className='text-muted-foreground size-4 shrink-0' />
      </div>
      <div className='bg-background flex h-10 items-center gap-3 border-b px-3'>
        <span className='text-muted-foreground text-xs'>
          ← &nbsp; → &nbsp; ↻
        </span>
        <div className='bg-muted flex min-w-0 flex-1 items-center gap-2 rounded-full px-3 py-1.5 text-xs'>
          <LockKeyhole className='text-muted-foreground size-3 shrink-0' />
          <span className='truncate font-mono'>
            {props.step === 1 && current >= 1
              ? 'chatgpt.com/api/auth/session'
              : 'chatgpt.com'}
          </span>
        </div>
      </div>
      <div className='bg-background relative flex h-48 flex-col overflow-hidden p-4 sm:h-56 sm:p-5'>
        {props.step === 1 && !showJSON && (
          <div className='flex flex-1 flex-col items-center justify-center gap-4'>
            <p className='text-muted-foreground text-center text-sm'>
              {t('Open Session in a new tab')}
            </p>
            <div className='flex gap-2'>
              <span className='bg-muted size-3 rounded-full' />
              <span className='bg-muted size-3 rounded-full' />
              <span className='bg-muted size-3 rounded-full' />
            </div>
          </div>
        )}
        {showJSON && (
          <>
            <span className='text-muted-foreground mb-3 text-xs'>
              application/json
            </span>
            <pre
              className={cn(
                'overflow-hidden rounded-md p-2 font-mono text-xs leading-relaxed transition-colors duration-500 motion-reduce:transition-none',
                current >= 3 && 'bg-primary/15 text-primary'
              )}
            >{`{\n  "user": { "email": "you@example.com" },\n  "accessToken": "...",\n  ...\n}`}</pre>
            <div className='mt-auto flex flex-wrap items-center justify-end gap-1 text-xs'>
              <Kbd>Ctrl / ⌘</Kbd> + <Kbd>A</Kbd>
              <span className='text-muted-foreground mx-1'>→</span>
              <Kbd>Ctrl / ⌘</Kbd> + <Kbd>C</Kbd>
            </div>
          </>
        )}
        {props.step === 0 && (
          <>
            <div className='flex items-center justify-between text-sm font-semibold'>
              <span>ChatGPT</span>
              {signedIn && (
                <span className='bg-primary text-primary-foreground grid size-7 place-items-center rounded-full text-xs'>
                  U
                </span>
              )}
            </div>
            <div className='flex flex-1 flex-col items-center justify-center gap-3'>
              {signedIn ? (
                <Badge
                  variant='secondary'
                  className='text-green-700 dark:text-green-300'
                >
                  <Check /> {t('Signed in (example)')}
                </Badge>
              ) : (
                <>
                  <p className='text-muted-foreground text-sm'>ChatGPT</p>
                  <span
                    className={cn(
                      'bg-primary text-primary-foreground rounded-lg px-4 py-2 text-xs transition-shadow duration-500 motion-reduce:transition-none',
                      current === 1 &&
                        props.step === 0 &&
                        'ring-primary/30 ring-4'
                    )}
                  >
                    {t('Sign in')}
                  </span>
                </>
              )}
            </div>
            <div className='bg-muted mx-auto h-9 w-full max-w-md rounded-full' />
          </>
        )}
      </div>
    </div>
  )
}
