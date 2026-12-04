<script lang="ts">
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { authStore } from '$lib/stores/auth.svelte';
	import { authService } from '$lib/services/auth';
	import { superAdminService } from '$lib/services/super-admin';
	import { notify } from '$lib/stores/notification.svelte';
	import Notification from '$lib/components/Notification.svelte';
	import type { AdminShop, ShopStatusChange, User, UserStatusChange } from '$lib/types';
	import { Activity, Ban, Building2, Check, CircleCheck, Clock3, History, KeyRound, LoaderCircle, RefreshCw, Search, ShieldCheck, Store, Users, X } from '@lucide/svelte';

	type StatusFilter = 'all' | 'active' | 'inactive' | 'suspended';
	let shops = $state<AdminShop[]>([]);
	let loading = $state(true);
	let refreshing = $state(false);
	let query = $state('');
	let statusFilter = $state<StatusFilter>('all');
	let suspendTarget = $state<AdminShop | null>(null);
	let suspensionReason = $state('');
	let saving = $state(false);
	let expandedShop = $state<string | null>(null);
	let auditByShop = $state<Record<string, ShopStatusChange[]>>({});
	let userAuditByShop = $state<Record<string, UserStatusChange[]>>({});
	let usersByShop = $state<Record<string, User[]>>({});
	let auditLoading = $state<string | null>(null);
	let suspendUserTarget = $state<{ shop: AdminShop; user: User } | null>(null);
	let userSuspensionReason = $state('');
	let showPasswordDialog = $state(false);
	let currentPassword = $state('');
	let newPassword = $state('');
	let confirmPassword = $state('');
	let changingPassword = $state(false);

	const filteredShops = $derived(shops.filter((shop) => {
		const search = query.trim().toLowerCase();
		const matchesSearch = !search || [shop.name, shop.owner_name, shop.owner_email, shop.town, shop.county, shop.country]
			.some((value) => value?.toLowerCase().includes(search));
		const status = getActivityStatus(shop);
		const matchesStatus = statusFilter === 'all' || status === statusFilter;
		return matchesSearch && matchesStatus;
	}));
	const activeCount = $derived(shops.filter((shop) => getActivityStatus(shop) === 'active').length);
	const inactiveCount = $derived(shops.filter((shop) => getActivityStatus(shop) === 'inactive').length);
	const suspendedCount = $derived(shops.filter((shop) => shop.status === 'suspended').length);

	function getActivityStatus(shop: AdminShop): 'active' | 'inactive' | 'suspended' {
		if (shop.status === 'suspended') return 'suspended';
		if (!shop.last_activity_at) return 'inactive';
		return Date.now() - new Date(shop.last_activity_at).getTime() <= 7 * 24 * 60 * 60 * 1000 ? 'active' : 'inactive';
	}

	function formatDate(value?: string | null): string {
		if (!value) return 'No activity recorded';
		const date = new Date(value);
		return Number.isNaN(date.getTime()) ? 'No activity recorded' : new Intl.DateTimeFormat(undefined, { dateStyle: 'medium', timeStyle: 'short' }).format(date);
	}

	async function loadShops(showRefresh = false) {
		if (showRefresh) refreshing = true;
		else loading = true;
		try {
			const result = await superAdminService.listShops();
			shops = result.data ?? [];
		} catch (error) {
			notify.error(error, 'We could not load the shop list. Please try again.');
		} finally {
			loading = false;
			refreshing = false;
		}
	}

	async function toggleAudit(shop: AdminShop) {
		if (expandedShop === shop.id) {
			expandedShop = null;
			return;
		}
		expandedShop = shop.id;
		if (auditByShop[shop.id] && userAuditByShop[shop.id] && usersByShop[shop.id]) return;
		auditLoading = shop.id;
		try {
			const [shopAudit, userAudit, users] = await Promise.all([
				superAdminService.getAudit(shop.id),
				superAdminService.getUserAudit(shop.id),
				superAdminService.getUsers(shop.id)
			]);
			auditByShop[shop.id] = shopAudit.data ?? [];
			userAuditByShop[shop.id] = userAudit.data ?? [];
			usersByShop[shop.id] = users.data ?? [];
		} catch (error) {
			notify.error(error, 'We could not load the shop history. Please try again.');
		} finally {
			auditLoading = null;
		}
	}

	async function suspendShop() {
		if (!suspendTarget || suspensionReason.trim().length < 3) return;
		saving = true;
		try {
			await superAdminService.suspend(suspendTarget.id, suspensionReason.trim());
			notify.success(`${suspendTarget.name} has been suspended. Its data remains available.`);
			suspendTarget = null;
			suspensionReason = '';
			auditByShop = {};
				userAuditByShop = {};
				usersByShop = {};
			await loadShops(true);
		} catch (error) {
			notify.error(error, 'We could not suspend this shop. Please try again.');
		} finally {
			saving = false;
		}
	}

	async function restoreShop(shop: AdminShop) {
		if (!window.confirm(`Restore ${shop.name}? Shop users will be able to sign in and use the system again.`)) return;
		saving = true;
		try {
			await superAdminService.restore(shop.id);
			notify.success(`${shop.name} has been restored.`);
			auditByShop = {};
			userAuditByShop = {};
			usersByShop = {};
			await loadShops(true);
		} catch (error) {
			notify.error(error, 'We could not restore this shop. Please try again.');
		} finally {
			saving = false;
		}
	}

	async function suspendUser() {
		if (!suspendUserTarget || userSuspensionReason.trim().length < 3) return;
		saving = true;
		try {
			await superAdminService.suspendUser(suspendUserTarget.shop.id, suspendUserTarget.user.id, userSuspensionReason.trim());
			notify.success(`${suspendUserTarget.user.name}'s account has been suspended.`);
			suspendUserTarget = null;
			userSuspensionReason = '';
			auditByShop = {};
			userAuditByShop = {};
			usersByShop = {};
			await loadShops(true);
		} catch (error) {
			notify.error(error, 'We could not suspend this user account. Please try again.');
		} finally {
			saving = false;
		}
	}

	async function restoreUser(shop: AdminShop, user: User) {
		if (!window.confirm(`Restore ${user.name}'s account?`)) return;
		saving = true;
		try {
			await superAdminService.restoreUser(shop.id, user.id);
			notify.success(`${user.name}'s account has been restored.`);
			auditByShop = {};
			userAuditByShop = {};
			usersByShop = {};
			await loadShops(true);
		} catch (error) {
			notify.error(error, 'We could not restore this user account. Please try again.');
		} finally {
			saving = false;
		}
	}

	async function changePassword() {
		if (!currentPassword || newPassword.length < 8 || newPassword !== confirmPassword) {
			notify.error('Enter your current password, then a matching new password of at least 8 characters.');
			return;
		}
		changingPassword = true;
		try {
			await authService.changePassword(currentPassword, newPassword, confirmPassword);
			currentPassword = '';
			newPassword = '';
			confirmPassword = '';
			showPasswordDialog = false;
			authStore.clear();
			notify.success('Password changed. Sign in again with your new password.');
			goto('/login');
		} catch (error) {
			notify.error(error, 'We could not change your password. Check your details and try again.');
		} finally {
			changingPassword = false;
		}
	}

	onMount(async () => {
		if (!authStore.isAuthenticated) {
			goto('/login');
			return;
		}
		if (!authStore.user) {
			try {
				const result = await authService.me();
				if (result.data) authStore.setUser(result.data);
			} catch {
				goto('/login');
				return;
			}
		}
		if (authStore.role !== 'super_admin') {
			goto('/dashboard');
			return;
		}
		await loadShops();
	});
</script>

<svelte:head>
	<title>Super Admin — One Point POS</title>
	<meta name="description" content="Monitor shop activity and manage shop access." />
</svelte:head>

<Notification />

<div class="h-[100dvh] max-h-[100dvh] overflow-y-auto overscroll-contain bg-cream text-slate-900">
	<header class="border-b border-[#e7dece] bg-[#fbf8f1]">
		<div class="mx-auto flex max-w-7xl items-center justify-between gap-4 px-4 py-4 sm:px-6 lg:px-8">
			<div class="flex items-center gap-3">
				<div class="flex h-10 w-10 items-center justify-center rounded-xl bg-blue-600 text-white"><Store size={19} /></div>
				<div>
					<p class="text-xs font-semibold uppercase tracking-[0.16em] text-blue-700">One Point POS</p>
					<h1 class="text-lg font-semibold tracking-tight text-slate-900">Platform overview</h1>
				</div>
			</div>
			<div class="flex items-center gap-3">
				<div class="hidden text-right sm:block">
					<p class="text-sm font-medium text-slate-800">{authStore.user?.name ?? 'Super Admin'}</p>
					<p class="text-xs text-slate-500">Super administrator</p>
				</div>
				<button class="inline-flex items-center gap-2 border border-slate-200 bg-white px-3 py-2 text-sm font-medium text-slate-700 hover:bg-slate-50 disabled:opacity-60" onclick={() => loadShops(true)} disabled={refreshing}>
					<RefreshCw size={15} class={refreshing ? 'animate-spin' : ''} /> Refresh
				</button>
				<button class="inline-flex items-center gap-2 border border-slate-200 bg-white px-3 py-2 text-sm font-medium text-slate-700 hover:bg-slate-50" onclick={() => showPasswordDialog = true}><KeyRound size={15} /> Change password</button>
				<button class="border border-slate-200 bg-white px-3 py-2 text-sm font-medium text-slate-700 hover:bg-slate-50" onclick={() => { authStore.clear(); goto('/login'); }}>Sign out</button>
			</div>
		</div>
	</header>

	<main class="mx-auto max-w-7xl space-y-6 px-4 py-6 sm:px-6 lg:px-8 lg:py-8">
		<section class="flex flex-col justify-between gap-3 sm:flex-row sm:items-end">
			<div>
				<p class="text-sm text-slate-500">Monitor onboarding and recent activity across registered businesses.</p>
				<p class="mt-1 text-xs text-slate-400">A shop is marked active when it has been used within the last 7 days.</p>
			</div>
			<div class="flex items-center gap-2 text-xs text-slate-500"><ShieldCheck size={15} class="text-blue-600" /> Shop data is retained when access is suspended.</div>
		</section>

		<section class="grid grid-cols-1 gap-3 sm:grid-cols-2 xl:grid-cols-4">
			<div class="border border-[#e7dece] bg-[#fbf8f1] p-4 shadow-sm">
				<div class="flex items-center justify-between"><span class="text-sm text-slate-500">Registered shops</span><Building2 size={17} class="text-blue-600" /></div>
				<p class="mt-3 text-2xl font-semibold tabular-nums">{shops.length}</p>
			</div>
			<div class="border border-[#e7dece] bg-[#fbf8f1] p-4 shadow-sm">
				<div class="flex items-center justify-between"><span class="text-sm text-slate-500">Active this week</span><Activity size={17} class="text-emerald-600" /></div>
				<p class="mt-3 text-2xl font-semibold tabular-nums">{activeCount}</p>
			</div>
			<div class="border border-[#e7dece] bg-[#fbf8f1] p-4 shadow-sm">
				<div class="flex items-center justify-between"><span class="text-sm text-slate-500">Inactive</span><Clock3 size={17} class="text-amber-600" /></div>
				<p class="mt-3 text-2xl font-semibold tabular-nums">{inactiveCount}</p>
			</div>
			<div class="border border-[#e7dece] bg-[#fbf8f1] p-4 shadow-sm">
				<div class="flex items-center justify-between"><span class="text-sm text-slate-500">Suspended</span><Ban size={17} class="text-red-600" /></div>
				<p class="mt-3 text-2xl font-semibold tabular-nums">{suspendedCount}</p>
			</div>
		</section>

		<section class="overflow-hidden border border-[#e7dece] bg-[#fbf8f1] shadow-sm">
			<div class="flex flex-col gap-3 border-b border-[#e7dece] p-4 sm:flex-row sm:items-center sm:justify-between">
				<div>
					<h2 class="font-semibold text-slate-900">Shops</h2>
					<p class="mt-0.5 text-xs text-slate-500">{filteredShops.length} of {shops.length} businesses</p>
				</div>
				<div class="flex flex-col gap-2 sm:flex-row">
					<label class="relative block">
						<Search size={15} class="absolute left-3 top-1/2 -translate-y-1/2 text-slate-400" />
						<input aria-label="Search shops" bind:value={query} placeholder="Search shops or owners" class="w-full border border-slate-200 bg-white py-2 pl-9 pr-3 text-sm outline-none focus:border-blue-500 sm:w-64" />
					</label>
					<select aria-label="Filter by status" bind:value={statusFilter} class="border border-slate-200 bg-white px-3 py-2 text-sm text-slate-700 outline-none focus:border-blue-500">
						<option value="all">All shops</option><option value="active">Active</option><option value="inactive">Inactive</option><option value="suspended">Suspended</option>
					</select>
				</div>
			</div>

			{#if loading}
				<div class="flex items-center justify-center gap-2 px-6 py-16 text-sm text-slate-500"><LoaderCircle size={17} class="animate-spin" /> Loading shops…</div>
			{:else if filteredShops.length === 0}
				<div class="flex flex-col items-center px-6 py-16 text-center">
					<div class="flex h-12 w-12 items-center justify-center rounded-full bg-blue-50 text-blue-600"><Store size={20} /></div>
					<p class="mt-3 font-medium text-slate-800">{shops.length ? 'No matching shops' : 'No shops registered yet'}</p>
					<p class="mt-1 text-sm text-slate-500">{shops.length ? 'Try a different search or status filter.' : 'New business registrations will appear here.'}</p>
				</div>
			{:else}
				<div class="overflow-x-auto">
					<table class="w-full min-w-[850px] border-collapse text-left text-sm">
						<thead class="bg-blue-600 text-white">
							<tr><th class="px-4 py-3 font-medium">Business</th><th class="px-4 py-3 font-medium">Owner</th><th class="px-4 py-3 font-medium">Activity</th><th class="px-4 py-3 font-medium">Users / sales</th><th class="px-4 py-3 font-medium">Status</th><th class="px-4 py-3 text-right font-medium">Actions</th></tr>
						</thead>
						<tbody>
							{#each filteredShops as shop, i (shop.id)}
								{@const activity = getActivityStatus(shop)}
								<tr class="border-b border-slate-300/60 align-top last:border-b-0 {i % 2 === 0 ? 'bg-[#fbf8f1]' : 'bg-[#f3eee3]/65'}">
									<td class="px-4 py-3.5">
										<p class="font-medium text-slate-900">{shop.name}</p>
										<p class="mt-0.5 text-xs text-slate-500">{[shop.town, shop.country].filter(Boolean).join(', ') || shop.business_type}</p>
										<p class="mt-1 text-[11px] text-slate-400">Joined {formatDate(shop.created_at)}</p>
									</td>
									<td class="px-4 py-3.5"><p class="font-medium text-slate-800">{shop.owner_name || 'No owner listed'} {#if shop.owner_name}<span class="ml-1 text-[10px] font-medium {shop.owner_active ? 'text-emerald-700' : 'text-red-700'}">{shop.owner_active ? 'Active' : 'Suspended'}</span>{/if}</p><p class="mt-0.5 text-xs text-slate-500">{shop.owner_email || shop.email || 'No email'}</p></td>
									<td class="px-4 py-3.5"><p class="font-medium text-slate-800">{formatDate(shop.last_activity_at)}</p>{#if shop.last_sale_at}<p class="mt-0.5 text-xs text-slate-500">Last sale {formatDate(shop.last_sale_at)}</p>{/if}</td>
									<td class="px-4 py-3.5"><p class="inline-flex items-center gap-1.5 text-slate-700"><Users size={14} class="text-slate-400" /> {shop.user_count}</p><p class="mt-1 inline-flex items-center gap-1.5 text-xs text-slate-500"><CircleCheck size={13} /> {shop.sales_count} sales</p></td>
									<td class="px-4 py-3.5">
										<span class="inline-flex items-center gap-1.5 px-2 py-1 text-xs font-medium {activity === 'active' ? 'bg-emerald-50 text-emerald-700' : activity === 'inactive' ? 'bg-amber-50 text-amber-700' : 'bg-red-50 text-red-700'}">
											<span class="h-1.5 w-1.5 rounded-full {activity === 'active' ? 'bg-emerald-500' : activity === 'inactive' ? 'bg-amber-500' : 'bg-red-500'}"></span>{activity === 'active' ? 'Active' : activity === 'inactive' ? 'Inactive' : 'Suspended'}
										</span>
										{#if shop.status === 'suspended' && shop.suspension_reason}<p class="mt-1.5 max-w-44 text-xs text-slate-500" title={shop.suspension_reason}>{shop.suspension_reason}</p>{/if}
									</td>
									<td class="px-4 py-3.5 text-right">
										<div class="flex justify-end gap-2">
											<button class="inline-flex items-center gap-1.5 border border-slate-200 bg-white px-2.5 py-1.5 text-xs font-medium text-slate-600 hover:bg-slate-50" onclick={() => toggleAudit(shop)}><History size={13} /> History</button>
											{#if shop.status === 'suspended'}
												<button class="inline-flex items-center gap-1.5 bg-blue-600 px-2.5 py-1.5 text-xs font-medium text-white hover:bg-blue-700 disabled:opacity-60" onclick={() => restoreShop(shop)} disabled={saving}><Check size={13} /> Restore</button>
											{:else}
												<button class="inline-flex items-center gap-1.5 border border-red-200 bg-white px-2.5 py-1.5 text-xs font-medium text-red-700 hover:bg-red-50 disabled:opacity-60" onclick={() => { suspendTarget = shop; suspensionReason = ''; }} disabled={saving}><Ban size={13} /> Suspend</button>
											{/if}
										</div>
									</td>
								</tr>
								{#if expandedShop === shop.id}
									<tr class="border-b border-slate-300/60 bg-white/70"><td colspan="6" class="px-4 py-4">
										<div class="mb-3 flex items-center justify-between"><p class="text-xs font-semibold uppercase tracking-wide text-slate-500">Shop accounts and access history</p><button class="p-1 text-slate-400 hover:text-slate-700" aria-label="Close shop details" onclick={() => expandedShop = null}><X size={15} /></button></div>
										{#if auditLoading === shop.id}
											<p class="flex items-center gap-2 py-2 text-sm text-slate-500"><LoaderCircle size={15} class="animate-spin" /> Loading shop accounts…</p>
										{:else}
											<div class="grid gap-6 lg:grid-cols-2">
												<section>
													<h3 class="mb-2 text-sm font-semibold text-slate-800">User accounts</h3>
													<div class="divide-y divide-slate-200/80">
														{#each (usersByShop[shop.id] ?? []) as user (user.id)}
															<div class="flex items-center justify-between gap-3 py-2.5">
																<div class="min-w-0"><p class="truncate text-sm font-medium text-slate-800">{user.name} <span class="ml-1 text-xs font-normal capitalize text-slate-400">{user.role.replace('_', ' ')}</span><span class="ml-2 inline-flex px-1.5 py-0.5 text-[10px] font-medium {user.is_active ? 'bg-emerald-50 text-emerald-700' : 'bg-red-50 text-red-700'}">{user.is_active ? 'Active' : 'Suspended'}</span></p><p class="truncate text-xs text-slate-500">{user.email}</p><p class="mt-0.5 text-[11px] text-slate-400">Last sign in: {formatDate(user.last_login_at)}</p></div>
																{#if user.is_active}
																	<button class="shrink-0 border border-red-200 bg-white px-2.5 py-1.5 text-xs font-medium text-red-700 hover:bg-red-50 disabled:opacity-60" onclick={() => { suspendUserTarget = { shop, user }; userSuspensionReason = ''; }} disabled={saving}>Suspend</button>
																{:else}
																	<button class="shrink-0 border border-blue-200 bg-white px-2.5 py-1.5 text-xs font-medium text-blue-700 hover:bg-blue-50 disabled:opacity-60" onclick={() => restoreUser(shop, user)} disabled={saving}>Restore</button>
																{/if}
															</div>
														{/each}
														{#if (usersByShop[shop.id] ?? []).length === 0}<p class="py-2 text-sm text-slate-500">No user accounts found.</p>{/if}
													</div>
												</section>
												<section class="space-y-5">
													<div><h3 class="mb-2 text-sm font-semibold text-slate-800">Shop access history</h3>
														{#if (auditByShop[shop.id] ?? []).length === 0}<p class="text-sm text-slate-500">No shop suspension or restore actions recorded.</p>{:else}<div class="space-y-2">{#each auditByShop[shop.id] as event (event.id)}<div class="border-l-2 {event.action === 'suspended' ? 'border-red-400' : 'border-emerald-500'} pl-3"><p class="text-sm font-medium text-slate-800">{event.action === 'suspended' ? 'Shop suspended' : 'Shop restored'} <span class="font-normal text-slate-500">by {event.actor_name}</span></p>{#if event.reason}<p class="mt-0.5 text-sm text-slate-600">{event.reason}</p>{/if}<time class="text-xs text-slate-400">{formatDate(event.created_at)}</time></div>{/each}</div>{/if}
													</div>
													<div><h3 class="mb-2 text-sm font-semibold text-slate-800">User account history</h3>
														{#if (userAuditByShop[shop.id] ?? []).length === 0}<p class="text-sm text-slate-500">No user suspension or restore actions recorded.</p>{:else}<div class="space-y-2">{#each userAuditByShop[shop.id] as event (event.id)}<div class="border-l-2 {event.action === 'suspended' ? 'border-red-400' : 'border-emerald-500'} pl-3"><p class="text-sm font-medium text-slate-800">{event.user_name} {event.action === 'suspended' ? 'suspended' : 'restored'} <span class="font-normal text-slate-500">by {event.actor_name}</span></p>{#if event.reason}<p class="mt-0.5 text-sm text-slate-600">{event.reason}</p>{/if}<time class="text-xs text-slate-400">{formatDate(event.created_at)}</time></div>{/each}</div>{/if}
													</div>
												</section>
											</div>
										{/if}
									</td></tr>
								{/if}
							{/each}
						</tbody>
					</table>
				</div>
			{/if}
		</section>
	</main>
</div>

{#if suspendTarget}
	<div class="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/55 p-4" role="presentation">
		<dialog open class="m-0 w-full max-w-md border border-[#e7dece] bg-[#fbf8f1] p-5 shadow-2xl sm:p-6" aria-modal="true" aria-labelledby="suspend-title">
			<div class="flex items-start gap-3"><div class="flex h-10 w-10 shrink-0 items-center justify-center rounded-full bg-red-50 text-red-600"><Ban size={18} /></div><div><h2 id="suspend-title" class="font-semibold text-slate-900">Suspend {suspendTarget.name}?</h2><p class="mt-1 text-sm leading-relaxed text-slate-500">Shop users will lose access immediately. The shop and its records will be kept.</p></div><button class="ml-auto p-1 text-slate-400 hover:text-slate-700" aria-label="Close" onclick={() => suspendTarget = null} disabled={saving}><X size={17} /></button></div>
			<form class="mt-5 space-y-4" onsubmit={(event) => { event.preventDefault(); void suspendShop(); }}>
				<div><label for="suspension_reason" class="mb-1.5 block text-sm font-medium text-slate-700">Reason for suspension</label><textarea id="suspension_reason" bind:value={suspensionReason} required minlength="3" maxlength="500" rows="3" placeholder="Add a short note for the audit history" class="w-full resize-y border border-slate-200 bg-white px-3 py-2.5 text-sm outline-none focus:border-blue-500"></textarea><p class="mt-1 text-xs text-slate-400">This will be visible in the shop’s access history.</p></div>
				<div class="flex justify-end gap-2 border-t border-slate-200 pt-4"><button type="button" class="border border-slate-200 bg-white px-4 py-2 text-sm font-medium text-slate-600 hover:bg-slate-50" onclick={() => suspendTarget = null} disabled={saving}>Cancel</button><button type="submit" class="inline-flex items-center gap-2 bg-red-700 px-4 py-2 text-sm font-medium text-white hover:bg-red-800 disabled:opacity-50" disabled={saving || suspensionReason.trim().length < 3}>{#if saving}<LoaderCircle size={15} class="animate-spin" /> Suspending…{:else}Suspend shop{/if}</button></div>
			</form>
		</dialog>
	</div>
{/if}

{#if suspendUserTarget}
	<div class="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/55 p-4" role="presentation">
		<dialog open class="m-0 w-full max-w-md border border-[#e7dece] bg-[#fbf8f1] p-5 shadow-2xl sm:p-6" aria-modal="true" aria-labelledby="suspend-user-title">
			<div class="flex items-start gap-3"><div class="flex h-10 w-10 shrink-0 items-center justify-center rounded-full bg-red-50 text-red-600"><Ban size={18} /></div><div><h2 id="suspend-user-title" class="font-semibold text-slate-900">Suspend {suspendUserTarget.user.name}?</h2><p class="mt-1 text-sm leading-relaxed text-slate-500">This person will lose access. The shop and other user accounts will remain available.</p></div><button class="ml-auto p-1 text-slate-400 hover:text-slate-700" aria-label="Close" onclick={() => suspendUserTarget = null} disabled={saving}><X size={17} /></button></div>
			<form class="mt-5 space-y-4" onsubmit={(event) => { event.preventDefault(); void suspendUser(); }}>
				<div><label for="user_suspension_reason" class="mb-1.5 block text-sm font-medium text-slate-700">Reason for suspension</label><textarea id="user_suspension_reason" bind:value={userSuspensionReason} required minlength="3" maxlength="500" rows="3" placeholder="Add a short note for the audit history" class="w-full resize-y border border-slate-200 bg-white px-3 py-2.5 text-sm outline-none focus:border-blue-500"></textarea></div>
				<div class="flex justify-end gap-2 border-t border-slate-200 pt-4"><button type="button" class="border border-slate-200 bg-white px-4 py-2 text-sm font-medium text-slate-600 hover:bg-slate-50" onclick={() => suspendUserTarget = null} disabled={saving}>Cancel</button><button type="submit" class="inline-flex items-center gap-2 bg-red-700 px-4 py-2 text-sm font-medium text-white hover:bg-red-800 disabled:opacity-50" disabled={saving || userSuspensionReason.trim().length < 3}>{#if saving}<LoaderCircle size={15} class="animate-spin" /> Suspending…{:else}Suspend account{/if}</button></div>
			</form>
		</dialog>
	</div>
{/if}

{#if showPasswordDialog}
	<div class="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/55 p-4" role="presentation">
		<dialog open class="m-0 w-full max-w-md border border-[#e7dece] bg-[#fbf8f1] p-5 shadow-2xl sm:p-6" aria-modal="true" aria-labelledby="change-password-title">
			<div class="flex items-start gap-3"><div class="flex h-10 w-10 shrink-0 items-center justify-center rounded-full bg-blue-50 text-blue-700"><KeyRound size={18} /></div><div><h2 id="change-password-title" class="font-semibold text-slate-900">Change your password</h2><p class="mt-1 text-sm text-slate-500">Set a password only you know. You’ll sign in again after saving.</p></div><button class="ml-auto p-1 text-slate-400 hover:text-slate-700" aria-label="Close" onclick={() => showPasswordDialog = false} disabled={changingPassword}><X size={17} /></button></div>
			<form class="mt-5 space-y-4" onsubmit={(event) => { event.preventDefault(); void changePassword(); }}>
				<div><label for="current_password" class="mb-1.5 block text-sm font-medium text-slate-700">Current password</label><input id="current_password" type="password" bind:value={currentPassword} required autocomplete="current-password" class="w-full border border-slate-200 bg-white px-3 py-2.5 text-sm outline-none focus:border-blue-500" /></div>
				<div><label for="new_password" class="mb-1.5 block text-sm font-medium text-slate-700">New password</label><input id="new_password" type="password" bind:value={newPassword} required minlength="8" autocomplete="new-password" class="w-full border border-slate-200 bg-white px-3 py-2.5 text-sm outline-none focus:border-blue-500" /><p class="mt-1 text-xs text-slate-400">Use at least 8 characters.</p></div>
				<div><label for="confirm_new_password" class="mb-1.5 block text-sm font-medium text-slate-700">Confirm new password</label><input id="confirm_new_password" type="password" bind:value={confirmPassword} required minlength="8" autocomplete="new-password" class="w-full border border-slate-200 bg-white px-3 py-2.5 text-sm outline-none focus:border-blue-500" /></div>
				<div class="flex justify-end gap-2 border-t border-slate-200 pt-4"><button type="button" class="border border-slate-200 bg-white px-4 py-2 text-sm font-medium text-slate-600 hover:bg-slate-50" onclick={() => showPasswordDialog = false} disabled={changingPassword}>Cancel</button><button type="submit" class="inline-flex items-center gap-2 bg-blue-600 px-4 py-2 text-sm font-medium text-white hover:bg-blue-700 disabled:opacity-50" disabled={changingPassword || !currentPassword || newPassword.length < 8 || newPassword !== confirmPassword}>{#if changingPassword}<LoaderCircle size={15} class="animate-spin" /> Updating…{:else}Update password{/if}</button></div>
			</form>
		</dialog>
	</div>
{/if}
