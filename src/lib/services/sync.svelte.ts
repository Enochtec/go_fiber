import { db, type SyncQueueItem } from './db';
import { connectionStatus, type ConnectionStatus } from './connection';
import { api } from './api';
import { authStore } from '$lib/stores/auth.svelte';
import type { Category, Product } from '$lib/types';

export const syncState = $state<{
	pending: number;
	syncing: boolean;
	lastSync: string | null;
	lastError: string | null;
	progress: { current: number; total: number };
}>({
	pending: 0,
	syncing: false,
	lastSync: null,
	lastError: null,
	progress: { current: 0, total: 0 }
});

const RETRY_DELAYS = [1000, 3000, 10_000, 30_000];
const MAX_RETRIES = RETRY_DELAYS.length;
const SYNC_INTERVAL = 5000;

let syncTimer: ReturnType<typeof setInterval> | null = null;
let isSyncing = false;

function normalizeShopId(value: unknown): string | null {
	if (typeof value === 'string') return value || null;
	if (value && typeof value === 'object' && 'Valid' in value && 'String' in value) {
		const nullableString = value as { Valid: unknown; String: unknown };
		return nullableString.Valid === true && typeof nullableString.String === 'string'
			? nullableString.String || null
			: null;
	}
	return null;
}

function currentShopId(): string | null {
	return normalizeShopId(authStore.user?.shop_id);
}

function endpointFor(entity: string, action: string, entityId: string): string {
	switch (entity) {
		case 'sale':
			return action === 'create' ? '/sales' : `/sales/${entityId}`;
		case 'customer':
			return action === 'create' ? '/customers' : `/customers/${entityId}`;
		case 'product':
			return action === 'create' ? '/products' : `/products/${entityId}`;
		case 'supplier':
			return action === 'create' ? '/suppliers' : `/suppliers/${entityId}`;
		case 'category':
			return action === 'create' ? '/categories' : `/categories/${entityId}`;
		case 'purchase':
			return action === 'create' ? '/purchases' : `/purchases/${entityId}`;
		case 'adjustment':
			return action === 'create' ? '/inventory/adjust' : `/inventory/adjustments/${entityId}`;
		case 'shop':
			return '/shop/name';
		default:
			return '';
	}
}

function apiMethod(action: string) {
	if (action === 'create') return 'post';
	if (action === 'update') return 'put';
	return 'delete';
}

async function processItem(item: SyncQueueItem): Promise<boolean> {
	const endpoint = endpointFor(item.entity, item.action, item.entityId);
	if (!endpoint) return true;
	const itemShopId = item.shop_id;
	if (!itemShopId || itemShopId !== currentShopId()) return false;

	try {
		await db.syncQueue.update(item.id!, { status: 'syncing' });

		const method = apiMethod(item.action);
		let response: unknown;
		if (method === 'delete') {
			await api.delete(endpoint);
			if (item.entity === 'product') await db.products.delete(item.entityId);
			if (item.entity === 'category') await db.categories.delete(item.entityId);
		} else {
			response = await (api as any)[method](endpoint, item.payload);
		}

		if ((item.entity === 'product' || item.entity === 'category') && item.action === 'create') {
			const created = response && typeof response === 'object' && 'data' in response
				? (response as { data?: unknown }).data
				: null;
			if (
				created &&
				typeof created === 'object' &&
				'id' in created &&
				typeof created.id === 'string' &&
				created.id.length > 0 &&
				'name' in created &&
				typeof created.name === 'string'
			) {
				if (item.entity === 'product') {
					const product = created as Product;
					await db.transaction('rw', db.products, db.syncQueue, async () => {
						await db.products.delete(item.entityId);
						await db.products.put(product);

						const queuedItems = await db.syncQueue.where('shop_id').equals(itemShopId).toArray();
						for (const queuedItem of queuedItems) {
							if (queuedItem.entity === 'product' && queuedItem.entityId === item.entityId) {
								await db.syncQueue.update(queuedItem.id!, { entityId: product.id });
							}
						}
					});
				} else {
					const category = created as Category;
					await db.transaction('rw', db.categories, db.products, db.syncQueue, async () => {
						await db.categories.delete(item.entityId);
						await db.categories.put(category);

						const products = await db.products.where('category_id').equals(item.entityId).toArray();
						for (const product of products) {
							if (normalizeShopId(product.shop_id) === itemShopId) {
								await db.products.update(product.id, {
									category_id: category.id,
									category_name: category.name
								});
							}
						}

						const queuedItems = await db.syncQueue.where('shop_id').equals(itemShopId).toArray();
						for (const queuedItem of queuedItems) {
							if (queuedItem.entity === 'category' && queuedItem.entityId === item.entityId) {
								await db.syncQueue.update(queuedItem.id!, { entityId: category.id });
								continue;
							}
							if (
								queuedItem.entity !== 'product' ||
								!queuedItem.payload ||
								typeof queuedItem.payload !== 'object' ||
								!('category_id' in queuedItem.payload) ||
								(queuedItem.payload as { category_id?: unknown }).category_id !== item.entityId
							) {
								continue;
							}
							await db.syncQueue.update(queuedItem.id!, {
								payload: { ...queuedItem.payload, category_id: category.id }
							});
						}
					});
				}
				api.invalidate(item.entity === 'product' ? '/products' : '/categories');
			} else {
				throw new Error(`Sync response did not include a valid ${item.entity}`);
			}
		}

		await db.syncQueue.delete(item.id!);

		if (item.entity === 'sale' && item.payload && typeof item.payload === 'object' && 'local_id' in (item.payload as any)) {
			const localId = (item.payload as any).local_id;
			const offlineSale = await db.sales.get(localId);
			if (offlineSale) {
				await db.sales.update(localId, { synced: true, synced_at: new Date().toISOString() });
			}
		}

		return true;
	} catch (err: any) {
		const newRetryCount = (item.retry_count || 0) + 1;
		const status = newRetryCount >= MAX_RETRIES ? 'failed' : 'pending';
		await db.syncQueue.update(item.id!, {
			status,
			retry_count: newRetryCount,
			last_error: err?.message || String(err)
		});
		syncState.lastError = err?.message || String(err);
		return false;
	}
}

export async function processSyncQueue() {
	if (isSyncing) return;
	if (!navigator.onLine || !authStore.isAuthenticated) return;
	const shopId = currentShopId();
	if (!shopId) return;
	isSyncing = true;
	syncState.syncing = true;

	try {
		const pending = await db.syncQueue
			.where('[shop_id+status]')
			.anyOf([shopId, 'pending'], [shopId, 'failed'])
			.toArray();

		if (pending.length === 0) {
			syncState.syncing = false;
			syncState.pending = 0;
			return;
		}

		syncState.progress = { current: 0, total: pending.length };
		connectionStatus.set('syncing' as any);

		const sorted = pending.sort(
			(a, b) =>
				new Date(a.created_at).getTime() - new Date(b.created_at).getTime() ||
				(a.id ?? 0) - (b.id ?? 0)
		);

		for (let i = 0; i < sorted.length; i++) {
			await processItem(sorted[i]);
			syncState.progress.current = i + 1;
		}

		const remaining = await db.syncQueue
			.where('[shop_id+status]')
			.anyOf([shopId, 'pending'], [shopId, 'failed'])
			.count();
		syncState.pending = remaining;

		if (remaining === 0) {
			syncState.lastSync = new Date().toISOString();
			syncState.lastError = null;
		}

		const currentStatus: ConnectionStatus = navigator.onLine ? 'online' : 'offline';
		connectionStatus.set(currentStatus);
	} finally {
		isSyncing = false;
		syncState.syncing = false;
	}
}

export function startSyncEngine() {
	if (!syncTimer) {
		syncTimer = setInterval(processSyncQueue, SYNC_INTERVAL);
		processSyncQueue();
	}
}

export function stopSyncEngine() {
	if (syncTimer) {
		clearInterval(syncTimer);
		syncTimer = null;
	}
}

export async function enqueueSync(
	entity: SyncQueueItem['entity'],
	action: SyncQueueItem['action'],
	entityId: string,
	payload: unknown
) {
	await db.syncQueue.add({
		entity,
		action,
		entityId,
		payload,
		shop_id: currentShopId(),
		created_at: new Date().toISOString(),
		status: 'pending',
		retry_count: 0,
		last_error: null
	});
	syncState.pending++;

	if (navigator.onLine) {
		processSyncQueue();
	}
}

export async function getPendingCount(): Promise<number> {
	const shopId = currentShopId();
	if (!shopId) return 0;
	return db.syncQueue
		.where('[shop_id+status]')
		.anyOf([shopId, 'pending'], [shopId, 'failed'])
		.count();
}
