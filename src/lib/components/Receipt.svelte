<script lang="ts">
	import { onMount } from 'svelte';
	import { Printer, Mail, MessageCircle, X, CheckCircle, Download, Send, Loader, Store, Phone, User, FileText } from '@lucide/svelte';
	import { emailService, validateEmail } from '$lib/services/email';
	import { shopService, type ShopInfo } from '$lib/services/shop';
	import { api } from '$lib/services/api';
	import { authStore } from '$lib/stores/auth.svelte';
	import type { Sale, SaleItem } from '$lib/types';
	import { jsPDF } from 'jspdf';
	import html2canvas from 'html2canvas';

	let {
		sale,
		amountTendered,
		change,
		onclose,
		onnewsale,
	}: {
		sale: Sale;
		amountTendered: number;
		change: number;
		onclose: () => void;
		onnewsale: () => void;
	} = $props();

	let shopInfo     = $state<ShopInfo | null>(null);
	let waNumber     = $state('');
	let loyaltyPhone = $state('');
	let emailAddr    = $state(sale.customer_name ?? '');
	let emailSending = $state(false);
	let emailSent    = $state(false);
	let emailError   = $state('');
	let waError      = $state('');

	let receiptRef = $state<HTMLDivElement | null>(null);

	onMount(async () => {
		try {
			shopInfo = await shopService.getInfo();
		} catch {}
	});

	function fmt(n: number) {
		return new Intl.NumberFormat('en-KE', { minimumFractionDigits: 2, maximumFractionDigits: 2 }).format(n);
	}
	function fmtDate(d: string) {
		return new Date(d).toLocaleDateString('en-GB', { day: '2-digit', month: 'short', year: 'numeric' });
	}
	function fmtTime(d: string) {
		return new Date(d).toLocaleTimeString('en-GB', { hour: '2-digit', minute: '2-digit' });
	}
	function itemName(item: SaleItem) {
		return item.product_name?.trim() || `Product ${item.product_id.slice(0, 8)}`;
	}
	function localDateInput(date: Date) {
		return new Date(date.getTime() - date.getTimezoneOffset() * 60_000).toISOString().slice(0, 10);
	}
	function escapeHtml(value: string) {
		return value.replace(/[&<>"']/g, (char) => ({
			'&': '&amp;',
			'<': '&lt;',
			'>': '&gt;',
			'"': '&quot;',
			"'": '&#39;'
		})[char] ?? char);
	}
	const currency = $derived(shopInfo?.shop.currency || shopInfo?.settings?.currency || 'KES');
	const footerMessage = $derived((shopInfo?.settings?.receipt_footer?.trim() || 'Thank you for your business!').toUpperCase());
	function toWa(num: string) {
		const d = num.replace(/\D/g, '');
		if (d.startsWith('0'))   return '254' + d.slice(1);
		if (d.startsWith('254')) return d;
		if (d.startsWith('+'))   return d.slice(1);
		return d;
	}

	const receiptId = $derived(sale.id.slice(0, 10).toUpperCase());
	const cashierName = $derived(sale.cashier_name?.trim() || authStore.user?.name || 'Cashier');
	const lineItems = $derived(sale.items ?? []);
	const receiptDate = $derived(sale.receipt_date?.slice(0, 10) || localDateInput(new Date(sale.created_at)));

	function buildReceiptHTML(): string {
		const shop = shopInfo?.shop;
		const safeReceiptId = escapeHtml(receiptId);
		const currencyLabel = escapeHtml(currency);
		const itemsHtml = lineItems.map((item) => `
			<tr>
				<td class="item"><strong>${escapeHtml(itemName(item))}</strong><small>${item.quantity} × ${fmt(item.unit_price)}</small></td>
				<td class="qty">${item.quantity}</td>
				<td class="amount">${fmt(item.total)}</td>
			</tr>`).join('');
		const contact = [shop?.phone, shop?.email].filter((value): value is string => Boolean(value)).map((value) => escapeHtml(value)).join(' · ');
		const address = [shop?.address, shop?.town, shop?.county].filter((value): value is string => Boolean(value)).map((value) => escapeHtml(value)).join(', ');
		const customer = sale.customer_name ? `<div class="detail"><span>Customer</span><strong>${escapeHtml(sale.customer_name)}</strong></div>` : '';
		const discountRow = sale.discount > 0 ? `<div class="total-row"><span>Discount</span><strong>−${fmt(sale.discount)}</strong></div>` : '';
		const taxRow = sale.tax > 0 ? `<div class="total-row"><span>Tax</span><strong>${currencyLabel} ${fmt(sale.tax)}</strong></div>` : '';
		const cashRows = sale.payment_method === 'cash'
			? `<div class="detail"><span>Tendered</span><strong>${currencyLabel} ${fmt(amountTendered)}</strong></div>
			   <div class="detail"><span>Change</span><strong>${currencyLabel} ${fmt(change)}</strong></div>`
			: '';

		return `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="UTF-8">
<title>Receipt #${safeReceiptId}</title>
<style>
  @page { margin:0; size:80mm auto; }
  * { margin:0; padding:0; box-sizing:border-box; }
  body { width:80mm; padding:6mm; color:#111; background:#fff; font:10px/1.45 Inter,"Segoe UI",Arial,sans-serif; }
  .brand { text-align:center; padding:8px 0 12px; border-bottom:1px solid #111; }
  .name { font-size:19px; line-height:1.2; font-weight:800; letter-spacing:.2px; overflow-wrap:anywhere; }
  .business { margin-top:4px; color:#111; font-size:9px; }
  .receipt-title { margin-top:9px; color:#111; font-size:9px; font-weight:700; letter-spacing:1.5px; text-transform:uppercase; }
  .details { margin-top:10px; padding:8px 9px; background:#f4f4f4; }
  .detail { display:flex; justify-content:space-between; gap:8px; padding:2px 0; font-size:9px; }
  .detail span { color:#111; }
  .detail strong { text-align:right; overflow-wrap:anywhere; }
  table { width:100%; border-collapse:collapse; margin-top:10px; }
  th { padding:5px 0; border-bottom:1px solid #111; color:#111; font-size:9px; text-align:left; text-transform:uppercase; letter-spacing:.5px; }
  th.qty, td.qty { width:28px; text-align:center; }
  th.amount, td.amount { text-align:right; }
  td { padding:7px 0; border-bottom:1px solid #d4d4d4; vertical-align:top; }
  td.item { overflow-wrap:anywhere; }
  td.item strong { display:block; font-size:10px; }
  td.item small { display:block; margin-top:1px; color:#111; font-size:9px; }
  .totals { padding:9px 0; border-bottom:1px solid #111; }
  .total-row { display:flex; justify-content:space-between; gap:8px; padding:2px 0; font-size:10px; }
  .grand { display:flex; justify-content:space-between; align-items:baseline; gap:6px; margin-top:7px; padding:9px; border-radius:2px; background:#111; color:#fff; font-size:11px; font-weight:700; }
  .grand strong { color:#fff; font-size:15px; }
  .payment { padding:9px 0; border-bottom:1px solid #111; }
  .payment-label { font-size:9px; color:#111; text-transform:uppercase; letter-spacing:1px; }
  .method { margin:2px 0 4px; font-size:11px; font-weight:700; text-transform:capitalize; }
  .footer { padding-top:11px; text-align:center; }
  .thanks { font-size:11px; font-weight:700; }
  .footer-note { margin-top:4px; color:#111; font-size:9px; }
  .receipt-id { margin-top:9px; padding-top:7px; border-top:1px dashed #111; color:#111; font-size:9px; letter-spacing:.8px; }
  @media print { body { -webkit-print-color-adjust:exact; print-color-adjust:exact; } }
</style>
</head>
<body>
  <header class="brand">
    <div class="name">${escapeHtml(shop?.name || 'One Point POS')}</div>
    ${address ? `<div class="business">${address}</div>` : ''}
    ${contact ? `<div class="business">${contact}</div>` : ''}
    <div class="receipt-title">Sales receipt</div>
  </header>
  <section class="details">
    <div class="detail"><span>Receipt</span><strong>#${safeReceiptId}</strong></div>
    <div class="detail"><span>Date &amp; time</span><strong>${fmtDate(`${receiptDate}T12:00:00`)} · ${fmtTime(sale.created_at)}</strong></div>
    <div class="detail"><span>Served by</span><strong>${escapeHtml(cashierName)}</strong></div>
    ${customer}
    ${loyaltyPhone ? `<div class="detail"><span>Phone</span><strong>${escapeHtml(loyaltyPhone)}</strong></div>` : ''}
  </section>
  <table>
    <thead><tr><th>Item</th><th class="qty">Qty</th><th class="amount">Amount</th></tr></thead>
    <tbody>${itemsHtml}</tbody>
  </table>
  <section class="totals">
    <div class="total-row"><span>Subtotal</span><strong>${currencyLabel} ${fmt(sale.subtotal)}</strong></div>
    ${discountRow}
    ${taxRow}
    <div class="grand"><span>Total paid</span><strong>${currencyLabel} ${fmt(sale.total)}</strong></div>
  </section>
  <section class="payment">
    <div class="payment-label">Payment method</div>
    <div class="method">${escapeHtml(sale.payment_method)}</div>
    ${cashRows}
  </section>
  <footer class="footer">
    <p class="thanks">${escapeHtml(footerMessage)}</p>
    <p class="footer-note">Goods once sold are not returnable.</p>
    <p class="receipt-id">RECEIPT #${safeReceiptId} · ONE POINT POS</p>
  </footer>
</body>
</html>`;
	}

	function printReceipt() {
		const win = window.open('', '_blank', 'width=420,height=700');
		if (!win) return;
		win.document.write(buildReceiptHTML());
		win.document.close();
		win.focus();
		setTimeout(() => { win.print(); }, 300);
	}

	async function downloadPDF() {
		if (!receiptRef) return;
		try {
			const canvas = await html2canvas(receiptRef, {
				scale: 3,
				useCORS: true,
				logging: false,
				backgroundColor: '#ffffff'
			});
			const imgData = canvas.toDataURL('image/png');
			const imgW = 80;
			const imgH = (canvas.height / canvas.width) * imgW;
			const pdf = new jsPDF('p', 'mm', [imgW, imgH]);
			pdf.addImage(imgData, 'PNG', 0, 0, imgW, imgH);
			pdf.save(`receipt-${receiptId}.pdf`);
		} catch (e) {
			printReceipt();
		}
	}

	async function sendWhatsApp() {
		const num = waNumber.trim();
		if (!num) { waError = 'Enter a WhatsApp number'; return; }
		waError = '';

		if (!receiptRef) return;
		try {
			const canvas = await html2canvas(receiptRef, {
				scale: 3,
				useCORS: true,
				logging: false,
				backgroundColor: '#ffffff'
			});
			const imgData = canvas.toDataURL('image/png');
			const pdf = new jsPDF('p', 'mm', [80, 297]);
			const imgW = 80;
			const imgH = (canvas.height / canvas.width) * imgW;
			pdf.addImage(imgData, 'PNG', 0, 0, imgW, imgH);
			const blob = pdf.output('blob');

			const file = new File([blob], `receipt-${receiptId}.pdf`, { type: 'application/pdf' });
			if (navigator.canShare && navigator.canShare({ files: [file] })) {
				await navigator.share({ files: [file], title: `Receipt #${receiptId}` });
			} else {
				const url = URL.createObjectURL(blob);
				window.open(`https://wa.me/${toWa(num)}?text=${encodeURIComponent('Here is your receipt: ' + url)}`, '_blank');
				setTimeout(() => URL.revokeObjectURL(url), 30000);
			}
		} catch (e) {
			waError = 'Failed to generate PDF. Try the print button instead.';
		}
	}

	async function sendEmail() {
		const err = validateEmail(emailAddr);
		if (err) { emailError = err; return; }
		emailError   = '';
		emailSending = true;
		try {
			await emailService.sendReceipt({
				sale_id:  sale.id,
				email:    emailAddr.trim(),
				tendered: amountTendered,
				change:   change
			});
			emailSent = true;
		} catch (e) {
			emailError = e instanceof Error ? e.message : 'Failed to send email';
		} finally {
			emailSending = false;
		}
	}
</script>

<!-- Backdrop -->
<div class="fixed inset-0 z-50 flex items-center justify-center bg-black/75 p-3 sm:p-6">
	<div class="relative w-full max-w-4xl max-h-[96vh] flex flex-col lg:flex-row bg-white shadow-2xl overflow-hidden">

		<!-- LEFT PANEL: Actions -->
		<div class="flex flex-col w-full lg:w-[44%] bg-white overflow-y-auto">
			<button onclick={onclose} class="absolute top-3 right-3 z-20 h-8 w-8 flex items-center justify-center bg-slate-100 hover:bg-slate-200 text-slate-500 transition-colors">
				<X size={16} />
			</button>

			<div class="flex flex-col items-center pt-8 pb-5 px-6 bg-gradient-to-b from-indigo-50 to-white">
				<div class="h-16 w-16 flex items-center justify-center rounded-full bg-emerald-500 text-white mb-3 success-ring shadow-lg shadow-emerald-200">
					<CheckCircle size={36} />
				</div>
				<h1 class="text-xl font-bold text-slate-900">Payment Successful!</h1>
				<p class="text-sm text-slate-500 mt-0.5">Receipt #{receiptId}</p>
			</div>

			<div class="px-5 pb-3">
				<div class="bg-slate-900 text-white px-4 py-4 flex items-center justify-between">
					<div>
						<p class="text-xs text-slate-400">Grand Total</p>
						<p class="text-2xl font-bold">KES {fmt(sale.total)}</p>
					</div>
					{#if sale.payment_method === 'cash'}
						<div class="text-right">
							<p class="text-xs text-slate-400">Tendered / Change</p>
							<p class="text-sm font-semibold">{fmt(amountTendered)} / {fmt(change)}</p>
						</div>
					{/if}
				</div>
			</div>

			<div class="px-5 pb-5 space-y-3">
				<div class="grid grid-cols-3 gap-2">
					<button onclick={printReceipt} class="flex flex-col items-center gap-1 py-2.5 border border-slate-200 text-xs font-medium text-white transition-all active:scale-[.97]" style="background:linear-gradient(135deg,#2563eb,#1d4ed8);">
						<Printer size={16} />
						Print
					</button>
					<button onclick={downloadPDF} class="flex flex-col items-center gap-1 py-2.5 border border-slate-200 text-xs font-medium text-white transition-all active:scale-[.97]" style="background:linear-gradient(135deg,#2563eb,#1d4ed8);">
						<Download size={16} />
						PDF
					</button>
					<button onclick={printReceipt} class="flex flex-col items-center gap-1 py-2.5 border border-slate-200 text-xs font-medium text-white transition-all active:scale-[.97]" style="background:linear-gradient(135deg,#2563eb,#1d4ed8);">
						<FileText size={16} />
						Reprint
					</button>
				</div>

				<!-- Loyalty phone -->
				<div class="border border-slate-200">
					<p class="text-[10px] font-semibold text-slate-400 uppercase tracking-wide px-3 pt-2 mb-1 flex items-center gap-1.5">
						<Store size={11} /> Loyalty / Points
					</p>
					<div class="flex gap-0 px-3 pb-3">
						<div class="relative flex-1">
							<Phone size={12} class="absolute left-2.5 top-1/2 -translate-y-1/2 text-slate-400" />
							<input bind:value={loyaltyPhone} type="tel" placeholder="Phone for points"
								class="w-full border border-slate-200 border-r-0 pl-8 pr-2.5 py-1.5 text-xs focus:outline-none focus:border-indigo-400 min-w-0" />
						</div>
						<button onclick={() => {}}
							class="flex items-center gap-1 bg-indigo-500 hover:bg-indigo-600 text-white px-3 py-1.5 text-xs font-semibold transition-colors whitespace-nowrap">
							<User size={12} /> Apply
						</button>
					</div>
				</div>

				<!-- WhatsApp -->
				<div class="border border-slate-200">
					<p class="text-[10px] font-semibold text-slate-400 uppercase tracking-wide px-3 pt-2 mb-1 flex items-center gap-1.5">
						<MessageCircle size={11} class="text-emerald-500" /> WhatsApp PDF
					</p>
					<div class="flex gap-0 px-3 pb-3">
						<div class="relative flex-1">
							<MessageCircle size={12} class="absolute left-2.5 top-1/2 -translate-y-1/2 text-emerald-400" />
							<input bind:value={waNumber} type="tel" placeholder="e.g. 0712 345 678"
								class="w-full border border-slate-200 border-r-0 pl-8 pr-2.5 py-1.5 text-xs focus:outline-none focus:border-emerald-400 min-w-0" />
						</div>
						<button onclick={sendWhatsApp}
							class="flex items-center gap-1.5 bg-emerald-500 hover:bg-emerald-600 text-white px-3 py-1.5 text-xs font-semibold transition-colors whitespace-nowrap">
							<Send size={12} />
						</button>
					</div>
					{#if waError}<p class="text-xs text-red-500 px-3 pb-2">{waError}</p>{/if}
				</div>

				<!-- Email -->
				<div class="border border-slate-200">
					<p class="text-[10px] font-semibold text-slate-400 uppercase tracking-wide px-3 pt-2 mb-1 flex items-center gap-1.5">
						<Mail size={11} class="text-blue-500" /> Email Receipt
					</p>
					<div class="flex gap-0 px-3 pb-3">
						<div class="relative flex-1">
							<Mail size={12} class="absolute left-2.5 top-1/2 -translate-y-1/2 text-blue-400" />
							<input bind:value={emailAddr} type="email" placeholder="customer@email.com"
								class="w-full border border-slate-200 border-r-0 pl-8 pr-2.5 py-1.5 text-xs focus:outline-none focus:border-blue-400 min-w-0" />
						</div>
						<button onclick={sendEmail} disabled={emailSending || emailSent}
							class="flex items-center gap-1.5 bg-blue-600 hover:bg-blue-700 text-white px-3 py-1.5 text-xs font-semibold disabled:opacity-60 transition-colors whitespace-nowrap">
							{#if emailSending}
								<Loader size={12} class="animate-spin" />
							{:else if emailSent}
								<CheckCircle size={12} />
							{:else}
								<Send size={12} />
							{/if}
						</button>
					</div>
					{#if emailError}<p class="text-xs text-red-500 px-3 pb-2">{emailError}</p>{/if}
					{#if emailSent}<p class="text-xs text-emerald-600 px-3 pb-2">Receipt sent to {emailAddr}</p>{/if}
				</div>

				<button onclick={onnewsale}
					class="w-full py-3 text-sm font-bold text-white transition-all active:scale-[.98] flex items-center justify-center gap-2"
					style="background:linear-gradient(135deg,#2563eb,#1d4ed8);">
					Start New Sale
				</button>
			</div>
		</div>

		<!-- RIGHT PANEL: Receipt preview (always rendered for PDF capture, off-screen on small screens) -->
		<div class="lg:flex flex-col w-[56%] bg-slate-100 overflow-y-auto max-lg:fixed max-lg:-left-[9999px] max-lg:top-0 max-lg:w-[80mm] max-lg:shadow-none">
			<div class="flex items-center justify-between px-5 py-3 bg-slate-200">
				<p class="text-xs font-semibold text-slate-500 uppercase tracking-wide">Receipt Preview (80mm)</p>
				<button onclick={printReceipt} class="flex items-center gap-1.5 px-3 py-1.5 text-xs font-medium text-white transition-colors" style="background:linear-gradient(135deg,#2563eb,#1d4ed8);">
					<Printer size={12} /> Print
				</button>
			</div>
			<div class="flex-1 flex justify-center py-6 px-4">
				<div bind:this={receiptRef} class="w-[80mm] bg-white shadow-lg px-5 py-6" style="font-family:Inter,'Segoe UI',Arial,sans-serif;font-size:10px;line-height:1.45;color:#111;">
					<header style="text-align:center;padding:8px 0 12px;border-bottom:1px solid #111;">
						<p style="font-size:19px;line-height:1.2;font-weight:800;letter-spacing:.2px;overflow-wrap:anywhere;">{shopInfo?.shop?.name || 'One Point POS'}</p>
						{#if shopInfo?.shop?.address || shopInfo?.shop?.town || shopInfo?.shop?.county}
							<p style="margin-top:4px;color:#111;font-size:9px;">{[shopInfo?.shop?.address, shopInfo?.shop?.town, shopInfo?.shop?.county].filter(Boolean).join(', ')}</p>
						{/if}
						{#if shopInfo?.shop?.phone || shopInfo?.shop?.email}
							<p style="margin-top:4px;color:#111;font-size:9px;">{shopInfo?.shop?.phone ?? ''}{shopInfo?.shop?.phone && shopInfo?.shop?.email ? ' · ' : ''}{shopInfo?.shop?.email ?? ''}</p>
						{/if}
						<p style="margin-top:9px;color:#111;font-size:9px;font-weight:700;letter-spacing:1.5px;text-transform:uppercase;">Sales receipt</p>
					</header>

					<section style="margin-top:10px;padding:8px 9px;background:#f4f4f4;font-size:9px;">
						<div style="display:flex;justify-content:space-between;gap:8px;padding:2px 0;"><span style="color:#111;">Receipt</span><strong>#{receiptId}</strong></div>
						<div style="display:flex;justify-content:space-between;gap:8px;padding:2px 0;"><span style="color:#111;">Date &amp; time</span><strong style="text-align:right;">{fmtDate(`${receiptDate}T12:00:00`)} · {fmtTime(sale.created_at)}</strong></div>
						<div style="display:flex;justify-content:space-between;gap:8px;padding:2px 0;"><span style="color:#111;">Served by</span><strong>{cashierName}</strong></div>
						{#if sale.customer_name}<div style="display:flex;justify-content:space-between;gap:8px;padding:2px 0;"><span style="color:#111;">Customer</span><strong>{sale.customer_name}</strong></div>{/if}
						{#if loyaltyPhone}<div style="display:flex;justify-content:space-between;gap:8px;padding:2px 0;"><span style="color:#111;">Phone</span><strong>{loyaltyPhone}</strong></div>{/if}
					</section>

					<table style="width:100%;border-collapse:collapse;margin-top:10px;">
						<thead>
							<tr style="border-bottom:1px solid #111;color:#111;font-size:9px;letter-spacing:.5px;text-transform:uppercase;">
								<th style="padding:4px 0;text-align:left;">Item</th>
								<th style="width:28px;padding:4px 0;text-align:center;">Qty</th>
								<th style="padding:4px 0;text-align:right;">Amount</th>
							</tr>
						</thead>
						<tbody>
							{#each lineItems as item}
								<tr style="border-bottom:1px solid #d4d4d4;">
									<td style="padding:6px 0;overflow-wrap:anywhere;">
										<strong style="display:block;font-size:10px;">{itemName(item)}</strong>
										<small style="display:block;margin-top:1px;color:#111;font-size:9px;">{item.quantity} × {fmt(item.unit_price)}</small>
									</td>
									<td style="padding:6px 0;text-align:center;vertical-align:top;">{item.quantity}</td>
									<td style="padding:6px 0;text-align:right;vertical-align:top;font-weight:600;">{fmt(item.total)}</td>
								</tr>
							{/each}
						</tbody>
					</table>

					<section style="padding:9px 0;border-bottom:1px solid #111;font-size:10px;">
						<div style="display:flex;justify-content:space-between;gap:8px;padding:2px 0;"><span>Subtotal</span><strong>{currency} {fmt(sale.subtotal)}</strong></div>
						{#if sale.discount > 0}<div style="display:flex;justify-content:space-between;gap:8px;padding:2px 0;"><span>Discount</span><strong>−{fmt(sale.discount)}</strong></div>{/if}
						{#if sale.tax > 0}<div style="display:flex;justify-content:space-between;gap:8px;padding:2px 0;"><span>Tax</span><strong>{currency} {fmt(sale.tax)}</strong></div>{/if}
						<div style="display:flex;justify-content:space-between;align-items:baseline;gap:6px;margin-top:7px;padding:9px;border-radius:2px;background:#111;color:#fff;font-size:11px;font-weight:700;">
							<span>Total paid</span><strong style="color:#fff;font-size:15px;">{currency} {fmt(sale.total)}</strong>
						</div>
					</section>

					<section style="padding:9px 0;border-bottom:1px solid #111;">
						<p style="color:#111;font-size:9px;letter-spacing:1px;text-transform:uppercase;">Payment method</p>
						<p style="margin:2px 0 4px;font-size:11px;font-weight:700;text-transform:capitalize;">{sale.payment_method}</p>
						{#if sale.payment_method === 'cash'}
							<div style="display:flex;justify-content:space-between;gap:8px;padding:2px 0;font-size:9px;"><span style="color:#111;">Tendered</span><strong>{currency} {fmt(amountTendered)}</strong></div>
							<div style="display:flex;justify-content:space-between;gap:8px;padding:2px 0;font-size:9px;"><span style="color:#111;">Change</span><strong>{currency} {fmt(change)}</strong></div>
						{/if}
					</section>

					<footer style="padding-top:10px;text-align:center;">
						<p style="font-size:11px;font-weight:700;">{footerMessage}</p>
						<p style="margin-top:4px;color:#111;font-size:9px;">Goods once sold are not returnable.</p>
						<p style="margin-top:9px;padding-top:7px;border-top:1px dashed #111;color:#111;font-size:9px;letter-spacing:.8px;">RECEIPT #{receiptId} · ONE POINT POS</p>
					</footer>
				</div>
			</div>
		</div>

	</div>
</div>

<style>
	@keyframes ring {
		0%   { box-shadow: 0 0 0 0 rgba(16,185,129,.5); }
		70%  { box-shadow: 0 0 0 12px rgba(16,185,129,0); }
		100% { box-shadow: 0 0 0 0 rgba(16,185,129,0); }
	}
	:global(.success-ring) {
		animation: ring 1.2s ease 0.1s 2;
	}
</style>
