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

import { api } from '@/lib/http-client'
import { requireServerSuccess } from '@/lib/server-error-message'

import type {
  ShopAdminAction,
  ShopAdminOrder,
  ShopCatalog,
  ShopCheckout,
  ShopOrder,
  ShopOrderAccess,
  ShopPage,
  ShopProduct,
  ShopProductInput,
  ShopProductType,
} from './types'

type ShopResponse<T> = { success: boolean; message: string; data: T }

const publicRequest = { skipSessionAuthorization: true, skipAuthRefresh: true }

export async function getShopCatalog(page: number): Promise<ShopCatalog> {
  const response = await api.get<ShopResponse<ShopCatalog>>(
    '/api/shop/catalog',
    {
      ...publicRequest,
      params: { p: page, page_size: 60 },
    }
  )
  return requireServerSuccess(response.data).data
}

export async function createShopOrder(
  input: ShopCheckout,
  guest: boolean
): Promise<ShopOrder> {
  const response = await api.post<ShopResponse<ShopOrder>>(
    '/api/shop/orders',
    input,
    guest ? publicRequest : undefined
  )
  return requireServerSuccess(response.data).data
}

export async function getShopPayment(
  input: ShopOrderAccess
): Promise<{ url: string; form: Record<string, string> }> {
  const response = await api.post<
    ShopResponse<{ url: string; form: Record<string, string> }>
  >('/api/shop/payment', input, input.contact_email ? publicRequest : undefined)
  return requireServerSuccess(response.data).data
}

export async function lookupShopGuestOrder(
  input: ShopOrderAccess
): Promise<ShopOrder> {
  const response = await api.post<ShopResponse<ShopOrder>>(
    '/api/shop/lookup',
    input,
    publicRequest
  )
  return requireServerSuccess(response.data).data
}

export async function getShopAccountOrder(number: string): Promise<ShopOrder> {
  const response = await api.get<ShopResponse<ShopOrder>>(
    `/api/shop/orders/${encodeURIComponent(number)}`,
    { skipAuthRefresh: true }
  )
  return requireServerSuccess(response.data).data
}

export async function listShopAccountOrders(
  page: number
): Promise<ShopPage<ShopOrder>> {
  const response = await api.get<ShopResponse<ShopPage<ShopOrder>>>(
    '/api/shop/orders',
    {
      params: { p: page, page_size: 12 },
    }
  )
  return requireServerSuccess(response.data).data
}

export async function listShopAdminProducts(
  page: number,
  productType: ShopProductType | ''
): Promise<ShopPage<ShopProduct>> {
  const response = await api.get<ShopResponse<ShopPage<ShopProduct>>>(
    '/api/shop/admin/products',
    {
      params: {
        p: page,
        page_size: 15,
        product_type: productType || undefined,
      },
    }
  )
  return requireServerSuccess(response.data).data
}

export async function setShopAdminProductListing(
  id: number,
  listed: boolean
): Promise<void> {
  const response = await api.patch<ShopResponse<null>>(
    `/api/shop/admin/products/${id}`,
    { listed }
  )
  requireServerSuccess(response.data)
}

export async function saveShopAdminProduct(
  id: number | undefined,
  input: ShopProductInput
): Promise<ShopProduct> {
  const response = id
    ? await api.put<ShopResponse<ShopProduct>>(
        `/api/shop/admin/products/${id}`,
        input
      )
    : await api.post<ShopResponse<ShopProduct>>(
        '/api/shop/admin/products',
        input
      )
  return requireServerSuccess(response.data).data
}

export async function getShopAdminOrder(
  number: string
): Promise<ShopAdminOrder> {
  const response = await api.get<ShopResponse<ShopAdminOrder>>(
    `/api/shop/admin/orders/${encodeURIComponent(number)}`
  )
  return requireServerSuccess(response.data).data
}

export async function listShopAdminOrders(
  page: number,
  status: string,
  orderNo: string
): Promise<ShopPage<ShopAdminOrder>> {
  const response = await api.get<ShopResponse<ShopPage<ShopAdminOrder>>>(
    '/api/shop/admin/orders',
    {
      params: {
        p: page,
        page_size: 20,
        status,
        order_no: orderNo || undefined,
      },
    }
  )
  return requireServerSuccess(response.data).data
}

export async function handleShopAdminOrder(
  number: string,
  action: ShopAdminAction,
  note: string
): Promise<void> {
  const response = await api.post<ShopResponse<null>>(
    `/api/shop/admin/orders/${encodeURIComponent(number)}`,
    { action, note }
  )
  requireServerSuccess(response.data)
}
