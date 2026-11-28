package main

import "time"

// User is a registered account. One user owns exactly one character slot;
// the character is created together with the account at registration.
type User struct {
	ID           uint   `gorm:"primaryKey"`
	Username     string `gorm:"uniqueIndex;size:32"`
	PasswordHash string `gorm:"size:128"`
	CreatedAt    time.Time
	UpdatedAt    time.Time
	Character    Character `gorm:"constraint:OnDelete:CASCADE"`
}

// Character is the persisted hero state. It mirrors Hero in game.go column
// by column so a save is a plain row upsert with no serialization format of
// its own; scene progress is the unlocked scene index.
type Character struct {
	ID         uint   `gorm:"primaryKey"`
	UserID     uint   `gorm:"uniqueIndex"`
	Name       string `gorm:"size:32"`
	Level      int
	Exp        int
	HP         int
	MaxHP      int
	MP         int
	MaxMP      int
	Attack     int
	Defense    int
	Gold       int
	Potions    int
	StatPoints int
	Scene      int

	Difficulty      string `gorm:"size:16"`
	AutoPotion      bool
	PotionThreshold int
	Theme           string `gorm:"size:16"`

	CreatedAt time.Time
	UpdatedAt time.Time
}
