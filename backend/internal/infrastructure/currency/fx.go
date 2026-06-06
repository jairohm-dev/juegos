package currency

import (
	"context"
	"strings"
	"sync"
	"time"
)

// Converter convierte montos entre monedas. Para producción usa un proveedor real.
// Aquí proveemos una implementación con caché en memoria y tasas estáticas
// como fallback, fácilmente reemplazable por una llamada HTTP.
type Converter interface {
	Convert(ctx context.Context, amount float64, from, to string) (float64, error)
}

type StaticConverter struct {
	mu        sync.RWMutex
	ratesUSD  map[string]float64 // currency -> rate per USD (USD = 1)
	updatedAt time.Time
}

func NewStaticConverter() *StaticConverter {
	return &StaticConverter{
		ratesUSD: map[string]float64{
			"USD": 1.00,
			"PEN": 3.75,
			"EUR": 0.92,
			"COP": 4100.0,
			"MXN": 17.0,
			"ARS": 950.0,
			"CLP": 920.0,
			"BRL": 5.10,
			"GBP": 0.79,
		},
		updatedAt: time.Now(),
	}
}

func (c *StaticConverter) Convert(_ context.Context, amount float64, from, to string) (float64, error) {
	from = strings.ToUpper(from)
	to = strings.ToUpper(to)
	if from == to {
		return amount, nil
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	rFrom, okF := c.ratesUSD[from]
	rTo, okT := c.ratesUSD[to]
	if !okF || !okT {
		return 0, ErrUnsupported
	}
	usd := amount / rFrom
	return usd * rTo, nil
}

// ErrUnsupported ocurre cuando alguna moneda no está soportada.
var ErrUnsupported = errInternal("unsupported currency")

type errInternal string

func (e errInternal) Error() string { return string(e) }
