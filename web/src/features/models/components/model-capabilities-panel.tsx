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
import { useState } from 'react'
import type { UseFormReturn } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import type { z } from 'zod'

import {
  SideDrawerSection,
  sideDrawerFooterClassName,
  sideDrawerFormClassName,
} from '@/components/drawer-layout'
import { JsonCodeEditor } from '@/components/json-code-editor'
import { Alert, AlertDescription } from '@/components/ui/alert'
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
import { SheetFooter } from '@/components/ui/sheet'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'

import {
  IMAGE_CAPABILITY_TEMPLATE,
  VIDEO_CAPABILITY_TEMPLATE,
  type CapabilityModule,
} from '../lib/model-capabilities'
import type { modelFormSchema, ModelFormValues } from '../lib/model-form'

export type ModelCapabilitiesForm = UseFormReturn<
  z.input<typeof modelFormSchema>,
  unknown,
  ModelFormValues
>

export function ModelCapabilitiesPanel(props: {
  form: ModelCapabilitiesForm
  isSaving: boolean
  onSave: (values: ModelFormValues) => void
  onClose: () => void
}) {
  const { t } = useTranslation()
  const [module, setModule] = useState<CapabilityModule>('image')
  const fieldName = `${module}_capability` as const
  const capabilities = props.form.watch(fieldName)

  return (
    <Form {...props.form}>
      <form
        id='model-capabilities-form'
        className={sideDrawerFormClassName()}
        onSubmit={props.form.handleSubmit(props.onSave, (errors) => {
          if (errors.image_capability) setModule('image')
          else if (errors.video_capability) setModule('video')
        })}
      >
        <SideDrawerSection>
          <div className='flex flex-wrap items-center justify-between gap-2'>
            <Tabs
              value={module}
              onValueChange={(value) => setModule(value as CapabilityModule)}
            >
              <TabsList>
                <TabsTrigger value='image'>{t('Image generation')}</TabsTrigger>
                <TabsTrigger value='video'>{t('Video generation')}</TabsTrigger>
              </TabsList>
            </Tabs>
            <div className='flex flex-wrap gap-2'>
              <Button
                type='button'
                variant='outline'
                size='sm'
                onClick={() =>
                  props.form.setValue(
                    fieldName,
                    module === 'image'
                      ? IMAGE_CAPABILITY_TEMPLATE
                      : VIDEO_CAPABILITY_TEMPLATE,
                    { shouldDirty: true, shouldValidate: true }
                  )
                }
              >
                {module === 'image'
                  ? t('Load image template')
                  : t('Load video template')}
              </Button>
              <Button
                type='button'
                variant='ghost'
                size='sm'
                disabled={!capabilities}
                onClick={() =>
                  props.form.setValue(fieldName, '', {
                    shouldDirty: true,
                    shouldValidate: true,
                  })
                }
              >
                {module === 'image'
                  ? t('Use protocol defaults')
                  : t('Use the unified video request')}
              </Button>
            </div>
          </div>
          <Alert>
            <AlertDescription>
              {module === 'image'
                ? t(
                    'Leave empty to use the current channel protocol defaults. Custom image capabilities control Playground, infinite canvas, and model API examples; they do not restrict external client requests.'
                  )
                : t(
                    'Configure the options this video model accepts. Leave empty to let the selected adapter validate the unified video request.'
                  )}
            </AlertDescription>
          </Alert>
          <FormField
            control={props.form.control}
            key={fieldName}
            name={fieldName}
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Model capability configuration')}</FormLabel>
                <FormControl>
                  <JsonCodeEditor
                    value={field.value || ''}
                    onChange={field.onChange}
                    onBlur={field.onBlur}
                    textareaRef={field.ref}
                    heightClassName='h-96 min-h-96 max-h-96'
                    ariaLabel={t('Model capability configuration')}
                  />
                </FormControl>
                <FormDescription>
                  {module === 'image'
                    ? t(
                        'Configure the image module as JSON. Every default must be included in its option list.'
                      )
                    : t(
                        'Configure video operations, input roles, parameter values and combination rules as JSON.'
                      )}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />
        </SideDrawerSection>
      </form>
      <SheetFooter className={sideDrawerFooterClassName('flex-wrap')}>
        {props.form.formState.errors.root?.server?.message && (
          <Alert variant='destructive' className='col-span-2 basis-full'>
            <AlertDescription className='break-words'>
              {props.form.formState.errors.root.server.message}
            </AlertDescription>
          </Alert>
        )}
        <Button
          variant='outline'
          onClick={props.onClose}
          disabled={props.isSaving}
        >
          {t('Close')}
        </Button>
        <Button
          form='model-capabilities-form'
          type='submit'
          disabled={props.isSaving}
        >
          {props.isSaving ? t('Saving...') : t('Save capabilities')}
        </Button>
      </SheetFooter>
    </Form>
  )
}
