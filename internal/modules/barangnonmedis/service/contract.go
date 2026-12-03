package service

import (
	"api-simrs/internal/modules/barangnonmedis/model"
	"api-simrs/internal/shared/response"
	"context"
)

type BarangService interface {
	List(ctx context.Context, filter model.Filter) (response.Paging, error)
	Get(ctx context.Context, kode string) (model.Barang, error)
	ListJenis(ctx context.Context) ([]model.JenisRingkas, error)
	// ListByJenis barang dalam satu jenis; 404 bila jenis tidak ada.
	ListByJenis(ctx context.Context, kodeJenis string, filter model.Filter) (model.BarangPerJenis, error)
	ListSatuan(ctx context.Context) ([]model.Satuan, error)

	Create(ctx context.Context, input model.BarangInput) (model.Barang, error)
	Update(ctx context.Context, kode string, input model.BarangInput) (model.Barang, error)
	// Delete soft delete: status '0'. Data tetap ada dan bisa dipulihkan dengan Restore.
	Delete(ctx context.Context, kode string) (model.Barang, error)
	Restore(ctx context.Context, kode string) (model.Barang, error)
}
