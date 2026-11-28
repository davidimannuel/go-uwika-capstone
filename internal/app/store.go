package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"golang.org/x/crypto/bcrypt"
)

type Store struct{ DB *sql.DB }

func cleanDBError(err error) error {
	var p *pgconn.PgError
	if errors.As(err, &p) {
		switch p.Code {
		case "23505":
			return invalid("Data sudah terdaftar. Gunakan nama atau email yang berbeda.")
		case "23503":
			return invalid("Data terkait tidak tersedia untuk UMKM ini.")
		case "23514", "22003":
			return invalid("Nilai tidak valid atau melewati batas yang diizinkan.")
		}
	}
	return err
}
func (s *Store) Bootstrap(ctx context.Context, email, password string) error {
	var exists bool
	if e := s.DB.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM users WHERE role='superadmin')`).Scan(&exists); e != nil {
		return e
	}
	if exists {
		return nil
	}
	if len(password) < 12 || len(password) > 72 {
		return fmt.Errorf("ADMIN_PASSWORD harus 12–72 byte untuk pembuatan super admin pertama")
	}
	if !strings.Contains(email, "@") {
		return fmt.Errorf("ADMIN_EMAIL wajib diisi")
	}
	hash, e := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if e != nil {
		return e
	}
	_, e = s.DB.ExecContext(ctx, `INSERT INTO users(name,email,password_hash,role,must_change_password) VALUES('Super Admin',$1,$2,'superadmin',false) ON CONFLICT DO NOTHING`, strings.ToLower(strings.TrimSpace(email)), string(hash))
	return e
}
func (s *Store) Tenants(ctx context.Context) ([]Tenant, error) {
	rows, e := s.DB.QueryContext(ctx, `SELECT t.id,t.name,t.mode,t.active,t.created_at,u.email,u.name FROM tenants t JOIN users u ON u.tenant_id=t.id ORDER BY t.id DESC`)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []Tenant{}
	for rows.Next() {
		var t Tenant
		if e = rows.Scan(&t.ID, &t.Name, &t.Mode, &t.Active, &t.Created, &t.Email, &t.Owner); e != nil {
			return nil, e
		}
		out = append(out, t)
	}
	return out, rows.Err()
}
func (s *Store) Register(ctx context.Context, name, mode, owner, email, password string) error {
	name = strings.TrimSpace(name)
	owner = strings.TrimSpace(owner)
	email = strings.ToLower(strings.TrimSpace(email))
	if len([]rune(name)) < 2 || len([]rune(name)) > 120 || len(owner) < 2 || len(owner) > 120 || len(email) > 254 || !strings.Contains(email, "@") {
		return invalid("Lengkapi nama UMKM, nama pengelola, dan email yang benar.")
	}
	if mode != "testing" && mode != "live" {
		return invalid("Pilih jenis UMKM.")
	}
	if len(password) < 12 || len(password) > 72 {
		return invalid("Password awal harus 12–72 byte.")
	}
	h, e := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if e != nil {
		return e
	}
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	var id int64
	if e = tx.QueryRowContext(ctx, `INSERT INTO tenants(name,mode) VALUES($1,$2) RETURNING id`, name, mode).Scan(&id); e != nil {
		return cleanDBError(e)
	}
	if _, e = tx.ExecContext(ctx, `INSERT INTO users(tenant_id,name,email,password_hash,role) VALUES($1,$2,$3,$4,'owner')`, id, owner, email, string(h)); e != nil {
		return cleanDBError(e)
	}
	return tx.Commit()
}
func (s *Store) ToggleTenant(ctx context.Context, id int64) error {
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	r, e := tx.ExecContext(ctx, `UPDATE tenants SET active=NOT active WHERE id=$1`, id)
	if e != nil {
		return e
	}
	n, _ := r.RowsAffected()
	if n == 0 {
		return invalid("UMKM tidak ditemukan.")
	}
	if _, e = tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id IN (SELECT id FROM users WHERE tenant_id=$1)`, id); e != nil {
		return e
	}
	return tx.Commit()
}
func (s *Store) ResetPassword(ctx context.Context, id int64, password string) error {
	if len(password) < 12 || len(password) > 72 {
		return invalid("Password awal harus 12–72 byte.")
	}
	h, e := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if e != nil {
		return e
	}
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	var uid int64
	if e = tx.QueryRowContext(ctx, `UPDATE users SET password_hash=$1,must_change_password=true WHERE tenant_id=$2 AND role='owner' RETURNING id`, string(h), id).Scan(&uid); errors.Is(e, sql.ErrNoRows) {
		return invalid("Akun UMKM tidak ditemukan.")
	}
	if e != nil {
		return e
	}
	if _, e = tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id=$1`, uid); e != nil {
		return e
	}
	return tx.Commit()
}
func (s *Store) Products(ctx context.Context, tenant int64) ([]Product, error) {
	rows, e := s.DB.QueryContext(ctx, `SELECT id,name,kind,unit,pack_size,price,stock,minimum,active FROM products WHERE tenant_id=$1 ORDER BY active DESC,name,kind`, tenant)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []Product{}
	for rows.Next() {
		var p Product
		if e = rows.Scan(&p.ID, &p.Name, &p.Kind, &p.Unit, &p.PackSize, &p.Price, &p.Stock, &p.Minimum, &p.Active); e != nil {
			return nil, e
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// operation serializes duplicate requests and commits all business writes together.
func (s *Store) operation(ctx context.Context, tenant int64, key, kind, note string, fn func(*sql.Tx) error) error {
	if tenant <= 0 || len(key) != 48 {
		return invalid("Formulir kedaluwarsa. Muat ulang halaman dan coba lagi.")
	}
	if len(note) > 1000 {
		return invalid("Catatan maksimal 1.000 karakter.")
	}
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if _, e = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, key); e != nil {
		return e
	}
	var existingTenant int64
	var existingKind string
	e = tx.QueryRowContext(ctx, `SELECT tenant_id,kind FROM operations WHERE id=$1`, key).Scan(&existingTenant, &existingKind)
	if e == nil {
		if existingTenant != tenant || existingKind != kind {
			return invalid("Formulir tidak sesuai.")
		}
		return nil
	}
	if !errors.Is(e, sql.ErrNoRows) {
		return e
	}
	// Serializing a tenant's mutations also makes stock opname and testing reset safe.
	var active bool
	if e = tx.QueryRowContext(ctx, `SELECT active FROM tenants WHERE id=$1 FOR UPDATE`, tenant).Scan(&active); e != nil {
		return e
	}
	if !active {
		return invalid("UMKM sedang dinonaktifkan.")
	}
	if _, e = tx.ExecContext(ctx, `INSERT INTO operations(id,tenant_id,kind,note) VALUES($1,$2,$3,$4)`, key, tenant, kind, note); e != nil {
		return cleanDBError(e)
	}
	if e = fn(tx); e != nil {
		return cleanDBError(e)
	}
	return cleanDBError(tx.Commit())
}
func lockedProduct(ctx context.Context, tx *sql.Tx, tenant, id int64) (Product, error) {
	var p Product
	e := tx.QueryRowContext(ctx, `SELECT id,name,kind,unit,pack_size,price,stock,minimum,active FROM products WHERE tenant_id=$1 AND id=$2 FOR UPDATE`, tenant, id).Scan(&p.ID, &p.Name, &p.Kind, &p.Unit, &p.PackSize, &p.Price, &p.Stock, &p.Minimum, &p.Active)
	if errors.Is(e, sql.ErrNoRows) {
		return p, invalid("Produk tidak ditemukan pada UMKM ini.")
	}
	return p, e
}
func move(ctx context.Context, tx *sql.Tx, tenant int64, key string, p Product, delta int64, cost *int64) error {
	if delta == 0 {
		return nil
	}
	if p.Stock+delta < 0 {
		return invalid(fmt.Sprintf("Stok %s tersedia %d %s.", p.Name, p.Stock, p.Unit))
	}
	if p.Stock+delta > 1000000000 {
		return invalid("Saldo stok melewati batas.")
	}
	if _, e := tx.ExecContext(ctx, `UPDATE products SET stock=stock+$1 WHERE tenant_id=$2 AND id=$3`, delta, tenant, p.ID); e != nil {
		return e
	}
	_, e := tx.ExecContext(ctx, `INSERT INTO stock_movements(tenant_id,operation_id,product_id,delta,balance,unit_cost) VALUES($1,$2,$3,$4,$5,$6)`, tenant, key, p.ID, delta, p.Stock+delta, cost)
	return e
}
func (s *Store) SaveProduct(ctx context.Context, tenant int64, key string, p Product) error {
	p.Name = strings.TrimSpace(p.Name)
	if e := validateProduct(p); e != nil {
		return e
	}
	kind := "product"
	if p.ID > 0 {
		kind = "edit"
	}
	return s.operation(ctx, tenant, key, kind, "Perubahan data produk", func(tx *sql.Tx) error {
		if p.ID == 0 {
			_, e := tx.ExecContext(ctx, `INSERT INTO products(tenant_id,name,kind,unit,pack_size,price,minimum) VALUES($1,$2,$3,$4,$5,$6,$7)`, tenant, p.Name, p.Kind, p.Unit, p.PackSize, p.Price, p.Minimum)
			return e
		}
		old, e := lockedProduct(ctx, tx, tenant, p.ID)
		if e != nil {
			return e
		}
		if p.Kind != old.Kind || p.Unit != old.Unit || p.PackSize != old.PackSize {
			return invalid("Jenis, satuan, dan isi pack produk tidak dapat diubah. Buat produk baru untuk varian berbeda.")
		}
		_, e = tx.ExecContext(ctx, `UPDATE products SET name=$1,price=$2,minimum=$3,active=$4 WHERE tenant_id=$5 AND id=$6`, p.Name, p.Price, p.Minimum, p.Active, tenant, p.ID)
		return e
	})
}

type StockInput struct {
	Kind, Key, Note, Reason                         string
	ProductID, TargetID, Quantity, Output, UnitCost int64
}

func (s *Store) Stock(ctx context.Context, tenant int64, in StockInput) error {
	if in.Kind != "receipt" && in.Kind != "expense" && in.Kind != "conversion" && in.Kind != "opname" {
		return invalid("Jenis pencatatan tidak dikenal.")
	}
	if in.Kind == "opname" {
		if in.Quantity < 0 || in.Quantity > 1000000 {
			return invalid("Jumlah fisik harus 0–1.000.000.")
		}
	} else if !validQuantity(in.Quantity) {
		return invalid("Jumlah harus 1–1.000.000.")
	}
	if in.Kind == "expense" {
		allowed := map[string]bool{"Pemakaian pribadi": true, "Sampel / promosi": true, "Rusak / basi": true, "Hilang": true, "Lainnya": true}
		if !allowed[in.Reason] {
			return invalid("Pilih alasan pengeluaran stok.")
		}
		in.Note = in.Reason + ": " + in.Note
	}
	if (in.Kind == "opname" || in.Kind == "expense") && strings.TrimSpace(strings.TrimPrefix(in.Note, in.Reason+": ")) == "" {
		return invalid("Isi catatan atau alasan pencatatan.")
	}
	if in.Kind == "conversion" && (!validQuantity(in.Output) || in.TargetID == in.ProductID) {
		return invalid("Pilih produk hasil yang berbeda dan isi jumlah hasilnya.")
	}
	if in.UnitCost < 0 || in.UnitCost > 1000000000 {
		return invalid("Biaya per satuan tidak valid.")
	}
	return s.operation(ctx, tenant, in.Key, in.Kind, in.Note, func(tx *sql.Tx) error {
		p, e := lockedProduct(ctx, tx, tenant, in.ProductID)
		if e != nil {
			return e
		}
		if !p.Active {
			return invalid("Produk sedang dinonaktifkan.")
		}
		switch in.Kind {
		case "receipt":
			return move(ctx, tx, tenant, in.Key, p, in.Quantity, &in.UnitCost)
		case "expense":
			return move(ctx, tx, tenant, in.Key, p, -in.Quantity, nil)
		case "opname":
			return move(ctx, tx, tenant, in.Key, p, in.Quantity-p.Stock, nil)
		case "conversion":
			target, e := lockedProduct(ctx, tx, tenant, in.TargetID)
			if e != nil {
				return e
			}
			if p.Kind != "frozen" || target.Kind != "cooked" || !target.Active {
				return invalid("Pengolahan harus dari produk frozen ke produk matang yang aktif.")
			}
			if e = move(ctx, tx, tenant, in.Key, p, -in.Quantity, nil); e != nil {
				return e
			}
			return move(ctx, tx, tenant, in.Key, target, in.Output, nil)
		}
		return nil
	})
}
func (s *Store) Sell(ctx context.Context, tenant int64, key, customer, payment string, paid int64, items []SaleItem) error {
	if payment != "cash" && payment != "qris" && payment != "transfer" {
		return invalid("Pilih metode pembayaran.")
	}
	if len(customer) > 120 || len(items) == 0 || len(items) > 100 {
		return invalid("Pilih setidaknya satu produk. Maksimal 100 produk per transaksi.")
	}
	quantities := map[int64]int64{}
	for _, it := range items {
		if !validQuantity(it.Quantity) {
			return invalid("Jumlah setiap produk harus 1–1.000.000.")
		}
		quantities[it.ProductID] += it.Quantity
		if !validQuantity(quantities[it.ProductID]) {
			return invalid("Jumlah produk melewati batas.")
		}
	}
	ids := make([]int64, 0, len(quantities))
	for id := range quantities {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return s.operation(ctx, tenant, key, "sale", "Penjualan", func(tx *sql.Tx) error {
		var total int64
		ps := []Product{}
		for _, id := range ids {
			p, e := lockedProduct(ctx, tx, tenant, id)
			if e != nil {
				return e
			}
			if !p.Active {
				return invalid("Produk " + p.Name + " sedang dinonaktifkan.")
			}
			if p.Stock < quantities[id] {
				return invalid(fmt.Sprintf("Stok %s tersedia %d %s.", p.Name, p.Stock, p.Unit))
			}
			total += p.Price * quantities[id]
			ps = append(ps, p)
		}
		if total <= 0 || total > 1000000000000 {
			return invalid("Total transaksi harus lebih dari Rp 0 dan maksimal Rp 1 triliun.")
		}
		if payment != "cash" {
			paid = total
		}
		if paid < total || paid > 1000000000000 {
			return invalid("Uang diterima belum cukup atau melebihi batas.")
		}
		var saleID int64
		if e := tx.QueryRowContext(ctx, `INSERT INTO sales(tenant_id,operation_id,customer,payment,total,paid) VALUES($1,$2,$3,$4,$5,$6) RETURNING id`, tenant, key, customer, payment, total, paid).Scan(&saleID); e != nil {
			return e
		}
		for _, p := range ps {
			q := quantities[p.ID]
			if _, e := tx.ExecContext(ctx, `INSERT INTO sale_items(tenant_id,sale_id,product_id,name,unit,quantity,price) VALUES($1,$2,$3,$4,$5,$6,$7)`, tenant, saleID, p.ID, p.Label(), p.Unit, q, p.Price); e != nil {
				return e
			}
			if e := move(ctx, tx, tenant, key, p, -q, nil); e != nil {
				return e
			}
		}
		return nil
	})
}
func (s *Store) Cancel(ctx context.Context, tenant, id int64, key, reason string) error {
	if len(strings.TrimSpace(reason)) < 3 {
		return invalid("Isi alasan pembatalan, minimal 3 karakter.")
	}
	return s.operation(ctx, tenant, key, "cancel", reason, func(tx *sql.Tx) error {
		var status string
		e := tx.QueryRowContext(ctx, `SELECT status FROM sales WHERE tenant_id=$1 AND id=$2 FOR UPDATE`, tenant, id).Scan(&status)
		if errors.Is(e, sql.ErrNoRows) {
			return invalid("Transaksi tidak ditemukan.")
		}
		if e != nil {
			return e
		}
		if status == "cancelled" {
			return invalid("Transaksi sudah dibatalkan.")
		}
		rows, e := tx.QueryContext(ctx, `SELECT product_id,quantity FROM sale_items WHERE tenant_id=$1 AND sale_id=$2 ORDER BY product_id`, tenant, id)
		if e != nil {
			return e
		}
		items := []SaleItem{}
		for rows.Next() {
			var it SaleItem
			if e = rows.Scan(&it.ProductID, &it.Quantity); e != nil {
				rows.Close()
				return e
			}
			items = append(items, it)
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return e
		}
		for _, it := range items {
			p, e := lockedProduct(ctx, tx, tenant, it.ProductID)
			if e != nil {
				return e
			}
			if e = move(ctx, tx, tenant, key, p, it.Quantity, nil); e != nil {
				return e
			}
		}
		_, e = tx.ExecContext(ctx, `UPDATE sales SET status='cancelled',cancelled_at=now(),cancel_reason=$1 WHERE tenant_id=$2 AND id=$3`, reason, tenant, id)
		return e
	})
}
func (s *Store) Movements(ctx context.Context, tenant int64) ([]Movement, error) {
	rows, e := s.DB.QueryContext(ctx, `SELECT m.id,p.name,p.unit,o.kind,o.note,m.delta,m.balance,m.unit_cost,o.created_at FROM stock_movements m JOIN products p ON p.id=m.product_id AND p.tenant_id=m.tenant_id JOIN operations o ON o.id=m.operation_id AND o.tenant_id=m.tenant_id WHERE m.tenant_id=$1 ORDER BY m.id DESC LIMIT 150`, tenant)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []Movement{}
	for rows.Next() {
		var m Movement
		if e = rows.Scan(&m.ID, &m.Product, &m.Unit, &m.Kind, &m.Note, &m.Delta, &m.Balance, &m.Cost, &m.Created); e != nil {
			return nil, e
		}
		out = append(out, m)
	}
	return out, rows.Err()
}
func (s *Store) Sales(ctx context.Context, tenant int64, from, to time.Time) ([]Sale, error) {
	rows, e := s.DB.QueryContext(ctx, `SELECT id,total,paid,customer,payment,status,cancel_reason,created_at FROM sales WHERE tenant_id=$1 AND created_at >= $2 AND created_at < $3 ORDER BY id DESC LIMIT 500`, tenant, from, to)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []Sale{}
	for rows.Next() {
		var v Sale
		if e = rows.Scan(&v.ID, &v.Total, &v.Paid, &v.Customer, &v.Payment, &v.Status, &v.CancelReason, &v.Created); e != nil {
			return nil, e
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
func (s *Store) Sale(ctx context.Context, tenant, id int64) (Sale, error) {
	var v Sale
	e := s.DB.QueryRowContext(ctx, `SELECT id,total,paid,customer,payment,status,cancel_reason,created_at FROM sales WHERE tenant_id=$1 AND id=$2`, tenant, id).Scan(&v.ID, &v.Total, &v.Paid, &v.Customer, &v.Payment, &v.Status, &v.CancelReason, &v.Created)
	if errors.Is(e, sql.ErrNoRows) {
		return v, invalid("Transaksi tidak ditemukan.")
	}
	if e != nil {
		return v, e
	}
	rows, e := s.DB.QueryContext(ctx, `SELECT product_id,name,unit,quantity,price FROM sale_items WHERE tenant_id=$1 AND sale_id=$2 ORDER BY id`, tenant, id)
	if e != nil {
		return v, e
	}
	defer rows.Close()
	for rows.Next() {
		var it SaleItem
		if e = rows.Scan(&it.ProductID, &it.Name, &it.Unit, &it.Quantity, &it.Price); e != nil {
			return v, e
		}
		v.Items = append(v.Items, it)
	}
	return v, rows.Err()
}
func (s *Store) Stats(ctx context.Context, tenant int64, from, to time.Time) (Stats, error) {
	var v Stats
	e := s.DB.QueryRowContext(ctx, `SELECT COALESCE(sum(total) FILTER(WHERE status='completed'),0),count(*) FILTER(WHERE status='completed'),count(*) FILTER(WHERE status='cancelled') FROM sales WHERE tenant_id=$1 AND created_at >= $2 AND created_at < $3`, tenant, from, to).Scan(&v.Revenue, &v.Count, &v.Cancelled)
	if e != nil {
		return v, e
	}
	e = s.DB.QueryRowContext(ctx, `SELECT count(*) FILTER(WHERE stock<=minimum AND active),count(*) FILTER(WHERE active) FROM products WHERE tenant_id=$1`, tenant).Scan(&v.Low, &v.Products)
	if e != nil {
		return v, e
	}
	e = s.DB.QueryRowContext(ctx, `SELECT count(*) FROM operations WHERE tenant_id=$1 AND kind='expense' AND created_at >= $2 AND created_at < $3`, tenant, from, to).Scan(&v.Expenses)
	return v, e
}
func (s *Store) Daily(ctx context.Context, tenant int64, from, to time.Time) ([]Daily, error) {
	rows, e := s.DB.QueryContext(ctx, `SELECT to_char(created_at AT TIME ZONE 'Asia/Jakarta','DD Mon'),sum(total),count(*) FROM sales WHERE tenant_id=$1 AND status='completed' AND created_at >= $2 AND created_at < $3 GROUP BY date(created_at AT TIME ZONE 'Asia/Jakarta'),1 ORDER BY date(created_at AT TIME ZONE 'Asia/Jakarta')`, tenant, from, to)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []Daily{}
	for rows.Next() {
		var d Daily
		if e = rows.Scan(&d.Day, &d.Total, &d.Count); e != nil {
			return nil, e
		}
		out = append(out, d)
	}
	return out, rows.Err()
}
func (s *Store) Top(ctx context.Context, tenant int64, from, to time.Time) ([]TopProduct, error) {
	rows, e := s.DB.QueryContext(ctx, `SELECT i.name,i.unit,sum(i.quantity),sum(i.quantity*i.price) FROM sale_items i JOIN sales s ON s.id=i.sale_id AND s.tenant_id=i.tenant_id WHERE s.tenant_id=$1 AND s.status='completed' AND s.created_at >= $2 AND s.created_at < $3 GROUP BY i.name,i.unit ORDER BY sum(i.quantity*i.price) DESC LIMIT 8`, tenant, from, to)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []TopProduct{}
	for rows.Next() {
		var t TopProduct
		if e = rows.Scan(&t.Name, &t.Unit, &t.Quantity, &t.Total); e != nil {
			return nil, e
		}
		out = append(out, t)
	}
	return out, rows.Err()
}
