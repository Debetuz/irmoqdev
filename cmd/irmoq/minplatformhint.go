package main

import (
	"fmt"
	"io"
	"strings"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/version"
)

// minPlatformHint - app.yaml'dagi min_platform işlatilgan kalitlar talab qilganidan past bölsa ogohlantiradi
// (2026-12-22). Aks holda eski IRMOQ dasturni "platformani yangilang" örniga nomaʼlum kalit xatosi bilan rad etadi.
func minPlatformHint(w io.Writer, reg *metadata.SchemaRegistry) {
	if reg == nil || reg.App == nil {
		return
	}
	n := reg.NeededPlatform
	if n.Version == "" || version.Compare(reg.App.MinPlatform, n.Version) >= 0 {
		return
	}
	cur := "yozilmagan"
	if reg.App.MinPlatform != "" {
		cur = reg.App.MinPlatform
	}
	fmt.Fprintf(w, "MASLAHAT: app.yaml min_platform (%s) past: `%s` kaliti (%s) IRMOQ %s da paydo bölgan.\n", cur, n.Key, n.File, n.Version)
	fmt.Fprintf(w, "  `min_platform: \"%s\"` yozing - eski platforma aniq \"platformani yangilang\" xabarini beradi.\n", strings.TrimSuffix(n.Version, ".0"))
}
