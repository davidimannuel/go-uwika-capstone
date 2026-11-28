package app

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

var ErrInput = errors.New("data tidak valid")

type InputError struct{ Message string }

func (e InputError) Error() string { return e.Message }
func invalid(s string) error       { return InputError{s} }

var Jakarta = func() *time.Location {
	l, e := time.LoadLocation("Asia/Jakarta")
	if e != nil {
		panic(e)
	}
	return l
}()

type User struct {
	ID, TenantID                              int64
	Name, Email, Role, TenantName, Mode, CSRF string
	MustChange                                bool
}
type Tenant struct {
	ID                       int64
	Name, Mode, Email, Owner string
	Active                   bool
	Created                  time.Time
}
type Product struct {
	ID                              int64
	Name, Kind, Unit                string
	PackSize, Price, Stock, Minimum int64
	Active                          bool
}

func (p Product) Label() string {
	s := p.Name + " · " + kindName(p.Kind)
	if p.PackSize > 0 {
		s += fmt.Sprintf(" · isi %d", p.PackSize)
	}
	return s
}
func (p Product) Low() bool { return p.Active && p.Stock <= p.Minimum }

type Movement struct {
	ID                        int64
	Product, Unit, Kind, Note string
	Delta, Balance            int64
	Cost                      *int64
	Created                   time.Time
}
type Sale struct {
	ID, Total, Paid                         int64
	Customer, Payment, Status, CancelReason string
	Created                                 time.Time
	Items                                   []SaleItem
}

func (s Sale) Invoice() string {
	return fmt.Sprintf("NR-%s-%05d", s.Created.In(Jakarta).Format("060102"), s.ID)
}

type SaleItem struct {
	ProductID, Quantity, Price int64
	Name, Unit                 string
}
type Stats struct{ Revenue, Count, Low, Products, Expenses, Cancelled int64 }
type Daily struct {
	Day          string
	Total, Count int64
}
type TopProduct struct {
	Name, Unit      string
	Quantity, Total int64
}

func kindName(s string) string {
	switch s {
	case "frozen":
		return "Frozen"
	case "cooked":
		return "Matang"
	default:
		return "Lainnya"
	}
}
func operationName(s string) string {
	switch s {
	case "receipt":
		return "Barang masuk"
	case "conversion":
		return "Siapkan matang"
	case "expense":
		return "Pengeluaran stok"
	case "opname":
		return "Stok opname"
	case "sale":
		return "Penjualan"
	case "cancel":
		return "Pembatalan"
	case "seed":
		return "Data contoh"
	default:
		return s
	}
}
func paymentName(s string) string {
	switch s {
	case "cash":
		return "Tunai"
	case "qris":
		return "QRIS"
	default:
		return "Transfer"
	}
}
func money(n int64) string {
	s := strconv.FormatInt(n, 10)
	neg := ""
	if n < 0 {
		neg = "-"
		s = strings.TrimPrefix(s, "-")
	}
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "." + s[i:]
	}
	return "Rp " + neg + s
}
func validQuantity(n int64) bool { return n > 0 && n <= 1000000 }
func validateProduct(p Product) error {
	if n := len([]rune(strings.TrimSpace(p.Name))); n < 2 || n > 120 {
		return invalid("Nama produk harus terdiri dari 2–120 karakter.")
	}
	if p.Kind != "frozen" && p.Kind != "cooked" && p.Kind != "other" {
		return invalid("Pilih jenis produk yang benar.")
	}
	if !strings.Contains("|pack|pcs|porsi|gram|tusuk|", "|"+p.Unit+"|") {
		return invalid("Pilih satuan yang benar.")
	}
	if p.Price < 0 || p.Price > 1000000000 || p.Minimum < 0 || p.Minimum > 1000000 || p.PackSize < 0 || p.PackSize > 1000000 {
		return invalid("Harga, batas stok, atau isi pack di luar rentang.")
	}
	return nil
}
