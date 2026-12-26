package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestParseDpPercent(t *testing.T) {
	kasus := []struct {
		raw  string
		want int
	}{
		{"", 30},
		{`30`, 30},
		{`50`, 50},
		{`"50"`, 50},
		{`" 40 "`, 40},
		{`0`, 30},
		{`-10`, 30},
		{`101`, 30},
		{`"abc"`, 30},
		{`true`, 30},
		{`null`, 30},
	}
	for _, k := range kasus {
		if got := parseDpPercent([]byte(k.raw)); got != k.want {
			t.Errorf("parseDpPercent(%s) = %d, harap %d", k.raw, got, k.want)
		}
	}
}

func TestWriteJSON(t *testing.T) {
	rr := httptest.NewRecorder()
	writeJSON(rr, http.StatusCreated, map[string]string{"code": "BK-ABC123"})
	if rr.Code != http.StatusCreated {
		t.Fatalf("status = %d", rr.Code)
	}
	if ct := rr.Header().Get("Content-Type"); ct != "application/json; charset=utf-8" {
		t.Fatalf("content-type = %q", ct)
	}
	var body map[string]string
	if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
		t.Fatalf("body bukan JSON: %v", err)
	}
	if body["code"] != "BK-ABC123" {
		t.Fatalf("body = %v", body)
	}
}

func TestErrJSON(t *testing.T) {
	rr := httptest.NewRecorder()
	errJSON(rr, http.StatusConflict, "slot sudah diambil")
	if rr.Code != http.StatusConflict {
		t.Fatalf("status = %d", rr.Code)
	}
	var body map[string]string
	if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["error"] != "slot sudah diambil" {
		t.Fatalf("body = %v", body)
	}
}
