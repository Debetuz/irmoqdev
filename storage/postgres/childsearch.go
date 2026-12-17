package postgres

import "regexp"

// plainIdent — OpChildContains'dagi jadval va ustun nomlari (SQL matniga yoziladi): faqat oddiy identifikator.
var plainIdent = regexp.MustCompile(`^[a-z_][a-z0-9_]*$`)
