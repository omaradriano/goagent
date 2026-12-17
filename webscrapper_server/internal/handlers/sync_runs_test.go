package handlers

import (
	"context"
	"testing"
	"time"

	"github.com/omaradriano/cobranzawebscrapper_server/internal/models"
	"github.com/omaradriano/cobranzawebscrapper_server/internal/repository"
)

type syncRecorder struct {
	repository.SyncRepository
	eventos []models.SyncEvento
}

func (r *syncRecorder) LogEventos(_ context.Context, eventos []models.SyncEvento) error {
	r.eventos = append(r.eventos, eventos...)
	return nil
}

func TestRecordResyncEventosFechaDeCobro(t *testing.T) {
	original := deps
	t.Cleanup(func() { deps = original })

	// El cálculo de la BD usa medianoche de México y el recibo del portal, mediodía UTC.
	mexico := time.FixedZone("CST", -6*3600)
	estimada := time.Date(2026, 12, 21, 0, 0, 0, 0, mexico)
	recibo, ok := parseUltimoPago("2026-12-21")
	if !ok {
		t.Fatal("fecha de recibo inválida")
	}
	siguiente, _ := parseUltimoPago("2027-01-21")
	for _, tt := range []struct {
		nombre         string
		antes, despues *time.Time
		estatus        string
		evento         string
	}{
		{"renovación con el mismo vencimiento", &estimada, &recibo, "En Vigor", ""},
		{"mismo día con cambio de estatus", &estimada, &recibo, "Vigor Prorrogado", models.SyncEventoEstatus},
		{"avance al siguiente periodo", &recibo, &siguiente, "En Vigor", models.SyncEventoPago},
		{"retroceso", &siguiente, &recibo, "En Vigor", ""},
		{"sin fecha anterior", nil, &recibo, "En Vigor", ""},
		{"sin fecha nueva", &recibo, nil, "En Vigor", ""},
	} {
		t.Run(tt.nombre, func(t *testing.T) {
			rec := &syncRecorder{}
			deps = &Deps{SyncRepo: rec}
			recordResyncEventos(context.Background(), 1, nil, 2, "En Vigor", tt.estatus, tt.antes, tt.despues)
			if tt.evento == "" {
				if len(rec.eventos) != 0 {
					t.Fatalf("evento inesperado: %s", rec.eventos[0].Tipo)
				}
				return
			}
			if len(rec.eventos) != 1 || rec.eventos[0].Tipo != tt.evento {
				t.Fatalf("se esperaba solo %s, recibido %+v", tt.evento, rec.eventos)
			}
			e := rec.eventos[0]
			if e.Tipo == models.SyncEventoPago && (*e.ValorAnterior != "2026-12-21" || *e.ValorNuevo != "2027-01-21") {
				t.Errorf("fechas incorrectas: %s → %s", *e.ValorAnterior, *e.ValorNuevo)
			}
		})
	}
}
