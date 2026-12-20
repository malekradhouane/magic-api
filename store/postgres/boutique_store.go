package postgres

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"

	"github.com/malekradhouane/magic/errs"
	"github.com/malekradhouane/magic/pkg/interfaces"
	"github.com/malekradhouane/magic/store/types"
)

var (
	_ types.BoutiqueStore = &BoutiqueStore{}

	theBoutiqueStoreMtx sync.Mutex
	theBoutiqueStore    *BoutiqueStore
)

type BoutiqueStore struct {
	*Client
}

func NewBoutiqueStore() (*BoutiqueStore, error) {
	theBoutiqueStoreMtx.Lock()
	defer theBoutiqueStoreMtx.Unlock()

	if theBoutiqueStore != nil {
		return theBoutiqueStore, nil
	}
	if err := MustClientInitialized(client); err != nil {
		return nil, err
	}
	theBoutiqueStore = &BoutiqueStore{Client: client}
	logrus.Info("BoutiqueStore created")
	return theBoutiqueStore, nil
}

func (bs *BoutiqueStore) Create(ctx context.Context, store *interfaces.Boutique) (*interfaces.Boutique, error) {
	if store == nil {
		return nil, fmt.Errorf("store is nil")
	}
	if store.ID == uuid.Nil {
		store.ID = uuid.New()
	}
	if err := bs.db(ctx).Create(store).Error; err != nil {
		return nil, fmt.Errorf("failed to create store: %w", err)
	}
	return store, nil
}

func (bs *BoutiqueStore) GetByID(ctx context.Context, id string) (*interfaces.Boutique, error) {
	s := new(interfaces.Boutique)
	err := bs.db(ctx).Where("id = ?", id).Take(s).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errs.ErrNoSuchEntity
		}
		return nil, fmt.Errorf("failed to get store: %w", err)
	}
	return s, nil
}

func (bs *BoutiqueStore) List(ctx context.Context, activeOnly bool) ([]*interfaces.Boutique, error) {
	var stores []*interfaces.Boutique
	q := bs.db(ctx).Order("position ASC, name ASC")
	if activeOnly {
		q = q.Where("is_active = ?", true)
	}
	if err := q.Find(&stores).Error; err != nil {
		return nil, fmt.Errorf("failed to list stores: %w", err)
	}
	return stores, nil
}

func (bs *BoutiqueStore) Update(ctx context.Context, id string, fields map[string]interface{}) (*interfaces.Boutique, error) {
	if err := bs.db(ctx).Model(&interfaces.Boutique{}).Where("id = ?", id).Updates(fields).Error; err != nil {
		return nil, fmt.Errorf("failed to update store: %w", err)
	}
	return bs.GetByID(ctx, id)
}

func (bs *BoutiqueStore) Delete(ctx context.Context, id string) error {
	res := bs.db(ctx).Where("id = ?", id).Delete(&interfaces.Boutique{})
	if res.Error != nil {
		return fmt.Errorf("failed to delete store: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return errs.ErrNoSuchEntity
	}
	return nil
}
