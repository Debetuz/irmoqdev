//go:build !windows

// Package webview2 - Windows'dan taşqarida WebView2 yöq (native oyna faqat Windows'da).
package webview2

import "errors"

// Installed - Windows'dan taşqarida doim false.
func Installed() bool { return false }

// EnsureInteractive - Windows'dan taşqarida doim false.
func EnsureInteractive(app string) bool { return false }

// Ready - Windows'dan taşqarida doim false.
func Ready(app string) bool { return false }

// Open - Windows'dan taşqarida oyna yöq.
func Open(url, title string) error { return errors.New("WebView2 oynasi faqat Windows'da") }
