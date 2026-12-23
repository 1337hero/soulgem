package main

import (
	"fmt"
	"math"
	"os"

	"soulgem/internal/nif"
)

type band struct {
	name       string
	minZ, maxZ float64
}

func main() {
	bands := []band{
		{"chest", 106, 114},
		{"breast", 96, 106},
		{"waist", 90, 97},
		{"hips", 84, 92},
		{"butt", 82, 92},
		{"thighs", 72, 80},
	}
	for _, path := range os.Args[1:] {
		f, err := nif.Open(path, nil)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Println("==", path)
		for _, shape := range f.Shapes {
			if len(shape.Positions) < 1000 {
				continue
			}
			fmt.Printf("  shape %q (%d verts)\n", shape.Name, len(shape.Positions))
			for _, b := range bands {
				var sx, sy, r, front, back float64
				var n int
				for _, p := range shape.Positions {
					if p[2] >= b.minZ && p[2] < b.maxZ {
						sx = math.Max(sx, math.Abs(p[0]))
						sy = math.Max(sy, math.Abs(p[1]))
						front = math.Max(front, p[1])
						back = math.Min(back, p[1])
						r += math.Hypot(p[0], p[1])
						n++
					}
				}
				if n == 0 {
					continue
				}
				fmt.Printf("    %-6s z=[%3.0f,%3.0f] halfwidth=%.1f front=%.1f back=%.1f meanR=%.1f\n",
					b.name, b.minZ, b.maxZ, sx, front, back, r/float64(n))
			}
		}
	}
}
