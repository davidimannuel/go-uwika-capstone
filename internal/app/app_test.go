package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/nurasacorner/operasional/migrations"
)

func TestTemplatesAndValidation(t *testing.T) {
	if _, e := New(nil, false); e != nil {
		t.Fatal(e)
	}
	for _, p := range []Product{{Name: "A", Kind: "frozen", Unit: "pack"}, {Name: "Bakso", Kind: "invalid", Unit: "pack"}, {Name: "Bakso", Kind: "frozen", Unit: "bad"}, {Name: "Bakso", Kind: "frozen", Unit: "pack", Price: -1}} {
		if validateProduct(p) == nil {
			t.Fatalf("accepted invalid product: %+v", p)
		}
	}
}

func testStore(t *testing.T) *Store {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set; use a dedicated database ending in _test")
	}
	cfg, e := pgx.ParseConfig(dsn)
	if e != nil {
		t.Fatal(e)
	}
	if !strings.HasSuffix(cfg.Database, "_test") {
		t.Fatal("refusing integration test: database name must end in _test")
	}
	admin := sql.OpenDB(stdlib.GetConnector(*cfg))
	t.Cleanup(func() { admin.Close() })
	schema := "test_" + token()
	if _, e = admin.Exec(`CREATE SCHEMA ` + schema); e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() {
		if _, e := admin.Exec(`DROP SCHEMA ` + schema + ` CASCADE`); e != nil {
			t.Error(e)
		}
	})
	cfg.RuntimeParams["search_path"] = schema
	db := sql.OpenDB(stdlib.GetConnector(*cfg))
	db.SetMaxOpenConns(12)
	t.Cleanup(func() { db.Close() })
	if e = migrations.Run(context.Background(), db); e != nil {
		t.Fatal(e)
	}
	return &Store{db}
}
func tenant(t *testing.T, s *Store, name string) int64 {
	t.Helper()
	if e := s.Register(context.Background(), name, "Pengelola "+name, strings.ToLower(strings.ReplaceAll(name, " ", ""))+"@example.test", "password-test-1234"); e != nil {
		t.Fatal(e)
	}
	var id int64
	if e := s.DB.QueryRow(`SELECT id FROM tenants WHERE name=$1`, name).Scan(&id); e != nil {
		t.Fatal(e)
	}
	return id
}
func product(t *testing.T, s *Store, tid int64, name, kind, unit string, price int64) Product {
	t.Helper()
	p := Product{Name: name, Kind: kind, Unit: unit, Price: price, Minimum: 5, Active: true}
	if e := s.SaveProduct(context.Background(), tid, token(), p); e != nil {
		t.Fatal(e)
	}
	ps, e := s.Products(context.Background(), tid)
	if e != nil {
		t.Fatal(e)
	}
	for _, v := range ps {
		if v.Name == name && v.Kind == kind {
			return v
		}
	}
	t.Fatal("product not found")
	return p
}
func addStock(t *testing.T, s *Store, tid int64, p Product, q int64) {
	t.Helper()
	if e := s.Stock(context.Background(), tid, StockInput{Kind: "receipt", Key: token(), ProductID: p.ID, Quantity: q}); e != nil {
		t.Fatal(e)
	}
}
func stockOf(t *testing.T, s *Store, tid, pid int64) int64 {
	t.Helper()
	var n int64
	if e := s.DB.QueryRow(`SELECT stock FROM products WHERE tenant_id=$1 AND id=$2`, tid, pid).Scan(&n); e != nil {
		t.Fatal(e)
	}
	return n
}
func assertStock(t *testing.T, s *Store, tid, pid, want int64) {
	t.Helper()
	if n := stockOf(t, s, tid, pid); n != want {
		t.Fatalf("product %d: stock %d, want %d", pid, n, want)
	}
}
func assertInput(t *testing.T, e error) {
	t.Helper()
	var input InputError
	if !errors.As(e, &input) {
		t.Fatalf("want input error, got %v", e)
	}
}

func TestOperationalFlow(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	tid := tenant(t, s, "Nurasa")
	f := product(t, s, tid, "Pentol isi 25", "frozen", "pack", 32000)
	c := product(t, s, tid, "Pentol Matang", "cooked", "pcs", 2000)
	addStock(t, s, tid, f, 10)
	if e := s.Stock(ctx, tid, StockInput{Kind: "conversion", Key: token(), ProductID: f.ID, TargetID: c.ID, Quantity: 2, Output: 50}); e != nil {
		t.Fatal(e)
	}
	key := token()
	if e := s.Sell(ctx, tid, key, "Pelanggan", "cash", 60000, []SaleItem{{ProductID: c.ID, Quantity: 30}}); e != nil {
		t.Fatal(e)
	}
	if e := s.Sell(ctx, tid, key, "Pelanggan", "cash", 60000, []SaleItem{{ProductID: c.ID, Quantity: 30}}); e != nil {
		t.Fatal(e)
	}
	if e := s.Stock(ctx, tid, StockInput{Kind: "expense", Key: token(), ProductID: c.ID, Quantity: 5, Reason: "Pemakaian pribadi", Note: "Konsumsi keluarga"}); e != nil {
		t.Fatal(e)
	}
	assertStock(t, s, tid, f.ID, 8)
	assertStock(t, s, tid, c.ID, 15)
	from := time.Now().Add(-time.Hour)
	to := time.Now().Add(time.Hour)
	stats, e := s.Stats(ctx, tid, from, to)
	if e != nil || stats.Revenue != 60000 || stats.Count != 1 {
		t.Fatalf("stats %+v, %v", stats, e)
	}
	saleList, e := s.Sales(ctx, tid, from, to)
	if e != nil || len(saleList) != 1 {
		t.Fatalf("sales %v, %v", saleList, e)
	}
	sid := saleList[0].ID
	if _, e = s.DB.Exec(`UPDATE products SET price=5000 WHERE tenant_id=$1 AND id=$2`, tid, c.ID); e != nil {
		t.Fatal(e)
	}
	v, e := s.Sale(ctx, tid, sid)
	if e != nil || v.Items[0].Price != 2000 {
		t.Fatalf("price snapshot lost: %+v %v", v, e)
	}
	if e = s.Cancel(ctx, tid, sid, token(), "Salah catat, barang belum diserahkan"); e != nil {
		t.Fatal(e)
	}
	assertStock(t, s, tid, c.ID, 45)
	assertInput(t, s.Cancel(ctx, tid, sid, token(), "Mencoba dua kali"))
	assertStock(t, s, tid, c.ID, 45)
	stats, e = s.Stats(ctx, tid, from, to)
	if e != nil || stats.Revenue != 0 || stats.Cancelled != 1 {
		t.Fatalf("cancel stats %+v %v", stats, e)
	}
	if e = s.Stock(ctx, tid, StockInput{Kind: "opname", Key: token(), ProductID: c.ID, Quantity: 0, Note: "Stok fisik sudah habis"}); e != nil {
		t.Fatal(e)
	}
	assertStock(t, s, tid, c.ID, 0)
	movements, e := s.Movements(ctx, tid)
	if e != nil || len(movements) != 7 {
		t.Fatalf("ledger entries %d %v", len(movements), e)
	}
}

func TestTenantIsolationAndRollback(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	a := tenant(t, s, "Usaha A")
	b := tenant(t, s, "Usaha B")
	pa := product(t, s, a, "Frozen A", "frozen", "pack", 10000)
	pb := product(t, s, b, "Matang B", "cooked", "pcs", 2000)
	addStock(t, s, a, pa, 10)
	addStock(t, s, b, pb, 20)
	assertInput(t, s.Sell(ctx, a, token(), "", "qris", 0, []SaleItem{{ProductID: pb.ID, Quantity: 2}}))
	assertInput(t, s.Stock(ctx, a, StockInput{Kind: "receipt", Key: token(), ProductID: pb.ID, Quantity: 2}))
	assertInput(t, s.Stock(ctx, a, StockInput{Kind: "conversion", Key: token(), ProductID: pa.ID, TargetID: pb.ID, Quantity: 2, Output: 50}))
	assertStock(t, s, a, pa.ID, 10)
	assertStock(t, s, b, pb.ID, 20)
	if e := s.Sell(ctx, b, token(), "", "qris", 0, []SaleItem{{ProductID: pb.ID, Quantity: 1}}); e != nil {
		t.Fatal(e)
	}
	var sid int64
	s.DB.QueryRow(`SELECT id FROM sales WHERE tenant_id=$1`, b).Scan(&sid)
	assertInput(t, s.Cancel(ctx, a, sid, token(), "Cross tenant"))
	if _, e := s.Sale(ctx, a, sid); e == nil {
		t.Fatal("cross-tenant sale leaked")
	}
	// Real database foreign keys reject a relationship across tenants too.
	key := token()
	if _, e := s.DB.Exec(`INSERT INTO operations(id,tenant_id,kind) VALUES($1,$2,'receipt')`, key, a); e != nil {
		t.Fatal(e)
	}
	if _, e := s.DB.Exec(`INSERT INTO stock_movements(tenant_id,operation_id,product_id,delta,balance) VALUES($1,$2,$3,1,1)`, a, key, pb.ID); e == nil {
		t.Fatal("cross-tenant foreign key accepted")
	}
	c := product(t, s, a, "Matang A", "cooked", "pcs", 1000)
	addStock(t, s, a, c, 1)
	assertInput(t, s.Sell(ctx, a, token(), "", "cash", 100000, []SaleItem{{ProductID: pa.ID, Quantity: 1}, {ProductID: c.ID, Quantity: 2}}))
	assertStock(t, s, a, pa.ID, 10)
	assertInput(t, s.Stock(ctx, a, StockInput{Kind: "conversion", Key: token(), ProductID: pa.ID, TargetID: c.ID, Quantity: 11, Output: 50}))
	assertStock(t, s, a, c.ID, 1)
	var failedSales int
	s.DB.QueryRow(`SELECT count(*) FROM sales WHERE tenant_id=$1`, a).Scan(&failedSales)
	if failedSales != 0 {
		t.Fatal("failed sale persisted")
	}
}

func TestConcurrentSalesAndIdempotency(t *testing.T) {
	s := testStore(t)
	tid := tenant(t, s, "Concurrent")
	p := product(t, s, tid, "Pentol", "cooked", "pcs", 2000)
	addStock(t, s, tid, p, 5)
	var mu sync.Mutex
	success := 0
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			e := s.Sell(context.Background(), tid, token(), "", "qris", 0, []SaleItem{{ProductID: p.ID, Quantity: 1}})
			mu.Lock()
			defer mu.Unlock()
			if e == nil {
				success++
			} else {
				assertInput(t, e)
			}
		}()
	}
	wg.Wait()
	if success != 5 {
		t.Fatalf("got %d successful sales, want 5", success)
	}
	assertStock(t, s, tid, p.ID, 0)
	addStock(t, s, tid, p, 5)
	key := token()
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if e := s.Sell(context.Background(), tid, key, "", "transfer", 0, []SaleItem{{ProductID: p.ID, Quantity: 1}}); e != nil {
				t.Error(e)
			}
		}()
	}
	wg.Wait()
	assertStock(t, s, tid, p.ID, 4)
	var count int
	s.DB.QueryRow(`SELECT count(*) FROM sales WHERE tenant_id=$1`, tid).Scan(&count)
	if count != 6 {
		t.Fatalf("duplicate sales persisted: %d", count)
	}
}

func TestSeedPreparationGuard(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	prepared := tenant(t, s, "Nurasa Siap")
	empty := tenant(t, s, "Nurasa Contoh")
	p := product(t, s, prepared, "Barang tersedia", "frozen", "pack", 13000)
	addStock(t, s, prepared, p, 15)
	assertInput(t, s.SeedDemo(ctx, prepared, "Nurasa Siap"))
	assertInput(t, s.SeedDemo(ctx, empty, "Nama berbeda"))
	if e := s.SeedDemo(ctx, empty, "Nurasa Contoh"); e != nil {
		t.Fatal(e)
	}
	ps, e := s.Products(ctx, empty)
	if e != nil || len(ps) != 6 {
		t.Fatalf("initial products: %d %v", len(ps), e)
	}
	assertInput(t, s.SeedDemo(ctx, empty, "Nurasa Contoh"))
	assertStock(t, s, prepared, p.ID, 15)
	movements, e := s.Movements(ctx, empty)
	if e != nil || len(movements) != 6 {
		t.Fatalf("opening ledger: %d %v", len(movements), e)
	}
	for _, m := range movements {
		if operationName(m.Kind) != "Stok awal" || m.Note != "Persediaan awal" {
			t.Fatal("initial data should use ordinary stock labels")
		}
	}
}

func TestMigrationPreservesExistingUMKM(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	first := tenant(t, s, "Usaha Pertama")
	second := tenant(t, s, "Usaha Kedua")
	p := product(t, s, first, "Produk tersimpan", "cooked", "pcs", 2000)
	addStock(t, s, first, p, 10)
	if e := s.Sell(ctx, first, token(), "Pelanggan", "qris", 0, []SaleItem{{ProductID: p.ID, Quantity: 2}}); e != nil {
		t.Fatal(e)
	}
	cookie, _ := session(t, s, first, false)
	// Reconstruct legacy metadata, then apply both compatibility migrations.
	if _, e := s.DB.Exec(`ALTER TABLE tenants ADD COLUMN mode text NOT NULL DEFAULT 'live' CHECK (mode IN ('testing','live'))`); e != nil {
		t.Fatal(e)
	}
	if _, e := s.DB.Exec(`UPDATE tenants SET mode='testing' WHERE id=$1`, first); e != nil {
		t.Fatal(e)
	}
	if _, e := s.DB.Exec(`ALTER TABLE users ADD COLUMN must_change_password boolean NOT NULL DEFAULT true`); e != nil {
		t.Fatal(e)
	}
	var oldHash string
	if e := s.DB.QueryRow(`SELECT password_hash FROM users WHERE tenant_id=$1`, first).Scan(&oldHash); e != nil {
		t.Fatal(e)
	}
	if _, e := s.DB.Exec(`DELETE FROM schema_migrations WHERE name IN ('002_unify_umkm_flow.sql','003_optional_password_change.sql')`); e != nil {
		t.Fatal(e)
	}
	if e := migrations.Run(ctx, s.DB); e != nil {
		t.Fatal(e)
	}
	if e := migrations.Run(ctx, s.DB); e != nil {
		t.Fatalf("migration should be repeatable: %v", e)
	}
	var hasMode bool
	if e := s.DB.QueryRow(`SELECT EXISTS(SELECT FROM information_schema.columns WHERE table_schema=current_schema() AND table_name='tenants' AND column_name='mode')`).Scan(&hasMode); e != nil || hasMode {
		t.Fatalf("legacy classification still present: %v", e)
	}
	var hasPasswordFlag bool
	if e := s.DB.QueryRow(`SELECT EXISTS(SELECT FROM information_schema.columns WHERE table_schema=current_schema() AND table_name='users' AND column_name='must_change_password')`).Scan(&hasPasswordFlag); e != nil || hasPasswordFlag {
		t.Fatalf("legacy password requirement still present: %v", e)
	}
	var preservedHash string
	if e := s.DB.QueryRow(`SELECT password_hash FROM users WHERE tenant_id=$1`, first).Scan(&preservedHash); e != nil || preservedHash != oldHash {
		t.Fatalf("password changed during migration: %v", e)
	}
	list, e := s.Tenants(ctx)
	if e != nil || len(list) != 2 {
		t.Fatalf("tenant data changed: %v %v", list, e)
	}
	assertStock(t, s, first, p.ID, 8)
	stats, e := s.Stats(ctx, first, time.Now().Add(-time.Hour), time.Now().Add(time.Hour))
	if e != nil || stats.Count != 1 || stats.Revenue != 4000 {
		t.Fatalf("sales changed during migration: %+v %v", stats, e)
	}
	ps, e := s.Products(ctx, second)
	if e != nil || len(ps) != 0 {
		t.Fatal("tenant isolation changed")
	}
	a, e := New(s.DB, false)
	if e != nil {
		t.Fatal(e)
	}
	if w := request(a.Handler(), "GET", "/dashboard", nil, cookie); w.Code != 200 {
		t.Fatalf("existing session invalid after migration: %d", w.Code)
	}
}

func session(t *testing.T, s *Store, tid int64, super bool) (*http.Cookie, string) {
	t.Helper()
	var uid int64
	q := `SELECT id FROM users WHERE tenant_id=$1`
	args := []any{tid}
	if super {
		q = `SELECT id FROM users WHERE role='superadmin'`
		args = nil
	}
	if e := s.DB.QueryRow(q, args...).Scan(&uid); e != nil {
		t.Fatal(e)
	}
	raw, csrf := token(), token()
	if _, e := s.DB.Exec(`INSERT INTO sessions(token_hash,user_id,csrf,expires_at) VALUES($1,$2,$3,now()+interval '1 hour')`, digest(raw), uid, csrf); e != nil {
		t.Fatal(e)
	}
	return &http.Cookie{Name: "nurasa_session", Value: raw}, csrf
}
func request(h http.Handler, method, path string, form url.Values, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	r := httptest.NewRequest(method, path, body)
	if form != nil {
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	for _, c := range cookies {
		r.AddCookie(c)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestHTTPRolesFormsAndSessions(t *testing.T) {
	s := testStore(t)
	if e := s.Bootstrap(context.Background(), "admin@example.test", "superadmin-test-123"); e != nil {
		t.Fatal(e)
	}
	tid := tenant(t, s, "HTTP Test")
	other := tenant(t, s, "HTTP Other")
	if e := s.SeedDemo(context.Background(), tid, "HTTP Test"); e != nil {
		t.Fatal(e)
	}
	a, e := New(s.DB, false)
	if e != nil {
		t.Fatal(e)
	}
	h := a.Handler()
	owner, csrf := session(t, s, tid, false)
	super, adminCSRF := session(t, s, 0, true)
	for _, path := range []string{"/dashboard", "/products", "/products/new", "/stock", "/stock/action?type=receipt", "/stock/action?type=conversion", "/stock/action?type=expense", "/stock/action?type=opname", "/sales", "/sales/new", "/reports", "/reports/export", "/account"} {
		t.Run(path, func(t *testing.T) {
			w := request(h, "GET", path, nil, owner)
			if w.Code != 200 {
				t.Fatalf("%s: %d %s", path, w.Code, w.Body.String())
			}
		})
	}
	for _, path := range []string{"/dashboard", "/products", "/stock", "/sales", "/reports"} {
		if w := request(h, "GET", path, nil, super); w.Code != 403 {
			t.Fatalf("superadmin accessed business route %s: %d", path, w.Code)
		}
	}
	if w := request(h, "GET", "/admin", nil, owner); w.Code != 403 {
		t.Fatal("owner accessed admin")
	}
	if w := request(h, "GET", "/admin", nil, super); w.Code != 200 {
		t.Fatalf("admin render failed: %s", w.Body.String())
	}
	registration := url.Values{"csrf": {adminCSRF}, "name": {"UMKM Tanpa Jenis"}, "owner": {"Pengelola Baru"}, "email": {"baru@example.test"}, "password": {"password-baru-1234"}}
	if w := request(h, "POST", "/admin", registration, super); w.Code != 303 {
		t.Fatalf("registration without classification failed: %d %s", w.Code, w.Body.String())
	}
	var registered int
	if e := s.DB.QueryRow(`SELECT count(*) FROM tenants t JOIN users u ON u.tenant_id=t.id WHERE t.name=$1 AND u.email=$2`, "UMKM Tanpa Jenis", "baru@example.test").Scan(&registered); e != nil || registered != 1 {
		t.Fatalf("registration did not create tenant and owner: %d %v", registered, e)
	}
	if w := request(h, "POST", "/stock/action", url.Values{"type": {"receipt"}, "product_id": {"1"}, "quantity": {"1"}, "key": {token()}}, owner); w.Code != 403 {
		t.Fatal("missing CSRF accepted")
	}
	psBefore, _ := s.Products(context.Background(), tid)
	first := psBefore[0]
	emptyOpname := url.Values{"csrf": {csrf}, "type": {"opname"}, "product_id": {fmt.Sprint(first.ID)}, "note": {"Jumlah belum diisi"}, "key": {token()}}
	if w := request(h, "POST", "/stock/action", emptyOpname, owner); w.Code != 422 {
		t.Fatalf("empty opname quantity accepted: %d", w.Code)
	}
	assertStock(t, s, tid, first.ID, first.Stock)
	if w := request(h, "GET", "/products/999999/edit", nil, owner); w.Code != 404 {
		t.Fatal("unknown product should return 404")
	}
	ps, _ := s.Products(context.Background(), tid)
	p := ps[0]
	bad := url.Values{"csrf": {csrf}, "type": {"expense"}, "product_id": {fmt.Sprint(p.ID)}, "quantity": {"1000"}, "reason": {"Pemakaian pribadi"}, "note": {"Tetap ada saat gagal"}, "key": {token()}}
	if w := request(h, "POST", "/stock/action", bad, owner); w.Code != 422 || !strings.Contains(w.Body.String(), "Tetap ada saat gagal") {
		t.Fatalf("form values lost: %d %s", w.Code, w.Body.String())
	}
	// Removed seed/reset routes are unavailable to every account, including a crafted request.
	otherCookie, otherCSRF := session(t, s, other, false)
	for _, cookie := range []*http.Cookie{owner, super, otherCookie} {
		for _, method := range []string{"GET", "POST"} {
			if w := request(h, method, "/testing", url.Values{"csrf": {otherCSRF}, "action": {"reset"}}, cookie); w.Code != 404 {
				t.Fatalf("retired route still reachable: %s %d", method, w.Code)
			}
		}
	}
	for _, cookie := range []*http.Cookie{owner, super, otherCookie} {
		path := "/dashboard"
		if cookie == super {
			path = "/admin"
		}
		body := request(h, "GET", path, nil, cookie).Body.String()
		for _, forbidden := range []string{"Mode uji coba", "Ruang uji coba", "UMKM operasional", "Jenis UMKM", "name=\"mode\"", "Isi data contoh"} {
			if strings.Contains(body, forbidden) {
				t.Fatalf("technical classification leaked to UI: %s", forbidden)
			}
		}
	}
	var w *httptest.ResponseRecorder

	// Disabling access immediately invalidates the existing database-backed session.
	w = request(h, "POST", fmt.Sprintf("/admin/tenants/%d/toggle", tid), url.Values{"csrf": {adminCSRF}}, super)
	if w.Code != 303 {
		t.Fatalf("toggle failed: %d %s", w.Code, w.Body.String())
	}
	if w = request(h, "GET", "/dashboard", nil, owner); w.Code != 303 || w.Header().Get("Location") != "/login" {
		t.Fatal("disabled tenant kept access")
	}
}

func TestLoginAndPasswordLifecycle(t *testing.T) {
	s := testStore(t)
	tid := tenant(t, s, "Login User")
	a, _ := New(s.DB, false)
	h := a.Handler()
	login := func(password string) *http.Cookie {
		t.Helper()
		w := request(h, "GET", "/login", nil)
		if w.Code != 200 {
			t.Fatalf("login page %d", w.Code)
		}
		var csrfCookie *http.Cookie
		for _, c := range w.Result().Cookies() {
			if c.Name == "nurasa_login" {
				csrfCookie = c
			}
		}
		if csrfCookie == nil {
			t.Fatal("missing login CSRF cookie")
		}
		form := url.Values{"csrf": {csrfCookie.Value}, "email": {"loginuser@example.test"}, "password": {password}}
		w = request(h, "POST", "/login", form, csrfCookie)
		if w.Code != 303 {
			t.Fatalf("login failed %d %s", w.Code, w.Body.String())
		}
		for _, c := range w.Result().Cookies() {
			if c.Name == "nurasa_session" {
				return c
			}
		}
		t.Fatal("missing auth cookie")
		return nil
	}
	auth := login("password-test-1234")
	for _, path := range []string{"/dashboard", "/products", "/guide", "/account"} {
		if w := request(h, "GET", path, nil, auth); w.Code != 200 {
			t.Fatalf("new owner cannot directly access %s: %d", path, w.Code)
		}
	}
	if w := request(h, "GET", "/", nil, auth); w.Header().Get("Location") != "/dashboard" {
		t.Fatal("new owner should go to dashboard")
	}
	var csrf string
	if e := s.DB.QueryRow(`SELECT csrf FROM sessions WHERE token_hash=$1`, digest(auth.Value)).Scan(&csrf); e != nil {
		t.Fatal(e)
	}
	form := url.Values{"csrf": {csrf}, "current": {"wrong"}, "password": {"new-password-1234"}, "confirm": {"new-password-1234"}}
	if w := request(h, "POST", "/account", form, auth); w.Code != 422 {
		t.Fatalf("wrong current password accepted: %d", w.Code)
	}
	form.Set("current", "password-test-1234")
	if w := request(h, "POST", "/account", form, auth); w.Code != 303 {
		t.Fatalf("optional password change failed: %d %s", w.Code, w.Body.String())
	}
	if w := request(h, "GET", "/dashboard", nil, auth); w.Header().Get("Location") != "/login" {
		t.Fatal("old session not revoked")
	}
	changed := login("new-password-1234")
	if w := request(h, "GET", "/dashboard", nil, changed); w.Code != 200 {
		t.Fatal("changed password cannot access dashboard")
	}
	if e := s.ResetPassword(context.Background(), tid, "reset-password-1234"); e != nil {
		t.Fatal(e)
	}
	if w := request(h, "GET", "/dashboard", nil, changed); w.Header().Get("Location") != "/login" {
		t.Fatal("admin reset did not revoke session")
	}
	reset := login("reset-password-1234")
	if w := request(h, "GET", "/dashboard", nil, reset); w.Code != 200 {
		t.Fatalf("admin reset still forces password change: %d", w.Code)
	}
}
