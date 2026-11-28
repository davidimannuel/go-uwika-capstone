'use strict';

// Progressive enhancement: writes always use authenticated HTML forms.
const rupiah = value => 'Rp ' + new Intl.NumberFormat('id-ID').format(value);
const navigation = document.querySelector('#navigation');
const shade = document.querySelector('[data-menu-close]');
const menu = document.querySelector('[data-menu-toggle]');
function closeMenu() {
  navigation?.classList.remove('open');
  if (shade) shade.hidden = true;
  menu?.setAttribute('aria-expanded', 'false');
  document.body.classList.remove('menu-open');
}
menu?.addEventListener('click', () => {
  const open = !navigation.classList.contains('open');
  navigation.classList.toggle('open', open);
  shade.hidden = !open;
  menu.setAttribute('aria-expanded', String(open));
  document.body.classList.toggle('menu-open', open);
  if (open) navigation.querySelector('a')?.focus();
});
shade?.addEventListener('click', closeMenu);
document.addEventListener('keydown', event => {
  if (event.key === 'Tab' && navigation?.classList.contains('open')) {
    const controls = [...navigation.querySelectorAll('a,button')];
    const first = controls[0], last = controls[controls.length - 1];
    if (event.shiftKey && document.activeElement === first) { event.preventDefault(); last?.focus(); }
    else if (!event.shiftKey && document.activeElement === last) { event.preventDefault(); first?.focus(); }
  }
  if (event.key === 'Escape' && navigation?.classList.contains('open')) {
    closeMenu(); menu?.focus();
  }
});

document.querySelectorAll('[data-password]').forEach(button => {
  button.addEventListener('click', () => {
    const input = document.getElementById(button.dataset.password);
    const visible = input.type === 'password';
    input.type = visible ? 'text' : 'password';
    button.textContent = visible ? 'Sembunyikan' : 'Lihat';
    button.setAttribute('aria-label', visible ? 'Sembunyikan password' : 'Tampilkan password');
  });
});

document.querySelectorAll('[data-search]').forEach(input => {
  input.addEventListener('input', () => {
    const target = document.getElementById(input.dataset.search);
    if (!target) return;
    const query = input.value.trim().toLocaleLowerCase('id');
    let count = 0;
    target.querySelectorAll('[data-search-row]').forEach(row => {
      const match = row.dataset.searchRow.toLocaleLowerCase('id').includes(query);
      row.hidden = !match;
      if (match) count++;
    });
    const empty = document.querySelector('[data-search-empty="' + input.dataset.search + '"]');
    if (empty) empty.hidden = count > 0;
  });
});

const sale = document.querySelector('[data-sale-form]');
if (sale) {
  const cards = [...sale.querySelectorAll('[data-sale-product]')];
  const cart = sale.querySelector('[data-cart-items]');
  const payment = sale.querySelector('#payment');
  const paid = sale.querySelector('#paid');
  let manualPaid = paid.value !== '';
  const update = () => {
    let total = 0;
    const fragment = document.createDocumentFragment();
    cards.forEach(card => {
      const input = card.querySelector('input');
      const quantity = Number(input.value) || 0;
      card.classList.toggle('selected', quantity > 0);
      if (quantity <= 0) return;
      const subtotal = quantity * Number(card.dataset.price);
      total += subtotal;
      const row = document.createElement('div'); row.className = 'cart-line';
      const info = document.createElement('div');
      const title = document.createElement('strong'); title.textContent = card.dataset.name;
      const detail = document.createElement('small'); detail.textContent = quantity + ' ' + card.dataset.unit + ' × ' + rupiah(Number(card.dataset.price));
      info.append(title, detail);
      const amount = document.createElement('strong'); amount.textContent = rupiah(subtotal);
      row.append(info, amount); fragment.append(row);
    });
    if (total === 0) { const p = document.createElement('p'); p.className = 'cart-empty'; p.textContent = 'Produk yang dipilih akan muncul di sini.'; fragment.append(p); }
    cart.replaceChildren(fragment);
    sale.querySelector('[data-cart-total]').textContent = rupiah(total);
    const cash = payment.value === 'cash';
    sale.querySelector('[data-cash-field]').hidden = !cash;
    paid.required = cash;
    paid.min = String(cash ? total : 0);
    if (!manualPaid || !cash) paid.value = String(total);
    sale.querySelector('[data-change]').textContent = rupiah(Math.max(0, Number(paid.value) - total));
  };
  cards.forEach(card => {
    const input = card.querySelector('input');
    card.querySelectorAll('[data-quantity]').forEach(button => button.addEventListener('click', () => {
      input.value = String(Math.max(0, Math.min(Number(input.max), (Number(input.value) || 0) + Number(button.dataset.quantity))));
      update();
    }));
    input.addEventListener('input', update);
  });
  payment.addEventListener('change', update);
  paid.addEventListener('input', () => { manualPaid = true; update(); });
  update();
}

const stock = document.querySelector('[data-stock-form]');
if (stock) {
  const product = stock.querySelector('[data-stock-product]');
  const quantity = stock.querySelector('[data-stock-quantity]');
  const target = stock.querySelector('#target');
  const output = stock.querySelector('#output');
  const update = () => {
    const option = product.selectedOptions[0];
    const count = Number(quantity.value);
    const kind = stock.elements.type.value;
    const summary = stock.querySelector('[data-stock-summary]');
    if (!option?.value) { summary.textContent = 'Pilih produk dan isi jumlah untuk melihat ringkasannya.'; return; }
    const unit = option.dataset.unit;
    const balance = Number(option.dataset.stock);
    stock.querySelector('[data-stock-hint]').textContent = 'Stok tersedia: ' + balance + ' ' + unit;
    quantity.max = String(kind === 'expense' || kind === 'conversion' ? Math.min(balance, 1000000) : 1000000);
    const valid = quantity.value !== '' && Number.isInteger(count) && count >= 0;
    if (!valid) { summary.textContent = 'Isi jumlah untuk melihat perubahan stok.'; return; }
    if (kind === 'conversion') {
      const resultUnit = target.selectedOptions[0]?.dataset.unit;
      summary.textContent = 'Frozen berkurang ' + count + ' ' + unit + (resultUnit && output.value ? '. Matang bertambah ' + output.value + ' ' + resultUnit + '.' : '. Pilih produk dan isi jumlah hasil matang.');
    } else if (kind === 'opname') {
      const diff = count - balance;
      summary.textContent = 'Stok sistem ' + balance + ' ' + unit + ' → stok fisik ' + count + ' ' + unit + '. Selisih ' + (diff > 0 ? '+' : '') + diff + ' ' + unit + '.';
    } else {
      const next = kind === 'receipt' ? balance + count : balance - count;
      summary.textContent = 'Stok ' + (kind === 'receipt' ? 'bertambah' : 'berkurang') + ' ' + count + ' ' + unit + '. Saldo setelah pencatatan: ' + next + ' ' + unit + '.';
    }
  };
  [product, quantity, target, output].filter(Boolean).forEach(input => input.addEventListener('input', update));
  update();
}

document.querySelectorAll('form[data-submit]').forEach(form => {
  form.addEventListener('submit', event => {
    if (form.dataset.submitting === 'true') { event.preventDefault(); return; }
    if (form.dataset.confirm && !window.confirm(form.dataset.confirm)) { event.preventDefault(); return; }
    if (form.dataset.saleForm !== undefined && ![...form.querySelectorAll('[data-sale-product] input')].some(input => Number(input.value) > 0)) {
      event.preventDefault(); window.alert('Pilih setidaknya satu produk sebelum menyimpan penjualan.'); return;
    }
    form.dataset.submitting = 'true';
    form.querySelectorAll('button[type="submit"]').forEach(button => {
      button.disabled = true; button.textContent = 'Menyimpan…';
    });
  });
});
window.addEventListener('pageshow', event => { if (event.persisted) window.location.reload(); });
document.querySelector('[data-error]')?.focus();
