package query

// Ifoda darajasidagi API (0.30, BI-0): bi paketi dataset ko'rsatkichlarini (measures) alohida ifoda sifatida o'qiydi,
// AST'ni o'zgartiradi (SHARE, RUNNING -> oyna funksiyasi) va qayta matnga yozadi. So'rov matniga faqat
// tekşirilgan BITTA ifoda qo'yiladi - "SUM(x) FROM ..." kabi tuzilmani buzadigan matn ParseExpr'da rad etiladi.

// ParseExpr — bitta ifoda (to'liq matn, ortiqça token - xato).
func ParseExpr(src string) (Expr, error) {
	toks, err := lex(src)
	if err != nil {
		return nil, err
	}
	p := &parser{toks: toks}
	e, err := p.parseExpr()
	if err != nil {
		return nil, err
	}
	if t := p.peek(); t.kind != tEOF {
		return nil, p.errf(t.pos, "kutilmagan %s — bitta ifoda kutilgan edi", p.describe(t))
	}
	return e, nil
}

// FormatExpr — ifodaning kanonik matni (Parse bilan qayta o'qiladi).
func FormatExpr(e Expr) string { return formatExpr(e, 0) }

// ContainsAgg — ifodada guruhlovçi agregat (SUM, COUNT, MIN, MAX, AVG; oyna funksiyasi emas) bormi.
func ContainsAgg(e Expr) bool { return containsAgg(e) }

// ContainsWindow — ifodada oyna funksiyasi (OVER) bormi.
func ContainsWindow(e Expr) bool { return containsWindow(e) }
