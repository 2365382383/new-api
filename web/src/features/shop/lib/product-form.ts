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

import { z } from 'zod'

import { shopDeliveryMethods, shopProductTypes } from '../constants'

export const shopProductFormSchema = z
  .object({
    product_type: z.enum(
      Object.keys(shopProductTypes) as (keyof typeof shopProductTypes)[]
    ),
    delivery_method: z.enum(
      Object.keys(shopDeliveryMethods) as (keyof typeof shopDeliveryMethods)[]
    ),
    name: z.string().trim().min(1).max(100),
    description: z.string().trim().max(2_000),
    listed: z.boolean(),
    variants: z
      .array(
        z.object({
          savedId: z.number().int().nonnegative(),
          label: z.string().trim().max(80),
          price: z
            .string()
            .trim()
            .regex(/^\d{1,7}(\.\d{1,2})?$/)
            .refine((price) => Number(price) > 0 && Number(price) <= 1_000_000),
          stock: z
            .string()
            .trim()
            .regex(/^\d{0,6}$/)
            .refine((stock) => Number(stock) <= 100_000),
          enabled: z.boolean(),
        })
      )
      .min(1),
  })
  .superRefine((value, context) => {
    const policy = shopProductTypes[value.product_type]
    if (value.variants.length > policy.maxVariants) {
      context.addIssue({ code: 'custom', path: ['variants'] })
    }
    if (!policy.requiresRegion) return
    value.variants.forEach((variant, index) => {
      if (!variant.label) {
        context.addIssue({
          code: 'custom',
          path: ['variants', index, 'label'],
          message: 'Enter a region',
        })
      }
    })
  })

export type ShopProductFields = z.infer<typeof shopProductFormSchema>

export const newShopVariant = {
  savedId: 0,
  label: '',
  price: '',
  stock: '',
  enabled: true,
}
