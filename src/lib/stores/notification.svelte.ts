export type NotifType = 'success' | 'error' | 'info';

interface Notification {
	id: number;
	type: NotifType;
	message: string;
}

export function toUserMessage(error: unknown, fallback = 'We could not complete that request. Please try again.') {
	const message = error instanceof Error ? error.message : typeof error === 'string' ? error : '';
	const normalized = message.trim().toLowerCase();
	const status = error && typeof error === 'object' && 'status' in error
		? Number((error as { status?: unknown }).status)
		: 0;

	if (error instanceof TypeError || /failed to fetch|networkerror|load failed|unable to connect/.test(normalized)) {
		return 'We could not reach the server. Check your internet connection and try again.';
	}
	if (normalized.includes('invalid credentials')) return 'The email or password is incorrect. Please try again.';
	if (normalized.includes('shop is currently suspended') || normalized.includes('shop is suspended')) {
		return 'This shop account is suspended. Contact support for assistance.';
	}
	if (normalized.includes('user account has been suspended')) {
		return 'This user account is suspended. Contact your shop administrator.';
	}
	if (normalized.includes('current password is incorrect')) return 'The current password is incorrect. Check it and try again.';
	if (normalized.includes('new password must be different')) return 'Choose a password that is different from your current one.';
	if (normalized.includes('invalid phone') || normalized.includes('phone is required') || normalized.includes('valid phone')) {
		return 'Enter a valid customer phone number and try again.';
	}
	if (normalized.includes('account with this email already exists')) return 'An account with this email already exists. Try signing in instead.';
	if (normalized.includes('username is already taken')) return 'That username is already in use. Please choose another.';
	if (normalized.includes('phone number is already registered')) return 'That phone number is already linked to an account.';
	if (normalized.includes('already exists') || normalized.includes('already taken')) {
		return 'A record with those details already exists. Check the details and try again.';
	}
	if (normalized.includes('insufficient stock')) {
		const stock = message.match(/have\s+(\d+)\s*,?\s*need\s+(\d+)/i);
		return stock
			? `Only ${stock[1]} item${stock[1] === '1' ? '' : 's'} are in stock. Reduce the quantity and try again.`
			: 'There is not enough stock to complete this sale. Update the quantity and try again.';
	}
	if (normalized.includes('category does not belong') || normalized.includes('selected category is no longer available')) {
		return 'That category is no longer available. Choose another category and try again.';
	}
	if (normalized.includes('shift is already closed')) return 'This shift is already closed.';
	if (normalized.includes('sale already voided')) return 'This sale has already been voided.';
	if (normalized.includes('invalid receipt date')) return 'Choose a valid receipt date and try again.';
	if (normalized.includes('payment was cancelled') || normalized.includes('request cancelled by user')) {
		return 'The payment was cancelled. Ask the customer to try again.';
	}
	if (normalized.includes('timeout') || normalized.includes('aborted')) return 'The request took too long. Please try again.';
	if (normalized.includes('quota') || normalized.includes('indexeddb') || normalized.includes('transaction')) {
		return 'We could not save this on your device. Check your available storage and try again.';
	}
	if (status === 401 || normalized.includes('unauthorized')) return 'Your session has expired. Please sign in again.';
	if (status === 403 || normalized.includes('forbidden')) return 'You do not have permission to do that.';
	if (status === 404 || normalized.includes('not found')) return 'We could not find that information. Refresh the page and try again.';
	if (status >= 500) return 'The service is temporarily unavailable. Please try again in a moment.';
	if (status === 400 || status === 422) return 'Please check the information and try again.';

	// These messages are written by the interface for immediate form feedback.
	if (
		/^(name and email are required|name is required|reason is required|select a product|cart is empty|choose a receipt date|add at least one item|quantity cannot be zero|amount tendered is less than total|password is required for new users|shop name must be at least 2 characters|can't deactivate your own account)$/i.test(message.trim()) ||
		/^only \d+ in stock$/i.test(message.trim()) ||
		/^".+" is out of stock$/i.test(message.trim()) ||
		/^that product already exists\. showing the matching product\.$/i.test(message.trim())
	) return message;

	return fallback;
}

function createNotificationStore() {
	let items = $state<Notification[]>([]);
	let next = 0;

	function add(type: NotifType, message: string, duration = 3500) {
		const id = ++next;
		items.push({ id, type, message });
		setTimeout(() => {
			const idx = items.findIndex((n) => n.id === id);
			if (idx !== -1) items.splice(idx, 1);
		}, duration);
	}

	return {
		get items() { return items; },
		success: (msg: string) => add('success', msg),
		error: (error: unknown, fallback?: string) => add('error', toUserMessage(error, fallback), 5000),
		info: (msg: string) => add('info', msg),
		dismiss: (id: number) => {
			const idx = items.findIndex((n) => n.id === id);
			if (idx !== -1) items.splice(idx, 1);
		}
	};
}

export const notify = createNotificationStore();
