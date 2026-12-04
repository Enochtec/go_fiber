import { api } from './api';
import type { AdminShop, ApiResponse, ShopStatusChange, User, UserStatusChange } from '$lib/types';

export const superAdminService = {
	listShops: () => api.get<ApiResponse<AdminShop[]>>('/super-admin/shops'),
	getAudit: (shopId: string) => api.get<ApiResponse<ShopStatusChange[]>>(`/super-admin/shops/${encodeURIComponent(shopId)}/audit`),
	getUsers: (shopId: string) => api.get<ApiResponse<User[]>>(`/super-admin/shops/${encodeURIComponent(shopId)}/users`),
	getUserAudit: (shopId: string) => api.get<ApiResponse<UserStatusChange[]>>(`/super-admin/shops/${encodeURIComponent(shopId)}/user-audit`),
	suspend: async (shopId: string, reason: string) => {
		const result = await api.post<ApiResponse<AdminShop>>(`/super-admin/shops/${encodeURIComponent(shopId)}/suspend`, { reason });
		api.invalidate('/super-admin/');
		return result;
	},
	restore: async (shopId: string) => {
		const result = await api.post<ApiResponse<AdminShop>>(`/super-admin/shops/${encodeURIComponent(shopId)}/restore`, {});
		api.invalidate('/super-admin/');
		return result;
	},
	suspendUser: async (shopId: string, userId: string, reason: string) => {
		const result = await api.post<ApiResponse<User>>(`/super-admin/shops/${encodeURIComponent(shopId)}/users/${encodeURIComponent(userId)}/suspend`, { reason });
		api.invalidate('/super-admin/');
		return result;
	},
	restoreUser: async (shopId: string, userId: string) => {
		const result = await api.post<ApiResponse<User>>(`/super-admin/shops/${encodeURIComponent(shopId)}/users/${encodeURIComponent(userId)}/restore`, {});
		api.invalidate('/super-admin/');
		return result;
	}
};
