// Command irmoqapi — IRMOQ HTTP/JSON API serveri ixtiyoriy sxema papkasi bilan (Konfigurator bilan).
// Mantiq: internal/apicmd (universal `irmoq run` bilan umumiy, B48a).
package main

import (
	"os"

	"github.com/Debetuz/irmoqdev/internal/apicmd"
)

func main() { os.Exit(apicmd.Main(os.Args[1:])) }
