//go:build !race

package http

import (
	"net/http/httptest"
	"testing"
)

func TestJSONAcceptSkipsMultipartAllocations(t *testing.T) {
	request := httptest.NewRequest("GET", "/graphql", nil)
	request.Header.Set("Accept", "application/graphql-response+json;q=1, application/json;q=0.8")
	allocations := testing.AllocsPerRun(100, func() {
		if negotiateMultipart(request, true, 0) != multipartNone {
			t.Fatal("JSON accepted as multipart")
		}
	})
	if allocations != 0 {
		t.Fatalf("JSON header allocated %v multipart objects", allocations)
	}
}

func TestPlainMultipartSkipsParameterParsing(t *testing.T) {
	request := httptest.NewRequest("POST", "/graphql", nil)
	request.Header.Set("Accept", "multipart/mixed;incrementalSpec=v0.2;q=0.1, MuLtIpArT/MiXeD ")
	if got := negotiateMultipart(request, true, 0); got != multipartLegacy {
		t.Fatalf("plain multipart should win over q=0.1, got %v", got)
	}
	request.Header.Set("Accept", " MuLtIpArT/MiXeD ")
	allocations := testing.AllocsPerRun(100, func() {
		if negotiateMultipart(request, false, 1) != multipartLegacy {
			t.Fatal("plain multipart rejected")
		}
	})
	if allocations != 0 {
		t.Fatalf("plain multipart allocated %v objects", allocations)
	}
}

func TestSimpleEncodingNegotiationAvoidsAllocations(t *testing.T) {
	request := httptest.NewRequest("GET", "/graphql", nil)
	request.Header.Set("Accept-Encoding", "gzip, br")
	transport := New(Config{EnableGzip: true, EnableBrotli: true})
	allocations := testing.AllocsPerRun(100, func() {
		encoding, identity := transport.negotiateEncoding(request)
		if encoding != "br" || !identity {
			t.Fatalf("encoding=%q identity=%v", encoding, identity)
		}
	})
	if allocations != 0 {
		t.Fatalf("simple codings allocated %v objects", allocations)
	}
}
