package makani

import (
	"errors"
	"math"
	"testing"
)

func TestBurjKhalifaReferenceVector(t *testing.T) {
	code, err := Encode(25.1972, 55.2744)
	if err != nil {
		t.Fatalf("Encode failed: %v", err)
	}
	if code != "26132 87899" {
		t.Fatalf("got %q, want %q", code, "26132 87899")
	}

	d, err := Decode(code)
	if err != nil {
		t.Fatalf("Decode failed: %v", err)
	}
	if math.Abs(d.Lat-25.1972035) > 2e-7 || math.Abs(d.Lon-55.2743971) > 2e-7 {
		t.Fatalf("coords mismatch: got (%f, %f)", d.Lat, d.Lon)
	}
	if d.Square != "CN" || d.MGRS != "40R CN 26132 87899" || d.Region != "dubai" || d.Ambiguous {
		t.Fatalf("unexpected decoded metadata: %+v", d)
	}
}

func TestDubaiMunicipalitySamples(t *testing.T) {
	c1, err := Encode(25.2646373680001, 55.3121682890001)
	if err != nil || c1 != "30032 95320" {
		t.Fatalf("sample 1 got (%q, %v), want 30032 95320", c1, err)
	}
	c2, err := Encode(25.2647474540001, 55.3115426040001)
	if err != nil || c2 != "29969 95333" {
		t.Fatalf("sample 2 got (%q, %v), want 29969 95333", c2, err)
	}
	d, err := Decode("30032 95320")
	if err != nil {
		t.Fatalf("Decode 30032 95320 failed: %v", err)
	}
	if math.Abs(d.Lat-25.2646384) > 2e-7 || math.Abs(d.Lon-55.3121655) > 2e-7 {
		t.Fatalf("unexpected coords: (%f, %f)", d.Lat, d.Lon)
	}
}

func TestHatta100KmCollision(t *testing.T) {
	for _, code := range []string{"11054 43089", "10000 45000"} {
		d, err := Decode(code)
		if err != nil {
			t.Fatalf("Decode(%q) failed: %v", code, err)
		}
		if !d.Ambiguous || len(d.Candidates) != 2 {
			t.Fatalf("expected ambiguous 2-candidate decode for %q, got %+v", code, d)
		}
		if d.Candidates[0].Region != "dubai" || d.Candidates[0].Square != "CN" {
			t.Fatalf("expected dubai/CN first, got %+v", d.Candidates[0])
		}
		if d.Candidates[1].Region != "hatta" || d.Candidates[1].Square != "DN" {
			t.Fatalf("expected hatta/DN second, got %+v", d.Candidates[1])
		}
	}

	hatta, err := FromMGRS("40R DN 11054 43089")
	if err != nil {
		t.Fatalf("FromMGRS failed: %v", err)
	}
	if math.Abs(hatta.Lat-24.8000013) > 2e-7 || math.Abs(hatta.Lon-56.1200003) > 2e-7 {
		t.Fatalf("Hatta MGRS mismatch: %+v", hatta)
	}
}

func TestWesternBNSquare(t *testing.T) {
	d, err := Decode("98450 69209")
	if err != nil {
		t.Fatalf("Decode BN failed: %v", err)
	}
	if d.Square != "BN" || d.Region != "dubai" || d.Ambiguous {
		t.Fatalf("unexpected BN decode: %+v", d)
	}
}

func TestArabicDigitsAndPrefixes(t *testing.T) {
	cases := []string{
		"2603671492",
		"26036-71492",
		"٢٦٠٣٦ ٧١٤٩٢",
		"Makani No. 26036 71492",
		"مكاني 26036 71492",
	}
	for _, in := range cases {
		got, err := Format(in)
		if err != nil || got != "26036 71492" {
			t.Fatalf("Format(%q) = (%q, %v), want 26036 71492", in, got, err)
		}
	}
}

func TestInvalidAndOutsideDubai(t *testing.T) {
	for _, bad := range []string{"26036 7149", "26036 714921", "abcde fghij", "abc 26036 71492", ""} {
		if _, err := Format(bad); !errors.Is(err, ErrInvalidFormat) {
			t.Fatalf("Format(%q) err = %v, want ErrInvalidFormat", bad, err)
		}
		if IsValid(bad) {
			t.Fatalf("IsValid(%q) = true, want false", bad)
		}
	}
	for _, out := range []string{"50000 20000", "70000 10000", "60000 99000"} {
		if IsValid(out) {
			t.Fatalf("IsValid(%q) = true, want false", out)
		}
		if _, err := Decode(out); !errors.Is(err, ErrOutsideDubai) {
			t.Fatalf("Decode(%q) err = %v, want ErrOutsideDubai", out, err)
		}
	}
}

func TestMGRSAndURLs(t *testing.T) {
	mgrs, err := ToMGRS(25.1972, 55.2744)
	if err != nil || mgrs != "40R CN 26132 87899" {
		t.Fatalf("ToMGRS got (%q, %v)", mgrs, err)
	}
	u, err := MakaniURL("26036 71492")
	if err != nil || u != "https://www.makani.ae/q?l=E&m=26036%2071492" {
		t.Fatalf("MakaniURL got (%q, %v)", u, err)
	}
	tu, err := TazaURL("26036 71492", 16)
	if err != nil || tu != "https://taza.ae/map/#@25.04909,55.27553,16z" {
		t.Fatalf("TazaURL got (%q, %v)", tu, err)
	}
}
