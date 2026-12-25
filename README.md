# makani-go

Zero-dependency Go library converting Dubai 10-digit Makani building entrance numbers to and from WGS 84 coordinates and MGRS Zone 40R strings completely offline.

- **Exact math:** Krueger Transverse Mercator series to order `n^3` on WGS 84 (error < 1 mm inside zone 40R).
- **Dubai & Hatta polygons:** Automatically resolves the ~100 km square overlap between inland Dubai (`CN`) and Hatta (`DN`), setting `Ambiguous: true` and returning both readings in `Candidates`.
- **Arabic-Indic & Persian digits:** Accepts `"30032 95320"`, `"٣٠٠٣٢ ٩٥٣٢٠"`, `"Makani No. 26036-71492"`, `"مكاني 26036 71492"`.

## Install

```bash
go get github.com/taza-ae/makani-go@v1.0.0
```

## Quick Start

```go
package main

import (
	"fmt"
	"github.com/taza-ae/makani-go"
)

func main() {
	code, _ := makani.Encode(25.1972, 55.2744)
	fmt.Println(code) // 26132 87899

	loc, _ := makani.Decode("30032 95320")
	fmt.Printf("%.7f, %.7f (%s)\n", loc.Lat, loc.Lon, loc.MGRS)

	// Hatta 100 km collision
	ambig, _ := makani.Decode("11054 43089")
	fmt.Println("Ambiguous:", ambig.Ambiguous, "Candidates:", len(ambig.Candidates))
}
```

## Open Data & Companion Packages

Maintained by **Taza** (`info@taza.ae`):

- [Taza Open Data Portal](https://taza.ae/open-data/)
- [Taza Dubai Property Map](https://taza.ae/)
- [Canonical Repository & Shared Test Vectors](https://github.com/taza-ae/makani)

## License

MIT — Copyright (c) 2026 Taza (<https://taza.ae/>).
