// Package makani converts Dubai 10-digit Makani building entrance numbers
// to and from WGS 84 coordinates and MGRS Zone 40R strings completely offline.
//
// Zero external dependencies. Implements the Krueger Transverse Mercator series
// to order n^3 on WGS 84 (error < 1 mm inside zone 40R), including Dubai
// mainland and Hatta enclave polygon disambiguation (~100 km square overlap).
//
// The JavaScript and Python library with the shared test vectors is
// https://github.com/taza-ae/makani.
//
// Source: Taza (https://taza.ae), makani-go. MIT licence.
package makani

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

const (
	aAxis        = 6378137.0
	f            = 1.0 / 298.257223563
	nVal         = f / (2.0 - f)
	k0           = 0.9996
	falseEasting = 500000.0
	lon0         = 57.0 * math.Pi / 180.0
	colLetters   = "ABCDEFGH"
	rowLetters   = "ABCDEFGHJKLMNPQRSTUV"
	rowOffset    = 5
)

var (
	eVal  = math.Sqrt(f * (2.0 - f))
	n2    = nVal * nVal
	n3    = n2 * nVal
	aCoef = (aAxis / (1.0 + nVal)) * (1.0 + n2/4.0 + (n2*n2)/64.0)
	alpha = [3]float64{
		nVal/2.0 - (2.0*n2)/3.0 + (5.0*n3)/16.0,
		(13.0*n2)/48.0 - (3.0*n3)/5.0,
		(61.0 * n3) / 240.0,
	}
	beta = [3]float64{
		nVal/2.0 - (2.0*n2)/3.0 + (37.0*n3)/96.0,
		n2/48.0 + n3/15.0,
		(17.0 * n3) / 480.0,
	}
	delta = [3]float64{
		2.0*nVal - (2.0*n2)/3.0 - 2.0*n3,
		(7.0*n2)/3.0 - (8.0*n3)/5.0,
		(56.0 * n3) / 15.0,
	}

	// DubaiRegion is a coarse (lon, lat) polygon covering mainland Dubai.
	DubaiRegion = [][2]float64{
		{54.76, 25.14}, {54.84, 24.94}, {54.88, 24.90}, {55.20, 24.65},
		{55.335, 24.61}, {55.53, 24.64}, {55.75, 24.75}, {55.64, 25.22},
		{55.26, 25.40}, {55.20, 25.40}, {54.89, 25.26},
	}

	// HattaRegion is a coarse (lon, lat) polygon covering the Hatta enclave.
	HattaRegion = [][2]float64{
		{56.05, 24.88}, {56.07, 24.73}, {56.115, 24.725}, {56.215, 24.78}, {56.22, 24.86},
	}

	// Spaces include the Unicode space separators (no-break, thin, narrow), as in the JavaScript library.
	prefixRe    = regexp.MustCompile(`(?i)^(makani|مكاني)[\s\p{Z}]*(no\.?|number|رقم)?[\s\p{Z}]*:?[\s\p{Z}]*`)
	separatorRe = regexp.MustCompile(`[\s\p{Z}\x{200E}\x{200F}\x{FEFF}\-_.,/]+`)
	tenDigitsRe = regexp.MustCompile(`^\d{10}$`)
	mgrsRe      = regexp.MustCompile(`^40R([A-H])([A-V])(\d{5})(\d{5})$`)

	// ErrInvalidFormat is returned when input is not a valid 10-digit Makani code.
	ErrInvalidFormat = errors.New("makani: expected 10 digits, e.g. 26036 71492")
	// ErrOutOfZone is returned when coordinates lie outside UTM Zone 40R.
	ErrOutOfZone = errors.New("makani: point is outside grid zone 40R (54-60 E, 24-32 N)")
	// ErrOutsideDubai is returned when no 100 km square reading falls inside Dubai or Hatta.
	ErrOutsideDubai = errors.New("makani: no reading falls inside Dubai or Hatta")
	// ErrInvalidMGRS is returned when an MGRS reference is invalid or outside zone 40R.
	ErrInvalidMGRS = errors.New("makani: expected a 1 m MGRS reference in zone 40R, e.g. 40R CN 26036 71492")
)

// Candidate represents one 100 km square reading of a 10-digit Makani code.
type Candidate struct {
	Lat      float64 `json:"lat"`
	Lon      float64 `json:"lon"`
	Square   string  `json:"square"`
	MGRS     string  `json:"mgrs"`
	Easting  int     `json:"easting"`
	Northing int     `json:"northing"`
	Region   string  `json:"region"`
}

// Decoded represents the primary decoded location and any overlapping candidates (e.g. Hatta).
type Decoded struct {
	Lat        float64     `json:"lat"`
	Lon        float64     `json:"lon"`
	Square     string      `json:"square"`
	MGRS       string      `json:"mgrs"`
	Easting    int         `json:"easting"`
	Northing   int         `json:"northing"`
	Region     string      `json:"region"`
	Ambiguous  bool        `json:"ambiguous"`
	Candidates []Candidate `json:"candidates"`
}

// MGRSLocation holds the decoded coordinates and 10-digit Makani code for an MGRS string.
type MGRSLocation struct {
	Lat    float64 `json:"lat"`
	Lon    float64 `json:"lon"`
	Makani string  `json:"makani"`
}

func round7(x float64) float64 {
	return math.Round(x*1e7) / 1e7
}

// ToUTM converts WGS 84 (lat, lon) in degrees to UTM Zone 40N (easting, northing) in metres.
func ToUTM(lat, lon float64) (float64, float64, error) {
	if lat < -80 || lat > 84 || lon < -180 || lon > 180 {
		return 0, 0, ErrOutOfZone
	}
	phi := lat * math.Pi / 180.0
	lam := lon*math.Pi/180.0 - lon0
	s := math.Sin(phi)
	t := math.Sinh(math.Atanh(s) - eVal*math.Atanh(eVal*s))
	xiP := math.Atan2(t, math.Cos(lam))
	etaP := math.Atanh(math.Sin(lam) / math.Sqrt(1.0+t*t))
	xi, eta := xiP, etaP
	for i, ak := range alpha {
		j := float64(i + 1)
		xi += ak * math.Sin(2*j*xiP) * math.Cosh(2*j*etaP)
		eta += ak * math.Cos(2*j*xiP) * math.Sinh(2*j*etaP)
	}
	return falseEasting + k0*aCoef*eta, k0 * aCoef * xi, nil
}

// FromUTM converts UTM Zone 40N (easting, northing) in metres to WGS 84 (lat, lon) degrees.
func FromUTM(easting, northing float64) (float64, float64) {
	xi := northing / (k0 * aCoef)
	eta := (easting - falseEasting) / (k0 * aCoef)
	xiP, etaP := xi, eta
	for i, bk := range beta {
		j := float64(i + 1)
		xiP -= bk * math.Sin(2*j*xi) * math.Cosh(2*j*eta)
		etaP -= bk * math.Cos(2*j*xi) * math.Sinh(2*j*eta)
	}
	chi := math.Asin(math.Sin(xiP) / math.Cosh(etaP))
	phi := chi
	for i, dk := range delta {
		phi += dk * math.Sin(2*float64(i+1)*chi)
	}
	lam := math.Atan2(math.Sinh(etaP), math.Cos(xiP))
	return phi * 180.0 / math.Pi, (lam + lon0) * 180.0 / math.Pi
}

func squareCode(easting, northing int) string {
	col := easting / 100000
	row := northing / 100000
	return string([]byte{colLetters[col-1], rowLetters[(row+rowOffset)%20]})
}

func inside(poly [][2]float64, lon, lat float64) bool {
	hit := false
	j := len(poly) - 1
	for i := 0; i < len(poly); i++ {
		xi, yi := poly[i][0], poly[i][1]
		xj, yj := poly[j][0], poly[j][1]
		if (yi > lat) != (yj > lat) && lon < (xj-xi)*(lat-yi)/(yj-yi)+xi {
			hit = !hit
		}
		j = i
	}
	return hit
}

// InDubai reports whether (lat, lon) falls inside the coarse Dubai mainland or Hatta polygon.
func InDubai(lat, lon float64) bool {
	return inside(DubaiRegion, lon, lat) || inside(HattaRegion, lon, lat)
}

func regionOf(lat, lon float64) string {
	if inside(DubaiRegion, lon, lat) {
		return "dubai"
	}
	if inside(HattaRegion, lon, lat) {
		return "hatta"
	}
	return ""
}

// WesternDigits converts Eastern Arabic and Persian digits in s to ASCII 0-9.
func WesternDigits(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch {
		case r >= '٠' && r <= '٩':
			b.WriteRune('0' + (r - '٠'))
		case r >= '۰' && r <= '۹':
			b.WriteRune('0' + (r - '۰'))
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// Parse extracts the 5-digit easting and 5-digit northing integers from a Makani string.
func Parse(text string) (int, int, error) {
	s := strings.TrimSpace(WesternDigits(text))
	s = prefixRe.ReplaceAllString(s, "")
	s = separatorRe.ReplaceAllString(s, "")
	if !tenDigitsRe.MatchString(s) {
		return 0, 0, ErrInvalidFormat
	}
	ed, _ := strconv.Atoi(s[:5])
	nd, _ := strconv.Atoi(s[5:])
	return ed, nd, nil
}

// Format normalises any accepted Makani spelling to "EEEEE NNNNN".
func Format(text string) (string, error) {
	ed, nd, err := Parse(text)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%05d %05d", ed, nd), nil
}

func roundMetres(lat, lon float64) (int, int, error) {
	if lon < 54 || lon >= 60 || lat < 24 || lat >= 32 {
		return 0, 0, ErrOutOfZone
	}
	e, n, err := ToUTM(lat, lon)
	if err != nil {
		return 0, 0, err
	}
	return int(math.Floor(e + 0.5)), int(math.Floor(n + 0.5)), nil
}

// Encode converts WGS 84 (lat, lon) in UTM Zone 40R to a 10-digit Makani code ("EEEEE NNNNN").
func Encode(lat, lon float64) (string, error) {
	e, n, err := roundMetres(lat, lon)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%05d %05d", e%100000, n%100000), nil
}

// ToMGRS converts WGS 84 (lat, lon) in Zone 40R to a 1 m MGRS string (e.g. "40R CN 26132 87899").
func ToMGRS(lat, lon float64) (string, error) {
	e, n, err := roundMetres(lat, lon)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("40R %s %05d %05d", squareCode(e, n), e%100000, n%100000), nil
}

// MakaniToMGRS converts a 10-digit Makani number to an MGRS Zone 40R string.
// If squareOverride is non-empty, it is used directly instead of decoding.
func MakaniToMGRS(text, squareOverride string) (string, error) {
	ed, nd, err := Parse(text)
	if err != nil {
		return "", err
	}
	sq := strings.ToUpper(strings.TrimSpace(squareOverride))
	if sq == "" {
		d, err := Decode(text)
		if err != nil {
			return "", err
		}
		sq = d.Square
	}
	return fmt.Sprintf("40R %s %05d %05d", sq, ed, nd), nil
}

func buildCandidate(ed, nd, col, row int) Candidate {
	e := col*100000 + ed
	n := row*100000 + nd
	lat, lon := FromUTM(float64(e), float64(n))
	sq := squareCode(e, n)
	return Candidate{
		Lat:      round7(lat),
		Lon:      round7(lon),
		Square:   sq,
		MGRS:     fmt.Sprintf("40R %s %05d %05d", sq, ed, nd),
		Easting:  e,
		Northing: n,
		Region:   regionOf(lat, lon),
	}
}

func regionRank(reg string) int {
	switch reg {
	case "dubai":
		return 0
	case "hatta":
		return 1
	default:
		return 2
	}
}

// DecodeAll returns all six 100 km square readings around Dubai, ranked best first.
func DecodeAll(text string) ([]Candidate, error) {
	ed, nd, err := Parse(text)
	if err != nil {
		return nil, err
	}
	out := make([]Candidate, 0, 6)
	for _, row := range []int{27, 28} {
		for _, col := range []int{2, 3, 4} {
			out = append(out, buildCandidate(ed, nd, col, row))
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		ri, rj := regionRank(out[i].Region), regionRank(out[j].Region)
		if ri != rj {
			return ri < rj
		}
		pi, pj := 0, 0
		if out[i].Northing/100000 != 27 {
			pi = 1
		}
		if out[j].Northing/100000 != 27 {
			pj = 1
		}
		if pi != pj {
			return pi < pj
		}
		ci, cj := 0, 0
		if out[i].Easting/100000 != 3 {
			ci = 1
		}
		if out[j].Easting/100000 != 3 {
			cj = 1
		}
		return ci < cj
	})
	return out, nil
}

// Decode converts a 10-digit Dubai Makani number into WGS 84 coordinates and MGRS string.
// When Hatta (DN) collides with inland mainland Dubai (CN), Ambiguous is true and both
// candidates are returned in Candidates (mainland first).
func Decode(text string) (Decoded, error) {
	all, err := DecodeAll(text)
	if err != nil {
		return Decoded{}, err
	}
	var hits []Candidate
	for _, c := range all {
		if c.Region != "" {
			hits = append(hits, c)
		}
	}
	if len(hits) == 0 {
		return Decoded{}, ErrOutsideDubai
	}
	best := hits[0]
	return Decoded{
		Lat:        best.Lat,
		Lon:        best.Lon,
		Square:     best.Square,
		MGRS:       best.MGRS,
		Easting:    best.Easting,
		Northing:   best.Northing,
		Region:     best.Region,
		Ambiguous:  len(hits) > 1,
		Candidates: hits,
	}, nil
}

// IsValid reports whether text is a 10-digit Makani number with at least one reading in Dubai.
func IsValid(text string) bool {
	all, err := DecodeAll(text)
	if err != nil {
		return false
	}
	for _, c := range all {
		if c.Region != "" {
			return true
		}
	}
	return false
}

// FromMGRS parses a 1 m MGRS Zone 40R string (e.g. "40R CN 26036 71492") into coordinates and Makani.
func FromMGRS(text string) (MGRSLocation, error) {
	s := strings.ToUpper(strings.Join(strings.Fields(WesternDigits(text)), ""))
	m := mgrsRe.FindStringSubmatch(s)
	if m == nil {
		return MGRSLocation{}, ErrInvalidMGRS
	}
	col := strings.IndexByte(colLetters, m[1][0]) + 1
	rowIdx := strings.IndexByte(rowLetters, m[2][0])
	if col <= 0 || rowIdx < 0 {
		return MGRSLocation{}, ErrInvalidMGRS
	}
	ed, _ := strconv.Atoi(m[3])
	nd, _ := strconv.Atoi(m[4])
	for row := 26; row < 36; row++ {
		if (row+rowOffset)%20 == rowIdx {
			c := buildCandidate(ed, nd, col, row)
			if c.Lat >= 24 && c.Lat < 32 {
				return MGRSLocation{
					Lat:    c.Lat,
					Lon:    c.Lon,
					Makani: fmt.Sprintf("%05d %05d", ed, nd),
				}, nil
			}
		}
	}
	return MGRSLocation{}, ErrInvalidMGRS
}

// MakaniURL returns the official makani.ae map URL for a Makani number.
func MakaniURL(text string) (string, error) {
	formatted, err := Format(text)
	if err != nil {
		return "", err
	}
	return "https://www.makani.ae/q?l=E&m=" + strings.ReplaceAll(formatted, " ", "%20"), nil
}

// TazaURL returns a Taza Dubai map deep-link for a Makani number.
func TazaURL(text string, zoom int) (string, error) {
	d, err := Decode(text)
	if err != nil {
		return "", err
	}
	return TazaURLCoords(d.Lat, d.Lon, zoom), nil
}

// TazaURLCoords returns a Taza Dubai map deep-link for WGS 84 coordinates.
func TazaURLCoords(lat, lon float64, zoom int) string {
	return fmt.Sprintf("https://taza.ae/map/#@%.5f,%.5f,%dz", lat, lon, zoom)
}
