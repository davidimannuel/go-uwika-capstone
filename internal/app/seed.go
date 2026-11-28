package app

import (
	"context"
	"database/sql"
)

// SeedDemo prepares initial products through the deployment CLI. It is never
// exposed as a route or action in the UMKM or super admin interface.
func (s *Store) SeedDemo(ctx context.Context, tenant int64, confirmation string) error {
	key := token()
	return s.operation(ctx, tenant, key, "seed", "Persediaan awal", func(tx *sql.Tx) error {
		var name string
		if e := tx.QueryRowContext(ctx, `SELECT name FROM tenants WHERE id=$1`, tenant).Scan(&name); e != nil {
			return e
		}
		if confirmation != name {
			return invalid("Nama konfirmasi harus sama persis dengan nama UMKM tujuan.")
		}
		var exists bool
		if e := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM products WHERE tenant_id=$1)`, tenant).Scan(&exists); e != nil {
			return e
		}
		if exists {
			return invalid("Data awal hanya dapat disiapkan untuk UMKM yang belum memiliki produk.")
		}
		products := []Product{
			{Name: "Bakso Urat", Kind: "frozen", Unit: "pack", PackSize: 25, Price: 13000, Stock: 18, Minimum: 5},
			{Name: "Pentol Urat", Kind: "frozen", Unit: "pack", PackSize: 25, Price: 32000, Stock: 4, Minimum: 5},
			{Name: "Pentol Urat", Kind: "cooked", Unit: "pcs", Price: 2000, Stock: 30, Minimum: 10},
			{Name: "Tahu Bakso", Kind: "frozen", Unit: "pack", PackSize: 20, Price: 14000, Stock: 12, Minimum: 5},
			{Name: "Tahu Bakso", Kind: "cooked", Unit: "pcs", Price: 2000, Stock: 8, Minimum: 10},
			{Name: "Es Drop", Kind: "other", Unit: "pcs", Price: 1000, Stock: 40, Minimum: 10},
		}
		for _, p := range products {
			if e := tx.QueryRowContext(ctx, `INSERT INTO products(tenant_id,name,kind,unit,pack_size,price,minimum) VALUES($1,$2,$3,$4,$5,$6,$7) RETURNING id`, tenant, p.Name, p.Kind, p.Unit, p.PackSize, p.Price, p.Minimum).Scan(&p.ID); e != nil {
				return e
			}
			stock := p.Stock
			p.Stock = 0
			if e := move(ctx, tx, tenant, key, p, stock, nil); e != nil {
				return e
			}
		}
		return nil
	})
}
