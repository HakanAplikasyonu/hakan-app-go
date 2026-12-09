package entegrator_test

import (
	"testing"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/entegrator"
	periodsrepository "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/periods/repository"
)

// #1130: the worker's period guard also guards integrator status changes.
// The service finds that out by a type assertion, so a signature drift would
// silently write statuses into locked periods again.
func TestPeriodGuardGuardsStatusChanges(t *testing.T) {
	var g any = periodsrepository.NewRecurringGuard()
	if _, ok := g.(entegrator.StatusGuard); !ok {
		t.Fatal("periods/repository.Guard does not implement entegrator.StatusGuard")
	}
	var plain any = periodsrepository.NewGuard()
	if _, ok := plain.(entegrator.StatusGuard); !ok {
		t.Fatal("periods/repository.Guard does not implement entegrator.StatusGuard")
	}
}
