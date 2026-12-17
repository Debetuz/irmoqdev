package businesslogic

// Tahminiy matn soliştiriş (2026-12-17, OneBase `РасстояниеЛевенштейна` / `LevenshteinDistance`): import qilingan
// nomlarda xatoni topiş (masalan "Alfa MChJ" va "Alfa MCHJ", tovar nomidagi bitta harf).
//
//	text_distance(a, b)    - Levenşteyn masofasi: bir matnni ikkinçisiga aylantiriş uçun eng kam qöşiş, öçiriş va
//	                         almaştiriş soni (har biri 1; bir xil matn - 0; ikki harfni örin almaştiriş - 2).
//	text_similarity(a, b)  - öxşaşlik foizi (decimal, 0..100, 2 xona): 100 * (1 - masofa / uzunroq matn uzunligi);
//	                         ikkala matn bo'ş - 100.
//
// Harflar Unicode belgilari (code point) böyiça sanaladi: kirill va emoji baytlarga bölinmaydi, birikadigan belgilar
// alohida. Katta-kiçik harf hisobga olinadi, normallaştiriş yo'q - uni (masalan `text.to_lower`, böşliqlarni
// qisqartiriş) va öxşaşlik çegarasini çaqiruvçi kod tanlaydi. Çegaralar: har matn <= 4 MiB UTF-8, uzunliklar
// köpaytmasi <= 1 000 000 (masalan 1000 x 1000) - oşsa xato. Xotira qisqaroq matn uzunligiga proporsional.

import (
	"fmt"

	"github.com/d5/tengo/v2"
	"github.com/shopspring/decimal"
)

const (
	fuzzyMaxBytes   = 4 << 20
	fuzzyMaxProduct = 1_000_000
)

// TextDistance — Levenşteyn masofasi (code point böyiça).
func TextDistance(a, b string) (int, error) {
	if len(a) > fuzzyMaxBytes || len(b) > fuzzyMaxBytes {
		return 0, fmt.Errorf("matn juda uzun (har biri ko'pi bilan 4 MiB)")
	}
	ra, rb := []rune(a), []rune(b)
	if len(ra) < len(rb) {
		ra, rb = rb, ra // rb - qisqarog'i: xotira O(len(rb))
	}
	if len(rb) == 0 {
		return len(ra), nil
	}
	if len(ra)*len(rb) > fuzzyMaxProduct {
		return 0, fmt.Errorf("matnlar juda uzun: uzunliklar köpaytmasi %d x %d > %d", len(ra), len(rb), fuzzyMaxProduct)
	}
	prev := make([]int, len(rb)+1)
	cur := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev, cur = cur, prev
	}
	return prev[len(rb)], nil
}

// TextSimilarity — öxşaşlik foizi 0..100 (2 xona).
func TextSimilarity(a, b string) (decimal.Decimal, error) {
	d, err := TextDistance(a, b)
	if err != nil {
		return decimal.Zero, err
	}
	n := max(len([]rune(a)), len([]rune(b)))
	if n == 0 {
		return decimal.NewFromInt(100), nil
	}
	hundred := decimal.NewFromInt(100)
	return hundred.Sub(hundred.Mul(decimal.NewFromInt(int64(d))).DivRound(decimal.NewFromInt(int64(n)), 10)).Round(2), nil
}

func twoStrings(fn string, args []tengo.Object) (string, string, error) {
	if len(args) != 2 {
		return "", "", fmt.Errorf("businesslogic: %s(a, b) ikkita matn talab qiladi, %d ta berildi", fn, len(args))
	}
	a, err := strArg(args[0], fn, "1-argument")
	if err != nil {
		return "", "", err
	}
	b, err := strArg(args[1], fn, "2-argument")
	return a, b, err
}

func fnTextDistance(args ...tengo.Object) (tengo.Object, error) {
	a, b, err := twoStrings("text_distance", args)
	if err != nil {
		return nil, err
	}
	d, err := TextDistance(a, b)
	if err != nil {
		return nil, fmt.Errorf("businesslogic: text_distance: %w", err)
	}
	return &tengo.Int{Value: int64(d)}, nil
}

func fnTextSimilarity(args ...tengo.Object) (tengo.Object, error) {
	a, b, err := twoStrings("text_similarity", args)
	if err != nil {
		return nil, err
	}
	p, err := TextSimilarity(a, b)
	if err != nil {
		return nil, fmt.Errorf("businesslogic: text_similarity: %w", err)
	}
	return &Decimal{Value: p}, nil
}
