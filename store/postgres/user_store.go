package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/malekradhouane/magic/errs"
	"github.com/malekradhouane/magic/pkg/interfaces"
	"github.com/malekradhouane/magic/store/types"
	"github.com/malekradhouane/magic/utils/encrypt"
)

var (
	_ types.UserStore = &UserStore{}

	theUserStoreMtx sync.Mutex
	theUserStore    *UserStore
)

type UserStore struct {
	*Client
}

// NewUserStore initializes a UserStore (singleton-style)
func NewUserStore() (*UserStore, error) {
	theUserStoreMtx.Lock()
	defer theUserStoreMtx.Unlock()

	if theUserStore != nil {
		return theUserStore, nil
	}
	if err := MustClientInitialized(client); err != nil {
		return nil, err
	}
	theUserStore = &UserStore{
		Client: client,
	}

	logrus.Info("UserStore created")
	return theUserStore, nil
}

// CreateUser creates a user (generates an ID if missing).
func (us *UserStore) CreateUser(ctx context.Context, user *interfaces.User, companyID, role string) (*interfaces.User, error) {
	if user == nil {
		return nil, errs.ErrUserNil
	}

	if user.ID == uuid.Nil {
		user.ID = uuid.New()
	}

	// Actually insert the user into the database
	if err := us.session.GetDB().WithContext(ctx).Create(user).Error; err != nil {
		if isEmailDuplicateError(wrapPgError(err)) {
			return nil, errs.ErrEmailTaken
		}
		return nil, fmt.Errorf("failed to create user: %w", err)
	}

	return user, nil
}

// Get retrieves a user by ID
func (us *UserStore) Get(ctx context.Context, id string) (*interfaces.User, error) {
	u := new(interfaces.User)
	err := us.session.GetDB().WithContext(ctx).Model(&interfaces.User{}).Where("id = ?", id).Take(u).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errs.ErrNoSuchEntity
		}
		return nil, fmt.Errorf("failed to get user: %w", err)
	}

	return u, nil
}

// GetUsers lists all users
func (us *UserStore) GetUsers(ctx context.Context) ([]*interfaces.User, error) {
	var users []*interfaces.User
	if err := us.session.GetDB().WithContext(ctx).Find(&users).Error; err != nil {
		return nil, fmt.Errorf("failed to get users: %w", err)
	}
	return users, nil
}

// GetUsersByRole lists users filtered by role
func (us *UserStore) GetUsersByRole(ctx context.Context, role string) ([]*interfaces.User, error) {
	var users []*interfaces.User
	if err := us.session.GetDB().WithContext(ctx).Where("role = ?", role).Find(&users).Error; err != nil {
		return nil, fmt.Errorf("failed to get users by role: %w", err)
	}
	return users, nil
}

// IsEmailTaken returns whether an email already exists
func (us *UserStore) IsEmailTaken(ctx context.Context, email string) (bool, error) {
	var count int64
	if err := us.session.GetDB().WithContext(ctx).
		Model(&interfaces.User{}).
		Where("email = ?", email).
		Count(&count).Error; err != nil {
		return false, fmt.Errorf("failed to check email: %w", err)
	}
	return count > 0, nil
}

// GetUserByEmail retrieves a user by email
func (us *UserStore) GetUserByEmail(ctx context.Context, email string) (*interfaces.User, error) {
	u := new(interfaces.User)
	err := us.session.GetDB().WithContext(ctx).Model(&interfaces.User{}).Where("email = ?", email).Take(u).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errs.ErrNoSuchEntity
		}
		return nil, fmt.Errorf("failed to get user by email: %w", err)
	}
	return u, nil
}

func (us *UserStore) FindByProviderID(ctx context.Context, provider, subject string) (*interfaces.User, error) {
	var user interfaces.User
	err := us.session.GetDB().WithContext(ctx).Where("provider = ? AND provider_id = ?", provider, subject).Take(&user).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, errs.ErrNoSuchEntity
	}
	if err != nil {
		return nil, err
	}
	return &user, nil
}

// FindByEmailAndProvider retrieves a user by email and provider
func (us *UserStore) FindByEmailAndProvider(ctx context.Context, email string, provider string) (*interfaces.User, error) {
	u := new(interfaces.User)
	err := us.session.GetDB().WithContext(ctx).
		Model(&interfaces.User{}).
		Where("email = ? AND provider = ?", email, provider).
		Take(u).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errs.ErrNoSuchEntity
		}
		return nil, fmt.Errorf("failed to get user by email/provider: %w", err)
	}
	return u, nil
}

// Authenticate verifies credentials and returns the user. The login
// identifier is matched against the email address (case-insensitive), which is
// what every client submits in the "username" credential field.
func (us *UserStore) Authenticate(ctx context.Context, login *interfaces.Credential) (*interfaces.User, error) {
	user := new(interfaces.User)
	email := strings.ToLower(strings.TrimSpace(login.Username))
	err := us.session.GetDB().WithContext(ctx).Model(&interfaces.User{}).Where("email = ?", email).Take(user).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errs.ErrNoSuchEntity
		}
		return nil, fmt.Errorf("failed to authenticate user: %w", err)
	}
	if !user.IsActive || user.DeletedAt != nil {
		return nil, errs.ErrNoSuchEntity
	}
	if err := encrypt.VerifyPassword(user.PasswordHash, login.Password); err != nil {
		return nil, err
	}
	return user, nil
}

// UpdateUser updates non-zero fields of a user
func (us *UserStore) UpdateUser(ctx context.Context, id string, user *interfaces.User) (*interfaces.User, error) {
	if user == nil {
		return nil, errs.ErrUserNil
	}
	if id == "" {
		return nil, errs.ErrUserIDMissing
	}

	err := withTransaction(us.session.GetDB().WithContext(ctx), func(tx *gorm.DB) error {
		// Ensure user exists
		existing := new(interfaces.User)
		if err := tx.Where("id = ?", id).Take(existing).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errs.ErrNoSuchEntity
			}
			return fmt.Errorf("failed to get user: %w", err)
		}

		// Update fields
		if err := tx.Model(existing).Updates(user).Error; err != nil {
			return fmt.Errorf("failed to update user: %w", err)
		}

		return nil
	})
	if err != nil {
		return nil, err
	}

	// Reload
	updated := new(interfaces.User)
	if err := us.session.GetDB().WithContext(ctx).Where("id = ?", id).Take(updated).Error; err != nil {
		return nil, fmt.Errorf("failed to reload user: %w", err)
	}
	return updated, nil
}

// UpdateUserFields updates explicit fields using a map
func (us *UserStore) UpdateUserFields(ctx context.Context, id string, fields map[string]interface{}) (*interfaces.User, error) {
	if id == "" {
		return nil, errs.ErrUserIDMissing
	}
	if len(fields) == 0 {
		return nil, errs.ErrEmptyUpdate
	}

	db := us.session.GetDB().WithContext(ctx)
	if err := db.Model(&interfaces.User{}).Where("id = ?", id).Take(&interfaces.User{}).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errs.ErrNoSuchEntity
		}
		return nil, fmt.Errorf("failed to find user: %w", err)
	}

	if err := db.Model(&interfaces.User{}).Where("id = ?", id).Updates(fields).Error; err != nil {
		return nil, fmt.Errorf("failed to update user fields: %w", err)
	}

	out := new(interfaces.User)
	if err := db.Where("id = ?", id).Take(out).Error; err != nil {
		return nil, fmt.Errorf("failed to reload user: %w", err)
	}
	return out, nil
}

// DeleteUser deletes a user by ID (cascades on user_companies)
func (us *UserStore) DeleteUser(ctx context.Context, id string) error {
	if id == "" {
		return errs.ErrUserIDMissing
	}

	return withTransaction(us.session.GetDB().WithContext(ctx), func(tx *gorm.DB) error {
		var count int64
		if err := tx.Model(&interfaces.User{}).Where("id = ?", id).Count(&count).Error; err != nil {
			return fmt.Errorf("failed to check user existence: %w", err)
		}
		if count == 0 {
			return errs.ErrNoSuchEntity
		}

		if err := tx.Where("id = ?", id).Delete(&interfaces.User{}).Error; err != nil {
			return fmt.Errorf("failed to delete user: %w", err)
		}
		return nil
	})
}

// CreateValidationToken creates a new validation token
func (us *UserStore) CreateValidationToken(ctx context.Context, token *interfaces.ValidationToken) error {
	if token == nil {
		return fmt.Errorf("validation token is nil")
	}

	return us.session.GetDB().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var user interfaces.User
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id").
			Where("id = ?", token.UserID).Take(&user).Error; err != nil {
			return err
		}
		if err := tx.Where("user_id = ? AND token_type = ?", token.UserID, token.TokenType).
			Delete(&interfaces.ValidationToken{}).Error; err != nil {
			return fmt.Errorf("failed to replace validation token: %w", err)
		}
		if err := tx.Create(token).Error; err != nil {
			return fmt.Errorf("failed to create validation token: %w", err)
		}
		return nil
	})
}

// ConsumeValidationToken applies fields and deletes the token in one transaction.
// digest is the stored SHA-256 hex of the secret sent to the user.
func (us *UserStore) ConsumeValidationToken(ctx context.Context, digest, tokenType string, fields map[string]interface{}) error {
	if digest == "" || tokenType == "" {
		return fmt.Errorf("token is required")
	}
	var expired bool
	err := us.session.GetDB().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var token interfaces.ValidationToken
		// Lock the account before the token, in the same order as issuance.
		if err := tx.Select("user_id").Where("token = ? AND token_type = ?", digest, tokenType).Take(&token).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errs.ErrNoSuchEntity
			}
			return err
		}
		var user interfaces.User
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id").
			Where("id = ?", token.UserID).Take(&user).Error; err != nil {
			return err
		}
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("token = ? AND token_type = ?", digest, tokenType).
			Take(&token).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errs.ErrNoSuchEntity
		}
		if err != nil {
			return err
		}
		if time.Now().After(token.ExpiredAt) {
			expired = true
			return tx.Where("token = ?", digest).Delete(&interfaces.ValidationToken{}).Error
		}
		if err := tx.Model(&interfaces.User{}).Where("id = ?", token.UserID).Updates(fields).Error; err != nil {
			return fmt.Errorf("failed to update account: %w", err)
		}
		res := tx.Where("token = ? AND token_type = ?", digest, tokenType).Delete(&interfaces.ValidationToken{})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return errs.ErrNoSuchEntity
		}
		return nil
	})
	if err != nil {
		return err
	}
	if expired {
		return fmt.Errorf("token has expired")
	}
	return nil
}

// GetValidationToken retrieves a validation token by its value
func (us *UserStore) GetValidationToken(ctx context.Context, tokenValue string) (*interfaces.ValidationToken, error) {
	if tokenValue == "" {
		return nil, fmt.Errorf("token value is required")
	}

	var token interfaces.ValidationToken
	db := us.session.GetDB().WithContext(ctx)
	if err := db.Where("token = ?", tokenValue).First(&token).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errs.ErrNoSuchEntity
		}
		return nil, fmt.Errorf("failed to get validation token: %w", err)
	}
	return &token, nil
}

// DeleteValidationToken deletes a validation token
func (us *UserStore) DeleteValidationToken(ctx context.Context, tokenValue string) error {
	if tokenValue == "" {
		return fmt.Errorf("token value is required")
	}

	db := us.session.GetDB().WithContext(ctx)
	if err := db.Where("token = ?", tokenValue).Delete(&interfaces.ValidationToken{}).Error; err != nil {
		return fmt.Errorf("failed to delete validation token: %w", err)
	}
	return nil
}
