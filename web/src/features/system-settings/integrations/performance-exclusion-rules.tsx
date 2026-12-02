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
import { zodResolver } from '@hookform/resolvers/zod'
import { Plus } from 'lucide-react'
import { useEffect, useMemo, useState } from 'react'
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import * as z from 'zod'

import { StaticDataTable } from '@/components/data-table'
import { Dialog } from '@/components/dialog'
import { Button } from '@/components/ui/button'
import {
  Form,
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'
import { Switch } from '@/components/ui/switch'

import { useUpdateOption } from '../hooks/use-update-option'

const optionKey = 'PerfMetricsExclusionRules'
const ruleSchema = z.object({
  status_code: z.number().int().min(400).max(599),
  message: z.string().max(512),
  enabled: z.boolean(),
})
type Rule = z.infer<typeof ruleSchema>

function parseRules(value: string): Rule[] | null {
  try {
    const result = z.array(ruleSchema).max(100).safeParse(JSON.parse(value))
    return result.success ? result.data : null
  } catch {
    return null
  }
}

type RuleDialogProps = {
  rule: Rule | null
  otherRules: Rule[]
  pending: boolean
  onClose: () => void
  onSave: (rule: Rule) => Promise<void>
}

function RuleDialog(props: RuleDialogProps) {
  const { t } = useTranslation()
  const schema = z.object({
    status: z
      .string()
      .regex(/^[45]\d\d$/, t('Enter a status code from 400 to 599')),
    message: z.string().max(512, t('Error detail is too long')),
    enabled: z.boolean(),
  })
  const form = useForm<z.infer<typeof schema>>({
    resolver: zodResolver(schema),
    defaultValues: {
      status: props.rule ? String(props.rule.status_code) : '',
      message: props.rule?.message ?? '',
      enabled: props.rule?.enabled ?? true,
    },
  })
  const status = form.watch('status')
  const message = form.watch('message')
  const covered =
    message.trim() !== '' &&
    props.otherRules.some(
      (rule) =>
        rule.enabled &&
        rule.status_code === Number(status) &&
        rule.message === ''
    )

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open && !props.pending) props.onClose()
      }}
      title={props.rule ? t('Edit exclusion rule') : t('Add exclusion rule')}
      contentClassName='sm:max-w-lg'
      footer={
        <>
          <Button
            type='button'
            variant='outline'
            onClick={props.onClose}
            disabled={props.pending}
          >
            {t('Cancel')}
          </Button>
          <Button
            type='submit'
            form='performance-exclusion-rule-form'
            disabled={props.pending}
          >
            {props.pending ? t('Saving...') : t('Save')}
          </Button>
        </>
      }
    >
      <Form {...form}>
        <form
          id='performance-exclusion-rule-form'
          className='space-y-5'
          onSubmit={form.handleSubmit(async (values) => {
            await props.onSave({
              status_code: Number(values.status),
              message: values.message.trim(),
              enabled: values.enabled,
            })
          })}
        >
          <FormField
            control={form.control}
            name='status'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('HTTP status code')}</FormLabel>
                <FormControl>
                  <Input
                    {...field}
                    inputMode='numeric'
                    placeholder='502'
                    maxLength={3}
                  />
                </FormControl>
                <FormDescription>
                  {t('Matches the status code recorded in request logs.')}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />
          <FormField
            control={form.control}
            name='message'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Error detail contains')}</FormLabel>
                <FormControl>
                  <Input
                    {...field}
                    maxLength={512}
                    placeholder='The request could not be processed'
                  />
                </FormControl>
                <FormDescription>
                  {t(
                    'Leave blank to match all errors with this status code. Matching ignores letter case.'
                  )}
                </FormDescription>
                {covered && (
                  <p className='text-muted-foreground text-sm'>
                    {t(
                      'An enabled rule already excludes every error with this status code.'
                    )}
                  </p>
                )}
                <FormMessage />
              </FormItem>
            )}
          />
          <FormField
            control={form.control}
            name='enabled'
            render={({ field }) => (
              <FormItem className='flex items-center justify-between'>
                <FormLabel>{t('Enable rule')}</FormLabel>
                <FormControl>
                  <Switch
                    checked={field.value}
                    onCheckedChange={field.onChange}
                  />
                </FormControl>
              </FormItem>
            )}
          />
        </form>
      </Form>
    </Dialog>
  )
}

export function PerformanceExclusionRules(props: { value: string }) {
  const { t } = useTranslation()
  const updateOption = useUpdateOption()
  const parsed = useMemo(() => parseRules(props.value), [props.value])
  const [rules, setRules] = useState<Rule[] | null>(parsed)
  const [editing, setEditing] = useState<{
    index: number | null
    rule: Rule | null
  } | null>(null)

  useEffect(() => {
    setRules(parsed)
  }, [parsed])

  const saveRules = async (next: Rule[]) => {
    try {
      await updateOption.mutateAsync({
        key: optionKey,
        value: JSON.stringify(next),
      })
      setRules(next)
      return true
    } catch {
      return false
    }
  }

  return (
    <section className='flex flex-col gap-3 border-t pt-5'>
      <div className='flex flex-wrap items-center justify-between gap-3'>
        <div className='space-y-1'>
          <h3 className='text-base font-semibold'>
            {t('Success rate exclusion rules')}
          </h3>
          <p className='text-muted-foreground text-sm'>
            {t(
              'Matching HTTP relay errors are excluded from performance metrics. Built-in exclusions still apply. Changes apply to new requests.'
            )}
          </p>
        </div>
        <Button
          type='button'
          variant='outline'
          disabled={!rules || rules.length >= 100 || updateOption.isPending}
          onClick={() => setEditing({ index: null, rule: null })}
        >
          <Plus data-icon='inline-start' />
          {t('Add rule')}
        </Button>
      </div>
      {rules === null ? (
        <p role='alert' className='text-destructive text-sm'>
          {t('Unable to read exclusion rules')}
        </p>
      ) : (
        <StaticDataTable
          data={rules}
          className='overflow-x-auto'
          containerProps={{
            role: 'region',
            'aria-label': t('Success rate exclusion rules'),
            tabIndex: 0,
          }}
          tableProps={{ withContainer: false }}
          tableClassName='min-w-[560px]'
          emptyContent={t('No exclusion rules')}
          columns={[
            {
              id: 'enabled',
              header: t('Enabled'),
              cell: (rule, index) => (
                <Switch
                  checked={rule.enabled}
                  disabled={updateOption.isPending}
                  aria-label={`${t('Enable rule')} ${index + 1}`}
                  onCheckedChange={(enabled) => {
                    const next = rules.map((item, i) =>
                      i === index ? { ...item, enabled } : item
                    )
                    void saveRules(next)
                  }}
                />
              ),
            },
            {
              id: 'status',
              header: t('HTTP status code'),
              cell: (rule) => rule.status_code,
            },
            {
              id: 'message',
              header: t('Error detail contains'),
              cell: (rule) => rule.message || t('All errors'),
            },
            {
              id: 'actions',
              header: t('Actions'),
              cell: (rule, index) => (
                <div className='flex gap-2'>
                  <Button
                    type='button'
                    variant='ghost'
                    size='sm'
                    disabled={updateOption.isPending}
                    onClick={() => setEditing({ index, rule })}
                    aria-label={`${t('Edit')} ${index + 1}`}
                  >
                    {t('Edit')}
                  </Button>
                  <Button
                    type='button'
                    variant='ghost'
                    size='sm'
                    disabled={updateOption.isPending}
                    onClick={() => {
                      void saveRules(rules.filter((_, i) => i !== index))
                    }}
                    aria-label={`${t('Delete')} ${index + 1}`}
                  >
                    {t('Delete')}
                  </Button>
                </div>
              ),
            },
          ]}
        />
      )}
      {editing && rules && (
        <RuleDialog
          rule={editing.rule}
          otherRules={rules.filter((_, index) => index !== editing.index)}
          pending={updateOption.isPending}
          onClose={() => setEditing(null)}
          onSave={async (rule) => {
            const next = [...rules]
            if (editing.index === null) next.push(rule)
            else next[editing.index] = rule
            if (await saveRules(next)) setEditing(null)
          }}
        />
      )}
    </section>
  )
}
