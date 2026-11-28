package app

import (
	"context"
	"database/sql"
)

// TestData is restricted inside the transaction, regardless of the submitted form.
func (s *Store) TestData(ctx context.Context, tenant int64, key, action, confirmation string) error {
	kind := "seed"
	if action == "reset" {
		kind = "reset"
	} else if action != "seed" {
		return invalid("Tindakan tidak dikenal.")
	}
	return s.operation(ctx, tenant, key, kind, "Pengelolaan data uji coba", func(tx *sql.Tx) error {
		var mode, name string
		if e := tx.QueryRowContext(ctx, `SELECT mode,name FROM tenants WHERE id=$1`, tenant).Scan(&mode, &name); e != nil {
			return e
		}
		if mode != "testing" {
			return invalid("Data contoh dan reset hanya tersedia untuk UMKM uji coba.")
		}
		if action == "reset" {
			if confirmation != name {
				return invalid("Ketik nama UMKM persis untuk mengonfirmasi reset.")
			}
			for _, q := range []string{`DELETE FROM stock_movements WHERE tenant_id=$1`, `DELETE FROM sale_items WHERE tenant_id=$1`, `DELETE FROM sales WHERE tenant_id=$1`, `DELETE FROM products WHERE tenant_id=$1`, `DELETE FROM operations WHERE tenant_id=$1 AND id<>$2`} {
				var e error
				if q == `DELETE FROM operations WHERE tenant_id=$1 AND id<>$2` {
					_, e = tx.ExecContext(ctx, q, tenant, key)
				} else {
					_, e = tx.ExecContext(ctx, q, tenant)
				}
				if e != nil {
					return e
				}
			}
			return nil
		}
		var count int
		if e := tx.QueryRowContext(ctx, `SELECT count(*) FROM products WHERE tenant_id=$1`, tenant).Scan(&count); e != nil {
			return e
		}
		if count > 0 {
			return invalid("Data contoh hanya dapat dimasukkan saat daftar produk kosong.")
		}
		products := []Product{{Name: "Bakso Urat", Kind: "frozen", Unit: "pack", PackSize: 25, Price: 13000, Stock: 18, Minimum: 5}, {Name: "Pentol Urat", Kind: "frozen", Unit: "pack", PackSize: 25, Price: 32000, Stock: 4, Minimum: 5}, {Name: "Pentol Urat", Kind: "cooked", Unit: "pcs", Price: 2000, Stock: 30, Minimum: 10}, {Name: "Tahu Bakso", Kind: "frozen", Unit: "pack", PackSize: 20, Price: 14000, Stock: 12, Minimum: 5}, {Name: "Tahu Bakso", Kind: "cooked", Unit: "pcs", Price: 2000, Stock: 8, Minimum: 10}, {Name: "Es Drop", Kind: "other", Unit: "pcs", Price: 1000, Stock: 40, Minimum: 10}}
		for _, p := range products {
			var id int64
			if e := tx.QueryRowContext(ctx, `INSERT INTO products(tenant_id,name,kind,unit,pack_size,price,minimum) VALUES($1,$2,$3,$4,$5,$6,$7) RETURNING id`, tenant, p.Name, p.Kind, p.Unit, p.PackSize, p.Price, p.Minimum).Scan(&id); e != nil {
				return e
			}
			stock := p.Stock
			p.ID = id
			p.Stock = 0
			if e := move(ctx, tx, tenant, key, p, stock, nil); e != nil {
				return e
			}
		}
		return nil
	})
}
