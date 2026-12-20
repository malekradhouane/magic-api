package interfaces

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Boutique is a physical MAGIC store (table: stores).
type Boutique struct {
	ID        uuid.UUID `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	CreatedAt time.Time `gorm:"not null;default:now()" json:"created_at"`
	UpdatedAt time.Time `gorm:"not null;default:now()" json:"updated_at"`

	Code        string  `gorm:"type:varchar(10);uniqueIndex;not null" json:"code"`
	Name        string  `gorm:"type:varchar(150);not null" json:"name"`
	City        string  `gorm:"type:varchar(100);not null" json:"city"`
	Area        string  `gorm:"type:varchar(150)" json:"area,omitempty"`
	Address     string  `gorm:"type:varchar(255);not null" json:"address"`
	Gouvernorat string  `gorm:"type:varchar(100);not null" json:"gouvernorat"`
	Phone       string  `gorm:"type:varchar(30)" json:"phone,omitempty"`
	Email       string  `gorm:"type:varchar(150)" json:"email,omitempty"`
	Hours       string  `gorm:"type:text" json:"hours,omitempty"`
	Latitude    float64 `gorm:"not null" json:"latitude"`
	Longitude   float64 `gorm:"not null" json:"longitude"`
	IsActive    bool    `gorm:"not null;default:true" json:"is_active"`
	Position    int     `gorm:"not null;default:0" json:"position"`
}

func (Boutique) TableName() string { return "stores" }

func (s *Boutique) BeforeCreate(tx *gorm.DB) (err error) {
	if s.ID == uuid.Nil {
		s.ID = uuid.New()
	}
	now := time.Now()
	s.CreatedAt = now
	s.UpdatedAt = now
	return
}

func (s *Boutique) BeforeUpdate(tx *gorm.DB) (err error) {
	s.UpdatedAt = time.Now()
	return
}

// StoreSnapshot is copied onto an order so pickup details survive later edits.
type StoreSnapshot struct {
	ID          string  `json:"id"`
	Code        string  `json:"code"`
	Name        string  `json:"name"`
	City        string  `json:"city"`
	Area        string  `json:"area,omitempty"`
	Address     string  `json:"address"`
	Gouvernorat string  `json:"gouvernorat"`
	Phone       string  `json:"phone,omitempty"`
	Email       string  `json:"email,omitempty"`
	Hours       string  `json:"hours,omitempty"`
	Latitude    float64 `json:"latitude"`
	Longitude   float64 `json:"longitude"`
}

func SnapshotFromBoutique(s *Boutique) StoreSnapshot {
	if s == nil {
		return StoreSnapshot{}
	}
	return StoreSnapshot{
		ID:          s.ID.String(),
		Code:        s.Code,
		Name:        s.Name,
		City:        s.City,
		Area:        s.Area,
		Address:     s.Address,
		Gouvernorat: s.Gouvernorat,
		Phone:       s.Phone,
		Email:       s.Email,
		Hours:       s.Hours,
		Latitude:    s.Latitude,
		Longitude:   s.Longitude,
	}
}
