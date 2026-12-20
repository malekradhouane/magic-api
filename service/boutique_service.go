package service

import (
	"context"
	"fmt"
	"math"
	"strings"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus"

	"github.com/malekradhouane/magic/api"
	"github.com/malekradhouane/magic/errs"
	"github.com/malekradhouane/magic/pkg/interfaces"
	"github.com/malekradhouane/magic/store/types"
)

type BoutiqueService struct {
	store  types.BoutiqueStore
	logger *logrus.Logger
}

func NewBoutiqueService(store types.BoutiqueStore, logger *logrus.Logger) *BoutiqueService {
	if logger == nil {
		logger = logrus.New()
	}
	return &BoutiqueService{store: store, logger: logger}
}

func (bs *BoutiqueService) ListPublic(ctx context.Context) ([]*interfaces.Boutique, error) {
	return bs.store.List(ctx, true)
}

func (bs *BoutiqueService) ListAdmin(ctx context.Context) ([]*interfaces.Boutique, error) {
	return bs.store.List(ctx, false)
}

func (bs *BoutiqueService) Get(ctx context.Context, id string) (*interfaces.Boutique, error) {
	if _, err := uuid.Parse(id); err != nil {
		return nil, errs.ErrNoSuchEntity
	}
	store, err := bs.store.GetByID(ctx, id)
	if err != nil {
		if errs.IsNoSuchEntityError(err) {
			return nil, errs.ErrNoSuchEntity
		}
		return nil, err
	}
	return store, nil
}

func (bs *BoutiqueService) Create(ctx context.Context, req *api.CreateBoutiqueRequest) (*interfaces.Boutique, error) {
	if err := validateBoutiqueCoords(req.Latitude, req.Longitude); err != nil {
		return nil, err
	}
	store := &interfaces.Boutique{
		Code:        strings.TrimSpace(req.Code),
		Name:        strings.TrimSpace(req.Name),
		City:        strings.TrimSpace(req.City),
		Area:        strings.TrimSpace(req.Area),
		Address:     strings.TrimSpace(req.Address),
		Gouvernorat: strings.TrimSpace(req.Gouvernorat),
		Phone:       strings.TrimSpace(req.Phone),
		Email:       strings.TrimSpace(req.Email),
		Hours:       strings.TrimSpace(req.Hours),
		Latitude:    req.Latitude,
		Longitude:   req.Longitude,
		IsActive:    req.IsActive,
		Position:    req.Position,
	}
	if store.Code == "" || store.Name == "" || store.City == "" || store.Address == "" || store.Gouvernorat == "" {
		return nil, fmt.Errorf("code, name, city, address and gouvernorat are required")
	}
	created, err := bs.store.Create(ctx, store)
	if err != nil {
		bs.logger.WithError(err).Error("Failed to create store")
		return nil, err
	}
	return created, nil
}

func (bs *BoutiqueService) Update(ctx context.Context, id string, req *api.UpdateBoutiqueRequest) (*interfaces.Boutique, error) {
	if _, err := uuid.Parse(id); err != nil {
		return nil, errs.ErrNoSuchEntity
	}
	fields := map[string]interface{}{}
	if req.Code != nil {
		fields["code"] = strings.TrimSpace(*req.Code)
	}
	if req.Name != nil {
		fields["name"] = strings.TrimSpace(*req.Name)
	}
	if req.City != nil {
		fields["city"] = strings.TrimSpace(*req.City)
	}
	if req.Area != nil {
		fields["area"] = strings.TrimSpace(*req.Area)
	}
	if req.Address != nil {
		fields["address"] = strings.TrimSpace(*req.Address)
	}
	if req.Gouvernorat != nil {
		fields["gouvernorat"] = strings.TrimSpace(*req.Gouvernorat)
	}
	if req.Phone != nil {
		fields["phone"] = strings.TrimSpace(*req.Phone)
	}
	if req.Email != nil {
		fields["email"] = strings.TrimSpace(*req.Email)
	}
	if req.Hours != nil {
		fields["hours"] = strings.TrimSpace(*req.Hours)
	}
	if req.Latitude != nil {
		fields["latitude"] = *req.Latitude
	}
	if req.Longitude != nil {
		fields["longitude"] = *req.Longitude
	}
	if req.Latitude != nil || req.Longitude != nil {
		current, err := bs.Get(ctx, id)
		if err != nil {
			return nil, err
		}
		lat, lng := current.Latitude, current.Longitude
		if req.Latitude != nil {
			lat = *req.Latitude
		}
		if req.Longitude != nil {
			lng = *req.Longitude
		}
		if err := validateBoutiqueCoords(lat, lng); err != nil {
			return nil, err
		}
	}
	if req.IsActive != nil {
		fields["is_active"] = *req.IsActive
	}
	if req.Position != nil {
		fields["position"] = *req.Position
	}
	if len(fields) == 0 {
		return bs.Get(ctx, id)
	}
	updated, err := bs.store.Update(ctx, id, fields)
	if err != nil {
		if errs.IsNoSuchEntityError(err) {
			return nil, errs.ErrNoSuchEntity
		}
		bs.logger.WithError(err).WithField("id", id).Error("Failed to update store")
		return nil, err
	}
	return updated, nil
}

func (bs *BoutiqueService) Delete(ctx context.Context, id string) error {
	if _, err := uuid.Parse(id); err != nil {
		return errs.ErrNoSuchEntity
	}
	if err := bs.store.Delete(ctx, id); err != nil {
		if errs.IsNoSuchEntityError(err) {
			return errs.ErrNoSuchEntity
		}
		bs.logger.WithError(err).WithField("id", id).Error("Failed to delete store")
		return err
	}
	return nil
}

func validateBoutiqueCoords(lat, lng float64) error {
	if math.IsNaN(lat) || math.IsNaN(lng) || lat < -90 || lat > 90 || lng < -180 || lng > 180 {
		return fmt.Errorf("invalid coordinates")
	}
	if lat == 0 && lng == 0 {
		return fmt.Errorf("coordinates are required")
	}
	return nil
}
