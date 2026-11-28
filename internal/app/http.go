package app

import (
	"bytes"
	"context"
	"database/sql"
	"embed"
	"encoding/csv"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

//go:embed templates/*.html static/*
var content embed.FS

type App struct {
	Store      *Store
	Production bool
	templates  *template.Template
}
type Data struct {
	Page, Title, Subtitle, Error, Success, Key, LoginCSRF, Tab, From, To string
	User                                                                 User
	Status                                                               int
	Form                                                                 url.Values
	Products                                                             []Product
	Product                                                              Product
	Tenants                                                              []Tenant
	Movements                                                            []Movement
	Sales                                                                []Sale
	Sale                                                                 Sale
	Stats                                                                Stats
	Daily                                                                []Daily
	Top                                                                  []TopProduct
}

func New(db *sql.DB, production bool) (*App, error) {
	funcs := template.FuncMap{"money": money, "kind": kindName, "op": operationName, "payment": paymentName, "date": func(t time.Time) string { return t.In(Jakarta).Format("02 Jan 2006 · 15:04") }, "shortDate": func(t time.Time) string { return t.In(Jakarta).Format("02 Jan · 15:04") }, "mul": func(a, b int64) int64 { return a * b }, "sub": func(a, b int64) int64 { return a - b }, "val": func(v url.Values, k string) string { return v.Get(k) }, "icon": icon, "eqid": func(a int64, b string) bool { return strconv.FormatInt(a, 10) == b }}
	funcs["units"] = func() []string { return []string{"pack", "pcs", "porsi", "gram", "tusuk"} }
	funcs["reasons"] = func() []string {
		return []string{"Pemakaian pribadi", "Sampel / promosi", "Rusak / basi", "Hilang", "Lainnya"}
	}
	funcs["deref"] = func(n *int64) int64 {
		if n == nil {
			return 0
		}
		return *n
	}
	funcs["inc"] = func(n int) int { return n + 1 }
	t, e := template.New("app").Funcs(funcs).ParseFS(content, "templates/*.html")
	if e != nil {
		return nil, e
	}
	return &App{Store: &Store{db}, Production: production, templates: t}, nil
}
func (a *App) Handler() http.Handler {
	m := http.NewServeMux()
	assets, _ := fs.Sub(content, "static")
	m.Handle("GET /static/", http.StripPrefix("/static/", http.FileServerFS(assets)))
	m.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		ctx, c := context.WithTimeout(r.Context(), 2*time.Second)
		defer c()
		if e := a.Store.DB.PingContext(ctx); e != nil {
			http.Error(w, "not ready", 503)
			return
		}
		w.Write([]byte("ok"))
	})
	m.HandleFunc("GET /login", a.login)
	m.HandleFunc("POST /login", a.login)
	m.HandleFunc("GET /{$}", a.require("", a.home))
	m.HandleFunc("POST /logout", a.require("", a.logout))
	for _, method := range []string{"GET", "POST"} {
		m.HandleFunc(method+" /account", a.require("", a.account))
		m.HandleFunc(method+" /admin", a.require("superadmin", a.admin))
		m.HandleFunc(method+" /products/new", a.require("owner", a.productForm))
		m.HandleFunc(method+" /products/{id}/edit", a.require("owner", a.productForm))
		m.HandleFunc(method+" /stock/action", a.require("owner", a.stockAction))
		m.HandleFunc(method+" /sales/new", a.require("owner", a.saleForm))
		m.HandleFunc(method+" /testing", a.require("owner", a.testing))
	}
	m.HandleFunc("POST /admin/tenants/{id}/toggle", a.require("superadmin", a.toggle))
	m.HandleFunc("POST /admin/tenants/{id}/password", a.require("superadmin", a.resetPassword))
	m.HandleFunc("GET /dashboard", a.require("owner", a.dashboard))
	m.HandleFunc("GET /products", a.require("owner", a.products))
	m.HandleFunc("GET /stock", a.require("owner", a.stock))
	m.HandleFunc("GET /sales", a.require("owner", a.sales))
	m.HandleFunc("GET /sales/{id}", a.require("owner", a.saleDetail))
	m.HandleFunc("POST /sales/{id}/cancel", a.require("owner", a.cancelSale))
	m.HandleFunc("GET /reports", a.require("owner", a.reports))
	m.HandleFunc("GET /reports/export", a.require("owner", a.export))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				slog.Error("request panic", "path", r.URL.Path, "error", v)
				http.Error(w, "Terjadi kesalahan. Silakan coba kembali.", 500)
			}
		}()
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; font-src 'self'; connect-src 'self'; frame-ancestors 'none'; base-uri 'self'; form-action 'self'")
		w.Header().Set("Cache-Control", "no-store")
		m.ServeHTTP(w, r)
	})
}
func (a *App) render(w http.ResponseWriter, r *http.Request, d Data) {
	if d.Key == "" {
		d.Key = token()
	}
	if d.Form == nil {
		d.Form = url.Values{}
	}
	if d.Success == "" {
		d.Success = map[string]string{"saved": "Data berhasil disimpan.", "sale": "Penjualan berhasil dicatat.", "cancel": "Transaksi dibatalkan dan stok dikembalikan.", "password": "Password diperbarui. Silakan masuk kembali.", "reset": "Data uji coba berhasil direset.", "seed": "Data contoh berhasil ditambahkan."}[r.URL.Query().Get("ok")]
	}
	var b bytes.Buffer
	if e := a.templates.ExecuteTemplate(&b, "layout", d); e != nil {
		a.fail(w, r, e)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if d.Status > 0 {
		w.WriteHeader(d.Status)
	}
	w.Write(b.Bytes())
}
func (a *App) fail(w http.ResponseWriter, r *http.Request, e error) {
	slog.Error("request failed", "path", r.URL.Path, "error", e)
	http.Error(w, "Terjadi kesalahan saat memproses data. Silakan coba kembali.", 500)
}
func (a *App) formError(w http.ResponseWriter, r *http.Request, d Data, e error) {
	var v InputError
	if errors.As(e, &v) {
		d.Error = v.Message
		d.Status = 422
		d.Form = r.Form
		d.Key = r.FormValue("key")
		a.render(w, r, d)
		return
	}
	a.fail(w, r, e)
}
func redirect(w http.ResponseWriter, r *http.Request, path, code string) {
	http.Redirect(w, r, path+"?ok="+code, 303)
}
func id(r *http.Request) int64 { n, _ := strconv.ParseInt(r.PathValue("id"), 10, 64); return n }
func number(v url.Values, k string) (int64, error) {
	s := v.Get(k)
	if s == "" {
		return 0, nil
	}
	n, e := strconv.ParseInt(s, 10, 64)
	if e != nil {
		return 0, invalid("Isi angka bulat yang benar pada kolom " + k + ".")
	}
	return n, nil
}
func dateRange(r *http.Request) (time.Time, time.Time, error) {
	today := time.Now().In(Jakarta)
	def := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, Jakarta)
	from, to := def, today
	var e error
	if s := r.URL.Query().Get("from"); s != "" {
		from, e = time.ParseInLocation("2006-01-02", s, Jakarta)
		if e != nil {
			return from, to, invalid("Tanggal awal tidak valid.")
		}
	}
	if s := r.URL.Query().Get("to"); s != "" {
		to, e = time.ParseInLocation("2006-01-02", s, Jakarta)
		if e != nil {
			return from, to, invalid("Tanggal akhir tidak valid.")
		}
	}
	end := time.Date(to.Year(), to.Month(), to.Day(), 0, 0, 0, 0, Jakarta).AddDate(0, 0, 1)
	if !from.Before(end) || end.Sub(from) > 366*24*time.Hour {
		return from, end, invalid("Pilih rentang tanggal berurutan, maksimal satu tahun.")
	}
	return from, end, nil
}
func (a *App) dashboard(w http.ResponseWriter, r *http.Request, u User) {
	now := time.Now().In(Jakarta)
	from := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, Jakarta)
	d := Data{Page: "dashboard", Title: "Ringkasan usaha", Subtitle: "Lihat kabar usaha Anda hari ini.", User: u}
	var e error
	if d.Stats, e = a.Store.Stats(r.Context(), u.TenantID, from, from.AddDate(0, 0, 1)); e != nil {
		a.fail(w, r, e)
		return
	}
	if d.Products, e = a.Store.Products(r.Context(), u.TenantID); e != nil {
		a.fail(w, r, e)
		return
	}
	if d.Sales, e = a.Store.Sales(r.Context(), u.TenantID, from.AddDate(0, 0, -30), from.AddDate(0, 0, 1)); e != nil {
		a.fail(w, r, e)
		return
	}
	if len(d.Sales) > 5 {
		d.Sales = d.Sales[:5]
	}
	a.render(w, r, d)
}
func (a *App) admin(w http.ResponseWriter, r *http.Request, u User) {
	d := Data{Page: "admin", Title: "Kelola UMKM", Subtitle: "Daftarkan usaha dan kelola akses pengelolanya.", User: u}
	var e error
	if d.Tenants, e = a.Store.Tenants(r.Context()); e != nil {
		a.fail(w, r, e)
		return
	}
	if r.Method == "POST" {
		if e = a.Store.Register(r.Context(), r.FormValue("name"), r.FormValue("mode"), r.FormValue("owner"), r.FormValue("email"), r.FormValue("password")); e != nil {
			a.formError(w, r, d, e)
			return
		}
		redirect(w, r, "/admin", "saved")
		return
	}
	a.render(w, r, d)
}
func (a *App) toggle(w http.ResponseWriter, r *http.Request, u User) {
	if e := a.Store.ToggleTenant(r.Context(), id(r)); e != nil {
		a.formError(w, r, Data{Page: "message", Title: "Pengaturan UMKM", User: u}, e)
		return
	}
	redirect(w, r, "/admin", "saved")
}
func (a *App) resetPassword(w http.ResponseWriter, r *http.Request, u User) {
	if e := a.Store.ResetPassword(r.Context(), id(r), r.FormValue("password")); e != nil {
		a.formError(w, r, Data{Page: "message", Title: "Atur ulang password", User: u}, e)
		return
	}
	redirect(w, r, "/admin", "saved")
}
func (a *App) account(w http.ResponseWriter, r *http.Request, u User) {
	d := Data{Page: "account", Title: "Keamanan akun", Subtitle: "Kelola password untuk menjaga akses usaha Anda.", User: u}
	if r.Method == "POST" {
		if e := a.changePassword(r.Context(), u, r.FormValue("current"), r.FormValue("password"), r.FormValue("confirm")); e != nil {
			a.formError(w, r, d, e)
			return
		}
		a.cookie(w, a.cookieName(), "", "/", -1)
		redirect(w, r, "/login", "password")
		return
	}
	a.render(w, r, d)
}
func (a *App) products(w http.ResponseWriter, r *http.Request, u User) {
	ps, e := a.Store.Products(r.Context(), u.TenantID)
	if e != nil {
		a.fail(w, r, e)
		return
	}
	a.render(w, r, Data{Page: "products", Title: "Produk usaha", Subtitle: "Atur produk, satuan, dan harga jual Anda.", User: u, Products: ps})
}
func (a *App) productForm(w http.ResponseWriter, r *http.Request, u User) {
	d := Data{Page: "productForm", Title: "Tambah produk", User: u, Product: Product{Active: true, Minimum: 5, Kind: "frozen", Unit: "pack"}}
	pid := id(r)
	if pid > 0 {
		ps, e := a.Store.Products(r.Context(), u.TenantID)
		if e != nil {
			a.fail(w, r, e)
			return
		}
		found := false
		for _, p := range ps {
			if p.ID == pid {
				d.Product = p
				found = true
				break
			}
		}
		if !found {
			http.NotFound(w, r)
			return
		}
		d.Title = "Ubah produk"
	} else if r.PathValue("id") != "" {
		http.NotFound(w, r)
		return
	}
	if r.Method == "POST" {
		p := d.Product
		p.Name = r.FormValue("name")
		p.Kind = r.FormValue("kind")
		p.Unit = r.FormValue("unit")
		p.Active = r.FormValue("active") == "on"
		if r.FormValue("price") == "" || r.FormValue("minimum") == "" || r.FormValue("pack_size") == "" {
			a.formError(w, r, d, invalid("Lengkapi harga, isi pack, dan batas stok. Isi 0 jika tidak berlaku."))
			return
		}
		var e error
		for _, f := range []struct {
			k string
			n *int64
		}{{"price", &p.Price}, {"minimum", &p.Minimum}, {"pack_size", &p.PackSize}} {
			if *f.n, e = number(r.Form, f.k); e != nil {
				d.Product = p
				a.formError(w, r, d, e)
				return
			}
		}
		if e = a.Store.SaveProduct(r.Context(), u.TenantID, r.FormValue("key"), p); e != nil {
			d.Product = p
			a.formError(w, r, d, e)
			return
		}
		redirect(w, r, "/products", "saved")
		return
	}
	a.render(w, r, d)
}
func (a *App) stock(w http.ResponseWriter, r *http.Request, u User) {
	d := Data{Page: "stock", Title: "Stok barang", Subtitle: "Pantau stok frozen, produk matang, dan barang lainnya.", User: u}
	var e error
	if d.Products, e = a.Store.Products(r.Context(), u.TenantID); e != nil {
		a.fail(w, r, e)
		return
	}
	if d.Movements, e = a.Store.Movements(r.Context(), u.TenantID); e != nil {
		a.fail(w, r, e)
		return
	}
	a.render(w, r, d)
}
func (a *App) stockAction(w http.ResponseWriter, r *http.Request, u User) {
	kind := r.URL.Query().Get("type")
	if r.Method == "POST" {
		kind = r.FormValue("type")
	}
	titles := map[string]string{"receipt": "Catat barang masuk", "conversion": "Siapkan produk matang", "expense": "Pengeluaran stok", "opname": "Stok opname"}
	title, ok := titles[kind]
	if !ok {
		http.NotFound(w, r)
		return
	}
	d := Data{Page: "stockAction", Title: title, User: u, Tab: kind}
	var e error
	if d.Products, e = a.Store.Products(r.Context(), u.TenantID); e != nil {
		a.fail(w, r, e)
		return
	}
	if r.Method == "POST" {
		if r.FormValue("quantity") == "" {
			a.formError(w, r, d, invalid("Jumlah wajib diisi. Untuk stok opname yang habis, masukkan 0."))
			return
		}
		in := StockInput{Kind: kind, Key: r.FormValue("key"), Note: strings.TrimSpace(r.FormValue("note")), Reason: r.FormValue("reason")}
		for _, f := range []struct {
			k string
			n *int64
		}{{"product_id", &in.ProductID}, {"target_id", &in.TargetID}, {"quantity", &in.Quantity}, {"output", &in.Output}, {"unit_cost", &in.UnitCost}} {
			if *f.n, e = number(r.Form, f.k); e != nil {
				a.formError(w, r, d, e)
				return
			}
		}
		if e = a.Store.Stock(r.Context(), u.TenantID, in); e != nil {
			a.formError(w, r, d, e)
			return
		}
		redirect(w, r, "/stock", "saved")
		return
	}
	a.render(w, r, d)
}
func (a *App) saleForm(w http.ResponseWriter, r *http.Request, u User) {
	d := Data{Page: "saleForm", Title: "Catat penjualan", Subtitle: "Pilih produk yang terjual, lalu selesaikan pembayaran.", User: u}
	var e error
	if d.Products, e = a.Store.Products(r.Context(), u.TenantID); e != nil {
		a.fail(w, r, e)
		return
	}
	if r.Method == "POST" {
		paid, e := number(r.Form, "paid")
		if e != nil {
			a.formError(w, r, d, e)
			return
		}
		items := []SaleItem{}
		for k := range r.Form {
			if !strings.HasPrefix(k, "qty_") {
				continue
			}
			pid, err := strconv.ParseInt(strings.TrimPrefix(k, "qty_"), 10, 64)
			q, qe := number(r.Form, k)
			if err != nil || qe != nil || q < 0 {
				a.formError(w, r, d, invalid("Jumlah produk tidak valid."))
				return
			}
			if q > 0 {
				items = append(items, SaleItem{ProductID: pid, Quantity: q})
			}
		}
		if e = a.Store.Sell(r.Context(), u.TenantID, r.FormValue("key"), strings.TrimSpace(r.FormValue("customer")), r.FormValue("payment"), paid, items); e != nil {
			a.formError(w, r, d, e)
			return
		}
		var sid int64
		if e = a.Store.DB.QueryRowContext(r.Context(), `SELECT id FROM sales WHERE tenant_id=$1 AND operation_id=$2`, u.TenantID, r.FormValue("key")).Scan(&sid); e != nil {
			a.fail(w, r, e)
			return
		}
		redirect(w, r, fmt.Sprintf("/sales/%d", sid), "sale")
		return
	}
	a.render(w, r, d)
}
func (a *App) sales(w http.ResponseWriter, r *http.Request, u User) {
	from, to, e := dateRange(r)
	d := Data{Page: "sales", Title: "Riwayat penjualan", Subtitle: "Semua penjualan tercatat dan mudah ditemukan.", User: u, From: from.Format("2006-01-02"), To: to.AddDate(0, 0, -1).Format("2006-01-02")}
	if e != nil {
		a.formError(w, r, d, e)
		return
	}
	if d.Sales, e = a.Store.Sales(r.Context(), u.TenantID, from, to); e != nil {
		a.fail(w, r, e)
		return
	}
	a.render(w, r, d)
}
func (a *App) saleDetail(w http.ResponseWriter, r *http.Request, u User) {
	v, e := a.Store.Sale(r.Context(), u.TenantID, id(r))
	if e != nil {
		var input InputError
		if errors.As(e, &input) {
			http.NotFound(w, r)
		} else {
			a.fail(w, r, e)
		}
		return
	}
	a.render(w, r, Data{Page: "saleDetail", Title: "Detail penjualan", User: u, Sale: v})
}
func (a *App) cancelSale(w http.ResponseWriter, r *http.Request, u User) {
	v, e := a.Store.Sale(r.Context(), u.TenantID, id(r))
	if e != nil {
		http.NotFound(w, r)
		return
	}
	if r.FormValue("returned") != "on" {
		a.formError(w, r, Data{Page: "saleDetail", Title: "Detail penjualan", User: u, Sale: v}, invalid("Pastikan semua barang benar-benar kembali sebelum pembatalan."))
		return
	}
	if e = a.Store.Cancel(r.Context(), u.TenantID, id(r), r.FormValue("key"), strings.TrimSpace(r.FormValue("reason"))); e != nil {
		a.formError(w, r, Data{Page: "saleDetail", Title: "Detail penjualan", User: u, Sale: v}, e)
		return
	}
	redirect(w, r, fmt.Sprintf("/sales/%d", id(r)), "cancel")
}
func (a *App) reports(w http.ResponseWriter, r *http.Request, u User) {
	from, to, e := dateRange(r)
	d := Data{Page: "reports", Title: "Laporan usaha", Subtitle: "Ringkasan penjualan untuk membantu langkah berikutnya.", User: u, From: from.Format("2006-01-02"), To: to.AddDate(0, 0, -1).Format("2006-01-02")}
	if e != nil {
		a.formError(w, r, d, e)
		return
	}
	if d.Stats, e = a.Store.Stats(r.Context(), u.TenantID, from, to); e != nil {
		a.fail(w, r, e)
		return
	}
	if d.Daily, e = a.Store.Daily(r.Context(), u.TenantID, from, to); e != nil {
		a.fail(w, r, e)
		return
	}
	if d.Top, e = a.Store.Top(r.Context(), u.TenantID, from, to); e != nil {
		a.fail(w, r, e)
		return
	}
	a.render(w, r, d)
}
func (a *App) export(w http.ResponseWriter, r *http.Request, u User) {
	from, to, e := dateRange(r)
	if e != nil {
		http.Error(w, e.Error(), 400)
		return
	}
	rows, e := a.Store.DB.QueryContext(r.Context(), `SELECT id,created_at,customer,payment,status,total,paid FROM sales WHERE tenant_id=$1 AND created_at >= $2 AND created_at < $3 ORDER BY id`, u.TenantID, from, to)
	if e != nil {
		a.fail(w, r, e)
		return
	}
	defer rows.Close()
	var b bytes.Buffer
	c := csv.NewWriter(&b)
	c.Write([]string{"Nomor", "Tanggal WIB", "Pelanggan", "Pembayaran", "Status", "Total IDR", "Diterima IDR"})
	for rows.Next() {
		var v Sale
		if e = rows.Scan(&v.ID, &v.Created, &v.Customer, &v.Payment, &v.Status, &v.Total, &v.Paid); e != nil {
			a.fail(w, r, e)
			return
		}
		name := v.Customer
		if strings.HasPrefix(strings.TrimSpace(name), "=") || strings.HasPrefix(strings.TrimSpace(name), "+") || strings.HasPrefix(strings.TrimSpace(name), "-") || strings.HasPrefix(strings.TrimSpace(name), "@") {
			name = "'" + name
		}
		c.Write([]string{v.Invoice(), v.Created.In(Jakarta).Format("2006-01-02 15:04:05"), name, paymentName(v.Payment), v.Status, strconv.FormatInt(v.Total, 10), strconv.FormatInt(v.Paid, 10)})
	}
	if e = rows.Err(); e != nil {
		a.fail(w, r, e)
		return
	}
	c.Flush()
	if e = c.Error(); e != nil {
		a.fail(w, r, e)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="penjualan.csv"`)
	w.Write(b.Bytes())
}
func (a *App) testing(w http.ResponseWriter, r *http.Request, u User) {
	if u.Mode != "testing" {
		http.Error(w, "Fitur ini hanya tersedia untuk UMKM uji coba.", 403)
		return
	}
	d := Data{Page: "testing", Title: "Ruang uji coba", Subtitle: "Coba alur usaha dengan data terpisah dari UMKM operasional.", User: u}
	if r.Method == "POST" {
		if e := a.Store.TestData(r.Context(), u.TenantID, r.FormValue("key"), r.FormValue("action"), r.FormValue("confirmation")); e != nil {
			a.formError(w, r, d, e)
			return
		}
		code := "seed"
		if r.FormValue("action") == "reset" {
			code = "reset"
		}
		redirect(w, r, "/testing", code)
		return
	}
	a.render(w, r, d)
}
