package s3put

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/internal/testutil"
)

const (
	exAccess = "AKIAIOSFODNN7EXAMPLE"
	exSecret = "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY"
)

var exTime = time.Date(2013, 5, 24, 0, 0, 0, 0, time.UTC)

// AWS hujjatidagi namunalar ("Signature Calculations for the Authorization Header", Amazon S3).
func TestSignV4_AWSExamples(t *testing.T) {
	get, _ := http.NewRequest(http.MethodGet, "https://examplebucket.s3.amazonaws.com/test.txt", nil)
	get.Header.Set("Range", "bytes=0-9")
	SignV4(get, exAccess, exSecret, "us-east-1", "s3", "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855", exTime, []string{"range"})
	want := "AWS4-HMAC-SHA256 Credential=AKIAIOSFODNN7EXAMPLE/20130524/us-east-1/s3/aws4_request,SignedHeaders=host;range;x-amz-content-sha256;x-amz-date,Signature=f0e8bdb87c964420e857bd35b5d6ed310bd44f0170aba48dd91039c6036bdb41"
	if got := get.Header.Get("Authorization"); got != want {
		t.Errorf("GET:\n got %s\nwant %s", got, want)
	}
	put, _ := http.NewRequest(http.MethodPut, "https://examplebucket.s3.amazonaws.com/test$file.text", strings.NewReader("Welcome to Amazon S3."))
	put.Header.Set("Date", "Fri, 24 May 2013 00:00:00 GMT")
	put.Header.Set("x-amz-storage-class", "REDUCED_REDUNDANCY")
	SignV4(put, exAccess, exSecret, "us-east-1", "s3", "44ce7dd67c959e0d3524ffac1771dfbba87d2b6b4b4e99e42034a8b803f8b072", exTime, []string{"date", "x-amz-storage-class"})
	want = "AWS4-HMAC-SHA256 Credential=AKIAIOSFODNN7EXAMPLE/20130524/us-east-1/s3/aws4_request,SignedHeaders=date;host;x-amz-content-sha256;x-amz-date;x-amz-storage-class,Signature=98ad721746da40c64f1a55b78f14c238d841ea1380cd77a1b5971af0ece108bd"
	if got := put.Header.Get("Authorization"); got != want {
		t.Errorf("PUT:\n got %s\nwant %s", got, want)
	}
}

func TestPutFile(t *testing.T) {
	var gotPath, gotBody, gotAuth, gotSHA string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotAuth, gotSHA = r.URL.Path, r.Header.Get("Authorization"), r.Header.Get("x-amz-content-sha256")
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		if strings.Contains(r.URL.Path, "deny") {
			w.WriteHeader(http.StatusForbidden)
			io.WriteString(w, `<?xml version="1.0"?><Error><Code>AccessDenied</Code><Message>Access Denied</Message></Error>`)
		}
	}))
	defer ts.Close()
	file := filepath.Join(testutil.TempDir(t), "baza-20261207-120000.db")
	os.WriteFile(file, []byte("SQLITE"), 0o644)
	c := Config{Endpoint: ts.URL, Bucket: "zaxira", Prefix: "/savdo/", AccessKey: "AK", SecretKey: "SK", PathStyle: true}
	if err := PutFile(context.Background(), nil, c, c.Key(filepath.Base(file)), file); err != nil {
		t.Fatal(err)
	}
	if gotPath != "/zaxira/savdo/baza-20261207-120000.db" || gotBody != "SQLITE" || !strings.HasPrefix(gotAuth, "AWS4-HMAC-SHA256 Credential=AK/") ||
		gotSHA != fmt.Sprintf("%x", sha256.Sum256([]byte("SQLITE"))) {
		t.Fatalf("path %s body %q auth %s", gotPath, gotBody, gotAuth)
	}
	if strings.Contains(gotAuth, "SK") {
		t.Fatal("maxfiy kalit sarlavhaga tushdi")
	}
	err := PutBytes(context.Background(), nil, c, c.Key("deny.txt"), []byte("x"))
	if err == nil || !strings.Contains(err.Error(), "403 AccessDenied: Access Denied") {
		t.Fatalf("xato: %v", err)
	}
	if err := (Config{Endpoint: "ftp://x", Bucket: "b", AccessKey: "a", SecretKey: "s"}).Validate(); err == nil {
		t.Fatal("ftp qabul qilindi")
	}
}
