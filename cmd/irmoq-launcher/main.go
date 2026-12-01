// Command irmoq-launcher — IRMOQ Launcher (1C "Список информационных баз"): bazalar ro'yxati, ishga
// tushirish va to'xtatish. `irmoqapi(.exe)` shu dastur bilan bir papkada bo'lishi kerak.
// Mantiq: internal/launchercmd (universal `irmoq` bilan umumiy, B48a).
package main

import (
	"os"

	"github.com/Debetuz/irmoqdev/internal/launchercmd"
)

func main() { os.Exit(launchercmd.Main(os.Args[1:], "", nil)) }
