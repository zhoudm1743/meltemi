package main

import (
	"errors"
	"fmt"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// Store errors the UI maps to user-facing messages. Anything else is an
// unexpected backend failure and is shown verbatim. A local single-player
// game has no account-enumeration concern, so the two login failures are
// distinguished to keep the message actionable.
var (
	ErrUsernameTaken  = errors.New("该账号已被注册")
	ErrNoAccount      = errors.New("账号不存在，请先注册")
	ErrBadCredentials = errors.New("密码错误")
	ErrNoCharacter    = errors.New("该账号下没有角色存档")
)

// Store wraps the gorm handle. Its methods run blocking SQLite work and are
// safe for concurrent use; the UI calls them from worker goroutines and
// posts results back to the UI thread.
type Store struct {
	db *gorm.DB
}

// OpenStore opens (creating if needed) the SQLite database at path and
// migrates the schema. The pool is pinned to one connection: SQLite allows a
// single writer, and a shared in-memory test database only survives when
// every query lands on the same connection.
func OpenStore(path string) (*Store, error) {
	db, err := gorm.Open(sqlite.Open(path), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		return nil, fmt.Errorf("meltemi-game: open database %s: %w", path, err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("meltemi-game: database handle: %w", err)
	}
	sqlDB.SetMaxOpenConns(1)
	if err := db.AutoMigrate(&User{}, &Character{}); err != nil {
		sqlDB.Close()
		return nil, fmt.Errorf("meltemi-game: migrate schema: %w", err)
	}
	return &Store{db: db}, nil
}

// Close releases the underlying connection pool.
func (s *Store) Close() error {
	sqlDB, err := s.db.DB()
	if err != nil {
		return err
	}
	return sqlDB.Close()
}

// validateCredentials enforces the account rules before any hashing work.
func validateCredentials(username, password string) error {
	if n := utf8.RuneCountInString(username); n < 2 || n > 16 {
		return fmt.Errorf("账号长度需为 2-16 个字符（当前 %d）", n)
	}
	if n := len(password); n < 4 || n > 64 {
		return fmt.Errorf("密码长度需为 4-64 字节（当前 %d）", n)
	}
	return nil
}

// Register creates the account and its initial character in one transaction:
// a taken username or a failed insert never leaves a user without a hero.
func (s *Store) Register(username, password string) (*User, error) {
	if err := validateCredentials(username, password); err != nil {
		return nil, err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, fmt.Errorf("meltemi-game: hash password: %w", err)
	}
	user := &User{Username: username, PasswordHash: string(hash)}
	err = s.db.Transaction(func(tx *gorm.DB) error {
		var count int64
		if err := tx.Model(&User{}).Where("username = ?", username).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return ErrUsernameTaken
		}
		if err := tx.Create(user).Error; err != nil {
			return err
		}
		ch := characterFromHero(user.ID, NewHero(username))
		return tx.Create(&ch).Error
	})
	if err != nil {
		if errors.Is(err, ErrUsernameTaken) {
			return nil, ErrUsernameTaken
		}
		return nil, fmt.Errorf("meltemi-game: register %q: %w", username, err)
	}
	return user, nil
}

// Login verifies the password against the stored bcrypt hash.
func (s *Store) Login(username, password string) (*User, error) {
	var user User
	err := s.db.Where("username = ?", username).First(&user).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNoAccount
	}
	if err != nil {
		return nil, fmt.Errorf("meltemi-game: login query: %w", err)
	}
	if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)) != nil {
		return nil, ErrBadCredentials
	}
	return &user, nil
}

// LoadCharacter reads the user's character slot.
func (s *Store) LoadCharacter(userID uint) (*Character, error) {
	var ch Character
	err := s.db.Where("user_id = ?", userID).First(&ch).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNoCharacter
	}
	if err != nil {
		return nil, fmt.Errorf("meltemi-game: load character for user %d: %w", userID, err)
	}
	return &ch, nil
}

// SaveCharacter upserts the character row keyed by UserID.
func (s *Store) SaveCharacter(ch *Character) error {
	if ch.UserID == 0 {
		return errors.New("meltemi-game: save character without a user")
	}
	var existing Character
	err := s.db.Where("user_id = ?", ch.UserID).First(&existing).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		if err := s.db.Create(ch).Error; err != nil {
			return fmt.Errorf("meltemi-game: create character: %w", err)
		}
		return nil
	case err != nil:
		return fmt.Errorf("meltemi-game: save lookup: %w", err)
	}
	ch.ID = existing.ID
	ch.CreatedAt = existing.CreatedAt
	if err := s.db.Save(ch).Error; err != nil {
		return fmt.Errorf("meltemi-game: save character: %w", err)
	}
	return nil
}

// characterFromHero flattens the in-memory hero into its row form.
func characterFromHero(userID uint, h Hero) Character {
	return Character{
		UserID:     userID,
		Name:       h.Name,
		Level:      h.Level,
		Exp:        h.Exp,
		HP:         h.HP,
		MaxHP:      h.MaxHP,
		MP:         h.MP,
		MaxMP:      h.MaxMP,
		Attack:     h.Attack,
		Defense:    h.Defense,
		Gold:       h.Gold,
		Potions:    h.Potions,
		StatPoints: h.StatPoints,
		Scene:      h.Scene,

		Difficulty:      h.Difficulty,
		AutoPotion:      h.AutoPotion,
		PotionThreshold: h.PotionThreshold,
		Theme:           h.Theme,
	}
}

// heroFromCharacter restores the in-memory hero from its row; saves written
// before the settings columns existed pick up the defaults.
func heroFromCharacter(ch *Character) Hero {
	h := Hero{
		Name:       ch.Name,
		Level:      ch.Level,
		Exp:        ch.Exp,
		HP:         ch.HP,
		MaxHP:      ch.MaxHP,
		MP:         ch.MP,
		MaxMP:      ch.MaxMP,
		Attack:     ch.Attack,
		Defense:    ch.Defense,
		Gold:       ch.Gold,
		Potions:    ch.Potions,
		StatPoints: ch.StatPoints,
		Scene:      ch.Scene,

		Difficulty:      ch.Difficulty,
		AutoPotion:      ch.AutoPotion,
		PotionThreshold: ch.PotionThreshold,
		Theme:           ch.Theme,
	}
	normalizeHeroSettings(&h)
	return h
}
