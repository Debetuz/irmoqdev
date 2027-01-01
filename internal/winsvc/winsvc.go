// Package winsvc — IRMOQ serverini Windows xizmati sifatida o'rnatish va ishga tushirish (B68, 2026-12-01; OneBase
// "Установка как службы Windows"). Ofisda bitta kompyuter server bo'ladi: kompyuter yoqilganda baza o'zi ishga tushadi
// (hech kim tizimga kirmasa ham), boshqa kompyuterlar brauzerdan ochadi.
//
//	irmoq service install -name Savdo -- run -schema D:\Savdo\config -backend sqlite -db D:\Savdo\Savdo.db -addr 0.0.0.0:8080
//	Savdo.exe service install -- -db D:\Savdo\Savdo.db -addr 0.0.0.0:8080
//	... service start | stop | status | uninstall [-name Savdo]
//
// O'rnatish va o'chirish administrator huquqini talab qiladi. Xizmat avtomatik ishga tushadi, yiqilsa 5 soniyadan
// keyin qayta ishga tushiriladi. Manzil lokal tarmoqqa ochiq bo'lsa (127.0.0.1 emas) Windows brandmauerida shu port
// uchun kiruvchi qoida qo'shiladi (o'chirishda olib tashlanadi). Xizmat jurnali - dastur yonidagi
// `<nom>-service.log`. Nisbiy yo'llar (-db, -schema, -overlay) o'rnatishda mutlaq yo'lga aylantiriladi: xizmat
// C:\Windows\System32 papkasidan ishga tushadi.
//
// Xizmat öz hisobida (NT SERVICE\<nom>) işlaydi: paroli yöq, yoziş huquqi faqat dastur, baza, -schema va -overlay papkalarida;
// foydalanuvçilar fayli (<baza>.auth.json) boşqa hisoblardan yopiladi (O161). Boşqa papkaga (masalan tarmoqdagi zaxira) ruxsat
// qölda beriladi; eski tartib - `service install -account system`. Avval örnatilgan xizmatlar özgarmaydi.
package winsvc

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
)

// RunArg — xizmat jarayonining birinchi argumenti: `<exe> service-run <nom> <buyruq argumentlari...>`.
const RunArg = "service-run"

// ErrUnsupported — Windows bo'lmagan tizimda.
var ErrUnsupported = errors.New("Windows xizmati faqat Windows'da mavjud (Linux'da systemd ishlating)")

// Command — `service <amal> ...` buyrug'i. runPrefix - xizmat ishga tushiradigan buyruq oldidan qo'yiladigan
// argumentlar (irmoq.exe uchun ["run"], yig'ilgan dastur uchun nil). Chiqish kodi qaytadi.
func Command(args []string, runPrefix []string, out io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(out, "foydalanish: service install|uninstall|start|stop|status [-name NOM] [-display MATN] [-- buyruq argumentlari]")
		return 2
	}
	action := args[0]
	var runArgs []string
	rest := args[1:]
	for i, a := range rest {
		if a == "--" {
			runArgs, rest = rest[i+1:], rest[:i]
			break
		}
	}
	fs := flag.NewFlagSet("service "+action, flag.ContinueOnError)
	fs.SetOutput(out)
	name := fs.String("name", defaultName(), "xizmat nomi")
	display := fs.String("display", "", "xizmatning ko'rinadigan nomi (standart: \"IRMOQ <nom>\")")
	account := fs.String("account", "", "xizmat hisobi: bo'ş - öz hisobi (NT SERVICE\\<nom>, faqat dastur papkasiga ruxsat), \"system\" - LocalSystem")
	if err := fs.Parse(rest); err != nil {
		return 2
	}
	if *account != "" && *account != SystemAccount {
		fmt.Fprintf(out, "-account faqat %q yoki bo'ş\n", SystemAccount)
		return 2
	}
	var err error
	switch action {
	case "install":
		exe, eerr := os.Executable()
		if eerr != nil {
			err = eerr
			break
		}
		d := *display
		if d == "" {
			d = "IRMOQ " + *name
		}
		full := append(append([]string{}, runPrefix...), AbsPaths(runArgs)...)
		var dirs []string
		if *account == "" {
			if dirs, err = accessDirs(exe, full); err != nil {
				break
			}
		}
		err = Install(*name, d, exe, full, *account, dirs)
		if err == nil {
			fmt.Fprintf(out, "xizmat o'rnatildi: %s (%s)\n", *name, strings.Join(full, " "))
			if *account == "" {
				fmt.Fprintf(out, "hisobi: NT SERVICE\\%s, yoziş huquqi: %s\n(boşqa papkaga, masalan tarmoqdagi zaxiraga yozsa, u yerga ruxsatni qölda bering)\n", *name, strings.Join(dirs, ", "))
			}
			if port, open := LANPort(full); open {
				if ferr := addFirewallRule(*name, port); ferr != nil {
					fmt.Fprintf(out, "DIQQAT: brandmauer qoidasi qo'shilmadi (%v) - %s portini qo'lda oching\n", ferr, port)
				} else {
					fmt.Fprintf(out, "brandmauer: %s porti lokal tarmoq uchun ochildi\n", port)
				}
			}
			fmt.Fprintf(out, "ishga tushirish: service start -name %s\n", *name)
		}
	case "uninstall":
		err = Uninstall(*name)
		if err == nil {
			_ = deleteFirewallRule(*name)
			fmt.Fprintf(out, "xizmat o'chirildi: %s\n", *name)
		}
	case "start":
		err = Start(*name)
		if err == nil {
			fmt.Fprintf(out, "xizmat ishga tushirildi: %s\n", *name)
		}
	case "stop":
		err = Stop(*name)
		if err == nil {
			fmt.Fprintf(out, "xizmat to'xtatildi: %s\n", *name)
		}
	case "status":
		var st string
		st, err = Status(*name)
		if err == nil {
			fmt.Fprintf(out, "%s: %s\n", *name, st)
		}
	default:
		fmt.Fprintf(out, "noma'lum amal %q (install, uninstall, start, stop, status)\n", action)
		return 2
	}
	if err != nil {
		fmt.Fprintf(out, "XATO: %v\n", err)
		return 1
	}
	return 0
}

func defaultName() string {
	exe, err := os.Executable()
	if err != nil {
		return "IRMOQ"
	}
	n := strings.TrimSuffix(filepath.Base(exe), filepath.Ext(exe))
	if strings.EqualFold(n, "irmoq") || strings.EqualFold(n, "irmoq-gui") {
		return "IRMOQ"
	}
	return n
}

// pathFlags — qiymati fayl yoki papka yo'li bo'lgan bayroqlar.
var pathFlags = map[string]bool{"db": true, "schema": true, "overlay": true}

// AbsPaths — yo'l bayroqlaridagi nisbiy yo'llarni mutlaqqa aylantiradi (-db=x va -db x shakllari; -overlay - vergul
// bilan ro'yxat). PostgreSQL DSN (= yoki :// bor) tegilmaydi.
func AbsPaths(args []string) []string {
	return eachPath(args, func(_, p string) string {
		if a, err := filepath.Abs(p); err == nil && !filepath.IsAbs(p) {
			return a
		}
		return p
	})
}

// eachPath - yo'l bayroqlaridagi har bir yo'lga fn ni qöllab, yangi argumentlarni qaytaradi.
func eachPath(args []string, fn func(flag, path string) string) []string {
	out := append([]string{}, args...)
	conv := func(flag, v string) string {
		if v == "" || strings.Contains(v, "=") || strings.Contains(v, "://") {
			return v
		}
		if flag == "db" { // fayl nomida vergul bölişi mumkin
			return fn(flag, v)
		}
		parts := strings.Split(v, ",")
		for i, p := range parts {
			if p != "" {
				parts[i] = fn(flag, p)
			}
		}
		return strings.Join(parts, ",")
	}
	for i := 0; i < len(out); i++ {
		a := strings.TrimLeft(out[i], "-")
		if a == out[i] {
			continue
		}
		if k, v, ok := strings.Cut(a, "="); ok {
			if pathFlags[k] {
				out[i] = "-" + k + "=" + conv(k, v)
			}
			continue
		}
		if pathFlags[a] && i+1 < len(out) {
			out[i+1] = conv(a, out[i+1])
			i++
		}
	}
	return out
}

// LANPort — argumentlardagi -addr lokal tarmoqqa ochiqmi (127.0.0.1 / localhost emas) va porti.
func LANPort(args []string) (string, bool) {
	addr := ""
	for i, a := range args {
		t := strings.TrimLeft(a, "-")
		if t == a {
			continue
		}
		if v, ok := strings.CutPrefix(t, "addr="); ok {
			addr = v
		} else if t == "addr" && i+1 < len(args) {
			addr = args[i+1]
		}
	}
	if addr == "" {
		return "", false
	}
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return "", false
	}
	if host == "localhost" {
		return port, false
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		return port, false
	}
	return port, true
}

// ServiceMain — `<exe> service-run <nom> <args...>` ni bajaradi (Windows xizmat boshqaruvchisi ishga tushirganda).
// Jurnal dastur yonidagi `<nom>-service.log` ga yoziladi. ok=false - bu xizmat chaqiruvi emas.
func ServiceMain(args []string, fn func(ctx context.Context, args []string) int) (code int, ok bool) {
	if len(args) < 2 || args[0] != RunArg {
		return 0, false
	}
	name, rest := args[1], args[2:]
	if exe, err := os.Executable(); err == nil {
		logPath := filepath.Join(filepath.Dir(exe), name+"-service.log")
		if f, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
			redirectLog(f)
		}
	}
	return Run(name, func(ctx context.Context) int { return fn(ctx, rest) }), true
}
