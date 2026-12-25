package makani

import (
	"encoding/json"
	"errors"
	"math"
	"os"
	"testing"
)

// sharedVectors mirrors testdata/vectors.json, the test cases of the
// JavaScript and Python library at https://github.com/taza-ae/makani.
type sharedVectors struct {
	ToleranceDeg float64 `json:"tolerance_deg"`
	Encode       []struct {
		Lat    float64 `json:"lat"`
		Lon    float64 `json:"lon"`
		Makani string  `json:"makani"`
		MGRS   string  `json:"mgrs"`
	} `json:"encode"`
	Decode []struct {
		Makani string  `json:"makani"`
		Lat    float64 `json:"lat"`
		Lon    float64 `json:"lon"`
		Square string  `json:"square"`
		Hatta  bool    `json:"hatta"`
	} `json:"decode"`
	DecodeAmbiguous []struct {
		Makani  string   `json:"makani"`
		Squares []string `json:"squares"`
	} `json:"decode_ambiguous"`
	DecodeOutside []string `json:"decode_outside"`
	Parse         []struct {
		In  string  `json:"in"`
		Out *string `json:"out"`
	} `json:"parse"`
	MGRS []struct {
		In     string `json:"in"`
		Makani string `json:"makani"`
	} `json:"mgrs"`
	URLs []struct {
		Makani    string `json:"makani"`
		MakaniURL string `json:"makani_url"`
	} `json:"urls"`
	TazaURL []struct {
		Lat float64 `json:"lat"`
		Lon float64 `json:"lon"`
		Out string  `json:"out"`
	} `json:"taza_url"`
}

func loadVectors(t *testing.T) sharedVectors {
	t.Helper()
	raw, err := os.ReadFile("testdata/vectors.json")
	if err != nil {
		t.Fatalf("read vectors: %v", err)
	}
	var v sharedVectors
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatalf("parse vectors: %v", err)
	}
	if len(v.Encode) < 300 || len(v.Decode) < 300 || v.ToleranceDeg <= 0 {
		t.Fatalf("vectors look incomplete: %d encode, %d decode", len(v.Encode), len(v.Decode))
	}
	return v
}

func TestSharedVectorsEncode(t *testing.T) {
	v := loadVectors(t)
	for _, c := range v.Encode {
		got, err := Encode(c.Lat, c.Lon)
		if err != nil || got != c.Makani {
			t.Errorf("Encode(%v, %v) = (%q, %v), want %q", c.Lat, c.Lon, got, err, c.Makani)
		}
		mgrs, err := ToMGRS(c.Lat, c.Lon)
		if err != nil || mgrs != c.MGRS {
			t.Errorf("ToMGRS(%v, %v) = (%q, %v), want %q", c.Lat, c.Lon, mgrs, err, c.MGRS)
		}
	}
}

func TestSharedVectorsDecode(t *testing.T) {
	v := loadVectors(t)
	for _, c := range v.Decode {
		d, err := Decode(c.Makani)
		if err != nil {
			t.Errorf("Decode(%q): %v", c.Makani, err)
			continue
		}
		hit := -1
		for i, x := range d.Candidates {
			if math.Abs(x.Lat-c.Lat) <= v.ToleranceDeg && math.Abs(x.Lon-c.Lon) <= v.ToleranceDeg {
				hit = i
				break
			}
		}
		if hit < 0 {
			t.Errorf("Decode(%q): no reading at (%v, %v), got %+v", c.Makani, c.Lat, c.Lon, d.Candidates)
			continue
		}
		if d.Candidates[hit].Square != c.Square {
			t.Errorf("Decode(%q): square %q, want %q", c.Makani, d.Candidates[hit].Square, c.Square)
		}
		if c.Hatta {
			if d.Candidates[hit].Region != "hatta" {
				t.Errorf("Decode(%q): region %q, want hatta", c.Makani, d.Candidates[hit].Region)
			}
		} else if hit != 0 {
			t.Errorf("Decode(%q): the expected reading is not first", c.Makani)
		}
	}
}

func TestSharedVectorsAmbiguousAndOutside(t *testing.T) {
	v := loadVectors(t)
	for _, c := range v.DecodeAmbiguous {
		d, err := Decode(c.Makani)
		if err != nil || !d.Ambiguous || len(d.Candidates) != len(c.Squares) {
			t.Errorf("Decode(%q) = (%+v, %v), want ambiguous with squares %v", c.Makani, d, err, c.Squares)
			continue
		}
		for i, sq := range c.Squares {
			if d.Candidates[i].Square != sq {
				t.Errorf("Decode(%q): reading %d is %q, want %q", c.Makani, i, d.Candidates[i].Square, sq)
			}
		}
	}
	for _, mk := range v.DecodeOutside {
		if IsValid(mk) {
			t.Errorf("IsValid(%q) = true, want false", mk)
		}
		if _, err := Decode(mk); !errors.Is(err, ErrOutsideDubai) {
			t.Errorf("Decode(%q) err = %v, want ErrOutsideDubai", mk, err)
		}
	}
}

func TestSharedVectorsParseAndLinks(t *testing.T) {
	v := loadVectors(t)
	for _, c := range v.Parse {
		got, err := Format(c.In)
		if c.Out == nil {
			if !errors.Is(err, ErrInvalidFormat) {
				t.Errorf("Format(%q) = (%q, %v), want ErrInvalidFormat", c.In, got, err)
			}
			if IsValid(c.In) {
				t.Errorf("IsValid(%q) = true, want false", c.In)
			}
			continue
		}
		if err != nil || got != *c.Out {
			t.Errorf("Format(%q) = (%q, %v), want %q", c.In, got, err, *c.Out)
		}
	}
	for _, c := range v.MGRS {
		got, err := FromMGRS(c.In)
		if err != nil || got.Makani != c.Makani {
			t.Errorf("FromMGRS(%q) = (%+v, %v), want makani %q", c.In, got, err, c.Makani)
		}
	}
	for _, c := range v.URLs {
		got, err := MakaniURL(c.Makani)
		if err != nil || got != c.MakaniURL {
			t.Errorf("MakaniURL(%q) = (%q, %v), want %q", c.Makani, got, err, c.MakaniURL)
		}
	}
	for _, c := range v.TazaURL {
		if got := TazaURLCoords(c.Lat, c.Lon, 16); got != c.Out {
			t.Errorf("TazaURLCoords(%v, %v, 16) = %q, want %q", c.Lat, c.Lon, got, c.Out)
		}
	}
}

func TestOutsideZoneAndUnicodeSpaces(t *testing.T) {
	for _, p := range [][2]float64{{25.2, 53.9}, {23.9, 55.3}, {51.5, -0.1}} {
		if _, err := Encode(p[0], p[1]); !errors.Is(err, ErrOutOfZone) {
			t.Errorf("Encode(%v, %v) err = %v, want ErrOutOfZone", p[0], p[1], err)
		}
	}
	// no-break space, thin space, narrow no-break space
	for _, in := range []string{"26036\u00a071492", "26036\u200971492", "Makani\u00a0No.\u202f26036 71492"} {
		if got, err := Format(in); err != nil || got != "26036 71492" {
			t.Errorf("Format(%q) = (%q, %v), want 26036 71492", in, got, err)
		}
	}
}
