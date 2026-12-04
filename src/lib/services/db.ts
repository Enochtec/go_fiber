import Dexie, { type Table } from 'dexie';
import type { Product, Category, Customer, Supplier, Purchase, StockAdjustment } from '$lib/types';

export interface OfflineSale {
	id: string;
	local_id: string;
	cashier_id: string;
	cashier_name?: string | null;
	customer_id: string | null;
	customer_name: string | null;
	subtotal: number;
	discount: number;
	tax: number;
	total: number;
	payment_method: string;
	status: string;
	note: string | null;
	items: OfflineSaleItem[];
	created_at: string;
	receipt_date?: string | null;
	synced: boolean;
	synced_at: string | null;
	server_id: string | null;
}

export interface OfflineSaleItem {
	id: string;
	product_id: string;
	product_name: string | null;
	quantity: number;
	unit_price: number;
	total: number;
}

export interface SyncQueueItem {
	id?: number;
	entity: 'sale' | 'customer' | 'product' | 'supplier' | 'category' | 'purchase' | 'adjustment' | 'shop';
	action: 'create' | 'update' | 'delete';
	entityId: string;
	payload: unknown;
	shop_id?: string | null;
	created_at: string;
	status: 'pending' | 'syncing' | 'failed';
	retry_count: number;
	last_error: string | null;
}

export interface OfflineShopInfo {
	key: 'info';
	value: string;
}

export class MaestroDB extends Dexie {
	products!: Table<Product, string>;
	categories!: Table<Category, string>;
	customers!: Table<Customer, string>;
	suppliers!: Table<Supplier, string>;
	sales!: Table<OfflineSale, string>;
	syncQueue!: Table<SyncQueueItem, number>;
	purchases!: Table<Purchase, string>;
	adjustments!: Table<StockAdjustment, string>;
	meta!: Table<{ key: string; value: string }, string>;

	constructor() {
		super('MaestroPOS');
		this.version(2).stores({
			products: 'id, name, barcode, category_id, is_active, updated_at',
			categories: 'id, name',
			customers: 'id, name, phone, email',
			suppliers: 'id, name, phone',
			sales: 'id, created_at, synced, status',
			purchases: 'id, created_at, status',
			adjustments: 'id, product_id, created_at',
			syncQueue: '++id, entity, action, status, created_at',
			meta: 'key'
		});
		this.version(3).stores({
			syncQueue: '++id, entity, action, status, created_at, shop_id'
		});
		this.version(4).stores({
			syncQueue: '++id, entity, action, status, created_at, shop_id, [shop_id+status]'
		});
	}
}

export const db = new MaestroDB();
