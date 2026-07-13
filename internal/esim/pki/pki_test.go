package pki

import (
	"encoding/hex"
	"testing"
)

func TestLookupCertificateIssuerKnownPrefix(t *testing.T) {
	// 81370f 是内嵌 ci.json 中的 GSMA RSP2 Root CI1。
	got := LookupCertificateIssuer("81370f")
	want := "GSM Association - RSP2 Root CI1"
	if got != want {
		t.Fatalf("LookupCertificateIssuer(81370f) = %q, want %q", got, want)
	}
}

func TestLookupCertificateIssuerMatchesOnPrefix(t *testing.T) {
	// 真实 keyID 通常比字典中的前缀更长，应按前缀匹配。
	got := LookupCertificateIssuer("81370fdeadbeef")
	want := "GSM Association - RSP2 Root CI1"
	if got != want {
		t.Fatalf("LookupCertificateIssuer(81370fdeadbeef) = %q, want %q", got, want)
	}
}

func TestLookupCertificateIssuerUnknownReturnsInput(t *testing.T) {
	unknown := "ffffffffffff"
	if got := LookupCertificateIssuer(unknown); got != unknown {
		t.Fatalf("LookupCertificateIssuer(unknown) = %q, want %q", got, unknown)
	}
}

func TestLookupCertificateIssuersBatch(t *testing.T) {
	known, err := hex.DecodeString("81370f")
	if err != nil {
		t.Fatal(err)
	}
	unknown := []byte{0xff, 0xff, 0xff}

	got := LookupCertificateIssuers([][]byte{known, unknown})
	if len(got) != 2 {
		t.Fatalf("LookupCertificateIssuers len = %d, want 2", len(got))
	}
	if got[0] != "GSM Association - RSP2 Root CI1" {
		t.Errorf("got[0] = %q, want issuer name", got[0])
	}
	if got[1] != "ffffff" {
		t.Errorf("got[1] = %q, want hex of unknown key id", got[1])
	}
}

func TestLookupCertificateIssuersEmpty(t *testing.T) {
	got := LookupCertificateIssuers(nil)
	if got == nil {
		t.Fatal("LookupCertificateIssuers(nil) = nil, want non-nil empty slice")
	}
	if len(got) != 0 {
		t.Fatalf("LookupCertificateIssuers(nil) len = %d, want 0", len(got))
	}
}

func TestLookupManufacturerKnownEUM(t *testing.T) {
	// 89049032 属于 Giesecke+Devrient (DE)。EID 前 8 位是 EUM 前缀。
	eid := "89049032" + "0000000000000000000000000000000000000000"
	got := LookupManufacturer(eid, "")
	want := "Giesecke+Devrient GmbH " + regionFlag("DE")
	if got != want {
		t.Fatalf("LookupManufacturer = %q, want %q", got, want)
	}
}

func TestLookupManufacturerUsesLocationFlagFromSAS(t *testing.T) {
	// sasAccreditationNumber 前 5 位 GD-MM 映射到 CA (加拿大)。
	eid := "89049032" + "0000000000000000000000000000000000000000"
	got := LookupManufacturer(eid, "GD-MM-12345")
	want := "Giesecke+Devrient GmbH " + regionFlag("CA")
	if got != want {
		t.Fatalf("LookupManufacturer with SAS = %q, want %q", got, want)
	}
}

func TestLookupManufacturerUnknownSASFallsBackToRegion(t *testing.T) {
	eid := "89049032" + "0000000000000000000000000000000000000000"
	got := LookupManufacturer(eid, "ZZZZZ-9999")
	want := "Giesecke+Devrient GmbH " + regionFlag("DE")
	if got != want {
		t.Fatalf("LookupManufacturer with unknown SAS = %q, want %q", got, want)
	}
}

func TestLookupManufacturerShortEID(t *testing.T) {
	if got := LookupManufacturer("8904", ""); got != "" {
		t.Fatalf("LookupManufacturer(short) = %q, want empty", got)
	}
}

func TestLookupManufacturerUnknownEUM(t *testing.T) {
	eid := "00000000" + "0000000000000000000000000000000000000000"
	if got := LookupManufacturer(eid, ""); got != "" {
		t.Fatalf("LookupManufacturer(unknown) = %q, want empty", got)
	}
}

func TestRegionFlag(t *testing.T) {
	tests := []struct {
		code string
		want string
	}{
		{"DE", "\U0001F1E9\U0001F1EA"},
		{"US", "\U0001F1FA\U0001F1F8"},
		{"FR", "\U0001F1EB\U0001F1F7"},
	}
	for _, tt := range tests {
		if got := regionFlag(tt.code); got != tt.want {
			t.Errorf("regionFlag(%q) = %q, want %q", tt.code, got, tt.want)
		}
	}
}

func TestRegionFlagShortCode(t *testing.T) {
	if got := regionFlag("D"); got != "" {
		t.Errorf("regionFlag(short) = %q, want empty", got)
	}
	if got := regionFlag(""); got != "" {
		t.Errorf("regionFlag(empty) = %q, want empty", got)
	}
}
