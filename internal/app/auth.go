package app

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

func token() string {
	b := make([]byte, 24)
	if _, e := rand.Read(b); e != nil {
		panic(e)
	}
	return hex.EncodeToString(b)
}
func digest(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }
func equal(a, b string) bool { return a != "" && subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }
func (a *App) cookieName() string {
	if a.Production {
		return "__Host-nurasa_session"
	}
	return "nurasa_session"
}
func (a *App) cookie(w http.ResponseWriter, name, value, path string, age int) {
	http.SetCookie(w, &http.Cookie{Name: name, Value: value, Path: path, HttpOnly: true, Secure: a.Production, SameSite: http.SameSiteLaxMode, MaxAge: age})
}
func (a *App) current(r *http.Request) (User, error) {
	var u User
	c, e := r.Cookie(a.cookieName())
	if e != nil {
		return u, e
	}
	e = a.Store.DB.QueryRowContext(r.Context(), `SELECT u.id,COALESCE(u.tenant_id,0),u.name,u.email,u.role,u.must_change_password,COALESCE(t.name,''),COALESCE(t.mode,''),s.csrf FROM sessions s JOIN users u ON u.id=s.user_id LEFT JOIN tenants t ON t.id=u.tenant_id WHERE s.token_hash=$1 AND s.expires_at>now() AND (u.role='superadmin' OR t.active)`, digest(c.Value)).Scan(&u.ID, &u.TenantID, &u.Name, &u.Email, &u.Role, &u.MustChange, &u.TenantName, &u.Mode, &u.CSRF)
	return u, e
}
func (a *App) login(w http.ResponseWriter, r *http.Request) {
	if r.Method == "GET" {
		if u, e := a.current(r); e == nil {
			a.home(w, r, u)
			return
		}
		v := token()
		a.cookie(w, "nurasa_login", v, "/login", 1800)
		a.render(w, r, Data{Page: "login", Title: "Masuk", LoginCSRF: v})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if e := r.ParseForm(); e != nil {
		http.Error(w, "Formulir tidak valid", 400)
		return
	}
	c, e := r.Cookie("nurasa_login")
	if e != nil || !equal(c.Value, r.FormValue("csrf")) {
		http.Error(w, "Formulir kedaluwarsa. Buka halaman masuk kembali.", 403)
		return
	}
	email := strings.ToLower(strings.TrimSpace(r.FormValue("email")))
	pass := r.FormValue("password")
	key := digest(email)
	var attempts int
	e = a.Store.DB.QueryRowContext(r.Context(), `INSERT INTO login_attempts(key,attempts) VALUES($1,1) ON CONFLICT(key) DO UPDATE SET attempts=CASE WHEN login_attempts.window_start < now()-interval '15 minutes' THEN 1 ELSE login_attempts.attempts+1 END,window_start=CASE WHEN login_attempts.window_start < now()-interval '15 minutes' THEN now() ELSE login_attempts.window_start END RETURNING attempts`, key).Scan(&attempts)
	if e != nil {
		a.fail(w, r, e)
		return
	}
	if attempts > 10 {
		a.render(w, r, Data{Page: "login", Title: "Masuk", LoginCSRF: c.Value, Error: "Terlalu banyak percobaan. Tunggu 15 menit sebelum mencoba kembali.", Status: 429})
		return
	}
	var id int64
	var hash string
	e = a.Store.DB.QueryRowContext(r.Context(), `SELECT u.id,u.password_hash FROM users u LEFT JOIN tenants t ON t.id=u.tenant_id WHERE u.email=$1 AND (u.role='superadmin' OR t.active)`, email).Scan(&id, &hash)
	if e != nil && !errors.Is(e, sql.ErrNoRows) {
		a.fail(w, r, e)
		return
	}
	if e != nil || len(pass) > 72 || bcrypt.CompareHashAndPassword([]byte(hash), []byte(pass)) != nil {
		a.render(w, r, Data{Page: "login", Title: "Masuk", LoginCSRF: c.Value, Error: "Email atau password salah, atau akun sedang dinonaktifkan.", Status: 422})
		return
	}
	raw, csrf := token(), token()
	tx, e := a.Store.DB.BeginTx(r.Context(), nil)
	if e != nil {
		a.fail(w, r, e)
		return
	}
	defer tx.Rollback()
	if _, e = tx.ExecContext(r.Context(), `INSERT INTO sessions(token_hash,user_id,csrf,expires_at) VALUES($1,$2,$3,$4)`, digest(raw), id, csrf, time.Now().Add(12*time.Hour)); e != nil {
		a.fail(w, r, e)
		return
	}
	if _, e = tx.ExecContext(r.Context(), `DELETE FROM login_attempts WHERE key=$1 OR window_start < now()-interval '1 day'`, key); e != nil {
		a.fail(w, r, e)
		return
	}
	if _, e = tx.ExecContext(r.Context(), `DELETE FROM sessions WHERE expires_at<now()`); e != nil {
		a.fail(w, r, e)
		return
	}
	if e = tx.Commit(); e != nil {
		a.fail(w, r, e)
		return
	}
	a.cookie(w, a.cookieName(), raw, "/", 43200)
	a.cookie(w, "nurasa_login", "", "/login", -1)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}
func (a *App) home(w http.ResponseWriter, r *http.Request, u User) {
	path := "/dashboard"
	if u.Role == "superadmin" {
		path = "/admin"
	}
	http.Redirect(w, r, path, http.StatusSeeOther)
}
func (a *App) require(role string, h func(http.ResponseWriter, *http.Request, User)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, e := a.current(r)
		if e != nil {
			if !errors.Is(e, sql.ErrNoRows) && !errors.Is(e, http.ErrNoCookie) {
				a.fail(w, r, e)
				return
			}
			http.Redirect(w, r, "/login", 303)
			return
		}
		if role != "" && u.Role != role {
			http.Error(w, "Anda tidak memiliki akses ke halaman ini.", 403)
			return
		}
		if r.Method == "POST" {
			r.Body = http.MaxBytesReader(w, r.Body, 128<<10)
			if e = r.ParseForm(); e != nil {
				http.Error(w, "Formulir terlalu besar atau tidak valid.", 400)
				return
			}
			if !equal(u.CSRF, r.FormValue("csrf")) {
				http.Error(w, "Formulir kedaluwarsa. Muat ulang halaman dan coba lagi.", 403)
				return
			}
		}
		if u.MustChange && r.URL.Path != "/account" && r.URL.Path != "/logout" {
			http.Redirect(w, r, "/account", 303)
			return
		}
		h(w, r, u)
	}
}
func (a *App) logout(w http.ResponseWriter, r *http.Request, u User) {
	c, e := r.Cookie(a.cookieName())
	if e == nil {
		if _, e = a.Store.DB.ExecContext(r.Context(), `DELETE FROM sessions WHERE token_hash=$1`, digest(c.Value)); e != nil {
			a.fail(w, r, e)
			return
		}
	}
	a.cookie(w, a.cookieName(), "", "/", -1)
	http.Redirect(w, r, "/login", 303)
}
func (a *App) changePassword(ctx context.Context, u User, current, password, confirm string) error {
	if len(password) < 12 || len(password) > 72 {
		return invalid("Password baru harus 12–72 byte.")
	}
	if password != confirm {
		return invalid("Konfirmasi password belum sama.")
	}
	var old string
	if e := a.Store.DB.QueryRowContext(ctx, `SELECT password_hash FROM users WHERE id=$1`, u.ID).Scan(&old); e != nil {
		return e
	}
	if bcrypt.CompareHashAndPassword([]byte(old), []byte(current)) != nil {
		return invalid("Password saat ini tidak sesuai.")
	}
	if current == password {
		return invalid("Gunakan password baru yang berbeda.")
	}
	hash, e := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if e != nil {
		return e
	}
	tx, e := a.Store.DB.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if _, e = tx.ExecContext(ctx, `UPDATE users SET password_hash=$1,must_change_password=false WHERE id=$2`, string(hash), u.ID); e != nil {
		return e
	}
	if _, e = tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id=$1`, u.ID); e != nil {
		return e
	}
	return tx.Commit()
}
